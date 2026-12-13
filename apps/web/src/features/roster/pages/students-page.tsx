import { PlusIcon } from "lucide-react";
import { useEffect, useState } from "react";
import { Link, Navigate, useSearchParams } from "react-router";

import {
  HvButton,
  hvButtonVariants,
  HvCard,
  HvNotice,
  HvPageHeader,
  HvPagination,
  HvSegmented,
  HvStateBlock,
  HvTabPanel,
  hvToast,
} from "@/components/hv";
import { Input } from "@/components/ui/input";
import { useCenterContext } from "@/features/center";
import { useSessionsList } from "@/features/sessions";
import {
  DEFAULT_PAGE_SIZE,
  useClampPage,
  usePageParams,
  withFirstPage,
} from "@/lib/hooks/use-page-params";
import { formatDayMonth } from "@/lib/utils";

import { AnonymizeStudentDialog } from "../components/anonymize-student-dialog";
import { ClassFilterBar } from "../components/class-filter-bar";
import { ClassPickerSelect } from "../components/class-picker-select";
import { EnrollExistingStudentDialog } from "../components/enroll-existing-student-dialog";
import { ContactsTab } from "../components/contacts-tab";
import { EnrollStudentDialog } from "../components/enroll-student-dialog";
import { RosterTable } from "../components/roster-table";
import { StudentDialog } from "../components/student-dialog";
import { useClass, useClassesList } from "../hooks/use-classes";
import { useClassPickerFilters } from "../hooks/use-class-picker-filters";
import { useEnrollmentsList } from "../hooks/use-enrollments";
import { useStudentsList } from "../hooks/use-students";
import { canWriteClass } from "../lib/class-permissions";
import { currentMonth } from "../lib/current-month";
import type { Enrollment, Student } from "../schemas/roster-schemas";

const PAGE_TABS = [
  { id: "all", label: "Tất cả" },
  { id: "by-class", label: "Theo lớp" },
  { id: "unenrolled", label: "Chưa vào lớp" },
  { id: "contacts", label: "Người liên hệ" },
] as const;

type PageTabId = (typeof PAGE_TABS)[number]["id"];

/** Shared prefix for the area tabs and their panel ids. */
const TAB_ID_BASE = "students-area";

/**
 * A valid `?tab=` wins; old tab ids and pre-tab `?class_id=` deep links
 * (dashboard cards, class settings, old bookmarks) keep their meaning: the
 * retired classes/students tabs open "Theo lớp", `class_id=none` the
 * unenrolled list, a real class id "Theo lớp", and a bare URL "Tất cả". The
 * contacts tab falls back to "Tất cả" for a viewer who may not see it.
 */
function resolveTab(params: URLSearchParams, canSeeContacts: boolean): PageTabId {
  const tabParam = params.get("tab");
  if (tabParam === "classes" || tabParam === "students") {
    return "by-class";
  }
  if (tabParam === "contacts") {
    return canSeeContacts ? "contacts" : "all";
  }
  const known = PAGE_TABS.find((tab) => tab.id === tabParam);
  if (known) {
    return known.id;
  }
  const classId = params.get("class_id");
  // Legacy sentinel: before the page had a `tab` param, `?class_id=none`
  // meant the unenrolled view. No class can have that id, so old deep links
  // resolve without colliding with a real selection.
  if (classId === "none") {
    return "unenrolled";
  }
  return classId ? "by-class" : "all";
}

/**
 * The center's student list, open to every member holding students.list. The
 * guard is a shell around the content component so the roster queries never
 * mount for a viewer without it — an early return between hooks would still
 * let them subscribe and fire before <Navigate> takes effect.
 */
export function StudentsPage() {
  const { has, isResolved, isError } = useCenterContext();

  if (!isResolved && !isError) {
    return null;
  }
  if (!has("students.list")) {
    return <Navigate to="/" replace />;
  }
  return <StudentsPageContent />;
}

/**
 * "Học sinh": every student of the center, the per-class roster (class picker),
 * the unenrolled list, and — for contacts.view_all — the contacts with the
 * month's outstanding balance. The API scopes what each viewer reads; this
 * page only hides the actions the API would refuse.
 */
function StudentsPageContent() {
  const { isOwner, has } = useCenterContext();
  // Contacts are owner-managed (the API rejects non-owner contact writes) and
  // a student must attach to a contact, so only the owner adds, edits or
  // enrolls students.
  const canManageStudents = isOwner;
  const canSeeContacts = has("contacts.view_all");
  const canSeeDebt = has("billing.view_all");
  const canImport = has("imports.run");
  const canMapZalo = has("reports.send");

  const [searchParams, setSearchParams] = useSearchParams();
  const activeTab = resolveTab(searchParams, canSeeContacts);
  const isByClassTab = activeTab === "by-class";
  const isUnenrolledTab = activeTab === "unenrolled";
  const isContactsTab = activeTab === "contacts";
  const rawClassId = searchParams.get("class_id") ?? "";
  // The legacy `none` sentinel (see resolveTab) is a tab marker, not a class
  // selection.
  const activeClassId = rawClassId === "none" ? "" : rawClassId;
  const urlQuery = searchParams.get("q") ?? "";
  const [query, setQuery] = useState(urlQuery);
  // One page position for the whole area: the students table and the contacts
  // list never show together, and every tab, class or search change returns
  // to page 1.
  const { page, perPage, setPage, setPerPage } = usePageParams();
  const [studentDialogOpen, setStudentDialogOpen] = useState(false);
  const [editingStudent, setEditingStudent] = useState<Student | undefined>(undefined);
  const [anonymizing, setAnonymizing] = useState<Student | undefined>(undefined);
  /** Step 2 of the add-student wizard, or a direct enroll from the unenrolled tab. */
  const [enrolling, setEnrolling] = useState<Student | undefined>(undefined);
  const [enrollFromWizard, setEnrollFromWizard] = useState(false);
  /** The picker flow: enroll an existing student into the selected class. */
  const [enrollExistingOpen, setEnrollExistingOpen] = useState(false);

  useEffect(() => {
    // Arm the timer only while the input and the URL actually disagree.
    // `setSearchParams` gets a new identity on every URL change, so without
    // this guard the effect re-arms a write after each navigation — and a
    // timer that fires across someone else's URL write (enrolling switches
    // `class_id`) reverts it: react-router's functional updater receives the
    // params memoized at the setter's render, not the live URL.
    if (query === urlQuery) {
      return;
    }
    const timer = setTimeout(() => {
      setSearchParams(
        (prev) => {
          const next = withFirstPage(new URLSearchParams(prev));
          if (query) {
            next.set("q", query);
          } else {
            next.delete("q");
          }
          return next;
        },
        { replace: true },
      );
    }, 300);
    return () => clearTimeout(timer);
  }, [query, urlQuery, setSearchParams]);

  // Only the by-class tab needs classes. The first page of active classes
  // supplies the default class; the class filters narrow only the picker,
  // never which class is selected, and a filter change returns the roster to
  // page 1 in the same URL write.
  const { data: classesPage } = useClassesList(
    { status: "active", per_page: DEFAULT_PAGE_SIZE },
    isByClassTab,
  );
  const defaultClass = classesPage?.items[0];
  const classFilters = useClassPickerFilters({ resetPage: true });
  // `class_id` (a picked class or a deep link) outside that first page is
  // read by id, which applies the list's scope: a class this account cannot
  // read (404), a stale link or an archived class falls back to the default
  // class. Nothing is selected while that read is pending, so no per-class
  // query fires against an unvalidated id.
  const urlClassId = isByClassTab ? activeClassId : "";
  const listedClass = urlClassId
    ? classesPage?.items.find((klass) => klass.id === urlClassId)
    : undefined;
  const linkedClassQuery = useClass(urlClassId && !listedClass ? urlClassId : undefined);
  const linkedClass =
    listedClass ??
    (linkedClassQuery.data?.id === urlClassId && linkedClassQuery.data.status === "active"
      ? linkedClassQuery.data
      : undefined);
  const linkPending = Boolean(urlClassId) && !linkedClass && linkedClassQuery.isPending;
  // The other tabs select no class, which also silences the per-class
  // queries below.
  const selectedClass = isByClassTab
    ? (linkedClass ?? (linkPending ? undefined : defaultClass))
    : undefined;
  const selectedClassId = selectedClass?.id;
  const {
    data: studentsPage,
    isPending,
    isError,
    refetch,
  } = useStudentsList(
    {
      query: urlQuery,
      class_id: selectedClassId,
      unenrolled: isUnenrolledTab || undefined,
      page,
      per_page: perPage,
    },
    {
      // The contacts tab lists no students; the by-class tab waits for a
      // class so it never flashes the unscoped list.
      enabled: !isContactsTab && (!isByClassTab || Boolean(selectedClassId)),
      // A tab or class switch must never show the previous list's rows.
      keepOnlyWithinList: true,
    },
  );
  const students = studentsPage?.items ?? [];
  const studentsTotal = studentsPage?.meta.total;
  // The contacts tab clamps its own list against the shared `page`.
  useClampPage(isContactsTab ? undefined : studentsPage?.meta, setPage);

  // BUỔI T{m} counts the selected class's scheduled (non-cancelled) sessions
  // month-to-date — the roster screen's workload view; attendance detail
  // lives on the classbook screen. currentMonth() caps `to` at today and is
  // the same helper class-settings uses, so the query key is identical and
  // React Query dedupes the fetch.
  const month = currentMonth();
  const monthNumber = Number(month.label);
  const { data: monthSessions } = useSessionsList(selectedClassId, {
    from: month.from,
    to: month.to,
  });
  // Only the visible page's students: a page holds at most 100 rows, the
  // API's cap on `student_ids` and on one page of enrollments.
  const visibleStudentIds = selectedClassId ? students.map((student) => student.id) : [];
  const { data: classEnrollmentsPage } = useEnrollmentsList(
    { class_id: selectedClassId, active: true, student_ids: visibleStudentIds, per_page: 100 },
    { enabled: visibleStudentIds.length > 0 },
  );

  const enrollmentByStudent = new Map<string, Enrollment>();
  // Gate on the driving ids: `keepPreviousData` keeps the previous class's
  // (or page's) rows in `data` while this query is disabled or refetching,
  // and an ungated map would show that class's dates against these students.
  if (selectedClassId) {
    const visible = new Set(visibleStudentIds);
    for (const enrollment of classEnrollmentsPage?.items ?? []) {
      if (enrollment.class_id !== selectedClassId || !visible.has(enrollment.student_id)) {
        continue;
      }
      const existing = enrollmentByStudent.get(enrollment.student_id);
      // A re-enrolled student has several rows; the latest window is the live one.
      if (!existing || enrollment.started_on > existing.started_on) {
        enrollmentByStudent.set(enrollment.student_id, enrollment);
      }
    }
  }
  const countableSessionDates = (monthSessions ?? [])
    .filter((session) => session.status !== "cancelled")
    .map((session) => session.session_date);

  function monthSessionCount(studentId: string): string {
    const enrollment = enrollmentByStudent.get(studentId);
    // "—" until the sessions query resolves — a transient "0" would read as
    // "no sessions this month" while the data is simply not here yet.
    if (!enrollment || !monthSessions) {
      return "—";
    }
    // ISO dates compare correctly as strings; count only the sessions inside
    // the student's enrollment window.
    return String(
      countableSessionDates.filter(
        (date) =>
          date >= enrollment.started_on && (!enrollment.ended_on || date <= enrollment.ended_on),
      ).length,
    );
  }

  function enrollmentStartLabel(studentId: string): string {
    const enrollment = enrollmentByStudent.get(studentId);
    return enrollment ? formatDayMonth(enrollment.started_on) : "—";
  }

  function setTab(tab: PageTabId, extra?: { class_id?: string }) {
    // Functional updater for the same reason as the search debounce above:
    // this also runs from dialog callbacks whose render (and captured
    // params) may be several URL writes old. `class_id` and `q` are left in
    // place when switching tabs, like the class filters, so returning to the
    // by-class tab restores the previous selection and filters. The page
    // always returns to 1: the old number belongs to another list.
    setSearchParams(
      (prev) => {
        const next = withFirstPage(new URLSearchParams(prev));
        next.set("tab", tab);
        if (extra?.class_id !== undefined) {
          next.set("class_id", extra.class_id);
        }
        return next;
      },
      { replace: true },
    );
  }

  // Built from the permission-filtered list: a viewer without
  // contacts.view_all never gets the "Người liên hệ" tab.
  const tabOptions = PAGE_TABS.filter((tab) => tab.id !== "contacts" || canSeeContacts).map(
    (tab) => ({ value: tab.id, label: tabLabel(tab) }),
  );

  function tabLabel(tab: (typeof PAGE_TABS)[number]): string {
    // Only the open tab carries a count — the total of the query it already
    // ran, so no extra request just to count.
    const counted = tab.id === "all" || tab.id === "unenrolled";
    if (counted && tab.id === activeTab && studentsTotal !== undefined) {
      return `${tab.label} (${studentsTotal})`;
    }
    return tab.label;
  }

  return (
    <div className="flex flex-col gap-4">
      <HvPageHeader
        title="Học sinh"
        description="Chỉ lưu: họ tên · ngày nhập học · lớp · người liên hệ. Không thu thập gì thêm."
        actions={
          <>
            {canImport ? (
              <Link
                to="/students/import"
                className={hvButtonVariants({ variant: "secondary", size: "sm" })}
              >
                Nhập từ Excel
              </Link>
            ) : null}
            {canManageStudents && selectedClass && canWriteClass(isOwner, selectedClass) ? (
              // Hidden until a class is selected: there is no class to enroll
              // into while the linked class is still loading.
              <HvButton variant="secondary" size="sm" onClick={() => setEnrollExistingOpen(true)}>
                <PlusIcon aria-hidden="true" className="size-4" />
                Ghi danh học sinh
              </HvButton>
            ) : null}
            {canManageStudents ? (
              <HvButton
                size="sm"
                onClick={() => {
                  setEditingStudent(undefined);
                  setStudentDialogOpen(true);
                }}
              >
                <PlusIcon aria-hidden="true" className="size-4" />
                Thêm học sinh
              </HvButton>
            ) : null}
          </>
        }
      />

      {!canManageStudents ? (
        <HvNotice tone="info">Liên hệ chủ trung tâm để thêm hoặc sửa học sinh.</HvNotice>
      ) : null}

      <HvSegmented<PageTabId>
        variant="tabs"
        idBase={TAB_ID_BASE}
        aria-label="Khu vực"
        options={tabOptions}
        value={activeTab}
        onValueChange={(tab) => setTab(tab)}
      />

      {/* Every tab shares this one content area, so it is the selected tab's panel. */}
      <HvTabPanel idBase={TAB_ID_BASE} value={activeTab} className="flex flex-col gap-4">
        {/* Same filter card as /classes. On the by-class tab it also picks the
          class: filters, then the class picker, then the student search last. */}
        <HvCard className="flex flex-col gap-3 px-[18px] py-3.5">
          {isByClassTab && defaultClass ? (
            <>
              <ClassFilterBar
                q={classFilters.q}
                weekday={classFilters.weekday}
                shift={classFilters.shift}
                onChange={classFilters.set}
              />
              <ClassPickerSelect
                params={{ status: "active", ...classFilters.params }}
                selectedId={selectedClassId}
                onSelect={(classId) => setTab("by-class", { class_id: classId })}
                emptyLabel="Không có lớp nào khớp bộ lọc."
              />
            </>
          ) : null}
          <Input
            type="search"
            aria-label={isContactsTab ? "Tìm theo tên hoặc số điện thoại" : "Tìm theo tên học sinh"}
            placeholder={
              isContactsTab ? "Tìm theo tên hoặc số điện thoại" : "Tìm theo tên học sinh"
            }
            value={query}
            onChange={(event) => setQuery(event.target.value)}
            className="min-h-11 min-w-0 px-3.5 text-[length:var(--text-xs)]"
          />
        </HvCard>

        {isContactsTab ? (
          <ContactsTab
            query={urlQuery}
            canCreate={isOwner}
            canSeeDebt={canSeeDebt}
            canMapZalo={canMapZalo}
          />
        ) : (
          <>
            {isPending && (!isByClassTab || selectedClassId) ? (
              <HvStateBlock state="loading" title="Đang tải danh sách học sinh…" />
            ) : null}
            {!isPending && isError ? (
              <HvStateBlock
                state="error"
                title="Không tải được danh sách học sinh"
                description="Kiểm tra kết nối rồi thử lại."
                onRetry={() => void refetch()}
              />
            ) : null}
            {!isPending && !isError && students.length === 0 ? (
              <HvStateBlock state="empty" title="Không có học sinh nào." />
            ) : null}

            {students.length > 0 ? (
              <RosterTable
                variant={isUnenrolledTab ? "unenrolled" : isByClassTab ? "students" : "all"}
                students={students}
                monthNumber={monthNumber}
                enrollmentStartLabel={enrollmentStartLabel}
                monthSessionCount={monthSessionCount}
                canManage={canManageStudents}
                canOpenContact={canSeeContacts}
                onEnroll={(student) => {
                  setEnrollFromWizard(false);
                  setEnrolling(student);
                }}
                onEdit={(student) => {
                  setEditingStudent(student);
                  setStudentDialogOpen(true);
                }}
                onAnonymize={setAnonymizing}
              />
            ) : null}

            {studentsPage ? (
              <HvPagination
                meta={studentsPage.meta}
                label="học sinh"
                onPageChange={setPage}
                onPerPageChange={setPerPage}
                className="px-0"
              />
            ) : null}
          </>
        )}
      </HvTabPanel>

      {canManageStudents && selectedClass ? (
        <EnrollExistingStudentDialog
          open={enrollExistingOpen}
          onOpenChange={setEnrollExistingOpen}
          klass={selectedClass}
        />
      ) : null}
      {canManageStudents ? (
        <StudentDialog
          open={studentDialogOpen}
          onOpenChange={(open) => {
            setStudentDialogOpen(open);
            if (!open) {
              setEditingStudent(undefined);
            }
          }}
          student={editingStudent}
          wizard={!editingStudent}
          onSuccess={(created) => {
            if (!editingStudent) {
              setEnrollFromWizard(true);
              setEnrolling(created);
            }
          }}
        />
      ) : null}
      {enrolling ? (
        <EnrollStudentDialog
          open={Boolean(enrolling)}
          onOpenChange={(open) => {
            if (!open) {
              setEnrolling(undefined);
              setEnrollFromWizard(false);
            }
          }}
          studentId={enrolling.id}
          stepBadge={enrollFromWizard ? "Bước 2/2" : undefined}
          onLater={
            enrollFromWizard
              ? () => {
                  hvToast('Đã lưu hồ sơ — ghi danh sau ở tab "Chưa vào lớp"');
                  setTab("unenrolled");
                }
              : undefined
          }
          onSuccess={(enrollment) => setTab("by-class", { class_id: enrollment.class_id })}
        />
      ) : null}
      {anonymizing ? (
        <AnonymizeStudentDialog
          open={Boolean(anonymizing)}
          onOpenChange={(open) => {
            if (!open) {
              setAnonymizing(undefined);
            }
          }}
          student={anonymizing}
        />
      ) : null}
    </div>
  );
}

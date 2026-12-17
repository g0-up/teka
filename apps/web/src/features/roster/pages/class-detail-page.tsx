import { useState } from "react";
import { Link, useParams, useSearchParams } from "react-router";
import { z } from "zod";

import {
  HvButton,
  HvSegmented,
  HvStateBlock,
  HvTabPanel,
  type HvSegmentedOption,
} from "@/components/hv";
import { useCenterContext } from "@/features/center";
import { ClassTuitionTab as TuitionTab, type CycleRosterStudent } from "@/features/tuition";
import { ApiError } from "@/lib/api/errors";
import { withFirstPage } from "@/lib/hooks/use-page-params";
import { formatPhoneLocal, localTodayIso } from "@/lib/utils";

import { ClassChatPanel } from "../components/class-chat-panel";
import { ClassDetailHeader } from "../components/class-detail-header";
import { ClassDialog } from "../components/class-dialog";
import { ClassDocumentsTab } from "../components/class-documents-tab";
import { ClassHomeworkTab } from "../components/class-homework-tab";
import { ClassInfoTab } from "../components/class-info-tab";
import { ClassSessionsTab } from "../components/class-sessions-tab";
import { ClassStudentsTab } from "../components/class-students-tab";
import { EnrollExistingStudentDialog } from "../components/enroll-existing-student-dialog";
import { useClass, useUpdateClass } from "../hooks/use-classes";
import { useEnrollmentsList } from "../hooks/use-enrollments";
import { useStudentsList } from "../hooks/use-students";
import { canWriteClass } from "../lib/class-permissions";
import { activeScheduleRows } from "../lib/schedule-diff";
import { toClassUpdateInput, type Class } from "../schemas/roster-schemas";

const tabs = ["info", "students", "sessions", "tuition", "chat", "homework", "documents"] as const;
type Tab = (typeof tabs)[number];

const tabSchema = z.enum(tabs).catch("info");

const tabOptions: HvSegmentedOption<string>[] = [
  { value: "info", label: "Thông tin" },
  { value: "students", label: "Học viên" },
  { value: "sessions", label: "Buổi học" },
  { value: "tuition", label: "Học phí" },
  { value: "chat", label: "Chat" },
  { value: "homework", label: "Bài tập" },
  { value: "documents", label: "Tài liệu" },
];

const TAB_ID_BASE = "class-detail";

/** The API's page cap: the roster card lists a class's students on one page. */
const ROSTER_PAGE_SIZE = 100;

interface ClassTuitionTabProps {
  klass: Class;
  today: string;
  isOwner: boolean;
  /** May read cycles, invoices and amounts: the owner or a `billing.view_all` holder. */
  canSeeMoney: boolean;
  /** May edit the class itself, so may change a per-session price. */
  canEditClass: boolean;
  /** May read student contacts for the roster card's second line. */
  canReadStudents: boolean;
}

/**
 * The "Học phí" tab. The owner configures the setting through the tuition
 * endpoint; a class editor changes only the price, through the class update.
 * Roster pieces (students, the enrol dialog, the class update) are handed
 * to the tuition feature, which never imports this one.
 */
function ClassTuitionTab({
  klass,
  today,
  isOwner,
  canSeeMoney,
  canEditClass,
  canReadStudents,
}: ClassTuitionTabProps) {
  const updateClass = useUpdateClass(klass.id);
  const weekdays = activeScheduleRows(klass.schedules, today).map((row) => row.weekday);
  const [enrolling, setEnrolling] = useState(false);
  const showRoster = canSeeMoney && klass.tuition.model === "cycle";
  const enrollments = useEnrollmentsList(
    { class_id: klass.id, active: true, page: 1, per_page: ROSTER_PAGE_SIZE },
    { enabled: showRoster },
  );
  const rows = enrollments.data?.items ?? [];
  const studentIds = [...new Set(rows.map((enrollment) => enrollment.student_id))];
  const contacts = useStudentsList(
    { ids: studentIds, per_page: ROSTER_PAGE_SIZE },
    { enabled: showRoster && canReadStudents && studentIds.length > 0 },
  );
  const contactByStudent = new Map(
    (contacts.data?.items ?? []).map((student) => [student.id, student] as const),
  );
  const students: CycleRosterStudent[] = rows.map((enrollment) => {
    const contact = contactByStudent.get(enrollment.student_id);
    const meta = contact
      ? [
          contact.contact_name,
          contact.contact_phone ? formatPhoneLocal(contact.contact_phone) : null,
        ]
          .filter(Boolean)
          .join(" · ")
      : undefined;
    return {
      enrollmentId: enrollment.id,
      studentName: enrollment.student_name,
      meta: meta === "" ? undefined : meta,
    };
  });

  return (
    <>
      <TuitionTab
        classId={klass.id}
        classTitle={klass.name}
        tuition={klass.tuition}
        defaultUnitPrice={klass.default_unit_price}
        weekdays={weekdays}
        scheduled={klass.study_mode === "scheduled"}
        today={today}
        isOwner={isOwner}
        canSeeMoney={canSeeMoney}
        onSavePrice={
          canEditClass
            ? (price) =>
                updateClass.mutateAsync({
                  ...toClassUpdateInput(klass, {}),
                  default_unit_price: price,
                })
            : undefined
        }
        students={students}
        onAddStudent={() => setEnrolling(true)}
      />
      {isOwner ? (
        <EnrollExistingStudentDialog open={enrolling} onOpenChange={setEnrolling} klass={klass} />
      ) : null}
    </>
  );
}

/** `/classes/:id` — header and the tabs of a class. */
export function ClassDetailPage() {
  const { id } = useParams<{ id: string }>();
  const [searchParams, setSearchParams] = useSearchParams();
  const tab: Tab = tabSchema.parse(searchParams.get("tab") ?? undefined);
  const { isOwner, has } = useCenterContext();
  const klass = useClass(id);
  const today = localTodayIso();

  function setEdit(open: boolean) {
    const params = new URLSearchParams(searchParams);
    if (open) params.set("edit", "1");
    else params.delete("edit");
    setSearchParams(params, { replace: true });
  }

  function selectTab(next: string) {
    // The page belongs to the tab it was set on.
    const params = withFirstPage(new URLSearchParams(searchParams));
    if (next === "info") {
      params.delete("tab");
    } else {
      params.set("tab", next);
    }
    setSearchParams(params, { replace: true });
  }

  if (klass.isPending) {
    return <HvStateBlock state="loading" title="Đang tải lớp" />;
  }
  if (klass.isError) {
    const notFound = klass.error instanceof ApiError && klass.error.status === 404;
    return (
      <HvStateBlock
        state="error"
        title={notFound ? "Không tìm thấy lớp" : "Không tải được lớp"}
        description={
          notFound
            ? "Lớp có thể đã bị xoá hoặc đường dẫn không đúng."
            : "Kiểm tra kết nối rồi thử lại."
        }
        action={
          <div className="flex flex-wrap items-center justify-center gap-3">
            {notFound ? null : (
              <HvButton
                type="button"
                size="sm"
                variant="ghost"
                onClick={() => void klass.refetch()}
              >
                Thử lại
              </HvButton>
            )}
            <Link
              to="/classes"
              className="font-display text-[length:var(--text-xs)] font-bold text-mint-600 hover:underline"
            >
              Về danh sách lớp học
            </Link>
          </div>
        }
      />
    );
  }

  const canWrite = canWriteClass(isOwner, klass.data);

  return (
    <div className="flex flex-col gap-4">
      <ClassDetailHeader klass={klass.data} canWrite={canWrite} onEdit={() => setEdit(true)} />

      <HvSegmented
        variant="tabs"
        idBase={TAB_ID_BASE}
        aria-label="Các mục của lớp"
        options={tabOptions}
        value={tab}
        onValueChange={selectTab}
      />

      <HvTabPanel idBase={TAB_ID_BASE} value={tab}>
        {tab === "info" ? (
          <ClassInfoTab
            klass={klass.data}
            today={today}
            canWrite={canWrite}
            isOwner={isOwner}
            canReadAudit={has("audit.read")}
            canReadLibrary={has("library.read")}
            onEdit={() => setEdit(true)}
          />
        ) : tab === "students" ? (
          <ClassStudentsTab klass={klass.data} />
        ) : tab === "sessions" ? (
          <ClassSessionsTab klass={klass.data} today={today} />
        ) : tab === "tuition" ? (
          <ClassTuitionTab
            klass={klass.data}
            today={today}
            isOwner={isOwner}
            canSeeMoney={isOwner || has("billing.view_all")}
            canEditClass={canWrite && has("classes.edit")}
            canReadStudents={has("students.list")}
          />
        ) : tab === "chat" ? (
          <ClassChatPanel
            klass={klass.data}
            canPost={has("class_messages.post")}
            isOwner={isOwner}
          />
        ) : tab === "homework" ? (
          <ClassHomeworkTab klass={klass.data} />
        ) : (
          <ClassDocumentsTab klass={klass.data} />
        )}
      </HvTabPanel>
      {canWrite ? (
        <ClassDialog
          mode="edit"
          classId={klass.data.id}
          open={searchParams.get("edit") === "1"}
          onOpenChange={setEdit}
        />
      ) : null}
    </div>
  );
}

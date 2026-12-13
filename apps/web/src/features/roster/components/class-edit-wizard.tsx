import { zodResolver } from "@hookform/resolvers/zod";
import { useQueryClient } from "@tanstack/react-query";
import { PlusIcon } from "lucide-react";
import { useEffect, useId, useRef, useState } from "react";
import { useForm, type FieldErrors } from "react-hook-form";

import {
  HvButton,
  HvModal,
  HvSelect,
  HvStateBlock,
  hvToast,
  type HvSelectOption,
} from "@/components/hv";
import { MoneyInput } from "@/components/shared/money-input";
import { Field, FieldError, FieldLabel } from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import { useAuthStore } from "@/features/auth";
import { useCenterContext } from "@/features/center";
import { useMemberDirectory } from "@/features/tasks";
import { ApiError, apiErrorMessage } from "@/lib/api/errors";
import { textareaClassName } from "@/lib/forms/textarea-class";
import { useApiFormErrors } from "@/lib/forms/use-api-form-errors";
import { useSearch } from "@/lib/hooks/use-search";
import { cn, formatMoney, localTodayIso } from "@/lib/utils";

import { CourseOptionSelect } from "./course-option-select";
import { ScheduleRowsEditor, type ScheduleRowError } from "./schedule-rows-editor";
import { SectionCard } from "./section-card";
import { getClassAvailability, listClasses, type ListClassesParams } from "../api/classes-api";
import { useClassInvitations } from "../hooks/use-class-invitations";
import { useClassStaff } from "../hooks/use-class-staff";
import {
  classesKeys,
  useClass,
  useClassesList,
  useClassRooms,
  useCourseOption,
} from "../hooks/use-classes";
import { useSaveClassWizard } from "../hooks/use-save-class-wizard";
import { phaseLabel } from "../lib/class-labels";
import { canWriteClass } from "../lib/class-permissions";
import { activeScheduleRows } from "../lib/schedule-diff";
import {
  classWizardInputSchema,
  type Class,
  type ClassWizardInput,
  type CourseOption,
  type ScheduleRowInput,
  type StudyMode,
} from "../schemas/roster-schemas";

const SECTIONS = [
  { id: "info", label: "Thông tin lớp học" },
  { id: "links", label: "Liên kết lớp" },
  { id: "mode", label: "Hình thức học" },
  { id: "sched", label: "Lịch học hàng tuần" },
  { id: "res", label: "Nguồn lực dự kiến" },
  { id: "note", label: "Thông tin bổ sung" },
] as const;

type SectionId = (typeof SECTIONS)[number]["id"];

/** The prototype's suggested tags; the class's own tags are always offered too. */
const SUGGESTED_TAGS = ["Ưu tiên", "Online", "Lớp ghép", "Thí điểm"];

const QUICK_PRESETS: { label: string; rows: ScheduleRowInput[] }[] = [
  {
    label: "T3 · T5 — 19:00 (90’)",
    rows: [2, 4].map((weekday) => ({ weekday, start_time: "19:00", duration_min: 90 })),
  },
  {
    label: "T2 · T4 · T6 — 17:30 (90’)",
    rows: [1, 3, 5].map((weekday) => ({ weekday, start_time: "17:30", duration_min: 90 })),
  },
  {
    label: "T7 · CN — 09:00 (120’)",
    rows: [6, 0].map((weekday) => ({ weekday, start_time: "09:00", duration_min: 120 })),
  },
];

const MODE_OPTIONS: { value: StudyMode; label: string }[] = [
  { value: "scheduled", label: "Học theo lịch" },
  { value: "self_paced", label: "Tự học" },
];

const MODE_HINT: Record<StudyMode, string> = {
  scheduled: "Lớp học theo lịch cần ngày khai giảng và ít nhất một lịch hàng tuần.",
  self_paced: "Lớp tự học không chiếm slot thời khóa biểu; học viên học theo chương trình mẫu.",
};

/** Field order the first-error toast walks, matching the order the sections render. */
const ERROR_ORDER = [
  "name",
  "course_id",
  "code",
  "default_unit_price",
  "tags",
  "parent_class_id",
  "next_class_id",
  "start_date",
  "end_date",
  "slots",
  "room",
  "note",
] as const;

function toWizardDefaults(klass: Class): ClassWizardInput {
  return {
    name: klass.name,
    course_id: klass.course?.id ?? "",
    code: klass.code,
    default_unit_price: klass.default_unit_price,
    tags: klass.tags,
    parent_class_id: klass.parent_class_id ?? "",
    next_class_id: klass.next_class_id ?? "",
    study_mode: klass.study_mode,
    start_date: klass.start_date,
    end_date: klass.end_date ?? "",
    slots: activeScheduleRows(klass.schedules, localTodayIso()),
    room: klass.room,
    teacher_id: "",
    note: klass.note ?? "",
  };
}

/** Rows complete enough to ask the availability endpoint about. */
function completeRows(rows: ScheduleRowInput[]) {
  return rows.flatMap((row) =>
    /^\d{2}:\d{2}$/.test(row.start_time) && row.duration_min
      ? [{ weekday: row.weekday, start_time: row.start_time, duration_min: row.duration_min }]
      : [],
  );
}

/** The first validation message in section order, for the prototype's save toast. */
function firstErrorMessage(errors: FieldErrors<ClassWizardInput>): string | undefined {
  for (const key of ERROR_ORDER) {
    const error = errors[key];
    if (!error) continue;
    if (key === "slots" && errors.slots) {
      if (errors.slots.message) return errors.slots.message;
      if (errors.slots.root?.message) return errors.slots.root.message;
      for (const row of Object.values(errors.slots)) {
        const rowErrors = row as FieldErrors<ScheduleRowInput> | undefined;
        const message =
          rowErrors?.start_time?.message ??
          rowErrors?.duration_min?.message ??
          rowErrors?.weekday?.message;
        if (typeof message === "string" && message) return message;
      }
    }
    if (typeof error.message === "string" && error.message) return error.message;
  }
  return errors.root?.message;
}

/** A wizard section: an h3 under the dialog title, anchored for the section nav. */
function WizardSection({
  id,
  title,
  children,
}: {
  id: SectionId;
  title: string;
  children: React.ReactNode;
}) {
  return (
    <SectionCard
      id={`wiz-${id}`}
      headingLevel={3}
      contentClassName="mt-4 flex flex-col gap-4"
      title={title}
    >
      {children}
    </SectionCard>
  );
}

const LINK_OPTIONS_PER_PAGE = 20;
const NO_LINK_OPTION: HvSelectOption = { value: "", label: "— Không —" };

function toLinkOption(item: Class): HvSelectOption {
  return { value: item.id, label: `${item.name} · ${phaseLabel[item.phase]}`, meta: item.code };
}

/**
 * "Lớp trước" / "Lớp sau": searches every class of the center (any status)
 * on the server while open, leaving out the class being edited. A linked
 * class outside the results is named through its detail; one the viewer
 * cannot read still shows as linked.
 */
function ClassLinkSelect({
  id,
  label,
  value,
  onValueChange,
  classId,
  enabled,
}: {
  id: string;
  label: string;
  value: string;
  onValueChange: (value: string) => void;
  /** The class being edited, never offered as its own link. */
  classId: string;
  enabled: boolean;
}) {
  const [open, setOpen] = useState(false);
  const [picked, setPicked] = useState<HvSelectOption>();
  const search = useSearch();
  const list = useClassesList(
    { status: "all", q: search.q || undefined, per_page: LINK_OPTIONS_PER_PAGE },
    enabled && open,
  );
  const items = list.data?.items ?? [];
  const others = items.filter((item) => item.id !== classId);
  const lead = search.q ? [] : [NO_LINK_OPTION];
  const known = picked?.value === value || others.some((item) => item.id === value);
  const linked = useClass(enabled && value !== "" && !known ? value : undefined);

  let selectedOption: HvSelectOption | undefined;
  if (picked?.value === value) selectedOption = picked;
  else if (value !== "") {
    selectedOption =
      linked.data?.id === value ? toLinkOption(linked.data) : { value, label: "Lớp đã liên kết" };
  }

  function pick(next: string) {
    const item = others.find((row) => row.id === next);
    if (item) setPicked(toLinkOption(item));
    onValueChange(next);
  }

  return (
    <HvSelect
      id={id}
      aria-label={label}
      value={value}
      onValueChange={pick}
      options={[...lead, ...others.map(toLinkOption)]}
      sheetTitle={`Chọn ${label.toLowerCase()}`}
      placeholder="— Không —"
      searchNoun="lớp"
      onSearchChange={search.setQuery}
      onOpenChange={setOpen}
      loading={list.isFetching || search.pending}
      total={
        list.data ? list.data.meta.total - (items.length - others.length) + lead.length : undefined
      }
      selectedOption={selectedOption}
    />
  );
}

function Hint({ children }: { children: React.ReactNode }) {
  return <p className="text-[length:var(--text-2xs)] font-semibold text-ink-500">{children}</p>;
}

/**
 * "Sửa lớp học" (prototype `cls.wiz`): one form in six sections behind a
 * left section nav — class info, lineage links, study mode, weekly
 * timetable, planned room/teacher and a note. Changes apply from today;
 * rows that already generated sessions are closed, never rewritten.
 */
export function ClassEditWizard({
  classId,
  open,
  onOpenChange,
}: {
  classId: string;
  open: boolean;
  onOpenChange: (open: boolean) => void;
}) {
  const { data: klass, isPending, isError, error, refetch } = useClass(open ? classId : undefined);
  const notFound = error instanceof ApiError && error.status === 404;
  const { isOwner } = useCenterContext();
  const selfId = useAuthStore((state) => state.user)?.id;
  const queryClient = useQueryClient();
  const rooms = useClassRooms(classId, open);
  const directory = useMemberDirectory(open && isOwner);
  const staff = useClassStaff(classId, open && isOwner);
  const pendingInvitations = useClassInvitations(
    { class_id: classId, status: "pending" },
    open && isOwner,
  );
  const form = useForm<ClassWizardInput>({
    resolver: zodResolver(classWizardInputSchema),
    defaultValues: {
      name: "",
      course_id: "",
      code: "",
      default_unit_price: 0,
      tags: [],
      parent_class_id: "",
      next_class_id: "",
      study_mode: "scheduled",
      start_date: "",
      end_date: "",
      slots: [],
      room: "",
      teacher_id: "",
      note: "",
    },
  });
  const { save, isPending: saving } = useSaveClassWizard(klass);
  const handleApiError = useApiFormErrors(form);
  const [activeSection, setActiveSection] = useState<SectionId>("info");
  const [quickOpen, setQuickOpen] = useState(false);
  const [finding, setFinding] = useState<"room" | "teacher" | null>(null);
  const [pickedCourse, setPickedCourse] = useState<CourseOption | null>(null);
  const scrollRef = useRef<HTMLDivElement>(null);
  const roomListId = useId();

  // A detail invalidation during a multi-request save must not erase user edits or its error.
  const resetForClassId = useRef<string | null>(null);
  useEffect(() => {
    if (!open) {
      resetForClassId.current = null;
      setActiveSection("info");
      setQuickOpen(false);
    } else if (klass && resetForClassId.current !== klass.id) {
      resetForClassId.current = klass.id;
      form.reset(toWizardDefaults(klass));
    }
    // form is stable from react-hook-form.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [open, klass]);

  const values = form.watch();
  const { errors } = form.formState;
  const canWrite = klass ? canWriteClass(isOwner, klass) : false;
  // The price hint needs the course row: the picked one, else a lookup of the stored one.
  const courseLookup = useCourseOption(
    open && values.course_id !== "" && pickedCourse?.id !== values.course_id
      ? values.course_id
      : undefined,
  );
  const course =
    pickedCourse?.id === values.course_id
      ? pickedCourse
      : courseLookup.data?.id === values.course_id
        ? courseLookup.data
        : undefined;
  // A class that has a course keeps one: the blank choice is only for classes that never had one.
  const courseLeadOptions = klass?.course ? [] : [{ value: "", label: "— Chọn khóa học —" }];
  // An archived course drops out of the results but stays the class's course.
  const storedCourseOption =
    klass?.course?.id === values.course_id && klass.course
      ? { value: klass.course.id, label: klass.course.name, meta: klass.course.code }
      : undefined;
  const rateChanged = klass !== undefined && values.default_unit_price !== klass.default_unit_price;
  const activeTeacherIds = new Set(
    (staff.data ?? []).filter((row) => row.ended_at === null).map((row) => row.teacher_id),
  );
  if (klass) activeTeacherIds.add(klass.teacher_id);
  // A second invitation to someone already invited is refused by the API.
  for (const invitation of pendingInvitations.data ?? [])
    activeTeacherIds.add(invitation.teacher_id);
  const teacherCandidates = (directory.data ?? []).filter(
    (entry) => !activeTeacherIds.has(entry.teacher_id) && entry.teacher_id !== selfId,
  );
  const pickedTeacher = teacherCandidates.find((entry) => entry.teacher_id === values.teacher_id);
  const tagOptions = [...new Set([...SUGGESTED_TAGS, ...(klass?.tags ?? []), ...values.tags])];
  const scheduled = values.study_mode === "scheduled";

  function setField<K extends keyof ClassWizardInput>(key: K, value: ClassWizardInput[K]) {
    form.setValue(key, value as never, {
      shouldDirty: true,
      shouldValidate: form.formState.isSubmitted,
    });
  }

  function jumpTo(section: SectionId) {
    setActiveSection(section);
    const container = scrollRef.current;
    const target = container?.querySelector<HTMLElement>(`#wiz-${section}`);
    if (container && target) {
      container.scrollTo?.({ top: target.offsetTop - 8, behavior: "smooth" });
    }
  }

  function trackSection() {
    const container = scrollRef.current;
    if (!container) return;
    let current: SectionId = "info";
    for (const section of SECTIONS) {
      const target = container.querySelector<HTMLElement>(`#wiz-${section.id}`);
      if (target && target.offsetTop - 16 <= container.scrollTop) current = section.id;
    }
    setActiveSection(current);
  }

  function pickCourse(nextId: string, picked: CourseOption | null) {
    // Re-picking the current course must not reset a class-specific price.
    if (nextId === values.course_id) return;
    setField("course_id", nextId);
    setPickedCourse(picked);
    if (picked) setField("default_unit_price", picked.default_unit_price);
  }

  function toggleTag(tag: string) {
    setField(
      "tags",
      values.tags.includes(tag)
        ? values.tags.filter((item) => item !== tag)
        : [...values.tags, tag],
    );
  }

  function applyRows(rows: ScheduleRowInput[]) {
    setField("slots", rows);
    setQuickOpen(false);
  }

  async function copyCourseSchedule() {
    const params: ListClassesParams = { status: "all", course_id: values.course_id, per_page: 100 };
    let candidates: Class[];
    try {
      const page = await queryClient.fetchQuery({
        queryKey: classesKeys.list(params),
        queryFn: () => listClasses(params),
      });
      candidates = page.items;
    } catch (loadError) {
      hvToast(apiErrorMessage(loadError, "Không tải được các lớp của khóa"), {
        variant: "danger",
      });
      return;
    }
    const source = candidates.find(
      (item) =>
        item.id !== classId && activeScheduleRows(item.schedules, localTodayIso()).length > 0,
    );
    if (!source) {
      hvToast("Chưa có lớp nào của khóa để sao chép lịch");
      return;
    }
    applyRows(activeScheduleRows(source.schedules, localTodayIso()));
  }

  async function findFree(kind: "room" | "teacher") {
    const rows = scheduled ? completeRows(values.slots) : [];
    if (rows.length === 0) {
      hvToast(
        kind === "room"
          ? "Thêm lịch học trước để tìm phòng trống"
          : "Thêm lịch học trước để tìm giáo viên rảnh",
      );
      return;
    }
    setFinding(kind);
    try {
      const availability = await getClassAvailability(rows, classId);
      if (kind === "room") {
        const free = availability.rooms.find((room) => room.free);
        if (free) {
          setField("room", free.name);
          hvToast(`Phòng ${free.name} trống vào các khung giờ đã chọn`);
        } else {
          hvToast("Không còn phòng trống — đổi lịch");
        }
      } else {
        const freeIds = new Set(
          availability.teachers.filter((row) => row.free).map((row) => row.teacher_id),
        );
        const free = teacherCandidates.find((entry) => freeIds.has(entry.teacher_id));
        if (free) {
          setField("teacher_id", free.teacher_id);
          hvToast(`${free.display_name} rảnh vào các khung giờ đã chọn`);
        } else {
          hvToast("Không có giáo viên rảnh");
        }
      }
    } catch (findError) {
      hvToast(apiErrorMessage(findError, "Không kiểm tra được lịch trống"), {
        variant: "danger",
      });
    } finally {
      setFinding(null);
    }
  }

  function showSaveError(saveError: unknown) {
    if (saveError instanceof ApiError && saveError.code === "CLASS_CODE_TAKEN") {
      const message = `Mã lớp ${form.getValues("code")} đã tồn tại`;
      form.setError("code", { type: "server", message });
      hvToast(message, { variant: "danger" });
      return;
    }
    handleApiError(saveError);
    hvToast(
      saveError instanceof ApiError
        ? (Object.values(saveError.fields ?? {})[0] ?? saveError.message)
        : "Không lưu được lớp. Thử lại sau.",
      { variant: "danger" },
    );
  }

  const submit = form.handleSubmit(
    async (submitted) => {
      if (!canWrite) return;
      const result = await save(submitted, localTodayIso());
      if (result.ok) {
        hvToast("Đã lưu thay đổi", { variant: "success" });
        onOpenChange(false);
      } else if (result.partial) {
        const detail = result.error instanceof ApiError ? ` (${result.error.message})` : "";
        const message =
          result.stage === "invitation"
            ? `Đã lưu lớp nhưng chưa gửi được lời mời giáo viên${detail}.`
            : "Chỉ lưu được một phần thay đổi — kiểm tra lại lịch của lớp rồi lưu lại lần nữa.";
        form.setError("root", { message });
        hvToast(message, { variant: "danger" });
      } else {
        showSaveError(result.error);
      }
    },
    (invalid) => {
      const message = firstErrorMessage(invalid);
      if (message) hvToast(message, { variant: "danger" });
    },
  );

  const slotRowErrors: ScheduleRowError[] = values.slots.map((_, index) => {
    const rowError = errors.slots?.[index];
    for (const field of ["start_time", "duration_min", "weekday"] as const) {
      const message = rowError?.[field]?.message;
      if (message) return { field, message };
    }
    return undefined;
  });

  return (
    <HvModal
      open={open}
      onOpenChange={onOpenChange}
      title="Sửa lớp học"
      description="Thay đổi áp dụng ngay; lịch đã điểm danh không đổi."
      size="xl"
      className="sm:max-w-[980px]"
      footer={
        <>
          <HvButton type="button" variant="ghost" onClick={() => onOpenChange(false)}>
            Huỷ
          </HvButton>
          <HvButton type="submit" form="class-wizard-form" disabled={saving || !canWrite || !klass}>
            {saving ? "Đang lưu…" : "Lưu thay đổi"}
          </HvButton>
        </>
      }
    >
      {isPending ? (
        <HvStateBlock state="loading" title="Đang tải lớp" />
      ) : isError || !klass ? (
        <HvStateBlock
          state="error"
          title={notFound ? "Không tìm thấy lớp" : "Không tải được lớp"}
          description={notFound ? undefined : "Kiểm tra kết nối rồi thử lại."}
          action={
            <div className="flex flex-wrap items-center justify-center gap-3">
              {notFound ? null : (
                <HvButton type="button" variant="ghost" size="sm" onClick={() => void refetch()}>
                  Thử lại
                </HvButton>
              )}
              <HvButton type="button" variant="ghost" size="sm" onClick={() => onOpenChange(false)}>
                Đóng
              </HvButton>
            </div>
          }
        />
      ) : (
        <form
          id="class-wizard-form"
          onSubmit={(event) => void submit(event)}
          noValidate
          className="flex gap-6 sm:h-[min(640px,calc(90dvh-170px))]"
        >
          <nav aria-label="Các mục của lớp" className="hidden w-[200px] shrink-0 sm:block">
            <ul className="flex flex-col gap-1">
              {SECTIONS.map((section) => {
                const active = section.id === activeSection;
                return (
                  <li key={section.id}>
                    <button
                      type="button"
                      aria-current={active ? "true" : undefined}
                      onClick={() => jumpTo(section.id)}
                      className={cn(
                        "w-full rounded-r-[var(--radius-sm)] border-l-[3px] px-3 py-2.5 text-left text-[length:var(--text-xs)] font-extrabold transition-colors",
                        active
                          ? "border-sky-500 bg-sky-50 text-sky-600"
                          : "border-line-100 bg-transparent text-ink-500 hover:text-ink-700",
                      )}
                    >
                      {section.label}
                    </button>
                  </li>
                );
              })}
            </ul>
          </nav>

          <div
            id="wizScroll"
            ref={scrollRef}
            onScroll={trackSection}
            className="relative flex min-w-0 flex-1 flex-col gap-4 sm:overflow-y-auto sm:pr-1"
          >
            <WizardSection id="info" title="Thông tin lớp học">
              <Field data-invalid={Boolean(errors.name)}>
                <FieldLabel htmlFor="wiz-name">Tên lớp *</FieldLabel>
                <Input
                  id="wiz-name"
                  aria-invalid={Boolean(errors.name)}
                  {...form.register("name")}
                />
                <FieldError errors={[errors.name]} />
              </Field>
              <div className="grid gap-4 sm:grid-cols-2">
                <Field data-invalid={Boolean(errors.course_id)}>
                  <FieldLabel htmlFor="wiz-course">Khóa học</FieldLabel>
                  <CourseOptionSelect
                    id="wiz-course"
                    value={values.course_id}
                    onPick={pickCourse}
                    leadOptions={courseLeadOptions}
                    selectedOption={storedCourseOption}
                    placeholder="— Chọn khóa học —"
                    aria-invalid={Boolean(errors.course_id)}
                  />
                  <FieldError errors={[errors.course_id]} />
                </Field>
                <Field data-invalid={Boolean(errors.code)}>
                  <FieldLabel htmlFor="wiz-code">Mã lớp</FieldLabel>
                  <Input
                    id="wiz-code"
                    className="uppercase"
                    aria-invalid={Boolean(errors.code)}
                    {...form.register("code")}
                  />
                  <FieldError errors={[errors.code]} />
                </Field>
              </div>
              <Field className="sm:max-w-[320px]" data-invalid={Boolean(errors.default_unit_price)}>
                <FieldLabel htmlFor="wiz-rate">Học phí / buổi</FieldLabel>
                <MoneyInput
                  id="wiz-rate"
                  step={5000}
                  aria-invalid={Boolean(errors.default_unit_price)}
                  value={values.default_unit_price}
                  onChange={(value) => setField("default_unit_price", value)}
                />
                <Hint>
                  {course
                    ? `Giá khóa ${course.name}: ${formatMoney(course.default_unit_price)}/buổi — lớp có thể đặt khác`
                    : "Mặc định lấy theo giá khóa học"}
                </Hint>
                <FieldError errors={[errors.default_unit_price]} />
              </Field>
              {rateChanged ? (
                <p className="rounded-[var(--radius-md)] bg-sun-100 px-4 py-3 text-[length:var(--text-xs)] font-bold text-sun-600">
                  Học phí mới chỉ áp cho lượt ghi danh từ nay về sau và buổi học kế tiếp. Học phí đã
                  chốt và đã gửi không thay đổi.
                </p>
              ) : null}
              <div>
                <p
                  className="mb-2 text-[length:var(--text-xs)] font-extrabold text-ink-500"
                  id="wiz-tags-label"
                >
                  Thẻ
                </p>
                <div role="group" aria-labelledby="wiz-tags-label" className="flex flex-wrap gap-2">
                  {tagOptions.map((tag) => {
                    const on = values.tags.includes(tag);
                    return (
                      <button
                        key={tag}
                        type="button"
                        aria-pressed={on}
                        onClick={() => toggleTag(tag)}
                        className={cn(
                          "rounded-full border-[1.5px] px-3 py-1.5 text-[length:var(--text-2xs)] font-extrabold transition-colors",
                          on
                            ? "border-sky-300 bg-sky-100 text-sky-600"
                            : "border-line-200 bg-white text-ink-500 hover:border-line-300",
                        )}
                      >
                        {tag}
                      </button>
                    );
                  })}
                </div>
                <FieldError errors={[errors.tags]} />
              </div>
            </WizardSection>

            <WizardSection id="links" title="Liên kết lớp">
              <div className="grid gap-4 sm:grid-cols-2">
                <Field data-invalid={Boolean(errors.parent_class_id)}>
                  <FieldLabel htmlFor="wiz-prev">Lớp trước</FieldLabel>
                  <ClassLinkSelect
                    id="wiz-prev"
                    label="Lớp trước"
                    value={values.parent_class_id}
                    onValueChange={(next) => setField("parent_class_id", next)}
                    classId={classId}
                    enabled={open}
                  />
                  <FieldError errors={[errors.parent_class_id]} />
                </Field>
                <Field data-invalid={Boolean(errors.next_class_id)}>
                  <FieldLabel htmlFor="wiz-next">Lớp sau</FieldLabel>
                  <ClassLinkSelect
                    id="wiz-next"
                    label="Lớp sau"
                    value={values.next_class_id}
                    onValueChange={(next) => setField("next_class_id", next)}
                    classId={classId}
                    enabled={open}
                  />
                  <FieldError errors={[errors.next_class_id]} />
                </Field>
              </div>
              <Hint>Lớp sau sẽ nhận lớp này làm lớp trước; mỗi lớp chỉ có một lớp sau.</Hint>
            </WizardSection>

            <WizardSection id="mode" title="Hình thức học">
              <div role="radiogroup" aria-label="Hình thức học" className="flex flex-wrap gap-5">
                {MODE_OPTIONS.map((option) => {
                  const on = values.study_mode === option.value;
                  return (
                    <label
                      key={option.value}
                      className="flex cursor-pointer items-center gap-2 text-[length:var(--text-body-sm)] font-bold text-ink-700"
                    >
                      <input
                        type="radio"
                        name="study_mode"
                        value={option.value}
                        checked={on}
                        onChange={() => setField("study_mode", option.value)}
                        className="peer sr-only"
                      />
                      <span
                        aria-hidden
                        className={cn(
                          "size-[18px] rounded-full border-2 transition-colors peer-focus-visible:ring-4 peer-focus-visible:ring-sky-200",
                          on
                            ? "border-sky-500 bg-sky-500 shadow-[inset_0_0_0_3px_white]"
                            : "border-line-300 bg-white",
                        )}
                      />
                      {option.label}
                    </label>
                  );
                })}
              </div>
              <Hint>{MODE_HINT[values.study_mode]}</Hint>
              <div className="grid gap-4 sm:grid-cols-2">
                <Field data-invalid={Boolean(errors.start_date)}>
                  <FieldLabel htmlFor="wiz-start">
                    Ngày khai giảng{scheduled ? " *" : ""}
                  </FieldLabel>
                  <Input
                    id="wiz-start"
                    type="date"
                    aria-invalid={Boolean(errors.start_date)}
                    {...form.register("start_date")}
                  />
                  <FieldError errors={[errors.start_date]} />
                </Field>
                <Field data-invalid={Boolean(errors.end_date)}>
                  <FieldLabel htmlFor="wiz-end">Ngày kết thúc</FieldLabel>
                  <Input
                    id="wiz-end"
                    type="date"
                    aria-invalid={Boolean(errors.end_date)}
                    {...form.register("end_date")}
                  />
                  <FieldError errors={[errors.end_date]} />
                </Field>
              </div>
            </WizardSection>

            <WizardSection id="sched" title="Lịch học hàng tuần">
              {scheduled ? (
                <>
                  <div className="flex flex-wrap items-center gap-2">
                    <HvButton
                      type="button"
                      variant="secondary"
                      size="sm"
                      aria-expanded={quickOpen}
                      onClick={() => setQuickOpen((value) => !value)}
                    >
                      Chọn nhanh
                    </HvButton>
                    <HvButton
                      type="button"
                      variant="ghost"
                      size="sm"
                      onClick={() =>
                        setField("slots", [
                          ...values.slots,
                          { weekday: 2, start_time: "", duration_min: 90 },
                        ])
                      }
                    >
                      <PlusIcon aria-hidden="true" className="size-4" />
                      Thêm lịch học
                    </HvButton>
                  </div>
                  {quickOpen ? (
                    <div
                      role="group"
                      aria-label="Lịch chọn nhanh"
                      className="flex flex-wrap gap-2 rounded-[var(--radius-md)] bg-sky-50 p-3"
                    >
                      {/* One-shot actions that fill the rows below, not toggles: plain buttons. */}
                      {QUICK_PRESETS.map((preset) => (
                        <HvButton
                          key={preset.label}
                          type="button"
                          variant="outline"
                          size="xs"
                          onClick={() => applyRows(preset.rows)}
                        >
                          {preset.label}
                        </HvButton>
                      ))}
                      {course ? (
                        <HvButton
                          type="button"
                          variant="outline"
                          size="xs"
                          onClick={() => void copyCourseSchedule()}
                        >
                          Sao chép lịch khóa {course.name}
                        </HvButton>
                      ) : null}
                    </div>
                  ) : null}
                  {values.slots.length > 0 ? (
                    <ScheduleRowsEditor
                      value={values.slots}
                      onChange={(next) => setField("slots", next)}
                      rowErrors={slotRowErrors}
                      idPrefix="wiz-slot"
                    />
                  ) : (
                    <p className="rounded-[var(--radius-md)] border-2 border-dashed border-line-200 px-4 py-5 text-center text-[length:var(--text-xs)] font-bold text-ink-500">
                      Chưa có lịch. Dùng “Chọn nhanh” hoặc “Thêm lịch học”.
                    </p>
                  )}
                  <FieldError
                    errors={[
                      errors.slots?.root ?? (errors.slots?.message ? errors.slots : undefined),
                    ]}
                  />
                </>
              ) : (
                <p className="rounded-[var(--radius-md)] border-2 border-dashed border-line-200 px-4 py-5 text-center text-[length:var(--text-xs)] font-bold text-ink-500">
                  Lớp tự học — không cần lịch cố định.
                </p>
              )}
            </WizardSection>

            <WizardSection id="res" title="Nguồn lực dự kiến">
              <Field data-invalid={Boolean(errors.room)}>
                <FieldLabel htmlFor="wiz-room">Phòng học</FieldLabel>
                <div className="flex flex-wrap gap-2">
                  <Input
                    id="wiz-room"
                    list={roomListId}
                    placeholder="Phòng học"
                    className="min-w-0 flex-1 basis-48"
                    aria-invalid={Boolean(errors.room)}
                    {...form.register("room")}
                  />
                  <datalist id={roomListId}>
                    {(rooms.data ?? []).map((name) => (
                      <option key={name} value={name} />
                    ))}
                  </datalist>
                  <HvButton
                    type="button"
                    variant="secondary"
                    size="sm"
                    disabled={finding !== null}
                    onClick={() => void findFree("room")}
                  >
                    {finding === "room" ? "Đang tìm…" : "Tìm phòng trống"}
                  </HvButton>
                </div>
                <Hint>
                  {values.room.trim()
                    ? `Phòng ${values.room.trim()} — kiểm tra trùng lịch khi xác nhận.`
                    : "Chưa có phòng học; có thể bỏ qua."}
                </Hint>
                <FieldError errors={[errors.room]} />
              </Field>
              <Field>
                <FieldLabel htmlFor="wiz-teacher">Giáo viên dự kiến</FieldLabel>
                <div className="flex flex-wrap gap-2">
                  <HvSelect
                    id="wiz-teacher"
                    aria-label="Giáo viên dự kiến"
                    className="min-w-0 flex-1 basis-48"
                    value={values.teacher_id}
                    onValueChange={(next) => setField("teacher_id", next)}
                    options={[
                      { value: "", label: "Giáo viên dự kiến" },
                      ...teacherCandidates.map((entry) => ({
                        value: entry.teacher_id,
                        label: entry.display_name,
                        meta: entry.role_name ?? undefined,
                      })),
                    ]}
                    sheetTitle="Chọn giáo viên dự kiến"
                    placeholder="Giáo viên dự kiến"
                    searchNoun="giáo viên"
                    disabled={!isOwner || directory.isPending}
                  />
                  <HvButton
                    type="button"
                    variant="secondary"
                    size="sm"
                    disabled={!isOwner || finding !== null}
                    onClick={() => void findFree("teacher")}
                  >
                    {finding === "teacher" ? "Đang tìm…" : "Tìm giáo viên rảnh"}
                  </HvButton>
                </div>
                <Hint>
                  {!isOwner
                    ? "Chỉ chủ trung tâm mới mời được giáo viên."
                    : pickedTeacher
                      ? `Lưu sẽ gửi lời mời dạy lớp cho ${pickedTeacher.display_name} — chờ xác nhận.`
                      : "Chọn giáo viên để gửi lời mời khi lưu; có thể bỏ qua."}
                </Hint>
              </Field>
            </WizardSection>

            <WizardSection id="note" title="Thông tin bổ sung">
              <Field data-invalid={Boolean(errors.note)}>
                <FieldLabel htmlFor="wiz-note-text">Ghi chú</FieldLabel>
                <textarea
                  id="wiz-note-text"
                  className={cn(textareaClassName, "min-h-24")}
                  placeholder="Ghi chú vận hành cho lớp"
                  aria-invalid={Boolean(errors.note)}
                  {...form.register("note")}
                />
                <FieldError errors={[errors.note]} />
              </Field>
              {!canWrite ? (
                <p className="text-[length:var(--text-xs)] text-ink-500">
                  Chỉ giáo viên phụ trách hoặc chủ trung tâm mới sửa được lớp.
                </p>
              ) : null}
              <FieldError errors={[errors.root]} />
            </WizardSection>
          </div>
        </form>
      )}
    </HvModal>
  );
}

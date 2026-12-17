import { zodResolver } from "@hookform/resolvers/zod";
import { useEffect, useRef } from "react";
import { useForm } from "react-hook-form";

import { HvButton, HvModal } from "@/components/hv";
import { Field, FieldError, FieldGroup, FieldLabel } from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import { useCenterContext } from "@/features/center";
import {
  defaultClassTuition,
  TuitionDraftFields,
  type DraftTimetable,
  type TuitionFieldsValue,
} from "@/features/tuition";
import { ApiError } from "@/lib/api/errors";
import { useApiFormErrors } from "@/lib/forms/use-api-form-errors";
import { localTodayIso } from "@/lib/utils";

import { ClassEditWizard } from "./class-edit-wizard";
import { CourseOptionSelect } from "./course-option-select";
import { ScheduleSlotsEditor } from "./schedule-slots-editor";
import { useCreateClass } from "../hooks/use-classes";
import { emptySlot, weeklySessionCount } from "../lib/schedule-diff";
import {
  classDialogInputSchema,
  scheduleInputSchema,
  toClassCreateInput,
  toDialogTuitionValue,
  type ClassDialogInput,
  type CourseOption,
} from "../schemas/roster-schemas";

export type ClassDialogProps =
  | { mode?: "create"; open: boolean; onOpenChange: (open: boolean) => void }
  | { mode: "edit"; classId: string; open: boolean; onOpenChange: (open: boolean) => void };

function toCreateDefaults(): ClassDialogInput {
  return {
    name: "",
    start_date: localTodayIso(),
    end_date: "",
    default_unit_price: 0,
    slots: [emptySlot()],
    duration_min: 90,
    course_id: "",
    tuition: {
      model: defaultClassTuition.model,
      session_count: defaultClassTuition.session_count,
      due_days: defaultClassTuition.due_days,
      remind_at: defaultClassTuition.remind_at,
    },
  };
}

const TUITION_GROUP_KEYS = ["model", "session_count", "due_days", "remind_at"] as const;

/**
 * The dates and complete weekly rows the form holds, for the first-cycle
 * preview; null until at least one row is complete.
 */
function toDraftTimetable(values: ClassDialogInput): DraftTimetable | null {
  if (!/^\d{4}-\d{2}-\d{2}$/.test(values.start_date)) return null;
  const { schedules } = toClassCreateInput(values);
  const complete = schedules.filter((row) => scheduleInputSchema.safeParse(row).success);
  if (complete.length === 0) return null;
  return {
    start_date: values.start_date,
    // A blank end date means open-ended, which the preview takes as absent.
    end_date: values.end_date === "" ? undefined : values.end_date,
    schedules: complete,
  };
}

const NO_COURSE_OPTION = { value: "", label: "Không gắn khóa học" };

/**
 * `ClassDialog` (prototype `modalClass`) supports creation and in-place editing.
 * Create posts one atomic class; edit opens the sectioned `ClassEditWizard`.
 */
export function ClassDialog(props: ClassDialogProps) {
  if (props.mode === "edit") {
    return <ClassEditWizard {...props} />;
  }
  return <CreateClassForm open={props.open} onOpenChange={props.onOpenChange} />;
}

function CreateClassForm({
  open,
  onOpenChange,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
}) {
  const createForm = useForm<ClassDialogInput>({
    resolver: zodResolver(classDialogInputSchema),
    defaultValues: toCreateDefaults(),
  });
  const createMutation = useCreateClass();
  const handleApiError = useApiFormErrors(createForm);
  const { isOwner } = useCenterContext();

  // The tuition group answers with nested keys ("tuition.session_count"),
  // which the shared handler would only list at the form root.
  function handleCreateApiError(error: unknown) {
    if (error instanceof ApiError && error.fields) {
      let placed = false;
      for (const key of TUITION_GROUP_KEYS) {
        const message = error.fields[`tuition.${key}`];
        if (message === undefined) continue;
        createForm.setError(`tuition.${key}`, { type: "server", message });
        placed = true;
      }
      if (placed) return;
    }
    handleApiError(error);
  }

  useEffect(() => {
    if (open) {
      createForm.reset(toCreateDefaults());
    }
    // form is stable from react-hook-form and not a meaningful dependency here.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [open]);

  const onCreateSubmit = createForm.handleSubmit((values) => {
    createMutation.mutate(toClassCreateInput(values), {
      onSuccess: () => {
        onOpenChange(false);
      },
      onError: handleCreateApiError,
    });
  });

  const { errors } = createForm.formState;
  const values = createForm.watch();
  const slots = values.slots;
  const courseId = values.course_id;
  const tuitionValue = toDialogTuitionValue(values);

  function changeTuition(next: TuitionFieldsValue) {
    const { default_unit_price, ...tuition } = next;
    const options = { shouldDirty: true, shouldValidate: createForm.formState.isSubmitted };
    createForm.setValue("default_unit_price", default_unit_price, options);
    createForm.setValue("tuition", tuition, options);
  }
  /** The price the dialog itself last put in the field; null until a course prefilled one. */
  const lastPrefill = useRef<number | null>(null);

  function handleCoursePick(nextId: string, course: CourseOption | null) {
    createForm.setValue("course_id", nextId, { shouldDirty: true, shouldValidate: true });
    // Prefill the price from the course while the field still holds nothing
    // but a prefill (blank, or the previous course's price), so a price the
    // teacher typed on purpose survives a course change.
    const current = createForm.getValues("default_unit_price");
    if (course && (current === 0 || current === lastPrefill.current)) {
      lastPrefill.current = course.default_unit_price;
      createForm.setValue("default_unit_price", course.default_unit_price, {
        shouldDirty: true,
        shouldValidate: true,
      });
    }
  }
  return (
    <HvModal
      open={open}
      onOpenChange={onOpenChange}
      title="Tạo lớp mới"
      description="Ngày khai giảng · lịch cố định trong tuần · đơn giá mỗi buổi."
      footer={
        <>
          <HvButton type="button" variant="ghost" onClick={() => onOpenChange(false)}>
            Huỷ
          </HvButton>
          <HvButton
            type="submit"
            form="class-dialog-create-form"
            disabled={createMutation.isPending}
          >
            {createMutation.isPending ? "Đang lưu…" : "Tạo lớp"}
          </HvButton>
        </>
      }
    >
      <form
        id="class-dialog-create-form"
        onSubmit={(event) => void onCreateSubmit(event)}
        noValidate
      >
        <FieldGroup>
          <Field data-invalid={Boolean(errors.name)}>
            <FieldLabel htmlFor="class-name">Tên lớp</FieldLabel>
            <Input
              id="class-name"
              placeholder="VD: Toán 9C"
              aria-invalid={Boolean(errors.name)}
              {...createForm.register("name")}
            />
            <FieldError errors={[errors.name]} />
          </Field>
          <Field data-invalid={Boolean(errors.course_id)}>
            <FieldLabel htmlFor="class-course">Khóa học</FieldLabel>
            <CourseOptionSelect
              id="class-course"
              value={courseId}
              onPick={handleCoursePick}
              leadOptions={[NO_COURSE_OPTION]}
              placeholder="Không gắn khóa học"
              aria-invalid={Boolean(errors.course_id)}
            />
            <FieldError errors={[errors.course_id]} />
          </Field>
          <Field data-invalid={Boolean(errors.slots)}>
            <div className="flex items-baseline gap-2">
              <FieldLabel>Lịch học trong tuần</FieldLabel>
              {weeklySessionCount(slots) > 0 ? (
                <span className="text-[length:var(--text-2xs)] font-bold text-ink-500">
                  · {weeklySessionCount(slots)} buổi/tuần
                </span>
              ) : null}
            </div>
            <ScheduleSlotsEditor
              idPrefix="class-dialog"
              value={slots}
              onChange={(next) =>
                createForm.setValue("slots", next, { shouldValidate: true, shouldDirty: true })
              }
              slotErrors={slots.map((_, index) => ({
                time: errors.slots?.[index]?.start_time?.message,
                days: errors.slots?.[index]?.days?.message,
              }))}
            />
            <FieldError errors={[errors.slots?.root]} />
          </Field>
          <div className="grid gap-3 sm:grid-cols-2">
            <Field data-invalid={Boolean(errors.start_date)}>
              <FieldLabel htmlFor="class-start-date">Khai giảng</FieldLabel>
              <Input
                id="class-start-date"
                type="date"
                aria-invalid={Boolean(errors.start_date)}
                {...createForm.register("start_date")}
              />
              <FieldError errors={[errors.start_date]} />
            </Field>
            <Field data-invalid={Boolean(errors.end_date)}>
              <FieldLabel htmlFor="class-end-date">Ngày kết thúc</FieldLabel>
              <Input
                id="class-end-date"
                type="date"
                aria-invalid={Boolean(errors.end_date)}
                {...createForm.register("end_date")}
              />
              <FieldError errors={[errors.end_date]} />
            </Field>
          </div>
          <div className="grid gap-3 sm:grid-cols-2">
            <Field data-invalid={Boolean(errors.duration_min)}>
              <FieldLabel htmlFor="class-duration">Thời lượng (phút)</FieldLabel>
              <Input
                id="class-duration"
                type="number"
                min={1}
                aria-invalid={Boolean(errors.duration_min)}
                {...createForm.register("duration_min", { valueAsNumber: true })}
              />
              <FieldError errors={[errors.duration_min]} />
            </Field>
          </div>
          <section aria-labelledby="class-dialog-tuition-title" className="flex flex-col gap-3">
            <h3
              id="class-dialog-tuition-title"
              className="font-display text-[length:var(--text-sm)] font-extrabold text-ink-900"
            >
              Học phí
            </h3>
            <TuitionDraftFields
              idPrefix="class-dialog-tuition"
              value={tuitionValue}
              onChange={changeTuition}
              errors={{
                model: errors.tuition?.model?.message,
                default_unit_price: errors.default_unit_price?.message,
                session_count: errors.tuition?.session_count?.message,
                due_days: errors.tuition?.due_days?.message,
                remind_at: errors.tuition?.remind_at?.message,
              }}
              editable={isOwner ? "all" : "price"}
              timetable={toDraftTimetable(values)}
            />
            <p className="text-[length:var(--text-2xs)] text-ink-500">
              Học phí lưu ở từng lượt ghi danh (mặc định kế thừa học phí lớp).
            </p>
          </section>
          <FieldError errors={[errors.root]} />
        </FieldGroup>
      </form>
    </HvModal>
  );
}

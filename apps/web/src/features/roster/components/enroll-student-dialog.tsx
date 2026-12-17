import { useState } from "react";

import { HvButton, HvModal, HvSelect, type HvSelectOption } from "@/components/hv";
import { Field, FieldGroup, FieldLabel } from "@/components/ui/field";
import { useCenterContext } from "@/features/center";
import { EnrollFromSessionField } from "@/features/tuition";
import { formatMoney, localTodayIso } from "@/lib/utils";

import { useClassesList } from "../hooks/use-classes";
import { useEnrollSubmit } from "../hooks/use-enroll-submit";
import { useStudent } from "../hooks/use-students";
import { formatScheduleSummary } from "../lib/roster-format";
import type { Class, Enrollment, Student } from "../schemas/roster-schemas";
import { EnrollmentFields } from "./enrollment-fields";

interface EnrollStudentDialogProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  /** The known student being enrolled into a class they pick. */
  studentId: string;
  /** Renders a "Bước 2/2" step pill — the add-student wizard's second screen. */
  stepBadge?: string;
  /**
   * Replaces the cancel button with "Để sau" — the wizard's escape hatch.
   * The student is already saved, so this dismisses without losing work.
   */
  onLater?: () => void;
  onSuccess?: (enrollment: Enrollment) => void;
}

/** The known student being enrolled, echoed back so the teacher can't mix children up. */
function StudentChip({ student }: { student: Student }) {
  return (
    <div className="flex items-center gap-3 rounded-[var(--radius-md)] bg-cream-100 p-3">
      <span
        aria-hidden
        className="flex h-[34px] w-[34px] shrink-0 items-center justify-center rounded-full bg-sky-50 font-display text-[length:var(--text-sm)] font-bold text-sky-500"
      >
        {student.full_name.charAt(0)}
      </span>
      <span className="min-w-0">
        <span className="block truncate font-display text-[length:var(--text-body-sm)] font-bold text-ink-900">
          {student.full_name}
        </span>
        <span className="block truncate text-[length:var(--text-2xs)] text-ink-500">
          {student.contact_name}
        </span>
      </span>
    </div>
  );
}

/**
 * `POST /enrollments` for one known student picking a class — reached from
 * `StudentsPage` or `StudentDetailPage`. Unit price is never entered here —
 * it is inherited from the class server-side (PRD section 4's single V1
 * pricing model) and only ever shown read-only.
 */
export function EnrollStudentDialog(props: EnrollStudentDialogProps) {
  const { open, onOpenChange, studentId, stepBadge, onLater, onSuccess } = props;
  const [pickedClass, setPickedClass] = useState<Class | undefined>(undefined);
  const { isOwner, has } = useCenterContext();
  const enroll = useEnrollSubmit({
    missingPickError: "Chọn một lớp",
    onClose: () => handleOpenChange(false),
    onSuccess,
    createCycleInvoice: isOwner,
  });
  const cycleClass = pickedClass?.tuition.model === "cycle";

  /**
   * Clears the form as it closes (any path: Cancel, Esc, overlay click, or a
   * successful submit) rather than as it opens, so the component is never
   * reacting to its own `open` prop with a `useEffect` — the state is simply
   * already empty by the time it is shown again.
   */
  function handleOpenChange(next: boolean) {
    if (!next) {
      enroll.reset();
      setPickedClass(undefined);
    }
    onOpenChange(next);
  }

  const fixedStudent = useStudent(studentId);
  const classSearch = useClassesList({ status: "active" });
  const classOptions = classSearch.data?.items ?? [];
  const classSelectOptions: HvSelectOption[] = classOptions.map((klass) => ({
    value: klass.id,
    label: klass.name,
    meta: `${formatScheduleSummary(klass.schedules, localTodayIso())} · ${formatMoney(klass.default_unit_price)}/buổi`,
  }));

  const enrollPick = pickedClass
    ? {
        studentId,
        studentName: fixedStudent.data?.full_name,
        classId: pickedClass.id,
        className: pickedClass.name,
        cycle: cycleClass,
      }
    : undefined;

  return (
    <HvModal
      open={open}
      onOpenChange={handleOpenChange}
      title={
        stepBadge ? (
          <span className="flex items-center gap-2">
            <span className="rounded-full bg-mint-50 px-[9px] py-[4px] font-body text-[length:var(--text-2xs)] font-bold text-mint-600">
              {stepBadge}
            </span>
            Ghi danh vào lớp
          </span>
        ) : (
          "Ghi danh vào lớp"
        )
      }
      footer={
        <>
          {onLater ? (
            <HvButton
              type="button"
              variant="ghost"
              onClick={() => {
                handleOpenChange(false);
                onLater();
              }}
            >
              Để sau
            </HvButton>
          ) : (
            <HvButton type="button" variant="ghost" onClick={() => handleOpenChange(false)}>
              Huỷ
            </HvButton>
          )}
          <HvButton type="submit" form="enroll-student-form" disabled={enroll.isPending}>
            {enroll.isPending ? "Đang lưu…" : "Ghi danh vào lớp"}
          </HvButton>
        </>
      }
    >
      <form
        id="enroll-student-form"
        onSubmit={(event) => enroll.submit(event, enrollPick)}
        noValidate
      >
        <FieldGroup>
          {fixedStudent.data ? <StudentChip student={fixedStudent.data} /> : null}
          <Field>
            <FieldLabel htmlFor="enroll-class">Lớp</FieldLabel>
            <HvSelect
              id="enroll-class"
              sheetTitle="Chọn lớp"
              placeholder="Chọn lớp…"
              searchNoun="lớp"
              className="w-full"
              options={classSelectOptions}
              value={pickedClass?.id ?? ""}
              onValueChange={(value) =>
                setPickedClass(classOptions.find((klass) => klass.id === value))
              }
            />
          </Field>
          <EnrollmentFields
            startedOnId="enroll-started-on"
            startedOn={enroll.startedOn}
            onStartedOnChange={enroll.setStartedOn}
            unitPrice={pickedClass?.default_unit_price}
            error={enroll.error}
            cycle={cycleClass}
            startField={
              pickedClass && cycleClass ? (
                <EnrollFromSessionField
                  key={pickedClass.id}
                  id="enroll-started-on"
                  classId={pickedClass.id}
                  today={localTodayIso()}
                  value={enroll.startedOn}
                  onChange={enroll.setStartedOn}
                  showAmounts={isOwner || has("billing.view_all")}
                />
              ) : undefined
            }
          />
        </FieldGroup>
      </form>
    </HvModal>
  );
}

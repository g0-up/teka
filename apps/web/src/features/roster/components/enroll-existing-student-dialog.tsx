import { useEffect, useState, type KeyboardEvent } from "react";

import { HvButton, HvModal, HvStateBlock } from "@/components/hv";
import { Field, FieldGroup, FieldLabel } from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import { useCenterContext } from "@/features/center";
import { EnrollFromSessionField } from "@/features/tuition";
import { localTodayIso } from "@/lib/utils";

import { useEnrollSubmit } from "../hooks/use-enroll-submit";
import { useEnrollableStudents } from "../hooks/use-enrollments";
import type { Class, EnrollableStudent, Enrollment } from "../schemas/roster-schemas";
import { EnrollmentFields } from "./enrollment-fields";

interface EnrollExistingStudentDialogProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  /** The known class; the student is found by name through the picker. */
  klass: Class;
  onSuccess?: (enrollment: Enrollment) => void;
}

/**
 * `POST /enrollments` for one known class picking an existing student —
 * `EnrollStudentDialog`'s mirror image, reached from the class tab on
 * `StudentsPage`. The autocomplete goes through the class-scoped
 * enrollable-students endpoint, which returns names only, so a teacher who
 * may not see contact data can still enroll a student the center already
 * has — instead of creating a duplicate through the add-student wizard.
 */
const LISTBOX_ID = "enroll-existing-student-listbox";

function optionId(studentId: string): string {
  return `enroll-existing-student-option-${studentId}`;
}

export function EnrollExistingStudentDialog(props: EnrollExistingStudentDialogProps) {
  const { open, onOpenChange, klass, onSuccess } = props;
  const [query, setQuery] = useState("");
  const [debouncedQuery, setDebouncedQuery] = useState("");
  const [picked, setPicked] = useState<EnrollableStudent | undefined>(undefined);
  const { isOwner, has } = useCenterContext();
  const cycleClass = klass.tuition.model === "cycle";
  const enroll = useEnrollSubmit({
    missingPickError: "Chọn một học sinh",
    onClose: () => handleOpenChange(false),
    onSuccess,
    createCycleInvoice: isOwner,
  });
  /** Index of the option the keyboard (or focus) is on; -1 when none is. */
  const [activeIndex, setActiveIndex] = useState(-1);

  useEffect(() => {
    const timer = setTimeout(() => setDebouncedQuery(query), 300);
    return () => clearTimeout(timer);
  }, [query]);

  /** Same reset-on-close pattern as `EnrollStudentDialog`. */
  function handleOpenChange(next: boolean) {
    if (!next) {
      setQuery("");
      setDebouncedQuery("");
      setPicked(undefined);
      setActiveIndex(-1);
      enroll.reset();
    }
    onOpenChange(next);
  }

  const search = useEnrollableStudents(open ? klass.id : undefined, debouncedQuery);
  const students = search.data ?? [];
  // The listbox is only drawn while there are results to pick from, so that is
  // what "expanded" means. A stale index from an older result set never points
  // past the current one.
  const expanded = students.length > 0;
  const active = expanded && activeIndex < students.length ? students[activeIndex] : undefined;

  function pick(student: EnrollableStudent) {
    setPicked(student);
    setActiveIndex(-1);
  }

  function handleSearchKeyDown(event: KeyboardEvent<HTMLInputElement>) {
    if (!expanded) return;
    const current = active ? activeIndex : -1;
    switch (event.key) {
      case "ArrowDown":
        event.preventDefault();
        setActiveIndex(current >= students.length - 1 ? 0 : current + 1);
        break;
      case "ArrowUp":
        event.preventDefault();
        setActiveIndex(current <= 0 ? students.length - 1 : current - 1);
        break;
      case "Enter":
        // Without an active option, Enter keeps submitting the form.
        if (active) {
          event.preventDefault();
          pick(active);
        }
        break;
      default:
        break;
    }
  }

  const enrollPick = picked
    ? {
        studentId: picked.id,
        studentName: picked.full_name,
        classId: klass.id,
        className: klass.name,
        cycle: cycleClass,
      }
    : undefined;

  return (
    <HvModal
      open={open}
      onOpenChange={handleOpenChange}
      title={`Ghi danh vào ${klass.name}`}
      footer={
        <>
          <HvButton type="button" variant="ghost" onClick={() => handleOpenChange(false)}>
            Huỷ
          </HvButton>
          <HvButton type="submit" form="enroll-existing-student-form" disabled={enroll.isPending}>
            {enroll.isPending ? "Đang lưu…" : "Ghi danh vào lớp"}
          </HvButton>
        </>
      }
    >
      <form
        id="enroll-existing-student-form"
        onSubmit={(event) => enroll.submit(event, enrollPick)}
        noValidate
      >
        <FieldGroup>
          <Field>
            <FieldLabel htmlFor="enroll-existing-student">Học sinh</FieldLabel>
            {picked ? (
              <div className="flex items-center justify-between rounded-[var(--radius-md)] border border-line-200 bg-cream-100 px-3 py-2">
                <p className="font-display text-[length:var(--text-body-sm)] font-bold text-ink-900">
                  {picked.full_name}
                </p>
                <button
                  type="button"
                  onClick={() => setPicked(undefined)}
                  className="text-[length:var(--text-xs)] font-bold text-mint-600 hover:underline"
                >
                  Đổi
                </button>
              </div>
            ) : (
              <>
                <Input
                  id="enroll-existing-student"
                  role="combobox"
                  aria-autocomplete="list"
                  aria-expanded={expanded}
                  aria-controls={LISTBOX_ID}
                  aria-activedescendant={active ? optionId(active.id) : undefined}
                  placeholder="Tìm theo tên học sinh"
                  value={query}
                  onChange={(event) => {
                    setQuery(event.target.value);
                    setActiveIndex(-1);
                  }}
                  onKeyDown={handleSearchKeyDown}
                />
                <div className="mt-2 max-h-48 overflow-y-auto rounded-[var(--radius-md)] border border-line-200">
                  {debouncedQuery.trim().length < 2 ? (
                    <p className="p-3 text-[length:var(--text-xs)] text-ink-500">
                      Nhập ít nhất 2 ký tự để tìm theo tên.
                    </p>
                  ) : null}
                  {search.isFetching ? (
                    <HvStateBlock state="loading" compact title="Đang tìm…" />
                  ) : null}
                  {debouncedQuery.trim().length >= 2 &&
                  !search.isFetching &&
                  students.length === 0 ? (
                    <HvStateBlock state="empty" compact title="Không tìm thấy học sinh." />
                  ) : null}
                  {expanded ? (
                    <div id={LISTBOX_ID} role="listbox" aria-label="Học sinh">
                      {students.map((student, index) => (
                        <button
                          key={student.id}
                          id={optionId(student.id)}
                          type="button"
                          role="option"
                          aria-selected={student === active}
                          onClick={() => pick(student)}
                          onFocus={() => setActiveIndex(index)}
                          className="w-full px-3 py-2 text-left text-[length:var(--text-body-sm)] font-bold text-ink-900 hover:bg-cream-100 aria-selected:bg-cream-100"
                        >
                          {student.full_name}
                        </button>
                      ))}
                    </div>
                  ) : null}
                </div>
              </>
            )}
          </Field>
          <EnrollmentFields
            startedOnId="enroll-existing-started-on"
            startedOn={enroll.startedOn}
            onStartedOnChange={enroll.setStartedOn}
            unitPrice={klass.default_unit_price}
            error={enroll.error}
            cycle={cycleClass}
            startField={
              cycleClass && open ? (
                <EnrollFromSessionField
                  id="enroll-existing-started-on"
                  classId={klass.id}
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

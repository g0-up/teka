import type { ReactNode } from "react";

import { Field, FieldError, FieldLabel } from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import { formatMoney } from "@/lib/utils";

interface EnrollmentFieldsProps {
  /** Id of the start-date input, unique per dialog. */
  startedOnId: string;
  startedOn: string;
  onStartedOnChange: (value: string) => void;
  /** The class's per-session price; `undefined` until a class is picked. */
  unitPrice: number | undefined;
  error: string | null;
  /** Replaces the start-date input, e.g. the session picker of a cycle class. */
  startField?: ReactNode;
  /** The class collects tuition by cycle, so the billing note differs. */
  cycle?: boolean;
}

/**
 * Start date, the class's inherited unit price and the form error of an
 * enroll dialog. The price is shown, never entered: there is no input for
 * it, and the enrollment request does not carry one.
 */
export function EnrollmentFields({
  startedOnId,
  startedOn,
  onStartedOnChange,
  unitPrice,
  error,
  startField,
  cycle = false,
}: EnrollmentFieldsProps) {
  return (
    <>
      {startField ?? (
        <Field>
          <FieldLabel htmlFor={startedOnId}>Ngày bắt đầu</FieldLabel>
          <Input
            id={startedOnId}
            type="date"
            value={startedOn}
            onChange={(event) => onStartedOnChange(event.target.value)}
          />
        </Field>
      )}
      <Field>
        {/* A read-only value, not a control: a static caption, not a <label>. */}
        <p className="flex w-fit items-center gap-2 text-[length:var(--text-xs)] leading-snug font-extrabold text-ink-500">
          Học phí / buổi
        </p>
        <div className="rounded-[var(--radius-sm)] border-2 border-dashed border-line-200 bg-cream-50 px-3.5 py-2.5 font-display text-[length:var(--text-sm)] font-bold text-ink-700">
          {unitPrice === undefined ? "—" : `${formatMoney(unitPrice)}/buổi`}
        </div>
      </Field>
      <p className="text-[length:var(--text-2xs)] text-ink-500">
        {cycle
          ? "Học phí kế thừa từ lớp, lưu ở lượt ghi danh này. Lớp thu theo đợt: em đóng trước các buổi còn lại của đợt, tính từ buổi bắt đầu học."
          : "Học phí kế thừa từ lớp, lưu ở lượt ghi danh này. Chỉ tính tiền từ buổi có mặt đầu tiên — kỳ đã chốt không đổi."}
      </p>
      {error ? <FieldError>{error}</FieldError> : null}
    </>
  );
}

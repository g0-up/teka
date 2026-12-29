import { useId } from "react";
import { Link } from "react-router";

import { HvButton, HvSelect } from "@/components/hv";
import { MoneyInput } from "@/components/shared/money-input";
import { Field, FieldDescription, FieldError, FieldLabel } from "@/components/ui/field";
import { textareaClassName } from "@/lib/forms/textarea-class";
import { formatMoney } from "@/lib/utils";

import { formatWeekdayDate } from "../lib/tuition-format";
import {
  MAX_REFUND_NOTE,
  refundAmount,
  refundNoteRequired,
  refundPayout,
  type RefundFieldErrors,
  type RefundFieldsValue,
  type RefundPreview,
  type RefundReason,
} from "../schemas/refund-schemas";

export interface RefundFieldsProps {
  /** Prefix of every input id, unique on the page. */
  idPrefix: string;
  preview: RefundPreview;
  reasons: RefundReason[];
  /** True while the reasons load: the select waits instead of saying the list is empty. */
  reasonsLoading?: boolean;
  /** The catalog page is the owner's: anyone else reads the hint without a link. */
  canManageCatalog: boolean;
  value: RefundFieldsValue;
  onChange: (next: RefundFieldsValue) => void;
  errors?: RefundFieldErrors;
  disabled?: boolean;
}

const hintClassName = "text-[length:var(--text-2xs)] text-ink-500";
const listClassName = "mt-1 flex list-disc flex-col gap-1 pl-5";

/**
 * The owner's refund on ending a cycle enrollment: the reason, the
 * suggestion the API computed, the amount (editable up to the tuition line),
 * the note and what the confirmation will write. Controlled: the dialog
 * keeps the value and runs `validateRefundFields`.
 */
export function RefundFields({
  idPrefix,
  preview,
  reasons,
  reasonsLoading = false,
  canManageCatalog,
  value,
  onChange,
  errors = {},
  disabled = false,
}: RefundFieldsProps) {
  const reasonLabelId = useId();
  const amount = refundAmount(value, preview);
  const edited = amount !== preview.suggested_amount;
  const noteRequired = refundNoteRequired(value, preview);
  const reason = reasons.find((item) => item.id === value.reason_item_id);

  return (
    <div className="flex flex-col gap-4">
      <Field data-invalid={Boolean(errors.reason_item_id)}>
        <FieldLabel id={reasonLabelId} htmlFor={`${idPrefix}-reason`}>
          Lý do hoàn
        </FieldLabel>
        <HvSelect
          id={`${idPrefix}-reason`}
          labelId={reasonLabelId}
          sheetTitle="Lý do hoàn"
          placeholder={reasonsLoading ? "Đang tải lý do…" : "Chọn lý do"}
          options={reasons.map((item) => ({ value: item.id, label: item.name }))}
          value={value.reason_item_id}
          onValueChange={(reasonId) => onChange({ ...value, reason_item_id: reasonId })}
          disabled={disabled || reasonsLoading}
          aria-invalid={Boolean(errors.reason_item_id)}
          className="w-full"
        />
        {!reasonsLoading && reasons.length === 0 ? (
          <FieldDescription className={hintClassName}>
            Trung tâm chưa có lý do hoàn nào.{" "}
            {canManageCatalog ? (
              <Link to="/billing-catalog" className="font-bold text-mint-600 underline">
                Thêm lý do trong danh mục
              </Link>
            ) : (
              "Thêm lý do trong danh mục"
            )}
            . Lý do ngoài danh sách thì không hoàn.
          </FieldDescription>
        ) : null}
        <FieldError
          errors={[errors.reason_item_id ? { message: errors.reason_item_id } : undefined]}
        />
      </Field>

      <Field data-invalid={Boolean(errors.amount)}>
        <FieldLabel htmlFor={`${idPrefix}-amount`}>Số tiền hoàn (₫)</FieldLabel>
        <p className={hintClassName} data-testid={`${idPrefix}-suggestion`}>
          Gợi ý: {preview.remaining_sessions} buổi chưa học từ sau{" "}
          {formatWeekdayDate(preview.ended_on)} × {formatMoney(preview.unit_price)} ={" "}
          <strong className="text-ink-900">{formatMoney(preview.suggested_amount)}</strong>
        </p>
        <MoneyInput
          id={`${idPrefix}-amount`}
          autoComplete="off"
          disabled={disabled}
          aria-invalid={Boolean(errors.amount)}
          value={amount}
          onChange={(next) => onChange({ ...value, amount: next })}
        />
        <div className="flex flex-wrap items-center justify-between gap-2">
          <span className={hintClassName}>Tối đa {formatMoney(preview.max_amount)}.</span>
          {edited ? (
            <HvButton
              type="button"
              variant="ghost"
              size="sm"
              disabled={disabled}
              onClick={() => onChange({ ...value, amount: null })}
            >
              Dùng số gợi ý
            </HvButton>
          ) : null}
        </div>
        <FieldError errors={[errors.amount ? { message: errors.amount } : undefined]} />
      </Field>

      <Field data-invalid={Boolean(errors.note)}>
        <FieldLabel htmlFor={`${idPrefix}-note`}>
          {noteRequired ? "Ghi chú (bắt buộc)" : "Ghi chú"}
        </FieldLabel>
        <textarea
          id={`${idPrefix}-note`}
          className={textareaClassName}
          maxLength={MAX_REFUND_NOTE}
          disabled={disabled}
          aria-invalid={Boolean(errors.note)}
          value={value.note}
          onChange={(event) => onChange({ ...value, note: event.target.value })}
        />
        <FieldDescription className={hintClassName}>
          Bắt buộc khi số tiền khác gợi ý hoặc ngày kết thúc đã qua.
        </FieldDescription>
        <FieldError errors={[errors.note ? { message: errors.note } : undefined]} />
      </Field>

      <RefundSummary preview={preview} amount={amount} reasonName={reason?.name} />
    </div>
  );
}

interface RefundSummaryProps {
  preview: RefundPreview;
  amount: number;
  reasonName: string | undefined;
}

/** What one confirmation writes, figured for the amount on screen. */
function RefundSummary({ preview, amount, reasonName }: RefundSummaryProps) {
  const bounded = Math.min(Math.max(amount, 0), preview.max_amount);
  const newTotal = preview.total_due - bounded;
  const payout = refundPayout(bounded, preview.paid, preview.total_due);
  return (
    <div
      aria-live="polite"
      data-testid="refund-summary"
      className="rounded-[var(--radius-md)] bg-cream-100 p-[var(--space-3)] text-[length:var(--text-sm)] leading-snug text-ink-700"
    >
      <strong>Khi xác nhận, hệ thống sẽ</strong>
      <ul className={listClassName}>
        <li>Kết thúc ghi danh từ {formatWeekdayDate(preview.ended_on)}.</li>
        {bounded > 0 ? (
          <li>
            Thêm dòng giảm {formatMoney(bounded)}
            {reasonName ? ` (${reasonName})` : ""} vào phiếu Đợt {preview.cycle_no}: phải nộp{" "}
            {formatMoney(preview.total_due)} → {formatMoney(newTotal)}.
          </li>
        ) : (
          <li>Không giảm phiếu Đợt {preview.cycle_no}, chỉ ghi lại lý do hoàn.</li>
        )}
        {payout > 0 ? (
          <li>
            Ghi khoản chi hoàn tiền {formatMoney(payout)} cho phụ huynh (đã thu{" "}
            {formatMoney(preview.paid)}).
          </li>
        ) : (
          <li>Không có khoản chi: số đã thu không vượt số còn phải nộp.</li>
        )}
      </ul>
      <p className="mt-2 font-bold">
        Hệ thống chỉ ghi sổ. Việc trả tiền cho phụ huynh (tiền mặt hoặc chuyển khoản) làm ngoài hệ
        thống.
      </p>
    </div>
  );
}

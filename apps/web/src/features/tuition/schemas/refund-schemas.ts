import { z } from "zod";

import { formatMoney } from "@/lib/utils";

/** Longest note a refund keeps (`billing.CreateRefundRequest`). */
export const MAX_REFUND_NOTE = 1000;

/**
 * What a refund ending the enrollment on `ended_on` would write
 * (`billing.RefundPreviewResponse`). The figures assume the suggested
 * amount: `new_total` is the invoice total after the reduction and `payout`
 * what would go back to the family then.
 */
export const refundPreviewSchema = z.object({
  enrollment_id: z.string(),
  enrollment_ended_on: z.string().nullable(),
  invoice_id: z.string(),
  invoice_status: z.enum(["issued", "partially_paid", "paid"]),
  cycle_id: z.string(),
  cycle_no: z.number().int(),
  ended_on: z.string(),
  today: z.string(),
  backdated: z.boolean(),
  remaining_sessions: z.number().int(),
  unit_price: z.number().int(),
  suggested_amount: z.number().int(),
  max_amount: z.number().int(),
  total_due: z.number().int(),
  paid: z.number().int(),
  new_total: z.number().int(),
  payout: z.number().int(),
});

export type RefundPreview = z.infer<typeof refundPreviewSchema>;

export const refundPayoutStates = ["none", "live", "reversed"] as const;
export type RefundPayoutState = (typeof refundPayoutStates)[number];

/**
 * One refund (`billing.RefundResponse`). `payout_state` is read from the
 * payout payment; `can_*` are the owner's actions now and always false for
 * anyone else.
 */
export const refundSchema = z.object({
  id: z.string(),
  invoice_id: z.string(),
  cycle_id: z.string(),
  enrollment_id: z.string(),
  reason_item_id: z.string(),
  reason_name: z.string(),
  ended_on: z.string(),
  remaining_sessions: z.number().int(),
  suggested_amount: z.number().int(),
  amount: z.number().int(),
  note: z.string().nullable(),
  adjustment_id: z.string().nullable(),
  payout_payment_id: z.string().nullable(),
  payout_amount: z.number().int().nullable(),
  payout_state: z.enum(refundPayoutStates),
  created_by: z.string().nullable(),
  created_at: z.string(),
  cancelled_at: z.string().nullable(),
  cancelled_by: z.string().nullable(),
  can_record_payout: z.boolean(),
  can_cancel: z.boolean(),
});

export type Refund = z.infer<typeof refundSchema>;

/** Every refund write answers the refund and the refunded invoice's figures. */
export const refundResultSchema = z.object({
  refund: refundSchema,
  invoice: z.object({
    id: z.string(),
    status: z.enum(["issued", "partially_paid", "paid", "void"]),
    total_due: z.number().int(),
    paid_amount: z.number().int(),
  }),
});

export type RefundResult = z.infer<typeof refundResultSchema>;

/** One live refund reason of the center (catalog kind `refund_reason`). */
export const refundReasonSchema = z.object({
  id: z.string(),
  kind: z.literal("refund_reason"),
  name: z.string(),
});

export type RefundReason = z.infer<typeof refundReasonSchema>;

/** `POST /enrollments/:id/refund` body. */
export interface CreateRefundInput {
  ended_on: string;
  reason_item_id: string;
  amount: number;
  note: string | null;
}

/** The refund part of the end-enrollment form, kept by the dialog. */
export interface RefundFieldsValue {
  reason_item_id: string;
  /** Null until the owner edits it: the suggestion stands. */
  amount: number | null;
  note: string;
}

export type RefundFieldErrors = Partial<Record<keyof RefundFieldsValue, string>>;

export const emptyRefundFields: RefundFieldsValue = { reason_item_id: "", amount: null, note: "" };

/** The amount the form would send: the edited one, or the suggestion. */
export function refundAmount(value: RefundFieldsValue, preview: RefundPreview): number {
  return value.amount ?? preview.suggested_amount;
}

/**
 * What goes back to the family for `amount`: collected money above the
 * reduced total, never more than the reduction (`billing.refundPayout`).
 */
export function refundPayout(amount: number, paid: number, totalDue: number): number {
  return Math.min(amount, Math.max(paid - (totalDue - amount), 0));
}

/** The note is required when the amount leaves the suggestion or the end date is past. */
export function refundNoteRequired(value: RefundFieldsValue, preview: RefundPreview): boolean {
  return refundAmount(value, preview) !== preview.suggested_amount || preview.backdated;
}

/** Client checks matching the API's 422 rules; an empty object means valid. */
export function validateRefundFields(
  value: RefundFieldsValue,
  preview: RefundPreview,
): RefundFieldErrors {
  const errors: RefundFieldErrors = {};
  if (!value.reason_item_id) errors.reason_item_id = "Chọn lý do hoàn";
  const amount = refundAmount(value, preview);
  if (amount < 0 || amount > preview.max_amount) {
    errors.amount = `Số tiền hoàn từ 0 tới ${formatMoney(preview.max_amount)}`;
  }
  const note = value.note.trim();
  if (note.length > MAX_REFUND_NOTE) {
    errors.note = `Ghi chú tối đa ${MAX_REFUND_NOTE} ký tự`;
  } else if (note === "" && refundNoteRequired(value, preview)) {
    errors.note = preview.backdated
      ? "Ngày kết thúc đã qua: ghi rõ lý do"
      : "Số tiền khác gợi ý: ghi rõ lý do";
  }
  return errors;
}

/** The POST body for a valid form. */
export function toCreateRefundInput(
  value: RefundFieldsValue,
  preview: RefundPreview,
): CreateRefundInput {
  const note = value.note.trim();
  return {
    ended_on: preview.ended_on,
    reason_item_id: value.reason_item_id,
    amount: refundAmount(value, preview),
    note: note === "" ? null : note,
  };
}

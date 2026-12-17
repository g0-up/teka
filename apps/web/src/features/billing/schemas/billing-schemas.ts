import { z } from "zod";

import { refundSchema } from "@/features/tuition";

/**
 * `billing.PeriodResponse` (`apps/api/internal/features/billing/dto.go`).
 * `status` is `"open" | "closed"` (`docs/schema_design.sql:263`).
 */
export const periodSchema = z.object({
  id: z.string(),
  year: z.number().int(),
  month: z.number().int(),
  period_start: z.string(),
  period_end: z.string(),
  status: z.enum(["open", "closed"]),
  closed_at: z.string().nullable(),
});

export type Period = z.infer<typeof periodSchema>;

/**
 * `billing.PreviewLine` — one enrollment's class line inside a review row.
 * `class_id`/`present_count` come from the compute step's attendance tally,
 * not the persisted `invoice_lines` row. Lines with zero `billable_count`
 * and zero `absent_count` are already omitted server-side
 * (`buildPreviewResponse`'s doc comment), so every line here is meaningful.
 */
export const invoiceLineSchema = z.object({
  enrollment_id: z.string(),
  class_id: z.string(),
  class_name: z.string(),
  billable_count: z.number().int(),
  absent_count: z.number().int(),
  present_count: z.number().int(),
  unit_price: z.number().int(),
  amount: z.number().int(),
});

export type InvoiceLine = z.infer<typeof invoiceLineSchema>;

/**
 * `billing.PreviewInvoice` — one student's computed fee for the period,
 * shared by `GET .../preview` (read-only) and `POST .../draft` (persists).
 * `invoice_id` is null until draft has persisted it; the review screen calls
 * draft, so an authenticated review row always carries a real invoice id to
 * target with adjustments.
 */
export const reviewRowSchema = z.object({
  invoice_id: z.string().nullable(),
  student_id: z.string(),
  contact_id: z.string(),
  student_name: z.string(),
  contact_name: z.string(),
  lines: z.array(invoiceLineSchema),
  /** Deprecated and always 0 server-side; parsed only so an older payload still validates. */
  opening_balance: z.number().int().optional(),
  current_charge: z.number().int(),
  adjustment_total: z.number().int(),
  total_due: z.number().int(),
  /**
   * Live debt on the same teacher's earlier periods (negative = credit).
   * Shown beside `total_due`, never part of it. Defaults to 0 so a payload
   * from an older API, which never sent it, still validates.
   */
  prior_outstanding: z.number().int().default(0),
});

export type ReviewRow = z.infer<typeof reviewRowSchema>;

/**
 * `billing.PriorOnlyStudent` — a student who still owes (or holds a credit)
 * on the same teacher's earlier periods but has no fee this period, usually
 * one who has left. Not an invoice: nothing to adjust or close.
 */
export const priorOnlyStudentSchema = z.object({
  student_id: z.string(),
  contact_id: z.string(),
  student_name: z.string(),
  contact_name: z.string(),
  /** Positive is debt, negative is credit. */
  prior_outstanding: z.number().int(),
});

export type PriorOnlyStudent = z.infer<typeof priorOnlyStudentSchema>;

/** `billing.PreviewTotals` — the review screen's grand-total footer. */
export const reviewTotalsSchema = z.object({
  student_count: z.number().int(),
  /** Deprecated and always 0 server-side; parsed only so an older payload still validates. */
  total_opening: z.number().int().optional(),
  total_charge: z.number().int(),
  total_adjustment: z.number().int(),
  total_due: z.number().int(),
  /**
   * Every student's earlier debt: the rows' `prior_outstanding` plus the
   * `prior_only` students', so it matches what reminders ask for. Not part of
   * `total_due`. Defaults to 0 so a payload from an older API, which never
   * sent it, still validates.
   */
  total_prior_outstanding: z.number().int().default(0),
});

export type ReviewTotals = z.infer<typeof reviewTotalsSchema>;

/**
 * `billing.PreviewResponse` — the chốt sổ review payload. Neither the
 * period nor a `blocking_sessions` field is part of this shape server-side;
 * the review page fetches the period separately (`usePeriod`) and the
 * blocking gate separately (`useBlockingSessions`, the list
 * `GET /billing-periods/{id}/blocking-sessions` returns — the very sessions a
 * close would refuse).
 */
export const reviewSchema = z.object({
  invoices: z.array(reviewRowSchema),
  /** Defaults to empty so a payload from an older API, which never sent it, still validates. */
  prior_only: z.array(priorOnlyStudentSchema).default([]),
  totals: reviewTotalsSchema,
});

export type Review = z.infer<typeof reviewSchema>;

/**
 * `billing.UnconfirmedSession` — the shape of a 409 close-blocked response's
 * `unconfirmed_sessions` detail, a successful close's
 * `future_unconfirmed_sessions` warning, and each item of the close gate
 * (`GET /billing-periods/{id}/blocking-sessions`).
 */
export const unconfirmedSessionSchema = z.object({
  session_id: z.string(),
  class_id: z.string(),
  class_name: z.string(),
  session_date: z.string(),
  status: z.string(),
});

export type UnconfirmedSession = z.infer<typeof unconfirmedSessionSchema>;

/**
 * `billing.BlockingSessionsResponse` — the sessions that would refuse the
 * period's close right now. Unlike the dashboard's `GET /sessions/pending`
 * feed, it leaves out sessions a class tuition cycle covers (the cycle bills
 * those, so they never block a month). Empty when nothing blocks.
 */
export const blockingSessionsResponseSchema = z.object({
  items: z.array(unconfirmedSessionSchema),
});

/** `billing.CloseWarnings`. */
export const closeWarningsSchema = z.object({
  future_unconfirmed_sessions: z.array(unconfirmedSessionSchema),
});

/** `billing.CloseResponse` — `POST /billing-periods/:id/close`'s success payload. */
export const closeResponseSchema = z.object({
  period: periodSchema,
  issued_count: z.number().int(),
  voided_count: z.number().int(),
  total_due: z.number().int(),
  warnings: closeWarningsSchema,
});

export type CloseResponse = z.infer<typeof closeResponseSchema>;

/**
 * Client-side form validation for `POST /invoices/:id/adjustments`, mirroring
 * `billing.AdjustmentRequest`'s server rules exactly: `amount` is signed and
 * rejects zero (`AddAdjustment`'s `{"amount": "must not be zero"}`), `reason`
 * is required and length-bounded 3–500 runes (the `invoice_adjustments.reason`
 * non-blank CHECK, `docs/schema_design.sql:343,351`).
 */
export const adjustmentInputSchema = z.object({
  amount: z
    .number()
    .int()
    .refine((value) => value !== 0, "Số tiền không được bằng 0"),
  reason: z
    .string()
    .trim()
    .min(3, "Lý do phải có ít nhất 3 ký tự")
    .max(500, "Lý do tối đa 500 ký tự"),
});

export type AdjustmentInput = z.infer<typeof adjustmentInputSchema>;

export const adjustmentKinds = ["adjustment", "other_charge", "discount", "refund"] as const;

export type AdjustmentKind = (typeof adjustmentKinds)[number];

/**
 * `billing.AdjustmentResponse` — one row of the append-only adjustment audit
 * trail. `amount` is signed (a discount is stored negative); an other charge
 * also carries its pricing (`quantity` × `unit_amount`) and, when it came
 * from the catalog, the item it was priced from.
 */
export const adjustmentResponseSchema = z.object({
  id: z.string(),
  invoice_id: z.string(),
  kind: z.enum(adjustmentKinds),
  amount: z.number().int(),
  reason: z.string(),
  catalog_item_id: z.string().nullable(),
  quantity: z.number().int().nullable(),
  unit_amount: z.number().int().nullable(),
  source_session_id: z.string().nullable(),
  reverses_adjustment_id: z.string().nullable(),
  created_at: z.string(),
});

export type Adjustment = z.infer<typeof adjustmentResponseSchema>;

/**
 * Client-side rules for an other charge, mirroring `buildOtherCharge`: a
 * catalog charge is named by its item, a free-form one by a 1–100 character
 * name; the quantity is 1–99 and the unit price positive. The server prices
 * the row as quantity × unit.
 */
export const chargeFormSchema = z
  .object({
    catalog_item_id: z.string().nullable(),
    name: z.string().trim().max(100, "Tên khoản tối đa 100 ký tự"),
    quantity: z
      .number({ error: "Nhập số lượng" })
      .int("Số lượng phải là số nguyên")
      .min(1, "Số lượng từ 1 đến 99")
      .max(99, "Số lượng từ 1 đến 99"),
    unit_amount: z.number().int().positive("Nhập đơn giá lớn hơn 0"),
  })
  .refine((value) => value.catalog_item_id !== null || value.name.length > 0, {
    path: ["name"],
    message: "Nhập tên khoản",
  });

export type ChargeFormValues = z.infer<typeof chargeFormSchema>;

/** A discount is a positive amount off with a 3–500 character reason. */
export const discountFormSchema = z.object({
  amount: z.number().int().positive("Nhập số tiền giảm lớn hơn 0"),
  reason: z
    .string()
    .trim()
    .min(3, "Lý do phải có ít nhất 3 ký tự")
    .max(500, "Lý do tối đa 500 ký tự"),
});

export type DiscountFormValues = z.infer<typeof discountFormSchema>;

/** `POST /invoices/:id/adjustments` body, one variant per kind the page posts. */
export type AddAdjustmentInput =
  | { kind: "adjustment"; amount: number; reason: string }
  | { kind: "discount"; amount: number; reason: string }
  | {
      kind: "other_charge";
      catalog_item_id?: string;
      reason?: string;
      quantity: number;
      unit_amount: number;
    };

/** `billing.InvoiceDetailAdjustment`: an adjustment row with its state on the invoice. */
export const invoiceAdjustmentSchema = adjustmentResponseSchema.extend({
  reversed: z.boolean(),
  removable: z.boolean(),
});

export type InvoiceAdjustment = z.infer<typeof invoiceAdjustmentSchema>;

export const invoiceStatuses = ["draft", "issued", "partially_paid", "paid", "void"] as const;

export type InvoiceStatus = (typeof invoiceStatuses)[number];

/**
 * `billing.InvoiceDetailResponse` (`GET /invoices/:id`). `period.kind`
 * tells a class cycle invoice from a teacher-month one; `notice_state` is
 * null on a month invoice, which is never sent from this page.
 */
export const invoiceDetailSchema = z.object({
  id: z.string(),
  student_id: z.string(),
  student_name: z.string(),
  contact_id: z.string(),
  contact_name: z.string(),
  period: z.object({
    id: z.string(),
    kind: z.enum(["teacher_month", "class_cycle"]),
    label: z.string(),
    year: z.number().int().nullable(),
    month: z.number().int().nullable(),
    cycle_no: z.number().int().nullable(),
    class_id: z.string().nullable(),
    class_name: z.string().nullable(),
    period_start: z.string(),
    period_end: z.string(),
  }),
  status: z.enum(invoiceStatuses),
  due_on: z.string().nullable(),
  void_reason: z.string().nullable(),
  lines: z.array(
    z.object({
      id: z.string(),
      enrollment_id: z.string().nullable(),
      class_name: z.string(),
      billable_count: z.number().int(),
      absent_count: z.number().int(),
      unit_price: z.number().int(),
      amount: z.number().int(),
    }),
  ),
  adjustments: z.object({
    other_charge: z.array(invoiceAdjustmentSchema),
    discount: z.array(invoiceAdjustmentSchema),
    adjustment: z.array(invoiceAdjustmentSchema),
    refund: z.array(invoiceAdjustmentSchema),
  }),
  totals: z.object({
    tuition: z.number().int(),
    other_charges: z.number().int(),
    discounts: z.number().int(),
    adjustments: z.number().int(),
    refunds: z.number().int(),
    adjustment_total: z.number().int(),
    total_due: z.number().int(),
    paid: z.number().int(),
    outstanding: z.number().int(),
  }),
  can_edit: z.boolean(),
  can_issue: z.boolean(),
  can_discard: z.boolean(),
  notice_state: z.enum(["not_sent", "sent", "changed_after_send"]).nullable(),
  /** Every refund of the invoice, cancelled ones included; `[]` on a month invoice. */
  refunds: z.array(refundSchema),
});

export type InvoiceDetail = z.infer<typeof invoiceDetailSchema>;

/** `billing.RemoveAdjustmentResponse`: a draft deletes the row, an issued invoice reverses it. */
export const removeAdjustmentResponseSchema = z.object({
  mode: z.enum(["deleted", "reversed"]),
  reversal: adjustmentResponseSchema.nullable().optional(),
});

export type RemoveAdjustmentResponse = z.infer<typeof removeAdjustmentResponseSchema>;

/** `billing.CatalogItemResponse` of the other-charge kind. */
export const catalogItemSchema = z.object({
  id: z.string(),
  kind: z.enum(["other_charge", "refund_reason"]),
  name: z.string(),
  default_amount: z.number().int().nullable(),
});

export type CatalogItem = z.infer<typeof catalogItemSchema>;

/** `payments.InvoicePaymentResponse` — one allocation of a payment to this invoice. */
export const invoicePaymentSchema = z.object({
  allocation_id: z.string(),
  payment_id: z.string(),
  amount: z.number().int(),
  received_on: z.string(),
  method: z.enum(["cash", "transfer", "other"]),
  reference_code: z.string().nullable(),
  allocated_by: z.enum(["auto", "manual"]),
  allocated_at: z.string(),
  recorded_by: z.string().nullable(),
  recorded_by_name: z.string().nullable(),
  is_reversal: z.boolean(),
  reverses_payment_id: z.string().nullable(),
  reversed: z.boolean(),
  reversed_at: z.string().nullable(),
  /**
   * `refund` is money paid back to the family. `amount` is signed as it
   * moves the invoice's paid figure: a refund payout and a receipt's
   * reversal are negative, a payout's reversal positive.
   */
  kind: z.enum(["receipt", "refund"]),
});

export type InvoicePayment = z.infer<typeof invoicePaymentSchema>;

export const invoicePaymentsSchema = z.object({ items: z.array(invoicePaymentSchema) });

/** `payments.ReverseRequest`: the reason is required, 3–1000 characters. */
export const reversePaymentSchema = z.object({
  reason: z
    .string()
    .trim()
    .min(3, "Lý do phải có ít nhất 3 ký tự")
    .max(1000, "Lý do tối đa 1000 ký tự"),
});

export type ReversePaymentValues = z.infer<typeof reversePaymentSchema>;

/** `notifications.NoticePreviewResponse` — the parent message exactly as it would be sent. */
export const noticePreviewSchema = z.object({
  invoice_id: z.string(),
  contact_id: z.string(),
  text: z.string(),
  char_count: z.number().int(),
  max_length: z.number().int(),
  // Optional lines dropped to fit, in drop order: "contact", "thanks", "greeting".
  trimmed: z.array(z.string()),
  too_long: z.boolean(),
  longest_charges: z.array(z.string()),
  total_due: z.number().int(),
  amount_to_pay: z.number().int(),
  due_on: z.string().nullable(),
});

export type NoticePreview = z.infer<typeof noticePreviewSchema>;

/** `notifications.BulkSendRow` — the fields the one-invoice send shows. */
export const noticeSendRowSchema = z.object({
  notification_id: z.string(),
  contact_id: z.string(),
  contact_name: z.string(),
  channel: z.enum(["zalo_manual", "zalo_zns", "sms", "zalo_personal"]),
  status: z.enum(["queued", "sent", "delivered", "failed"]),
  message_text: z.string(),
});

export type NoticeSendRow = z.infer<typeof noticeSendRowSchema>;

/** `notifications.BulkSendResponse` for a send narrowed to one contact of one class. */
export const noticeSendResponseSchema = z.object({
  queued_count: z.number().int(),
  personal_queued_count: z.number().int(),
  rows: z.array(noticeSendRowSchema),
});

export type NoticeSendResponse = z.infer<typeof noticeSendResponseSchema>;

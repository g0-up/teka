import {
  noticePreviewSchema,
  noticeSendResponseSchema,
  type NoticePreview,
  type NoticeSendResponse,
} from "@/features/billing";
import { apiClient } from "@/lib/api/client";
import { parseArray, parseData, parseList, type Paginated } from "@/lib/api/envelope";

import type {
  ListClassCollectionsParams,
  ListContactCollectionsParams,
  ListOutstandingParams,
} from "../types/collections-types";
import {
  classCollectionRowSchema,
  collectionCycleSchema,
  collectionPeriodSchema,
  collectionsSummarySchema,
  contactBalanceRowSchema,
  outstandingRowSchema,
  paymentResponseSchema,
  type ClassCollectionRow,
  type CollectionCycle,
  type CollectionPeriod,
  type CollectionsSummary,
  type ContactBalanceRow,
  type OutstandingRow,
  type PaymentResponse,
  type ReallocateInput,
  type RecordPaymentInput,
} from "../schemas/collections-schemas";

/**
 * `GET /billing-periods/:id/collections?view=contact` (default view) —
 * `apps/api/internal/features/collections/handler.go`. One row per family.
 */
export async function listContactCollections(
  periodId: string,
  params: ListContactCollectionsParams = {},
): Promise<Paginated<ContactBalanceRow>> {
  const res = await apiClient.get<unknown>(`/billing-periods/${periodId}/collections`, {
    params: { view: "contact", ...params },
  });
  return parseList(contactBalanceRowSchema, res.data);
}

/**
 * `GET /billing-periods/:id/collections?view=class&class_id=` — `class_id` is
 * required server-side; the service returns a 422 without it.
 */
export async function listClassCollections(
  periodId: string,
  params: ListClassCollectionsParams,
): Promise<Paginated<ClassCollectionRow>> {
  const res = await apiClient.get<unknown>(`/billing-periods/${periodId}/collections`, {
    params: { view: "class", ...params },
  });
  return parseList(classCollectionRowSchema, res.data);
}

/** `GET /billing-periods/:id/collections/summary` — unfiltered period totals. */
export async function getCollectionsSummary(periodId: string): Promise<CollectionsSummary> {
  const res = await apiClient.get<unknown>(`/billing-periods/${periodId}/collections/summary`);
  return parseData(collectionsSummarySchema, res.data);
}

/**
 * `POST /payments` (`apps/api/internal/features/payments/handler.go`). There
 * is no separate preview endpoint: recording always allocates — to
 * `target_invoice_id` first when given, then oldest debt first — and returns
 * the resulting split on this same response, which the inline form shows
 * before the teacher optionally overrides it with `reallocatePayment`.
 */
export async function recordPayment(input: RecordPaymentInput): Promise<PaymentResponse> {
  const res = await apiClient.post<unknown>("/payments", input);
  return parseData(paymentResponseSchema, res.data);
}

/**
 * `PUT /payments/:id/allocations` — a teacher's manual override of the
 * default split. Every line's `allocated_by` flips to `"manual"` server-side.
 */
export async function reallocatePayment(
  paymentId: string,
  input: ReallocateInput,
): Promise<PaymentResponse> {
  const res = await apiClient.put<unknown>(`/payments/${paymentId}/allocations`, input);
  return parseData(paymentResponseSchema, res.data);
}

/** `GET /payments/:id` — one payment with its current split; needs `payments.read`. */
export async function getPayment(paymentId: string): Promise<PaymentResponse> {
  const res = await apiClient.get<unknown>(`/payments/${paymentId}`);
  return parseData(paymentResponseSchema, res.data);
}

/**
 * `GET /collections/outstanding` — issued invoices with money left across
 * every period, overdue first. A caller outside the cycle gate gets only
 * their own month rows.
 */
export async function listOutstanding(
  params: ListOutstandingParams,
): Promise<Paginated<OutstandingRow>> {
  const { overdue, ...rest } = params;
  const res = await apiClient.get<unknown>("/collections/outstanding", {
    params: { ...rest, ...(overdue === undefined ? {} : { overdue: String(overdue) }) },
  });
  return parseList(outstandingRowSchema, res.data);
}

/** `GET /collections/cycles` — owner and `billing.view_all` only; 404 to everyone else. */
export async function listCollectionCycles(): Promise<CollectionCycle[]> {
  const res = await apiClient.get<unknown>("/collections/cycles");
  return parseArray(collectionCycleSchema, res.data);
}

/** `GET /billing-periods` — the month periods the caller may read, newest first. */
export async function listCollectionPeriods(): Promise<CollectionPeriod[]> {
  const res = await apiClient.get<unknown>("/billing-periods", {
    params: { per_page: 100, sort: "-period_start" },
  });
  return parseList(collectionPeriodSchema, res.data).items;
}

/** `GET /invoices/:id/notice-preview?purpose=reminder` — the reminder exactly as it would go out. */
export async function getReminderPreview(invoiceId: string): Promise<NoticePreview> {
  const res = await apiClient.get<unknown>(`/invoices/${invoiceId}/notice-preview`, {
    params: { purpose: "reminder" },
  });
  return parseData(noticePreviewSchema, res.data);
}

export interface SendReminderInput {
  /** The cycle the invoice belongs to. */
  periodId: string;
  classId: string;
  contactId: string;
  channel: "zalo_manual" | "zalo_personal";
}

/**
 * `POST /billing-periods/:id/notifications/bulk` with `purpose=reminder`,
 * narrowed to one contact of one class. Only cycle periods accept
 * `contact_ids`; a month reminder still goes through the notifications page.
 */
export async function sendReminder(input: SendReminderInput): Promise<NoticeSendResponse> {
  const res = await apiClient.post<unknown>(
    `/billing-periods/${input.periodId}/notifications/bulk`,
    {
      purpose: "reminder",
      channel: input.channel,
      class_id: input.classId,
      contact_ids: [input.contactId],
    },
  );
  return parseData(noticeSendResponseSchema, res.data);
}

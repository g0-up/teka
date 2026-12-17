import { apiClient } from "@/lib/api/client";
import { parseArray, parseData } from "@/lib/api/envelope";

import {
  adjustmentResponseSchema,
  catalogItemSchema,
  invoiceDetailSchema,
  invoicePaymentsSchema,
  noticePreviewSchema,
  noticeSendResponseSchema,
  removeAdjustmentResponseSchema,
  type AddAdjustmentInput,
  type Adjustment,
  type CatalogItem,
  type InvoiceDetail,
  type InvoicePayment,
  type NoticePreview,
  type NoticeSendResponse,
  type RemoveAdjustmentResponse,
} from "../schemas/billing-schemas";

/** `GET /invoices/:id` — 404 when the caller may not read the invoice. */
export async function getInvoice(invoiceId: string): Promise<InvoiceDetail> {
  const res = await apiClient.get<unknown>(`/invoices/${invoiceId}`);
  return parseData(invoiceDetailSchema, res.data);
}

/** `POST /invoices/:id/adjustments` — a new row, whatever the invoice's status. */
export async function addInvoiceAdjustment(
  invoiceId: string,
  input: AddAdjustmentInput,
): Promise<Adjustment> {
  const res = await apiClient.post<unknown>(`/invoices/${invoiceId}/adjustments`, input);
  return parseData(adjustmentResponseSchema, res.data);
}

/**
 * `DELETE /invoices/:id/adjustments/:adjustmentId` — a draft drops the row,
 * an issued invoice keeps it and posts the opposite-sign row.
 */
export async function removeInvoiceAdjustment(
  invoiceId: string,
  adjustmentId: string,
): Promise<RemoveAdjustmentResponse> {
  const res = await apiClient.delete<unknown>(`/invoices/${invoiceId}/adjustments/${adjustmentId}`);
  return parseData(removeAdjustmentResponseSchema, res.data);
}

/** `POST /invoices/:id/issue` — a draft cycle invoice with a due date becomes owed. */
export async function issueInvoice(invoiceId: string): Promise<void> {
  await apiClient.post(`/invoices/${invoiceId}/issue`);
}

/** `PATCH /invoices/:id/due-date` — `dueOn` is `YYYY-MM-DD`. */
export async function setInvoiceDueDate(invoiceId: string, dueOn: string): Promise<void> {
  await apiClient.patch(`/invoices/${invoiceId}/due-date`, { due_on: dueOn });
}

/** `DELETE /invoices/:id` — deletes a draft cycle invoice and its line. */
export async function discardInvoice(invoiceId: string): Promise<void> {
  await apiClient.delete(`/invoices/${invoiceId}`);
}

/** `GET /invoices/:id/notice-preview?purpose=statements` — the parent message as it would go out. */
export async function getInvoiceNoticePreview(invoiceId: string): Promise<NoticePreview> {
  const res = await apiClient.get<unknown>(`/invoices/${invoiceId}/notice-preview`, {
    params: { purpose: "statements" },
  });
  return parseData(noticePreviewSchema, res.data);
}

export interface SendInvoiceNoticeInput {
  periodId: string;
  classId: string;
  contactId: string;
  channel: "zalo_manual" | "zalo_personal";
}

/**
 * The class statement for one contact: `POST /billing-periods/:id/notifications/bulk`
 * narrowed by `class_id` and `contact_ids`. A `zalo_personal` send queues an
 * automatic run; a `zalo_manual` row comes back with the text to copy.
 */
export async function sendInvoiceNotice(
  input: SendInvoiceNoticeInput,
): Promise<NoticeSendResponse> {
  const res = await apiClient.post<unknown>(
    `/billing-periods/${input.periodId}/notifications/bulk`,
    {
      purpose: "statements",
      channel: input.channel,
      class_id: input.classId,
      contact_ids: [input.contactId],
    },
  );
  return parseData(noticeSendResponseSchema, res.data);
}

/** `POST /notifications/mark-sent` — records copy-pasted notices as sent. */
export async function markNoticesSent(ids: readonly string[]): Promise<void> {
  await apiClient.post("/notifications/mark-sent", { ids });
}

/** `GET /invoices/:id/payments` — every allocation to the invoice, reversals included. */
export async function getInvoicePayments(invoiceId: string): Promise<InvoicePayment[]> {
  const res = await apiClient.get<unknown>(`/invoices/${invoiceId}/payments`);
  return parseData(invoicePaymentsSchema, res.data).items;
}

/** `POST /payments/:id/reverse` — posts the opposite-sign payment; the original stays. */
export async function reversePayment(paymentId: string, reason: string): Promise<void> {
  await apiClient.post(`/payments/${paymentId}/reverse`, { reason });
}

/** `GET /billing-catalog?kind=other_charge` — the center's quick-add charges. */
export async function getChargeCatalog(): Promise<CatalogItem[]> {
  const res = await apiClient.get<unknown>("/billing-catalog", {
    params: { kind: "other_charge" },
  });
  return parseArray(catalogItemSchema, res.data);
}

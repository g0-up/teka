import { apiClient } from "@/lib/api/client";
import { parseArray, parseData } from "@/lib/api/envelope";

import {
  refundPreviewSchema,
  refundReasonSchema,
  refundResultSchema,
  type CreateRefundInput,
  type RefundPreview,
  type RefundReason,
  type RefundResult,
} from "../schemas/refund-schemas";

/**
 * `GET /enrollments/:id/refund-preview` — owner only. An empty `endedOn`
 * asks for the stored end date, or today while the enrollment runs.
 */
export async function getRefundPreview(
  enrollmentId: string,
  endedOn: string,
): Promise<RefundPreview> {
  const response = await apiClient.get(`/enrollments/${enrollmentId}/refund-preview`, {
    params: endedOn ? { ended_on: endedOn } : undefined,
  });
  return parseData(refundPreviewSchema, response.data);
}

/** `POST /enrollments/:id/refund` — ends the enrollment, reduces the invoice and records any payout. */
export async function createRefund(
  enrollmentId: string,
  input: CreateRefundInput,
): Promise<RefundResult> {
  const response = await apiClient.post(`/enrollments/${enrollmentId}/refund`, input);
  return parseData(refundResultSchema, response.data);
}

/** `POST /refunds/:id/payout` — records the payout again after the previous one was reversed. */
export async function recordRefundPayout(refundId: string): Promise<RefundResult> {
  const response = await apiClient.post(`/refunds/${refundId}/payout`);
  return parseData(refundResultSchema, response.data);
}

/** `POST /refunds/:id/cancel` — puts the reduction back; the enrollment stays ended. */
export async function cancelRefund(refundId: string): Promise<RefundResult> {
  const response = await apiClient.post(`/refunds/${refundId}/cancel`);
  return parseData(refundResultSchema, response.data);
}

/** `GET /billing-catalog?kind=refund_reason` — the reasons a refund may name. */
export async function getRefundReasons(): Promise<RefundReason[]> {
  const response = await apiClient.get("/billing-catalog", { params: { kind: "refund_reason" } });
  return parseArray(refundReasonSchema, response.data);
}

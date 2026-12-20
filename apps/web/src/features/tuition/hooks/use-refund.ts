import {
  keepPreviousData,
  skipToken,
  useMutation,
  useQuery,
  useQueryClient,
  type QueryClient,
} from "@tanstack/react-query";

import { useDebouncedValue } from "@/lib/hooks/use-debounced-value";

import {
  cancelRefund,
  createRefund,
  getRefundPreview,
  getRefundReasons,
  recordRefundPayout,
} from "../api/refunds-api";
import type { CreateRefundInput, RefundResult } from "../schemas/refund-schemas";
import { PREVIEW_DEBOUNCE_MS, tuitionKeys } from "./use-tuition";

/**
 * Cache prefixes of the features a refund changes. This feature imports no
 * other feature, so their keys are matched by literal prefix: the invoice
 * (its payment history sits under it), the month review rows, the
 * collections screens, and the roster lists and details showing the
 * enrollment and the class, and the class sessions roster.
 */
const BILLING_REVIEWS_PREFIX = ["billing", "review"] as const;
const COLLECTIONS_PREFIX = ["collections"] as const;
const ROSTER_PREFIXES = [
  ["roster", "enrollments"],
  ["roster", "students"],
  ["roster", "classes"],
  ["attendance", "sessions"],
] as const;

/** The refund reasons catalog, under the key every catalog write invalidates. */
const refundReasonsKey = ["billing-catalog", "list", "refund_reason"] as const;

function invoiceKey(invoiceId: string) {
  return ["billing", "invoice", invoiceId] as const;
}

/** Refreshes every view a refund write moves. Cycles cover the refund preview too. */
function invalidateRefundViews(queryClient: QueryClient, invoiceId: string): void {
  for (const queryKey of [
    invoiceKey(invoiceId),
    BILLING_REVIEWS_PREFIX,
    tuitionKeys.cycles(),
    COLLECTIONS_PREFIX,
    ...ROSTER_PREFIXES,
  ]) {
    void queryClient.invalidateQueries({ queryKey });
  }
}

/**
 * What a refund ending the enrollment on `endedOn` would write, settled for
 * the typing delay. Null (not a cycle class, not the owner, the refund not
 * chosen) asks nothing. The key sits under the cycles prefix, so deleting
 * the draft invoice the API refused on asks again.
 */
export function useRefundPreview(enrollmentId: string, endedOn: string | null) {
  const settled = useDebouncedValue(endedOn, PREVIEW_DEBOUNCE_MS);
  return useQuery({
    queryKey: tuitionKeys.refundPreview(enrollmentId, settled ?? ""),
    queryFn: settled === null ? skipToken : () => getRefundPreview(enrollmentId, settled),
    placeholderData: keepPreviousData,
  });
}

/** The center's live refund reasons; owner only, so `enabled` is false for anyone else. */
export function useRefundReasons(enabled: boolean) {
  return useQuery({
    queryKey: refundReasonsKey,
    queryFn: enabled ? getRefundReasons : skipToken,
    staleTime: 60_000,
  });
}

/** `POST /enrollments/:id/refund`: one write ends the enrollment and refunds. */
export function useCreateRefund(enrollmentId: string) {
  const queryClient = useQueryClient();
  return useMutation<RefundResult, Error, CreateRefundInput>({
    mutationFn: (input) => createRefund(enrollmentId, input),
    onSuccess: (result) => invalidateRefundViews(queryClient, result.invoice.id),
  });
}

/**
 * The owner's actions on a refund shown on its invoice. Every outcome
 * refreshes the invoice: a 409 means the page is behind the server.
 */
export function useRecordRefundPayout(invoiceId: string) {
  const queryClient = useQueryClient();
  return useMutation<RefundResult, Error, string>({
    mutationFn: recordRefundPayout,
    onSettled: () => invalidateRefundViews(queryClient, invoiceId),
  });
}

export function useCancelRefund(invoiceId: string) {
  const queryClient = useQueryClient();
  return useMutation<RefundResult, Error, string>({
    mutationFn: cancelRefund,
    onSettled: () => invalidateRefundViews(queryClient, invoiceId),
  });
}

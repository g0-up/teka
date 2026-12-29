import {
  keepPreviousData,
  skipToken,
  useMutation,
  useQuery,
  useQueryClient,
  type QueryClient,
} from "@tanstack/react-query";

import { billingKeys } from "@/features/billing";
import { tuitionKeys } from "@/features/tuition";

import {
  getCollectionsSummary,
  getPayment,
  getReminderPreview,
  listClassCollections,
  listContactCollections,
  recordPayment,
  reallocatePayment,
  sendReminder,
  type SendReminderInput,
} from "../api/collections-api";
import type { ReallocateInput, RecordPaymentInput } from "../schemas/collections-schemas";
import type {
  ListClassCollectionsParams,
  ListContactCollectionsParams,
  ListOutstandingParams,
} from "../types/collections-types";
import { notificationsKeys } from "./use-notifications";

/**
 * Query key factory for the collections domain (both collection views and
 * the summary bar). Kept in one place so payment mutations can invalidate
 * every dependent query without importing across hook files.
 */
export const collectionsKeys = {
  all: ["collections"] as const,
  /**
   * Payment writes invalidate this prefix, which also covers roster's
   * month-wide family balances (`contactBalancesKeys.monthly`, kept under
   * `["collections", "list", "monthly-balances", ...]`), so the Phụ huynh page
   * refreshes without collections importing roster's key factory.
   */
  lists: () => [...collectionsKeys.all, "list"] as const,
  contactList: (periodId: string, params: ListContactCollectionsParams) =>
    [...collectionsKeys.lists(), "contact", periodId, params] as const,
  classList: (periodId: string, params: ListClassCollectionsParams) =>
    [...collectionsKeys.lists(), "class", periodId, params] as const,
  summaries: () => [...collectionsKeys.all, "summary"] as const,
  summary: (periodId: string) => [...collectionsKeys.summaries(), periodId] as const,
  outstanding: (params: ListOutstandingParams) =>
    [...collectionsKeys.all, "outstanding", params] as const,
  cycles: () => [...collectionsKeys.all, "cycles"] as const,
  periods: () => [...collectionsKeys.all, "periods"] as const,
  payment: (paymentId: string) => [...collectionsKeys.all, "payment", paymentId] as const,
  reminderPreview: (invoiceId: string) =>
    [...collectionsKeys.all, "reminder-preview", invoiceId] as const,
};

export function useContactCollectionsList(
  periodId: string | undefined,
  params: ListContactCollectionsParams = {},
) {
  return useQuery({
    queryKey: collectionsKeys.contactList(periodId ?? "", params),
    queryFn: () => listContactCollections(periodId!, params),
    enabled: Boolean(periodId),
    placeholderData: keepPreviousData,
  });
}

export function useClassCollectionsList(
  periodId: string | undefined,
  params: Omit<ListClassCollectionsParams, "class_id"> & { class_id?: string },
) {
  const classId = params.class_id;
  return useQuery({
    queryKey: collectionsKeys.classList(periodId ?? "", { ...params, class_id: classId ?? "" }),
    queryFn: () => listClassCollections(periodId!, { ...params, class_id: classId! }),
    enabled: Boolean(periodId) && Boolean(classId),
    placeholderData: keepPreviousData,
  });
}

export function useCollectionsSummary(periodId: string | undefined) {
  return useQuery({
    queryKey: collectionsKeys.summary(periodId ?? ""),
    queryFn: () => getCollectionsSummary(periodId!),
    enabled: Boolean(periodId),
  });
}

/**
 * Every view one payment, cancelled session or new cycle can move: the
 * collections screens (all periods — a payment without a target walks the
 * contact's invoices oldest first, across months and cycles), the cycle
 * reads of tuition, the invoice pages and the month review. Payment, cancel
 * and next-cycle success paths all go through here.
 */
export function invalidateCollectionViews(queryClient: QueryClient): void {
  void queryClient.invalidateQueries({ queryKey: collectionsKeys.all });
  void queryClient.invalidateQueries({ queryKey: tuitionKeys.cycles() });
  void queryClient.invalidateQueries({ queryKey: billingKeys.invoices() });
  void queryClient.invalidateQueries({ queryKey: billingKeys.reviews() });
}

/** Calls `invalidateCollectionViews` with the provider's client. */
export function useInvalidateCollectionViews(): () => void {
  const queryClient = useQueryClient();
  return () => invalidateCollectionViews(queryClient);
}

/**
 * Records a payment. The response already carries the server's split — the
 * target first when given, then oldest debt first — so the inline form shows
 * it and the teacher can correct it through `useReallocatePayment`.
 */
export function useRecordPayment() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (input: RecordPaymentInput) => recordPayment(input),
    onSuccess: () => invalidateCollectionViews(queryClient),
  });
}

export function useReallocatePayment() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: ({ paymentId, input }: { paymentId: string; input: ReallocateInput }) =>
      reallocatePayment(paymentId, input),
    onSuccess: (payment) => {
      queryClient.setQueryData(collectionsKeys.payment(payment.id), payment);
      invalidateCollectionViews(queryClient);
    },
  });
}

/** One payment with its current split, for reallocation from the history; null asks nothing. */
export function usePayment(paymentId: string | null) {
  return useQuery({
    queryKey: collectionsKeys.payment(paymentId ?? ""),
    queryFn: paymentId ? () => getPayment(paymentId) : skipToken,
  });
}

/** The reminder text for one cycle invoice; disabled until the dialog opens. */
export function useReminderPreview(invoiceId: string, enabled: boolean) {
  return useQuery({
    queryKey: collectionsKeys.reminderPreview(invoiceId),
    queryFn: enabled ? () => getReminderPreview(invoiceId) : skipToken,
  });
}

export function useSendReminder() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (input: SendReminderInput) => sendReminder(input),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: collectionsKeys.all });
      void queryClient.invalidateQueries({ queryKey: notificationsKeys.all });
    },
  });
}

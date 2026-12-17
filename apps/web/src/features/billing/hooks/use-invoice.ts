import { useMutation, useQuery, useQueryClient, type QueryClient } from "@tanstack/react-query";

import { tuitionKeys } from "@/features/tuition";

import {
  addInvoiceAdjustment,
  discardInvoice,
  getInvoice,
  getInvoiceNoticePreview,
  getInvoicePayments,
  issueInvoice,
  markNoticesSent,
  removeInvoiceAdjustment,
  reversePayment,
  sendInvoiceNotice,
  setInvoiceDueDate,
  type SendInvoiceNoticeInput,
} from "../api/invoice-api";
import type { AddAdjustmentInput } from "../schemas/billing-schemas";
import { billingKeys } from "./use-billing";

/**
 * Collections and notifications screens show invoice totals and notice
 * states. Their prefixes are matched as literals: collections imports
 * billing, so importing its key factory here would close a cycle.
 */
const COLLECTIONS_PREFIX = ["collections"] as const;
const NOTIFICATIONS_PREFIX = ["notifications"] as const;

/**
 * Every view that shows this invoice's money: the invoice itself (its
 * payments and notice preview sit under its key), the month review rows,
 * the class's cycle roster and the collections screens.
 */
function invalidateInvoiceViews(queryClient: QueryClient, invoiceId: string): void {
  void queryClient.invalidateQueries({ queryKey: billingKeys.invoice(invoiceId) });
  void queryClient.invalidateQueries({ queryKey: billingKeys.reviews() });
  void queryClient.invalidateQueries({ queryKey: tuitionKeys.cycles() });
  void queryClient.invalidateQueries({ queryKey: COLLECTIONS_PREFIX });
}

export function useInvoice(invoiceId: string, enabled = true) {
  return useQuery({
    queryKey: billingKeys.invoice(invoiceId),
    queryFn: () => getInvoice(invoiceId),
    enabled: enabled && invoiceId !== "",
  });
}

/** The invoice's payment allocations; needs `payments.list`. */
export function useInvoicePayments(invoiceId: string, enabled: boolean) {
  return useQuery({
    queryKey: billingKeys.invoicePayments(invoiceId),
    queryFn: () => getInvoicePayments(invoiceId),
    enabled: enabled && invoiceId !== "",
  });
}

/** The parent message of a cycle invoice exactly as it would be sent. */
export function useInvoiceNoticePreview(invoiceId: string, enabled: boolean) {
  return useQuery({
    queryKey: billingKeys.invoiceNoticePreview(invoiceId),
    queryFn: () => getInvoiceNoticePreview(invoiceId),
    enabled: enabled && invoiceId !== "",
  });
}

export function useAddInvoiceAdjustment(invoiceId: string) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (input: AddAdjustmentInput) => addInvoiceAdjustment(invoiceId, input),
    onSuccess: () => invalidateInvoiceViews(queryClient, invoiceId),
  });
}

export function useRemoveInvoiceAdjustment(invoiceId: string) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (adjustmentId: string) => removeInvoiceAdjustment(invoiceId, adjustmentId),
    onSuccess: () => invalidateInvoiceViews(queryClient, invoiceId),
  });
}

export function useSetInvoiceDueDate(invoiceId: string) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (dueOn: string) => setInvoiceDueDate(invoiceId, dueOn),
    onSuccess: () => invalidateInvoiceViews(queryClient, invoiceId),
  });
}

export function useIssueInvoice(invoiceId: string) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: () => issueInvoice(invoiceId),
    onSuccess: () => invalidateInvoiceViews(queryClient, invoiceId),
  });
}

/** Deleting a draft leaves nothing to refetch at its key, so the entry is dropped. */
export function useDiscardInvoice(invoiceId: string) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: () => discardInvoice(invoiceId),
    onSuccess: () => {
      queryClient.removeQueries({ queryKey: billingKeys.invoice(invoiceId) });
      void queryClient.invalidateQueries({ queryKey: billingKeys.reviews() });
      void queryClient.invalidateQueries({ queryKey: tuitionKeys.cycles() });
      void queryClient.invalidateQueries({ queryKey: COLLECTIONS_PREFIX });
    },
  });
}

export function useSendInvoiceNotice(invoiceId: string) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (input: SendInvoiceNoticeInput) => sendInvoiceNotice(input),
    onSuccess: () => {
      invalidateInvoiceViews(queryClient, invoiceId);
      void queryClient.invalidateQueries({ queryKey: NOTIFICATIONS_PREFIX });
    },
  });
}

/** A copy-pasted notice counts toward the invoice's notice state once marked sent. */
export function useMarkNoticesSent(invoiceId: string) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (ids: readonly string[]) => markNoticesSent(ids),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: billingKeys.invoice(invoiceId) });
      void queryClient.invalidateQueries({ queryKey: COLLECTIONS_PREFIX });
      void queryClient.invalidateQueries({ queryKey: NOTIFICATIONS_PREFIX });
    },
  });
}

export interface ReversePaymentInput {
  paymentId: string;
  reason: string;
}

export function useReversePayment(invoiceId: string) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: ({ paymentId, reason }: ReversePaymentInput) => reversePayment(paymentId, reason),
    onSuccess: () => invalidateInvoiceViews(queryClient, invoiceId),
  });
}

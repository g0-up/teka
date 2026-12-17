// Public surface of the billing feature. Other features import ONLY from
// here; routes.tsx stays a separate entry so the router can mount pages
// without pulling them into every consumer's chunk.
export {
  billingKeys,
  useBlockingSessions,
  useClosePeriod,
  useCurrentPeriod,
  useOpenPeriodFor,
  usePeriod,
  usePeriods,
  useReview,
} from "./hooks/use-billing";
export {
  useAddInvoiceAdjustment,
  useDiscardInvoice,
  useInvoice,
  useInvoiceNoticePreview,
  useInvoicePayments,
  useIssueInvoice,
  useMarkNoticesSent,
  useRemoveInvoiceAdjustment,
  useReversePayment,
  useSendInvoiceNotice,
  useSetInvoiceDueDate,
} from "./hooks/use-invoice";
export type { ReversePaymentInput } from "./hooks/use-invoice";
export type { SendInvoiceNoticeInput } from "./api/invoice-api";
export { chargeCatalogKey, useChargeCatalog } from "./hooks/use-catalog-items";
export { MessagePreview } from "./components/message-preview";
export type { MessagePreviewProps } from "./components/message-preview";
export { invoiceErrorMessage } from "./lib/invoice-errors";
export { invoiceStatusMeta } from "./lib/invoice-status";
export type { InvoiceStatusMeta } from "./lib/invoice-status";

export {
  adjustmentInputSchema,
  adjustmentResponseSchema,
  catalogItemSchema,
  closeResponseSchema,
  invoiceAdjustmentSchema,
  invoiceDetailSchema,
  invoicePaymentSchema,
  noticePreviewSchema,
  noticeSendResponseSchema,
  invoiceLineSchema,
  periodSchema,
  reviewRowSchema,
  reviewSchema,
  reviewTotalsSchema,
} from "./schemas/billing-schemas";
export type {
  Adjustment,
  AdjustmentInput,
  AdjustmentKind,
  AddAdjustmentInput,
  CatalogItem,
  CloseResponse,
  InvoiceAdjustment,
  InvoiceDetail,
  InvoicePayment,
  InvoiceStatus,
  NoticePreview,
  NoticeSendResponse,
  NoticeSendRow,
  InvoiceLine,
  Period,
  Review,
  ReviewRow,
  ReviewTotals,
  UnconfirmedSession,
} from "./schemas/billing-schemas";

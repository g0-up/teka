// Public surface of the collections feature. Other features import ONLY
// from here; `routes.tsx` stays a separate entry so the router can mount
// pages without pulling them into every consumer's chunk.
export {
  collectionsKeys,
  invalidateCollectionViews,
  useClassCollectionsList,
  useCollectionsSummary,
  useContactCollectionsList,
  useInvalidateCollectionViews,
  usePayment,
  useReallocatePayment,
  useRecordPayment,
  useReminderPreview,
  useSendReminder,
} from "./hooks/use-collections";
export { endingSoonCycles, useCollectionCycles } from "./hooks/use-collection-cycles";
export { useCollectionPeriods, useOutstanding } from "./hooks/use-outstanding";
export {
  notificationsKeys,
  useBulkSendNotifications,
  useMarkNotificationsSent,
  useNotificationsList,
} from "./hooks/use-notifications";

export {
  allocatedBySchema,
  allocationResponseSchema,
  bulkSendInputSchema,
  bulkSendResponseSchema,
  bulkSendRowSchema,
  classCollectionRowSchema,
  collectionCycleSchema,
  collectionPeriodSchema,
  collectionsSummarySchema,
  contactBalanceRowSchema,
  contactChildInvoiceRowSchema,
  invoiceKindSchema,
  noticeStateSchema,
  notificationChannelSchema,
  notificationPurposeSchema,
  notificationRowSchema,
  notificationStatusSchema,
  outstandingRowSchema,
  paymentMethodSchema,
  paymentResponseSchema,
  paymentStatusSchema,
  reallocateInputSchema,
  recordPaymentInputSchema,
} from "./schemas/collections-schemas";
export type {
  AllocatedBy,
  AllocationResponse,
  BulkSendInput,
  BulkSendResponse,
  BulkSendRow,
  ClassCollectionRow,
  CollectionCycle,
  CollectionPeriod,
  CollectionsSummary,
  ContactBalanceRow,
  ContactChildInvoiceRow,
  InvoiceKind,
  NoticeState,
  NotificationChannel,
  NotificationPurpose,
  NotificationRow,
  NotificationStatus,
  OutstandingRow,
  PaymentMethod,
  PaymentResponse,
  PaymentStatus,
  ReallocateInput,
  RecordPaymentInput,
} from "./schemas/collections-schemas";

export type {
  CollectionsGrouping,
  CollectionsStatusFilter,
  CollectionsView,
  ListClassCollectionsParams,
  ListContactCollectionsParams,
  ListOutstandingParams,
} from "./types/collections-types";
export { COLLECTIONS_GROUPINGS, COLLECTIONS_VIEWS } from "./types/collections-types";

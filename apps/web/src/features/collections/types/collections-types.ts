import type { InvoiceKind, PaymentStatus } from "../schemas/collections-schemas";

/**
 * `?view=` on `/collections`. `cycles` is offered to the owner and
 * `billing.view_all` holders only; everyone else always reads `all`.
 */
export const COLLECTIONS_VIEWS = ["cycles", "all"] as const;
export type CollectionsView = (typeof COLLECTIONS_VIEWS)[number];

/** `?group=` in period mode: one row per family, or one class's invoice lines. */
export const COLLECTIONS_GROUPINGS = ["contact", "class"] as const;
export type CollectionsGrouping = (typeof COLLECTIONS_GROUPINGS)[number];

/** `?status=` filter chip value; `undefined`/absent means "Tất cả". */
export type CollectionsStatusFilter = PaymentStatus | undefined;

/** `GET /billing-periods/:id/collections` query params, `view=contact` (default). */
export interface ListContactCollectionsParams {
  status?: PaymentStatus;
  q?: string;
  page?: number;
  per_page?: number;
  sort?: string;
}

/** Same endpoint, `view=class` — `class_id` is required server-side (422 without it). */
export interface ListClassCollectionsParams {
  class_id: string;
  status?: PaymentStatus;
  q?: string;
  page?: number;
  per_page?: number;
  sort?: string;
}

/** `GET /collections/outstanding` query params; absent means unfiltered. */
export interface ListOutstandingParams {
  class_id?: string;
  period_id?: string;
  kind?: InvoiceKind;
  status?: PaymentStatus;
  overdue?: boolean;
  q?: string;
  page?: number;
  per_page?: number;
}

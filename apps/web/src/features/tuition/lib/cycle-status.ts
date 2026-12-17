import type { HvBadgeVariant } from "@/components/hv";

import type { CycleInvoice, CycleInvoiceStats, CycleSummary } from "../schemas/cycle-schemas";

/** The latest cycle of the class's live chain; a frozen chain is history, never "latest". */
export function latestActiveCycle(cycles: readonly CycleSummary[]): CycleSummary | undefined {
  let latest: CycleSummary | undefined;
  for (const cycle of cycles) {
    if (!cycle.frozen && (latest === undefined || cycle.no > latest.no)) latest = cycle;
  }
  return latest;
}

/** Cycles newest first, for the cycles card. */
export function newestFirst(cycles: readonly CycleSummary[]): CycleSummary[] {
  return [...cycles].sort((a, b) =>
    a.anchor_start === b.anchor_start ? b.no - a.no : b.anchor_start.localeCompare(a.anchor_start),
  );
}

export type CycleState = "not_started" | "running" | "ending_soon" | "done";

/** Where a cycle is by the calendar, never by attendance. */
export function cycleState(cycle: CycleSummary): CycleState {
  if (cycle.frozen || cycle.passed >= cycle.session_count) return "done";
  if (cycle.passed === 0) return "not_started";
  return cycle.ending_soon ? "ending_soon" : "running";
}

export const cycleStateMeta: Record<CycleState, { label: string; variant: HvBadgeVariant }> = {
  not_started: { label: "Chưa bắt đầu", variant: "neutral" },
  running: { label: "Đang chạy", variant: "success" },
  ending_soon: { label: "Sắp hết đợt", variant: "warning" },
  done: { label: "Đã xong", variant: "info" },
};

/** Invoices sent to parents: issued, partly paid or paid. Drafts and voided ones are not. */
export function releasedInvoices(stats: CycleInvoiceStats): number {
  return stats.issued + stats.partially_paid + stats.paid;
}

/** Invoices that still count: every one but the voided. */
export function liveInvoices(stats: CycleInvoiceStats): number {
  return stats.count - stats.void;
}

function daysAfter(from: string, to: string): number {
  const ms = Date.parse(`${to}T00:00:00Z`) - Date.parse(`${from}T00:00:00Z`);
  return Math.round(ms / 86_400_000);
}

/**
 * A student's invoice state as the roster card words it. An issued invoice
 * past its due date reads as overdue by whole days.
 */
export function invoiceStateMeta(
  invoice: CycleInvoice,
  today: string,
): { label: string; variant: HvBadgeVariant } {
  switch (invoice.status) {
    case "draft":
      return { label: "Nháp", variant: "neutral" };
    case "paid":
      return { label: "Đã đóng", variant: "success" };
    case "void":
      return { label: "Đã huỷ", variant: "neutral" };
    case "partially_paid":
    case "issued": {
      const late = invoice.due_on ? daysAfter(invoice.due_on, today) : 0;
      if (late > 0) return { label: `Quá hạn ${late} ngày`, variant: "danger" };
      return invoice.status === "partially_paid"
        ? { label: "Đóng thiếu", variant: "warning" }
        : { label: "Chưa đóng", variant: "info" };
    }
  }
}

/** The thu-tiền view of one cycle; the collections page reads `cycle_id`. */
export function cycleCollectionsHref(cycleId: string): string {
  return `/collections?${new URLSearchParams({ view: "cycles", cycle_id: cycleId }).toString()}`;
}

/** The invoice page of one cycle invoice. */
export function invoiceHref(invoiceId: string): string {
  return `/invoices/${invoiceId}`;
}

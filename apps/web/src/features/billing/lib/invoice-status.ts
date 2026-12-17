import type { HvBadgeVariant } from "@/components/hv";

import type { InvoiceDetail } from "../schemas/billing-schemas";

export interface InvoiceStatusMeta {
  label: string;
  variant: HvBadgeVariant;
}

/**
 * The invoice's state as the page words it. An issued invoice that owes
 * nothing reads "Không phải nộp" rather than paid or unpaid; one past its
 * due date reads as overdue by whole days.
 */
export function invoiceStatusMeta(
  invoice: Pick<InvoiceDetail, "status" | "due_on" | "totals">,
  today: string,
): InvoiceStatusMeta {
  switch (invoice.status) {
    case "draft":
      return { label: "Bản nháp", variant: "neutral" };
    case "void":
      return { label: "Đã huỷ", variant: "neutral" };
    case "issued":
    case "partially_paid":
    case "paid": {
      if (invoice.totals.total_due === 0) return { label: "Không phải nộp", variant: "neutral" };
      if (invoice.status === "paid") return { label: "Đã đóng đủ", variant: "success" };
      const late = invoice.due_on ? daysBetween(invoice.due_on, today) : 0;
      if (late > 0) return { label: `Quá hạn ${late} ngày`, variant: "danger" };
      return invoice.status === "partially_paid"
        ? { label: "Đóng thiếu", variant: "warning" }
        : { label: "Chưa đóng", variant: "info" };
    }
  }
}

/** Whole days from `from` to `to`, both `YYYY-MM-DD`. */
export function daysBetween(from: string, to: string): number {
  const ms = Date.parse(`${to}T00:00:00Z`) - Date.parse(`${from}T00:00:00Z`);
  return Math.round(ms / 86_400_000);
}

/** `YYYY-MM-DD` → `dd/mm/yyyy`. */
export function formatFullDate(isoDate: string): string {
  const [year, month, day] = isoDate.split("-");
  return year && month && day ? `${day}/${month}/${year}` : isoDate;
}

export const paymentMethodLabels: Readonly<Record<string, string>> = {
  cash: "Tiền mặt",
  transfer: "Chuyển khoản",
  other: "Khác",
};

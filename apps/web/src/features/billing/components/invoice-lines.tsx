import { HvButton } from "@/components/hv";
import { cn, formatMoney } from "@/lib/utils";

import type { InvoiceAdjustment, InvoiceDetail } from "../schemas/billing-schemas";

export const sectionTitleClassName =
  "font-display text-[length:var(--text-md)] font-bold text-ink-900";
export const noteClassName = "text-[length:var(--text-xs)] text-ink-500";

const rowClassName = "flex items-start justify-between gap-3 py-2.5";
const amountClassName =
  "shrink-0 font-display text-[length:var(--text-body-sm)] font-bold tabular-nums text-ink-900";

/** The invoice's tuition lines; never edited on this page. */
export function TuitionLines({ invoice }: { invoice: InvoiceDetail }) {
  const label =
    invoice.period.kind === "class_cycle" ? `Học phí ${invoice.period.label}` : "Học phí";
  return (
    <ul className="divide-y divide-line-200">
      {invoice.lines.map((line) => (
        <li key={line.id} className={rowClassName}>
          <div className="min-w-0">
            <p className="font-bold text-ink-900">
              {invoice.period.kind === "class_cycle" ? label : `${label} · ${line.class_name}`}
            </p>
            <p className={noteClassName}>
              {line.billable_count} buổi × {formatMoney(line.unit_price)}
              {line.absent_count > 0 ? ` · vắng ${line.absent_count} buổi` : ""}
            </p>
          </div>
          <span className={amountClassName}>{formatMoney(line.amount)}</span>
        </li>
      ))}
    </ul>
  );
}

function adjustmentNote(row: InvoiceAdjustment): string | null {
  if (row.reverses_adjustment_id) return "Dòng ngược dấu sau phát hành";
  if (row.reversed) return "đã bỏ bằng dòng ngược dấu";
  if (row.kind === "other_charge") {
    const pricing =
      row.quantity !== null && row.unit_amount !== null
        ? `${row.quantity} × ${formatMoney(row.unit_amount)} · `
        : "";
    return `${pricing}${row.catalog_item_id ? "Từ danh mục" : "Khoản tự nhập"}`;
  }
  if (row.source_session_id) return "Từ điểm danh";
  return null;
}

export interface AdjustmentListProps {
  rows: readonly InvoiceAdjustment[];
  emptyText?: string;
  /** Whether "Bỏ" shows; the API's `removable` and the page's write access both apply. */
  canRemove: boolean;
  onRemove: (row: InvoiceAdjustment) => void;
  removingId?: string | null;
}

/** Charge, discount or adjustment rows, oldest first, each with its signed amount. */
export function AdjustmentList({
  rows,
  emptyText,
  canRemove,
  onRemove,
  removingId,
}: AdjustmentListProps) {
  if (rows.length === 0) {
    return emptyText ? <p className={cn(noteClassName, "py-2")}>{emptyText}</p> : null;
  }
  return (
    <ul className="divide-y divide-line-200">
      {rows.map((row) => {
        const note = adjustmentNote(row);
        return (
          <li key={row.id} className={rowClassName}>
            <div className="min-w-0">
              <p
                className={cn(
                  "font-bold text-ink-900",
                  row.reversed && "text-ink-500 line-through",
                )}
              >
                {row.reason}
              </p>
              {note ? <p className={noteClassName}>{note}</p> : null}
            </div>
            <div className="flex shrink-0 items-center gap-2">
              <span className={cn(amountClassName, row.reversed && "text-ink-500 line-through")}>
                {formatMoney(row.amount)}
              </span>
              {canRemove && row.removable ? (
                <HvButton
                  type="button"
                  variant="danger-outline"
                  size="xs"
                  aria-label={`Bỏ ${row.reason}`}
                  disabled={removingId === row.id}
                  onClick={() => onRemove(row)}
                >
                  Bỏ
                </HvButton>
              ) : null}
            </div>
          </li>
        );
      })}
    </ul>
  );
}

/** "Tổng cần đóng", and once anything was paid, "Đã thu · còn lại". */
export function InvoiceTotals({ invoice }: { invoice: InvoiceDetail }) {
  const { totals } = invoice;
  return (
    <dl className="flex flex-col gap-1 border-t-2 border-line-200 pt-3">
      <div className="flex items-baseline justify-between gap-3">
        <dt className="font-display text-[length:var(--text-body-sm)] font-bold text-ink-900">
          Tổng cần đóng
        </dt>
        <dd
          data-testid="invoice-total-due"
          className="font-display text-[length:var(--text-lg)] font-extrabold tabular-nums text-ink-900"
        >
          {formatMoney(totals.total_due)}
        </dd>
      </div>
      {invoice.status !== "draft" ? (
        <div className="flex items-baseline justify-between gap-3">
          <dt className={noteClassName}>Đã thu · còn lại</dt>
          <dd className="text-[length:var(--text-body-sm)] tabular-nums text-ink-700">
            {formatMoney(totals.paid)} · {formatMoney(totals.outstanding)}
          </dd>
        </div>
      ) : null}
    </dl>
  );
}

import { HvButton, HvCard } from "@/components/hv";
import { formatMoney } from "@/lib/utils";

import type { ReviewRow } from "../schemas/billing-schemas";
import { PriorOutstandingAmount } from "./prior-outstanding-amount";

export interface ReviewCardListProps {
  rows: ReviewRow[];
  closed: boolean;
  onAdjust: (row: ReviewRow) => void;
}

/**
 * `< sm` rendering of the same review rows `ReviewTable` shows — both
 * components consume the identical `ReviewRow[]` shape, no second data
 * shape (Implementation Step 4).
 */
export function ReviewCardList({ rows, closed, onAdjust }: ReviewCardListProps) {
  return (
    <div className="flex flex-col gap-3">
      {rows.map((row) => (
        <HvCard key={row.student_id} variant="flat" padding="sm">
          <div className="flex items-start justify-between gap-2">
            <div>
              <p className="font-display text-[length:var(--text-sm)] font-bold text-ink-900">
                {row.student_name}
              </p>
              <p className="text-[length:var(--text-2xs)] text-ink-500">{row.contact_name}</p>
            </div>
            <HvButton
              type="button"
              variant="ghost"
              size="sm"
              disabled={closed || !row.invoice_id}
              onClick={() => onAdjust(row)}
            >
              Sửa
            </HvButton>
          </div>

          {row.lines.length > 0 ? (
            <ul className="mt-3 flex flex-col gap-1.5">
              {row.lines.map((line) => (
                <li
                  key={line.enrollment_id}
                  className="flex items-center justify-between rounded-[var(--radius-md)] bg-mint-50 px-2.5 py-1.5"
                >
                  <span className="font-display text-[length:var(--text-xs)] font-bold text-mint-600">
                    {line.class_name}
                  </span>
                  <span className="text-[length:var(--text-2xs)] text-ink-500">
                    {line.billable_count} buổi · {line.absent_count} vắng
                  </span>
                  <span className="text-[length:var(--text-xs)] font-semibold text-ink-700">
                    {formatMoney(line.amount)}
                  </span>
                </li>
              ))}
            </ul>
          ) : (
            <p className="mt-3 text-[length:var(--text-xs)] text-ink-500">
              Kỳ này chưa có buổi học nào
            </p>
          )}

          <div className="mt-3 flex flex-col gap-1 border-t border-line-100 pt-3 text-[length:var(--text-xs)]">
            <div className="flex justify-between">
              <span className="text-ink-500">Nợ kỳ trước</span>
              <PriorOutstandingAmount
                amount={row.prior_outstanding}
                className={row.prior_outstanding !== 0 ? "font-semibold" : ""}
              />
            </div>
            <div className="flex justify-between">
              <span className="text-ink-500">Điều chỉnh</span>
              <span className={row.adjustment_total !== 0 ? "font-semibold text-sun-600" : ""}>
                {row.adjustment_total > 0 ? "+" : ""}
                {formatMoney(row.adjustment_total)}
              </span>
            </div>
            <div className="flex justify-between">
              <span className="font-display font-bold text-ink-900">Tổng</span>
              <span className="font-display font-bold text-ink-900">
                {formatMoney(row.total_due)}
              </span>
            </div>
          </div>
        </HvCard>
      ))}
    </div>
  );
}

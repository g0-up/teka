import { Link } from "react-router";

import { HvCard, hvButtonVariants, hvTableClasses, HvTableScroll } from "@/components/hv";
import { invoiceHref } from "@/features/tuition";
import { cn, formatMoney } from "@/lib/utils";

import type { ReviewRow } from "../schemas/billing-schemas";
import { PriorOutstandingAmount } from "./prior-outstanding-amount";

export interface ReviewTableProps {
  rows: ReviewRow[];
}

/**
 * The shared header band, sticky against the card's own scroll container so
 * it stays pinned while rows scroll beneath it. The band's background stands
 * in for the border a `border-collapse` table would lose under
 * `position: sticky`.
 */
const headCell = hvTableClasses.headCell({ sticky: true });
const textCell = cn(hvTableClasses.cell(), "text-[length:var(--text-sm)] text-ink-700");
const numericCell = cn(textCell, "text-right font-display font-bold");

/**
 * `sm+` review table: both scroll axes confined to the wrapper (capped at
 * 64vh), never the page — the document scroll stays free for the rest of
 * the screen. First column sticks left, header row sticks top. R1 AC 2
 * requires one row per student even when they attend two classes —
 * implemented as one `<tr>` per class line with `rowSpan` on the
 * student-level columns (name, nợ kỳ trước, điều chỉnh, tổng, action), so the
 * invoice stays visually and semantically one row while each class line is
 * still legible on its own line. The class-name cell keeps the `--mint-50`
 * tint the Design Spec's group-header rows call for.
 */
export function ReviewTable({ rows }: ReviewTableProps) {
  return (
    <HvCard variant="flat" padding="none">
      <HvTableScroll aria-label="Bảng đối soát học phí" className="max-h-[64vh] overflow-auto">
        <table className="w-full min-w-[720px] border-collapse">
          <thead>
            <tr>
              <th className={cn(headCell, "left-0 z-20")}>Học sinh</th>
              <th className={headCell}>Lớp &amp; số buổi</th>
              <th className={headCell}>Vắng</th>
              <th className={headCell}>Đơn giá</th>
              <th className={headCell}>Thành tiền</th>
              <th className={headCell}>Nợ kỳ trước</th>
              <th className={headCell}>Điều chỉnh</th>
              <th className={headCell}>Tổng</th>
              <th className={headCell} aria-hidden />
            </tr>
          </thead>
          <tbody>
            {rows.map((row) => {
              const lines = row.lines.length > 0 ? row.lines : [null];
              return lines.map((line, index) => {
                const first = index === 0;
                const rowSpan = lines.length;
                return (
                  <tr key={`${row.student_id}-${line?.enrollment_id ?? "no-line"}`}>
                    {first ? (
                      <td
                        rowSpan={rowSpan}
                        className={cn(textCell, "sticky left-0 bg-white font-semibold")}
                      >
                        {row.student_name}
                        <p className="text-[length:var(--text-2xs)] font-normal text-ink-500">
                          {row.contact_name}
                        </p>
                      </td>
                    ) : null}
                    {line ? (
                      <>
                        <td className={cn(textCell, "bg-mint-50")}>
                          <span className="font-display font-bold text-mint-600">
                            {line.class_name}
                          </span>
                          <span className="ml-2 text-[length:var(--text-xs)] text-ink-500">
                            {line.billable_count} buổi
                          </span>
                        </td>
                        <td className={numericCell}>{line.absent_count}</td>
                        <td className={numericCell}>{formatMoney(line.unit_price)}</td>
                        <td className={numericCell}>{formatMoney(line.amount)}</td>
                      </>
                    ) : (
                      <td className={textCell} colSpan={4}>
                        Kỳ này chưa có buổi học nào
                      </td>
                    )}
                    {first ? (
                      <>
                        <td rowSpan={rowSpan} className={numericCell}>
                          <PriorOutstandingAmount amount={row.prior_outstanding} />
                        </td>
                        <td
                          rowSpan={rowSpan}
                          className={cn(numericCell, row.adjustment_total !== 0 && "text-sun-600")}
                        >
                          {row.adjustment_total > 0 ? "+" : ""}
                          {formatMoney(row.adjustment_total)}
                        </td>
                        <td rowSpan={rowSpan} className={numericCell}>
                          {formatMoney(row.total_due)}
                        </td>
                        <td rowSpan={rowSpan} className={textCell}>
                          <OpenInvoiceLink row={row} />
                        </td>
                      </>
                    ) : null}
                  </tr>
                );
              });
            })}
          </tbody>
        </table>
      </HvTableScroll>
    </HvCard>
  );
}

/**
 * "Mở phiếu": the invoice page, where charges, discounts and adjustments are
 * made. Only an open month's review carries invoice ids; a closed month's
 * read-only preview links nothing.
 */
export function OpenInvoiceLink({ row }: { row: ReviewRow }) {
  if (!row.invoice_id) return null;
  return (
    <Link
      to={invoiceHref(row.invoice_id)}
      aria-label={`Mở phiếu ${row.student_name}`}
      className={cn(hvButtonVariants({ variant: "ghost", size: "sm" }), "whitespace-nowrap")}
    >
      Mở phiếu
    </Link>
  );
}

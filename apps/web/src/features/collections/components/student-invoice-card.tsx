import { HvBadge, HvCard } from "@/components/hv";
import { formatWeekdayDate, invoiceStateMeta, type CycleInvoice } from "@/features/tuition";
import { formatMoney, formatPhoneLocal } from "@/lib/utils";

import { InvoiceActions } from "./invoice-actions";
import type { OutstandingRow } from "../schemas/collections-schemas";

export interface StudentInvoiceCardProps {
  invoice: CycleInvoice;
  /** The cycle's session count: fewer sessions on the invoice means a mid-cycle join. */
  sessionCount: number;
  cycleNo: number;
  classId: string;
  /** The same invoice in the outstanding list: phone and notice state. Absent once paid. */
  outstanding?: OutstandingRow;
  today: string;
}

/**
 * One student's invoice in the chosen cycle. A draft is not owed yet: it
 * reads "Chưa phát hành" and only opens. An issued invoice with nothing to
 * pay reads "Không phải nộp" instead of a payment form.
 */
export function StudentInvoiceCard({
  invoice,
  sessionCount,
  cycleNo,
  classId,
  outstanding,
  today,
}: StudentInvoiceCardProps) {
  const draft = invoice.status === "draft";
  const left = Math.max(invoice.total_due - invoice.paid_amount, 0);
  const nothingDue = !draft && invoice.total_due <= 0;
  const state = draft
    ? { label: "Chưa phát hành", variant: "neutral" as const }
    : nothingDue
      ? { label: "Không phải nộp", variant: "neutral" as const }
      : invoiceStateMeta(invoice, today);
  const notSent =
    outstanding?.notice_state === "not_sent" || outstanding?.notice_state === "changed_after_send";
  const meta = [
    invoice.contact_name,
    outstanding?.phone ? formatPhoneLocal(outstanding.phone) : null,
    invoice.quantity < sessionCount ? `${invoice.quantity} buổi (vào giữa đợt)` : null,
  ].filter((part): part is string => part !== null);
  const headingId = `student-invoice-${invoice.id}`;

  return (
    <HvCard
      variant="flat"
      padding="sm"
      className="flex flex-col gap-3"
      role="group"
      aria-labelledby={headingId}
    >
      <div className="flex flex-wrap items-start justify-between gap-2">
        <div className="min-w-0">
          <h3 id={headingId} className="font-bold text-ink-900">
            {invoice.student_name}
          </h3>
          <p className="text-[length:var(--text-xs)] text-ink-500">{meta.join(" · ")}</p>
        </div>
        <div className="flex flex-wrap items-center gap-1.5">
          {notSent ? (
            <HvBadge variant="warning" size="sm">
              {outstanding?.notice_state === "changed_after_send" ? "Đổi sau khi gửi" : "Chưa gửi"}
            </HvBadge>
          ) : null}
          <HvBadge variant={state.variant} size="sm">
            {state.label}
          </HvBadge>
        </div>
      </div>
      {draft ? (
        <p className="text-[length:var(--text-body-sm)] text-ink-700">
          Phiếu nháp {formatMoney(invoice.total_due)}, chưa gửi phụ huynh.
        </p>
      ) : nothingDue ? null : (
        <p className="text-[length:var(--text-body-sm)] text-ink-700">
          <strong className="font-display text-ink-900">{formatMoney(invoice.total_due)}</strong>
          {invoice.paid_amount > 0 ? ` · đã thu ${formatMoney(invoice.paid_amount)}` : ""}
          {left > 0 ? ` · còn ${formatMoney(left)}` : ""}
          {invoice.due_on ? ` · hạn ${formatWeekdayDate(invoice.due_on)}` : ""}
        </p>
      )}
      <InvoiceActions
        invoice={{
          invoiceId: invoice.id,
          kind: "class_cycle",
          periodId: invoice.cycle_id,
          classId,
          contactId: invoice.contact_id,
          contactName: invoice.contact_name,
          studentName: invoice.student_name,
          label: `${invoice.student_name} · Đợt ${cycleNo}`,
          outstanding: left,
          payable: !draft && left > 0 && invoice.status !== "void",
          draft,
        }}
      />
    </HvCard>
  );
}

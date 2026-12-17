import { useState } from "react";
import { useNavigate } from "react-router";

import { HvButton, HvCard, StatusPill } from "@/components/hv";
import { useCenterContext } from "@/features/center";
import { formatMoney, formatPhoneLocal } from "@/lib/utils";

import { InlinePaymentForm } from "./inline-payment-form";
import type { ContactBalanceRow } from "../schemas/collections-schemas";

export interface ContactCollectionRowProps {
  row: ContactBalanceRow;
  periodId: string;
}

/**
 * One family per row — total due/paid/outstanding merged across every
 * child. Expanding reveals the per-child invoice breakdown so the
 * by-contact view can answer by-class questions without switching tabs.
 * "Thu tiền" opens the payment form in place with no target invoice: the
 * money settles the family's oldest invoices first. "Nhắc nợ" on a month
 * opens the notifications screen, where the month's reminders go out
 * together.
 */
export function ContactCollectionRow({ row, periodId }: ContactCollectionRowProps) {
  const [expanded, setExpanded] = useState(false);
  const [paying, setPaying] = useState(false);
  const navigate = useNavigate();
  const center = useCenterContext();
  // Creating sends takes reports.send (the owner holds it implicitly) — a
  // plain member keeps Thu tiền but loses the send entry point (server
  // enforces anyway).
  const canRunSends = center.has("reports.send");
  const canPay = center.has("payments.create");

  return (
    <HvCard variant="flat" className="flex flex-col gap-3">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <button
          type="button"
          aria-expanded={expanded}
          onClick={() => setExpanded((value) => !value)}
          className="flex flex-1 items-center gap-3 text-left"
        >
          <div>
            <p className="font-display text-[length:var(--text-sm)] font-bold text-ink-900">
              {row.full_name}
            </p>
            <p className="text-[length:var(--text-xs)] text-ink-500">
              {row.student_count} con
              {row.phone ? ` · ${formatPhoneLocal(row.phone)}` : ""}
            </p>
          </div>
        </button>
        <StatusPill status={row.payment_status} />
      </div>
      <div className="flex flex-wrap items-center gap-4 text-[length:var(--text-body-sm)]">
        <span className="text-ink-500">
          Phải thu{" "}
          <strong className="font-display text-ink-900">{formatMoney(row.total_due)}</strong>
        </span>
        <span className="text-ink-500">
          Đã thu{" "}
          <strong className="font-display text-mint-600">{formatMoney(row.total_paid)}</strong>
        </span>
        <span className="text-ink-500">
          Còn lại{" "}
          <strong className="font-display text-coral-600">{formatMoney(row.outstanding)}</strong>
        </span>
      </div>
      {expanded ? (
        <div className="flex flex-col gap-2 border-t border-line-200 pt-3">
          {row.invoices.map((invoice) => (
            <div
              key={invoice.invoice_id}
              className="flex items-center justify-between text-[length:var(--text-xs)]"
            >
              <span className="text-ink-700">{invoice.student_name}</span>
              <span className="text-ink-500">
                {formatMoney(invoice.paid_amount)} / {formatMoney(invoice.total_due)}
              </span>
            </div>
          ))}
        </div>
      ) : null}
      <div className="flex flex-wrap items-center gap-2">
        {canPay ? (
          <HvButton
            variant="primary"
            size="sm"
            aria-expanded={paying}
            onClick={() => setPaying((open) => !open)}
          >
            Thu tiền
          </HvButton>
        ) : null}
        {canRunSends ? (
          <HvButton
            variant="ghost"
            size="sm"
            onClick={() => void navigate(`/notifications/${periodId}`)}
          >
            Nhắc nợ
          </HvButton>
        ) : null}
      </div>
      {paying ? (
        <InlinePaymentForm
          contactId={row.contact_id}
          contactName={row.full_name}
          onClose={() => setPaying(false)}
        />
      ) : null}
    </HvCard>
  );
}

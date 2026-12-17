import { useState, type ReactNode } from "react";
import { Link, useNavigate } from "react-router";

import { HvButton, hvButtonVariants } from "@/components/hv";
import { useCenterContext } from "@/features/center";
import { invoiceHref } from "@/features/tuition";

import { InlinePaymentForm, SettleInvoiceForm } from "../components/inline-payment-form";
import { PaymentHistory } from "../components/payment-history";
import { ReminderDialog } from "../components/reminder-dialog";
import type { InvoiceKind } from "../schemas/collections-schemas";

/** One invoice as a student card or an outstanding row hands it to its actions. */
export interface CollectableInvoice {
  invoiceId: string;
  kind: InvoiceKind;
  /** The cycle or month period of the invoice. */
  periodId: string;
  /** Null on a month invoice spanning several classes. */
  classId: string | null;
  contactId: string;
  contactName: string;
  studentName: string;
  /** "Nguyễn An · Đợt 2" — names the invoice in forms and buttons. */
  label: string;
  outstanding: number;
  /** Issued and still owing: payments and reminders apply. */
  payable: boolean;
  /** Draft: only the invoice page applies. */
  draft: boolean;
}

type Panel = "pay" | "settle" | "history" | null;

export interface InvoiceActionParts {
  buttons: ReactNode;
  /** The open payment form or history; null while none is open. */
  panel: ReactNode;
}

/**
 * The row actions every collections surface shares: remind, settle in full,
 * record a payment, open the invoice and its payment history. Payments open
 * in place; only the reminder is a dialog. Split into buttons and panel so a
 * table row can put the panel on its own full-width row.
 */
export function useInvoiceActions(invoice: CollectableInvoice): InvoiceActionParts {
  const center = useCenterContext();
  const navigate = useNavigate();
  const [panel, setPanel] = useState<Panel>(null);
  const [reminding, setReminding] = useState(false);
  const canPay = center.has("payments.create") && invoice.payable;
  const canRemind =
    center.has("reports.send") &&
    invoice.payable &&
    (invoice.kind === "teacher_month" || invoice.classId !== null);
  const toggle = (next: Exclude<Panel, null>) =>
    setPanel((current) => (current === next ? null : next));
  const named = (action: string) => `${action} ${invoice.label}`;
  const target = {
    invoiceId: invoice.invoiceId,
    label: invoice.label,
    outstanding: invoice.outstanding,
  };

  const buttons = (
    <div className="flex flex-wrap items-center gap-2">
      {canRemind ? (
        <HvButton
          type="button"
          variant="outline"
          size="sm"
          aria-label={named("Nhắc nợ")}
          onClick={() =>
            invoice.kind === "class_cycle"
              ? setReminding(true)
              : void navigate(`/notifications/${invoice.periodId}`)
          }
        >
          Nhắc nợ
        </HvButton>
      ) : null}
      {canPay ? (
        <>
          <HvButton
            type="button"
            variant="outline"
            size="sm"
            aria-label={named("Đã đóng đủ")}
            aria-expanded={panel === "settle"}
            onClick={() => toggle("settle")}
          >
            Đã đóng đủ
          </HvButton>
          <HvButton
            type="button"
            size="sm"
            aria-label={named("Thu tiền")}
            aria-expanded={panel === "pay"}
            onClick={() => toggle("pay")}
          >
            Thu tiền
          </HvButton>
        </>
      ) : null}
      <Link
        to={invoiceHref(invoice.invoiceId)}
        aria-label={named("Mở phiếu")}
        className={hvButtonVariants({ variant: "ghost", size: "sm" })}
      >
        Mở phiếu
      </Link>
      {!invoice.draft && center.has("payments.list") ? (
        <HvButton
          type="button"
          variant="ghost"
          size="sm"
          aria-label={named("Lịch sử thu")}
          aria-expanded={panel === "history"}
          onClick={() => toggle("history")}
        >
          Lịch sử thu
        </HvButton>
      ) : null}
      {reminding && invoice.classId ? (
        <ReminderDialog
          target={{
            invoiceId: invoice.invoiceId,
            periodId: invoice.periodId,
            classId: invoice.classId,
            contactId: invoice.contactId,
            contactName: invoice.contactName,
            studentName: invoice.studentName,
          }}
          onClose={() => setReminding(false)}
        />
      ) : null}
    </div>
  );

  const close = () => setPanel(null);
  const panelNode =
    panel === "pay" ? (
      <InlinePaymentForm
        contactId={invoice.contactId}
        contactName={invoice.contactName}
        target={target}
        onClose={close}
      />
    ) : panel === "settle" ? (
      <SettleInvoiceForm
        contactId={invoice.contactId}
        contactName={invoice.contactName}
        target={target}
        onClose={close}
      />
    ) : panel === "history" ? (
      <PaymentHistory invoiceId={invoice.invoiceId} contactName={invoice.contactName} />
    ) : null;

  return { buttons, panel: panelNode };
}

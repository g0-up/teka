import { useState, type ReactNode } from "react";

import { HvButton, HvCard, hvToast } from "@/components/hv";
import { Input } from "@/components/ui/input";

import { useRemoveInvoiceAdjustment, useSetInvoiceDueDate } from "../hooks/use-invoice";
import { invoiceErrorMessage } from "../lib/invoice-errors";
import { formatFullDate } from "../lib/invoice-status";
import type { InvoiceAdjustment, InvoiceDetail } from "../schemas/billing-schemas";
import { InvoiceLedger } from "./invoice-ledger";
import { noteClassName } from "./invoice-lines";

const ISO_DATE = /^\d{4}-\d{2}-\d{2}$/;

export interface InvoiceComposeStepProps {
  invoice: InvoiceDetail;
  onNext: () => void;
  onDiscard: () => void;
}

/**
 * Step 1, "Soạn phiếu": the tuition line as invoiced, other charges from
 * the catalog or typed in, discounts with a reason, the due date and the
 * running total. Every change is saved at once; the total is the server's.
 */
export function InvoiceComposeStep({ invoice, onNext, onDiscard }: InvoiceComposeStepProps) {
  const remove = useRemoveInvoiceAdjustment(invoice.id);

  function handleRemove(row: InvoiceAdjustment) {
    remove.mutate(row.id, {
      onError: (error) =>
        hvToast(invoiceErrorMessage(error, "Không bỏ được khoản này. Thử lại sau."), {
          variant: "danger",
        }),
    });
  }

  return (
    <div className="flex flex-col gap-4">
      <InvoiceFacts invoice={invoice} dueDateField={<DueDateField invoice={invoice} />} />
      <InvoiceLedger
        invoice={invoice}
        editable={invoice.can_edit}
        canManageCatalog
        allowPlainAdjustment={false}
        onRemove={handleRemove}
        removingId={remove.isPending ? remove.variables : null}
      />
      <div className="flex flex-col-reverse gap-3 sm:flex-row sm:items-center sm:justify-between">
        {invoice.can_discard ? (
          <HvButton type="button" variant="danger-outline" size="sm" onClick={onDiscard}>
            Xoá phiếu nháp
          </HvButton>
        ) : (
          <span />
        )}
        <HvButton type="button" size="sm" onClick={onNext}>
          Tiếp: kiểm tra tin nhắn
        </HvButton>
      </div>
    </div>
  );
}

export interface InvoiceFactsProps {
  invoice: InvoiceDetail;
  /** Replaces the read-only due date, e.g. with an editable field. */
  dueDateField?: ReactNode;
  status?: ReactNode;
}

/** Học sinh, phụ huynh, lớp or month, due date and status. */
export function InvoiceFacts({ invoice, dueDateField, status }: InvoiceFactsProps) {
  const groupLabel = invoice.period.kind === "class_cycle" ? "Lớp" : "Kỳ thu";
  const groupValue =
    invoice.period.kind === "class_cycle"
      ? `${invoice.period.class_name ?? ""} · ${invoice.period.label}`
      : invoice.period.label;
  return (
    <HvCard variant="flat">
      <dl className="grid gap-3 sm:grid-cols-2">
        <Fact label="Học sinh" value={invoice.student_name} />
        <Fact label="Phụ huynh" value={invoice.contact_name} />
        <Fact label={groupLabel} value={groupValue} />
        <Fact
          label="Hạn nộp"
          value={dueDateField ?? (invoice.due_on ? formatFullDate(invoice.due_on) : "Chưa đặt hạn")}
        />
        {status ? <Fact label="Trạng thái" value={status} /> : null}
      </dl>
    </HvCard>
  );
}

function Fact({ label, value }: { label: string; value: ReactNode }) {
  return (
    <div className="flex flex-col gap-0.5">
      <dt className={noteClassName}>{label}</dt>
      <dd className="font-bold text-ink-900">{value}</dd>
    </div>
  );
}

/** Saved as soon as a whole date is picked; the API keeps the last one. */
function DueDateField({ invoice }: { invoice: InvoiceDetail }) {
  const mutation = useSetInvoiceDueDate(invoice.id);
  const [value, setValue] = useState(invoice.due_on ?? "");
  const [error, setError] = useState<string | null>(null);

  function handleChange(next: string) {
    setValue(next);
    setError(null);
    if (!ISO_DATE.test(next) || next === invoice.due_on) return;
    mutation.mutate(next, {
      onError: (err) => {
        setValue(invoice.due_on ?? "");
        setError(invoiceErrorMessage(err, "Không đổi được hạn nộp. Thử lại sau."));
      },
    });
  }

  return (
    <span className="flex flex-col gap-1">
      <label htmlFor="invoice-due-on" className="sr-only">
        Hạn nộp
      </label>
      <Input
        id="invoice-due-on"
        type="date"
        value={value}
        aria-invalid={error !== null}
        aria-describedby={error ? "invoice-due-on-error" : undefined}
        disabled={!invoice.can_edit || mutation.isPending}
        onChange={(event) => handleChange(event.target.value)}
        className="max-w-[12rem]"
      />
      {error ? (
        <span
          id="invoice-due-on-error"
          role="alert"
          className="text-[length:var(--text-xs)] text-coral-600"
        >
          {error}
        </span>
      ) : null}
    </span>
  );
}

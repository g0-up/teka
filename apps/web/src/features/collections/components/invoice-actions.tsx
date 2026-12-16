import { useInvoiceActions, type CollectableInvoice } from "../hooks/use-invoice-actions";

export interface InvoiceActionsProps {
  invoice: CollectableInvoice;
}

/** The shared actions with the open panel right under the buttons. */
export function InvoiceActions({ invoice }: InvoiceActionsProps) {
  const { buttons, panel } = useInvoiceActions(invoice);
  return (
    <div className="flex flex-col gap-3">
      {buttons}
      {panel}
    </div>
  );
}

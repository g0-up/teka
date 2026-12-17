import { useId } from "react";

import { HvCard } from "@/components/hv";

import type { InvoiceAdjustment, InvoiceDetail } from "../schemas/billing-schemas";
import { ChargeAdder } from "./charge-form";
import { DiscountAdder } from "./discount-form";
import {
  AdjustmentList,
  InvoiceTotals,
  sectionTitleClassName,
  TuitionLines,
} from "./invoice-lines";
import { PlainAdjustmentAdder } from "./plain-adjustment-form";

export interface InvoiceLedgerProps {
  invoice: InvoiceDetail;
  /** Charges, discounts and adjustments may be added and removed now. */
  editable: boolean;
  canManageCatalog: boolean;
  /** A month invoice keeps the signed adjustment with a reason. */
  allowPlainAdjustment: boolean;
  onRemove: (row: InvoiceAdjustment) => void;
  removingId: string | null;
}

/**
 * The invoice's money, section by section: charges (tuition and other
 * charges), discounts, other adjustments, then the total.
 */
export function InvoiceLedger({
  invoice,
  editable,
  canManageCatalog,
  allowPlainAdjustment,
  onRemove,
  removingId,
}: InvoiceLedgerProps) {
  const baseId = useId();
  const { other_charge, discount, adjustment, refund } = invoice.adjustments;
  const adjustments = [...adjustment, ...refund];
  const showAdjustments = adjustments.length > 0 || (allowPlainAdjustment && editable);

  return (
    <HvCard variant="flat" className="flex flex-col gap-5">
      <section aria-labelledby={`${baseId}-charges`} className="flex flex-col gap-2">
        <h2 id={`${baseId}-charges`} className={sectionTitleClassName}>
          Khoản thu
        </h2>
        <TuitionLines invoice={invoice} />
        <AdjustmentList
          rows={other_charge}
          canRemove={editable}
          onRemove={onRemove}
          removingId={removingId}
        />
        {editable ? (
          <ChargeAdder invoiceId={invoice.id} canManageCatalog={canManageCatalog} />
        ) : null}
      </section>
      <section aria-labelledby={`${baseId}-discounts`} className="flex flex-col gap-2">
        <h2 id={`${baseId}-discounts`} className={sectionTitleClassName}>
          Khoản giảm
        </h2>
        <AdjustmentList
          rows={discount}
          emptyText="Chưa có khoản giảm."
          canRemove={editable}
          onRemove={onRemove}
          removingId={removingId}
        />
        {editable ? <DiscountAdder invoiceId={invoice.id} /> : null}
      </section>
      {showAdjustments ? (
        <section aria-labelledby={`${baseId}-adjustments`} className="flex flex-col gap-2">
          <h2 id={`${baseId}-adjustments`} className={sectionTitleClassName}>
            Điều chỉnh
          </h2>
          <AdjustmentList
            rows={adjustments}
            emptyText="Chưa có điều chỉnh."
            canRemove={editable}
            onRemove={onRemove}
            removingId={removingId}
          />
          {allowPlainAdjustment && editable ? (
            <PlainAdjustmentAdder invoiceId={invoice.id} totalDue={invoice.totals.total_due} />
          ) : null}
        </section>
      ) : null}
      <InvoiceTotals invoice={invoice} />
    </HvCard>
  );
}

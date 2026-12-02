import { formatMoney } from "@/lib/utils";

export interface PriorOutstandingAmountProps {
  /** `prior_outstanding` from the API: positive is debt, negative is credit. */
  amount: number;
  className?: string;
}

/**
 * Renders a student's live debt on the same teacher's earlier periods. It is
 * shown beside this period's figures, never added into `total_due`: a
 * positive amount is debt (coral), a negative one is money paid ahead and
 * reads "Dư …" so it is never mistaken for something owed.
 */
export function PriorOutstandingAmount({ amount, className = "" }: PriorOutstandingAmountProps) {
  if (amount < 0) {
    return <span className={`text-mint-600 ${className}`}>Dư {formatMoney(-amount)}</span>;
  }
  return (
    <span className={`${amount > 0 ? "text-coral-600" : ""} ${className}`}>
      {formatMoney(amount)}
    </span>
  );
}

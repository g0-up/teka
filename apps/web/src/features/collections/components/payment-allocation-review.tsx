import { useState } from "react";

import { HvButton, hvToast } from "@/components/hv";
import { useCenterContext } from "@/features/center";
import { formatMoney } from "@/lib/utils";

import { AllocationEditor, type AllocationLine } from "./allocation-editor";
import { useReallocatePayment } from "../hooks/use-collections";
import { paymentErrorMessage } from "../lib/collections-format";
import type { PaymentResponse } from "../schemas/collections-schemas";

export interface PaymentAllocationReviewProps {
  payment: PaymentResponse;
  contactName: string;
  /** Leaves the review; the payment is already recorded. */
  onDone: () => void;
  /** "Ghi nhận" right after recording, "Phân bổ lại" from the history. */
  intro?: "recorded" | "history";
}

function toLines(payment: PaymentResponse): AllocationLine[] {
  return payment.allocations.map((allocation) => ({
    invoice_id: allocation.invoice_id,
    student_name: allocation.student_name,
    amount: allocation.amount,
  }));
}

/**
 * Where a recorded payment went, invoice by invoice. The figures of an
 * invoice the caller may not read come back null and are left out rather
 * than shown as zero. `payments.allocate` holders may move the split between
 * the same invoices; everyone else reads it.
 */
export function PaymentAllocationReview({
  payment: initial,
  contactName,
  onDone,
  intro = "recorded",
}: PaymentAllocationReviewProps) {
  const canAllocate = useCenterContext().has("payments.allocate");
  const [payment, setPayment] = useState(initial);
  const [lines, setLines] = useState<AllocationLine[]>(() => toLines(initial));
  const reallocate = useReallocatePayment();

  const isDefault =
    lines.length === payment.allocations.length &&
    lines.every(
      (line) =>
        payment.allocations.find((allocation) => allocation.invoice_id === line.invoice_id)
          ?.amount === line.amount,
    );
  const sum = lines.reduce((total, line) => total + line.amount, 0);
  const editable = canAllocate && payment.allocations.length > 1;

  function submitReallocation() {
    reallocate.mutate(
      {
        paymentId: payment.id,
        input: {
          allocations: lines
            .filter((line) => line.amount > 0)
            .map((line) => ({ invoice_id: line.invoice_id, amount: line.amount })),
        },
      },
      {
        onSuccess: (result) => {
          setPayment(result);
          setLines(toLines(result));
          hvToast("Đã cập nhật phân bổ", { variant: "success" });
        },
        onError: (error) =>
          hvToast(paymentErrorMessage(error, "Không thể cập nhật phân bổ"), {
            variant: "danger",
          }),
      },
    );
  }

  return (
    <div className="flex flex-col gap-3" aria-live="polite">
      <p className="text-[length:var(--text-body-sm)] text-ink-700">
        {intro === "recorded" ? "Đã ghi nhận " : "Khoản thu "}
        <strong>{formatMoney(payment.amount)}</strong> từ {contactName}.
      </p>
      {payment.allocations.length > 0 ? (
        <ul className="flex flex-col gap-1 text-[length:var(--text-xs)] text-ink-700">
          {payment.allocations.map((allocation) => (
            <li key={allocation.invoice_id} className="flex flex-wrap justify-between gap-2">
              <span>
                {allocation.student_name}: <strong>{formatMoney(allocation.amount)}</strong>
              </span>
              {allocation.outstanding !== null ? (
                <span className="text-ink-500">
                  {allocation.outstanding > 0
                    ? `còn nợ ${formatMoney(allocation.outstanding)}`
                    : "đã đóng đủ"}
                </span>
              ) : null}
            </li>
          ))}
        </ul>
      ) : null}
      {payment.unallocated_amount > 0 ? (
        <p className="text-[length:var(--text-xs)] text-ink-500">
          {formatMoney(payment.unallocated_amount)} chưa vào phiếu nào; số này tự trừ vào khoản phải
          đóng kế tiếp của phụ huynh.
        </p>
      ) : null}
      {editable ? (
        <AllocationEditor
          defaultAllocations={payment.allocations}
          value={lines}
          amountTotal={payment.amount - payment.unallocated_amount}
          onChange={setLines}
          disabled={reallocate.isPending}
        />
      ) : null}
      <div className="flex flex-wrap justify-end gap-2">
        {editable && !isDefault ? (
          <>
            <HvButton type="button" variant="ghost" size="sm" onClick={onDone}>
              Đóng
            </HvButton>
            <HvButton
              type="button"
              size="sm"
              onClick={submitReallocation}
              disabled={sum !== payment.amount - payment.unallocated_amount || reallocate.isPending}
            >
              {reallocate.isPending ? "Đang lưu…" : "Cập nhật phân bổ"}
            </HvButton>
          </>
        ) : (
          <HvButton type="button" size="sm" onClick={onDone}>
            Xong
          </HvButton>
        )}
      </div>
    </div>
  );
}

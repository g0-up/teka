import { zodResolver } from "@hookform/resolvers/zod";
import { useId, useState } from "react";
import { useForm } from "react-hook-form";
import { z } from "zod";

import { HvButton, HvModal, HvStateBlock, hvToast } from "@/components/hv";
import { useInvoicePayments, useReversePayment, type InvoicePayment } from "@/features/billing";
import { useCenterContext } from "@/features/center";
import { Field, FieldError, FieldGroup, FieldLabel } from "@/components/ui/field";
import { textareaClassName } from "@/lib/forms/textarea-class";
import { cn, formatMoney } from "@/lib/utils";

import { PaymentAllocationReview } from "./payment-allocation-review";
import { usePayment } from "../hooks/use-collections";
import {
  formatDayMonthYear,
  paymentErrorMessage,
  paymentMethodLabels,
} from "../lib/collections-format";

const reverseReasonSchema = z.object({
  reason: z
    .string()
    .trim()
    .min(3, "Lý do phải có ít nhất 3 ký tự")
    .max(1000, "Lý do tối đa 1000 ký tự"),
});

type ReverseReasonValues = z.infer<typeof reverseReasonSchema>;

export interface PaymentHistoryProps {
  invoiceId: string;
  contactName: string;
}

/**
 * "Lịch sử thu" of one invoice: every payment allocated to it, refund
 * payouts included (signed amounts, as the invoice reads them). A wrong
 * payment is reversed with a reason (`payments.reverse`), never deleted; a
 * receipt split over several invoices can be moved between them
 * (`payments.allocate` with `payments.read`); a refund payout never is.
 * Listing needs `payments.list`.
 */
export function PaymentHistory({ invoiceId, contactName }: PaymentHistoryProps) {
  const center = useCenterContext();
  const canList = center.has("payments.list");
  const canReverse = center.has("payments.reverse");
  const canReallocate = center.has("payments.allocate") && center.has("payments.read");
  const payments = useInvoicePayments(invoiceId, canList);
  const [reversing, setReversing] = useState<InvoicePayment | null>(null);
  const [reallocating, setReallocating] = useState<string | null>(null);

  if (!canList) {
    return (
      <p className="text-[length:var(--text-xs)] text-ink-500">
        Bạn chưa có quyền xem các khoản đã thu.
      </p>
    );
  }

  return (
    <section aria-label="Lịch sử thu" className="flex flex-col gap-2">
      {payments.isPending ? (
        <HvStateBlock state="loading" title="Đang tải khoản đã thu…" compact />
      ) : payments.isError ? (
        <HvStateBlock
          state="error"
          compact
          title="Không tải được khoản đã thu"
          description="Kiểm tra kết nối rồi thử lại."
          onRetry={() => void payments.refetch()}
        />
      ) : payments.data.length === 0 ? (
        <p className="text-[length:var(--text-xs)] text-ink-500">Chưa có khoản thu nào.</p>
      ) : (
        <ul className="divide-y divide-line-200">
          {payments.data.map((payment) => {
            const open = !payment.is_reversal && !payment.reversed;
            const refund = payment.kind === "refund";
            const when = formatDayMonthYear(payment.received_on);
            return (
              <li key={payment.allocation_id} className="flex flex-col gap-2 py-2">
                <div className="flex flex-wrap items-start justify-between gap-2">
                  <div className="min-w-0">
                    <p
                      className={cn(
                        "font-bold text-ink-900",
                        payment.reversed && "text-ink-500 line-through",
                      )}
                    >
                      {paymentLabel(payment)} {formatMoney(payment.amount)}
                    </p>
                    <p className="text-[length:var(--text-xs)] text-ink-500">
                      {[
                        when,
                        paymentMethodLabels[payment.method],
                        payment.recorded_by_name ? `ghi bởi ${payment.recorded_by_name}` : null,
                        payment.reference_code,
                      ]
                        .filter((part): part is string => Boolean(part))
                        .join(" · ")}
                      {payment.reversed ? " · đã đảo" : ""}
                    </p>
                  </div>
                  <div className="flex flex-wrap gap-2">
                    {canReallocate && open && !refund ? (
                      <HvButton
                        type="button"
                        variant="outline"
                        size="xs"
                        aria-label={`Phân bổ lại ${formatMoney(payment.amount)} ngày ${when}`}
                        onClick={() =>
                          setReallocating((current) =>
                            current === payment.payment_id ? null : payment.payment_id,
                          )
                        }
                      >
                        Phân bổ lại
                      </HvButton>
                    ) : null}
                    {canReverse && open ? (
                      <HvButton
                        type="button"
                        variant="danger-outline"
                        size="xs"
                        aria-label={
                          refund
                            ? `Đảo khoản hoàn tiền ${formatMoney(Math.abs(payment.amount))} ngày ${when}`
                            : `Đảo bút toán ${formatMoney(payment.amount)} ngày ${when}`
                        }
                        onClick={() => setReversing(payment)}
                      >
                        Đảo bút toán
                      </HvButton>
                    ) : null}
                  </div>
                </div>
                {reallocating === payment.payment_id ? (
                  <ReallocationPanel
                    paymentId={payment.payment_id}
                    contactName={contactName}
                    onDone={() => setReallocating(null)}
                  />
                ) : null}
              </li>
            );
          })}
        </ul>
      )}
      {reversing ? (
        <ReversePaymentDialog
          invoiceId={invoiceId}
          payment={reversing}
          onClose={() => setReversing(null)}
        />
      ) : null}
    </section>
  );
}

function paymentLabel(payment: InvoicePayment): string {
  if (payment.kind === "refund") return payment.is_reversal ? "Đảo hoàn tiền" : "Hoàn tiền";
  return payment.is_reversal ? "Bút toán đảo" : "Khoản thu";
}

function ReallocationPanel({
  paymentId,
  contactName,
  onDone,
}: {
  paymentId: string;
  contactName: string;
  onDone: () => void;
}) {
  const payment = usePayment(paymentId);
  if (payment.isPending) {
    return <HvStateBlock state="loading" title="Đang tải phân bổ…" compact />;
  }
  if (payment.isError) {
    return (
      <HvStateBlock
        state="error"
        compact
        title="Không tải được phân bổ"
        description="Kiểm tra kết nối rồi thử lại."
        onRetry={() => void payment.refetch()}
      />
    );
  }
  return (
    <div className="rounded-[var(--radius-lg)] border border-line-200 bg-cream-100 p-3">
      <PaymentAllocationReview
        payment={payment.data}
        contactName={contactName}
        onDone={onDone}
        intro="history"
      />
    </div>
  );
}

function ReversePaymentDialog({
  invoiceId,
  payment,
  onClose,
}: {
  invoiceId: string;
  payment: InvoicePayment;
  onClose: () => void;
}) {
  const formId = useId();
  const form = useForm<ReverseReasonValues>({
    resolver: zodResolver(reverseReasonSchema),
    defaultValues: { reason: "" },
  });
  const mutation = useReversePayment(invoiceId);
  const { errors } = form.formState;
  const refund = payment.kind === "refund";
  const noun = refund ? "khoản hoàn tiền" : "khoản thu";
  const amount = formatMoney(Math.abs(payment.amount));

  const onSubmit = form.handleSubmit((values) => {
    mutation.mutate(
      { paymentId: payment.payment_id, reason: values.reason },
      {
        onSuccess: () => {
          hvToast(`Đã đảo ${noun} ${amount}.`);
          onClose();
        },
        onError: (error) =>
          form.setError("root", {
            type: "server",
            message: paymentErrorMessage(error, `Không đảo được ${noun}. Thử lại sau.`),
          }),
      },
    );
  });

  return (
    <HvModal
      open
      onOpenChange={(open) => {
        if (!open && !mutation.isPending) onClose();
      }}
      title="Đảo bút toán"
      description={
        refund
          ? `Ghi một bút toán ngược ${amount} cho khoản hoàn tiền ngày ${formatDayMonthYear(payment.received_on)}: tiền coi như về lại trung tâm, dòng giảm trên phiếu giữ nguyên.`
          : `Ghi một bút toán ngược ${amount} cho khoản thu ngày ${formatDayMonthYear(payment.received_on)}. Khoản đã thu không bị xoá.`
      }
      footer={
        <>
          <HvButton
            type="button"
            variant="ghost"
            size="sm"
            disabled={mutation.isPending}
            onClick={onClose}
          >
            Huỷ
          </HvButton>
          <HvButton
            type="submit"
            form={formId}
            variant="danger"
            size="sm"
            disabled={mutation.isPending}
          >
            {mutation.isPending ? "Đang đảo…" : `Đảo ${amount}`}
          </HvButton>
        </>
      }
    >
      <form id={formId} onSubmit={(event) => void onSubmit(event)} noValidate>
        <FieldGroup>
          <Field data-invalid={Boolean(errors.reason)}>
            <FieldLabel htmlFor={`${formId}-reason`}>Lý do đảo (bắt buộc)</FieldLabel>
            <textarea
              id={`${formId}-reason`}
              placeholder="Ví dụ: ghi nhầm phụ huynh"
              aria-invalid={Boolean(errors.reason)}
              className={textareaClassName}
              {...form.register("reason")}
            />
            <FieldError errors={[errors.reason]} />
          </Field>
          <FieldError errors={[errors.root]} />
        </FieldGroup>
      </form>
    </HvModal>
  );
}

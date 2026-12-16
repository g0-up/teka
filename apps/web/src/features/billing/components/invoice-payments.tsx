import { zodResolver } from "@hookform/resolvers/zod";
import { useId, useState } from "react";
import { useForm } from "react-hook-form";

import { HvButton, HvCard, HvModal, HvStateBlock, hvToast } from "@/components/hv";
import { Field, FieldError, FieldGroup, FieldLabel } from "@/components/ui/field";
import { textareaClassName } from "@/lib/forms/textarea-class";
import { cn, formatMoney } from "@/lib/utils";

import { useInvoicePayments, useReversePayment } from "../hooks/use-invoice";
import { invoiceErrorMessage } from "../lib/invoice-errors";
import { formatFullDate, paymentMethodLabels } from "../lib/invoice-status";
import {
  reversePaymentSchema,
  type InvoicePayment,
  type ReversePaymentValues,
} from "../schemas/billing-schemas";
import { noteClassName, sectionTitleClassName } from "./invoice-lines";

export interface InvoicePaymentsProps {
  invoiceId: string;
  /** `payments.reverse`: may post a reversal entry with a reason. */
  canReverse: boolean;
}

/**
 * "Khoản đã thu": the payments allocated to this invoice. A payment is
 * never deleted; a wrong one is reversed with a reason, which posts an
 * opposite entry and reopens what it had paid.
 */
export function InvoicePayments({ invoiceId, canReverse }: InvoicePaymentsProps) {
  const headingId = useId();
  const payments = useInvoicePayments(invoiceId, true);
  const [reversing, setReversing] = useState<InvoicePayment | null>(null);

  return (
    <HvCard variant="flat" className="flex flex-col gap-3">
      <section aria-labelledby={headingId} className="flex flex-col gap-2">
        <h2 id={headingId} className={sectionTitleClassName}>
          Khoản đã thu
        </h2>
        <p className={noteClassName}>Không xoá khoản thu; ghi sai thì đảo bút toán có lý do.</p>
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
          <p className={cn(noteClassName, "py-2")}>
            Chưa có khoản thu nào. Ghi nhận ở màn Thu tiền.
          </p>
        ) : (
          <ul className="divide-y divide-line-200">
            {payments.data.map((payment) => (
              <PaymentRow
                key={payment.allocation_id}
                payment={payment}
                canReverse={canReverse}
                onReverse={() => setReversing(payment)}
              />
            ))}
          </ul>
        )}
      </section>
      {reversing ? (
        <ReversePaymentDialog
          invoiceId={invoiceId}
          payment={reversing}
          onClose={() => setReversing(null)}
        />
      ) : null}
    </HvCard>
  );
}

function PaymentRow({
  payment,
  canReverse,
  onReverse,
}: {
  payment: InvoicePayment;
  canReverse: boolean;
  onReverse: () => void;
}) {
  const method = paymentMethodLabels[payment.method] ?? payment.method;
  const details = [
    formatFullDate(payment.received_on),
    method,
    payment.recorded_by_name ? `ghi bởi ${payment.recorded_by_name}` : null,
    payment.reference_code,
  ]
    .filter((part): part is string => Boolean(part))
    .join(" · ");
  return (
    <li className="flex items-start justify-between gap-3 py-2.5">
      <div className="min-w-0">
        <p
          className={cn("font-bold text-ink-900", payment.reversed && "text-ink-500 line-through")}
        >
          {payment.is_reversal ? "Bút toán đảo" : "Khoản thu"}
        </p>
        <p className={noteClassName}>
          {details}
          {payment.reversed ? " · đã đảo" : ""}
        </p>
      </div>
      <div className="flex shrink-0 items-center gap-2">
        <span
          className={cn(
            "font-display text-[length:var(--text-body-sm)] font-bold tabular-nums text-ink-900",
            payment.reversed && "text-ink-500 line-through",
          )}
        >
          {formatMoney(payment.amount)}
        </span>
        {canReverse && !payment.is_reversal && !payment.reversed ? (
          <HvButton
            type="button"
            variant="danger-outline"
            size="xs"
            aria-label={`Đảo bút toán ${formatMoney(payment.amount)} ngày ${formatFullDate(payment.received_on)}`}
            onClick={onReverse}
          >
            Đảo bút toán
          </HvButton>
        ) : null}
      </div>
    </li>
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
  const form = useForm<ReversePaymentValues>({
    resolver: zodResolver(reversePaymentSchema),
    defaultValues: { reason: "" },
  });
  const mutation = useReversePayment(invoiceId);
  const { errors } = form.formState;

  const onSubmit = form.handleSubmit((values) => {
    mutation.mutate(
      { paymentId: payment.payment_id, reason: values.reason },
      {
        onSuccess: () => {
          hvToast(`Đã đảo khoản thu ${formatMoney(payment.amount)}.`);
          onClose();
        },
        onError: (error) =>
          form.setError("root", {
            type: "server",
            message: invoiceErrorMessage(error, "Không đảo được khoản thu. Thử lại sau."),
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
      description={`Ghi một bút toán ngược ${formatMoney(payment.amount)} cho khoản thu ngày ${formatFullDate(payment.received_on)}. Khoản đã thu không bị xoá.`}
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
            {mutation.isPending ? "Đang đảo…" : `Đảo ${formatMoney(payment.amount)}`}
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

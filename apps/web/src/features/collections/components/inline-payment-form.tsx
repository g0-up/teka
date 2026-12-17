import { zodResolver } from "@hookform/resolvers/zod";
import { useId, useState } from "react";
import { useForm, useWatch } from "react-hook-form";
import { z } from "zod";

import { HvButton, HvNotice, HvSelect, hvToast } from "@/components/hv";
import { MoneyInput } from "@/components/shared/money-input";
import { Field, FieldDescription, FieldError, FieldGroup, FieldLabel } from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import { ApiError } from "@/lib/api/errors";
import { useApiFormErrors } from "@/lib/forms/use-api-form-errors";
import { formatMoney, localTodayIso } from "@/lib/utils";

import { PaymentAllocationReview } from "./payment-allocation-review";
import { useInvalidateCollectionViews, useRecordPayment } from "../hooks/use-collections";
import {
  changedTargetOutstanding,
  paymentErrorMessage,
  paymentMethodOptions,
} from "../lib/collections-format";
import {
  recordPaymentInputSchema,
  type PaymentMethod,
  type PaymentResponse,
  type RecordPaymentInput,
} from "../schemas/collections-schemas";

/** The invoice a payment is aimed at, as the screen shows it. */
export interface PaymentTarget {
  invoiceId: string;
  /** "Nguyễn An · Đợt 2" — names the invoice in the notes and the select. */
  label: string;
  outstanding: number;
}

const NO_TARGET = "none";

/** The received date is a day the money already came in: never after today. */
function notAfterToday(value: string): boolean {
  return value <= localTodayIso();
}

const inlinePaymentSchema = recordPaymentInputSchema.refine(
  (values) => notAfterToday(values.received_on),
  { path: ["received_on"], message: "Ngày nhận không được sau hôm nay" },
);

const settleSchema = z.object({
  method: recordPaymentInputSchema.shape.method,
  received_on: recordPaymentInputSchema.shape.received_on.refine(notAfterToday, {
    message: "Ngày nhận không được sau hôm nay",
  }),
});

type SettleValues = z.infer<typeof settleSchema>;

export interface InlinePaymentFormProps {
  contactId: string;
  contactName: string;
  /** Set on an invoice row or a student card; absent on a contact row. */
  target?: PaymentTarget;
  onClose: () => void;
}

/**
 * Records a payment in place. With a target the money pays that invoice
 * first and only the rest moves on; "Không gắn phiếu" and a contact row
 * leave the whole split to the oldest-first order across the contact's
 * month and cycle invoices. After the write the split is shown, and can be
 * moved by `payments.allocate` holders.
 */
export function InlinePaymentForm({
  contactId,
  contactName,
  target,
  onClose,
}: InlinePaymentFormProps) {
  const idBase = useId();
  const [payment, setPayment] = useState<PaymentResponse | null>(null);
  const form = useForm<RecordPaymentInput>({
    resolver: zodResolver(inlinePaymentSchema),
    defaultValues: {
      contact_id: contactId,
      amount: 0,
      method: "cash",
      received_on: localTodayIso(),
      reference_code: "",
      note: "",
      target_invoice_id: target?.invoiceId,
    },
  });
  const handleFieldErrors = useApiFormErrors(form);
  const record = useRecordPayment();
  const amount = useWatch({ control: form.control, name: "amount" });
  const method = useWatch({ control: form.control, name: "method" });
  const targetId = useWatch({ control: form.control, name: "target_invoice_id" });
  const { errors } = form.formState;

  const onSubmit = form.handleSubmit((values) => {
    record.mutate(values, {
      onSuccess: setPayment,
      onError: (error) => {
        if (error instanceof ApiError && error.fields && Object.keys(error.fields).length > 0) {
          handleFieldErrors(error);
          return;
        }
        form.setError("root", {
          type: "server",
          message: paymentErrorMessage(error, "Không ghi nhận được khoản thu. Thử lại sau."),
        });
      },
    });
  });

  const heading = target
    ? `Ghi nhận khoản thu cho ${target.label}`
    : `Ghi nhận khoản thu từ ${contactName}`;

  if (payment) {
    return (
      <section aria-label={heading} className={panelClassName}>
        <PaymentAllocationReview payment={payment} contactName={contactName} onDone={onClose} />
      </section>
    );
  }

  return (
    <form
      aria-label={heading}
      className={panelClassName}
      onSubmit={(event) => void onSubmit(event)}
      noValidate
    >
      <FieldGroup>
        <p className="font-bold text-ink-900">{heading}</p>
        {target ? (
          <Field data-invalid={Boolean(errors.target_invoice_id)}>
            <FieldLabel htmlFor={`${idBase}-target`}>Ghi vào</FieldLabel>
            <HvSelect
              id={`${idBase}-target`}
              sheetTitle="Ghi vào"
              className="w-full"
              options={[
                { value: target.invoiceId, label: `Phiếu ${target.label}` },
                { value: NO_TARGET, label: "Không gắn phiếu (tự phân bổ theo thứ tự)" },
              ]}
              value={targetId ?? NO_TARGET}
              onValueChange={(value) =>
                form.setValue("target_invoice_id", value === NO_TARGET ? undefined : value)
              }
              aria-invalid={Boolean(errors.target_invoice_id)}
            />
            <FieldDescription>
              {targetId
                ? `Khoản này ghi vào ${target.label} trước; chỉ phần dư mới trả sang phiếu khác.`
                : "Tiền trả cho phiếu cũ nhất của phụ huynh trước, cả phiếu tháng lẫn phiếu đợt."}
            </FieldDescription>
            <FieldError errors={[errors.target_invoice_id]} />
          </Field>
        ) : (
          <p className="text-[length:var(--text-xs)] text-ink-500">
            Tiền trả cho phiếu cũ nhất của phụ huynh trước, cả phiếu tháng lẫn phiếu đợt.
          </p>
        )}
        <Field data-invalid={Boolean(errors.amount)}>
          <FieldLabel htmlFor={`${idBase}-amount`}>Số tiền nhận (₫)</FieldLabel>
          <div className="flex flex-wrap items-center gap-2">
            <MoneyInput
              id={`${idBase}-amount`}
              value={amount}
              onChange={(next) => form.setValue("amount", next, { shouldValidate: true })}
              aria-invalid={Boolean(errors.amount)}
            />
            {target && target.outstanding > 0 ? (
              <HvButton
                type="button"
                variant="outline"
                size="sm"
                onClick={() =>
                  form.setValue("amount", target.outstanding, { shouldValidate: true })
                }
              >
                Điền số còn nợ
              </HvButton>
            ) : null}
          </div>
          <FieldError errors={[errors.amount]} />
        </Field>
        <div className="grid gap-3 sm:grid-cols-2">
          <Field data-invalid={Boolean(errors.received_on)}>
            <FieldLabel htmlFor={`${idBase}-date`}>Ngày nhận</FieldLabel>
            <Input
              id={`${idBase}-date`}
              type="date"
              max={localTodayIso()}
              aria-invalid={Boolean(errors.received_on)}
              {...form.register("received_on")}
            />
            <FieldError errors={[errors.received_on]} />
          </Field>
          <Field data-invalid={Boolean(errors.method)}>
            <FieldLabel htmlFor={`${idBase}-method`}>Cách nhận</FieldLabel>
            <HvSelect
              id={`${idBase}-method`}
              sheetTitle="Cách nhận"
              searchNoun="cách nhận"
              className="w-full"
              options={paymentMethodOptions}
              value={method}
              onValueChange={(value) =>
                form.setValue("method", value as PaymentMethod, { shouldValidate: true })
              }
              aria-invalid={Boolean(errors.method)}
            />
            <FieldError errors={[errors.method]} />
          </Field>
          <Field data-invalid={Boolean(errors.reference_code)}>
            <FieldLabel htmlFor={`${idBase}-reference`}>Mã tham chiếu</FieldLabel>
            <Input
              id={`${idBase}-reference`}
              aria-invalid={Boolean(errors.reference_code)}
              {...form.register("reference_code")}
            />
            <FieldDescription>Không bắt buộc — mã giao dịch chuyển khoản, nếu có</FieldDescription>
            <FieldError errors={[errors.reference_code]} />
          </Field>
          <Field data-invalid={Boolean(errors.note)}>
            <FieldLabel htmlFor={`${idBase}-note`}>Ghi chú</FieldLabel>
            <Input
              id={`${idBase}-note`}
              aria-invalid={Boolean(errors.note)}
              {...form.register("note")}
            />
            <FieldError errors={[errors.note]} />
          </Field>
        </div>
        <FieldError errors={[errors.root]} />
        <div className="flex flex-wrap justify-end gap-2">
          <HvButton type="button" variant="ghost" size="sm" onClick={onClose}>
            Huỷ
          </HvButton>
          <HvButton type="submit" size="sm" disabled={record.isPending}>
            {record.isPending ? "Đang lưu…" : "Ghi nhận"}
          </HvButton>
        </div>
      </FieldGroup>
    </form>
  );
}

export interface SettleInvoiceFormProps {
  contactId: string;
  contactName: string;
  target: PaymentTarget;
  onClose: () => void;
}

/**
 * "Đã đóng đủ": records exactly what the invoice owes, guarded by that
 * amount. When the invoice moved in the meantime the API writes nothing and
 * answers with the new figure; the views refresh and the form asks again
 * with it.
 */
export function SettleInvoiceForm({
  contactId,
  contactName,
  target,
  onClose,
}: SettleInvoiceFormProps) {
  const idBase = useId();
  const [expected, setExpected] = useState(target.outstanding);
  const [changed, setChanged] = useState(false);
  const form = useForm<SettleValues>({
    resolver: zodResolver(settleSchema),
    defaultValues: { method: "cash", received_on: localTodayIso() },
  });
  const handleFieldErrors = useApiFormErrors(form);
  const record = useRecordPayment();
  const invalidate = useInvalidateCollectionViews();
  const method = useWatch({ control: form.control, name: "method" });
  const { errors } = form.formState;

  const onSubmit = form.handleSubmit((values) => {
    record.mutate(
      {
        contact_id: contactId,
        amount: expected,
        method: values.method,
        received_on: values.received_on,
        target_invoice_id: target.invoiceId,
        expect_target_outstanding: expected,
      },
      {
        onSuccess: (payment) => {
          hvToast(`Đã ghi nhận ${formatMoney(payment.amount)} từ ${contactName}.`, {
            variant: "success",
          });
          onClose();
        },
        onError: (error) => {
          const current = changedTargetOutstanding(error);
          if (current !== null) {
            invalidate();
            setExpected(current);
            setChanged(true);
            return;
          }
          if (error instanceof ApiError && error.fields && Object.keys(error.fields).length > 0) {
            handleFieldErrors(error);
            return;
          }
          form.setError("root", {
            type: "server",
            message: paymentErrorMessage(error, "Không ghi nhận được khoản thu. Thử lại sau."),
          });
        },
      },
    );
  });

  const heading = `Xác nhận ${target.label} đã đóng đủ`;

  return (
    <form
      aria-label={heading}
      className={panelClassName}
      onSubmit={(event) => void onSubmit(event)}
      noValidate
    >
      <FieldGroup>
        <p className="font-bold text-ink-900">{heading}</p>
        {changed ? (
          <HvNotice tone="warning" title="Số còn nợ vừa thay đổi">
            {expected === 0
              ? "Phiếu vừa được đóng đủ ở nơi khác. Không cần thu thêm."
              : `Phiếu giờ còn nợ ${formatMoney(expected)}. Kiểm tra lại với phụ huynh rồi xác nhận.`}
          </HvNotice>
        ) : null}
        <p className="text-[length:var(--text-body-sm)] text-ink-700">
          Ghi nhận <strong>{formatMoney(expected)}</strong> từ {contactName}, đúng số phiếu còn nợ.
        </p>
        <div className="grid gap-3 sm:grid-cols-2">
          <Field data-invalid={Boolean(errors.received_on)}>
            <FieldLabel htmlFor={`${idBase}-date`}>Ngày nhận</FieldLabel>
            <Input
              id={`${idBase}-date`}
              type="date"
              max={localTodayIso()}
              aria-invalid={Boolean(errors.received_on)}
              {...form.register("received_on")}
            />
            <FieldError errors={[errors.received_on]} />
          </Field>
          <Field data-invalid={Boolean(errors.method)}>
            <FieldLabel htmlFor={`${idBase}-method`}>Cách nhận</FieldLabel>
            <HvSelect
              id={`${idBase}-method`}
              sheetTitle="Cách nhận"
              searchNoun="cách nhận"
              className="w-full"
              options={paymentMethodOptions}
              value={method}
              onValueChange={(value) =>
                form.setValue("method", value as PaymentMethod, { shouldValidate: true })
              }
              aria-invalid={Boolean(errors.method)}
            />
            <FieldError errors={[errors.method]} />
          </Field>
        </div>
        <FieldError errors={[errors.root]} />
        <div className="flex flex-wrap justify-end gap-2">
          <HvButton type="button" variant="ghost" size="sm" onClick={onClose}>
            {expected === 0 ? "Đóng" : "Huỷ"}
          </HvButton>
          {expected > 0 ? (
            <HvButton type="submit" size="sm" disabled={record.isPending}>
              {record.isPending ? "Đang lưu…" : `Xác nhận đã đóng ${formatMoney(expected)}`}
            </HvButton>
          ) : null}
        </div>
      </FieldGroup>
    </form>
  );
}

const panelClassName =
  "flex flex-col gap-3 rounded-[var(--radius-lg)] border border-line-200 bg-cream-100 p-3";

import { zodResolver } from "@hookform/resolvers/zod";
import { useState } from "react";
import { Controller, useForm } from "react-hook-form";

import { HvButton } from "@/components/hv";
import { MoneyInput } from "@/components/shared/money-input";
import { Field, FieldDescription, FieldError, FieldGroup, FieldLabel } from "@/components/ui/field";
import { textareaClassName } from "@/lib/forms/textarea-class";

import { useAddInvoiceAdjustment } from "../hooks/use-invoice";
import { invoiceErrorMessage } from "../lib/invoice-errors";
import { discountFormSchema, type DiscountFormValues } from "../schemas/billing-schemas";

/** "+ Thêm khoản giảm", opening the discount form in place. */
export function DiscountAdder({ invoiceId }: { invoiceId: string }) {
  const [open, setOpen] = useState(false);
  if (!open) {
    return (
      <div>
        <HvButton type="button" variant="outline" size="xs" onClick={() => setOpen(true)}>
          + Thêm khoản giảm
        </HvButton>
      </div>
    );
  }
  return <DiscountForm invoiceId={invoiceId} onDone={() => setOpen(false)} />;
}

export interface DiscountFormProps {
  invoiceId: string;
  onDone: () => void;
}

/**
 * A fixed amount off with a required reason. The API refuses a discount
 * that takes the total below zero (or below what was paid); its bound is
 * shown as the form error.
 */
export function DiscountForm({ invoiceId, onDone }: DiscountFormProps) {
  const form = useForm<DiscountFormValues>({
    resolver: zodResolver(discountFormSchema),
    defaultValues: { amount: 0, reason: "" },
  });
  const mutation = useAddInvoiceAdjustment(invoiceId);
  const { errors } = form.formState;

  const onSubmit = form.handleSubmit((values) => {
    mutation.mutate(
      { kind: "discount", amount: values.amount, reason: values.reason },
      {
        onSuccess: onDone,
        onError: (error) =>
          form.setError("root", {
            type: "server",
            message: invoiceErrorMessage(error, "Không thêm được khoản giảm. Thử lại sau."),
          }),
      },
    );
  });

  return (
    <form
      aria-label="Thêm khoản giảm"
      className="rounded-[var(--radius-md)] border-2 border-line-200 bg-cream-100 p-3"
      onSubmit={(event) => void onSubmit(event)}
      noValidate
    >
      <FieldGroup>
        <Field data-invalid={Boolean(errors.amount)}>
          <FieldLabel htmlFor="discount-amount">Số tiền giảm (₫)</FieldLabel>
          <Controller
            control={form.control}
            name="amount"
            render={({ field }) => (
              <MoneyInput
                id="discount-amount"
                autoComplete="off"
                aria-invalid={Boolean(errors.amount)}
                value={field.value}
                onChange={field.onChange}
                onBlur={field.onBlur}
              />
            )}
          />
          <FieldDescription>
            Giảm theo số tiền cố định, không theo phần trăm. Tổng sau giảm không được âm.
          </FieldDescription>
          <FieldError errors={[errors.amount]} />
        </Field>
        <Field data-invalid={Boolean(errors.reason)}>
          <FieldLabel htmlFor="discount-reason">Lý do giảm (bắt buộc)</FieldLabel>
          <textarea
            id="discount-reason"
            placeholder="Ví dụ: học sinh cũ quay lại"
            aria-invalid={Boolean(errors.reason)}
            className={textareaClassName}
            {...form.register("reason")}
          />
          <FieldError errors={[errors.reason]} />
        </Field>
        <FieldError errors={[errors.root]} />
        <div className="flex flex-wrap justify-end gap-2">
          <HvButton type="button" variant="ghost" size="sm" onClick={onDone}>
            Thôi
          </HvButton>
          <HvButton type="submit" size="sm" disabled={mutation.isPending}>
            {mutation.isPending ? "Đang thêm…" : "Thêm khoản giảm"}
          </HvButton>
        </div>
      </FieldGroup>
    </form>
  );
}

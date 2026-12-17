import { zodResolver } from "@hookform/resolvers/zod";
import { useState } from "react";
import { useForm, useWatch } from "react-hook-form";

import { HvButton } from "@/components/hv";
import { Field, FieldDescription, FieldError, FieldGroup, FieldLabel } from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import { textareaClassName } from "@/lib/forms/textarea-class";
import { formatMoney } from "@/lib/utils";

import { useAddInvoiceAdjustment } from "../hooks/use-invoice";
import { invoiceErrorMessage } from "../lib/invoice-errors";
import { adjustmentInputSchema, type AdjustmentInput } from "../schemas/billing-schemas";

export interface PlainAdjustmentAdderProps {
  invoiceId: string;
  totalDue: number;
}

/** "+ Điều chỉnh thủ công": a signed amount with a reason, on a month invoice. */
export function PlainAdjustmentAdder({ invoiceId, totalDue }: PlainAdjustmentAdderProps) {
  const [open, setOpen] = useState(false);
  if (!open) {
    return (
      <div>
        <HvButton type="button" variant="outline" size="xs" onClick={() => setOpen(true)}>
          + Điều chỉnh thủ công
        </HvButton>
      </div>
    );
  }
  return (
    <PlainAdjustmentForm invoiceId={invoiceId} totalDue={totalDue} onDone={() => setOpen(false)} />
  );
}

interface PlainAdjustmentFormProps extends PlainAdjustmentAdderProps {
  onDone: () => void;
}

function PlainAdjustmentForm({ invoiceId, totalDue, onDone }: PlainAdjustmentFormProps) {
  const form = useForm<AdjustmentInput>({
    resolver: zodResolver(adjustmentInputSchema),
    defaultValues: { amount: 0, reason: "" },
  });
  const mutation = useAddInvoiceAdjustment(invoiceId);
  const amount = useWatch({ control: form.control, name: "amount" });
  const { errors } = form.formState;
  const newTotal = totalDue + (Number.isFinite(amount) ? amount : 0);

  const onSubmit = form.handleSubmit((values) => {
    mutation.mutate(
      { kind: "adjustment", amount: values.amount, reason: values.reason },
      {
        onSuccess: onDone,
        onError: (error) =>
          form.setError("root", {
            type: "server",
            message: invoiceErrorMessage(error, "Không lưu được điều chỉnh. Thử lại sau."),
          }),
      },
    );
  });

  return (
    <form
      aria-label="Điều chỉnh thủ công"
      className="rounded-[var(--radius-md)] border-2 border-line-200 bg-cream-100 p-3"
      onSubmit={(event) => void onSubmit(event)}
      noValidate
    >
      <FieldGroup>
        <Field data-invalid={Boolean(errors.amount)}>
          <FieldLabel htmlFor="plain-adjustment-amount">Số tiền điều chỉnh (đồng)</FieldLabel>
          <Input
            id="plain-adjustment-amount"
            type="number"
            step={10000}
            inputMode="numeric"
            aria-invalid={Boolean(errors.amount)}
            {...form.register("amount", { valueAsNumber: true })}
          />
          <FieldDescription>Số dương để tăng, số âm để giảm.</FieldDescription>
          <FieldError errors={[errors.amount]} />
        </Field>
        <Field data-invalid={Boolean(errors.reason)}>
          <FieldLabel htmlFor="plain-adjustment-reason">Lý do</FieldLabel>
          <textarea
            id="plain-adjustment-reason"
            aria-invalid={Boolean(errors.reason)}
            className={textareaClassName}
            {...form.register("reason")}
          />
          <FieldError errors={[errors.reason]} />
        </Field>
        <p className="text-[length:var(--text-body-sm)] text-ink-700">
          Tổng mới: <span className="font-display font-bold">{formatMoney(newTotal)}</span>
        </p>
        <FieldError errors={[errors.root]} />
        <div className="flex flex-wrap justify-end gap-2">
          <HvButton type="button" variant="ghost" size="sm" onClick={onDone}>
            Thôi
          </HvButton>
          <HvButton type="submit" size="sm" disabled={mutation.isPending}>
            {mutation.isPending ? "Đang lưu…" : "Lưu điều chỉnh"}
          </HvButton>
        </div>
      </FieldGroup>
    </form>
  );
}

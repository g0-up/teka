import { zodResolver } from "@hookform/resolvers/zod";
import { useState } from "react";
import { Controller, useForm, useWatch } from "react-hook-form";
import { Link } from "react-router";

import { HvButton, HvChip } from "@/components/hv";
import { MoneyInput } from "@/components/shared/money-input";
import { Field, FieldDescription, FieldError, FieldGroup, FieldLabel } from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import { formatMoney } from "@/lib/utils";

import { useChargeCatalog } from "../hooks/use-catalog-items";
import { useAddInvoiceAdjustment } from "../hooks/use-invoice";
import { invoiceErrorMessage } from "../lib/invoice-errors";
import {
  chargeFormSchema,
  type CatalogItem,
  type ChargeFormValues,
} from "../schemas/billing-schemas";
import { noteClassName } from "./invoice-lines";

/** The center page's catalog section. */
export const CATALOG_SETTINGS_HREF = "/center#danh-muc-hoc-phi";

interface Draft {
  item: CatalogItem | null;
}

export interface ChargeAdderProps {
  invoiceId: string;
  /** The owner manages the catalog; others only pick from it. */
  canManageCatalog: boolean;
}

/**
 * "Thêm nhanh từ danh mục": one chip per catalog charge, plus "Khoản khác…"
 * for a free-form charge. A chip opens the form prefilled with the item's
 * price, which stays editable for this invoice.
 */
export function ChargeAdder({ invoiceId, canManageCatalog }: ChargeAdderProps) {
  const catalog = useChargeCatalog(true);
  const [draft, setDraft] = useState<Draft | null>(null);
  const items = catalog.data ?? [];

  return (
    <div className="flex flex-col gap-3">
      <div
        className="flex flex-wrap items-center gap-2"
        role="group"
        aria-label="Thêm nhanh từ danh mục"
      >
        {items.map((item) => (
          <HvChip
            key={item.id}
            size="sm"
            pressed={draft?.item?.id === item.id}
            onClick={() => setDraft({ item })}
          >
            + {item.name}
            {item.default_amount !== null ? ` · ${formatMoney(item.default_amount)}` : ""}
          </HvChip>
        ))}
        <HvChip
          size="sm"
          pressed={draft !== null && draft.item === null}
          onClick={() => setDraft({ item: null })}
        >
          + Khoản khác…
        </HvChip>
        {canManageCatalog ? (
          <Link
            to={CATALOG_SETTINGS_HREF}
            className="text-[length:var(--text-xs)] font-extrabold text-sky-500 hover:text-sky-600"
          >
            Quản lý danh mục
          </Link>
        ) : null}
      </div>
      {catalog.isError ? (
        <p className={noteClassName}>Không tải được danh mục; vẫn thêm được khoản tự nhập.</p>
      ) : null}
      {draft ? (
        <ChargeForm
          // A different chip starts a fresh form with that item's price.
          key={draft.item?.id ?? "free-form"}
          invoiceId={invoiceId}
          item={draft.item}
          onDone={() => setDraft(null)}
        />
      ) : null}
    </div>
  );
}

export interface ChargeFormProps {
  invoiceId: string;
  /** The catalog item being added, or null for a free-form charge. */
  item: CatalogItem | null;
  onDone: () => void;
}

export function ChargeForm({ invoiceId, item, onDone }: ChargeFormProps) {
  const form = useForm<ChargeFormValues>({
    resolver: zodResolver(chargeFormSchema),
    defaultValues: {
      catalog_item_id: item?.id ?? null,
      name: "",
      quantity: 1,
      unit_amount: item?.default_amount ?? 0,
    },
  });
  const mutation = useAddInvoiceAdjustment(invoiceId);
  const quantity = useWatch({ control: form.control, name: "quantity" });
  const unitAmount = useWatch({ control: form.control, name: "unit_amount" });
  const { errors } = form.formState;
  const lineTotal = Number.isInteger(quantity) && quantity > 0 ? quantity * unitAmount : 0;
  const priceEdited =
    item !== null && item.default_amount !== null && unitAmount !== item.default_amount;

  const onSubmit = form.handleSubmit((values) => {
    const input = values.catalog_item_id
      ? {
          kind: "other_charge" as const,
          catalog_item_id: values.catalog_item_id,
          quantity: values.quantity,
          unit_amount: values.unit_amount,
        }
      : {
          kind: "other_charge" as const,
          reason: values.name,
          quantity: values.quantity,
          unit_amount: values.unit_amount,
        };
    mutation.mutate(input, {
      onSuccess: onDone,
      onError: (error) =>
        form.setError("root", {
          type: "server",
          message: invoiceErrorMessage(error, "Không thêm được khoản thu. Thử lại sau."),
        }),
    });
  });

  return (
    <form
      aria-label={item ? `Thêm ${item.name}` : "Thêm khoản khác"}
      className="rounded-[var(--radius-md)] border-2 border-line-200 bg-cream-100 p-3"
      onSubmit={(event) => void onSubmit(event)}
      noValidate
    >
      <FieldGroup>
        {item ? (
          <p className="font-bold text-ink-900">{item.name}</p>
        ) : (
          <Field data-invalid={Boolean(errors.name)}>
            <FieldLabel htmlFor="charge-name">Tên khoản</FieldLabel>
            <Input
              id="charge-name"
              autoComplete="off"
              placeholder="Ví dụ: Phí thi thử"
              aria-invalid={Boolean(errors.name)}
              {...form.register("name")}
            />
            <FieldError errors={[errors.name]} />
          </Field>
        )}
        <div className="grid gap-3 sm:grid-cols-[8rem_1fr]">
          <Field data-invalid={Boolean(errors.quantity)}>
            <FieldLabel htmlFor="charge-quantity">Số lượng</FieldLabel>
            <Input
              id="charge-quantity"
              type="number"
              inputMode="numeric"
              min={1}
              max={99}
              aria-invalid={Boolean(errors.quantity)}
              {...form.register("quantity", { valueAsNumber: true })}
            />
            <FieldError errors={[errors.quantity]} />
          </Field>
          <Field data-invalid={Boolean(errors.unit_amount)}>
            <FieldLabel htmlFor="charge-unit">Số tiền (₫)</FieldLabel>
            <Controller
              control={form.control}
              name="unit_amount"
              render={({ field }) => (
                <MoneyInput
                  id="charge-unit"
                  autoComplete="off"
                  aria-invalid={Boolean(errors.unit_amount)}
                  value={field.value}
                  onChange={field.onChange}
                  onBlur={field.onBlur}
                />
              )}
            />
            {priceEdited && item?.default_amount != null ? (
              <FieldDescription>
                Giá danh mục {formatMoney(item.default_amount)} · đã sửa cho hoá đơn này
              </FieldDescription>
            ) : null}
            <FieldError errors={[errors.unit_amount]} />
          </Field>
        </div>
        <p className="text-[length:var(--text-body-sm)] text-ink-700">
          Thành tiền: <span className="font-display font-bold">{formatMoney(lineTotal)}</span>
        </p>
        <FieldError errors={[errors.root]} />
        <div className="flex flex-wrap justify-end gap-2">
          <HvButton type="button" variant="ghost" size="sm" onClick={onDone}>
            Thôi
          </HvButton>
          <HvButton type="submit" size="sm" disabled={mutation.isPending}>
            {mutation.isPending ? "Đang thêm…" : "Thêm"}
          </HvButton>
        </div>
      </FieldGroup>
    </form>
  );
}

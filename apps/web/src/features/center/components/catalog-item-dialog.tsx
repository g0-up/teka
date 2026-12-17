import { zodResolver } from "@hookform/resolvers/zod";
import { Controller, useForm } from "react-hook-form";

import { HvButton, HvModal, hvToast } from "@/components/hv";
import { MoneyInput } from "@/components/shared/money-input";
import { Field, FieldDescription, FieldError, FieldLabel } from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import { ApiError } from "@/lib/api/errors";
import { useApiFormErrors } from "@/lib/forms/use-api-form-errors";

import { useCreateCatalogItem, useUpdateCatalogItem } from "../hooks/use-billing-catalog";
import {
  catalogItemFormSchema,
  toCatalogItemPayload,
  type CatalogItem,
  type CatalogItemFormValues,
  type CatalogKind,
} from "../schemas/billing-catalog-schemas";

/** The API's code for a name already used in the same list, case aside. */
const NAME_TAKEN_CODE = "CATALOG_NAME_TAKEN";

const COPY: Record<
  CatalogKind,
  { addTitle: string; editTitle: string; nameLabel: string; added: string; taken: string }
> = {
  other_charge: {
    addTitle: "Thêm khoản thu khác",
    editTitle: "Sửa khoản thu khác",
    nameLabel: "Tên khoản thu",
    added: "Đã thêm khoản thu khác",
    taken: "Danh sách đã có khoản thu tên này.",
  },
  refund_reason: {
    addTitle: "Thêm lý do hoàn tiền",
    editTitle: "Sửa lý do hoàn tiền",
    nameLabel: "Lý do",
    added: "Đã thêm lý do hoàn tiền",
    taken: "Danh sách đã có lý do này.",
  },
};

export interface CatalogItemDialogProps {
  onOpenChange: (open: boolean) => void;
  kind: CatalogKind;
  /** The item being edited; omitted to add a new one. */
  item?: CatalogItem;
}

/**
 * Add or edit one catalog item. Mounted only while open, so the form always
 * starts from the item (or blank) and never keeps a discarded draft.
 */
export function CatalogItemDialog({ onOpenChange, kind, item }: CatalogItemDialogProps) {
  const createMutation = useCreateCatalogItem();
  const updateMutation = useUpdateCatalogItem();
  const copy = COPY[kind];
  const isCharge = kind === "other_charge";
  const pending = createMutation.isPending || updateMutation.isPending;

  const form = useForm<CatalogItemFormValues>({
    resolver: zodResolver(catalogItemFormSchema(kind)),
    defaultValues: { name: item?.name ?? "", default_amount: item?.default_amount ?? 0 },
  });
  const handleApiError = useApiFormErrors(form);
  const { errors } = form.formState;

  const onSubmit = form.handleSubmit(async (values) => {
    const input = toCatalogItemPayload(kind, values);
    try {
      if (item) {
        await updateMutation.mutateAsync({ id: item.id, input });
        hvToast("Đã lưu thay đổi", { variant: "success" });
      } else {
        await createMutation.mutateAsync({ kind, ...input });
        hvToast(copy.added, { variant: "success" });
      }
      onOpenChange(false);
    } catch (error) {
      if (error instanceof ApiError && error.code === NAME_TAKEN_CODE) {
        form.setError("name", { type: "server", message: copy.taken });
      } else if (error instanceof ApiError && error.code === "NOT_FOUND") {
        form.setError("root", {
          type: "server",
          message: "Mục này đã bị xoá khỏi danh sách. Đóng hộp thoại để xem danh sách mới.",
        });
      } else {
        handleApiError(error);
      }
    }
  });

  return (
    <HvModal open onOpenChange={onOpenChange} title={item ? copy.editTitle : copy.addTitle}>
      <form onSubmit={(event) => void onSubmit(event)} noValidate className="flex flex-col gap-4">
        <Field data-invalid={Boolean(errors.name)}>
          <FieldLabel htmlFor="catalog-item-name">{copy.nameLabel}</FieldLabel>
          <Input
            id="catalog-item-name"
            autoComplete="off"
            aria-invalid={Boolean(errors.name)}
            {...form.register("name")}
          />
          <FieldError errors={[errors.name]} />
        </Field>
        {isCharge ? (
          <Field data-invalid={Boolean(errors.default_amount)}>
            <FieldLabel htmlFor="catalog-item-amount">Giá mặc định (₫)</FieldLabel>
            <Controller
              control={form.control}
              name="default_amount"
              render={({ field }) => (
                <MoneyInput
                  id="catalog-item-amount"
                  autoComplete="off"
                  aria-invalid={Boolean(errors.default_amount)}
                  value={field.value}
                  onChange={field.onChange}
                  onBlur={field.onBlur}
                />
              )}
            />
            <FieldDescription>Sửa được trên từng hoá đơn.</FieldDescription>
            <FieldError errors={[errors.default_amount]} />
          </Field>
        ) : null}
        <FieldError errors={[errors.root]} />
        <div className="flex justify-end gap-2">
          <HvButton type="button" variant="ghost" onClick={() => onOpenChange(false)}>
            Huỷ
          </HvButton>
          <HvButton type="submit" disabled={pending}>
            {pending ? "Đang lưu…" : item ? "Lưu thay đổi" : "Thêm"}
          </HvButton>
        </div>
      </form>
    </HvModal>
  );
}

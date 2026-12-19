import { zodResolver } from "@hookform/resolvers/zod";
import { PencilIcon } from "lucide-react";
import { useEffect, useMemo, useState } from "react";
import { Controller, useForm } from "react-hook-form";

import { HvButton, HvCard, HvModal, HvSelect, hvToast, type HvSelectOption } from "@/components/hv";
import { Field, FieldError, FieldLabel } from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import { useApiFormErrors } from "@/lib/forms/use-api-form-errors";
import { formatDateTime } from "@/lib/utils/format";

import { useSetTransferAccount, useTransferBanks } from "../hooks/use-center";
import {
  CLEAR_TRANSFER_ACCOUNT,
  transferAccountInputSchema,
  type TransferAccount,
  type TransferAccountFormValues,
  type TransferAccountInput,
} from "../schemas/center-schemas";

export interface TransferInfoSectionProps {
  account: TransferAccount | null;
  updatedAt: string | null;
}

/**
 * Owner-only card for the account printed on tuition notices. Without an
 * account the notices go out with no transfer line.
 */
export function TransferInfoSection({ account, updatedAt }: TransferInfoSectionProps) {
  const [open, setOpen] = useState(false);

  return (
    <HvCard>
      <div className="flex items-start gap-3">
        <div className="min-w-0 flex-1">
          <p className="font-display text-[length:var(--text-md)] font-bold text-ink-900">
            Thông tin chuyển khoản
          </p>
          <p className="mt-1 text-[length:var(--text-xs)] text-ink-500">
            In ở cuối thông báo học phí gửi phụ huynh. Để trống thì thông báo không có dòng chuyển
            khoản.
          </p>
          {account ? (
            <dl className="mt-2 grid grid-cols-[auto_minmax(0,1fr)] gap-x-3 gap-y-1 text-[length:var(--text-sm)]">
              <dt className="text-ink-500">Ngân hàng</dt>
              <dd className="break-words text-ink-900">{account.bank_name}</dd>
              <dt className="text-ink-500">Số tài khoản</dt>
              <dd className="break-all text-ink-900">{account.account_number}</dd>
              <dt className="text-ink-500">Chủ tài khoản</dt>
              <dd className="break-words text-ink-900">{account.account_holder}</dd>
            </dl>
          ) : (
            <p className="mt-2 text-[length:var(--text-sm)] text-ink-500">Chưa có</p>
          )}
          {updatedAt ? (
            <p className="mt-1 text-[length:var(--text-xs)] text-ink-500">
              Cập nhật lúc {formatDateTime(updatedAt)}
            </p>
          ) : null}
        </div>
        <HvButton
          type="button"
          variant="ghost"
          size="sm"
          aria-label="Sửa thông tin chuyển khoản"
          onClick={() => setOpen(true)}
        >
          <PencilIcon aria-hidden className="size-4" />
          Sửa
        </HvButton>
      </div>
      <TransferInfoDialog open={open} onOpenChange={setOpen} current={account} />
    </HvCard>
  );
}

interface TransferInfoDialogProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  current: TransferAccount | null;
}

function formValues(account: TransferAccount | null): TransferAccountFormValues {
  return account
    ? {
        bank_bin: account.bank_bin,
        account_number: account.account_number,
        account_holder: account.account_holder,
      }
    : CLEAR_TRANSFER_ACCOUNT;
}

function TransferInfoDialog({ open, onOpenChange, current }: TransferInfoDialogProps) {
  const mutation = useSetTransferAccount();
  const banks = useTransferBanks(open);
  const form = useForm<TransferAccountFormValues, unknown, TransferAccountInput>({
    resolver: zodResolver(transferAccountInputSchema),
    defaultValues: formValues(current),
  });
  const handleApiError = useApiFormErrors(form);
  const { errors } = form.formState;

  // Re-seed on every open so a discarded draft never survives a close.
  useEffect(() => {
    if (open) {
      form.reset(formValues(current));
    }
  }, [open, current, form]);

  const bankOptions = useMemo<HvSelectOption[]>(
    () =>
      (banks.data ?? []).map((bank) => ({
        value: bank.bin,
        label: bank.short_name,
        meta: bank.name,
      })),
    [banks.data],
  );
  // A saved bank that later left the list still shows on the trigger.
  const savedBank = current ? { value: current.bank_bin, label: current.bank_name } : undefined;

  const save = async (values: TransferAccountInput) => {
    try {
      const saved = await mutation.mutateAsync(values);
      hvToast(
        saved.transfer_account ? "Đã lưu thông tin chuyển khoản" : "Đã xoá thông tin chuyển khoản",
        { variant: "success" },
      );
      onOpenChange(false);
    } catch (error) {
      handleApiError(error);
    }
  };

  const onSubmit = form.handleSubmit(save);

  return (
    <HvModal open={open} onOpenChange={onOpenChange} title="Sửa thông tin chuyển khoản">
      <form onSubmit={(event) => void onSubmit(event)} noValidate className="flex flex-col gap-4">
        <Field data-invalid={Boolean(errors.bank_bin)}>
          <FieldLabel htmlFor="center-transfer-bank">Ngân hàng</FieldLabel>
          <Controller
            control={form.control}
            name="bank_bin"
            render={({ field }) => (
              <HvSelect
                id="center-transfer-bank"
                options={bankOptions}
                value={field.value}
                onValueChange={field.onChange}
                selectedOption={savedBank}
                sheetTitle="Chọn ngân hàng"
                searchNoun="ngân hàng"
                placeholder={banks.isPending ? "Đang tải danh sách…" : "Chọn ngân hàng"}
                disabled={banks.isPending || banks.isError}
                aria-invalid={Boolean(errors.bank_bin)}
                className="w-full"
              />
            )}
          />
          <FieldError
            errors={[
              errors.bank_bin ??
                (banks.isError ? { message: "Không tải được danh sách ngân hàng" } : undefined),
            ]}
          />
        </Field>
        <Field data-invalid={Boolean(errors.account_number)}>
          <FieldLabel htmlFor="center-transfer-account-number">Số tài khoản</FieldLabel>
          <Input
            id="center-transfer-account-number"
            placeholder="VD: 0123456789"
            autoComplete="off"
            aria-invalid={Boolean(errors.account_number)}
            {...form.register("account_number")}
          />
          <FieldError errors={[errors.account_number]} />
        </Field>
        <Field data-invalid={Boolean(errors.account_holder)}>
          <FieldLabel htmlFor="center-transfer-account-holder">Chủ tài khoản</FieldLabel>
          <Input
            id="center-transfer-account-holder"
            placeholder="VD: Nguyễn Văn A"
            autoComplete="off"
            aria-invalid={Boolean(errors.account_holder)}
            {...form.register("account_holder")}
          />
          <FieldError errors={[errors.account_holder]} />
        </Field>
        <FieldError errors={[errors.root]} />
        <div className="flex flex-wrap items-center justify-end gap-2">
          {current ? (
            <HvButton
              type="button"
              variant="danger-outline"
              className="mr-auto"
              aria-label="Xoá thông tin chuyển khoản"
              disabled={mutation.isPending}
              onClick={() => void save(CLEAR_TRANSFER_ACCOUNT)}
            >
              Xoá
            </HvButton>
          ) : null}
          <HvButton type="button" variant="ghost" onClick={() => onOpenChange(false)}>
            Huỷ
          </HvButton>
          <HvButton type="submit" disabled={mutation.isPending}>
            {mutation.isPending ? "Đang lưu…" : "Lưu thay đổi"}
          </HvButton>
        </div>
      </form>
    </HvModal>
  );
}

import { zodResolver } from "@hookform/resolvers/zod";
import { PencilIcon } from "lucide-react";
import { useEffect, useState } from "react";
import { useForm } from "react-hook-form";

import { HvButton, HvCard, HvModal, hvToast } from "@/components/hv";
import { Field, FieldDescription, FieldError, FieldLabel } from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import { useApiFormErrors } from "@/lib/forms/use-api-form-errors";
import { formatDateTime } from "@/lib/utils/format";

import { useSetTransferInfo } from "../hooks/use-center";
import {
  TRANSFER_INFO_MAX_LENGTH,
  transferInfoInputSchema,
  type TransferInfoInput,
} from "../schemas/center-schemas";

export interface TransferInfoSectionProps {
  transferInfo: string | null;
  updatedAt: string | null;
}

/**
 * Owner-only card for the payment line printed on tuition notices
 * ("Chuyển khoản: …"). An empty value leaves the line out of every notice.
 */
export function TransferInfoSection({ transferInfo, updatedAt }: TransferInfoSectionProps) {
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
          {transferInfo ? (
            <p className="mt-2 break-words text-[length:var(--text-sm)] text-ink-900">
              {transferInfo}
            </p>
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
      <TransferInfoDialog open={open} onOpenChange={setOpen} current={transferInfo ?? ""} />
    </HvCard>
  );
}

interface TransferInfoDialogProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  current: string;
}

function TransferInfoDialog({ open, onOpenChange, current }: TransferInfoDialogProps) {
  const mutation = useSetTransferInfo();
  const form = useForm<TransferInfoInput>({
    resolver: zodResolver(transferInfoInputSchema),
    defaultValues: { transfer_info: current },
  });
  const handleApiError = useApiFormErrors(form);
  const { errors } = form.formState;

  // Re-seed on every open so a discarded draft never survives a close.
  useEffect(() => {
    if (open) {
      form.reset({ transfer_info: current });
    }
  }, [open, current, form]);

  const onSubmit = form.handleSubmit(async (values) => {
    try {
      const saved = await mutation.mutateAsync(values);
      hvToast(
        saved.transfer_info ? "Đã lưu thông tin chuyển khoản" : "Đã xoá thông tin chuyển khoản",
        {
          variant: "success",
        },
      );
      onOpenChange(false);
    } catch (error) {
      handleApiError(error);
    }
  });

  return (
    <HvModal open={open} onOpenChange={onOpenChange} title="Sửa thông tin chuyển khoản">
      <form onSubmit={(event) => void onSubmit(event)} noValidate className="flex flex-col gap-4">
        <Field data-invalid={Boolean(errors.transfer_info)}>
          <FieldLabel htmlFor="center-transfer-info">Thông tin chuyển khoản</FieldLabel>
          <Input
            id="center-transfer-info"
            placeholder="VD: Vietcombank 0123456789 - Nguyễn Văn A"
            maxLength={TRANSFER_INFO_MAX_LENGTH}
            aria-invalid={Boolean(errors.transfer_info)}
            {...form.register("transfer_info")}
          />
          <FieldDescription>
            Một dòng, tối đa {TRANSFER_INFO_MAX_LENGTH} ký tự. Để trống để bỏ dòng chuyển khoản.
          </FieldDescription>
          <FieldError errors={[errors.transfer_info, errors.root]} />
        </Field>
        <div className="flex justify-end gap-2">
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

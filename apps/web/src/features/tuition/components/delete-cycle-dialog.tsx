import { useState } from "react";

import { HvConfirmDialog, hvToast } from "@/components/hv";
import { FieldError } from "@/components/ui/field";
import { formatMoney } from "@/lib/utils";

import { cycleErrorMessage } from "../lib/cycle-errors";
import { useCycleDetail, useDeleteCycle } from "../hooks/use-cycles";
import type { CycleSummary } from "../schemas/cycle-schemas";

export interface DeleteCycleDialogProps {
  /** The cycle to delete; null keeps the dialog closed. */
  cycle: CycleSummary | null;
  onOpenChange: (open: boolean) => void;
  classTitle: string;
}

/**
 * "Xoá đợt": undoes a mistaken open. Only the latest cycle while nothing of
 * it was issued; its draft invoices go with it, so the confirm names them.
 * A refusal (another cycle opened, an invoice issued meanwhile) is shown
 * in place.
 */
export function DeleteCycleDialog({ cycle, onOpenChange, classTitle }: DeleteCycleDialogProps) {
  const open = cycle !== null;
  const detail = useCycleDetail(open ? cycle.id : null);
  const deleteMutation = useDeleteCycle();
  const [error, setError] = useState<string | null>(null);
  const drafts = (detail.data?.invoices ?? []).filter((invoice) => invoice.status === "draft");

  function handleOpenChange(next: boolean) {
    if (!next) setError(null);
    onOpenChange(next);
  }

  function confirm() {
    if (!cycle) return;
    setError(null);
    deleteMutation.mutate(cycle.id, {
      onSuccess: () => {
        hvToast(`Đã xoá ${classTitle} · Đợt ${cycle.no} và ${drafts.length} hoá đơn nháp.`, {
          variant: "success",
        });
        handleOpenChange(false);
      },
      onError: (err) => setError(cycleErrorMessage(err, "Không xoá được đợt. Thử lại.")),
    });
  }

  return (
    <HvConfirmDialog
      open={open}
      onOpenChange={handleOpenChange}
      tone="danger"
      title={cycle ? `Xoá Đợt ${cycle.no} · ${classTitle}?` : ""}
      confirmLabel="Xoá đợt"
      cancelLabel="Huỷ"
      pending={deleteMutation.isPending}
      confirmDisabled={detail.isPending}
      onConfirm={confirm}
      description={
        <span className="flex flex-col gap-2">
          <span>
            {detail.isPending
              ? "Đang tải hoá đơn của đợt…"
              : drafts.length === 0
                ? "Đợt này chưa có hoá đơn nào."
                : `${drafts.length} hoá đơn nháp sẽ bị xoá cùng đợt:`}
          </span>
          {drafts.length > 0 ? (
            <span className="flex flex-col">
              {drafts.map((invoice) => (
                <span key={invoice.id}>
                  {invoice.student_name} · {formatMoney(invoice.total_due)}
                </span>
              ))}
            </span>
          ) : null}
          <span>Chưa có gì gửi tới phụ huynh nên xoá không ảnh hưởng ai.</span>
          {error ? <FieldError>{error}</FieldError> : null}
        </span>
      }
    />
  );
}

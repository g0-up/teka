import { useId, useState } from "react";

import { HvBadge, HvButton, HvCard, HvConfirmDialog, hvToast } from "@/components/hv";
import { useCancelRefund, useRecordRefundPayout, type Refund } from "@/features/tuition";
import { cn, formatMoney } from "@/lib/utils";

import { invoiceErrorMessage } from "../lib/invoice-errors";
import { formatFullDate } from "../lib/invoice-status";
import { noteClassName, sectionTitleClassName } from "./invoice-lines";

export interface InvoiceRefundsProps {
  invoiceId: string;
  refunds: readonly Refund[];
}

interface PendingAction {
  kind: "payout" | "cancel";
  refund: Refund;
}

/**
 * "Hoàn học phí": each refund written when a student left the cycle, with
 * its payout. The owner's actions come from the API's `can_*` flags: record
 * the payout again after it was reversed, or cancel a refund that has no
 * live payout. Everyone else reads the rows.
 */
export function InvoiceRefunds({ invoiceId, refunds }: InvoiceRefundsProps) {
  const headingId = useId();
  const recordPayout = useRecordRefundPayout(invoiceId);
  const cancel = useCancelRefund(invoiceId);
  const [pending, setPending] = useState<PendingAction | null>(null);
  const busy = recordPayout.isPending || cancel.isPending;

  function confirm(action: PendingAction) {
    const mutation = action.kind === "payout" ? recordPayout : cancel;
    mutation.mutate(action.refund.id, {
      onSuccess: () => {
        setPending(null);
        hvToast(action.kind === "payout" ? "Đã ghi lại khoản hoàn." : "Đã huỷ hoàn tiền.", {
          variant: "success",
        });
      },
      onError: (error) => {
        setPending(null);
        hvToast(
          invoiceErrorMessage(
            error,
            action.kind === "payout"
              ? "Không ghi lại được khoản hoàn. Thử lại sau."
              : "Không huỷ được hoàn tiền. Thử lại sau.",
          ),
          { variant: "danger" },
        );
      },
    });
  }

  return (
    <HvCard variant="flat" className="flex flex-col gap-3">
      <section aria-labelledby={headingId} className="flex flex-col gap-2">
        <h2 id={headingId} className={sectionTitleClassName}>
          Hoàn học phí
        </h2>
        <p className={noteClassName}>
          Hệ thống chỉ ghi sổ; việc trả tiền cho phụ huynh làm ngoài hệ thống.
        </p>
        <ul className="divide-y divide-line-200">
          {refunds.map((refund) => (
            <RefundRow
              key={refund.id}
              refund={refund}
              busy={busy}
              onRecordPayout={() => setPending({ kind: "payout", refund })}
              onCancel={() => setPending({ kind: "cancel", refund })}
            />
          ))}
        </ul>
      </section>
      <HvConfirmDialog
        open={pending !== null}
        onOpenChange={(open) => {
          if (!open && !busy) setPending(null);
        }}
        title={pending?.kind === "cancel" ? "Huỷ hoàn tiền?" : "Ghi lại khoản hoàn?"}
        description={pending ? confirmDescription(pending) : undefined}
        confirmLabel={pending?.kind === "cancel" ? "Huỷ hoàn tiền" : "Ghi lại khoản hoàn"}
        cancelLabel="Đóng"
        tone={pending?.kind === "cancel" ? "danger" : "default"}
        pending={busy}
        onConfirm={() => {
          if (pending) confirm(pending);
        }}
      />
    </HvCard>
  );
}

function confirmDescription({ kind, refund }: PendingAction): string {
  if (kind === "cancel") {
    return `Dòng giảm ${formatMoney(refund.amount)} được bù bằng một dòng ngược dấu, phiếu trở lại số cũ. Ghi danh của học sinh vẫn kết thúc.`;
  }
  return "Ghi một khoản chi hoàn cho phụ huynh với số tiền phiếu đang thu vượt. Việc trả tiền làm ngoài hệ thống.";
}

/** Where the refund's money stands, read from its payout payment. */
function payoutText(refund: Refund): string {
  switch (refund.payout_state) {
    case "live":
      return `Đã chi hoàn ${formatMoney(refund.payout_amount ?? 0)} cho phụ huynh.`;
    case "reversed":
      return `Khoản chi hoàn ${formatMoney(refund.payout_amount ?? 0)} đã bị đảo: tiền đang ở trung tâm.`;
    case "none":
      return "Không có khoản chi hoàn: số đã thu không vượt số còn phải nộp.";
  }
}

function RefundRow({
  refund,
  busy,
  onRecordPayout,
  onCancel,
}: {
  refund: Refund;
  busy: boolean;
  onRecordPayout: () => void;
  onCancel: () => void;
}) {
  const cancelled = refund.cancelled_at !== null;
  const edited = refund.amount !== refund.suggested_amount;
  return (
    <li className="flex flex-col gap-2 py-2.5" data-testid={`refund-${refund.id}`}>
      <div className="flex items-start justify-between gap-3">
        <div className="min-w-0">
          <p className={cn("font-bold text-ink-900", cancelled && "text-ink-500 line-through")}>
            {refund.reason_name}
          </p>
          <p className={noteClassName}>
            Kết thúc ghi danh {formatFullDate(refund.ended_on)} · {refund.remaining_sessions} buổi
            chưa học · gợi ý {formatMoney(refund.suggested_amount)}
            {edited ? " · đã sửa số tiền" : ""}
          </p>
        </div>
        <div className="flex shrink-0 flex-col items-end gap-1">
          <span
            className={cn(
              "font-display text-[length:var(--text-body-sm)] font-bold tabular-nums text-ink-900",
              cancelled && "text-ink-500 line-through",
            )}
          >
            {formatMoney(-refund.amount)}
          </span>
          {cancelled ? (
            <HvBadge variant="neutral" size="sm">
              Đã huỷ
            </HvBadge>
          ) : null}
        </div>
      </div>
      {refund.note ? <p className={noteClassName}>Ghi chú: {refund.note}</p> : null}
      {cancelled ? null : <p className={noteClassName}>{payoutText(refund)}</p>}
      {refund.can_record_payout || refund.can_cancel ? (
        <div className="flex flex-wrap justify-end gap-2">
          {refund.can_record_payout ? (
            <HvButton type="button" size="xs" disabled={busy} onClick={onRecordPayout}>
              Ghi lại khoản hoàn
            </HvButton>
          ) : null}
          {refund.can_cancel ? (
            <HvButton
              type="button"
              variant="danger-outline"
              size="xs"
              disabled={busy}
              onClick={onCancel}
            >
              Huỷ hoàn tiền
            </HvButton>
          ) : null}
        </div>
      ) : null}
    </li>
  );
}

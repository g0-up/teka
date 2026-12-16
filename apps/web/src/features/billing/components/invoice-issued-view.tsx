import { useState } from "react";

import { HvBadge, HvButton, HvCard, HvConfirmDialog, HvNotice, hvToast } from "@/components/hv";
import { copyToClipboard, formatMoney } from "@/lib/utils";

import type { InvoiceNoticeSender } from "../hooks/use-invoice-notice-sender";
import { useRemoveInvoiceAdjustment } from "../hooks/use-invoice";
import { invoiceErrorMessage } from "../lib/invoice-errors";
import { invoiceStatusMeta } from "../lib/invoice-status";
import type { InvoiceAdjustment, InvoiceDetail, NoticeSendRow } from "../schemas/billing-schemas";
import { InvoiceFacts } from "./invoice-compose-step";
import { InvoiceLedger } from "./invoice-ledger";
import { noteClassName, sectionTitleClassName } from "./invoice-lines";
import { InvoicePayments } from "./invoice-payments";
import { InvoiceRefunds } from "./invoice-refunds";

export interface InvoiceIssuedViewProps {
  invoice: InvoiceDetail;
  today: string;
  /** Add and remove charges, discounts and adjustments. */
  canEdit: boolean;
  canManageCatalog: boolean;
  /** `payments.list`: the "Khoản đã thu" section loads. */
  canListPayments: boolean;
  /** `payments.reverse`: each payment offers a reversal. */
  canReversePayments: boolean;
  /** The owner's notice controls on an issued cycle invoice. */
  sender: InvoiceNoticeSender | null;
}

/**
 * An invoice as it stands: an issued cycle invoice, any month invoice, or
 * a cycle draft for a reader without the owner's role. Changes on an
 * issued invoice are new rows; removing posts an opposite-sign row.
 */
export function InvoiceIssuedView({
  invoice,
  today,
  canEdit,
  canManageCatalog,
  canListPayments,
  canReversePayments,
  sender,
}: InvoiceIssuedViewProps) {
  const isCycle = invoice.period.kind === "class_cycle";
  const status = invoiceStatusMeta(invoice, today);
  const remove = useRemoveInvoiceAdjustment(invoice.id);
  const [confirming, setConfirming] = useState<InvoiceAdjustment | null>(null);

  function runRemove(row: InvoiceAdjustment) {
    remove.mutate(row.id, {
      onSuccess: () => setConfirming(null),
      onError: (error) => {
        setConfirming(null);
        hvToast(invoiceErrorMessage(error, "Không bỏ được khoản này. Thử lại sau."), {
          variant: "danger",
        });
      },
    });
  }

  function handleRemove(row: InvoiceAdjustment) {
    // A draft row is deleted outright; past issue it stays and is offset.
    if (invoice.status === "draft") runRemove(row);
    else setConfirming(row);
  }

  return (
    <div className="flex flex-col gap-4">
      <StatusNote invoice={invoice} />
      {sender && invoice.status !== "draft" && invoice.status !== "void" ? (
        <NoticePanel invoice={invoice} sender={sender} />
      ) : null}
      <InvoiceFacts
        invoice={invoice}
        status={
          <HvBadge variant={status.variant} size="sm">
            {status.label}
          </HvBadge>
        }
      />
      <InvoiceLedger
        invoice={invoice}
        editable={canEdit}
        canManageCatalog={canManageCatalog}
        allowPlainAdjustment={!isCycle}
        onRemove={handleRemove}
        removingId={remove.isPending ? remove.variables : null}
      />
      {invoice.refunds.length > 0 ? (
        <InvoiceRefunds invoiceId={invoice.id} refunds={invoice.refunds} />
      ) : null}
      {canListPayments && invoice.status !== "draft" ? (
        <InvoicePayments invoiceId={invoice.id} canReverse={canReversePayments} />
      ) : null}
      <HvConfirmDialog
        open={confirming !== null}
        onOpenChange={(open) => {
          if (!open && !remove.isPending) setConfirming(null);
        }}
        title={confirming ? `Bỏ “${confirming.reason}”?` : "Bỏ khoản này?"}
        description={
          confirming
            ? `Phiếu đã phát hành nên dòng này được giữ lại; một dòng ngược dấu ${formatMoney(-confirming.amount)} sẽ được thêm vào phiếu.`
            : undefined
        }
        confirmLabel="Thêm dòng ngược dấu"
        tone="danger"
        pending={remove.isPending}
        onConfirm={() => {
          if (confirming) runRemove(confirming);
        }}
      />
    </div>
  );
}

function StatusNote({ invoice }: { invoice: InvoiceDetail }) {
  const isCycle = invoice.period.kind === "class_cycle";
  const nextHome = isCycle ? "phiếu đợt sau" : "kỳ sau";
  switch (invoice.status) {
    case "void":
      return (
        <HvNotice tone="warning" title="Phiếu đã huỷ">
          {invoice.void_reason ? `Lý do: ${invoice.void_reason}` : "Phiếu này không còn hiệu lực."}
        </HvNotice>
      );
    case "paid":
      return (
        <HvNotice tone="success">
          {invoice.totals.total_due === 0
            ? `Phiếu không có khoản phải nộp: khoản thu mới ghi vào ${nextHome}.`
            : `Phiếu đã đóng đủ: khoản thu mới ghi vào ${nextHome}.`}
        </HvNotice>
      );
    case "issued":
    case "partially_paid":
      return isCycle ? (
        <HvNotice tone="info">
          Đã phát hành. Thêm hoặc bỏ khoản bây giờ sẽ tạo dòng điều chỉnh.
        </HvNotice>
      ) : null;
    case "draft":
      return null;
  }
}

function NoticePanel({ invoice, sender }: { invoice: InvoiceDetail; sender: InvoiceNoticeSender }) {
  const state = invoice.notice_state;
  const action =
    state === "changed_after_send"
      ? "Gửi thông báo cập nhật"
      : state === "sent"
        ? "Gửi lại thông báo"
        : "Gửi thông báo";
  const message =
    state === "changed_after_send"
      ? "Phiếu đã đổi sau lần gửi trước. Gửi lại để phụ huynh nhận số mới."
      : state === "sent"
        ? `Đã gửi thông báo cho ${invoice.contact_name}.`
        : `Chưa gửi thông báo cho ${invoice.contact_name}.`;

  return (
    <HvCard variant="flat" className="flex flex-col gap-3">
      <div className="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
        <p className="text-[length:var(--text-body-sm)] text-ink-700">{message}</p>
        <HvButton
          type="button"
          size="sm"
          variant={state === "sent" ? "outline" : "primary"}
          disabled={sender.isSending}
          onClick={() => void sender.send()}
        >
          {sender.isSending ? "Đang gửi…" : action}
        </HvButton>
      </div>
      {sender.manualRows.length > 0 ? (
        <ManualNoticeRows rows={sender.manualRows} sender={sender} />
      ) : null}
    </HvCard>
  );
}

/** Notices with no automatic channel: the owner copies and sends them, then marks them sent. */
export function ManualNoticeRows({
  rows,
  sender,
}: {
  rows: readonly NoticeSendRow[];
  sender: InvoiceNoticeSender;
}) {
  return (
    <section aria-label="Tin cần gửi tay" className="flex flex-col gap-3">
      <h3 className={sectionTitleClassName}>Tin cần gửi tay</h3>
      {rows.map((row) => {
        const sent = row.status === "sent" || row.status === "delivered";
        return (
          <div
            key={row.notification_id}
            className="flex flex-col gap-2 rounded-[var(--radius-md)] border-2 border-line-200 bg-cream-100 p-3"
          >
            <p className={noteClassName}>Gửi cho {row.contact_name}</p>
            <p className="whitespace-pre-wrap text-[length:var(--text-body-sm)] text-ink-900">
              {row.message_text}
            </p>
            <div className="flex flex-wrap justify-end gap-2">
              <HvButton
                type="button"
                variant="outline"
                size="xs"
                onClick={() =>
                  void copyToClipboard(row.message_text).then((ok) =>
                    hvToast(
                      ok ? "Đã sao chép tin." : "Không sao chép được. Chọn và sao chép tay.",
                      {
                        variant: ok ? "default" : "danger",
                      },
                    ),
                  )
                }
              >
                Sao chép tin
              </HvButton>
              {sent ? (
                <HvBadge variant="success" size="sm">
                  Đã gửi
                </HvBadge>
              ) : (
                <HvButton
                  type="button"
                  size="xs"
                  disabled={sender.markingId === row.notification_id}
                  onClick={() => sender.markSent(row)}
                >
                  Đánh dấu đã gửi
                </HvButton>
              )}
            </div>
          </div>
        );
      })}
    </section>
  );
}

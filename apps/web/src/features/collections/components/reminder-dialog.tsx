import { useState } from "react";

import { HvBadge, HvButton, HvModal, HvStateBlock, hvToast } from "@/components/hv";
import { invoiceErrorMessage, MessagePreview, useMarkNoticesSent } from "@/features/billing";
import { useZaloStatus } from "@/features/zalo";
import { copyToClipboard } from "@/lib/utils/copy-to-clipboard";

import { useReminderPreview, useSendReminder } from "../hooks/use-collections";
import type { NotificationChannel } from "../schemas/collections-schemas";

/** The cycle invoice a reminder is about. */
export interface ReminderTarget {
  invoiceId: string;
  /** The cycle's period id: reminders are sent per cycle. */
  periodId: string;
  classId: string;
  contactId: string;
  contactName: string;
  studentName: string;
}

interface ManualRow {
  notification_id: string;
  contact_name: string;
  message_text: string;
  sent: boolean;
}

export interface ReminderDialogProps {
  target: ReminderTarget;
  onClose: () => void;
}

/**
 * "Nhắc nợ" on a cycle invoice: the reminder exactly as the parent will
 * read it, then one send to that contact. A linked Zalo account sends it
 * itself; otherwise the text comes back to copy, and counts as sent once
 * marked. The API decides who may send, and its refusal is shown as is.
 */
export function ReminderDialog({ target, onClose }: ReminderDialogProps) {
  const preview = useReminderPreview(target.invoiceId, true);
  const zalo = useZaloStatus();
  const channel: Extract<NotificationChannel, "zalo_manual" | "zalo_personal"> =
    zalo.data?.linked === true && zalo.data.status === "linked" ? "zalo_personal" : "zalo_manual";
  const send = useSendReminder();
  const mark = useMarkNoticesSent(target.invoiceId);
  const [manualRows, setManualRows] = useState<readonly ManualRow[] | null>(null);

  function submit() {
    send.mutate(
      {
        periodId: target.periodId,
        classId: target.classId,
        contactId: target.contactId,
        channel,
      },
      {
        onSuccess: (result) => {
          const manual = result.rows
            .filter((row) => row.channel !== "zalo_personal")
            .map((row) => ({
              notification_id: row.notification_id,
              contact_name: row.contact_name,
              message_text: row.message_text,
              sent: row.status === "sent" || row.status === "delivered",
            }));
          if (result.personal_queued_count > 0) {
            hvToast(`Đang gửi lời nhắc cho ${target.contactName} qua Zalo.`);
            onClose();
          } else if (manual.length > 0) {
            hvToast("Đã tạo tin nhắn. Sao chép và gửi cho phụ huynh qua Zalo.");
            setManualRows(manual);
          } else {
            hvToast("Không có tin nào được tạo: phụ huynh không còn khoản phải đóng.");
            onClose();
          }
        },
        onError: (error) =>
          hvToast(invoiceErrorMessage(error, "Không gửi được lời nhắc. Thử lại sau."), {
            variant: "danger",
          }),
      },
    );
  }

  function markSent(row: ManualRow) {
    mark.mutate([row.notification_id], {
      onSuccess: () =>
        setManualRows((rows) =>
          (rows ?? []).map((line) =>
            line.notification_id === row.notification_id ? { ...line, sent: true } : line,
          ),
        ),
      onError: (error) =>
        hvToast(invoiceErrorMessage(error, "Không đánh dấu được. Thử lại sau."), {
          variant: "danger",
        }),
    });
  }

  const canSend = preview.isSuccess && !preview.data.too_long && manualRows === null;

  return (
    <HvModal
      open
      onOpenChange={(open) => {
        if (!open && !send.isPending) onClose();
      }}
      title={`Nhắc nợ · ${target.studentName}`}
      description={
        channel === "zalo_personal"
          ? "Lời nhắc gửi qua Zalo của bạn."
          : "Zalo chưa liên kết: tạo tin để sao chép và gửi tay."
      }
      footer={
        <>
          <HvButton type="button" variant="ghost" size="sm" onClick={onClose}>
            {manualRows ? "Xong" : "Huỷ"}
          </HvButton>
          {manualRows === null ? (
            <HvButton
              type="button"
              size="sm"
              disabled={!canSend || send.isPending}
              onClick={submit}
            >
              {send.isPending ? "Đang gửi…" : "Gửi lời nhắc"}
            </HvButton>
          ) : null}
        </>
      }
    >
      {manualRows ? (
        <section aria-label="Tin cần gửi tay" className="flex flex-col gap-3">
          {manualRows.map((row) => (
            <div
              key={row.notification_id}
              className="flex flex-col gap-2 rounded-[var(--radius-md)] border-2 border-line-200 bg-cream-100 p-3"
            >
              <p className="text-[length:var(--text-xs)] text-ink-500">
                Gửi cho {row.contact_name}
              </p>
              <p className="whitespace-pre-wrap text-[length:var(--text-body-sm)] text-ink-900">
                {row.message_text}
              </p>
              <div className="flex flex-wrap justify-end gap-2">
                <HvButton
                  type="button"
                  variant="outline"
                  size="xs"
                  onClick={() =>
                    void copyToClipboard(row.message_text).then((copied) =>
                      hvToast(
                        copied ? "Đã sao chép tin." : "Không sao chép được. Chọn và sao chép tay.",
                        { variant: copied ? "default" : "danger" },
                      ),
                    )
                  }
                >
                  Sao chép tin
                </HvButton>
                {row.sent ? (
                  <HvBadge variant="success" size="sm">
                    Đã gửi
                  </HvBadge>
                ) : (
                  <HvButton
                    type="button"
                    size="xs"
                    disabled={mark.isPending}
                    onClick={() => markSent(row)}
                  >
                    Đánh dấu đã gửi
                  </HvButton>
                )}
              </div>
            </div>
          ))}
        </section>
      ) : preview.isPending ? (
        <HvStateBlock state="loading" title="Đang soạn lời nhắc…" compact />
      ) : preview.isError ? (
        <HvStateBlock
          state="error"
          compact
          title="Không soạn được lời nhắc"
          description={invoiceErrorMessage(preview.error, "Kiểm tra kết nối rồi thử lại.")}
          onRetry={() => void preview.refetch()}
        />
      ) : (
        <MessagePreview preview={preview.data} recipient={target.contactName} />
      )}
    </HvModal>
  );
}

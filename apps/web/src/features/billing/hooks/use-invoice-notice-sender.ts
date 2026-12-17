import { useState } from "react";

import { hvToast } from "@/components/hv";
import { useZaloStatus } from "@/features/zalo";

import { invoiceErrorMessage } from "../lib/invoice-errors";
import type { InvoiceDetail, NoticeSendRow } from "../schemas/billing-schemas";
import { useMarkNoticesSent, useSendInvoiceNotice } from "./use-invoice";

export interface InvoiceNoticeSender {
  /** Sent automatically through the owner's linked Zalo, or copied by hand. */
  channel: "zalo_personal" | "zalo_manual";
  /** Sends the cycle notice to this invoice's contact; false when the send failed. */
  send: () => Promise<boolean>;
  isSending: boolean;
  /** Notices to copy and send by hand, from this page's latest send. */
  manualRows: readonly NoticeSendRow[];
  markSent: (row: NoticeSendRow) => void;
  markingId: string | null;
}

/**
 * The cycle notice for one invoice's contact. A linked Zalo account sends it
 * automatically; otherwise the API returns the text to copy, and the notice
 * counts as sent once marked.
 */
export function useInvoiceNoticeSender(invoice: InvoiceDetail): InvoiceNoticeSender {
  const zalo = useZaloStatus();
  const channel =
    zalo.data?.linked === true && zalo.data.status === "linked" ? "zalo_personal" : "zalo_manual";
  const sendMutation = useSendInvoiceNotice(invoice.id);
  const markMutation = useMarkNoticesSent(invoice.id);
  const [manualRows, setManualRows] = useState<readonly NoticeSendRow[]>([]);

  async function send(): Promise<boolean> {
    const classId = invoice.period.class_id;
    if (!classId) return false;
    try {
      const result = await sendMutation.mutateAsync({
        periodId: invoice.period.id,
        classId,
        contactId: invoice.contact_id,
        channel,
      });
      const manual = result.rows.filter((row) => row.channel !== "zalo_personal");
      setManualRows(manual);
      if (result.personal_queued_count > 0) {
        hvToast(`Đang gửi thông báo cho ${invoice.contact_name} qua Zalo.`);
      } else if (manual.length > 0) {
        hvToast("Đã tạo tin nhắn. Sao chép và gửi cho phụ huynh qua Zalo.");
      } else {
        hvToast("Không có tin nào được tạo: phụ huynh không còn khoản phải đóng.");
      }
      return true;
    } catch (error) {
      hvToast(invoiceErrorMessage(error, "Không gửi được thông báo. Thử lại sau."), {
        variant: "danger",
      });
      return false;
    }
  }

  function markSent(row: NoticeSendRow) {
    markMutation.mutate([row.notification_id], {
      onSuccess: () =>
        setManualRows((rows) =>
          rows.map((line) =>
            line.notification_id === row.notification_id ? { ...line, status: "sent" } : line,
          ),
        ),
      onError: (error) =>
        hvToast(invoiceErrorMessage(error, "Không đánh dấu được. Thử lại sau."), {
          variant: "danger",
        }),
    });
  }

  return {
    channel,
    send,
    isSending: sendMutation.isPending,
    manualRows,
    markSent,
    markingId: markMutation.isPending ? (markMutation.variables[0] ?? null) : null,
  };
}

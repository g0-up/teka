import { useId, useState } from "react";

import { HvButton, HvCard, HvCheckIcon, HvNotice } from "@/components/hv";
import { cn, formatMoney } from "@/lib/utils";

import { daysBetween, formatFullDate } from "../lib/invoice-status";
import type { InvoiceDetail, NoticePreview } from "../schemas/billing-schemas";
import { noteClassName } from "./invoice-lines";

export interface InvoiceIssueStepProps {
  invoice: InvoiceDetail;
  preview: NoticePreview;
  channel: "zalo_personal" | "zalo_manual";
  today: string;
  /** Which action is running, if any. */
  pending: "issue" | "issue-and-send" | null;
  onBack: () => void;
  onIssue: (send: boolean) => void;
}

interface CheckItem {
  ok: boolean;
  text: string;
}

/**
 * Step 3, "Phát hành và gửi": a last checklist against the message, then
 * issue — and send to this contact, or issue only. Both stay off until the
 * owner ticks the confirmation.
 */
export function InvoiceIssueStep({
  invoice,
  preview,
  channel,
  today,
  pending,
  onBack,
  onIssue,
}: InvoiceIssueStepProps) {
  const [confirmed, setConfirmed] = useState(false);
  const confirmId = useId();
  const hintId = useId();
  const chargeCount =
    invoice.lines.length + invoice.adjustments.other_charge.filter((row) => !row.reversed).length;
  const discountCount = invoice.adjustments.discount.filter((row) => !row.reversed).length;
  const totalMatches = preview.total_due === invoice.totals.total_due;
  const overdue = invoice.due_on !== null && daysBetween(invoice.due_on, today) > 0;

  const checks: CheckItem[] = [
    {
      ok: true,
      text: `Có đủ ${chargeCount} khoản thu và ${discountCount} khoản giảm trong tin`,
    },
    {
      ok: totalMatches,
      text: totalMatches
        ? `Tổng trong tin khớp phiếu: ${formatMoney(invoice.totals.total_due)}`
        : `Tổng trong tin (${formatMoney(preview.total_due)}) chưa khớp phiếu (${formatMoney(invoice.totals.total_due)}). Quay lại Bước 2 để tải lại tin.`,
    },
    invoice.due_on === null
      ? { ok: false, text: "Chưa có hạn đóng: quay lại Bước 1 để đặt hạn trước khi phát hành" }
      : overdue
        ? {
            ok: false,
            text: `Hạn đóng ${formatFullDate(invoice.due_on)} đã qua, nên đổi hạn trước khi gửi`,
          }
        : { ok: true, text: `Hạn đóng ${formatFullDate(invoice.due_on)}` },
    {
      ok: true,
      text:
        channel === "zalo_personal"
          ? `Gửi cho ${invoice.contact_name} qua Zalo`
          : `Gửi cho ${invoice.contact_name} qua Zalo: bạn sao chép tin và gửi`,
    },
  ];

  const blocked = !invoice.can_issue || !totalMatches || preview.too_long;
  const busy = pending !== null;

  return (
    <div className="flex flex-col gap-4">
      <HvCard variant="flat" className="flex flex-col gap-4">
        <ul aria-label="Kiểm tra trước khi phát hành" className="flex flex-col gap-2">
          {checks.map((check) => (
            <li key={check.text} className="flex items-start gap-2">
              <span
                aria-hidden="true"
                className={cn(
                  "mt-0.5 flex h-5 w-5 shrink-0 items-center justify-center rounded-full text-[length:var(--text-2xs)] font-extrabold",
                  check.ok ? "bg-mint-50 text-mint-700" : "bg-sun-100 text-sun-600",
                )}
              >
                {check.ok ? <HvCheckIcon size={12} /> : "!"}
              </span>
              <span
                className={cn(
                  "text-[length:var(--text-body-sm)]",
                  check.ok ? "text-ink-700" : "font-bold text-ink-900",
                )}
              >
                {check.text}
              </span>
            </li>
          ))}
        </ul>
        <dl className="grid gap-3 sm:grid-cols-2">
          <div>
            <dt className={noteClassName}>Người nhận</dt>
            <dd className="font-bold text-ink-900">{invoice.contact_name}</dd>
          </div>
          <div>
            <dt className={noteClassName}>Phiếu</dt>
            <dd className="font-bold text-ink-900">
              {invoice.student_name} · {invoice.period.label}
            </dd>
          </div>
          <div>
            <dt className={noteClassName}>Hạn đóng</dt>
            <dd className="font-bold text-ink-900">
              {invoice.due_on ? formatFullDate(invoice.due_on) : "Chưa đặt hạn"}
            </dd>
          </div>
          <div>
            <dt className={noteClassName}>Tổng cần đóng</dt>
            <dd className="font-display font-extrabold text-ink-900">
              {formatMoney(invoice.totals.total_due)}
            </dd>
          </div>
        </dl>
        <label htmlFor={confirmId} className="flex items-start gap-2 font-bold text-ink-900">
          <input
            id={confirmId}
            type="checkbox"
            className="mt-1 h-5 w-5 shrink-0 accent-mint-600"
            checked={confirmed}
            onChange={(event) => setConfirmed(event.target.checked)}
          />
          Tôi đã kiểm tra số tiền và nội dung tin
        </label>
        <HvNotice tone="info">
          Sau khi phát hành, các dòng của phiếu không sửa được nữa: thêm khoản tạo dòng mới, bỏ
          khoản tạo dòng ngược dấu.
        </HvNotice>
      </HvCard>
      <div className="flex flex-col-reverse gap-3 sm:flex-row sm:items-center sm:justify-between">
        <HvButton type="button" variant="ghost" size="sm" disabled={busy} onClick={onBack}>
          ← Quay lại
        </HvButton>
        <div className="flex flex-col-reverse gap-3 sm:flex-row">
          <HvButton
            type="button"
            variant="outline"
            size="sm"
            disabled={!confirmed || blocked || busy}
            aria-describedby={confirmed ? undefined : hintId}
            onClick={() => onIssue(false)}
          >
            {pending === "issue" ? "Đang phát hành…" : "Chỉ phát hành"}
          </HvButton>
          <HvButton
            type="button"
            size="sm"
            disabled={!confirmed || blocked || busy}
            aria-describedby={confirmed ? undefined : hintId}
            onClick={() => onIssue(true)}
          >
            {pending === "issue-and-send" ? "Đang phát hành và gửi…" : "Phát hành và gửi"}
          </HvButton>
        </div>
      </div>
      {confirmed ? null : (
        <p id={hintId} className={noteClassName}>
          Tích ô xác nhận để bật nút “Phát hành và gửi”.
        </p>
      )}
    </div>
  );
}

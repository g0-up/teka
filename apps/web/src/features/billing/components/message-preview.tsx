import { HvNotice } from "@/components/hv";
import { cn } from "@/lib/utils";

import type { NoticePreview } from "../schemas/billing-schemas";

const TRIMMED_LINE_LABELS: Readonly<Record<string, string>> = {
  contact: "dòng liên hệ",
  thanks: "lời cảm ơn",
  greeting: "lời chào",
};

function trimmedLines(trimmed: readonly string[]): string {
  return trimmed.map((line) => TRIMMED_LINE_LABELS[line] ?? line).join(", ");
}

export interface MessagePreviewProps {
  preview: NoticePreview;
  /** Who receives it, shown above the bubble. */
  recipient: string;
  className?: string;
}

/**
 * "Phụ huynh sẽ nhận": the notice text exactly as the API renders it, with
 * its character count against the limit. Optional lines the API dropped
 * to fit are named; a text that does not fit even without them is flagged
 * with the charge names to shorten.
 */
export function MessagePreview({ preview, recipient, className }: MessagePreviewProps) {
  const counterId = `message-preview-count-${preview.invoice_id}`;
  return (
    <div className={cn("flex flex-col gap-3", className)}>
      <div className="mx-auto w-full max-w-[22rem] rounded-[var(--radius-lg)] border-2 border-line-200 bg-cream-100 p-3">
        <p className="mb-2 text-[length:var(--text-2xs)] font-extrabold text-ink-500">
          Phụ huynh sẽ nhận · {recipient}
        </p>
        <p
          aria-describedby={counterId}
          data-testid="message-preview-text"
          className="rounded-[var(--radius-md)] bg-white p-3 text-[length:var(--text-body-sm)] whitespace-pre-wrap text-ink-900"
        >
          {preview.text}
        </p>
        <p
          id={counterId}
          className={cn(
            "mt-2 text-right text-[length:var(--text-2xs)] tabular-nums",
            preview.too_long ? "font-extrabold text-coral-600" : "text-ink-500",
          )}
        >
          {preview.char_count} / {preview.max_length} ký tự
        </p>
      </div>
      {preview.trimmed.length > 0 ? (
        <HvNotice tone="info">
          Đã rút {trimmedLines(preview.trimmed)} để vừa giới hạn. Dòng tiền giữ nguyên.
        </HvNotice>
      ) : null}
      {preview.too_long ? (
        <HvNotice tone="danger" title="Tin dài quá giới hạn">
          {preview.longest_charges.length > 0
            ? `Rút gọn tên khoản dài nhất ở Bước 1: ${preview.longest_charges.join(", ")}.`
            : "Rút gọn tên các khoản ở Bước 1."}
        </HvNotice>
      ) : null}
    </div>
  );
}

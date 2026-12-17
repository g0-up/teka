import { HvButton, HvCard, HvNotice, HvStateBlock } from "@/components/hv";

import type { InvoiceDetail, NoticePreview } from "../schemas/billing-schemas";
import { noteClassName } from "./invoice-lines";
import { MessagePreview } from "./message-preview";

export interface InvoiceMessageStepProps {
  invoice: InvoiceDetail;
  preview: {
    data: NoticePreview | undefined;
    isPending: boolean;
    isError: boolean;
    refetch: () => unknown;
  };
  onBack: () => void;
  onNext: () => void;
}

/**
 * Step 2, "Kiểm tra tin nhắn": the parent message as the API renders it.
 * The text is never edited by hand, so its figures always match the
 * invoice; a text too long to send keeps the next step closed.
 */
export function InvoiceMessageStep({ invoice, preview, onBack, onNext }: InvoiceMessageStepProps) {
  const tooLong = preview.data?.too_long ?? false;
  return (
    <div className="flex flex-col gap-4">
      <HvCard variant="flat" className="flex flex-col gap-3">
        {preview.isPending ? (
          <HvStateBlock state="loading" title="Đang tạo tin nhắn…" compact />
        ) : preview.isError || !preview.data ? (
          <HvStateBlock
            state="error"
            compact
            title="Không tạo được bản xem trước tin nhắn"
            description="Kiểm tra kết nối rồi thử lại."
            onRetry={() => void preview.refetch()}
          />
        ) : (
          <MessagePreview preview={preview.data} recipient={invoice.contact_name} />
        )}
        <p className={noteClassName}>
          Muốn đổi số tiền hay khoản nào thì quay lại Bước 1. Tin không sửa tay, để số trong tin
          luôn khớp phiếu.
        </p>
      </HvCard>
      {tooLong ? (
        <HvNotice tone="warning">Rút gọn tin ở Bước 1 rồi mới phát hành được.</HvNotice>
      ) : null}
      <div className="flex flex-col-reverse gap-3 sm:flex-row sm:justify-between">
        <HvButton type="button" variant="ghost" size="sm" onClick={onBack}>
          ← Quay lại sửa phiếu
        </HvButton>
        <HvButton type="button" size="sm" disabled={!preview.data || tooLong} onClick={onNext}>
          Tiếp: phát hành và gửi
        </HvButton>
      </div>
    </div>
  );
}

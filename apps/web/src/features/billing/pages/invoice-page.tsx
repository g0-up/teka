import { useState } from "react";
import { Link, useNavigate, useParams } from "react-router";

import {
  HvButton,
  HvCard,
  HvConfirmDialog,
  HvNotice,
  HvPageHeader,
  HvStateBlock,
  hvToast,
} from "@/components/hv";
import { useCenterContext } from "@/features/center";
import { ApiError } from "@/lib/api/errors";
import { localTodayIso } from "@/lib/utils";

import { InvoiceComposeStep } from "../components/invoice-compose-step";
import { InvoiceIssueStep } from "../components/invoice-issue-step";
import { InvoiceIssuedView, ManualNoticeRows } from "../components/invoice-issued-view";
import { InvoiceMessageStep } from "../components/invoice-message-step";
import { InvoiceStepper, type InvoiceStep } from "../components/invoice-stepper";
import {
  useDiscardInvoice,
  useInvoice,
  useInvoiceNoticePreview,
  useIssueInvoice,
} from "../hooks/use-invoice";
import {
  useInvoiceNoticeSender,
  type InvoiceNoticeSender,
} from "../hooks/use-invoice-notice-sender";
import { invoiceErrorMessage } from "../lib/invoice-errors";
import type { InvoiceDetail } from "../schemas/billing-schemas";

const PAGE_TITLE = "Phiếu học phí";

/**
 * "Phiếu học phí": one invoice. The owner composes a cycle draft in three
 * steps (compose, check the message, issue and send); every other invoice
 * — issued, monthly, or read by a non-owner — shows as it stands, with its
 * payments. The API re-checks every action; this page only hides controls.
 */
export function InvoicePage() {
  const { invoiceId = "" } = useParams<{ invoiceId: string }>();
  const center = useCenterContext();
  const canRead = center.has("billing.read");
  const invoice = useInvoice(invoiceId, center.isResolved && canRead);

  if (!center.isResolved && !center.isError) {
    return <HvStateBlock state="loading" title="Đang tải phiếu học phí" />;
  }
  // Without read access the page answers exactly as for a missing invoice.
  const notFound =
    !canRead ||
    (invoice.isError && invoice.error instanceof ApiError && invoice.error.status === 404);
  if (notFound) return <InvoiceUnavailable notFound />;
  if (invoice.isPending) {
    return <HvStateBlock state="loading" title="Đang tải phiếu học phí" />;
  }
  if (invoice.isError) {
    return <InvoiceUnavailable notFound={false} onRetry={() => void invoice.refetch()} />;
  }
  return <InvoiceWorkspace invoice={invoice.data} />;
}

function InvoiceUnavailable({ notFound, onRetry }: { notFound: boolean; onRetry?: () => void }) {
  return (
    <div className="flex flex-col">
      <HvPageHeader level="detail" title={PAGE_TITLE} back={{ label: "Quay lại" }} />
      <HvStateBlock
        state="error"
        title={notFound ? "Không tìm thấy phiếu học phí" : "Không tải được phiếu học phí"}
        description={
          notFound
            ? "Phiếu có thể đã bị xoá hoặc đường dẫn không đúng."
            : "Kiểm tra kết nối rồi thử lại."
        }
        action={
          <div className="flex flex-wrap items-center justify-center gap-3">
            {onRetry ? (
              <HvButton type="button" size="sm" variant="ghost" onClick={onRetry}>
                Thử lại
              </HvButton>
            ) : null}
            <Link
              to="/"
              className="font-display text-[length:var(--text-xs)] font-bold text-mint-600 hover:underline"
            >
              Về trang chủ
            </Link>
          </div>
        }
      />
    </div>
  );
}

function InvoiceWorkspace({ invoice }: { invoice: InvoiceDetail }) {
  const center = useCenterContext();
  const isCycle = invoice.period.kind === "class_cycle";
  const ownerCycle = isCycle && center.isOwner;
  const today = localTodayIso();
  const sender = useInvoiceNoticeSender(invoice);

  const back = isCycle
    ? invoice.period.class_id
      ? { to: `/classes/${invoice.period.class_id}?tab=tuition`, label: "Quay lại lớp" }
      : { label: "Quay lại" }
    : { to: `/billing/${invoice.period.id}`, label: "Quay lại Chốt sổ" };

  const canEdit =
    invoice.can_edit && (isCycle ? center.isOwner : center.has("billing.adjust_invoice"));

  return (
    <div className="flex flex-col gap-4">
      <HvPageHeader
        level="detail"
        back={back}
        title={PAGE_TITLE}
        description={`${invoice.student_name} · ${
          isCycle
            ? `${invoice.period.class_name ?? ""} · ${invoice.period.label}`
            : invoice.period.label
        }`}
      />
      {isCycle && !center.isOwner ? (
        <HvNotice tone="info">
          Đang xem với vai Kế toán: ghi nhận và đảo khoản thu được; soạn hoá đơn, phát hành, báo huỷ
          buổi, tạo đợt kế cần vai Chủ trung tâm.
        </HvNotice>
      ) : null}
      {ownerCycle && invoice.status === "draft" ? (
        <DraftFlow invoice={invoice} today={today} sender={sender} />
      ) : (
        <InvoiceIssuedView
          invoice={invoice}
          today={today}
          canEdit={canEdit}
          canManageCatalog={center.isOwner}
          canListPayments={center.has("payments.list")}
          canReversePayments={center.has("payments.reverse")}
          sender={ownerCycle ? sender : null}
        />
      )}
    </div>
  );
}

/**
 * The owner's cycle draft. Issue and send are two calls: an issued invoice
 * whose send failed is valid and shows on the issued view with its
 * "Gửi thông báo" action; the issue is never rolled back.
 */
function DraftFlow({
  invoice,
  today,
  sender,
}: {
  invoice: InvoiceDetail;
  today: string;
  sender: InvoiceNoticeSender;
}) {
  const navigate = useNavigate();
  const [step, setStep] = useState<InvoiceStep>(0);
  const [discardOpen, setDiscardOpen] = useState(false);
  const [pending, setPending] = useState<"issue" | "issue-and-send" | null>(null);
  const preview = useInvoiceNoticePreview(invoice.id, step > 0);
  const issue = useIssueInvoice(invoice.id);
  const discard = useDiscardInvoice(invoice.id);

  async function handleIssue(send: boolean) {
    setPending(send ? "issue-and-send" : "issue");
    try {
      await issue.mutateAsync();
    } catch (error) {
      setPending(null);
      hvToast(invoiceErrorMessage(error, "Không phát hành được phiếu. Thử lại sau."), {
        variant: "danger",
      });
      return;
    }
    if (send) {
      const sent = await sender.send();
      if (!sent) hvToast("Phiếu đã phát hành. Bấm “Gửi thông báo” để gửi lại.");
    } else {
      hvToast("Đã phát hành phiếu.");
    }
    setPending(null);
  }

  function handleDiscard() {
    discard.mutate(undefined, {
      onSuccess: () => {
        setDiscardOpen(false);
        hvToast("Đã xoá phiếu nháp.");
        const classId = invoice.period.class_id;
        void navigate(classId ? `/classes/${classId}?tab=tuition` : "/", { replace: true });
      },
      onError: (error) => {
        setDiscardOpen(false);
        hvToast(invoiceErrorMessage(error, "Không xoá được phiếu nháp. Thử lại sau."), {
          variant: "danger",
        });
      },
    });
  }

  return (
    <div className="flex flex-col gap-4">
      <InvoiceStepper current={step} />
      {step === 0 ? (
        <InvoiceComposeStep
          invoice={invoice}
          onNext={() => setStep(1)}
          onDiscard={() => setDiscardOpen(true)}
        />
      ) : step === 1 ? (
        <InvoiceMessageStep
          invoice={invoice}
          preview={preview}
          onBack={() => setStep(0)}
          onNext={() => setStep(2)}
        />
      ) : preview.data ? (
        <InvoiceIssueStep
          invoice={invoice}
          preview={preview.data}
          channel={sender.channel}
          today={today}
          pending={pending}
          onBack={() => setStep(1)}
          onIssue={(send) => void handleIssue(send)}
        />
      ) : (
        <HvStateBlock state="loading" title="Đang tạo tin nhắn…" compact />
      )}
      {sender.manualRows.length > 0 ? (
        <HvCard variant="flat">
          <ManualNoticeRows rows={sender.manualRows} sender={sender} />
        </HvCard>
      ) : null}
      <HvConfirmDialog
        open={discardOpen}
        onOpenChange={(open) => {
          if (!discard.isPending) setDiscardOpen(open);
        }}
        title="Xoá phiếu nháp?"
        description={`Phiếu của ${invoice.student_name} chưa phát hành nên được xoá hẳn, cùng các khoản đã thêm. Có thể tạo lại từ đợt trên trang lớp.`}
        confirmLabel="Xoá phiếu nháp"
        tone="danger"
        pending={discard.isPending}
        onConfirm={handleDiscard}
      />
    </div>
  );
}

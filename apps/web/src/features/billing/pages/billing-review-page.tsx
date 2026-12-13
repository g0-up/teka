import { useState } from "react";
import { Link, useParams } from "react-router";

import {
  HvButton,
  hvButtonVariants,
  HvPageHeader,
  HvPagination,
  HvStateBlock,
  hvToast,
} from "@/components/hv";
import { useCenterContext } from "@/features/center";
import { paginateLocal, useClampPage, usePageParams } from "@/lib/hooks/use-page-params";
import { formatMoney } from "@/lib/utils";

import { AdjustmentDialog } from "../components/adjustment-dialog";
import { BlockingSessionsPanel } from "../components/blocking-sessions-panel";
import { ClosePeriodDialog } from "../components/close-period-dialog";
import { PeriodSwitcher } from "../components/period-switcher";
import { PriorOnlyList } from "../components/prior-only-list";
import { PriorOutstandingAmount } from "../components/prior-outstanding-amount";
import { ReviewCardList } from "../components/review-card-list";
import { ReviewTable } from "../components/review-table";
import { useBlockingSessions, useClosePeriod, usePeriod, useReview } from "../hooks/use-billing";
import type { ReviewRow } from "../schemas/billing-schemas";

/**
 * `HvButton` renders a `<button>`, which can't nest inside this footer's
 * `<Link>` to the notifications screen, so the link takes the button's
 * classes from `hvButtonVariants`.
 */
const secondaryLinkButtonClassName = hvButtonVariants({ variant: "secondary", size: "sm" });

function PeriodLoadError({ onRetry }: { onRetry: () => void }) {
  return (
    <HvStateBlock
      state="error"
      title="Không tải được kỳ thu học phí này"
      description="Kiểm tra kết nối rồi thử lại."
      onRetry={onRetry}
    />
  );
}

/**
 * The chốt sổ (close) screen (PRD R3, R4). Composes the period switcher,
 * totals header, blocking-sessions gate, the review table/cards, and the
 * close action — mirroring `AttendancePage`'s loading/error/mutation
 * structure.
 */
export function BillingReviewPage() {
  const params = useParams<{ periodId: string }>();
  const periodId = params.periodId;

  const {
    data: period,
    isPending: periodPending,
    isError: periodError,
    refetch: refetchPeriod,
  } = usePeriod(periodId);
  // Review reads through draft (open) or preview (closed), so it must wait for
  // the period's status; until then the query is disabled and reports pending.
  const {
    data: review,
    isPending: reviewPending,
    isError: reviewError,
    refetch: refetchReview,
  } = useReview(periodId, period?.status);
  const { data: blockingSessions } = useBlockingSessions(
    periodId,
    period?.period_start,
    period?.period_end,
  );
  const closeMutation = useClosePeriod(periodId ?? "");
  // Sending takes reports.send (the owner holds it implicitly) — a plain
  // member still closes periods but loses the send entry point (server
  // enforces regardless).
  const canRunSends = useCenterContext().has("reports.send");

  const [adjustRow, setAdjustRow] = useState<ReviewRow | null>(null);
  const [closeDialogOpen, setCloseDialogOpen] = useState(false);

  // The review payload carries every invoice of the period, so the table pages
  // it locally; the footer totals and the contact count still read the whole
  // set. An adjustment refetch keeps the page, pulled back if the list shrank.
  const { page, perPage, setPage, setPerPage } = usePageParams();
  const invoicePage = review ? paginateLocal(review.invoices, page, perPage) : undefined;
  useClampPage(invoicePage?.meta, setPage);

  if (!periodId) {
    return null;
  }

  // Period errors are checked before the loading gate: while `period` is
  // erroring the review query stays disabled (and thus perpetually "pending"),
  // which would otherwise trap the page on the loading state.
  if (periodError) {
    return <PeriodLoadError onRetry={() => void refetchPeriod()} />;
  }

  if (periodPending || reviewPending) {
    return <HvStateBlock state="loading" title="Đang tải kỳ thu học phí…" />;
  }

  if (reviewError || !period || !review || !invoicePage) {
    return <PeriodLoadError onRetry={() => void refetchReview()} />;
  }

  const closed = period.status === "closed";
  const blocked = !closed && (blockingSessions?.length ?? 0) > 0;
  const contactCount = new Set(review.invoices.map((row) => row.contact_id)).size;

  function handleConfirmClose() {
    closeMutation.mutate(undefined, {
      onSuccess: () => {
        setCloseDialogOpen(false);
        hvToast("Đã chốt sổ kỳ này");
      },
      onError: () => {
        setCloseDialogOpen(false);
        hvToast("Không thể chốt sổ — vui lòng tải lại và thử lại", { variant: "danger" });
      },
    });
  }

  return (
    <div className="flex flex-col gap-4 pb-24">
      <HvPageHeader
        title={`Chốt sổ tháng ${period.month}/${period.year}`}
        description={closed ? "Kỳ đã khoá" : "Kỳ đang mở"}
        actions={<PeriodSwitcher currentPeriodId={periodId} />}
      />

      {blocked ? <BlockingSessionsPanel sessions={blockingSessions ?? []} /> : null}

      {review.invoices.length === 0 ? (
        <HvStateBlock state="empty" title="Kỳ này chưa có buổi học nào" />
      ) : (
        <>
          <div className="hidden sm:block">
            <ReviewTable rows={invoicePage.items} closed={closed} onAdjust={setAdjustRow} />
          </div>
          <div className="sm:hidden">
            <ReviewCardList rows={invoicePage.items} closed={closed} onAdjust={setAdjustRow} />
          </div>
          <HvPagination
            meta={invoicePage.meta}
            label="hóa đơn"
            onPageChange={setPage}
            onPerPageChange={setPerPage}
            className="px-0"
          />
        </>
      )}

      <PriorOnlyList students={review.prior_only} />

      <div className="fixed inset-x-0 bottom-14 z-10 flex flex-wrap items-center justify-between gap-3 border-t border-line-200 bg-white p-3 md:bottom-0">
        <span className="text-[length:var(--text-xs)] text-ink-500">
          {review.totals.student_count} học sinh · {contactCount} phụ huynh
        </span>
        <div className="flex flex-col items-end">
          <span className="font-display text-[length:var(--text-display-sm)] font-bold text-mint-600">
            {formatMoney(review.totals.total_due)}
          </span>
          {review.totals.total_prior_outstanding !== 0 ? (
            <span className="text-[length:var(--text-2xs)] text-ink-500">
              Nợ kỳ trước: <PriorOutstandingAmount amount={review.totals.total_prior_outstanding} />
            </span>
          ) : null}
        </div>
        {closed ? (
          <div className="flex items-center gap-2">
            <span className="rounded-[var(--radius-pill)] bg-mint-50 px-3 py-1.5 font-display text-[length:var(--text-xs)] font-bold text-mint-600">
              ✓ Đã chốt — kỳ đã khóa
            </span>
            {canRunSends ? (
              <Link to={`/notifications/${periodId}`} className={secondaryLinkButtonClassName}>
                Gửi thông báo →
              </Link>
            ) : null}
          </div>
        ) : (
          <HvButton
            type="button"
            variant="primary"
            disabled={blocked}
            onClick={() => setCloseDialogOpen(true)}
          >
            Chốt kỳ &amp; tạo phiếu thu
          </HvButton>
        )}
      </div>

      <AdjustmentDialog
        open={adjustRow !== null}
        onOpenChange={(open) => {
          if (!open) {
            setAdjustRow(null);
          }
        }}
        periodId={periodId}
        row={adjustRow}
      />

      <ClosePeriodDialog
        open={closeDialogOpen}
        onOpenChange={setCloseDialogOpen}
        studentCount={review.totals.student_count}
        contactCount={contactCount}
        grandTotal={review.totals.total_due}
        blocked={blocked}
        pending={closeMutation.isPending}
        onConfirm={handleConfirmClose}
      />
    </div>
  );
}

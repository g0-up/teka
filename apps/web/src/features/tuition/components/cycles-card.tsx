import { Link } from "react-router";

import {
  HvBadge,
  HvButton,
  HvCard,
  HvNotice,
  ProgressBar,
  hvButtonVariants,
} from "@/components/hv";
import { formatMoney } from "@/lib/utils";

import {
  cycleCollectionsHref,
  cycleState,
  cycleStateMeta,
  invoiceHref,
  newestFirst,
  releasedInvoices,
} from "../lib/cycle-status";
import { formatWeekdayDate } from "../lib/tuition-format";
import type { CycleSummary } from "../schemas/cycle-schemas";

export interface CyclesCardProps {
  classId: string;
  cycles: readonly CycleSummary[];
  /** The latest cycle of the live chain: the one that can be followed or deleted. */
  latest: CycleSummary | undefined;
  /** First draft invoice of the latest cycle, for "Soạn hoá đơn". */
  firstDraftInvoiceId: string | null;
  /** Students currently in the class, for the empty-state note. */
  activeStudentCount: number;
  /** The owner: offered open, next and delete. */
  canWrite: boolean;
  onOpenFirstCycle: () => void;
  onOpenNextCycle: () => void;
  onDeleteCycle: (cycle: CycleSummary) => void;
}

const termClassName = "text-[length:var(--text-2xs)] font-extrabold text-ink-500";
const valueClassName = "text-[length:var(--text-sm)] text-ink-900";
const linkButton = hvButtonVariants({ variant: "outline", size: "xs" });

function dateRange(cycle: CycleSummary): string {
  const first = cycle.first ?? cycle.anchor_start;
  if (!cycle.last) return `Từ ${formatWeekdayDate(first)}, lịch chưa đủ buổi để biết ngày kết thúc`;
  const projected = cycle.frozen || cycle.passed >= cycle.session_count ? "" : " (dự kiến)";
  return `${formatWeekdayDate(first)} → ${formatWeekdayDate(cycle.last)}${projected}`;
}

function CycleRow({
  cycle,
  isLatest,
  firstDraftInvoiceId,
  canWrite,
  onOpenNextCycle,
  onDeleteCycle,
}: {
  cycle: CycleSummary;
  isLatest: boolean;
  firstDraftInvoiceId: string | null;
  canWrite: boolean;
  onOpenNextCycle: () => void;
  onDeleteCycle: (cycle: CycleSummary) => void;
}) {
  const state = cycleStateMeta[cycleState(cycle)];
  const released = releasedInvoices(cycle.invoices);
  const titleId = `cycle-${cycle.id}-title`;
  const offerNext = canWrite && isLatest && !cycle.frozen;

  return (
    <li
      aria-labelledby={titleId}
      className="flex flex-col gap-3 rounded-[var(--radius-md)] border border-line-200 p-3"
    >
      <div className="flex flex-wrap items-center gap-2">
        <h3
          id={titleId}
          className="font-display text-[length:var(--text-md)] font-extrabold text-ink-900"
        >
          Đợt {cycle.no}
        </h3>
        <HvBadge size="sm" variant={state.variant}>
          {state.label}
        </HvBadge>
        <span className="text-[length:var(--text-xs)] text-ink-500">{dateRange(cycle)}</span>
      </div>

      <dl className="grid gap-3 sm:grid-cols-4">
        <div>
          <dt className={termClassName}>Học phí</dt>
          <dd className={valueClassName}>
            {cycle.session_count} buổi × {formatMoney(cycle.unit_price)} ={" "}
            <b>{formatMoney(cycle.session_count * cycle.unit_price)}</b>
          </dd>
        </div>
        <div>
          <dt className={termClassName}>Thời gian</dt>
          <dd className={valueClassName}>
            Đã qua {cycle.passed}/{cycle.session_count} buổi theo lịch
            <ProgressBar
              size="sm"
              className="mt-1"
              value={(cycle.passed / Math.max(cycle.session_count, 1)) * 100}
              aria-label={`Đợt ${cycle.no}: đã qua ${cycle.passed}/${cycle.session_count} buổi`}
            />
          </dd>
        </div>
        <div>
          <dt className={termClassName}>Hoá đơn</dt>
          <dd className={valueClassName}>
            {released} đã phát hành · {cycle.invoices.draft} nháp
            <span className="block text-[length:var(--text-xs)] text-ink-500">
              Hạn nộp {formatWeekdayDate(cycle.due_on)}
            </span>
          </dd>
        </div>
        <div>
          <dt className={termClassName}>Đã thu</dt>
          <dd className={valueClassName}>
            {formatMoney(cycle.invoices.total_paid)} / {formatMoney(cycle.invoices.total_due)}
          </dd>
        </div>
      </dl>

      {offerNext && cycle.ending_soon ? (
        <HvNotice tone="warning">
          Đợt {cycle.no} còn {cycle.remaining} buổi: nên tạo Đợt {cycle.no + 1} để phụ huynh nhận
          hoá đơn trước khi đợt mới bắt đầu.
        </HvNotice>
      ) : null}

      <div className="flex flex-wrap items-center gap-2">
        {isLatest && firstDraftInvoiceId ? (
          <Link to={invoiceHref(firstDraftInvoiceId)} className={linkButton}>
            Soạn hoá đơn
          </Link>
        ) : null}
        <Link to={cycleCollectionsHref(cycle.id)} className={linkButton}>
          Thu tiền
        </Link>
        {offerNext ? (
          <HvButton
            type="button"
            size="xs"
            variant={cycle.ending_soon ? "primary" : "outline"}
            onClick={onOpenNextCycle}
          >
            Tạo Đợt {cycle.no + 1}
          </HvButton>
        ) : null}
        {canWrite && isLatest && cycle.can_delete ? (
          <HvButton
            type="button"
            size="xs"
            variant="danger-outline"
            onClick={() => onDeleteCycle(cycle)}
          >
            Xoá đợt
          </HvButton>
        ) : null}
      </div>
    </li>
  );
}

/**
 * "Đợt học phí" (prototype `cyclesCard`): every cycle of the class, newest
 * first, each with its frozen count and price, calendar progress, invoices
 * and money collected.
 */
export function CyclesCard({
  classId,
  cycles,
  latest,
  firstDraftInvoiceId,
  activeStudentCount,
  canWrite,
  onOpenFirstCycle,
  onOpenNextCycle,
  onDeleteCycle,
}: CyclesCardProps) {
  const titleId = `cycles-card-${classId}-title`;
  return (
    <HvCard as="section" aria-labelledby={titleId} className="flex flex-col gap-3">
      <div>
        <h2
          id={titleId}
          className="font-display text-[length:var(--text-lg)] font-extrabold text-ink-900"
        >
          Đợt học phí
        </h2>
        <p className="text-[length:var(--text-xs)] text-ink-500">
          Mỗi đợt chốt số buổi và học phí lúc mở.
        </p>
      </div>

      {cycles.length === 0 ? (
        <div className="flex flex-col items-start gap-3">
          <p className="text-[length:var(--text-sm)] text-ink-700">
            Chưa có đợt nào. Mở Đợt 1 để tạo hoá đơn nháp cho {activeStudentCount} học sinh đang
            học. Phụ huynh chưa nhận gì cho tới khi từng hoá đơn được phát hành.
          </p>
          {canWrite ? (
            <HvButton type="button" size="sm" onClick={onOpenFirstCycle}>
              Mở Đợt 1
            </HvButton>
          ) : null}
        </div>
      ) : (
        <ul className="flex flex-col gap-3">
          {newestFirst(cycles).map((cycle) => (
            <CycleRow
              key={cycle.id}
              cycle={cycle}
              isLatest={cycle.id === latest?.id}
              firstDraftInvoiceId={firstDraftInvoiceId}
              canWrite={canWrite}
              onOpenNextCycle={onOpenNextCycle}
              onDeleteCycle={onDeleteCycle}
            />
          ))}
        </ul>
      )}
    </HvCard>
  );
}

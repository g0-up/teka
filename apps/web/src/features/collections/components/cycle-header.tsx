import { useState } from "react";

import { HvButton, HvCard, HvNotice } from "@/components/hv";
import { useCenterContext } from "@/features/center";
import { GroupNoticeSendAction } from "@/features/group-notice";
import { canWriteClass, useClass } from "@/features/roster";
import { formatWeekdayDate, type CycleDetail } from "@/features/tuition";
import { formatMoney } from "@/lib/utils";

import { ReportCancellationForm } from "./report-cancellation-form";
import { SessionTrack } from "./session-track";

export interface CycleHeaderProps {
  detail: CycleDetail;
  today: string;
}

/** Owner or the class's teacher: the API refuses a cancel from anyone else. */
function useCanReportCancellation(classId: string): boolean {
  const { isOwner } = useCenterContext();
  const klass = useClass(isOwner ? undefined : classId);
  if (isOwner) return true;
  return klass.data ? canWriteClass(false, klass.data) : false;
}

/**
 * The chosen cycle: its dates by the calendar, the track of its sessions,
 * "Báo huỷ buổi" for those who may cancel, and its money. Drafts are not in
 * the totals: they are not owed until issued.
 */
export function CycleHeader({ detail, today }: CycleHeaderProps) {
  const { cycle } = detail;
  const { isOwner } = useCenterContext();
  const canReport = useCanReportCancellation(cycle.class_id);
  const [reporting, setReporting] = useState(false);
  const [cancelledDate, setCancelledDate] = useState<string | null>(null);
  const cancelled = detail.track.filter((entry) => entry.status === "cancelled");
  const reportable = detail.track.some((entry) => entry.status !== "cancelled");
  const headingId = `cycle-heading-${cycle.id}`;

  const facts = [
    cycle.first
      ? `${cycle.session_count} buổi từ ${formatWeekdayDate(cycle.first)}`
      : `${cycle.session_count} buổi`,
    `Đã qua ${cycle.passed}/${cycle.session_count} buổi theo lịch`,
    cycle.last ? `dự kiến kết thúc ${formatWeekdayDate(cycle.last)}` : null,
    `hạn nộp ${formatWeekdayDate(cycle.due_on)}`,
  ].filter((part): part is string => part !== null);

  return (
    <HvCard variant="flat" className="flex flex-col gap-4" aria-labelledby={headingId}>
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div className="min-w-0">
          <h2
            id={headingId}
            className="font-display text-[length:var(--text-lg)] font-bold text-ink-900"
          >
            {detail.class_name} · Đợt {cycle.no}
          </h2>
          <p className="text-[length:var(--text-body-sm)] text-ink-500">{facts.join(" · ")}</p>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <GroupNoticeSendAction classId={cycle.class_id} periodId={cycle.id} isOwner={isOwner} />
          {canReport && reportable && !cycle.frozen ? (
            <HvButton
              type="button"
              variant="outline"
              size="sm"
              aria-expanded={reporting}
              onClick={() => {
                setReporting((open) => !open);
                setCancelledDate(null);
              }}
            >
              Báo huỷ buổi
            </HvButton>
          ) : null}
        </div>
      </div>
      {!isOwner ? (
        <HvNotice tone="info">
          {canReport
            ? "Soạn, phát hành phiếu và tạo đợt kế cần vai Chủ trung tâm."
            : "Báo huỷ buổi cần vai Chủ trung tâm hoặc giáo viên của lớp; soạn, phát hành phiếu và tạo đợt kế cần vai Chủ trung tâm."}{" "}
          Bạn vẫn ghi nhận và đảo khoản thu nếu được giao quyền thu tiền.
        </HvNotice>
      ) : null}
      <SessionTrack track={detail.track} today={today} />
      {cancelled.length > 0 ? (
        <p className="text-[length:var(--text-xs)] text-ink-700">
          <strong>Buổi huỷ:</strong>{" "}
          {cancelled
            .map(
              (entry) =>
                `${formatWeekdayDate(entry.date)}${entry.cancel_reason ? ` · ${entry.cancel_reason}` : ""}`,
            )
            .join("; ")}
          . Học phí không đổi vì đợt vẫn đủ {cycle.session_count} buổi.
        </p>
      ) : null}
      {cancelledDate ? (
        <HvNotice tone="success">
          Đã báo huỷ buổi {formatWeekdayDate(cancelledDate)}. Buổi này không tính vào đợt; ngày dự
          kiến kết thúc ở trên đã cập nhật.
        </HvNotice>
      ) : null}
      {reporting ? (
        <ReportCancellationForm
          detail={detail}
          today={today}
          onClose={() => setReporting(false)}
          onCancelled={(date) => {
            setReporting(false);
            setCancelledDate(date);
          }}
        />
      ) : null}
      <dl className="grid grid-cols-3 gap-3">
        <div>
          <dt className="text-[length:var(--text-xs)] text-ink-500">Phải thu</dt>
          <dd className="font-display text-[length:var(--text-md)] font-bold text-ink-900">
            {formatMoney(cycle.invoices.total_due)}
          </dd>
        </div>
        <div>
          <dt className="text-[length:var(--text-xs)] text-ink-500">Đã thu</dt>
          <dd className="font-display text-[length:var(--text-md)] font-bold text-mint-600">
            {formatMoney(cycle.invoices.total_paid)}
          </dd>
        </div>
        <div>
          <dt className="text-[length:var(--text-xs)] text-ink-500">Còn lại</dt>
          <dd className="font-display text-[length:var(--text-md)] font-bold text-coral-600">
            {formatMoney(Math.max(cycle.invoices.total_remaining, 0))}
          </dd>
        </div>
      </dl>
    </HvCard>
  );
}

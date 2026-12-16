import { useState } from "react";
import { Link } from "react-router";

import { HvBadge, HvButton, HvCard, HvStateBlock, hvToast } from "@/components/hv";
import { formatMoney } from "@/lib/utils";

import { useCreateCycleInvoice, useCycleDetail } from "../hooks/use-cycles";
import { cycleErrorMessage } from "../lib/cycle-errors";
import { invoiceHref, invoiceStateMeta } from "../lib/cycle-status";
import { formatWeekdayDate } from "../lib/tuition-format";
import type { CycleInvoice, CycleSummary } from "../schemas/cycle-schemas";

/** One student currently in the class, as the roster lists them. */
export interface CycleRosterStudent {
  enrollmentId: string;
  studentName: string;
  /** Contact line under the name, e.g. the parent and phone. */
  meta?: string;
}

export interface CycleRosterCardProps {
  classId: string;
  /** Id of the section, the flow strip's "Tạo phiếu" anchor. */
  anchorId: string;
  students: readonly CycleRosterStudent[];
  /** The latest cycle of the live chain; null before Đợt 1. */
  latest: CycleSummary | null;
  /** The owner: may add students and create a missing invoice. */
  canWrite: boolean;
  today: string;
  /** Opens the class's enrol dialog. */
  onAddStudent: () => void;
}

/** The student's invoice in the cycle, preferring a live one over a voided one. */
function invoiceOf(invoices: readonly CycleInvoice[], enrollmentId: string): CycleInvoice | null {
  const own = invoices.filter((invoice) => invoice.enrollment_id === enrollmentId);
  return own.find((invoice) => invoice.status !== "void") ?? own[0] ?? null;
}

/**
 * "Học sinh của lớp" (prototype `rosterCard`): every student in the class
 * with their invoice in the latest cycle. A student the cycle bills but who
 * has no invoice yet (enrolled elsewhere, or the invoice call failed after
 * enrolling) is offered "Tạo phiếu" here.
 */
export function CycleRosterCard({
  classId,
  anchorId,
  students,
  latest,
  canWrite,
  today,
  onAddStudent,
}: CycleRosterCardProps) {
  const detail = useCycleDetail(latest?.id ?? null);
  const createInvoice = useCreateCycleInvoice();
  const [creatingFor, setCreatingFor] = useState<string | null>(null);
  const titleId = `cycle-roster-${classId}-title`;
  const running = latest && latest.passed > 0 && latest.passed < latest.session_count;

  function create(enrollmentId: string, studentName: string) {
    if (!latest) return;
    setCreatingFor(enrollmentId);
    createInvoice.mutate(
      { cycleId: latest.id, enrollmentId },
      {
        onSuccess: () =>
          hvToast(`Đã tạo hoá đơn nháp Đợt ${latest.no} cho ${studentName}.`, {
            variant: "success",
          }),
        onError: (error) =>
          hvToast(cycleErrorMessage(error, "Không tạo được hoá đơn. Thử lại."), {
            variant: "danger",
          }),
        onSettled: () => setCreatingFor(null),
      },
    );
  }

  function invoiceCell(student: CycleRosterStudent) {
    if (!latest) {
      return <span className="text-ink-500">Có hoá đơn khi mở Đợt 1</span>;
    }
    if (detail.isPending) return <span className="text-ink-500">Đang tải…</span>;
    if (detail.isError) return <span className="text-ink-500">Chưa tải được hoá đơn.</span>;
    const invoice = invoiceOf(detail.data.invoices, student.enrollmentId);
    if (invoice) {
      const state = invoiceStateMeta(invoice, today);
      return (
        <span className="flex flex-wrap items-center gap-2">
          <HvBadge size="sm" variant={state.variant}>
            {state.label}
          </HvBadge>
          <span className="text-[length:var(--text-xs)] text-ink-500">
            {invoice.quantity} buổi
            {invoice.quantity < latest.session_count ? " (vào giữa đợt)" : ""} ·{" "}
            {formatMoney(invoice.total_due)}
            {invoice.due_on ? ` · hạn ${formatWeekdayDate(invoice.due_on)}` : ""}
          </span>
        </span>
      );
    }
    const billable = detail.data.without_invoice.some(
      (candidate) => candidate.enrollment_id === student.enrollmentId,
    );
    if (!billable) {
      return <span className="text-ink-500">Không có hoá đơn trong Đợt {latest.no}</span>;
    }
    return (
      <span className="flex flex-wrap items-center gap-2">
        <span className="font-bold text-sun-600">Chưa có phiếu đợt này</span>
        {canWrite ? (
          <HvButton
            type="button"
            size="xs"
            variant="outline"
            disabled={creatingFor !== null}
            aria-label={`Tạo phiếu Đợt ${latest.no} cho ${student.studentName}`}
            onClick={() => create(student.enrollmentId, student.studentName)}
          >
            {creatingFor === student.enrollmentId ? "Đang tạo…" : "Tạo phiếu"}
          </HvButton>
        ) : null}
      </span>
    );
  }

  return (
    <HvCard as="section" id={anchorId} aria-labelledby={titleId} className="flex flex-col gap-3">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h2
          id={titleId}
          className="font-display text-[length:var(--text-lg)] font-extrabold text-ink-900"
        >
          Học sinh của lớp · {students.length}
        </h2>
        {canWrite ? (
          <HvButton type="button" size="xs" variant="outline" onClick={onAddStudent}>
            + Thêm học sinh
          </HvButton>
        ) : null}
      </div>
      {running ? (
        <p className="text-[length:var(--text-xs)] text-ink-500">
          Đợt {latest.no} đang chạy: học sinh thêm bây giờ chỉ đóng các buổi còn lại của đợt, tính
          từ buổi đầu tiên em đi học.
        </p>
      ) : null}
      {students.length === 0 ? (
        <HvStateBlock state="empty" compact title="Chưa có học sinh." />
      ) : (
        <div className="overflow-x-auto">
          <table className="w-full min-w-[520px] text-left text-[length:var(--text-sm)]">
            <thead className="text-[length:var(--text-2xs)] font-extrabold text-ink-500">
              <tr>
                <th scope="col" className="py-2 pr-3">
                  Học sinh
                </th>
                <th scope="col" className="py-2 pr-3">
                  {latest ? `Hoá đơn Đợt ${latest.no}` : "Học phí"}
                </th>
                <th scope="col" className="py-2 text-right">
                  <span className="sr-only">Thao tác</span>
                </th>
              </tr>
            </thead>
            <tbody>
              {students.map((student) => {
                const invoice =
                  latest && detail.data
                    ? invoiceOf(detail.data.invoices, student.enrollmentId)
                    : null;
                return (
                  <tr key={student.enrollmentId} className="border-t border-line-200">
                    <th scope="row" className="py-2 pr-3 align-top font-normal">
                      <span className="block font-bold text-ink-900">{student.studentName}</span>
                      {student.meta ? (
                        <span className="block text-[length:var(--text-xs)] text-ink-500">
                          {student.meta}
                        </span>
                      ) : null}
                    </th>
                    <td className="py-2 pr-3 align-top">{invoiceCell(student)}</td>
                    <td className="py-2 text-right align-top">
                      {invoice ? (
                        <Link
                          to={invoiceHref(invoice.id)}
                          className="font-bold text-mint-600 underline-offset-4 hover:underline"
                          aria-label={`Mở hoá đơn của ${student.studentName}`}
                        >
                          Mở hoá đơn
                        </Link>
                      ) : null}
                    </td>
                  </tr>
                );
              })}
            </tbody>
          </table>
        </div>
      )}
    </HvCard>
  );
}

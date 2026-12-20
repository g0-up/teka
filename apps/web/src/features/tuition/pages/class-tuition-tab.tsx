import { useState } from "react";

import { HvStateBlock } from "@/components/hv";
import { ClassGroupNoticeTemplateCard } from "@/features/group-notice";

import { CycleRosterCard, type CycleRosterStudent } from "../components/cycle-roster-card";
import { CyclesCard } from "../components/cycles-card";
import { DeleteCycleDialog } from "../components/delete-cycle-dialog";
import { FlowStrip } from "../components/flow-strip";
import { NextCycleDialog } from "../components/next-cycle-dialog";
import { OpenCycleDialog } from "../components/open-cycle-dialog";
import { TuitionConfigCard } from "../components/tuition-config-card";
import { useClassCycles, useCycleDetail } from "../hooks/use-cycles";
import { latestActiveCycle } from "../lib/cycle-status";
import type { CycleSummary } from "../schemas/cycle-schemas";
import type { ClassTuition } from "../schemas/tuition-schemas";

export interface ClassTuitionTabProps {
  classId: string;
  classTitle: string;
  tuition: ClassTuition;
  defaultUnitPrice: number;
  /** Weekdays of the class's active timetable (0 = CN). */
  weekdays: readonly number[];
  /** False for a self-paced class. */
  scheduled: boolean;
  today: string;
  /** The center owner: configures, opens, follows and deletes cycles. */
  isOwner: boolean;
  /** The owner or a `billing.view_all` holder: may read cycles, invoices and amounts. */
  canSeeMoney: boolean;
  /** Saves a per-session price through the class update; see `TuitionConfigCard`. */
  onSavePrice?: (price: number) => Promise<unknown>;
  /** Students currently in the class, for the roster card. */
  students: readonly CycleRosterStudent[];
  /** Opens the class's enrol dialog; the owner only. */
  onAddStudent: () => void;
}

const MONEY_HIDDEN_NOTE =
  "Bạn xem được cấu hình và vị trí buổi theo đợt. Số tiền, các đợt và hoá đơn chỉ Chủ trung tâm và người có quyền xem toàn bộ học phí xem được.";
const READ_ONLY_NOTE =
  "Đang xem với vai Kế toán: xem được cấu hình và các đợt; sửa cấu hình, mở đợt, thêm học sinh cần vai Chủ trung tâm.";

/**
 * The class's "Học phí" tab (prototype `clsScreen`, variant B): the
 * five-step flow, the setting, the cycles and the students with their
 * invoice in the latest cycle. Cycles and amounts are drawn only for a
 * viewer who may read them (the API answers others 404); everyone else
 * reads the setting without amounts.
 */
export function ClassTuitionTab({
  classId,
  classTitle,
  tuition,
  defaultUnitPrice,
  weekdays,
  scheduled,
  today,
  isOwner,
  canSeeMoney,
  onSavePrice,
  students,
  onAddStudent,
}: ClassTuitionTabProps) {
  const cycleClass = tuition.model === "cycle";
  const cycles = useClassCycles(classId, canSeeMoney);
  const latest = cycles.data ? latestActiveCycle(cycles.data.cycles) : undefined;
  const latestDetail = useCycleDetail(latest?.id ?? null);
  const firstDraftInvoiceId =
    latestDetail.data?.invoices.find((invoice) => invoice.status === "draft")?.id ?? null;
  const [dialog, setDialog] = useState<"first" | "next" | null>(null);
  const [deleting, setDeleting] = useState<CycleSummary | null>(null);
  const configAnchorId = `tuition-config-${classId}-title`;
  const rosterAnchorId = `cycle-roster-${classId}`;
  const sessionCount = cycles.data?.tuition.session_count ?? tuition.session_count;
  const openFirst = () => setDialog("first");
  const openNext = () => setDialog("next");

  // A class editor who may change a per-session price keeps the card's own note.
  const editsPrice = Boolean(onSavePrice) && !cycleClass;
  const viewerNote =
    !canSeeMoney && cycleClass
      ? MONEY_HIDDEN_NOTE
      : canSeeMoney && !isOwner && !editsPrice
        ? READ_ONLY_NOTE
        : undefined;

  return (
    <div className="flex flex-col gap-4">
      {canSeeMoney && cycles.isError ? (
        <HvStateBlock
          state="error"
          compact
          title="Không tải được các đợt học phí"
          description="Kiểm tra kết nối rồi thử lại."
          onRetry={() => void cycles.refetch()}
        />
      ) : null}

      {cycles.data ? (
        <FlowStrip
          classId={classId}
          cycles={cycles.data}
          latest={latest}
          firstDraftInvoiceId={firstDraftInvoiceId}
          canWrite={isOwner}
          configAnchorId={configAnchorId}
          rosterAnchorId={rosterAnchorId}
          onOpenFirstCycle={openFirst}
          onOpenNextCycle={openNext}
        />
      ) : null}

      <TuitionConfigCard
        classId={classId}
        classTitle={classTitle}
        tuition={tuition}
        defaultUnitPrice={defaultUnitPrice}
        weekdays={weekdays}
        scheduled={scheduled}
        canConfigure={isOwner}
        onSavePrice={onSavePrice}
        latestCycle={cycles.data ? (latest ?? null) : undefined}
        modelLocked={cycles.data?.model_locked ?? false}
        showAmounts={canSeeMoney || !cycleClass}
        viewerNote={viewerNote}
        onOpenFirstCycle={isOwner ? openFirst : undefined}
      />

      {cycleClass && cycles.data ? (
        <>
          <CyclesCard
            classId={classId}
            cycles={cycles.data.cycles}
            latest={latest}
            firstDraftInvoiceId={firstDraftInvoiceId}
            activeStudentCount={students.length}
            canWrite={isOwner}
            onOpenFirstCycle={openFirst}
            onOpenNextCycle={openNext}
            onDeleteCycle={setDeleting}
          />
          <CycleRosterCard
            classId={classId}
            anchorId={rosterAnchorId}
            students={students}
            latest={latest ?? null}
            canWrite={isOwner}
            today={today}
            onAddStudent={onAddStudent}
          />
        </>
      ) : null}

      {isOwner ? <ClassGroupNoticeTemplateCard classId={classId} model={tuition.model} /> : null}

      {isOwner ? (
        <>
          <OpenCycleDialog
            open={dialog === "first"}
            onOpenChange={(open) => setDialog(open ? "first" : null)}
            classId={classId}
            classTitle={classTitle}
            defaultSessionCount={sessionCount}
            today={today}
          />
          {latest ? (
            <NextCycleDialog
              open={dialog === "next"}
              onOpenChange={(open) => setDialog(open ? "next" : null)}
              classId={classId}
              classTitle={classTitle}
              defaultSessionCount={sessionCount}
              previous={latest}
              today={today}
            />
          ) : null}
          <DeleteCycleDialog
            cycle={deleting}
            onOpenChange={(open) => {
              if (!open) setDeleting(null);
            }}
            classTitle={classTitle}
          />
        </>
      ) : null}
    </div>
  );
}

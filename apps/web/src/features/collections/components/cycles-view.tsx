import { useMemo, useState } from "react";

import { HvButton, HvNotice, HvStateBlock } from "@/components/hv";
import { useCenterContext } from "@/features/center";
import { useClass } from "@/features/roster";
import {
  formatWeekdayDate,
  NextCycleDialog,
  useCycleDetail,
  type CycleDetail,
} from "@/features/tuition";

import { CycleHeader } from "./cycle-header";
import { CycleNav } from "./cycle-nav";
import { StudentInvoiceCard } from "./student-invoice-card";
import { useInvalidateCollectionViews } from "../hooks/use-collections";
import { useOutstanding } from "../hooks/use-outstanding";
import type { CollectionCycle, OutstandingRow } from "../schemas/collections-schemas";

export interface CyclesViewProps {
  cycles: readonly CollectionCycle[];
  selectedId: string;
  onSelect: (cycleId: string) => void;
  today: string;
}

/**
 * Prototype variant B: the cycles still collecting on the left, the chosen
 * cycle on the right with its track, its money and one card per student.
 */
export function CyclesView({ cycles, selectedId, onSelect, today }: CyclesViewProps) {
  const selected = cycles.find((cycle) => cycle.id === selectedId) ?? cycles[0];
  const detail = useCycleDetail(selected?.id ?? null);

  if (!selected) return null;

  return (
    <div className="grid gap-4 md:grid-cols-[minmax(0,260px)_minmax(0,1fr)]">
      <CycleNav cycles={cycles} selectedId={selected.id} onSelect={onSelect} />
      <div className="flex min-w-0 flex-col gap-4">
        {detail.isPending ? (
          <HvStateBlock state="loading" title="Đang tải đợt…" />
        ) : detail.isError ? (
          <HvStateBlock
            state="error"
            title="Không tải được đợt"
            description="Kiểm tra kết nối rồi thử lại."
            onRetry={() => void detail.refetch()}
          />
        ) : (
          <>
            {selected.ending_soon && !selected.frozen ? (
              <EndingSoonBanner cycle={selected} detail={detail.data} today={today} />
            ) : null}
            <CycleHeader detail={detail.data} today={today} />
            <CycleStudents detail={detail.data} today={today} />
          </>
        )}
      </div>
    </div>
  );
}

function EndingSoonBanner({
  cycle,
  detail,
  today,
}: {
  cycle: CollectionCycle;
  detail: CycleDetail;
  today: string;
}) {
  const { isOwner } = useCenterContext();
  const [open, setOpen] = useState(false);
  const klass = useClass(isOwner ? cycle.class_id : undefined);
  const invalidate = useInvalidateCollectionViews();
  const next = cycle.no + 1;
  const end = cycle.last ? ` (dự kiến kết thúc ${formatWeekdayDate(cycle.last)})` : "";
  const lead =
    cycle.remaining > 0
      ? `${cycle.class_name} còn ${cycle.remaining} buổi nữa hết Đợt ${cycle.no}${end}.`
      : `${cycle.class_name} đã hết Đợt ${cycle.no}${end}.`;

  return (
    <HvNotice tone="warning" title="Sắp hết đợt">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <p>
          {lead} Tạo Đợt {next} để có hoá đơn nháp trước khi đợt mới bắt đầu.
        </p>
        {isOwner ? (
          <HvButton type="button" size="sm" onClick={() => setOpen(true)}>
            Tạo Đợt {next}
          </HvButton>
        ) : null}
      </div>
      {isOwner && open ? (
        <NextCycleDialog
          open={open}
          onOpenChange={setOpen}
          classId={cycle.class_id}
          classTitle={cycle.class_name}
          defaultSessionCount={klass.data?.tuition.session_count ?? cycle.session_count}
          previous={detail.cycle}
          today={today}
          onOpened={invalidate}
        />
      ) : null}
    </HvNotice>
  );
}

function CycleStudents({ detail, today }: { detail: CycleDetail; today: string }) {
  const { cycle } = detail;
  // Phone and notice state come with the outstanding rows; a paid invoice has none.
  const outstanding = useOutstanding({ period_id: cycle.id, per_page: 100 });
  const byInvoice = useMemo(() => {
    const map = new Map<string, OutstandingRow>();
    for (const row of outstanding.data?.items ?? []) map.set(row.invoice_id, row);
    return map;
  }, [outstanding.data]);
  const invoices = detail.invoices.filter((invoice) => invoice.status !== "void");

  return (
    <section aria-labelledby={`cycle-students-${cycle.id}`} className="flex flex-col gap-3">
      <h2
        id={`cycle-students-${cycle.id}`}
        className="font-display text-[length:var(--text-md)] font-bold text-ink-900"
      >
        Học sinh trong đợt · {invoices.length}
      </h2>
      {invoices.length === 0 ? (
        <HvStateBlock
          state="empty"
          compact
          title="Đợt này chưa có phiếu nào."
          description="Soạn phiếu cho học sinh ở tab Học phí của lớp."
        />
      ) : (
        <div className="grid gap-3 lg:grid-cols-2">
          {invoices.map((invoice) => (
            <StudentInvoiceCard
              key={invoice.id}
              invoice={invoice}
              sessionCount={cycle.session_count}
              cycleNo={cycle.no}
              classId={cycle.class_id}
              outstanding={byInvoice.get(invoice.id)}
              today={today}
            />
          ))}
        </div>
      )}
    </section>
  );
}

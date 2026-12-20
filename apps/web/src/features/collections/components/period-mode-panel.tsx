import { HvCard, HvStateBlock } from "@/components/hv";
import { ClassPickerSelect } from "@/features/roster";
import { formatMoney } from "@/lib/utils";

import { ClassCollectionGroup } from "./class-collection-group";
import { CollectionsViewToggle } from "./collections-view-toggle";
import { ContactCollectionRow } from "./contact-collection-row";
import {
  useClassCollectionsList,
  useCollectionsSummary,
  useContactCollectionsList,
} from "../hooks/use-collections";
import type { PaymentStatus } from "../schemas/collections-schemas";
import type { CollectionsGrouping } from "../types/collections-types";

export interface PeriodModePanelProps {
  periodId: string;
  group: CollectionsGrouping;
  status: PaymentStatus | undefined;
  classId: string;
  onGroupChange: (group: CollectionsGrouping) => void;
  onClassChange: (classId: string) => void;
}

/**
 * One month's collections as the per-month page showed them: the month's
 * totals, then one row per family or one class's invoice lines. The by-class
 * grouping needs a class: its endpoint answers one class per request.
 */
export function PeriodModePanel({
  periodId,
  group,
  status,
  classId,
  onGroupChange,
  onClassChange,
}: PeriodModePanelProps) {
  const { data: summary } = useCollectionsSummary(periodId);
  const contactQuery = useContactCollectionsList(group === "contact" ? periodId : undefined, {
    status,
  });
  const classQuery = useClassCollectionsList(group === "class" ? periodId : undefined, {
    class_id: classId,
    status,
  });
  const rows = contactQuery.data?.items ?? [];
  const rowsByClass = classQuery.data?.items ?? [];
  const percent =
    summary && summary.total_due > 0
      ? Math.round((summary.total_paid / summary.total_due) * 100)
      : 0;

  return (
    <div className="flex flex-col gap-4">
      {summary ? (
        <HvCard variant="flat" className="flex flex-col gap-3" aria-label="Tổng kết tháng">
          <div className="flex flex-wrap items-center gap-6">
            <div>
              <p className="text-[length:var(--text-xs)] text-ink-500">Phải thu</p>
              <p className="font-display text-[length:var(--text-md)] font-bold text-ink-900">
                {formatMoney(summary.total_due)}
              </p>
            </div>
            <div>
              <p className="text-[length:var(--text-xs)] text-ink-500">Đã thu</p>
              <p className="font-display text-[length:var(--text-md)] font-bold text-mint-600">
                {formatMoney(summary.total_paid)}
              </p>
            </div>
            <div>
              <p className="text-[length:var(--text-xs)] text-ink-500">Còn lại</p>
              <p className="font-display text-[length:var(--text-md)] font-bold text-coral-600">
                {formatMoney(summary.total_outstanding)}
              </p>
            </div>
          </div>
          <div className="h-2 w-full overflow-hidden rounded-[var(--radius-pill)] bg-cream-200">
            <div
              className="h-full rounded-[var(--radius-pill)] bg-mint-400"
              style={{ width: `${Math.min(100, Math.max(0, percent))}%` }}
            />
          </div>
        </HvCard>
      ) : null}

      <div className="flex flex-wrap items-center gap-3">
        <CollectionsViewToggle value={group} onChange={onGroupChange} />
        {group === "class" ? (
          <ClassPickerSelect
            params={{ status: "active" }}
            selectedId={classId}
            onSelect={onClassChange}
          />
        ) : null}
      </div>

      {group === "contact" ? (
        <div className="flex flex-col gap-3">
          {contactQuery.isPending ? (
            <HvStateBlock state="loading" title="Đang tải công nợ phụ huynh…" />
          ) : contactQuery.isError ? (
            <HvStateBlock
              state="error"
              title="Không tải được công nợ phụ huynh"
              description="Kiểm tra kết nối rồi thử lại."
              onRetry={() => void contactQuery.refetch()}
            />
          ) : rows.length === 0 ? (
            <HvStateBlock state="empty" title="Không có phụ huynh nào." />
          ) : (
            rows.map((row) => (
              <ContactCollectionRow key={row.contact_id} row={row} periodId={periodId} />
            ))
          )}
        </div>
      ) : (
        <div className="flex flex-col gap-3">
          {!classId ? (
            <HvStateBlock state="empty" title="Chọn một lớp để xem." />
          ) : classQuery.isPending ? (
            <HvStateBlock state="loading" title="Đang tải công nợ của lớp…" />
          ) : classQuery.isError ? (
            <HvStateBlock
              state="error"
              title="Không tải được công nợ của lớp"
              description="Kiểm tra kết nối rồi thử lại."
              onRetry={() => void classQuery.refetch()}
            />
          ) : rowsByClass.length === 0 ? (
            <HvStateBlock state="empty" title="Lớp này chưa có buổi học nào trong kỳ." />
          ) : (
            <ClassCollectionGroup
              classId={classId}
              periodId={periodId}
              className={rowsByClass[0]!.class_name}
              rows={rowsByClass}
            />
          )}
        </div>
      )}
    </div>
  );
}

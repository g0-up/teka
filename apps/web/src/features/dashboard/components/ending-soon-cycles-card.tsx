import { Link } from "react-router";

import { HvCard } from "@/components/hv";
import { useCenterContext } from "@/features/center";
import {
  endingSoonCycles,
  useCollectionCycles,
  type CollectionCycle,
} from "@/features/collections";
import { formatWeekdayDate } from "@/features/tuition";

function cycleProgress(cycle: CollectionCycle): string {
  const end = cycle.last ? `, dự kiến kết thúc ${formatWeekdayDate(cycle.last)}` : "";
  return cycle.remaining > 0
    ? `Còn ${cycle.remaining} buổi nữa hết Đợt ${cycle.no}${end}`
    : `Đã hết Đợt ${cycle.no}${end}`;
}

/**
 * Cycle classes close to the end of their running cycle with no next cycle
 * yet, for whoever may see cycle money (owner, `billing.view_all`). Computed
 * on read from the collections cycles list; each row opens the class's
 * tuition tab, where the next cycle is created. Renders nothing while
 * loading, on error, or when no class is ending: it is a nudge, not a check
 * the dashboard must prove ran.
 */
export function EndingSoonCyclesCard({ className }: { className?: string }) {
  const center = useCenterContext();
  const canSeeCycles = center.isOwner || center.has("billing.view_all");
  const cycles = useCollectionCycles(center.isResolved && canSeeCycles);

  if (!canSeeCycles || !cycles.data) return null;
  const ending = endingSoonCycles(cycles.data);
  if (ending.length === 0) return null;

  return (
    <HvCard
      as="section"
      variant="flat"
      className={className}
      aria-labelledby="ending-soon-cycles-title"
    >
      <h2
        id="ending-soon-cycles-title"
        className="font-display text-[length:var(--text-md)] font-bold text-ink-900"
      >
        Sắp hết đợt
      </h2>
      <p className="text-[length:var(--text-body-sm)] text-ink-500">
        Tạo đợt kế để có hoá đơn nháp trước khi đợt mới bắt đầu.
      </p>
      <ul className="mt-3 flex flex-col gap-2">
        {ending.map((cycle) => (
          <li key={cycle.id}>
            <Link
              to={`/classes/${cycle.class_id}?tab=tuition`}
              className="flex flex-wrap items-center justify-between gap-2 rounded-[var(--radius-md)] border border-line-200 px-3 py-2 hover:bg-cream-100 focus-visible:ring-4 focus-visible:outline-none"
            >
              <span className="font-bold text-ink-900">
                {cycle.class_name} · Đợt {cycle.no}
              </span>
              <span className="text-[length:var(--text-xs)] text-ink-500">
                {cycleProgress(cycle)}
              </span>
            </Link>
          </li>
        ))}
      </ul>
    </HvCard>
  );
}

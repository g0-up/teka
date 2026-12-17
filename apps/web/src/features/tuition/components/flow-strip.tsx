import { Link } from "react-router";

import { HvBadge, HvButton, HvCard, ProgressBar, hvButtonVariants } from "@/components/hv";
import { cn, formatMoney } from "@/lib/utils";

import { formatWeekdayDate } from "../lib/tuition-format";
import {
  cycleCollectionsHref,
  invoiceHref,
  liveInvoices,
  releasedInvoices,
} from "../lib/cycle-status";
import type { ClassCycles, CycleFlowStep, CycleSummary } from "../schemas/cycle-schemas";

export interface FlowStripProps {
  classId: string;
  cycles: ClassCycles;
  /** The latest cycle of the live chain; undefined before Đợt 1. */
  latest: CycleSummary | undefined;
  /** First draft invoice of the latest cycle, the target of "Soạn hoá đơn". */
  firstDraftInvoiceId: string | null;
  /** The owner: offered the actions that write. Everyone else follows links only. */
  canWrite: boolean;
  /** Id of the config card heading, the target of step 1. */
  configAnchorId: string;
  /** Id of the roster card, where invoices are created when the cycle has none. */
  rosterAnchorId: string;
  onOpenFirstCycle: () => void;
  onOpenNextCycle: () => void;
}

const STEP_TITLES: Record<CycleFlowStep, string> = {
  1: "Cấu hình cách thu",
  2: "Mở đợt",
  3: "Soạn và phát hành hoá đơn",
  4: "Thu tiền",
  5: "Tạo đợt kế",
};

const linkButton = hvButtonVariants({ variant: "primary", size: "xs" });

function stepNotes(
  cycles: ClassCycles,
  latest: CycleSummary | undefined,
): Record<CycleFlowStep, string> {
  const { tuition } = cycles;
  if (tuition.model !== "cycle") {
    const onlyCycle = "Chỉ có ở lớp thu theo đợt";
    return { 1: "Đang thu theo buổi", 2: onlyCycle, 3: onlyCycle, 4: onlyCycle, 5: onlyCycle };
  }
  const released = latest ? releasedInvoices(latest.invoices) : 0;
  return {
    1: `Theo đợt ${tuition.session_count ?? "…"} buổi × ${formatMoney(tuition.unit_price)}`,
    2: latest
      ? `Đợt ${latest.no} từ ${formatWeekdayDate(latest.first ?? latest.anchor_start)}`
      : "Chưa có đợt nào",
    3: latest
      ? `${released}/${liveInvoices(latest.invoices)} hoá đơn đã phát hành`
      : "Có sau khi mở đợt",
    4:
      latest && released > 0
        ? `${latest.invoices.paid}/${released} học sinh đã đóng`
        : "Có sau khi phát hành",
    5:
      latest?.ending_soon === true
        ? `Còn ${latest.remaining} buổi: nên tạo Đợt ${latest.no + 1}`
        : `Nhắc khi đợt còn ${tuition.remind_at ?? "…"} buổi`,
  };
}

/**
 * Where the class is in the five-step cycle flow (prototype `flowStrip`).
 * The API decides the step; the strip only words it and offers the one
 * action that moves the class on.
 */
export function FlowStrip({
  classId,
  cycles,
  latest,
  firstDraftInvoiceId,
  canWrite,
  configAnchorId,
  rosterAnchorId,
  onOpenFirstCycle,
  onOpenNextCycle,
}: FlowStripProps) {
  const current = cycles.step;
  const notes = stepNotes(cycles, latest);

  function action(step: CycleFlowStep) {
    switch (step) {
      case 1:
        return canWrite ? (
          <a href={`#${configAnchorId}`} className={linkButton}>
            Chọn “Theo đợt” ở cấu hình
          </a>
        ) : null;
      case 2:
        return canWrite ? (
          <HvButton type="button" size="xs" onClick={onOpenFirstCycle}>
            Mở Đợt 1
          </HvButton>
        ) : null;
      case 3:
        if (firstDraftInvoiceId) {
          return (
            <Link to={invoiceHref(firstDraftInvoiceId)} className={linkButton}>
              Soạn hoá đơn
            </Link>
          );
        }
        return canWrite ? (
          <a href={`#${rosterAnchorId}`} className={linkButton}>
            Tạo phiếu
          </a>
        ) : null;
      case 4:
        return latest ? (
          <Link to={cycleCollectionsHref(latest.id)} className={linkButton}>
            Thu tiền
          </Link>
        ) : null;
      case 5:
        return canWrite && latest ? (
          <HvButton type="button" size="xs" onClick={onOpenNextCycle}>
            Tạo Đợt {latest.no + 1}
          </HvButton>
        ) : null;
    }
  }

  return (
    <HvCard as="section" padding="sm" aria-labelledby={`flow-strip-${classId}-title`}>
      <h2 id={`flow-strip-${classId}-title`} className="sr-only">
        Luồng thu học phí
      </h2>
      <ProgressBar
        size="sm"
        value={((current - 1) / 4) * 100}
        aria-label={`Bước ${current} trên 5`}
        className="mb-3"
      />
      <nav aria-label="Luồng thu học phí của lớp">
        <ol className="grid gap-2 sm:grid-cols-5">
          {([1, 2, 3, 4, 5] as const).map((step) => {
            const done = step < current;
            const on = step === current;
            return (
              <li
                key={step}
                aria-current={on ? "step" : undefined}
                className={cn(
                  "flex flex-col gap-1 rounded-[var(--radius-md)] border-[1.5px] p-2.5",
                  on ? "border-mint-400 bg-mint-50" : "border-line-200 bg-white",
                )}
              >
                <span className="flex items-center gap-1.5">
                  <HvBadge size="sm" variant={done ? "success" : on ? "math" : "neutral"}>
                    {done ? "✓ " : ""}Bước {step}
                  </HvBadge>
                </span>
                <span className="font-display text-[length:var(--text-sm)] font-bold text-ink-900">
                  {STEP_TITLES[step]}
                </span>
                <span className="text-[length:var(--text-2xs)] text-ink-500">{notes[step]}</span>
                {on ? <span className="mt-1">{action(step)}</span> : null}
              </li>
            );
          })}
        </ol>
      </nav>
    </HvCard>
  );
}

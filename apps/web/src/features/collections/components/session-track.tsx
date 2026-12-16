import { formatWeekdayDate, type CycleTrackEntry } from "@/features/tuition";
import { cn } from "@/lib/utils";

export interface SessionTrackProps {
  track: readonly CycleTrackEntry[];
  today: string;
}

type Mark = "passed" | "upcoming" | "cancelled";

function markOf(entry: CycleTrackEntry, today: string): Mark {
  if (entry.status === "cancelled") return "cancelled";
  return entry.date <= today ? "passed" : "upcoming";
}

const markText: Record<Mark, string> = {
  passed: "đã qua",
  upcoming: "sắp tới",
  cancelled: "đã huỷ, không tính vào đợt",
};

const markClassName: Record<Mark, string> = {
  passed: "border-mint-600 bg-mint-600 text-white",
  upcoming: "border-line-200 bg-white text-ink-500",
  cancelled: "border-coral-600 bg-coral-100 text-coral-600",
};

/**
 * Every date of the cycle in order. A date counts as passed by the calendar
 * alone, never by attendance; a cancelled date stays on the track, crossed,
 * and the cycle runs one date longer for it.
 */
export function SessionTrack({ track, today }: SessionTrackProps) {
  if (track.length === 0) {
    return <p className="text-[length:var(--text-xs)] text-ink-500">Đợt chưa có lịch buổi học.</p>;
  }
  const marks = track.map((entry) => markOf(entry, today));
  const passed = marks.filter((mark) => mark === "passed").length;
  const cancelled = marks.filter((mark) => mark === "cancelled").length;
  return (
    <div className="flex flex-col gap-2">
      <ol aria-label="Các buổi của đợt" className="flex flex-wrap gap-1.5">
        {track.map((entry, index) => {
          const mark = marks[index] ?? "upcoming";
          return (
            <li
              key={`${entry.date}-${index}`}
              title={`${formatWeekdayDate(entry.date)} · ${markText[mark]}`}
              className={cn(
                "flex size-6 items-center justify-center rounded-full border-2 text-[length:var(--text-2xs)] font-bold",
                markClassName[mark],
              )}
            >
              <span aria-hidden="true">{mark === "cancelled" ? "×" : ""}</span>
              <span className="sr-only">
                {formatWeekdayDate(entry.date)} · {markText[mark]}
              </span>
            </li>
          );
        })}
      </ol>
      <p
        className="flex flex-wrap gap-3 text-[length:var(--text-2xs)] text-ink-500"
        aria-hidden="true"
      >
        <span className="flex items-center gap-1">
          <i className={cn("size-3 rounded-full border-2", markClassName.passed)} />
          Đã qua (theo lịch)
        </span>
        <span className="flex items-center gap-1">
          <i className={cn("size-3 rounded-full border-2", markClassName.upcoming)} />
          Sắp tới
        </span>
        <span className="flex items-center gap-1">
          <i className={cn("size-3 rounded-full border-2", markClassName.cancelled)} />
          Đã huỷ, không tính vào đợt
        </span>
      </p>
      <p className="sr-only">
        Đã qua {passed} buổi theo lịch, {cancelled} buổi huỷ.
      </p>
    </div>
  );
}

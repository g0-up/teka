import { HvBadge, HvCard } from "@/components/hv";
import { cn, formatSessionDate } from "@/lib/utils";

import { sessionTime } from "../lib/schedule-calendar";
import type { PublicSession } from "../schemas/schedule-link-schemas";

export interface ScheduleDayPanelProps {
  date: string;
  today: string;
  sessions: PublicSession[];
  /** Whether the month's sessions are on hand, still loading, or failed to load. */
  status: "ready" | "loading" | "failed";
}

const note = "mt-2 text-[length:var(--text-body-sm)] text-ink-500";

/** The selected day's sessions, under the grid on a phone and beside it on a desktop. */
export function ScheduleDayPanel({ date, today, sessions, status }: ScheduleDayPanelProps) {
  return (
    <HvCard as="section" aria-label="Ngày đã chọn">
      <h2 className="font-display text-[length:var(--text-sm)] font-bold text-ink-900">
        {date === today ? `Hôm nay · ${formatSessionDate(date)}` : formatSessionDate(date)}
      </h2>
      {status === "loading" ? (
        <p className={note}>Đang tải…</p>
      ) : status === "failed" ? (
        <p className={note}>Chưa tải được ngày này.</p>
      ) : sessions.length === 0 ? (
        <p className={note}>Không có buổi học.</p>
      ) : (
        <ul className="mt-1 flex flex-col divide-y divide-line-100">
          {sessions.map((session, index) => (
            <SessionRow key={index} session={session} />
          ))}
        </ul>
      )}
    </HvCard>
  );
}

function SessionRow({ session }: { session: PublicSession }) {
  const cancelled = session.status === "cancelled";
  return (
    <li className="flex items-center justify-between gap-2 py-2 text-[length:var(--text-body-sm)]">
      <p className={cn("min-w-0 font-bold text-ink-900", cancelled && "text-ink-500 line-through")}>
        {sessionTime(session)}
      </p>
      <div className="flex shrink-0 flex-wrap justify-end gap-1">
        {session.makeup ? (
          <HvBadge variant="info" size="sm">
            Học bù
          </HvBadge>
        ) : null}
        {cancelled ? (
          <HvBadge variant="danger" size="sm">
            Nghỉ
          </HvBadge>
        ) : null}
        {session.status === "held" ? (
          <HvBadge variant="neutral" size="sm">
            Đã học
          </HvBadge>
        ) : null}
      </div>
    </li>
  );
}

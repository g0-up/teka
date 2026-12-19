import { addDaysIso, formatDayMonth } from "@/lib/utils";

import type { PublicSession } from "../schemas/schedule-link-schemas";

export interface ScheduleWeek {
  /** Monday of the week, YYYY-MM-DD. */
  monday: string;
  label: string;
  sessions: PublicSession[];
}

/** Monday of the week holding `iso`; DATE arithmetic in UTC, never the browser zone. */
export function mondayOf(iso: string): string {
  const weekday = new Date(`${iso}T00:00:00Z`).getUTCDay();
  return addDaysIso(iso, -((weekday + 6) % 7));
}

/**
 * Groups sessions (already in date order) by calendar week. `currentMonday`
 * is the first day of the window the server chose — this week on the Vietnam
 * calendar — so "Tuần này" never depends on the reader's clock.
 */
export function groupByWeek(sessions: PublicSession[], currentMonday: string): ScheduleWeek[] {
  const weeks: ScheduleWeek[] = [];
  for (const session of sessions) {
    const monday = mondayOf(session.date);
    let week = weeks.at(-1);
    if (week?.monday !== monday) {
      const range = `${formatDayMonth(monday)} – ${formatDayMonth(addDaysIso(monday, 6))}`;
      const prefix =
        monday === currentMonday
          ? "Tuần này"
          : monday === addDaysIso(currentMonday, 7)
            ? "Tuần sau"
            : "Tuần";
      week = { monday, label: `${prefix} · ${range}`, sessions: [] };
      weeks.push(week);
    }
    week.sessions.push(session);
  }
  return weeks;
}

/** "18:00–19:30", wall-clock as the center entered it; no zone conversion. */
export function timeRange(start: string, durationMin: number | null): string {
  const from = start.slice(0, 5);
  if (durationMin === null) {
    return from;
  }
  const [hour = 0, minute = 0] = from.split(":").map(Number);
  const total = (hour * 60 + minute + durationMin) % (24 * 60);
  const pad = (n: number) => String(n).padStart(2, "0");
  return `${from}–${pad(Math.floor(total / 60))}:${pad(total % 60)}`;
}

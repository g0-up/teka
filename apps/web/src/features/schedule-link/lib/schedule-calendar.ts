import { addDaysIso, formatSessionDate, mondayFirstWeekday, monthBounds } from "@/lib/utils";

import type { PublicSession } from "../schemas/schedule-link-schemas";

/** How a session reads to a family; a cancelled makeup is still a day off. */
export type SessionState = "planned" | "makeup" | "held" | "cancelled";

/** Display order for dots and the legend. */
export const SESSION_STATES: readonly SessionState[] = ["planned", "makeup", "held", "cancelled"];

export const SESSION_STATE_LABELS: Record<SessionState, string> = {
  planned: "Có học",
  makeup: "Học bù",
  held: "Đã học",
  cancelled: "Nghỉ",
};

export interface CalendarCell {
  /** YYYY-MM-DD. */
  date: string;
  /** False for the leading and trailing days of the neighbouring months. */
  inMonth: boolean;
  /** False outside the server's window (past the class's end date): no data there. */
  inWindow: boolean;
  sessions: PublicSession[];
}

export function sessionState(session: PublicSession): SessionState {
  if (session.status === "cancelled") {
    return "cancelled";
  }
  if (session.makeup) {
    return "makeup";
  }
  return session.status === "held" ? "held" : "planned";
}

/** The distinct states of a day's sessions, in display order. */
export function cellStates(sessions: PublicSession[]): SessionState[] {
  const present = new Set(sessions.map(sessionState));
  return SESSION_STATES.filter((state) => present.has(state));
}

/**
 * The Monday-first weeks covering `month`, every day carrying its sessions.
 * Adjacent-month days are included with their sessions, since the server's
 * window spans whole weeks; days outside `[from, to]` are marked as such.
 * All arithmetic is on DATE strings in UTC.
 */
export function buildMonthGrid(
  month: string,
  sessions: PublicSession[],
  from: string,
  to: string,
): CalendarCell[][] {
  const { from: first, to: last } = monthBounds(month);
  const start = addDaysIso(first, -mondayFirstWeekday(first));
  const end = addDaysIso(last, 6 - mondayFirstWeekday(last));

  const byDate = new Map<string, PublicSession[]>();
  for (const session of sessions) {
    const bucket = byDate.get(session.date) ?? [];
    bucket.push(session);
    byDate.set(session.date, bucket);
  }

  const weeks: CalendarCell[][] = [];
  let week: CalendarCell[] = [];
  for (let date = start; date <= end; date = addDaysIso(date, 1)) {
    week.push({
      date,
      inMonth: date.startsWith(month),
      inWindow: date >= from && date <= to,
      sessions: byDate.get(date) ?? [],
    });
    if (week.length === 7) {
      weeks.push(week);
      week = [];
    }
  }
  return weeks;
}

/**
 * The day selected when a month opens: today when it falls in the month,
 * else the month's first day with a session, else the 1st.
 */
export function defaultSelectedDay(month: string, today: string, weeks: CalendarCell[][]): string {
  if (today.startsWith(month)) {
    return today;
  }
  const firstWithSession = weeks.flat().find((cell) => cell.inMonth && cell.sessions.length > 0);
  return firstWithSession?.date ?? `${month}-01`;
}

/** "Tháng 12/2026". */
export function monthTitle(month: string): string {
  const [year, monthNumber] = month.split("-");
  return `Tháng ${Number(monthNumber)}/${year}`;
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

export function sessionTime(session: PublicSession): string {
  return session.start_time ? timeRange(session.start_time, session.duration_min) : "Chưa có giờ";
}

/**
 * A day button's accessible name, since its dots and chips are hidden from
 * assistive tech: "Th 3, 22/12: 18:00–19:30 Nghỉ".
 */
export function daySummary(cell: CalendarCell): string {
  const date = formatSessionDate(cell.date);
  if (cell.sessions.length === 0) {
    return `${date}: không có buổi học`;
  }
  const parts = cell.sessions.map((session) => {
    const state = sessionState(session);
    const time = sessionTime(session);
    return state === "planned" ? time : `${time} ${SESSION_STATE_LABELS[state]}`;
  });
  return `${date}: ${parts.join(", ")}`;
}

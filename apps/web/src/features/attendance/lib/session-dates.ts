import type { Session } from "@/features/sessions";

/**
 * Pure date helpers for the session picker and month calendar. Everything
 * works on `YYYY-MM-DD` / `YYYY-MM` strings in UTC — session dates are DATE
 * columns, not instants, so local-timezone Date math would shift days near
 * midnight. "Today" and generic day/month arithmetic live in `@/lib/utils`.
 */

/** Stable chronological order: date, then start time, then id as tiebreak. */
export function bySessionOrder(a: Session, b: Session): number {
  const dateCmp = a.session_date.localeCompare(b.session_date);
  if (dateCmp !== 0) {
    return dateCmp;
  }
  const timeCmp = (a.start_time ?? "").localeCompare(b.start_time ?? "");
  if (timeCmp !== 0) {
    return timeCmp;
  }
  return a.id.localeCompare(b.id);
}

/**
 * The default anchor when the route names no session (or names one outside
 * the window): today's session, else the nearest upcoming, else the most
 * recent past one. `sessions` must already be in `bySessionOrder`.
 */
export function resolveAnchor(
  sessions: Session[],
  selectedId: string | undefined,
  today: string,
): Session | null {
  return (
    (selectedId ? sessions.find((session) => session.id === selectedId) : undefined) ??
    sessions.find((session) => session.session_date === today) ??
    sessions.find((session) => session.session_date > today) ??
    sessions.at(-1) ??
    null
  );
}

export function monthOf(iso: string): string {
  return iso.slice(0, 7);
}

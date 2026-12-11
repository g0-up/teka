/**
 * Calendar-date helpers on `YYYY-MM-DD` / `YYYY-MM` strings.
 *
 * Two rules, kept apart on purpose:
 * - The **current** day is read from the user's local calendar. Never derive
 *   "today" from `toISOString()`: that is the UTC day, which in Asia/Ho_Chi_Minh
 *   (UTC+7) is still yesterday between 00:00 and 06:59.
 * - **Arithmetic** on DATE strings runs in UTC. A DATE is a calendar day, not an
 *   instant, so pinning it to UTC midnight keeps the result from shifting with
 *   the browser's timezone.
 */

/** Calendar day of `date` in the browser's timezone, as YYYY-MM-DD. */
export function localIsoDate(date: Date): string {
  const year = date.getFullYear();
  const month = String(date.getMonth() + 1).padStart(2, "0");
  const day = String(date.getDate()).padStart(2, "0");
  return `${year}-${month}-${day}`;
}

/** Today on the user's calendar. Never derive "today" from toISOString(): that is the UTC day. */
export function localTodayIso(now: Date = new Date()): string {
  return localIsoDate(now);
}

/** DATE-string arithmetic, done in UTC so the result never shifts with the timezone. */
export function addDaysIso(iso: string, days: number): string {
  const date = new Date(`${iso}T00:00:00Z`);
  date.setUTCDate(date.getUTCDate() + days);
  return date.toISOString().slice(0, 10);
}

/** "YYYY-MM" moved by `delta` months, crossing years. */
export function shiftMonth(month: string, delta: number): string {
  const [year = 0, monthNumber = 1] = month.split("-").map(Number);
  return new Date(Date.UTC(year, monthNumber - 1 + delta, 1)).toISOString().slice(0, 7);
}

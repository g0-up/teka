/** Two-letter weekday labels, indexed by `Date#getUTCDay` and `class_schedules.weekday` (0 = CN). */
const weekdayShortLabels = ["CN", "T2", "T3", "T4", "T5", "T6", "T7"];

/**
 * A `YYYY-MM-DD` date as `"T4 23/09"`. Read in UTC so the calendar day never
 * shifts with the viewer's timezone; malformed input passes through.
 */
export function formatWeekdayDate(isoDate: string): string {
  const date = new Date(`${isoDate}T00:00:00Z`);
  if (Number.isNaN(date.getTime())) return isoDate;
  const day = String(date.getUTCDate()).padStart(2, "0");
  const month = String(date.getUTCMonth() + 1).padStart(2, "0");
  return `${weekdayShortLabels[date.getUTCDay()]} ${day}/${month}`;
}

/** Distinct weekdays Monday first, e.g. `[5, 3]` → `"T4, T6"`; `""` when none. */
export function formatWeekdayList(weekdays: readonly number[]): string {
  const mondayFirst = (day: number) => (day + 6) % 7;
  return [...new Set(weekdays)]
    .filter((day) => day >= 0 && day <= 6)
    .sort((a, b) => mondayFirst(a) - mondayFirst(b))
    .map((day) => weekdayShortLabels[day])
    .join(", ");
}

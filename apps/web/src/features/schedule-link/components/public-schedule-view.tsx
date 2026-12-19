import { useState } from "react";

import { HvCard } from "@/components/hv";
import { monthBounds } from "@/lib/utils";

import { buildMonthGrid, defaultSelectedDay, timeRange } from "../lib/schedule-calendar";
import type { PublicSchedule } from "../schemas/schedule-link-schemas";
import { ScheduleDayPanel } from "./schedule-day-panel";
import { ScheduleMonthCalendar } from "./schedule-month-calendar";

const WEEKDAYS = ["Chủ nhật", "Thứ 2", "Thứ 3", "Thứ 4", "Thứ 5", "Thứ 6", "Thứ 7"];

const sectionHeading = "font-display text-[length:var(--text-sm)] font-bold text-ink-900";

export interface PublicScheduleViewProps {
  /** The latest answer on hand; while `month` loads it is the previous month's. */
  schedule: PublicSchedule;
  /** The month on screen (YYYY-MM). */
  month: string;
  /** `month` is still loading. */
  loading: boolean;
  /** `month` failed to load for a reason other than a dead link. */
  failed: boolean;
  onMonthChange: (month: string) => void;
  onRetry: () => void;
}

/**
 * The whole public page body: class header, the month calendar, the selected
 * day's sessions and the weekly timetable. One column on a phone; from `lg`
 * the day panel and timetable sit in a side column beside the grid.
 */
export function PublicScheduleView({
  schedule,
  month,
  loading,
  failed,
  onMonthChange,
  onRetry,
}: PublicScheduleViewProps) {
  const [picked, setPicked] = useState<{ month: string; date: string }>();
  const ready = !loading && !failed && schedule.month === month;
  // Until the month arrives its days are unknown, not empty: the grid shows
  // them without sessions inside the class's month bounds.
  const weeks = ready
    ? buildMonthGrid(month, schedule.sessions, schedule.from, schedule.to)
    : buildMonthGrid(
        month,
        [],
        monthBounds(schedule.min_month).from,
        monthBounds(schedule.max_month).to,
      );
  const today = schedule.today;
  const selected = picked?.month === month ? picked.date : defaultSelectedDay(month, today, weeks);
  const selectedSessions = weeks.flat().find((cell) => cell.date === selected)?.sessions ?? [];

  const todayMonth = today.slice(0, 7);
  const canJumpToToday =
    todayMonth !== month && todayMonth >= schedule.min_month && todayMonth <= schedule.max_month;

  return (
    <div className="flex flex-col gap-4">
      <header>
        <p className="text-[length:var(--text-xs)] font-bold text-ink-500">
          {schedule.center_name}
        </p>
        <h1 className="font-display text-[length:var(--text-h1-detail)] font-extrabold text-ink-900">
          {schedule.class_name}
        </h1>
        {schedule.room ? (
          <p className="mt-1 text-[length:var(--text-body-sm)] text-ink-500">
            Phòng {schedule.room}
          </p>
        ) : null}
      </header>

      <div className="flex flex-col gap-4 lg:grid lg:grid-cols-[minmax(0,1fr)_18rem] lg:items-start lg:gap-6">
        <ScheduleMonthCalendar
          month={month}
          minMonth={schedule.min_month}
          maxMonth={schedule.max_month}
          today={today}
          weeks={weeks}
          selected={selected}
          onSelect={(date) => setPicked({ month, date })}
          onMonthChange={onMonthChange}
          onToday={
            canJumpToToday
              ? () => {
                  setPicked({ month: todayMonth, date: today });
                  onMonthChange(todayMonth);
                }
              : undefined
          }
          known={ready}
          loading={loading}
          failed={failed}
          onRetry={onRetry}
        />

        <div className="flex flex-col gap-4 lg:sticky lg:top-4">
          <ScheduleDayPanel
            date={selected}
            today={today}
            sessions={selectedSessions}
            status={ready ? "ready" : failed ? "failed" : "loading"}
          />

          <HvCard as="section" aria-label="Lịch hằng tuần">
            <h2 className={sectionHeading}>Lịch hằng tuần</h2>
            {schedule.timetable.length === 0 ? (
              <p className="mt-2 text-[length:var(--text-xs)] text-ink-500">
                Lớp chưa có lịch học cố định.
              </p>
            ) : (
              <ul className="mt-2 flex flex-col gap-2">
                {schedule.timetable.map((row) => (
                  <li
                    key={`${row.weekday}-${row.start_time}`}
                    className="flex items-center justify-between gap-2 text-[length:var(--text-body-sm)]"
                  >
                    <span className="font-bold text-ink-900">
                      {WEEKDAYS[row.weekday] ?? row.weekday}
                    </span>
                    <span className="text-ink-500">
                      {timeRange(row.start_time, row.duration_min)}
                    </span>
                  </li>
                ))}
              </ul>
            )}
          </HvCard>
        </div>
      </div>
    </div>
  );
}

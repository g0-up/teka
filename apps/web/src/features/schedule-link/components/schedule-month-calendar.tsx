import type { KeyboardEvent } from "react";

import { HvButton, HvCard } from "@/components/hv";
import { cn, formatSessionDate, shiftMonth } from "@/lib/utils";

import {
  cellStates,
  daySummary,
  monthTitle,
  SESSION_STATE_LABELS,
  SESSION_STATES,
  sessionState,
  sessionTime,
  type CalendarCell,
  type SessionState,
} from "../lib/schedule-calendar";

const WEEKDAY_HEADERS = ["T2", "T3", "T4", "T5", "T6", "T7", "CN"];

/** Dot fill per state on a phone; mint, sky and coral match the badges in the day panel. */
const DOT_CLASS: Record<SessionState, string> = {
  planned: "bg-mint-400",
  makeup: "bg-sky-400",
  held: "bg-ink-300",
  cancelled: "bg-coral-400",
};

/** Chip per state on wider screens; every pair keeps AA text contrast. */
const CHIP_CLASS: Record<SessionState, string> = {
  planned: "bg-mint-50 text-mint-600",
  makeup: "bg-sky-50 text-sky-500",
  held: "bg-cream-200 text-ink-500",
  cancelled: "bg-coral-100 text-coral-600 line-through",
};

/** Arrow keys move the selected day by one day or one week. */
const ARROW_STEP: Record<string, number> = {
  ArrowLeft: -1,
  ArrowRight: 1,
  ArrowUp: -7,
  ArrowDown: 7,
};

const navButton =
  "flex size-11 shrink-0 items-center justify-center rounded-full text-[length:var(--text-lg)] font-extrabold text-ink-700 transition-colors hover:bg-cream-100 focus-visible:outline-none focus-visible:ring-4 disabled:cursor-not-allowed disabled:text-ink-300 disabled:hover:bg-transparent";

export interface ScheduleMonthCalendarProps {
  month: string;
  minMonth: string;
  maxMonth: string;
  today: string;
  weeks: CalendarCell[][];
  selected: string;
  onSelect: (date: string) => void;
  onMonthChange: (month: string) => void;
  /** Jumps to today's month and selects today; hidden when already there. */
  onToday?: () => void;
  /** The month's sessions are on hand; until then a day is named by its date only. */
  known: boolean;
  /** The month's sessions are still loading; the grid dims. */
  loading: boolean;
  /** The month failed to load (for a reason other than a dead link). */
  failed: boolean;
  onRetry: () => void;
}

/**
 * The month grid families read the class's calendar from. Hand-built on
 * design-system tokens like the attendance month modal: compact dots on a
 * phone, a time chip per session from `md` up.
 */
export function ScheduleMonthCalendar({
  month,
  minMonth,
  maxMonth,
  today,
  weeks,
  selected,
  onSelect,
  onMonthChange,
  onToday,
  known,
  loading,
  failed,
  onRetry,
}: ScheduleMonthCalendarProps) {
  const empty = known && !weeks.some((week) => week.some((c) => c.inMonth && c.sessions.length));
  const cells = weeks.flat();
  // One tab stop for the whole grid: the selected day, or the first one in
  // reach when the selected day is not a button.
  const tabStop = cells.some((c) => c.date === selected && c.inWindow)
    ? selected
    : cells.find((c) => c.inWindow)?.date;

  function moveSelection(event: KeyboardEvent<HTMLButtonElement>, date: string) {
    const step = ARROW_STEP[event.key];
    if (step === undefined) {
      return;
    }
    event.preventDefault();
    const target = cells[cells.findIndex((c) => c.date === date) + step];
    if (!target?.inWindow) {
      return;
    }
    onSelect(target.date);
    event.currentTarget.parentElement
      ?.querySelector<HTMLElement>(`[data-date="${target.date}"]`)
      ?.focus();
  }

  return (
    <HvCard as="section" aria-label="Lịch tháng" padding="sm" className="md:p-[var(--pad-card)]">
      <div className="flex items-center gap-1">
        <h2
          aria-live="polite"
          className="mr-auto pl-1 font-display text-[length:var(--text-lg)] font-extrabold text-ink-900"
        >
          {monthTitle(month)}
        </h2>
        {onToday ? (
          <HvButton variant="outline" size="xs" onClick={onToday} className="mr-1 min-h-11">
            Hôm nay
          </HvButton>
        ) : null}
        <button
          type="button"
          aria-label="Tháng trước"
          disabled={month <= minMonth}
          onClick={() => onMonthChange(shiftMonth(month, -1))}
          className={navButton}
        >
          ‹
        </button>
        <button
          type="button"
          aria-label="Tháng sau"
          disabled={month >= maxMonth}
          onClick={() => onMonthChange(shiftMonth(month, 1))}
          className={navButton}
        >
          ›
        </button>
      </div>

      {failed ? (
        <p
          role="alert"
          className="mt-2 flex flex-wrap items-center gap-2 rounded-[var(--radius-xs)] bg-coral-100 px-3 py-2 text-[length:var(--text-body-sm)] text-coral-600"
        >
          Không tải được tháng này.
          <button
            type="button"
            onClick={onRetry}
            className="font-extrabold underline underline-offset-2 focus-visible:outline-none focus-visible:ring-4"
          >
            Thử lại
          </button>
        </p>
      ) : null}

      <div
        aria-busy={loading || undefined}
        className={cn("mt-2 transition-opacity", loading && "opacity-60")}
      >
        <div className="grid grid-cols-7 gap-1 text-center" aria-hidden="true">
          {WEEKDAY_HEADERS.map((weekday) => (
            <span
              key={weekday}
              className="py-1 text-[length:var(--text-2xs)] font-extrabold uppercase tracking-[0.4px] text-ink-500 md:pl-2 md:text-left"
            >
              {weekday}
            </span>
          ))}
        </div>
        <div className="grid grid-cols-7 gap-1">
          {cells.map((cell) => (
            <DayCell
              key={cell.date}
              cell={cell}
              today={cell.date === today}
              selected={cell.date === selected}
              tabStop={cell.date === tabStop}
              known={known}
              onSelect={onSelect}
              onArrow={moveSelection}
            />
          ))}
        </div>
      </div>

      {empty ? (
        <p className="mt-3 text-center text-[length:var(--text-body-sm)] text-ink-500">
          Tháng này lớp không có buổi học.
        </p>
      ) : null}

      <ul
        aria-label="Chú thích"
        className="mt-3 flex flex-wrap gap-x-4 gap-y-1 border-t border-line-100 pt-3 text-[length:var(--text-2xs)] font-bold text-ink-500"
      >
        {SESSION_STATES.map((state) => (
          <li key={state} className="flex items-center gap-1.5">
            <span aria-hidden="true" className={cn("size-2 rounded-full", DOT_CLASS[state])} />
            {SESSION_STATE_LABELS[state]}
          </li>
        ))}
      </ul>
    </HvCard>
  );
}

function DayCell({
  cell,
  today,
  selected,
  tabStop,
  known,
  onSelect,
  onArrow,
}: {
  cell: CalendarCell;
  today: boolean;
  selected: boolean;
  tabStop: boolean;
  known: boolean;
  onSelect: (date: string) => void;
  onArrow: (event: KeyboardEvent<HTMLButtonElement>, date: string) => void;
}) {
  const dayNumber = Number(cell.date.slice(8, 10));
  const number = (
    <span
      className={cn(
        "flex size-7 items-center justify-center rounded-full text-[length:var(--text-xs)] font-extrabold md:size-6",
        cell.inMonth ? "text-ink-900" : "text-ink-500",
        today && "bg-mint-400 text-on-brand",
      )}
    >
      {dayNumber}
    </span>
  );

  if (!cell.inWindow) {
    // Past the class's end date: the server sent nothing for these days.
    return (
      <span className="flex h-11 items-center justify-center md:h-auto md:min-h-24 md:items-start md:justify-start md:p-1">
        <span className="flex size-7 items-center justify-center text-[length:var(--text-xs)] font-semibold text-ink-300 md:size-6">
          {dayNumber}
        </span>
      </span>
    );
  }

  return (
    <button
      type="button"
      data-date={cell.date}
      tabIndex={tabStop ? 0 : -1}
      aria-label={known ? daySummary(cell) : formatSessionDate(cell.date)}
      aria-pressed={selected}
      aria-current={today ? "date" : undefined}
      onClick={() => onSelect(cell.date)}
      onKeyDown={(event) => onArrow(event, cell.date)}
      className={cn(
        "flex h-11 min-w-0 flex-col items-center justify-center gap-[2px] rounded-[var(--radius-xs)] transition-colors",
        "md:h-auto md:min-h-24 md:items-stretch md:justify-start md:gap-1 md:p-1",
        "hover:bg-cream-100 focus-visible:outline-none focus-visible:ring-4",
        !cell.inMonth && "bg-cream-50",
        selected && "bg-mint-50 ring-2 ring-inset ring-mint-400 hover:bg-mint-50",
      )}
    >
      {number}
      <span aria-hidden="true" className="flex h-[6px] gap-[3px] md:hidden">
        {cellStates(cell.sessions).map((state) => (
          <span key={state} className={cn("size-[6px] rounded-full", DOT_CLASS[state])} />
        ))}
      </span>
      <span aria-hidden="true" className="hidden min-w-0 flex-col gap-1 md:flex">
        {cell.sessions.map((session, index) => {
          const state = sessionState(session);
          return (
            <span
              key={index}
              className={cn(
                "truncate rounded-[var(--radius-xs)] px-1.5 py-0.5 text-left text-[length:var(--text-2xs)] font-bold",
                CHIP_CLASS[state],
                !cell.inMonth && "opacity-70",
              )}
            >
              {state === "makeup" ? "Bù " : null}
              {/* A tablet cell fits the start time; a desktop cell the whole range. */}
              <span className="lg:hidden">{session.start_time?.slice(0, 5) ?? "--:--"}</span>
              <span className="hidden lg:inline">{sessionTime(session)}</span>
            </span>
          );
        })}
      </span>
    </button>
  );
}

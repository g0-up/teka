import { HvBadge, HvCard } from "@/components/hv";
import { cn, formatSessionDate } from "@/lib/utils";

import { groupByWeek, timeRange } from "../lib/schedule-weeks";
import type { PublicSchedule, PublicSession } from "../schemas/schedule-link-schemas";

const WEEKDAYS = ["Chủ nhật", "Thứ 2", "Thứ 3", "Thứ 4", "Thứ 5", "Thứ 6", "Thứ 7"];

const sectionHeading = "font-display text-[length:var(--text-sm)] font-bold text-ink-900";

/** The whole public page body: class header, weekly timetable, dated sessions. */
export function PublicScheduleView({ schedule }: { schedule: PublicSchedule }) {
  const weeks = groupByWeek(schedule.sessions, schedule.from);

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
                <span className="text-ink-500">{timeRange(row.start_time, row.duration_min)}</span>
              </li>
            ))}
          </ul>
        )}
      </HvCard>

      <section aria-label="Các buổi học" className="flex flex-col gap-3">
        <h2 className={sectionHeading}>Các buổi học</h2>
        {weeks.length === 0 ? (
          <p className="text-[length:var(--text-body-sm)] text-ink-500">
            Chưa có buổi học nào trong thời gian tới.
          </p>
        ) : (
          weeks.map((week) => (
            <HvCard key={week.monday} as="section" aria-label={week.label}>
              <h3 className="text-[length:var(--text-xs)] font-bold text-ink-500">{week.label}</h3>
              <ul className="mt-2 flex flex-col divide-y divide-ink-100">
                {week.sessions.map((session, index) => (
                  <SessionRow key={`${session.date}-${index}`} session={session} />
                ))}
              </ul>
            </HvCard>
          ))
        )}
      </section>
    </div>
  );
}

function SessionRow({ session }: { session: PublicSession }) {
  const cancelled = session.status === "cancelled";
  return (
    <li className="flex items-center justify-between gap-2 py-2 text-[length:var(--text-body-sm)]">
      <div className="min-w-0">
        <p className={cn("font-bold text-ink-900", cancelled && "text-ink-500 line-through")}>
          {formatSessionDate(session.date)}
        </p>
        <p className={cn("text-ink-500", cancelled && "line-through")}>
          {session.start_time ? timeRange(session.start_time, session.duration_min) : "Chưa có giờ"}
        </p>
      </div>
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

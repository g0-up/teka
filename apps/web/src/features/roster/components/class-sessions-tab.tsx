import { useQuery } from "@tanstack/react-query";
import { useState } from "react";
import { Link } from "react-router";

import {
  HvBadge,
  HvButton,
  HvCard,
  HvNotice,
  HvStateBlock,
  hvTableClasses,
  HvTableScroll,
  type HvBadgeVariant,
} from "@/components/hv";
import { useCenterContext } from "@/features/center";
import {
  CancelSessionDialog,
  listClassSessions,
  sessionsKeys,
  type Session,
} from "@/features/sessions";
import {
  MAX_CYCLE_SESSIONS_WINDOW_DAYS,
  formatWeekdayDate,
  useCycleSessions,
  type CycleSession,
} from "@/features/tuition";
import { addDaysIso, cn } from "@/lib/utils";

import { useClassProgram, useClassProgramLessons } from "../hooks/use-class-program";
import { canWriteClass } from "../lib/class-permissions";
import { isScheduledSession, OPEN_ENDED_HORIZON_DAYS } from "../lib/class-sessions";
import { formatFullDate, formatWeekday } from "../lib/roster-format";
import type { Class } from "../schemas/roster-schemas";

const headCell = hvTableClasses.headCell({ sticky: true });
const bodyCell = hvTableClasses.cell();

const statusLabel: Record<Session["status"], string> = {
  planned: "Sắp diễn ra",
  held: "Đã diễn ra",
  cancelled: "Đã huỷ",
};

const statusVariant: Record<Session["status"], HvBadgeVariant> = {
  planned: "info",
  held: "success",
  cancelled: "danger",
};

interface ClassSessionsTabProps {
  klass: Class;
  today: string;
}

/** A row of the table: a created session, or a date the calendar projects with none yet. */
type SessionRow =
  | { kind: "session"; date: string; session: Session }
  | { kind: "projected"; date: string; entry: CycleSession };

/** Last projected session of each cycle in the window: the cycle's end as the calendar stands. */
function projectedEnds(entries: readonly CycleSession[]): Map<number, string> {
  const ends = new Map<number, string>();
  for (const entry of entries) {
    if (
      entry.cycle_no !== null &&
      entry.position !== null &&
      entry.position === entry.session_count
    ) {
      ends.set(entry.cycle_no, entry.date);
    }
  }
  return ends;
}

function CycleCell({
  entry,
  ends,
}: {
  entry: CycleSession | undefined;
  ends: ReadonlyMap<number, string>;
}) {
  if (!entry) return <span className="text-ink-500">—</span>;
  const makeup = entry.off_schedule ? (
    <HvBadge variant="warning" size="sm" className="ml-2">
      Buổi bù
    </HvBadge>
  ) : null;
  if (entry.cycle_no === null) {
    return makeup ?? <span className="text-ink-500">Ngoài đợt</span>;
  }
  if (entry.status === "cancelled") {
    const end = ends.get(entry.cycle_no);
    return (
      <span className="flex flex-col">
        <span className="text-ink-700">không tính vào Đợt {entry.cycle_no}</span>
        {end ? (
          <span className="text-[length:var(--text-xs)] text-ink-500">
            Đợt {entry.cycle_no} dự kiến kết thúc {formatWeekdayDate(end)}
          </span>
        ) : null}
      </span>
    );
  }
  return (
    <span className="whitespace-nowrap text-ink-900">
      Đợt {entry.cycle_no} · buổi {entry.position}/{entry.session_count}
      {makeup}
    </span>
  );
}

/**
 * Every session of the class, oldest first, with its source (timetable or
 * manual) and, when a program is applied, the template lesson it lines up
 * with: the n-th session that is not cancelled gets the n-th lesson.
 * Read-only on purpose: browsing a class must never materialise sessions,
 * which the pending-attendance and period-close flows would then pick up.
 * Generation stays with the classbook and the calendar.
 */
export function ClassSessionsTab({ klass, today }: ClassSessionsTabProps) {
  const { isOwner } = useCenterContext();
  const canCancel = canWriteClass(isOwner, klass);
  const [cancelDate, setCancelDate] = useState<string | null>(null);
  const program = useClassProgram(klass.id);
  const lessons = useClassProgramLessons(klass.id, Boolean(program.data));
  const window = {
    from: klass.start_date,
    to: klass.end_date ?? addDaysIso(today, OPEN_ENDED_HORIZON_DAYS),
    readonly: true,
  };
  const result = useQuery({
    queryKey: sessionsKeys.list(klass.id, window),
    queryFn: () => listClassSessions(klass.id, window),
  });
  // A cycle class places every date in its cycle; the endpoint answers at
  // most a 400-day window, so a longer class shows its latest stretch.
  const cycleClass = klass.tuition.model === "cycle";
  const cycleFrom = addDaysIso(window.to, -(MAX_CYCLE_SESSIONS_WINDOW_DAYS - 1));
  const cycleSessions = useCycleSessions(
    klass.id,
    cycleClass ? { from: cycleFrom > window.from ? cycleFrom : window.from, to: window.to } : null,
  );
  const cycleEntries = cycleClass ? (cycleSessions.data ?? []) : [];
  const cycleByDate = new Map(cycleEntries.map((entry) => [entry.date, entry] as const));
  const ends = projectedEnds(cycleEntries);
  const isPending = result.isPending;
  const isError = result.isError;
  const sessions = [...(result.data ?? [])].sort(
    (a, b) =>
      a.session_date.localeCompare(b.session_date) ||
      (a.start_time ?? "").localeCompare(b.start_time ?? ""),
  );
  const sessionDates = new Set(sessions.map((session) => session.session_date));
  const rows: SessionRow[] = [
    ...sessions.map((session) => ({
      kind: "session" as const,
      date: session.session_date,
      session,
    })),
    ...cycleEntries
      .filter((entry) => entry.session_id === null && !sessionDates.has(entry.date))
      .map((entry) => ({ kind: "projected" as const, date: entry.date, entry })),
  ].sort((a, b) => a.date.localeCompare(b.date));
  const orderedLessons = [...(lessons.data ?? [])].sort((a, b) => a.position - b.position);
  const lessonTitleBySession = new Map<string, string>();
  let countable = 0;
  for (const session of sessions) {
    if (session.status === "cancelled") continue;
    const lesson = orderedLessons[countable];
    if (lesson) lessonTitleBySession.set(session.id, lesson.title);
    countable += 1;
  }
  // The tab never generates sessions (see the class doc above), so an
  // open-ended or still-running class almost always shows fewer created
  // sessions than the template holds — that gap will close as more weeks get
  // scheduled and isn't a real mismatch worth a warning. It only becomes
  // meaningful once there is no more room for it to self-resolve: the class
  // already produced more countable sessions than the template has lessons,
  // or its schedule has already ended so no further session will land.
  const classEnded = klass.end_date !== null && klass.end_date <= today;
  const mismatch =
    program.data &&
    lessons.data &&
    countable !== orderedLessons.length &&
    (countable > orderedLessons.length || classEnded)
      ? { sessions: countable, lessons: orderedLessons.length }
      : null;

  return (
    <div className="flex flex-col gap-3">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h2 className="font-display text-[length:var(--text-sm)] font-bold text-ink-900">
          Buổi học ({rows.length})
        </h2>
        <div className="flex flex-wrap items-center gap-3">
          <Link
            to={`/classbook?class_id=${klass.id}`}
            className="font-display text-[length:var(--text-xs)] font-bold text-mint-600 hover:underline"
          >
            Sổ đầu bài
          </Link>
          <Link
            to={`/sessions?class_id=${klass.id}`}
            className="font-display text-[length:var(--text-xs)] font-bold text-mint-600 hover:underline"
          >
            Điểm danh
          </Link>
        </div>
      </div>

      {mismatch ? (
        <HvNotice tone="warning">
          Lớp có {mismatch.sessions} buổi đã lên lịch (tính trên các buổi đã tạo, không tính buổi
          huỷ) nhưng chương trình mẫu có {mismatch.lessons} buổi. Danh sách buổi không tự sinh hay
          xoá theo chương trình.
        </HvNotice>
      ) : null}

      {cycleClass && cycleSessions.isError ? (
        <HvNotice tone="warning">
          Không tải được vị trí buổi theo đợt.{" "}
          <button
            type="button"
            className="font-bold text-mint-600 hover:underline"
            onClick={() => void cycleSessions.refetch()}
          >
            Thử lại
          </button>
        </HvNotice>
      ) : null}

      {isPending ? (
        <HvStateBlock state="loading" title="Đang tải buổi học" />
      ) : isError ? (
        <HvStateBlock
          state="error"
          title="Không tải được buổi học"
          description="Kiểm tra kết nối rồi thử lại."
          onRetry={() => void result.refetch()}
        />
      ) : rows.length === 0 ? (
        <HvStateBlock
          state="empty"
          title="Chưa có buổi học. Áp dụng chương trình mẫu để sinh danh sách buổi theo lịch hàng tuần."
        />
      ) : (
        <HvCard variant="flat" padding="none">
          <HvTableScroll aria-label="Bảng buổi học của lớp">
            <table className="w-full min-w-[640px] border-collapse text-left text-[length:var(--text-body-sm)]">
              <thead>
                <tr>
                  <th className={headCell}>Ngày</th>
                  <th className={headCell}>Giờ</th>
                  <th className={headCell}>Trạng thái</th>
                  {cycleClass ? <th className={headCell}>Đợt</th> : null}
                  <th className={headCell}>Học viên</th>
                  <th className={headCell}>Buổi mẫu</th>
                  <th className={headCell}>Nguồn</th>
                  {cycleClass && canCancel ? (
                    <th className={headCell}>
                      <span className="sr-only">Thao tác</span>
                    </th>
                  ) : null}
                </tr>
              </thead>
              <tbody>
                {rows.map((row) => {
                  const weekday = new Date(`${row.date}T00:00:00Z`).getUTCDay();
                  const dateCell = (
                    <td className={cn(bodyCell, "font-extrabold text-ink-900")}>
                      {formatWeekday(weekday)} · {formatFullDate(row.date)}
                    </td>
                  );
                  const cycleCell = cycleClass ? (
                    <td className={cn(bodyCell, "text-[length:var(--text-xs)]")}>
                      <CycleCell entry={cycleByDate.get(row.date)} ends={ends} />
                    </td>
                  ) : null;
                  if (row.kind === "projected") {
                    const cancellable =
                      canCancel && row.entry.status !== "cancelled" && row.date >= today;
                    return (
                      <tr key={`projected-${row.date}`}>
                        {dateCell}
                        <td className={cn(bodyCell, "text-ink-500")}>—</td>
                        <td className={bodyCell}>
                          <HvBadge variant="neutral" size="sm" dot>
                            Dự kiến
                          </HvBadge>
                        </td>
                        {cycleCell}
                        <td className={cn(bodyCell, "text-ink-500")}>—</td>
                        <td className={cn(bodyCell, "text-ink-500")}>—</td>
                        <td className={cn(bodyCell, "text-ink-500")}>
                          {row.entry.off_schedule ? "Thêm tay" : "Lịch tuần"}
                        </td>
                        {canCancel ? (
                          <td className={cn(bodyCell, "text-right")}>
                            {cancellable ? (
                              <HvButton
                                type="button"
                                size="xs"
                                variant="danger-outline"
                                aria-label={`Huỷ buổi ${formatFullDate(row.date)}`}
                                onClick={() => setCancelDate(row.date)}
                              >
                                Huỷ buổi
                              </HvButton>
                            ) : null}
                          </td>
                        ) : null}
                      </tr>
                    );
                  }
                  const { session } = row;
                  return (
                    <tr key={session.id}>
                      {dateCell}
                      <td className={cn(bodyCell, "text-ink-500")}>{session.start_time ?? "—"}</td>
                      <td className={bodyCell}>
                        <HvBadge variant={statusVariant[session.status]} size="sm" dot>
                          {statusLabel[session.status]}
                        </HvBadge>
                        {session.cancel_reason ? (
                          <span className="ml-2 text-[length:var(--text-xs)] text-ink-500">
                            {session.cancel_reason}
                          </span>
                        ) : null}
                      </td>
                      {cycleCell}
                      <td className={cn(bodyCell, "text-ink-500")}>{session.student_count}</td>
                      <td className={cn(bodyCell, "text-ink-700")}>
                        {lessonTitleBySession.get(session.id) ?? "—"}
                      </td>
                      <td className={cn(bodyCell, "text-ink-500")}>
                        {isScheduledSession(session, klass.schedules) ? "Lịch tuần" : "Thêm tay"}
                      </td>
                      {cycleClass && canCancel ? <td className={bodyCell} /> : null}
                    </tr>
                  );
                })}
              </tbody>
            </table>
          </HvTableScroll>
        </HvCard>
      )}

      {cycleClass && canCancel ? (
        <CancelSessionDialog
          open={cancelDate !== null}
          onOpenChange={(open) => {
            if (!open) setCancelDate(null);
          }}
          target={{ kind: "date", classId: klass.id, date: cancelDate ?? today }}
          description={
            cancelDate
              ? `Huỷ buổi ${formatWeekdayDate(cancelDate)} của ${klass.name}. Buổi huỷ không tính vào đợt; đợt lùi thêm một buổi trên lịch.`
              : undefined
          }
        />
      ) : null}
    </div>
  );
}

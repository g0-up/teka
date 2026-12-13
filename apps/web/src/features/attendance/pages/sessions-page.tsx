import { useState } from "react";
import { Outlet, useLocation, useMatches, useNavigate, useSearchParams } from "react-router";

import { HvButton, HvCard, HvPageHeader, HvStateBlock } from "@/components/hv";
import { useSessionsList, type Session } from "@/features/sessions";
import { DEFAULT_PAGE_SIZE } from "@/lib/hooks/use-page-params";
import { addDaysIso, cn, localTodayIso } from "@/lib/utils";
import {
  ClassFilterBar,
  ClassPickerSelect,
  useClass,
  useClassesList,
  useClassPickerFilters,
} from "@/features/roster";

import { MonthCalendarModal } from "../components/month-calendar-modal";
import { SessionListItem } from "../components/session-list-item";
import { SessionTrioPicker } from "../components/session-trio-picker";
import { bySessionOrder, monthOf, resolveAnchor } from "../lib/session-dates";

/**
 * Half-width of the session window queried around the anchor. Wide enough
 * that even a once-a-week class keeps a prev and next session in range.
 */
const WINDOW_RADIUS_DAYS = 45;

/**
 * Finds the `:id` param of the `sessions/:id/attendance` child route from an
 * ancestor. `useParams()` only sees the current route's own params, not a
 * descendant's — `useMatches()` walks every matched route in the tree, so
 * this is the only way `SessionsPage` can tell whether a panel is open.
 */
function useSelectedSessionId(): string | undefined {
  const matches = useMatches();
  for (const match of matches) {
    const params = match.params as Record<string, string | undefined>;
    if (params.id) {
      return params.id;
    }
  }
  return undefined;
}

/**
 * `/sessions` — grouped session list plus the attendance panel. One route
 * tree serves two layouts: side-by-side at `lg+` (list always visible, panel
 * rendered through `<Outlet/>`) and a standalone panel under `lg` (list
 * hidden while a session is open), per the Responsive Strategy.
 */
export function SessionsPage() {
  const selectedId = useSelectedSessionId();
  const navigate = useNavigate();
  const location = useLocation();
  // `null` means "no explicit choice yet" — falls back to the first active
  // class below, without needing an effect to seed it once classes load.
  const [explicitClassId, setExplicitClassId] = useState<string | null>(null);
  // The query window is centered here, not on the anchor: recentering happens
  // only in navigation handlers (arrow/calendar taps at a window edge), never
  // during render, so a widening window can't feed back into itself.
  const [windowCenter, setWindowCenter] = useState(localTodayIso);
  const [calendarOpen, setCalendarOpen] = useState(false);

  // The first page of active classes: the default class and the empty state.
  // The filters only narrow which classes the picker offers, never which one
  // is selected. Unfiltered, the picker's own query shares this key.
  const classesQuery = useClassesList({ status: "active", per_page: DEFAULT_PAGE_SIZE });
  const classes = classesQuery.data?.items ?? [];
  const filters = useClassPickerFilters();
  // Read-only deep link from the dashboard's class cards (`?class_id=`). The
  // detail read applies the list's scope, so a class this account cannot
  // read (404), a stale link, or an archived class falls back to the default
  // and the sessions query never fires against it.
  const [searchParams] = useSearchParams();
  const urlClassId = explicitClassId ? null : searchParams.get("class_id");
  const linkedQuery = useClass(urlClassId ?? undefined);
  const linkedClassId =
    urlClassId && linkedQuery.data?.id === urlClassId && linkedQuery.data.status === "active"
      ? urlClassId
      : null;
  const linkPending = Boolean(urlClassId) && linkedQuery.isPending;
  const selectedClassId =
    explicitClassId ?? linkedClassId ?? (linkPending ? null : (classes[0]?.id ?? null));

  const sessionsQuery = useSessionsList(selectedClassId ?? undefined, {
    from: addDaysIso(windowCenter, -WINDOW_RADIUS_DAYS),
    to: addDaysIso(windowCenter, WINDOW_RADIUS_DAYS),
  });
  const sessions = sessionsQuery.data;
  const allSessions = sessions ?? [];
  const todayStr = localTodayIso();

  const unconfirmedPast = allSessions
    .filter(
      (session) =>
        session.status !== "cancelled" &&
        !session.attendance_confirmed_at &&
        session.session_date < todayStr,
    )
    .sort((a, b) => (a.session_date < b.session_date ? -1 : 1));

  const sorted = [...allSessions].sort(bySessionOrder);
  const anchor = resolveAnchor(sorted, selectedId, todayStr);
  const anchorIndex = anchor ? sorted.findIndex((session) => session.id === anchor.id) : -1;
  const prev = anchorIndex > 0 ? sorted[anchorIndex - 1]! : null;
  const next =
    anchorIndex >= 0 && anchorIndex < sorted.length - 1 ? sorted[anchorIndex + 1]! : null;

  const goToSession = (session: Session) => {
    // Landing on the window's edge session means its own neighbor may lie
    // outside the current query — recenter so the next render can see it.
    if (session.id === sorted[0]?.id || session.id === sorted.at(-1)?.id) {
      setWindowCenter(session.session_date);
    }
    void navigate({ pathname: `/sessions/${session.id}/attendance`, search: location.search });
  };

  const hasSelection = Boolean(selectedId);

  return (
    <div className="flex flex-col gap-4">
      {/* Prototype places the header and the class picker above the
          list/panel row at full page width, so the filters get the whole
          line instead of wrapping inside the 360px list column. Under lg
          the open panel takes over the screen, so this block hides with
          the list. */}
      <div className={cn("flex-col gap-4", hasSelection ? "hidden lg:flex" : "flex")}>
        <HvPageHeader
          title="Điểm danh"
          description="Mặc định cả lớp đúng giờ — chỉ chạm vào bạn muộn hoặc vắng, rồi xác nhận."
        />

        {classesQuery.isPending ? (
          <HvStateBlock state="loading" title="Đang tải danh sách lớp…" />
        ) : classesQuery.isError ? (
          <HvStateBlock
            state="error"
            title="Không tải được danh sách lớp"
            description="Kiểm tra kết nối rồi thử lại."
            onRetry={() => void classesQuery.refetch()}
          />
        ) : classes.length === 0 ? (
          <HvStateBlock
            state="empty"
            title="Chưa có lớp nào đang hoạt động. Tạo một lớp trước khi điểm danh."
          />
        ) : (
          // Same filter card as /classes, with the class picker in place of
          // its status chips. A class the filters hide stays selected (its
          // sessions keep showing) and the picker keeps its name.
          <HvCard className="flex flex-col gap-3 px-[18px] py-3.5">
            <ClassFilterBar
              q={filters.q}
              weekday={filters.weekday}
              shift={filters.shift}
              onChange={filters.set}
            />
            <ClassPickerSelect
              params={{ status: "active", ...filters.params }}
              selectedId={selectedClassId}
              onSelect={setExplicitClassId}
              emptyLabel="Không có lớp nào khớp bộ lọc."
            />
          </HvCard>
        )}
      </div>

      <div className="flex flex-col gap-4 lg:flex-row lg:items-start">
        <div
          className={cn(
            "flex flex-col gap-4",
            hasSelection
              ? "hidden lg:flex lg:w-[360px] lg:shrink-0"
              : "flex lg:w-[360px] lg:shrink-0",
          )}
        >
          {!selectedClassId ? null : sessionsQuery.isPending ? (
            <HvStateBlock state="loading" title="Đang tải buổi học…" />
          ) : sessionsQuery.isError ? (
            <HvStateBlock
              state="error"
              title="Không tải được buổi học"
              description="Kiểm tra kết nối rồi thử lại."
              onRetry={() => void sessionsQuery.refetch()}
            />
          ) : allSessions.length === 0 ? (
            <HvStateBlock state="empty" title="Không có buổi học nào quanh thời điểm này." />
          ) : null}

          {allSessions.length > 0 ? (
            <HvCard padding="sm" className="flex flex-col gap-3">
              <SessionTrioPicker
                prev={prev}
                anchor={anchor}
                next={next}
                today={todayStr}
                onNavigate={goToSession}
              />
              <HvButton
                variant="ghost"
                size="sm"
                onClick={() => setCalendarOpen(true)}
                className="self-start"
              >
                Mở lịch tháng
              </HvButton>
            </HvCard>
          ) : null}

          {/* Quick entry into overdue sessions, kept from the previous list
            layout — the trio only ever shows three cards at a time. */}
          {unconfirmedPast.length > 0 ? (
            <HvCard padding="sm" className="flex flex-col gap-1">
              <h2 className="px-2 py-1 text-[length:var(--text-2xs)] font-extrabold uppercase tracking-[0.4px] text-coral-600">
                Cần điểm danh
              </h2>
              <div className="flex flex-col gap-[6px]">
                {unconfirmedPast.map((session) => (
                  <SessionListItem
                    key={session.id}
                    session={session}
                    unconfirmedPast
                    selected={session.id === selectedId}
                  />
                ))}
              </div>
            </HvCard>
          ) : null}
        </div>

        <div
          className={cn(
            "flex-1",
            hasSelection
              ? "flex flex-col"
              : "hidden lg:flex lg:min-h-[240px] lg:items-center lg:justify-center",
          )}
        >
          {hasSelection ? (
            <Outlet />
          ) : (
            <p className="text-[length:var(--text-xs)] text-ink-500">
              Chọn một buổi học để điểm danh.
            </p>
          )}
        </div>
      </div>

      {/* Mounted only while open so each opening starts fresh on the anchor's
          month instead of wherever the last browse ended. */}
      {calendarOpen && selectedClassId ? (
        <MonthCalendarModal
          open
          onOpenChange={setCalendarOpen}
          classId={selectedClassId}
          initialMonth={monthOf(anchor?.session_date ?? windowCenter)}
          today={todayStr}
          onPickSession={(session) => {
            setCalendarOpen(false);
            setWindowCenter(session.session_date);
            void navigate({
              pathname: `/sessions/${session.id}/attendance`,
              search: location.search,
            });
          }}
        />
      ) : null}
    </div>
  );
}

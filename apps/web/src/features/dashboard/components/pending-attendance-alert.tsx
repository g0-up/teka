import { useMemo, useState } from "react";
import { Link } from "react-router";

import { HvButton, hvButtonVariants, HvStateBlock } from "@/components/hv";
import { useCenterContext } from "@/features/center";
import { canWriteClass, useClassesList } from "@/features/roster";
import { CancelSessionDialog } from "@/features/sessions";
import { cn, formatSessionDate } from "@/lib/utils";

import { usePendingSessions } from "../hooks/use-dashboard";
import type { PendingSession } from "../schemas/dashboard-schemas";

/**
 * `HvButton` renders a `<button>`, which can't wrap this banner's navigation
 * without invalid nested-interactive markup, so the link takes the button's
 * classes from `hvButtonVariants` instead.
 */
const dangerLinkButtonClassName = cn(
  hvButtonVariants({ variant: "danger", size: "sm" }),
  "shrink-0",
);

/**
 * The prototype `home` screen's warning banner (PRD R2 AC 3): sessions
 * already held but not yet attended must surface above the fold, as one
 * merged banner whose single action opens the first listed pending session
 * (the server returns newest first). Renders nothing while loading or when
 * caught up — the prototype shows the banner only when there is something
 * to fix.
 *
 * A pending session of a cycle class may simply not have happened: the
 * cycle counts only sessions held, so those rows offer "Lớp không học buổi
 * này" to whoever may cancel a session of the class (owner or its giáo
 * viên). The class list is the dashboard's own active-classes read.
 */
export function PendingAttendanceAlert({ className }: { className?: string }) {
  const { data: response, isPending, isError, refetch } = usePendingSessions();
  const { isOwner } = useCenterContext();
  const { data: classesPage } = useClassesList({ status: "active", per_page: 100 });
  const [cancelling, setCancelling] = useState<PendingSession | null>(null);
  const cancellableClassIds = useMemo(
    () =>
      new Set(
        (classesPage?.items ?? [])
          .filter((cls) => cls.tuition.model === "cycle" && canWriteClass(isOwner, cls))
          .map((cls) => cls.id),
      ),
    [classesPage, isOwner],
  );

  if (isPending) {
    return null;
  }

  // The teacher must be able to tell "check failed" apart from "all caught
  // up" — silently rendering nothing here would look identical to the
  // caught-up state and hide that the safety check never ran (PRD R2 AC 3).
  if (isError) {
    return (
      <HvStateBlock
        state="error"
        compact
        title="Không tải được danh sách buổi cần điểm danh"
        className={className}
        onRetry={() => void refetch()}
      />
    );
  }

  const { total, items } = response;
  const first = items[0];

  if (total === 0 || !first) {
    return null;
  }

  // The headline counts everything (`total` is unbounded); the detail line
  // stays one readable sentence — a teacher weeks behind must still see the
  // stats below the fold, not a wall of session labels.
  const listed = items.slice(0, 3);
  const extraCount = total - listed.length;
  const sessionList =
    listed
      .map((session) => `${session.class_name} — ${formatSessionDate(session.session_date)}`)
      .join(" · ") + (extraCount > 0 ? ` … và ${extraCount} buổi khác` : "");
  const cycleSessions = items.filter((session) => cancellableClassIds.has(session.class_id));

  return (
    <div
      className={cn(
        "flex flex-wrap items-center gap-[14px] rounded-[var(--radius-lg)] bg-coral-100 px-5 py-4",
        className,
      )}
    >
      <span
        aria-hidden
        className="flex size-10 shrink-0 items-center justify-center rounded-full bg-coral-400 font-display text-[length:var(--text-lg)] font-black text-on-brand"
      >
        !
      </span>
      <div className="min-w-[220px] flex-1">
        <p className="text-[length:var(--text-sm)] font-extrabold text-coral-600">
          Có {total} buổi đã dạy nhưng chưa điểm danh
        </p>
        <p className="text-[length:var(--text-body-sm)] text-ink-700">
          {sessionList}. Chưa điểm danh là chưa tính được tiền.
        </p>
      </div>
      <Link to={`/sessions/${first.session_id}/attendance`} className={dangerLinkButtonClassName}>
        Điểm danh ngay
      </Link>
      {cycleSessions.length > 0 ? (
        <ul
          aria-label="Buổi chưa điểm danh của lớp thu theo đợt"
          className="flex basis-full flex-col gap-2 border-t border-coral-200 pt-3"
        >
          {cycleSessions.map((session) => {
            const label = `${session.class_name} — ${formatSessionDate(session.session_date)}`;
            return (
              <li
                key={session.session_id}
                className="flex flex-wrap items-center justify-between gap-2 text-[length:var(--text-body-sm)] text-ink-700"
              >
                <span>{label}</span>
                <HvButton
                  type="button"
                  variant="outline"
                  size="sm"
                  aria-label={`Lớp không học buổi này: ${label}`}
                  onClick={() => setCancelling(session)}
                >
                  Lớp không học buổi này
                </HvButton>
              </li>
            );
          })}
        </ul>
      ) : null}
      {cancelling ? (
        <CancelSessionDialog
          open
          onOpenChange={(open) => {
            if (!open) setCancelling(null);
          }}
          target={{ kind: "session", sessionId: cancelling.session_id }}
          description={`${cancelling.class_name} — ${formatSessionDate(cancelling.session_date)}. Đợt học phí của lớp không tính buổi này và lùi thêm một buổi.`}
        />
      ) : null}
    </div>
  );
}

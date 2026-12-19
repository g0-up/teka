import { useEffect } from "react";
import { useParams } from "react-router";

import { HvCard, HvStateBlock } from "@/components/hv";
import { ApiError } from "@/lib/api/errors";
import { useNoIndex } from "@/lib/hooks/use-no-index";

import { PublicScheduleView } from "../components/public-schedule-view";
import { usePublicSchedule } from "../hooks/use-public-schedule";

/**
 * The link is the only credential, so this page keeps it from travelling in a
 * Referer header to anything the reader navigates to next.
 */
function useNoReferrer(): void {
  useEffect(() => {
    const meta = document.createElement("meta");
    meta.name = "referrer";
    meta.content = "no-referrer";
    document.head.appendChild(meta);
    return () => {
      document.head.removeChild(meta);
    };
  }, []);
}

/**
 * Route element for `/lich/:token` — a class's schedule for families, with no
 * session. It mounts outside the auth layout (which sends a signed-in user to
 * the dashboard), so a center owner can open their own link to check it.
 * Every failure shows the same neutral message: the API does not say why a
 * link is dead, and neither does this page.
 */
export function PublicSchedulePage() {
  const { token } = useParams<{ token: string }>();
  useNoIndex();
  useNoReferrer();
  const { data, isPending, isError, error } = usePublicSchedule(token);
  // The link died while the page was open (replaced, turned off, expired):
  // the schedule already on screen must go, not linger as if still shared.
  const dead = error instanceof ApiError && error.status === 404;

  return (
    <main id="main-content" className="min-h-svh bg-cream-100 p-4">
      <div className="mx-auto w-full max-w-md">
        {/* Data wins over a background refetch that failed for any other
            reason: a parent on a flaky connection keeps what they loaded. */}
        {data && !dead ? (
          <PublicScheduleView schedule={data} />
        ) : !token || isError ? (
          <HvCard className="py-10 text-center">
            <h1 className="font-display text-[length:var(--text-md)] font-bold text-ink-900">
              Link không còn hiệu lực.
            </h1>
            <p className="mt-2 text-[length:var(--text-sm)] text-ink-500">
              Vui lòng liên hệ trung tâm.
            </p>
          </HvCard>
        ) : isPending ? (
          <HvStateBlock state="loading" title="Đang tải lịch học…" />
        ) : null}
      </div>
    </main>
  );
}

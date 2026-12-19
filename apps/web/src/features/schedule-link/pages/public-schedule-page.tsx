import { useEffect, useState } from "react";
import { useParams } from "react-router";

import { HvCard, HvStateBlock } from "@/components/hv";
import { ApiError } from "@/lib/api/errors";
import { useNoIndex } from "@/lib/hooks/use-no-index";

import { PublicScheduleView } from "../components/public-schedule-view";
import { usePublicSchedule } from "../hooks/use-public-schedule";
import type { PublicSchedule } from "../schemas/schedule-link-schemas";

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
  // Undefined until the reader pages: the server then picks the current month.
  const [month, setMonth] = useState<string>();
  const { data, isPending, isPlaceholderData, isFetching, isError, error, refetch } =
    usePublicSchedule(token, month);
  // The last answer that belonged to its own month. A month that fails to
  // load drops TanStack's placeholder, and the header must not go with it.
  const [lastGood, setLastGood] = useState<PublicSchedule>();
  if (data && !isPlaceholderData && data !== lastGood) {
    setLastGood(data);
  }
  const schedule = data ?? lastGood;
  // The link died while the page was open (replaced, turned off, expired):
  // the schedule already on screen must go, not linger as if still shared.
  const dead = error instanceof ApiError && error.status === 404;
  // The server may clamp a month, so a settled answer names the month shown.
  const shownMonth = data && !isPlaceholderData ? data.month : (month ?? schedule?.month);
  // A month that failed stays in TanStack's error status while it is
  // retried, so the retry shows as loading only through isFetching.
  const monthFailed = isError && !data;
  const retrying = monthFailed && isFetching;

  return (
    <main id="main-content" className="min-h-svh bg-cream-100 p-4 lg:px-8 lg:py-6">
      <div className="mx-auto w-full max-w-md md:max-w-3xl lg:max-w-6xl">
        {/* Data wins over a background refetch that failed for any other
            reason: a parent on a flaky connection keeps what they loaded. */}
        {schedule && shownMonth && token && !dead ? (
          <PublicScheduleView
            schedule={schedule}
            month={shownMonth}
            loading={isPlaceholderData || (isPending && !isError) || retrying}
            failed={monthFailed && !retrying}
            onMonthChange={setMonth}
            onRetry={() => void refetch()}
          />
        ) : !token || isError ? (
          <HvCard className="mx-auto max-w-md py-10 text-center">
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

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, renderHook, waitFor } from "@testing-library/react";
import type { ReactNode } from "react";
import { afterEach, beforeEach, describe, expect, it } from "vitest";

import { useAuthStore } from "@/features/auth";
import { dashboardKeys } from "@/features/dashboard";
import { reportsKeys } from "@/features/reports";
import { sessionsKeys } from "@/features/sessions";
import { server } from "@/test/msw/server";
import { signInAs, testPrimaryTeacher } from "@/test/utils";

import { billingKeys, useClosePeriod } from "../hooks/use-billing";
import { billingHandlers, fixturePeriodOpen, resetBillingStore } from "./billing-handlers";

beforeEach(() => {
  resetBillingStore();
  server.use(...billingHandlers);
  signInAs(testPrimaryTeacher);
});

afterEach(() => {
  useAuthStore.getState().clearSession();
});

/**
 * Closing a period flips its status everywhere it is shown: the attendance
 * sheet's period lookup, the reports period list, and the dashboard's period
 * preview all carry it. Their keys come from the owning features' own
 * factories, so a change to any of those key shapes breaks this test instead
 * of leaving a screen showing the period as still open.
 */
describe("useClosePeriod", () => {
  const staleKeys = [
    billingKeys.review(fixturePeriodOpen.id),
    billingKeys.currentPeriod(),
    sessionsKeys.periodForDate(fixturePeriodOpen.period_start),
    reportsKeys.periods(),
    dashboardKeys.periodPreview(fixturePeriodOpen.id),
    ["collections", "list"],
    ["notifications", "list"],
  ];
  const freshKeys = [
    sessionsKeys.detail("any-session"),
    sessionsKeys.lists(),
    dashboardKeys.pendingSessions(),
  ];

  it("marks every query showing the period's status stale", async () => {
    const queryClient = new QueryClient({
      defaultOptions: {
        queries: { retry: false, staleTime: 30_000 },
        mutations: { retry: false },
      },
    });
    for (const key of [...staleKeys, ...freshKeys]) queryClient.setQueryData(key, {});
    const wrapper = ({ children }: { children: ReactNode }) => (
      <QueryClientProvider client={queryClient}>{children}</QueryClientProvider>
    );

    const { result } = renderHook(() => useClosePeriod(fixturePeriodOpen.id), { wrapper });
    act(() => {
      result.current.mutate();
    });

    await waitFor(() => expect(result.current.isSuccess).toBe(true));
    for (const key of staleKeys) {
      expect(queryClient.getQueryState(key)?.isInvalidated, JSON.stringify(key)).toBe(true);
    }
    for (const key of freshKeys) {
      expect(queryClient.getQueryState(key)?.isInvalidated, JSON.stringify(key)).toBe(false);
    }
  });
});

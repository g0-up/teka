import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, renderHook, waitFor } from "@testing-library/react";
import type { ReactNode } from "react";
import { afterEach, beforeEach, describe, expect, it } from "vitest";

import { useAuthStore } from "@/features/auth";
import { teachingKeys } from "@/features/teaching";
import { server } from "@/test/msw/server";
import { signInAs, testPrimaryTeacher } from "@/test/utils";

import { useApplyClassProgram, useRemoveClassProgram } from "../hooks/use-class-program";
import {
  classWithSchedule,
  getRosterStore,
  programToan6,
  resetRosterStore,
  rosterHandlers,
} from "./roster-handlers";

const CLASS_ID = classWithSchedule.id;
const OTHER_CLASS_ID = "70000000-0000-4000-8000-0000000000ff";

beforeEach(() => {
  resetRosterStore();
  server.use(...rosterHandlers);
  signInAs(testPrimaryTeacher);
});

afterEach(() => {
  useAuthStore.getState().clearSession();
});

/**
 * Applying or removing a class program rewrites the class curriculum and can
 * reseed its score components, so the classbook caches teaching keeps for
 * that class must go stale, while another class's caches stay fresh. The
 * keys are built with teaching's own factory, so a change to teaching's key
 * shape breaks this test instead of silently leaving stale screens.
 */
describe("class program writes", () => {
  const staleKeys = [
    teachingKeys.curriculum(CLASS_ID),
    teachingKeys.scoreComponents(CLASS_ID),
    teachingKeys.sessionScores("any-session"),
  ];
  const freshKeys = [
    teachingKeys.curriculum(OTHER_CLASS_ID),
    teachingKeys.scoreComponents(OTHER_CLASS_ID),
    teachingKeys.plans(CLASS_ID),
  ];

  function setup() {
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
    return { queryClient, wrapper };
  }

  function expectOnlyThisClassInvalidated(queryClient: QueryClient) {
    for (const key of staleKeys) {
      expect(queryClient.getQueryState(key)?.isInvalidated, JSON.stringify(key)).toBe(true);
    }
    for (const key of freshKeys) {
      expect(queryClient.getQueryState(key)?.isInvalidated, JSON.stringify(key)).toBe(false);
    }
  }

  it("applying a program invalidates the class's teaching caches", async () => {
    const { queryClient, wrapper } = setup();
    const { result } = renderHook(() => useApplyClassProgram(CLASS_ID), { wrapper });

    act(() => {
      result.current.mutate({ template_version_id: programToan6.template_version_id });
    });

    await waitFor(() => expect(result.current.isSuccess).toBe(true));
    expectOnlyThisClassInvalidated(queryClient);
  });

  it("removing a program invalidates the class's teaching caches", async () => {
    const { queryClient, wrapper } = setup();
    getRosterStore().program = { ...programToan6 };
    const { result } = renderHook(() => useRemoveClassProgram(CLASS_ID), { wrapper });

    act(() => {
      result.current.mutate();
    });

    await waitFor(() => expect(result.current.isSuccess).toBe(true));
    expectOnlyThisClassInvalidated(queryClient);
  });
});

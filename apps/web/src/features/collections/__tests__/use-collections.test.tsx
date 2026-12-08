import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, renderHook, waitFor } from "@testing-library/react";
import type { ReactNode } from "react";
import { afterEach, beforeEach, describe, expect, it } from "vitest";

import { useAuthStore } from "@/features/auth";
import { contactBalancesKeys } from "@/features/roster";
import { server } from "@/test/msw/server";
import { signInAs, testPrimaryTeacher } from "@/test/utils";

import { collectionsKeys, useRecordPayment } from "../hooks/use-collections";
import {
  collectionsHandlers,
  contactTwoChildrenOwing,
  fixturePeriod,
  resetCollectionsStore,
} from "./collections-handlers";

beforeEach(() => {
  resetCollectionsStore();
  server.use(...collectionsHandlers);
  signInAs(testPrimaryTeacher);
});

afterEach(() => {
  useAuthStore.getState().clearSession();
});

/**
 * The contacts tab shows each family's month-wide balance from a query that
 * roster owns. A recorded payment changes that balance, so the payment write
 * must mark it stale. The key is built with roster's own factory, so moving
 * it out from under the collections list prefix breaks this test.
 */
describe("useRecordPayment", () => {
  it("invalidates the period's lists, its summary and the monthly family balances", async () => {
    const queryClient = new QueryClient({
      defaultOptions: {
        queries: { retry: false, staleTime: 30_000 },
        mutations: { retry: false },
      },
    });
    const staleKeys = [
      collectionsKeys.contactList(fixturePeriod.id, {}),
      collectionsKeys.summary(fixturePeriod.id),
      contactBalancesKeys.monthly(2026, 9),
    ];
    const freshKeys = [collectionsKeys.summary("another-period")];
    for (const key of [...staleKeys, ...freshKeys]) queryClient.setQueryData(key, {});
    const wrapper = ({ children }: { children: ReactNode }) => (
      <QueryClientProvider client={queryClient}>{children}</QueryClientProvider>
    );

    const { result } = renderHook(() => useRecordPayment(fixturePeriod.id), { wrapper });
    act(() => {
      result.current.mutate({
        contact_id: contactTwoChildrenOwing.id,
        amount: 100_000,
        method: "cash",
        received_on: "2026-09-15",
      });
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

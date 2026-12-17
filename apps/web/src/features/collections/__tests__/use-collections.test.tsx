import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, renderHook, waitFor } from "@testing-library/react";
import type { ReactNode } from "react";
import { afterEach, beforeEach, describe, expect, it } from "vitest";

import { useAuthStore } from "@/features/auth";
import { billingKeys } from "@/features/billing";
import { contactBalancesKeys } from "@/features/roster";
import { tuitionKeys } from "@/features/tuition";
import { server } from "@/test/msw/server";
import { signInAs, testPrimaryTeacher } from "@/test/utils";

import { collectionsKeys, useRecordPayment } from "../hooks/use-collections";
import { endingSoonCycles } from "../hooks/use-collection-cycles";
import type { CollectionCycle } from "../schemas/collections-schemas";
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
 * A payment with no target walks the contact's invoices oldest first, across
 * months and cycles, so it can move any collections view, the cycle reads of
 * the class tuition tab, the invoice pages and the month review. The contacts
 * tab's month-wide family balances live under the collections prefix and are
 * built with roster's own factory, so moving them out from under it breaks
 * this test.
 */
describe("useRecordPayment", () => {
  it("marks every view a payment can move stale and leaves the rest alone", async () => {
    const queryClient = new QueryClient({
      defaultOptions: {
        queries: { retry: false, staleTime: 30_000 },
        mutations: { retry: false },
      },
    });
    const staleKeys = [
      collectionsKeys.contactList(fixturePeriod.id, {}),
      collectionsKeys.summary(fixturePeriod.id),
      collectionsKeys.summary("another-period"),
      collectionsKeys.outstanding({}),
      collectionsKeys.cycles(),
      contactBalancesKeys.monthly(2026, 9),
      tuitionKeys.cycleDetail("cycle-1"),
      billingKeys.invoice("invoice-1"),
      billingKeys.review(fixturePeriod.id),
    ];
    const freshKeys = [["sessions", "list"], tuitionKeys.previews()];
    for (const key of [...staleKeys, ...freshKeys]) queryClient.setQueryData(key, {});
    const wrapper = ({ children }: { children: ReactNode }) => (
      <QueryClientProvider client={queryClient}>{children}</QueryClientProvider>
    );

    const { result } = renderHook(() => useRecordPayment(), { wrapper });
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

function collectionCycle(overrides: Partial<CollectionCycle>): CollectionCycle {
  return {
    id: "cycle",
    class_id: "class",
    class_name: "Toán 7C",
    no: 1,
    label: "Đợt 1",
    session_count: 8,
    first: "2026-12-02",
    last: "2026-12-18",
    passed: 7,
    remaining: 1,
    due_on: "2026-12-09",
    running: true,
    ending_soon: false,
    frozen: false,
    invoices: {
      count: 0,
      draft: 0,
      issued: 0,
      partially_paid: 0,
      paid: 0,
      void: 0,
      total_due: 0,
      total_paid: 0,
      total_remaining: 0,
      draft_total: 0,
    },
    ...overrides,
  };
}

describe("endingSoonCycles", () => {
  it("keeps the cycles the API flags as ending soon, never a frozen one", () => {
    const soon = collectionCycle({ id: "soon", ending_soon: true });
    const frozen = collectionCycle({ id: "frozen", ending_soon: true, frozen: true });
    const later = collectionCycle({ id: "later", remaining: 6 });

    expect(endingSoonCycles([soon, frozen, later]).map((cycle) => cycle.id)).toEqual(["soon"]);
  });
});

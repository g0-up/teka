import { http, HttpResponse } from "msw";

import type { CollectionCycle } from "@/features/collections";
import { emptyCycleStats } from "@/features/tuition/__tests__/tuition-handlers";
import { API_URL, makeClass, ok } from "@/test/msw/handlers";

let cycleCounter = 0;

/** `collections.CollectionCycle` fixture: a running Đợt 1 of eight sessions, not ending. */
export function makeCollectionCycle(overrides: Partial<CollectionCycle> = {}): CollectionCycle {
  cycleCounter += 1;
  return {
    id: `61000000-0000-4000-8000-${String(cycleCounter).padStart(12, "0")}`,
    class_id: `20000000-0000-4000-8000-${String(cycleCounter).padStart(12, "0")}`,
    class_name: "Toán 6A",
    no: 1,
    label: "Đợt 1",
    session_count: 8,
    first: "2026-09-21",
    last: "2026-10-12",
    passed: 3,
    remaining: 5,
    due_on: "2026-09-24",
    running: true,
    ending_soon: false,
    frozen: false,
    invoices: emptyCycleStats(),
    ...overrides,
  };
}

/** A class collecting tuition by cycle, as `GET /classes` lists it. */
export function makeCycleClass(overrides: Record<string, unknown> = {}) {
  return makeClass({
    tuition: { model: "cycle", session_count: 8, due_days: 3, remind_at: 2 },
    my_staff_roles: [],
    ...overrides,
  });
}

/** The dashboard's own reads that the shared defaults do not answer. */
export const dashboardHandlers = [
  http.get(`${API_URL}/collections/cycles`, () => HttpResponse.json(ok([]))),
];

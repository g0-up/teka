import "@testing-library/jest-dom/vitest";

import { cleanup } from "@testing-library/react";
import { toast } from "sonner";
import { afterAll, afterEach, beforeAll, beforeEach } from "vitest";

import { useAuthStore } from "@/features/auth";
import { markRefreshAlive } from "@/lib/api/auth-bridge";

import { server } from "./msw/server";

// Any request without a matching MSW handler is a test bug, not a network
// call — the suite must stay green offline.
beforeAll(() => server.listen({ onUnhandledFrame: "error" }));

// jsdom's XMLHttpRequest reaches MSW through Node's http module, so a request
// fired during unmount (an unsaved draft flushing on cleanup) is still in
// flight when the next test's beforeEach resets the fake API stores. Let it
// settle first so it lands in the store of the test that sent it.
const inFlight = new Set<string>();
server.events.on("request:start", ({ requestId }) => inFlight.add(requestId));
server.events.on("request:end", ({ requestId }) => inFlight.delete(requestId));
// Captured before any test fakes timers (or Date) so the wait stays real.
const realSetTimeout = globalThis.setTimeout;
const SETTLE_POLL_MS = 5;
const SETTLE_MAX_POLLS = 200;

async function settleInFlightRequests(): Promise<void> {
  for (let poll = 0; poll < SETTLE_MAX_POLLS; poll += 1) {
    await new Promise((resolve) => realSetTimeout(resolve, poll === 0 ? 0 : SETTLE_POLL_MS));
    if (inFlight.size === 0) return;
  }
}

afterEach(async () => {
  server.resetHandlers();
  cleanup();
  toast.dismiss();
  await settleInFlightRequests();
});
afterAll(() => server.close());

beforeEach(() => {
  // Auth state is module-scoped (zustand store + refresh-dead flag); reset it
  // so tests stay order-independent.
  useAuthStore.setState({ user: null, accessToken: null });
  markRefreshAlive();
  window.localStorage.clear();
});

// --- jsdom shims for browser APIs used by ThemeProvider and Radix ---

Object.defineProperty(window, "matchMedia", {
  writable: true,
  value: (query: string) => ({
    matches: false,
    media: query,
    onchange: null,
    addEventListener: () => undefined,
    removeEventListener: () => undefined,
    addListener: () => undefined,
    removeListener: () => undefined,
    dispatchEvent: () => false,
  }),
});

// jsdom has no layout engine; Radix only needs these APIs to exist.
class ResizeObserverStub {
  observe = () => undefined;
  unobserve = () => undefined;
  disconnect = () => undefined;
}
window.ResizeObserver = ResizeObserverStub;

Element.prototype.scrollIntoView = () => undefined;
Element.prototype.hasPointerCapture = () => false;
Element.prototype.setPointerCapture = () => undefined;
Element.prototype.releasePointerCapture = () => undefined;

// ProseMirror measures selection rectangles while the task description
// editor is open. jsdom implements them on Element but not on Range, and
// has no `elementFromPoint` (a click inside the editor asks which element
// sits under the pointer). Filled in only where missing, checked with `in`
// so no method is referenced unbound.
const emptyRects = () =>
  ({
    length: 0,
    item: () => null,
    [Symbol.iterator]: [][Symbol.iterator],
  }) as unknown as DOMRectList;
// Widened to `object`: the DOM typings declare these members, so an `in`
// check on the typed prototype would narrow it to `never`.
const rangeProto: object = Range.prototype;
const documentProto: object = Document.prototype;
if (!("getClientRects" in rangeProto)) {
  Range.prototype.getClientRects = emptyRects;
}
if (!("getBoundingClientRect" in rangeProto)) {
  Range.prototype.getBoundingClientRect = () => new DOMRect(0, 0, 0, 0);
}
if (!("elementFromPoint" in documentProto)) {
  Document.prototype.elementFromPoint = () => null;
}

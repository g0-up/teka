import { describe, expect, it } from "vitest";

import type { Session } from "@/features/sessions";

import { sessionStatusInfo } from "../lib/session-status-info";

const TODAY = "2026-12-11";

function session(overrides: Partial<Session>): Session {
  return {
    status: "scheduled",
    session_date: "2026-12-20",
    attendance_confirmed_at: null,
    ...overrides,
  } as Session;
}

describe("sessionStatusInfo", () => {
  it.each([
    ["cancelled", session({ status: "cancelled" }), "Đã huỷ"],
    ["confirmed", session({ attendance_confirmed_at: "2026-12-10T10:00:00Z" }), "Đã điểm danh"],
    ["overdue", session({ session_date: "2026-12-10" }), "Chưa điểm danh"],
    ["upcoming", session({}), "Sắp tới"],
  ])("labels a %s session with readable text", (_, input, text) => {
    const info = sessionStatusInfo(input, TODAY);

    expect(info.text).toBe(text);
    // ink-300 and ink-400 fail AA for text; they are for decoration only.
    expect(info.textClass).not.toMatch(/text-ink-(300|400)\b/);
  });
});

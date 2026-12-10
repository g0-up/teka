import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { addDaysIso, localIsoDate, localTodayIso, shiftMonth } from "../dates";

// vitest.config.ts pins TZ=Asia/Ho_Chi_Minh (UTC+7, no DST), so `Date`'s local
// getters read VN wall-clock time while `toISOString()` stays on UTC — exactly
// the discrepancy these helpers must avoid.

beforeEach(() => {
  vi.useFakeTimers();
});

afterEach(() => {
  vi.useRealTimers();
});

describe("localIsoDate", () => {
  it("reads the local (VN) calendar day, not UTC, near a UTC midnight rollover", () => {
    // 23:30 UTC is already 06:30 the next VN day (UTC+7): the two calendars
    // disagree on what "today" is at this instant.
    vi.setSystemTime(new Date("2026-09-17T23:30:00Z"));
    expect(localIsoDate(new Date())).toBe("2026-09-18");
    expect(new Date().toISOString().slice(0, 10)).toBe("2026-09-17");
  });

  it("pads single-digit month and day", () => {
    vi.setSystemTime(new Date("2026-01-05T03:00:00+07:00"));
    expect(localIsoDate(new Date())).toBe("2026-01-05");
  });
});

describe("localTodayIso", () => {
  it("returns the local day in the early morning, when the UTC day is still yesterday", () => {
    vi.setSystemTime(new Date("2026-12-01T05:30:00+07:00"));
    expect(localTodayIso()).toBe("2026-12-01");
  });

  it("stays on the local day just before local midnight", () => {
    vi.setSystemTime(new Date("2026-11-30T23:59:00+07:00"));
    expect(localTodayIso()).toBe("2026-11-30");
  });

  it("reads the given instant instead of the clock", () => {
    expect(localTodayIso(new Date("2026-12-31T18:00:00Z"))).toBe("2027-01-01");
  });
});

describe("addDaysIso", () => {
  it("crosses month, year and leap-day boundaries", () => {
    expect(addDaysIso("2028-02-28", 1)).toBe("2028-02-29");
    expect(addDaysIso("2026-12-31", 1)).toBe("2027-01-01");
    expect(addDaysIso("2026-03-01", -1)).toBe("2026-02-28");
  });

  it("returns the same day for a zero offset", () => {
    expect(addDaysIso("2026-08-15", 0)).toBe("2026-08-15");
  });
});

describe("shiftMonth", () => {
  it("crosses years in both directions", () => {
    expect(shiftMonth("2026-01", -1)).toBe("2025-12");
    expect(shiftMonth("2026-12", 1)).toBe("2027-01");
    expect(shiftMonth("2026-12", 13)).toBe("2028-01");
  });

  it("returns the same month for a zero delta", () => {
    expect(shiftMonth("2026-08", 0)).toBe("2026-08");
  });
});

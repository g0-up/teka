import { describe, expect, it } from "vitest";

import { groupByWeek, mondayOf, timeRange } from "../lib/schedule-weeks";
import type { PublicSession } from "../schemas/schedule-link-schemas";

const session = (date: string): PublicSession => ({
  date,
  start_time: "18:00",
  duration_min: 90,
  status: "planned",
  makeup: false,
});

describe("mondayOf", () => {
  it("maps every day of a week to its Monday, Sunday included", () => {
    expect(mondayOf("2026-12-14")).toBe("2026-12-14");
    expect(mondayOf("2026-12-19")).toBe("2026-12-14");
    expect(mondayOf("2026-12-20")).toBe("2026-12-14");
    expect(mondayOf("2026-12-21")).toBe("2026-12-21");
  });
});

describe("groupByWeek", () => {
  it("labels this week, next week and later weeks across a year boundary", () => {
    const weeks = groupByWeek(
      [session("2026-12-16"), session("2026-12-20"), session("2026-12-23"), session("2027-01-02")],
      "2026-12-14",
    );
    expect(weeks.map((week) => [week.label, week.sessions.length])).toEqual([
      ["Tuần này · 14/12 – 20/12", 2],
      ["Tuần sau · 21/12 – 27/12", 1],
      ["Tuần · 28/12 – 03/01", 1],
    ]);
  });

  it("returns no weeks for no sessions", () => {
    expect(groupByWeek([], "2026-12-14")).toEqual([]);
  });
});

describe("timeRange", () => {
  it("adds the duration, wraps past midnight, and drops seconds", () => {
    expect(timeRange("18:00", 90)).toBe("18:00–19:30");
    expect(timeRange("23:30:00", 60)).toBe("23:30–00:30");
  });

  it("shows only the start when the duration is unknown", () => {
    expect(timeRange("09:15", null)).toBe("09:15");
  });
});

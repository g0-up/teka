import { describe, expect, it } from "vitest";

import {
  buildMonthGrid,
  cellStates,
  daySummary,
  defaultSelectedDay,
  monthTitle,
  sessionState,
  timeRange,
} from "../lib/schedule-calendar";
import type { PublicSession } from "../schemas/schedule-link-schemas";

const session = (date: string, overrides: Partial<PublicSession> = {}): PublicSession => ({
  date,
  start_time: "18:00",
  duration_min: 90,
  status: "planned",
  makeup: false,
  ...overrides,
});

describe("buildMonthGrid", () => {
  it("covers December 2026 in five Monday-first weeks, from 30/11 to 03/01", () => {
    const weeks = buildMonthGrid("2026-12", [], "2026-11-30", "2027-01-03");
    expect(weeks).toHaveLength(5);
    expect(weeks.every((week) => week.length === 7)).toBe(true);
    expect(weeks[0]![0]).toMatchObject({ date: "2026-11-30", inMonth: false, inWindow: true });
    expect(weeks[0]![1]).toMatchObject({ date: "2026-12-01", inMonth: true });
    expect(weeks.at(-1)!.at(-1)).toMatchObject({ date: "2027-01-03", inMonth: false });
  });

  it("fits February 2027, which starts on a Monday, in exactly four weeks", () => {
    const weeks = buildMonthGrid("2027-02", [], "2027-02-01", "2027-02-28");
    expect(weeks).toHaveLength(4);
    expect(weeks[0]![0]!.date).toBe("2027-02-01");
    expect(weeks.flat().every((cell) => cell.inMonth)).toBe(true);
  });

  it("needs six weeks for May 2027, which starts on a Saturday", () => {
    const weeks = buildMonthGrid("2027-05", [], "2027-04-26", "2027-06-06");
    expect(weeks).toHaveLength(6);
    expect(weeks[0]![5]!.date).toBe("2027-05-01");
    expect(weeks.at(-1)!.at(-1)!.date).toBe("2027-06-06");
  });

  it("puts each session on its day, adjacent-month days included", () => {
    const weeks = buildMonthGrid(
      "2026-12",
      [session("2026-11-30"), session("2026-12-16"), session("2027-01-02")],
      "2026-11-30",
      "2027-01-03",
    );
    const byDate = new Map(weeks.flat().map((cell) => [cell.date, cell]));
    expect(byDate.get("2026-11-30")!.sessions).toHaveLength(1);
    expect(byDate.get("2026-12-16")!.sessions).toHaveLength(1);
    expect(byDate.get("2027-01-02")!.sessions).toHaveLength(1);
    expect(byDate.get("2026-12-17")!.sessions).toHaveLength(0);
  });

  it("marks the days past a class's end date as outside the window", () => {
    const weeks = buildMonthGrid("2026-12", [], "2026-11-30", "2026-12-19");
    const byDate = new Map(weeks.flat().map((cell) => [cell.date, cell]));
    expect(byDate.get("2026-12-19")!.inWindow).toBe(true);
    expect(byDate.get("2026-12-20")!.inWindow).toBe(false);
    expect(byDate.get("2027-01-03")!.inWindow).toBe(false);
  });
});

describe("sessionState and cellStates", () => {
  it("reads a cancelled makeup as a day off", () => {
    expect(sessionState(session("2026-12-16", { status: "cancelled", makeup: true }))).toBe(
      "cancelled",
    );
    expect(sessionState(session("2026-12-16", { makeup: true }))).toBe("makeup");
    expect(sessionState(session("2026-12-16", { status: "held" }))).toBe("held");
    expect(sessionState(session("2026-12-16"))).toBe("planned");
  });

  it("lists each state once, in display order", () => {
    expect(
      cellStates([
        session("2026-12-16", { status: "cancelled" }),
        session("2026-12-16"),
        session("2026-12-16", { status: "cancelled" }),
      ]),
    ).toEqual(["planned", "cancelled"]);
    expect(cellStates([])).toEqual([]);
  });
});

describe("defaultSelectedDay", () => {
  const weeks = buildMonthGrid(
    "2027-01",
    [session("2026-12-30"), session("2027-01-06")],
    "2026-12-28",
    "2027-01-31",
  );

  it("is today when today is in the month", () => {
    expect(defaultSelectedDay("2027-01", "2027-01-20", weeks)).toBe("2027-01-20");
  });

  it("is the month's first day with a session, skipping adjacent-month days", () => {
    expect(defaultSelectedDay("2027-01", "2026-12-19", weeks)).toBe("2027-01-06");
  });

  it("is the 1st when the month has no session", () => {
    const empty = buildMonthGrid("2027-01", [], "2026-12-28", "2027-01-31");
    expect(defaultSelectedDay("2027-01", "2026-12-19", empty)).toBe("2027-01-01");
  });
});

describe("labels", () => {
  it("titles a month the Vietnamese way", () => {
    expect(monthTitle("2026-12")).toBe("Tháng 12/2026");
    expect(monthTitle("2027-03")).toBe("Tháng 3/2027");
  });

  it("summarises a day for assistive tech", () => {
    const cell = {
      date: "2026-12-22",
      inMonth: true,
      inWindow: true,
      sessions: [session("2026-12-22", { status: "cancelled" })],
    };
    expect(daySummary(cell)).toBe("Th 3, 22/12: 18:00–19:30 Nghỉ");
    expect(daySummary({ ...cell, sessions: [session("2026-12-22")] })).toBe(
      "Th 3, 22/12: 18:00–19:30",
    );
    expect(daySummary({ ...cell, sessions: [] })).toBe("Th 3, 22/12: không có buổi học");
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

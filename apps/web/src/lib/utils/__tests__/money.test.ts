import { describe, expect, it } from "vitest";

import { formatMoneyDigits, parseMoney } from "../money";

describe("parseMoney", () => {
  it("reads dot- and comma-grouped amounts", () => {
    expect(parseMoney("1.500.000")).toBe(1500000);
    expect(parseMoney("1,500,000")).toBe(1500000);
  });

  it("ignores surrounding spaces and currency signs", () => {
    expect(parseMoney(" 200000 ")).toBe(200000);
    expect(parseMoney("150.000 ₫")).toBe(150000);
  });

  it("returns 0 for empty or non-numeric input", () => {
    expect(parseMoney("")).toBe(0);
    expect(parseMoney("abc")).toBe(0);
  });
});

describe("formatMoneyDigits", () => {
  it("groups thousands with dots and no currency sign", () => {
    expect(formatMoneyDigits(1500000)).toBe("1.500.000");
    expect(formatMoneyDigits(5000)).toBe("5.000");
  });
});

import { describe, expect, it } from "vitest";

import { blankToNull, optionalText, vnPhonePattern } from "../zod-helpers";

describe("vnPhonePattern", () => {
  it("accepts local and E.164 mobile numbers", () => {
    expect(vnPhonePattern.test("0912345678")).toBe(true);
    expect(vnPhonePattern.test("+84912345678")).toBe(true);
  });

  it("rejects landline prefixes and wrong lengths", () => {
    expect(vnPhonePattern.test("0212345678")).toBe(false);
    expect(vnPhonePattern.test("091234567")).toBe(false);
    expect(vnPhonePattern.test("09123456789")).toBe(false);
  });
});

describe("optionalText", () => {
  it("trims and allows an empty value", () => {
    expect(optionalText(5).parse("  ab  ")).toBe("ab");
    expect(optionalText(5).parse("")).toBe("");
  });

  it("rejects text longer than max with the shared message", () => {
    const result = optionalText(3).safeParse("abcd");
    expect(result.success).toBe(false);
    expect(result.error?.issues[0]?.message).toBe("Tối đa 3 ký tự");
  });
});

describe("blankToNull", () => {
  it("maps an empty string to null and keeps anything else", () => {
    expect(blankToNull("")).toBeNull();
    expect(blankToNull("x")).toBe("x");
  });
});

import { z } from "zod";

/**
 * Vietnamese mobile number in local (`0xxxxxxxxx`) or E.164 (`+84xxxxxxxxx`)
 * form: the prefix, a carrier digit (3/5/7/8/9), then 8 more digits. Mirrors
 * the API's `vnPhonePattern` (`apps/api/internal/shared/validation/validation.go`)
 * exactly, so the client never accepts a number the server would reject.
 */
export const vnPhonePattern = /^(0|\+84)(3|5|7|8|9)\d{8}$/;

/** An optional free-text form field: trimmed, at most `max` characters. */
export function optionalText(max: number) {
  return z.string().trim().max(max, `Tối đa ${max} ký tự`);
}

/** An empty optional form field travels to the API as `null`. */
export function blankToNull(value: string): string | null {
  return value === "" ? null : value;
}

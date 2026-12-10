/**
 * Money input helpers. Money is whole đồng (BIGINT server-side,
 * `docs/schema_design.sql:24`), never a decimal.
 */

const groupedFormatter = new Intl.NumberFormat("vi-VN", { maximumFractionDigits: 0 });

/**
 * Parses a thousands-separated đồng string (e.g. `"1.500.000"` or
 * `"1500000"`) back to an integer. Strips every non-digit character, so a
 * stray `"₫"` or space from a formatted preview never breaks the parse.
 * Returns 0 for an empty or fully non-numeric input.
 */
export function parseMoney(value: string): number {
  const digits = value.replace(/[^\d]/g, "");
  return digits === "" ? 0 : Number.parseInt(digits, 10);
}

/** Grouped digits with no currency sign, e.g. `formatMoneyDigits(1500000)` → `"1.500.000"`. */
export function formatMoneyDigits(amountDong: number): string {
  return groupedFormatter.format(amountDong);
}

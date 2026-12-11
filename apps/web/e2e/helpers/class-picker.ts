import type { Page } from "@playwright/test";

/**
 * Picks a class in the class picker on /sessions, /students (by-class tab)
 * and /collections (by-class view). The picker is a select named "Lớp"
 * followed by its current text — the selected class or the placeholder.
 */
export async function pickClass(page: Page, className: string) {
  await page.getByRole("combobox", { name: /^Lớp / }).click();
  await page.getByRole("option", { name: className, exact: true }).click();
}

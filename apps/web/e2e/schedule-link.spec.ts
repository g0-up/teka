import { AxeBuilder } from "@axe-core/playwright";
import { expect, test, type Browser, type Page } from "@playwright/test";

import { apiLoginAsOwner, loginAsOwner } from "./helpers/auth.js";
import { AXE_RULES } from "./helpers/ux-routes.js";

// Dev-only seed: Cô Lan owns the center, so only she sees the share card.
// The run creates its own class with a Wednesday evening slot and cancels the
// session of next week's Wednesday, a date that is always ahead of today and
// at most one "Tháng sau" away on the public calendar.
const RUN_SUFFIX = Date.now().toString(36).toUpperCase();
const CLASS_NAME = `Lớp chia sẻ lịch e2e ${RUN_SUFFIX}`;
const CANCEL_REASON = `Lý do nội bộ ${RUN_SUFFIX}`;
const DEAD_LINK = "Link không còn hiệu lực.";

const created: { classId?: string } = {};

/**
 * Today's business date (Vietnam time) as a UTC midnight, so the dates the
 * spec computes match the server's month whatever zone the runner is in.
 */
function businessToday(): Date {
  const iso = new Intl.DateTimeFormat("en-CA", { timeZone: "Asia/Ho_Chi_Minh" }).format(new Date());
  return new Date(`${iso}T00:00:00Z`);
}

function isoDate(date: Date): string {
  return date.toISOString().slice(0, 10);
}

function isoDateInDays(days: number): string {
  const date = businessToday();
  date.setUTCDate(date.getUTCDate() + days);
  return isoDate(date);
}

/** The Wednesday of next calendar week (weeks start on Monday). */
function nextWeekWednesday(): { iso: string; label: string } {
  const date = businessToday();
  const sinceMonday = (date.getUTCDay() + 6) % 7;
  date.setUTCDate(date.getUTCDate() - sinceMonday + 7 + 2);
  const pad = (n: number) => String(n).padStart(2, "0");
  return {
    iso: isoDate(date),
    label: `Th 4, ${pad(date.getUTCDate())}/${pad(date.getUTCMonth() + 1)}`,
  };
}

/** "Tháng 12/2026" for an ISO date, as the calendar titles its month. */
function monthTitleOf(iso: string): string {
  const [year, month] = iso.split("-");
  return `Tháng ${Number(month)}/${year}`;
}

/** A browser with no session at all: what a family opening the link has. */
async function anonymousPage(
  browser: Browser,
  viewport: { width: number; height: number } = { width: 375, height: 667 },
): Promise<Page> {
  const context = await browser.newContext({
    storageState: { cookies: [], origins: [] },
    viewport,
  });
  return context.newPage();
}

/**
 * Pages the calendar forward from the current month to the month of `iso`
 * (zero or one step here) and returns that date's day button, whose
 * accessible name starts with the date label.
 */
const monthHeading = (page: Page) =>
  page.getByRole("heading", { level: 2, name: /^Tháng \d+\/\d{4}$/ });

async function openDay(page: Page, iso: string, label: string) {
  const title = monthTitleOf(iso);
  if ((await monthHeading(page).textContent()) !== title) {
    await page.getByRole("button", { name: "Tháng sau" }).click();
  }
  await expect(monthHeading(page)).toHaveText(title);
  return page.getByRole("button", { name: new RegExp(`^${label}:`) });
}

async function expectNoAxeViolations(page: Page) {
  const results = await new AxeBuilder({ page }).withRules(AXE_RULES).analyze();
  expect(results.violations.map((violation) => `${violation.id}: ${violation.help}`)).toEqual([]);
}

async function expectNoSidewaysScroll(page: Page) {
  const overflow = await page.evaluate(
    () => document.documentElement.scrollWidth - document.documentElement.clientWidth,
  );
  expect(overflow, "the page scrolls sideways on a phone").toBeLessThanOrEqual(0);
}

test.beforeEach(async ({ request }) => {
  const token = await apiLoginAsOwner(request);
  const response = await request.post("/api/v1/classes", {
    headers: { Authorization: `Bearer ${token}` },
    data: {
      name: CLASS_NAME,
      start_date: isoDateInDays(-14),
      default_unit_price: 100000,
      schedules: [{ weekday: 3, start_time: "18:00", duration_min: 90 }],
    },
  });
  expect(response.ok(), `class setup failed: ${response.status()}`).toBe(true);
  created.classId = ((await response.json()) as { data: { id: string } }).data.id;
});

test.afterEach(async ({ request }) => {
  if (!created.classId) return;
  const token = await apiLoginAsOwner(request);
  const response = await request.delete(`/api/v1/classes/${created.classId}`, {
    headers: { Authorization: `Bearer ${token}` },
  });
  expect([200, 204, 404], "cleanup left the class behind").toContain(response.status());
  created.classId = undefined;
});

test("owner shares a class schedule and a family reads it without signing in", async ({
  page,
  browser,
  request,
}) => {
  await loginAsOwner(page);
  await page.goto(`/classes/${created.classId}`);

  const card = page.getByRole("region", { name: "Chia sẻ lịch học" });
  await card.getByRole("button", { name: "Tạo link" }).click();
  const linkField = card.getByLabel("Link lịch học");
  await expect(linkField).toHaveValue(/\/lich\/[A-Za-z0-9_-]{43}$/);
  await expect(card.getByText("Không hết hạn vì lớp chưa có ngày kết thúc.")).toBeVisible();
  const firstUrl = new URL(await linkField.inputValue());

  // The family's browser: no session, and it stays on the link.
  const family = await anonymousPage(browser);
  await family.goto(firstUrl.pathname);
  await expect(family.getByRole("heading", { level: 1, name: CLASS_NAME })).toBeVisible();
  await expect(family).toHaveURL(new RegExp(`${firstUrl.pathname}$`));
  const timetable = family.getByRole("region", { name: "Lịch hằng tuần" });
  await expect(timetable.getByText("Thứ 4")).toBeVisible();
  await expect(timetable.getByText("18:00–19:30")).toBeVisible();

  // The calendar opens on the center's current month with today selected.
  await expect(monthHeading(family)).toHaveText(monthTitleOf(isoDateInDays(0)));
  const dayPanel = family.getByRole("region", { name: "Ngày đã chọn" });
  await expect(dayPanel.getByRole("heading", { name: /^Hôm nay · / })).toBeVisible();

  const cancelled = nextWeekWednesday();
  const day = await openDay(family, cancelled.iso, cancelled.label);
  await day.click();
  await expect(day).toHaveAttribute("aria-pressed", "true");
  await expect(dayPanel.getByText("18:00–19:30")).toBeVisible();
  await expect(dayPanel.getByText("Nghỉ")).toHaveCount(0);
  await expectNoAxeViolations(family);

  // The class's start month is the first one the link pages back to.
  const startMonth = monthTitleOf(isoDateInDays(-14));
  const previous = family.getByRole("button", { name: "Tháng trước" });
  if ((await monthHeading(family).textContent()) !== startMonth) {
    await previous.click();
  }
  await expect(monthHeading(family)).toHaveText(startMonth);
  await expect(previous).toBeDisabled();

  // The center cancels that session; the family sees it after a reload, and
  // never the internal reason.
  const token = await apiLoginAsOwner(request);
  const cancel = await request.post(`/api/v1/classes/${created.classId}/sessions/cancel-on-date`, {
    headers: { Authorization: `Bearer ${token}` },
    data: { date: cancelled.iso, reason: CANCEL_REASON },
  });
  expect(cancel.ok(), `cancel failed: ${cancel.status()} ${await cancel.text()}`).toBe(true);
  await family.reload();
  const cancelledDay = await openDay(family, cancelled.iso, cancelled.label);
  await expect(cancelledDay).toHaveAccessibleName(`${cancelled.label}: 18:00–19:30 Nghỉ`);
  await cancelledDay.click();
  await expect(dayPanel.getByText("Nghỉ")).toBeVisible();
  await expectNoSidewaysScroll(family);
  await expect(family.getByText(CANCEL_REASON)).toHaveCount(0);

  // On a desktop the day panel and timetable sit beside the grid, and each
  // session shows as a chip without a tap.
  const desktop = await anonymousPage(browser, { width: 1280, height: 800 });
  await desktop.goto(firstUrl.pathname);
  const desktopDay = await openDay(desktop, cancelled.iso, cancelled.label);
  const calendarBox = await desktop.getByRole("region", { name: "Lịch tháng" }).boundingBox();
  const timetableBox = await desktop.getByRole("region", { name: "Lịch hằng tuần" }).boundingBox();
  expect(calendarBox && timetableBox, "calendar and timetable are laid out").toBeTruthy();
  expect(timetableBox!.x).toBeGreaterThan(calendarBox!.x + calendarBox!.width / 2);
  await expect(desktopDay.locator(".line-through")).toBeVisible();
  await expect(desktopDay.getByText("18:00–19:30")).toBeVisible();
  await expectNoSidewaysScroll(desktop);
  await expectNoAxeViolations(desktop);
  await desktop.context().close();

  // Replacing the link kills the old one at once.
  await card.getByRole("button", { name: "Đổi link" }).click();
  await page.getByRole("dialog").getByRole("button", { name: "Đổi link" }).click();
  await expect(linkField).not.toHaveValue(firstUrl.href);
  const secondUrl = new URL(await linkField.inputValue());

  await family.goto(firstUrl.pathname);
  await expect(family.getByRole("heading", { name: DEAD_LINK })).toBeVisible();
  await expect(family).toHaveURL(new RegExp(`${firstUrl.pathname}$`));
  await family.goto(secondUrl.pathname);
  await expect(family.getByRole("heading", { level: 1, name: CLASS_NAME })).toBeVisible();

  // Turning sharing off kills the current one too.
  await card.getByRole("button", { name: "Tắt chia sẻ" }).click();
  await page.getByRole("dialog").getByRole("button", { name: "Tắt chia sẻ" }).click();
  await expect(card.getByRole("button", { name: "Tạo link" })).toBeVisible();
  await family.reload();
  await expect(family.getByRole("heading", { name: DEAD_LINK })).toBeVisible();

  await family.context().close();
});

import { expect, test, type Browser, type Page } from "@playwright/test";

import { apiLoginAsOwner, loginAsOwner } from "./helpers/auth.js";

// Dev-only seed: Cô Lan owns the center, so only she sees the share card.
// The run creates its own class with a Wednesday evening slot and cancels the
// session of next week's Wednesday, a date that is always ahead of today and
// always inside the window the public page shows.
const RUN_SUFFIX = Date.now().toString(36).toUpperCase();
const CLASS_NAME = `Lớp chia sẻ lịch e2e ${RUN_SUFFIX}`;
const CANCEL_REASON = `Lý do nội bộ ${RUN_SUFFIX}`;
const DEAD_LINK = "Link không còn hiệu lực.";

const created: { classId?: string } = {};

function localIsoDate(date: Date): string {
  const pad = (n: number) => String(n).padStart(2, "0");
  return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())}`;
}

function isoDateInDays(days: number): string {
  const date = new Date();
  date.setDate(date.getDate() + days);
  return localIsoDate(date);
}

/** The Wednesday of next calendar week (weeks start on Monday). */
function nextWeekWednesday(): { iso: string; label: string } {
  const date = new Date();
  const sinceMonday = (date.getDay() + 6) % 7;
  date.setDate(date.getDate() - sinceMonday + 7 + 2);
  const pad = (n: number) => String(n).padStart(2, "0");
  return {
    iso: localIsoDate(date),
    label: `Th 4, ${pad(date.getDate())}/${pad(date.getMonth() + 1)}`,
  };
}

/** A phone-sized browser with no session at all: what a family opening the link has. */
async function anonymousPage(browser: Browser): Promise<Page> {
  const context = await browser.newContext({
    storageState: { cookies: [], origins: [] },
    viewport: { width: 375, height: 667 },
  });
  return context.newPage();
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

  const cancelled = nextWeekWednesday();
  const sessionRow = family.getByRole("listitem").filter({ hasText: cancelled.label });
  await expect(sessionRow).toBeVisible();
  await expect(sessionRow.getByText("Nghỉ")).toHaveCount(0);

  // The center cancels that session; the family sees it after a reload, and
  // never the internal reason.
  const token = await apiLoginAsOwner(request);
  const cancel = await request.post(`/api/v1/classes/${created.classId}/sessions/cancel-on-date`, {
    headers: { Authorization: `Bearer ${token}` },
    data: { date: cancelled.iso, reason: CANCEL_REASON },
  });
  expect(cancel.ok(), `cancel failed: ${cancel.status()} ${await cancel.text()}`).toBe(true);
  await family.reload();
  await expect(sessionRow.getByText("Nghỉ")).toBeVisible();
  await expectNoSidewaysScroll(family);
  await expect(family.getByText(CANCEL_REASON)).toHaveCount(0);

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

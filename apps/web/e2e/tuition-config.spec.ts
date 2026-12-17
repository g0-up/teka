import { expect, test } from "@playwright/test";

import { loginAsOwner } from "./helpers/auth.js";
import {
  addDaysIso,
  emptyCreatedRows,
  mondayAtLeastDaysAhead,
  ownerApi,
  postJson,
  removeCreatedRows,
  weekdayDateLabel,
} from "./helpers/tuition.js";

// Dev-only seed: Cô Lan owns the center, the only role that may change how a
// class collects tuition. Each class starts on a Monday weeks ahead, so its
// first cycle never falls in a closed month and the preview's dates are known.
const RUN_SUFFIX = Date.now().toString(36).toUpperCase();
const TAB_CLASS_NAME = `Lớp cấu hình e2e ${RUN_SUFFIX}`;
const NEW_CLASS_NAME = `Lớp theo đợt e2e ${RUN_SUFFIX}`;

const created = emptyCreatedRows();

test.afterEach(async ({ request }) => {
  const failures = await removeCreatedRows(await ownerApi(request), created);
  expect(failures, "cleanup left rows behind").toEqual([]);
});

test("owner switches a class to cycles on its Học phí tab and the setting sticks", async ({
  page,
  request,
}) => {
  const start = mondayAtLeastDaysAhead(21);
  const api = await ownerApi(request);
  const klass = await postJson<{ id: string }>(api, "/api/v1/classes", {
    name: TAB_CLASS_NAME,
    start_date: start,
    default_unit_price: 150000,
    schedules: [
      { weekday: 1, start_time: "18:00", duration_min: 90 },
      { weekday: 3, start_time: "18:00", duration_min: 90 },
      { weekday: 5, start_time: "18:00", duration_min: 90 },
    ],
  });
  created.classIds.push(klass.id);

  await loginAsOwner(page);
  await page.goto(`/classes/${klass.id}?tab=tuition`);
  const card = page.getByRole("region", { name: "Học phí của lớp" });
  await expect(card.getByRole("radio", { name: /Theo buổi · thu sau/ })).toBeChecked();
  await expect(card.getByText(/Quy trình giữ như hiện tại/)).toBeVisible();

  await card.getByRole("radio", { name: /Theo đợt · thu trước/ }).check();
  await card.getByLabel("Số buổi mỗi đợt").fill("8");
  // Eight Mon/Wed/Fri sessions from the start Monday end on the Wednesday two weeks on.
  await expect(
    card.getByText(
      `Đợt 1 gồm 8 buổi, từ ${weekdayDateLabel(start)}, học T2, T4, T6, dự kiến kết thúc ${weekdayDateLabel(addDaysIso(start, 16))} nếu không có buổi huỷ.`,
    ),
  ).toBeVisible();
  await expect(
    card.getByText(/Mỗi học sinh đóng trước 8 × 150\.000\s₫ = 1\.200\.000\s₫/),
  ).toBeVisible();

  const [saveResponse] = await Promise.all([
    page.waitForResponse(
      (response) =>
        response.url().endsWith(`/api/v1/classes/${klass.id}/tuition`) &&
        response.request().method() === "PUT",
    ),
    card.getByRole("button", { name: "Lưu cấu hình" }).click(),
  ]);
  expect(saveResponse.ok()).toBe(true);
  await expect(
    page.getByText(`Đã lưu. ${TAB_CLASS_NAME} thu theo đợt 8 buổi. Bước tiếp: mở Đợt 1.`),
  ).toBeVisible();

  // The flow strip moves on to opening the first cycle.
  const flow = page.getByRole("navigation", { name: "Luồng thu học phí của lớp" });
  await expect(flow.getByText("Theo đợt 8 buổi × 150.000 ₫")).toBeVisible();
  await expect(flow.getByRole("button", { name: "Mở Đợt 1" })).toBeVisible();

  // A fresh load reads the saved setting back from the API.
  await page.reload();
  await expect(card.getByRole("radio", { name: /Theo đợt · thu trước/ })).toBeChecked();
  await expect(card.getByLabel("Số buổi mỗi đợt")).toHaveValue("8");
  await expect(page.getByRole("region", { name: "Đợt học phí" })).toContainText("Chưa có đợt nào");
});

test("owner previews the first cycle while creating a class that collects by cycle", async ({
  page,
}) => {
  const start = mondayAtLeastDaysAhead(21);
  await loginAsOwner(page);
  await page.goto("/classes");
  await page.getByRole("button", { name: "Lớp học", exact: true }).click();
  const dialog = page.getByRole("dialog", { name: "Tạo lớp mới" });

  await dialog.getByLabel("Tên lớp").fill(NEW_CLASS_NAME);
  await dialog.getByRole("button", { name: "T2" }).click();
  await dialog.getByRole("button", { name: "T4" }).click();
  await dialog.getByLabel("Giờ học khung 1").fill("18:00");
  await dialog.getByLabel("Khai giảng").fill(start);
  await dialog.getByLabel("Thời lượng (phút)").fill("90");
  await dialog.getByLabel("Học phí mỗi buổi (₫)").fill("120000");

  const tuition = dialog.getByRole("region", { name: "Học phí" });
  await tuition.getByRole("radio", { name: /Theo đợt · thu trước/ }).check();
  await tuition.getByLabel("Số buổi mỗi đợt").fill("4");

  // Four Mon/Wed sessions from the start Monday end on the next week's Wednesday.
  await expect(
    tuition.getByText(
      `Đợt 1 gồm 4 buổi, từ ${weekdayDateLabel(start)}, học T2, T4, dự kiến kết thúc ${weekdayDateLabel(addDaysIso(start, 9))} nếu không có buổi huỷ.`,
    ),
  ).toBeVisible();
  await expect(
    tuition.getByText(/Mỗi học sinh đóng trước 4 × 120\.000\s₫ = 480\.000\s₫/),
  ).toBeVisible();

  // Moving the start date moves the preview with it.
  const laterStart = addDaysIso(start, 7);
  await dialog.getByLabel("Khai giảng").fill(laterStart);
  await expect(tuition.getByText(new RegExp(`từ ${weekdayDateLabel(laterStart)}`))).toBeVisible();

  const [createResponse] = await Promise.all([
    page.waitForResponse(
      (response) =>
        response.url().endsWith("/api/v1/classes") && response.request().method() === "POST",
    ),
    dialog.getByRole("button", { name: "Tạo lớp" }).click(),
  ]);
  expect(createResponse.ok()).toBe(true);
  const body = (await createResponse.json()) as {
    data: { id: string; tuition: { model: string; session_count: number | null } };
  };
  created.classIds.push(body.data.id);
  expect(body.data.tuition).toMatchObject({ model: "cycle", session_count: 4 });
  await expect(page.getByRole("row").filter({ hasText: NEW_CLASS_NAME })).toBeVisible();
});

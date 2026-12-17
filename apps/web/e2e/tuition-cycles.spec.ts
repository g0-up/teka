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

// Dev-only seed: Cô Lan owns the center, the only role that opens and
// deletes cycles. The class, its contact and both students belong to this
// run alone, and the class starts on a Monday weeks ahead (Mon/Wed/Fri), so
// every date of Đợt 1 is known and none falls in a closed month.
const RUN_SUFFIX = Date.now().toString(36).toUpperCase();
const CLASS_NAME = `Lớp đợt e2e ${RUN_SUFFIX}`;
const FIRST_STUDENT = `E2E Học sinh đầu đợt ${RUN_SUFFIX}`;
const LATE_STUDENT = `E2E Học sinh vào sau ${RUN_SUFFIX}`;

const created = emptyCreatedRows();

test.afterEach(async ({ request }) => {
  const failures = await removeCreatedRows(await ownerApi(request), created);
  expect(failures, "cleanup left rows behind").toEqual([]);
});

test("owner configures cycles, opens Đợt 1, enrols a student mid-cycle and deletes the cycle", async ({
  page,
  request,
}) => {
  const start = mondayAtLeastDaysAhead(21);
  // Mon/Wed/Fri from the start Monday: the six dates of a six-session Đợt 1.
  const cycleDates = [0, 2, 4, 7, 9, 11].map((days) => addDaysIso(start, days));

  const api = await ownerApi(request);
  const klass = await postJson<{ id: string }>(api, "/api/v1/classes", {
    name: CLASS_NAME,
    start_date: start,
    default_unit_price: 150000,
    schedules: [
      { weekday: 1, start_time: "18:00", duration_min: 90 },
      { weekday: 3, start_time: "18:00", duration_min: 90 },
      { weekday: 5, start_time: "18:00", duration_min: 90 },
    ],
  });
  created.classIds.push(klass.id);
  const contact = await postJson<{ id: string }>(api, "/api/v1/contacts", {
    full_name: `E2E Phụ huynh đợt ${RUN_SUFFIX}`,
    phone: `09${String(Date.now()).slice(-8)}`,
  });
  created.contactIds.push(contact.id);
  const firstStudent = await postJson<{ id: string }>(api, "/api/v1/students", {
    full_name: FIRST_STUDENT,
    contact_id: contact.id,
  });
  created.studentIds.push(firstStudent.id);
  const lateStudent = await postJson<{ id: string }>(api, "/api/v1/students", {
    full_name: LATE_STUDENT,
    contact_id: contact.id,
  });
  created.studentIds.push(lateStudent.id);
  await postJson(api, "/api/v1/enrollments", {
    student_id: firstStudent.id,
    class_id: klass.id,
    started_on: start,
  });

  await loginAsOwner(page);
  await page.goto(`/classes/${klass.id}?tab=tuition`);

  // 1. Configure: eight sessions per cycle by default.
  const config = page.getByRole("region", { name: "Học phí của lớp" });
  await config.getByRole("radio", { name: /Theo đợt · thu trước/ }).check();
  await config.getByLabel("Số buổi mỗi đợt").fill("8");
  await config.getByRole("button", { name: "Lưu cấu hình" }).click();
  await expect(
    page.getByText(`Đã lưu. ${CLASS_NAME} thu theo đợt 8 buổi. Bước tiếp: mở Đợt 1.`),
  ).toBeVisible();

  // 2. Open Đợt 1 with six sessions instead of the configured eight.
  const flow = page.getByRole("navigation", { name: "Luồng thu học phí của lớp" });
  await flow.getByRole("button", { name: "Mở Đợt 1" }).click();
  const openDialog = page.getByRole("dialog", { name: `Mở Đợt 1 · ${CLASS_NAME}` });
  await expect(openDialog.getByLabel("Buổi đầu của đợt")).toContainText(weekdayDateLabel(start));
  await openDialog.getByLabel("Số buổi trong đợt").fill("6");
  await expect(
    openDialog.getByText(
      new RegExp(
        `Đợt 1 gồm 6 buổi, từ ${weekdayDateLabel(start)}, dự kiến kết thúc ${weekdayDateLabel(cycleDates[5])}`,
      ),
    ),
  ).toBeVisible();
  await expect(openDialog.getByRole("checkbox", { name: new RegExp(FIRST_STUDENT) })).toBeChecked();
  await openDialog.getByRole("button", { name: "Mở đợt và tạo hoá đơn nháp" }).click();
  await expect(
    page.getByText(`Đã mở ${CLASS_NAME} · Đợt 1 và tạo 1 hoá đơn nháp. Chưa gửi gì cho phụ huynh.`),
  ).toBeVisible();

  const cycles = page.getByRole("region", { name: "Đợt học phí" });
  await expect(cycles.getByRole("heading", { name: "Đợt 1" })).toBeVisible();
  await expect(cycles.getByText(/6 buổi × 150\.000\s₫ = 900\.000\s₫/)).toBeVisible();

  // 3. Enrol the second student from the third session of the cycle.
  await page.getByRole("button", { name: "+ Thêm học sinh" }).click();
  const enrolDialog = page.getByRole("dialog", { name: `Ghi danh vào ${CLASS_NAME}` });
  await enrolDialog.getByRole("combobox", { name: "Học sinh" }).fill(LATE_STUDENT);
  await page.getByRole("option", { name: new RegExp(LATE_STUDENT) }).click();
  await enrolDialog.getByRole("combobox", { name: /Bắt đầu học từ buổi/ }).click();
  await page.getByRole("option", { name: `Buổi 3/6 · ${weekdayDateLabel(cycleDates[2])}` }).click();
  await expect(
    enrolDialog.getByText(
      /Em vào từ buổi 3\/6, tính 4 buổi còn lại của Đợt 1: 4 × 150\.000\s₫ = 600\.000\s₫\./,
    ),
  ).toBeVisible();
  await enrolDialog.getByRole("button", { name: "Ghi danh vào lớp" }).click();
  await expect(page.getByText(`Đã ghi danh ${LATE_STUDENT} vào ${CLASS_NAME}`)).toBeVisible();
  await expect(page.getByText(`Đã tạo hoá đơn nháp Đợt 1 cho ${LATE_STUDENT}.`)).toBeVisible();

  // 4. Both draft invoices sit on the class's roster, the late one for its four sessions.
  const roster = page.getByRole("region", { name: "Học sinh của lớp · 2" });
  const firstRow = roster.getByRole("row").filter({ hasText: FIRST_STUDENT });
  await expect(firstRow).toContainText("Nháp");
  await expect(firstRow).toContainText(/6 buổi · 900\.000\s₫/);
  const lateRow = roster.getByRole("row").filter({ hasText: LATE_STUDENT });
  await expect(lateRow).toContainText(/4 buổi \(vào giữa đợt\) · 600\.000\s₫/);
  await expect(
    lateRow.getByRole("link", { name: `Mở hoá đơn của ${LATE_STUDENT}` }),
  ).toHaveAttribute("href", /^\/invoices\/[0-9a-f-]{36}$/);
  await expect(cycles.getByText("0 đã phát hành · 2 nháp")).toBeVisible();

  // 5. The sessions tab places every date of the cycle.
  await page.getByRole("tab", { name: "Buổi học" }).click();
  const sessions = page.getByRole("table");
  for (const [index, date] of cycleDates.entries()) {
    const [year, month, day] = date.split("-");
    const row = sessions.getByRole("row").filter({ hasText: `${day}/${month}/${year}` });
    await expect(row).toContainText(`Đợt 1 · buổi ${index + 1}/6`);
  }

  // 6. Delete the cycle: both drafts go with it and the class is back to "no cycle".
  await page.getByRole("tab", { name: "Học phí" }).click();
  await cycles.getByRole("button", { name: "Xoá đợt" }).click();
  const deleteDialog = page.getByRole("dialog", { name: `Xoá Đợt 1 · ${CLASS_NAME}?` });
  await expect(deleteDialog.getByText("2 hoá đơn nháp sẽ bị xoá cùng đợt:")).toBeVisible();
  await deleteDialog.getByRole("button", { name: "Xoá đợt" }).click();
  await expect(page.getByText(`Đã xoá ${CLASS_NAME} · Đợt 1 và 2 hoá đơn nháp.`)).toBeVisible();
  await expect(cycles.getByText(/Chưa có đợt nào/)).toBeVisible();
  await expect(roster.getByRole("row").filter({ hasText: FIRST_STUDENT })).not.toContainText(
    "Nháp",
  );
});

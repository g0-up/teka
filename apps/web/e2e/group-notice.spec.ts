import { expect, test, type APIRequestContext } from "@playwright/test";

import { loginAsMember, loginAsOwner } from "./helpers/auth.js";
import {
  emptyCreatedRows,
  mondayAtLeastDaysAhead,
  ownerApi,
  postJson,
  removeCreatedRows,
  type OwnerApi,
} from "./helpers/tuition.js";

// Covers the group notice screens: the class's Zalo group card, the class
// and center notice templates, the monthly due day and the cycle preview.
//
// Not covered here: binding a class to a Zalo group, listing candidate groups,
// and sending a notice. Each needs a live Zalo session, which this e2e stack
// does not have. Those paths belong to the API integration tests and the web
// unit tests (`features/group-notice/__tests__`).
//
// Dev-only seed: Cô Lan owns the center. The first test relies on her having
// no linked Zalo account, which holds on a fresh seeded stack. Two tests read
// seeded data by name: "Toán 8 - Tối Thứ Ba" (Thầy Minh is assigned as tro_giang)
// and "Lý 7 - Chiều Thứ Năm" (a closed per-session month with invoices).
//
// Every test makes its own class, so its state never collides with other runs.
// The center templates and the monthly due day are shared, so each test
// snapshots them and puts them back in afterEach.

const RUN_SUFFIX = Date.now().toString(36).toUpperCase();
const CLASS_NAME = `Lớp nhóm Zalo e2e ${RUN_SUFFIX}`;
const STUDENT_NAME = `Bé nhóm e2e ${RUN_SUFFIX}`;
const CLASS_TEMPLATE_BODY = `Mẫu riêng của lớp ${RUN_SUFFIX} {ten_lop}`;
const SEEDED_OWNER_CLASS = "Toán 8 - Tối Thứ Ba";
const SEEDED_MEMBER_PERIOD_CLASS = "Lý 7 - Chiều Thứ Năm";
const MODELS = ["cycle", "per_session"] as const;

type Model = (typeof MODELS)[number];

/** The center's notice state a test may change and must put back. */
interface CenterNoticeState {
  dueDay: number | null;
  bodies: Record<Model, string | null>;
}

interface CenterTemplatesWire {
  monthly_due_day: number | null;
  cycle: { template: { body: string } | null };
  per_session: { template: { body: string } | null };
}

const created = emptyCreatedRows();
let api: OwnerApi;
let classId: string;
let start: string;
let centerBefore: CenterNoticeState;

async function readCenterNotice(owner: OwnerApi): Promise<CenterNoticeState> {
  const response = await owner.request.get("/api/v1/centers/me/group-notice-templates", {
    headers: owner.headers,
  });
  expect(response.ok(), `reading center templates failed: ${response.status()}`).toBe(true);
  const data = ((await response.json()) as { data: CenterTemplatesWire }).data;
  return {
    dueDay: data.monthly_due_day,
    bodies: {
      cycle: data.cycle.template?.body ?? null,
      per_session: data.per_session.template?.body ?? null,
    },
  };
}

async function restoreCenterNotice(owner: OwnerApi, state: CenterNoticeState) {
  for (const model of MODELS) {
    const body = state.bodies[model];
    const path = `/api/v1/centers/me/group-notice-templates/${model}`;
    const response =
      body === null
        ? await owner.request.delete(path, { headers: owner.headers })
        : await owner.request.put(path, { headers: owner.headers, data: { body } });
    expect(response.ok(), `restoring ${model} template failed: ${response.status()}`).toBe(true);
  }
  const response = await owner.request.put("/api/v1/centers/me/monthly-due-day", {
    headers: owner.headers,
    data: { day: state.dueDay },
  });
  expect(response.ok(), `restoring monthly due day failed: ${response.status()}`).toBe(true);
}

async function setClassTuition(owner: OwnerApi, id: string, model: Model, sessionCount?: number) {
  const path = `/api/v1/classes/${id}/tuition`;
  const response = await owner.request.put(path, {
    headers: owner.headers,
    data: {
      model,
      default_unit_price: 150000,
      session_count: sessionCount,
      // A cycle class must also carry its due and reminder days.
      due_days: model === "cycle" ? 10 : undefined,
      remind_at: model === "cycle" ? 3 : undefined,
    },
  });
  expect(response.ok(), `${path} failed: ${response.status()} ${await response.text()}`).toBe(true);
}

/** The id of a class the owner can see, found by its exact name. */
async function classIdByName(owner: OwnerApi, name: string): Promise<string> {
  const response = await owner.request.get("/api/v1/classes?per_page=100", {
    headers: owner.headers,
  });
  expect(response.ok(), `listing classes failed: ${response.status()}`).toBe(true);
  const rows = ((await response.json()) as { data: { id: string; name: string }[] }).data;
  const match = rows.find((row) => row.name === name);
  expect(match, `seeded class "${name}" is missing; run the seeder`).toBeDefined();
  return match!.id;
}

async function apiOf(request: APIRequestContext): Promise<OwnerApi> {
  return ownerApi(request);
}

test.beforeEach(async ({ request }) => {
  api = await apiOf(request);
  start = mondayAtLeastDaysAhead(21);
  const klass = await postJson<{ id: string }>(api, "/api/v1/classes", {
    name: CLASS_NAME,
    start_date: start,
    default_unit_price: 150000,
    schedules: [
      { weekday: 1, start_time: "18:00", duration_min: 90 },
      { weekday: 3, start_time: "18:00", duration_min: 90 },
    ],
  });
  classId = klass.id;
  created.classIds.push(classId);
  centerBefore = await readCenterNotice(api);
});

test.afterEach(async ({ request }) => {
  const owner = await apiOf(request);
  await restoreCenterNotice(owner, centerBefore);
  const failures = await removeCreatedRows(owner, created);
  expect(failures, "cleanup left rows behind").toEqual([]);
});

test("owner without a linked Zalo account sees the relink prompt, not a group list", async ({
  page,
}) => {
  await loginAsOwner(page);
  await page.goto(`/classes/${classId}`);

  const card = page.getByRole("region", { name: "Nhóm Zalo của lớp" });
  await expect(card.getByText("Chưa gắn nhóm Zalo", { exact: true })).toBeVisible();
  await expect(card.getByText("Bạn chưa liên kết tài khoản Zalo.")).toBeVisible();
  await expect(card.getByRole("link", { name: "Kết nối Zalo" })).toHaveAttribute(
    "href",
    "/profile",
  );
  await expect(card.getByRole("button", { name: "Chọn nhóm" })).toHaveCount(0);
  await expect(page.getByRole("dialog", { name: /Chọn nhóm/ })).toHaveCount(0);
});

test("owner's center cycle template rejects a bad variable, saves once fixed, and a class template overrides it until reset", async ({
  page,
}) => {
  await setClassTuition(api, classId, "cycle", 8);
  await loginAsOwner(page);
  await page.goto("/billing-settings");

  const section = page.getByRole("region", { name: "Mẫu tin nhóm Zalo", exact: true });
  const cycleEditor = section.getByLabel("Mẫu tin cho lớp thu theo đợt");
  const original = await cycleEditor.inputValue();
  const save = section.getByRole("button", { name: "Lưu mẫu", exact: true });

  // A variable the catalog does not have: the preview names the line and blocks the save.
  await cycleEditor.fill(`${original}\nThử {bien_khong_co}`);
  await expect(section.getByText("Mẫu tin có lỗi")).toBeVisible();
  await expect(section.getByText(/Không có biến \{bien_khong_co\}/)).toBeVisible();
  await expect(save).toBeDisabled();

  // Replacing it with a real variable clears the problem and saves.
  await cycleEditor.fill(`${original}\nKiểm tra {ten_lop}`);
  await expect(section.getByText("Mẫu tin có lỗi")).toHaveCount(0);
  await expect(save).toBeEnabled();
  await save.click();
  await expect(section.getByText(/Mẫu của trung tâm, cập nhật lúc/)).toBeVisible();

  // The class's tuition tab now reads the center's template.
  await page.goto(`/classes/${classId}?tab=tuition`);
  const classCard = page.getByRole("region", { name: "Mẫu tin nhóm Zalo của lớp" });
  await expect(classCard.getByText(/Đang dùng mẫu của trung tâm/)).toBeVisible();

  // A class template of its own takes over.
  await classCard.getByLabel("Mẫu tin của lớp").fill(CLASS_TEMPLATE_BODY);
  await classCard.getByRole("button", { name: "Lưu mẫu", exact: true }).click();
  await expect(classCard.getByText(/Đang dùng mẫu riêng của lớp/)).toBeVisible();

  // "Dùng mẫu của trung tâm" drops the class template after a confirm.
  await classCard.getByRole("button", { name: "Dùng mẫu của trung tâm", exact: true }).click();
  const confirm = page.getByRole("dialog", { name: "Dùng mẫu của trung tâm?" });
  await confirm.getByRole("button", { name: "Dùng mẫu của trung tâm", exact: true }).click();
  await expect(classCard.getByText(/Đang dùng mẫu của trung tâm/)).toBeVisible();
});

test("owner sets the monthly due day and the per-session preview shows the due line", async ({
  page,
}) => {
  await loginAsOwner(page);
  await page.goto("/billing-settings");

  const section = page.getByRole("region", { name: "Mẫu tin nhóm Zalo", exact: true });
  await section.getByRole("tab", { name: "Lớp tính theo buổi" }).click();

  const dueDay = section.getByRole("combobox", { name: "Hạn đóng học phí theo buổi" });
  await dueDay.click();
  await page.getByRole("option", { name: "Ngày 15", exact: true }).click();
  await expect(dueDay).toHaveText(/Ngày 15/);

  // The seeded class has a closed month with invoices, so the preview has a period.
  await section.getByRole("combobox", { name: "Xem trước với lớp" }).click();
  await page.getByRole("option", { name: SEEDED_MEMBER_PERIOD_CLASS, exact: true }).click();

  const preview = section.getByRole("region", { name: "Xem trước" });
  await expect(preview.getByText(/Xem trước với/)).toBeVisible();
  // The due line names the 15th of the following month, in the server's date format.
  await expect(preview.getByText(/trước ngày .*\(15\/\d{2}\/\d{4}\)/)).toBeVisible();
});

test("the class preview of a cycle shows class-level text and no student name", async ({
  page,
}) => {
  await setClassTuition(api, classId, "cycle", 4);
  const contact = await postJson<{ id: string }>(api, "/api/v1/contacts", {
    full_name: `E2E Phụ huynh nhóm ${RUN_SUFFIX}`,
    phone: `09${String(Date.now()).slice(-8)}`,
  });
  created.contactIds.push(contact.id);
  const student = await postJson<{ id: string }>(api, "/api/v1/students", {
    full_name: STUDENT_NAME,
    contact_id: contact.id,
  });
  created.studentIds.push(student.id);
  const enrollment = await postJson<{ id: string }>(api, "/api/v1/enrollments", {
    student_id: student.id,
    class_id: classId,
    started_on: start,
  });
  await postJson(api, `/api/v1/classes/${classId}/cycles`, {
    first_session: start,
    enrollment_ids: [enrollment.id],
    session_count: 4,
    cycle_no: 1,
  });

  await loginAsOwner(page);
  await page.goto(`/classes/${classId}?tab=tuition`);

  const classCard = page.getByRole("region", { name: "Mẫu tin nhóm Zalo của lớp" });
  const preview = classCard.getByRole("region", { name: "Xem trước" });
  await expect(preview.getByText(/Xem trước với/)).toBeVisible();
  await expect(preview.getByText(/tính cho 4 buổi/)).toBeVisible();
  await expect(preview).toContainText("THÔNG BÁO HỌC PHÍ THÁNG");
  await expect(preview).not.toContainText(STUDENT_NAME);
});

test("an assigned teacher sees the group name state and no group buttons", async ({ page }) => {
  const seededClassId = await classIdByName(api, SEEDED_OWNER_CLASS);

  await loginAsMember(page);
  await page.goto(`/classes/${seededClassId}`);

  const card = page.getByRole("region", { name: "Nhóm Zalo của lớp" });
  await expect(card.getByText("Chưa gắn nhóm Zalo", { exact: true })).toBeVisible();
  await expect(card.getByRole("button")).toHaveCount(0);
  await expect(card.getByRole("link")).toHaveCount(0);
});

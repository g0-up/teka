import { expect, test, type Page } from "@playwright/test";

import { loginAsMember, loginAsOwner } from "./helpers/auth.js";
import { pickClass } from "./helpers/class-picker.js";
import {
  addDaysIso,
  emptyCreatedRows,
  mondayAtLeastDaysAhead,
  ownerApi,
  postJson,
  removeCreatedRows,
  type OwnerApi,
} from "./helpers/tuition.js";

// Dev-only seed: Cô Lan owns the center; Thầy Minh is a plain member who reads
// billing but holds no `billing.view_all`. Cô Lan's roster seeds "Chị Hoa" with
// two children ("Bé An", "Bé Bình") in "Toán 8 - Tối Thứ Ba", the family the
// month flow pays off.
//
// Cleanup after each test reverses every payment the run recorded, voids the
// cycle invoices it issued, and removes its classes, enrollments, students and
// contacts. What stays behind, by design of the ledger: the payments with
// their reversal entries (money records are never deleted), and the run's
// Đợt 1 with its voided invoices (a cycle is deletable only while every
// invoice is a draft), both under a deleted class and deleted contacts.
const RUN_SUFFIX = Date.now().toString(36).toUpperCase();
const CYCLE_PRICE = 150000;
const CYCLE_SESSIONS = 8;
const MONTH_CONTACT = "Chị Hoa";
const MONTH_CHILDREN = ["Bé An", "Bé Bình"];
const MONTH_CLASS = "Toán 8 - Tối Thứ Ba";
const CLEANUP_REASON = "E2E dọn dữ liệu chạy thử";
const UNDELETABLE_CYCLE = "the cycle has issued invoices";

const created = emptyCreatedRows();
/** Issued cycle invoices to void once their payments are reversed. */
const issuedInvoiceIds: string[] = [];
/** Receipts the run recorded, read from the page's own `POST /payments` responses. */
const pendingPaymentIds: Promise<string | null>[] = [];

/** Records the id of every receipt the page writes, so cleanup can reverse it. */
function trackPayments(page: Page) {
  page.on("response", (response) => {
    const request = response.request();
    if (request.method() !== "POST" || new URL(response.url()).pathname !== "/api/v1/payments") {
      return;
    }
    pendingPaymentIds.push(
      response.status() === 201
        ? response
            .json()
            .then((body: { data: { id: string } }) => body.data.id)
            .catch(() => null)
        : Promise.resolve(null),
    );
  });
}

async function reverseRunPayments(api: OwnerApi): Promise<string[]> {
  const failures: string[] = [];
  const ids = (await Promise.all(pendingPaymentIds.splice(0))).filter(
    (id): id is string => id !== null,
  );
  for (const id of ids) {
    const response = await api.request.post(`/api/v1/payments/${id}/reverse`, {
      headers: api.headers,
      data: { reason: CLEANUP_REASON },
    });
    // 409: the test itself already reversed this receipt.
    if (!response.ok() && response.status() !== 409) {
      failures.push(`reverse payment ${id}: ${response.status()} ${await response.text()}`);
    }
  }
  return failures;
}

async function voidRunInvoices(api: OwnerApi): Promise<string[]> {
  const failures: string[] = [];
  for (const id of issuedInvoiceIds.splice(0)) {
    const response = await api.request.post(`/api/v1/invoices/${id}/void`, {
      headers: api.headers,
      data: { reason: CLEANUP_REASON },
    });
    if (!response.ok()) {
      failures.push(`void invoice ${id}: ${response.status()} ${await response.text()}`);
    }
  }
  return failures;
}

test.afterEach(async ({ request }) => {
  const api = await ownerApi(request);
  const failures = [
    ...(await reverseRunPayments(api)),
    ...(await voidRunInvoices(api)),
    ...(await removeCreatedRows(api, created)).filter(
      (failure) => !failure.includes(UNDELETABLE_CYCLE),
    ),
  ];
  expect(failures, "cleanup left rows behind").toEqual([]);
});

interface CycleStudent {
  name: string;
  contactName: string;
  /** Moves the invoice's due date into the past before it is issued. */
  overdue: boolean;
}

interface IssuedCycle {
  cycleId: string;
  className: string;
}

interface CycleInvoiceRow {
  id: string;
  student_id: string;
}

/**
 * A Mon/Wed/Fri cycle class starting weeks ahead (so no closed month holds
 * its dates), one student per contact, Đợt 1 opened with every student and
 * each invoice issued. An `overdue` student's invoice is due five days ago.
 */
async function openIssuedCycle(
  api: OwnerApi,
  label: string,
  students: readonly CycleStudent[],
): Promise<IssuedCycle> {
  const start = mondayAtLeastDaysAhead(21);
  const className = `E2E Thu tiền ${label} ${RUN_SUFFIX}`;
  const klass = await postJson<{ id: string }>(api, "/api/v1/classes", {
    name: className,
    start_date: start,
    default_unit_price: CYCLE_PRICE,
    schedules: [
      { weekday: 1, start_time: "18:00", duration_min: 90 },
      { weekday: 3, start_time: "18:00", duration_min: 90 },
      { weekday: 5, start_time: "18:00", duration_min: 90 },
    ],
    tuition: { model: "cycle", session_count: CYCLE_SESSIONS, due_days: 3, remind_at: 6 },
  });
  created.classIds.push(klass.id);

  const enrollmentIds: string[] = [];
  const overdueStudentIds = new Set<string>();
  for (const [index, student] of students.entries()) {
    const contact = await postJson<{ id: string }>(api, "/api/v1/contacts", {
      full_name: student.contactName,
      phone: `09${String(Date.now() + index).slice(-8)}`,
    });
    created.contactIds.push(contact.id);
    const row = await postJson<{ id: string }>(api, "/api/v1/students", {
      full_name: student.name,
      contact_id: contact.id,
    });
    created.studentIds.push(row.id);
    if (student.overdue) overdueStudentIds.add(row.id);
    const enrollment = await postJson<{ id: string }>(api, "/api/v1/enrollments", {
      student_id: row.id,
      class_id: klass.id,
      started_on: start,
    });
    enrollmentIds.push(enrollment.id);
  }

  const cycle = await postJson<{ cycle: { id: string }; invoices: CycleInvoiceRow[] }>(
    api,
    `/api/v1/classes/${klass.id}/cycles`,
    { first_session: start, enrollment_ids: enrollmentIds, cycle_no: 1 },
  );
  expect(cycle.invoices).toHaveLength(students.length);

  const pastDue = addDaysIso(localTodayIso(), -5);
  for (const invoice of cycle.invoices) {
    if (overdueStudentIds.has(invoice.student_id)) {
      const moved = await api.request.patch(`/api/v1/invoices/${invoice.id}/due-date`, {
        headers: api.headers,
        data: { due_on: pastDue },
      });
      expect(moved.ok(), `due date: ${moved.status()} ${await moved.text()}`).toBe(true);
    }
    await postJson(api, `/api/v1/invoices/${invoice.id}/issue`, {});
    issuedInvoiceIds.push(invoice.id);
  }
  return { cycleId: cycle.cycle.id, className };
}

/** Today on the local calendar, the day the API and the page count overdue from. */
function localTodayIso(): string {
  const today = new Date();
  const month = String(today.getMonth() + 1).padStart(2, "0");
  const day = String(today.getDate()).padStart(2, "0");
  return `${today.getFullYear()}-${month}-${day}`;
}

/** The contact's card: name paragraph -> name/phone wrapper -> button -> header -> card. */
function contactRow(page: Page, name: string) {
  return page.getByText(name, { exact: true }).locator("xpath=../../../..");
}

function parseMoney(text: string): number {
  return Number.parseInt(text.replace(/[^\d]/g, ""), 10);
}

test("owner records a partial payment on a cycle invoice, settles it, reverses it and filters overdue", async ({
  page,
  request,
}) => {
  const api = await ownerApi(request);
  const onTime = {
    name: `E2E Học sinh đúng hạn ${RUN_SUFFIX}`,
    contactName: `E2E Phụ huynh đúng hạn ${RUN_SUFFIX}`,
    overdue: false,
  };
  const late = {
    name: `E2E Học sinh quá hạn ${RUN_SUFFIX}`,
    contactName: `E2E Phụ huynh quá hạn ${RUN_SUFFIX}`,
    overdue: true,
  };
  const { cycleId, className } = await openIssuedCycle(api, "đợt", [onTime, late]);

  await loginAsOwner(page);
  trackPayments(page);
  // The tuition tab's "Thu tiền" link lands here (`cycleCollectionsHref`).
  await page.goto(`/collections?view=cycles&cycle_id=${cycleId}`);
  await expect(page.getByRole("heading", { name: "Thu tiền" })).toBeVisible();
  await expect(
    page.getByRole("radiogroup", { name: "Cách xem" }).getByRole("radio", { name: "Theo đợt" }),
  ).toBeChecked();
  await expect(page.getByRole("heading", { name: "Học sinh trong đợt · 2" })).toBeVisible();

  const card = page.getByRole("group", { name: onTime.name });
  const invoiceLabel = `${onTime.name} · Đợt 1`;
  await expect(card.getByText("Chưa đóng")).toBeVisible();
  await expect(
    page.getByRole("group", { name: late.name }).getByText(/Quá hạn 5 ngày/),
  ).toBeVisible();

  // 1. A partial payment aimed at this invoice.
  await card.getByRole("button", { name: `Thu tiền ${invoiceLabel}` }).click();
  const payForm = card.getByRole("form", { name: `Ghi nhận khoản thu cho ${invoiceLabel}` });
  await payForm.getByLabel("Số tiền nhận (₫)").fill("500000");
  await payForm.getByRole("button", { name: "Ghi nhận" }).click();
  await expect(card.getByText(/^Đã ghi nhận/)).toBeVisible();
  await card.getByRole("button", { name: "Xong" }).click();
  await expect(card.getByText("Đóng thiếu")).toBeVisible();
  await expect(card.getByText(/đã thu 500\.000.*còn 700\.000/)).toBeVisible();

  // 2. Settle the rest in one step: the amount is the invoice's own balance.
  await card.getByRole("button", { name: `Đã đóng đủ ${invoiceLabel}` }).click();
  const settleForm = card.getByRole("form", { name: `Xác nhận ${invoiceLabel} đã đóng đủ` });
  await settleForm.getByRole("button", { name: /Xác nhận đã đóng 700\.000/ }).click();
  await expect(
    page.getByText(new RegExp(`Đã ghi nhận 700\\.000.*từ ${onTime.contactName}`)),
  ).toBeVisible();
  await expect(card.getByText("Đã đóng", { exact: true })).toBeVisible();
  await expect(card.getByRole("button", { name: `Thu tiền ${invoiceLabel}` })).toHaveCount(0);

  // 3. Reverse the settling payment from the history: the invoice owes again.
  await card.getByRole("button", { name: `Lịch sử thu ${invoiceLabel}` }).click();
  const history = card.getByRole("region", { name: "Lịch sử thu" });
  await history.getByRole("button", { name: /^Đảo bút toán 700\.000/ }).click();
  const reverseDialog = page.getByRole("dialog", { name: "Đảo bút toán" });
  await reverseDialog.getByLabel("Lý do đảo (bắt buộc)").fill("Ghi nhầm ngày nhận");
  await reverseDialog.getByRole("button", { name: /^Đảo 700\.000/ }).click();
  await expect(reverseDialog).toBeHidden();
  await expect(card.getByText("Đóng thiếu")).toBeVisible();
  await expect(card.getByText(/đã thu 500\.000.*còn 700\.000/)).toBeVisible();

  // 4. The all-invoices list, narrowed to this run, then to what is overdue.
  await page
    .getByRole("radiogroup", { name: "Cách xem" })
    .getByRole("radio", { name: "Tất cả phiếu" })
    .click();
  await page.getByRole("searchbox", { name: "Tìm theo tên hoặc số điện thoại" }).fill(RUN_SUFFIX);
  const table = page.getByRole("region", { name: "Bảng phiếu học phí" });
  await expect(table.getByText(onTime.name, { exact: true })).toBeVisible();
  await expect(table.getByText(late.name, { exact: true })).toBeVisible();
  await expect(table.getByText(className).first()).toBeVisible();

  await page
    .getByRole("radiogroup", { name: "Lọc theo hạn nộp" })
    .getByRole("radio", { name: "Quá hạn" })
    .click();
  await expect(page).toHaveURL(/overdue=true/);
  await expect(table.getByText(onTime.name, { exact: true })).toHaveCount(0);
  await expect(table.getByText(late.name, { exact: true })).toBeVisible();
  await expect(table.getByText(/Quá hạn 5 ngày/)).toBeVisible();
  // Nothing paid on it yet: the whole Đợt 1 (8 × 150.000) is still owed.
  await expect(table.getByText(/^1\.200\.000/).first()).toBeVisible();
});

test("owner pays a two-child family's month in period mode, and both children read paid by class", async ({
  page,
}) => {
  await loginAsOwner(page);
  trackPayments(page);

  // The month comes from the billing review: /billing lands on the current period.
  await page.goto("/billing");
  await expect(page).toHaveURL(/\/billing\/.+$/);
  const periodId = new URL(page.url()).pathname.split("/").pop() ?? "";

  await page.goto(`/collections?view=all&period_id=${periodId}`);
  await expect(page.getByRole("heading", { name: "Thu tiền" })).toBeVisible();
  await expect(page.getByRole("radio", { name: "Theo phụ huynh" })).toBeChecked();

  const row = contactRow(page, MONTH_CONTACT);
  await expect(row).toBeVisible();
  const outstanding = parseMoney(
    await row.locator("span", { hasText: "Còn lại" }).locator("strong").innerText(),
  );
  expect(outstanding, `${MONTH_CONTACT} must owe the month`).toBeGreaterThan(0);

  await row.getByRole("button", { name: "Thu tiền" }).click();
  await row.getByLabel("Số tiền nhận (₫)").fill(String(outstanding));
  await row.getByRole("button", { name: "Ghi nhận" }).click();
  await expect(row.getByText(/^Đã ghi nhận/)).toBeVisible();
  await row.getByRole("button", { name: "Xong" }).click();

  await expect(row.locator("span", { hasText: "Còn lại" }).locator("strong")).toHaveText("0 ₫");
  await expect(row.getByText("Đã đóng")).toBeVisible();

  // Persisted server-side, not only in the client cache.
  await page.reload();
  const reloaded = contactRow(page, MONTH_CONTACT);
  await expect(reloaded.getByText("Đã đóng")).toBeVisible();
  await expect(reloaded.locator("span", { hasText: "Còn lại" }).locator("strong")).toHaveText(
    "0 ₫",
  );

  // Both children share one class, so both read paid in the by-class grouping.
  await page.getByRole("radio", { name: "Theo lớp" }).click();
  await expect(page).toHaveURL(/group=class/);
  await pickClass(page, MONTH_CLASS);
  for (const childName of MONTH_CHILDREN) {
    const childRow = page.getByText(childName, { exact: true }).locator("xpath=../..");
    await expect(childRow.getByText("Đã đóng")).toBeVisible();
  }
});

test("a member without billing.view_all gets the month invoices only, never the cycles", async ({
  page,
  request,
}) => {
  const api = await ownerApi(request);
  const student = {
    name: `E2E Học sinh ẩn với thành viên ${RUN_SUFFIX}`,
    contactName: `E2E Phụ huynh ẩn với thành viên ${RUN_SUFFIX}`,
    overdue: true,
  };
  const { cycleId, className } = await openIssuedCycle(api, "thành viên", [student]);

  await loginAsMember(page);
  // Even the tuition tab's cycle link falls back to the all-invoices list.
  await page.goto(`/collections?view=cycles&cycle_id=${cycleId}`);
  await expect(page.getByRole("heading", { name: "Thu tiền" })).toBeVisible();
  await expect(page.getByRole("group", { name: "Bộ lọc phiếu" })).toBeVisible();
  await expect(page.getByRole("radiogroup", { name: "Cách xem" })).toHaveCount(0);
  await expect(page.getByRole("radiogroup", { name: "Loại phiếu" })).toHaveCount(0);
  await expect(page.getByRole("heading", { name: /^Học sinh trong đợt/ })).toHaveCount(0);

  // The period filter offers months only.
  await page.getByRole("combobox", { name: "Kỳ thu" }).click();
  await expect(page.getByRole("option", { name: "Mọi kỳ" })).toBeVisible();
  await expect(page.getByRole("option", { name: new RegExp(className) })).toHaveCount(0);
  await expect(page.getByRole("option", { name: /Đợt \d+/ })).toHaveCount(0);
  await page.keyboard.press("Escape");

  // Whatever the list holds is month money: no cycle row, not even this run's overdue one.
  const table = page.getByRole("region", { name: "Bảng phiếu học phí" });
  const empty = page.getByText("Không có phiếu nào còn nợ.");
  await expect(table.or(empty)).toBeVisible();
  await expect(table.getByText(/^Đợt \d+$/)).toHaveCount(0);

  await page.getByRole("searchbox", { name: "Tìm theo tên hoặc số điện thoại" }).fill(student.name);
  await expect(page).toHaveURL(/[?&]q=/);
  await expect(empty).toBeVisible();
});

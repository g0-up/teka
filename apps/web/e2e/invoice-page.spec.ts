import { expect, test, type Page } from "@playwright/test";

import { loginAsOwner } from "./helpers/auth.js";
import {
  addDaysIso,
  emptyCreatedRows,
  mondayAtLeastDaysAhead,
  ownerApi,
  postJson,
  removeCreatedRows,
  type OwnerApi,
} from "./helpers/tuition.js";

// Dev-only seed: Cô Lan owns the center and teaches the seeded classes, whose
// sessions span the previous and the current month. The billing spec closes
// the current month earlier in the run, so the month flow works on the
// previous month, which nothing closes. Every row this spec adds carries the
// run suffix and is removed after each test.
const RUN_SUFFIX = Date.now().toString(36).toUpperCase();
const CHARGE_NAME = `E2E phí ${RUN_SUFFIX}`;
const CHARGE_AMOUNT = 50000;

const MOBILE_VIEWPORT = { width: 390, height: 844 };

const created = emptyCreatedRows();
/** Month invoices this run added a charge to, so cleanup can take it back off. */
const touchedInvoiceIds = new Set<string>();

interface InvoiceRow {
  id: string;
  reason: string;
}

/** Drops this run's charges from the month invoices it touched (still drafts, so they are deleted). */
async function removeRunCharges(api: OwnerApi): Promise<string[]> {
  const failures: string[] = [];
  for (const invoiceId of touchedInvoiceIds) {
    const response = await api.request.get(`/api/v1/invoices/${invoiceId}`, {
      headers: api.headers,
    });
    if (response.status() === 404) continue;
    if (!response.ok()) {
      failures.push(`invoice ${invoiceId}: ${response.status()} ${await response.text()}`);
      continue;
    }
    const body = (await response.json()) as {
      data: { adjustments: { other_charge: InvoiceRow[] } };
    };
    for (const row of body.data.adjustments.other_charge) {
      if (row.reason !== CHARGE_NAME) continue;
      const removed = await api.request.delete(
        `/api/v1/invoices/${invoiceId}/adjustments/${row.id}`,
        { headers: api.headers },
      );
      if (!removed.ok()) {
        failures.push(`charge ${row.id}: ${removed.status()} ${await removed.text()}`);
      }
    }
  }
  touchedInvoiceIds.clear();
  return failures;
}

test.afterEach(async ({ request }) => {
  const api = await ownerApi(request);
  const failures = [...(await removeRunCharges(api)), ...(await removeCreatedRows(api, created))];
  expect(failures, "cleanup left rows behind").toEqual([]);
});

/** The previous calendar month's period for the owner, opened if it is not yet. */
async function previousMonthPeriodId(api: OwnerApi): Promise<string> {
  const today = new Date();
  const previous = new Date(today.getFullYear(), today.getMonth() - 1, 1);
  const period = await postJson<{ id: string; status: string }>(api, "/api/v1/billing-periods", {
    year: previous.getFullYear(),
    month: previous.getMonth() + 1,
  });
  expect(period.status, "the previous month must still be open").toBe("open");
  return period.id;
}

function moneyValue(text: string | null): number {
  return Number((text ?? "").replace(/[^\d]/g, ""));
}

/** "Chốt sổ" → "Mở phiếu" on the first student, then a catalog-free charge changes the total. */
async function addChargeFromReview(page: Page, periodId: string) {
  await page.goto(`/billing/${periodId}`);
  const openInvoice = page
    .getByRole("link", { name: /^Mở phiếu / })
    .filter({ visible: true })
    .first();
  await expect(openInvoice).toBeVisible();
  await openInvoice.click();
  await expect(page).toHaveURL(/\/invoices\/[0-9a-f-]{36}$/);
  touchedInvoiceIds.add(new URL(page.url()).pathname.split("/").pop() ?? "");

  await expect(page.getByRole("heading", { level: 1, name: "Phiếu học phí" })).toBeVisible();
  await expect(page.getByRole("link", { name: "Quay lại Chốt sổ" })).toBeVisible();
  const total = page.getByTestId("invoice-total-due");
  await expect(total).toBeVisible();
  const before = moneyValue(await total.textContent());

  await page.getByRole("button", { name: "+ Khoản khác…" }).click();
  const form = page.getByRole("form", { name: "Thêm khoản khác" });
  await form.getByLabel("Tên khoản").fill(CHARGE_NAME);
  await form.getByLabel("Số tiền (₫)").fill(String(CHARGE_AMOUNT));
  await form.getByRole("button", { name: "Thêm" }).click();

  await expect(page.getByText(CHARGE_NAME)).toBeVisible();
  await expect.poll(async () => moneyValue(await total.textContent())).toBe(before + CHARGE_AMOUNT);
}

test("month invoice: “Chốt sổ” opens the invoice and a new charge moves the total (desktop)", async ({
  page,
  request,
}) => {
  const periodId = await previousMonthPeriodId(await ownerApi(request));
  await loginAsOwner(page);
  await addChargeFromReview(page, periodId);
  // A month invoice has no issue step.
  await expect(page.getByRole("list", { name: "Các bước phát hành phiếu" })).toHaveCount(0);
});

test("month invoice: the mobile card list opens the invoice and a new charge moves the total", async ({
  page,
  request,
}) => {
  await page.setViewportSize(MOBILE_VIEWPORT);
  const periodId = await previousMonthPeriodId(await ownerApi(request));
  await loginAsOwner(page);
  await addChargeFromReview(page, periodId);
});

test("cycle invoice: compose a charge and a discount, check the message, reach the issue step", async ({
  page,
  request,
}) => {
  const start = mondayAtLeastDaysAhead(21);
  const className = `Lớp phiếu e2e ${RUN_SUFFIX}`;
  const student = `E2E Học sinh phiếu ${RUN_SUFFIX}`;
  const contactName = `E2E Phụ huynh phiếu ${RUN_SUFFIX}`;

  const api = await ownerApi(request);
  const klass = await postJson<{ id: string }>(api, "/api/v1/classes", {
    name: className,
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
    full_name: contactName,
    phone: `09${String(Date.now()).slice(-8)}`,
  });
  created.contactIds.push(contact.id);
  const enrolled = await postJson<{ id: string }>(api, "/api/v1/students", {
    full_name: student,
    contact_id: contact.id,
  });
  created.studentIds.push(enrolled.id);
  await postJson(api, "/api/v1/enrollments", {
    student_id: enrolled.id,
    class_id: klass.id,
    started_on: start,
  });

  await loginAsOwner(page);
  await page.goto(`/classes/${klass.id}?tab=tuition`);

  // Cycle mode, eight sessions; Đợt 1 drafts one invoice: 8 × 150.000 ₫.
  const config = page.getByRole("region", { name: "Học phí của lớp" });
  await config.getByRole("radio", { name: /Theo đợt · thu trước/ }).check();
  await config.getByLabel("Số buổi mỗi đợt").fill("8");
  await config.getByRole("button", { name: "Lưu cấu hình" }).click();
  await page
    .getByRole("navigation", { name: "Luồng thu học phí của lớp" })
    .getByRole("button", { name: "Mở Đợt 1" })
    .click();
  await page
    .getByRole("dialog", { name: `Mở Đợt 1 · ${className}` })
    .getByRole("button", { name: "Mở đợt và tạo hoá đơn nháp" })
    .click();
  await page.getByRole("link", { name: `Mở hoá đơn của ${student}` }).click();
  await expect(page).toHaveURL(/\/invoices\/[0-9a-f-]{36}$/);

  // Step 1: compose.
  const steps = page.getByRole("list", { name: "Các bước phát hành phiếu" });
  await expect(steps.locator('[aria-current="step"]')).toContainText("Soạn phiếu");
  const total = page.getByTestId("invoice-total-due");
  await expect.poll(async () => moneyValue(await total.textContent())).toBe(1200000);
  await page.getByLabel("Hạn nộp").fill(addDaysIso(start, 7));

  await page.getByRole("button", { name: "+ Khoản khác…" }).click();
  const charge = page.getByRole("form", { name: "Thêm khoản khác" });
  await charge.getByLabel("Tên khoản").fill(CHARGE_NAME);
  await charge.getByLabel("Số tiền (₫)").fill("100000");
  await charge.getByRole("button", { name: "Thêm" }).click();
  await expect.poll(async () => moneyValue(await total.textContent())).toBe(1300000);

  await page.getByRole("button", { name: "+ Thêm khoản giảm" }).click();
  const discount = page.getByRole("form", { name: "Thêm khoản giảm" });
  await discount.getByLabel("Số tiền giảm (₫)").fill("50000");
  await discount.getByLabel("Lý do giảm (bắt buộc)").fill("Anh chị em cùng học");
  await discount.getByRole("button", { name: "Thêm khoản giảm" }).click();
  await expect.poll(async () => moneyValue(await total.textContent())).toBe(1250000);

  // Step 2: the message the contact receives, rendered by the API.
  await page.getByRole("button", { name: "Tiếp: kiểm tra tin nhắn" }).click();
  const message = page.getByTestId("message-preview-text");
  await expect(message).toContainText(CHARGE_NAME);
  await expect(message).toContainText(/Tổng cần đóng: 1\.250\.000/);

  // Step 3: the checklist agrees with the invoice and the confirmation unlocks the send.
  await page.getByRole("button", { name: "Tiếp: phát hành và gửi" }).click();
  const checklist = page.getByRole("list", { name: "Kiểm tra trước khi phát hành" });
  await expect(checklist).toContainText("Có đủ 2 khoản thu và 1 khoản giảm trong tin");
  await expect(checklist).toContainText(/Tổng trong tin khớp phiếu: 1\.250\.000/);
  const issueAndSend = page.getByRole("button", { name: "Phát hành và gửi" });
  await expect(issueAndSend).toBeDisabled();
  await page.getByLabel("Tôi đã kiểm tra số tiền và nội dung tin").check();
  await expect(issueAndSend).toBeEnabled();
  await expect(page.getByRole("button", { name: "Chỉ phát hành" })).toBeEnabled();

  // An issued invoice keeps its cycle for good (a cycle is deletable only
  // while all its invoices are drafts), so the run discards the draft instead
  // and leaves nothing behind; issuing itself is covered by the page's tests.
  await page.getByRole("button", { name: "← Quay lại" }).click();
  await page.getByRole("button", { name: "← Quay lại sửa phiếu" }).click();
  await page.getByRole("button", { name: "Xoá phiếu nháp" }).click();
  await page.getByRole("dialog").getByRole("button", { name: "Xoá phiếu nháp" }).click();
  await expect(page).toHaveURL(new RegExp(`/classes/${klass.id}\\?tab=tuition$`));
});

import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { useAuthStore } from "@/features/auth";
import { API_URL, fail, ok } from "@/test/msw/handlers";
import { server } from "@/test/msw/server";
import { pickOption } from "@/test/pick-option";
import { renderWithProviders, signInAs, testPrimaryTeacher } from "@/test/utils";
import { mockViewport } from "@/test/viewport";

import { InlinePaymentForm, type PaymentTarget } from "../components/inline-payment-form";
import {
  collectionsHandlers,
  contactCycleOwing,
  contactTwoChildrenOwing,
  cycleInvoiceOwing,
  cycleStudentOwing,
  getCollectionsRequestLog,
  hideCycleMoney,
  invoiceStudentD1,
  invoiceStudentD2,
  resetCollectionsStore,
} from "./collections-handlers";

const cycleTarget: PaymentTarget = {
  invoiceId: cycleInvoiceOwing,
  label: `${cycleStudentOwing} · Đợt 2`,
  outstanding: 1_200_000,
};

function renderFamilyForm() {
  signInAs(testPrimaryTeacher);
  return renderWithProviders(
    <InlinePaymentForm
      contactId={contactTwoChildrenOwing.id}
      contactName={contactTwoChildrenOwing.full_name}
      onClose={() => undefined}
    />,
  );
}

function renderTargetForm() {
  signInAs(testPrimaryTeacher);
  return renderWithProviders(
    <InlinePaymentForm
      contactId={contactCycleOwing.id}
      contactName={contactCycleOwing.full_name}
      target={cycleTarget}
      onClose={() => undefined}
    />,
  );
}

async function typeAmount(user: ReturnType<typeof userEvent.setup>, amount: string) {
  const input = screen.getByLabelText("Số tiền nhận (₫)");
  await user.click(input);
  await user.type(input, amount);
}

beforeEach(() => {
  mockViewport(1024);
  resetCollectionsStore();
  server.use(...collectionsHandlers);
});

afterEach(() => {
  vi.useRealTimers();
  useAuthStore.getState().clearSession();
});

describe("InlinePaymentForm", () => {
  it("defaults the received date to the local day in the early morning, while the UTC day lags behind", () => {
    // Only Date is faked so msw keeps its real timers.
    vi.useFakeTimers({ toFake: ["Date"] });
    vi.setSystemTime(new Date("2026-12-01T06:30:00+07:00"));
    renderFamilyForm();

    expect(screen.getByLabelText("Ngày nhận")).toHaveValue("2026-12-01");
  });

  it("refuses a received date after today", async () => {
    const user = userEvent.setup();
    vi.useFakeTimers({ toFake: ["Date"] });
    vi.setSystemTime(new Date("2026-12-01T10:00:00+07:00"));
    renderFamilyForm();

    await typeAmount(user, "100000");
    const date = screen.getByLabelText("Ngày nhận");
    await user.clear(date);
    await user.type(date, "2026-12-02");
    await user.click(screen.getByRole("button", { name: "Ghi nhận" }));

    expect(await screen.findByText("Ngày nhận không được sau hôm nay")).toBeInTheDocument();
    expect(getCollectionsRequestLog().payments).toHaveLength(0);
  });

  it("blocks the reallocation submit while the edited allocation sum mismatches the payment amount, and enables it once the sum matches again", async () => {
    const user = userEvent.setup();
    renderFamilyForm();

    await typeAmount(user, "950000");
    await user.click(screen.getByRole("button", { name: "Ghi nhận" }));

    // Both children's amounts show, prefilled by the server's oldest-first
    // split (500.000 / 450.000, one line per invoice — never merged into one).
    await screen.findByText(/Đã ghi nhận/);
    const firstAllocationInput = await waitFor(() => {
      const input = document.querySelector<HTMLInputElement>(`#allocation-${invoiceStudentD1}`);
      expect(input).not.toBeNull();
      return input!;
    });
    const secondAllocationInput = document.querySelector<HTMLInputElement>(
      `#allocation-${invoiceStudentD2}`,
    )!;

    await user.clear(firstAllocationInput);
    await user.type(firstAllocationInput, "100000");

    // Mismatched sum (100.000 + 450.000 != 950.000): the correction button stays disabled.
    const submitButton = screen.getByRole("button", { name: "Cập nhật phân bổ" });
    expect(submitButton).toBeDisabled();

    // A different (but still valid, still non-default) split that sums back
    // to the payment amount re-enables the button.
    await user.clear(firstAllocationInput);
    await user.type(firstAllocationInput, "450000");
    await user.clear(secondAllocationInput);
    await user.type(secondAllocationInput, "500000");

    await waitFor(() => expect(submitButton).toBeEnabled());
    await user.click(submitButton);

    await waitFor(() => expect(screen.getByRole("button", { name: "Xong" })).toBeInTheDocument());
  });

  it("names the payment method combobox via the field label and flags it invalid on a server field error", async () => {
    const user = userEvent.setup();
    server.use(
      http.post(`${API_URL}/payments`, () =>
        HttpResponse.json(
          fail("VALIDATION_ERROR", "Hình thức không hợp lệ", { method: "Chọn hình thức" }),
          { status: 422 },
        ),
      ),
    );
    renderFamilyForm();

    const combobox = screen.getByRole("combobox", { name: "Cách nhận" });
    expect(combobox).not.toHaveAttribute("aria-invalid", "true");

    await typeAmount(user, "950000");
    await user.click(screen.getByRole("button", { name: "Ghi nhận" }));

    await waitFor(() => expect(combobox).toHaveAttribute("aria-invalid", "true"));
  });

  it("sends no target from a family row: the split is the server's oldest-first", async () => {
    const user = userEvent.setup();
    renderFamilyForm();

    expect(screen.queryByRole("combobox", { name: "Ghi vào" })).not.toBeInTheDocument();
    await typeAmount(user, "300000");
    await user.click(screen.getByRole("button", { name: "Ghi nhận" }));

    await screen.findByText(/Đã ghi nhận/);
    expect(getCollectionsRequestLog().payments[0]?.target_invoice_id).toBeUndefined();
  });
});

describe("InlinePaymentForm on one invoice", () => {
  it("aims the payment at the invoice and fills what it still owes", async () => {
    const user = userEvent.setup();
    renderTargetForm();

    const form = screen.getByRole("form", { name: `Ghi nhận khoản thu cho ${cycleTarget.label}` });
    expect(within(form).getByRole("combobox", { name: "Ghi vào" })).toHaveAttribute(
      "data-value",
      cycleInvoiceOwing,
    );
    expect(
      within(form).getByText(
        /ghi vào Võ Minh Quân · Đợt 2 trước; chỉ phần dư mới trả sang phiếu khác/,
      ),
    ).toBeInTheDocument();
    await user.click(within(form).getByRole("button", { name: "Điền số còn nợ" }));
    expect(screen.getByLabelText("Số tiền nhận (₫)")).toHaveValue("1.200.000");
    await user.click(within(form).getByRole("button", { name: "Ghi nhận" }));

    expect(await screen.findByText(/Đã ghi nhận/)).toBeInTheDocument();
    expect(getCollectionsRequestLog().payments[0]).toMatchObject({
      amount: 1_200_000,
      target_invoice_id: cycleInvoiceOwing,
    });
  });

  it("can drop the target and leave the split to the oldest-first order", async () => {
    const user = userEvent.setup();
    renderTargetForm();

    await pickOption(user, screen, "Ghi vào", "Không gắn phiếu (tự phân bổ theo thứ tự)");
    expect(
      screen.getByText(
        "Tiền trả cho phiếu cũ nhất của phụ huynh trước, cả phiếu tháng lẫn phiếu đợt.",
      ),
    ).toBeInTheDocument();
    await typeAmount(user, "200000");
    await user.click(screen.getByRole("button", { name: "Ghi nhận" }));

    await screen.findByText(/Đã ghi nhận/);
    expect(getCollectionsRequestLog().payments[0]?.target_invoice_id).toBeUndefined();
  });

  it("leaves out the figures of an invoice the caller may not read instead of showing zero", async () => {
    hideCycleMoney();
    const user = userEvent.setup();
    renderTargetForm();

    await typeAmount(user, "200000");
    await user.click(screen.getByRole("button", { name: "Ghi nhận" }));

    expect(await screen.findByText(/Đã ghi nhận/)).toBeInTheDocument();
    expect(screen.getByText(cycleStudentOwing, { exact: false })).toBeInTheDocument();
    expect(screen.queryByText(/còn nợ/)).not.toBeInTheDocument();
    expect(screen.queryByText("đã đóng đủ")).not.toBeInTheDocument();
  });

  it("shows the server's refusal of a target that is not the contact's on the target field", async () => {
    const user = userEvent.setup();
    server.use(
      http.post(`${API_URL}/payments`, () =>
        HttpResponse.json(
          fail("VALIDATION_ERROR", "invalid target", {
            target_invoice_id: "Phiếu không thuộc phụ huynh này",
          }),
          { status: 422 },
        ),
      ),
    );
    renderTargetForm();

    await typeAmount(user, "200000");
    await user.click(screen.getByRole("button", { name: "Ghi nhận" }));

    expect(await screen.findByText("Phiếu không thuộc phụ huynh này")).toBeInTheDocument();
    expect(screen.getByRole("combobox", { name: "Ghi vào" })).toHaveAttribute(
      "aria-invalid",
      "true",
    );
  });

  it("reads the payment back as recorded when the server answers 201", async () => {
    server.use(
      http.post(`${API_URL}/payments`, async ({ request }) => {
        const body = (await request.json()) as { amount: number };
        return HttpResponse.json(
          ok({
            id: "payment-x",
            contact_id: contactCycleOwing.id,
            kind: "receipt",
            amount: body.amount,
            method: "cash",
            received_on: "2026-12-10",
            reference_code: null,
            note: null,
            reverses_payment_id: null,
            reversed_at: null,
            target_invoice_id: cycleInvoiceOwing,
            allocations: [],
            unallocated_amount: body.amount,
            created_at: "2026-12-10T08:00:00Z",
          }),
          { status: 201 },
        );
      }),
    );
    const user = userEvent.setup();
    renderTargetForm();

    await typeAmount(user, "200000");
    await user.click(screen.getByRole("button", { name: "Ghi nhận" }));

    expect(
      await screen.findByText(/chưa vào phiếu nào; số này tự trừ vào khoản phải đóng kế tiếp/),
    ).toBeInTheDocument();
  });
});

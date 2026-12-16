import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { afterEach, beforeEach, describe, expect, it } from "vitest";

import { useAuthStore } from "@/features/auth";
import { formatMoney } from "@/lib/utils";
import { API_URL, ok } from "@/test/msw/handlers";
import { server } from "@/test/msw/server";
import { renderWithProviders, signInAs, testPrimaryTeacher } from "@/test/utils";

import { PaymentHistory } from "../components/payment-history";
import {
  collectionsHandlers,
  contactCycleOwing,
  contactTwoChildrenOwing,
  cycleInvoiceOwing,
  getCollectionsRequestLog,
  getCycleInvoice,
  invoiceStudentD1,
  invoiceStudentD2,
  refundCycleInvoice,
  resetCollectionsStore,
  seedPayment,
} from "./collections-handlers";

/**
 * Money as a text query sees it: the DOM text is whitespace-normalised, the
 * matcher is not. Accessible names keep the no-break space, so they use formatMoney.
 */
function moneyText(amount: number): string {
  return formatMoney(amount).replace(/\s/g, " ");
}

function signInAsMember(permissions: string[]) {
  server.use(
    http.get(`${API_URL}/centers/me`, () =>
      HttpResponse.json(ok({ center_name: "Trung Tâm Bình Minh", permissions })),
    ),
  );
}

function renderHistory() {
  signInAs(testPrimaryTeacher);
  return renderWithProviders(
    <PaymentHistory invoiceId={invoiceStudentD1} contactName={contactTwoChildrenOwing.full_name} />,
  );
}

/** 950.000 split oldest-first: 500.000 to D1, 450.000 to D2. */
function seedSplitPayment() {
  return seedPayment({
    contact_id: contactTwoChildrenOwing.id,
    amount: 950_000,
    method: "transfer",
    received_on: "2026-12-10",
    reference_code: "CK-1210",
  });
}

beforeEach(() => {
  resetCollectionsStore();
  server.use(...collectionsHandlers);
});

afterEach(() => {
  useAuthStore.getState().clearSession();
});

describe("PaymentHistory", () => {
  it("lists what went into the invoice with who recorded it", async () => {
    seedSplitPayment();
    renderHistory();

    const history = await screen.findByRole("region", { name: "Lịch sử thu" });

    expect(await within(history).findByText(`Khoản thu ${moneyText(500_000)}`)).toBeInTheDocument();
    expect(
      within(history).getByText(/10\/12\/2026 · .* · ghi bởi Cô Lan · CK-1210/),
    ).toBeInTheDocument();
  });

  it("says so when nothing was collected yet", async () => {
    renderHistory();

    expect(await screen.findByText("Chưa có khoản thu nào.")).toBeInTheDocument();
  });

  it("does not ask for the list without payments.list", async () => {
    let asked = false;
    server.use(
      http.get(`${API_URL}/invoices/:id/payments`, () => {
        asked = true;
        return HttpResponse.json(ok({ items: [] }));
      }),
    );
    signInAsMember(["billing.read"]);
    renderHistory();

    expect(await screen.findByText("Bạn chưa có quyền xem các khoản đã thu.")).toBeInTheDocument();
    expect(asked).toBe(false);
  });

  it("shows the list but neither action to a member who may only list", async () => {
    seedSplitPayment();
    signInAsMember(["billing.read", "payments.list"]);
    renderHistory();

    await screen.findByText(`Khoản thu ${moneyText(500_000)}`);
    expect(screen.queryByRole("button", { name: /^Đảo bút toán/ })).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: /^Phân bổ lại/ })).not.toBeInTheDocument();
  });

  it("moves a split payment between the parent's invoices", async () => {
    const user = userEvent.setup();
    seedSplitPayment();
    renderHistory();

    await user.click(
      await screen.findByRole("button", {
        name: `Phân bổ lại ${formatMoney(500_000)} ngày 10/12/2026`,
      }),
    );
    expect(
      await screen.findByText(
        (_, element) =>
          element?.tagName === "P" &&
          element.textContent ===
            `Khoản thu ${formatMoney(950_000)} từ ${contactTwoChildrenOwing.full_name}.`,
      ),
    ).toBeInTheDocument();
    const first = await waitFor(() => {
      const input = document.querySelector<HTMLInputElement>(`#allocation-${invoiceStudentD1}`);
      expect(input).not.toBeNull();
      return input!;
    });
    const second = document.querySelector<HTMLInputElement>(`#allocation-${invoiceStudentD2}`)!;
    await user.clear(first);
    await user.type(first, "450000");
    await user.clear(second);
    await user.type(second, "500000");
    await user.click(screen.getByRole("button", { name: "Cập nhật phân bổ" }));

    expect(
      await screen.findByText(`Khoản thu ${moneyText(450_000)}`, undefined, { timeout: 3000 }),
    ).toBeInTheDocument();
  });

  it("refuses a reversal without a reason and keeps the payment", async () => {
    const user = userEvent.setup();
    seedSplitPayment();
    renderHistory();

    await user.click(
      await screen.findByRole("button", {
        name: `Đảo bút toán ${formatMoney(500_000)} ngày 10/12/2026`,
      }),
    );
    const dialog = screen.getByRole("dialog", { name: "Đảo bút toán" });
    await user.type(within(dialog).getByLabelText("Lý do đảo (bắt buộc)"), "ab");
    await user.click(within(dialog).getByRole("button", { name: `Đảo ${formatMoney(500_000)}` }));

    expect(await within(dialog).findByText("Lý do phải có ít nhất 3 ký tự")).toBeInTheDocument();
    expect(getCollectionsRequestLog().reversals).toHaveLength(0);
  });

  it("shows the API's refusal of a payment already reversed elsewhere", async () => {
    const user = userEvent.setup();
    const payment = seedSplitPayment();
    renderHistory();

    await user.click(
      await screen.findByRole("button", {
        name: `Đảo bút toán ${formatMoney(500_000)} ngày 10/12/2026`,
      }),
    );
    // Someone else reverses it in the meantime.
    await fetch(`${API_URL}/payments/${payment.id}/reverse`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ reason: "ghi nhầm phụ huynh" }),
    });
    const dialog = screen.getByRole("dialog", { name: "Đảo bút toán" });
    await user.type(within(dialog).getByLabelText("Lý do đảo (bắt buộc)"), "ghi trùng");
    await user.click(within(dialog).getByRole("button", { name: `Đảo ${formatMoney(500_000)}` }));

    expect(
      await within(dialog).findByText("Khoản thu này đã được đảo, hoặc chính nó là bút toán đảo."),
    ).toBeInTheDocument();
    expect(getCollectionsRequestLog().reversals).toHaveLength(1);
  });
});

describe("PaymentHistory — a refunded cycle invoice", () => {
  /** The parent paid the whole cycle, then 300.000 went back as a refund payout. */
  function seedRefundedInvoice() {
    seedPayment({
      contact_id: contactCycleOwing.id,
      amount: 1_200_000,
      method: "cash",
      received_on: "2026-12-10",
      target_invoice_id: cycleInvoiceOwing,
    });
    refundCycleInvoice(cycleInvoiceOwing, 300_000);
  }

  function renderRefundedHistory() {
    signInAs(testPrimaryTeacher);
    return renderWithProviders(
      <PaymentHistory invoiceId={cycleInvoiceOwing} contactName={contactCycleOwing.full_name} />,
    );
  }

  it("reads the payout as “Hoàn tiền” going out, with no reallocation", async () => {
    seedRefundedInvoice();
    renderRefundedHistory();

    const history = await screen.findByRole("region", { name: "Lịch sử thu" });
    expect(
      await within(history).findByText(`Hoàn tiền ${moneyText(-300_000)}`),
    ).toBeInTheDocument();
    expect(within(history).getByText(`Khoản thu ${moneyText(1_200_000)}`)).toBeInTheDocument();
    expect(
      within(history).getByRole("button", {
        name: `Đảo khoản hoàn tiền ${formatMoney(300_000)} ngày 17/12/2026`,
      }),
    ).toBeInTheDocument();
    expect(
      within(history).queryByRole("button", {
        name: `Phân bổ lại ${formatMoney(300_000)} ngày 17/12/2026`,
      }),
    ).toBeNull();
    expect(within(history).queryByRole("button", { name: /Phân bổ lại -/ })).toBeNull();
  });

  it("refuses to reverse the receipt while the payout stands, saying to reverse the payout first", async () => {
    const user = userEvent.setup();
    seedRefundedInvoice();
    renderRefundedHistory();

    await user.click(
      await screen.findByRole("button", {
        name: `Đảo bút toán ${formatMoney(1_200_000)} ngày 10/12/2026`,
      }),
    );
    const dialog = screen.getByRole("dialog", { name: "Đảo bút toán" });
    await user.type(within(dialog).getByLabelText("Lý do đảo (bắt buộc)"), "ghi nhầm phụ huynh");
    await user.click(within(dialog).getByRole("button", { name: `Đảo ${formatMoney(1_200_000)}` }));

    expect(
      await within(dialog).findByText(
        "Một khoản hoàn tiền đang dựa vào khoản thu này. Đảo khoản hoàn tiền trước rồi mới đảo khoản thu.",
      ),
    ).toBeInTheDocument();
    expect(getCollectionsRequestLog().reversals).toHaveLength(0);
  });

  it("reverses the payout, putting the money back on the invoice", async () => {
    const user = userEvent.setup();
    seedRefundedInvoice();
    renderRefundedHistory();
    expect(getCycleInvoice(cycleInvoiceOwing)?.paid_amount).toBe(900_000);

    await user.click(
      await screen.findByRole("button", {
        name: `Đảo khoản hoàn tiền ${formatMoney(300_000)} ngày 17/12/2026`,
      }),
    );
    const dialog = screen.getByRole("dialog", { name: "Đảo bút toán" });
    expect(
      within(dialog).getByText(/tiền coi như về lại trung tâm, dòng giảm trên phiếu giữ nguyên\.$/),
    ).toBeInTheDocument();
    await user.type(within(dialog).getByLabelText("Lý do đảo (bắt buộc)"), "phụ huynh chưa nhận");
    await user.click(within(dialog).getByRole("button", { name: `Đảo ${formatMoney(300_000)}` }));

    const history = screen.getByRole("region", { name: "Lịch sử thu" });
    expect(
      await within(history).findByText(`Đảo hoàn tiền ${moneyText(300_000)}`),
    ).toBeInTheDocument();
    expect(getCollectionsRequestLog().reversals).toHaveLength(1);
    expect(getCycleInvoice(cycleInvoiceOwing)?.paid_amount).toBe(1_200_000);
  });
});

import { fireEvent, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { afterEach, beforeEach, describe, expect, it } from "vitest";

import { useAuthStore } from "@/features/auth";
import { addDaysIso, localTodayIso } from "@/lib/utils";
import { API_URL, ok } from "@/test/msw/handlers";
import { server } from "@/test/msw/server";
import { renderWithProviders, signInAs, testPrimaryTeacher } from "@/test/utils";

import { InvoicePage } from "../pages/invoice-page";
import {
  billingHandlers,
  fixtureCycleClassId,
  INVOICE_CYCLE_CHANGED,
  INVOICE_CYCLE_DRAFT,
  INVOICE_CYCLE_ISSUED,
  INVOICE_CYCLE_PAID,
  INVOICE_CYCLE_REFUNDED,
  INVOICE_CYCLE_ZERO,
  INVOICE_MONTHLY,
  invoiceExists,
  REFUND_ID,
  refundRecordOf,
  resetBillingStore,
  seedDraftWithoutDueDate,
  seedInvoiceViewer,
  seedNoticeSendFails,
  seedNoticeTooLong,
  seedRefundPayoutReversed,
} from "./billing-handlers";

const CENTER_NAME = "Trung Tâm Bình Minh";

function serveMember(permissions: string[]) {
  server.use(
    http.get(`${API_URL}/centers/me`, () =>
      HttpResponse.json(ok({ center_name: CENTER_NAME, permissions })),
    ),
  );
}

function renderInvoice(invoiceId: string) {
  signInAs(testPrimaryTeacher);
  return renderWithProviders(<InvoicePage />, {
    route: `/invoices/${invoiceId}`,
    path: "/invoices/:invoiceId",
    extraRoutes: [
      { path: "/classes/:id", element: <p>Trang lớp</p> },
      { path: "/billing/:periodId", element: <p>Trang chốt sổ</p> },
    ],
  });
}

async function totalDue() {
  return (await screen.findByTestId("invoice-total-due")).textContent ?? "";
}

/** Text with non-breaking spaces folded, as `formatMoney` writes them. */
function plain(text: string): string {
  return text.replace(/\s+/g, " ");
}

async function expectTotal(amount: string) {
  await waitFor(async () => expect(plain(await totalDue())).toBe(amount));
}

beforeEach(() => {
  resetBillingStore();
  server.use(...billingHandlers);
});

afterEach(() => {
  useAuthStore.getState().clearSession();
});

describe("InvoicePage — owner, draft cycle invoice", () => {
  it("composes the invoice in the first of three steps, with the tuition line read-only", async () => {
    renderInvoice(INVOICE_CYCLE_DRAFT);

    expect(
      await screen.findByRole("heading", { level: 1, name: "Phiếu học phí" }),
    ).toBeInTheDocument();
    const steps = screen.getByRole("list", { name: "Các bước phát hành phiếu" });
    expect(within(steps).getByText("Soạn phiếu").closest("li")).toHaveAttribute(
      "aria-current",
      "step",
    );
    expect(screen.getByText("Học phí Đợt 2")).toBeInTheDocument();
    expect(screen.getByText(/8 buổi × 250.000/)).toBeInTheDocument();
    // The tuition line has no remove action; only added rows do.
    expect(screen.queryByRole("button", { name: /^Bỏ / })).toBeNull();
    await expectTotal("2.000.000 ₫");
    expect(screen.getByLabelText("Hạn nộp")).toHaveValue(addDaysIso(localTodayIso(), 7));
  });

  it("adds a catalog charge with an edited quantity and a free-form charge, totals from the API", async () => {
    const user = userEvent.setup();
    renderInvoice(INVOICE_CYCLE_DRAFT);

    const quickAdd = await screen.findByRole("group", { name: "Thêm nhanh từ danh mục" });
    expect(within(quickAdd).getByRole("link", { name: "Quản lý danh mục" })).toHaveAttribute(
      "href",
      "/center#danh-muc-hoc-phi",
    );
    await user.click(await within(quickAdd).findByRole("button", { name: /Giáo trình/ }));
    const catalogForm = screen.getByRole("form", { name: "Thêm Giáo trình" });
    const quantity = within(catalogForm).getByLabelText("Số lượng");
    await user.clear(quantity);
    await user.type(quantity, "2");
    expect(plain(within(catalogForm).getByText(/Thành tiền/).textContent ?? "")).toContain(
      "300.000 ₫",
    );
    await user.click(within(catalogForm).getByRole("button", { name: "Thêm" }));
    await expectTotal("2.300.000 ₫");
    expect(screen.getByText(/2 × 150.000 ₫ · Từ danh mục/)).toBeInTheDocument();

    await user.click(within(quickAdd).getByRole("button", { name: "+ Khoản khác…" }));
    const freeForm = screen.getByRole("form", { name: "Thêm khoản khác" });
    await user.click(within(freeForm).getByRole("button", { name: "Thêm" }));
    expect(await within(freeForm).findByText("Nhập tên khoản")).toBeInTheDocument();
    await user.type(within(freeForm).getByLabelText("Tên khoản"), "Phí thi thử");
    await user.type(within(freeForm).getByLabelText("Số tiền (₫)"), "100000");
    await user.click(within(freeForm).getByRole("button", { name: "Thêm" }));
    await expectTotal("2.400.000 ₫");
    expect(screen.getByText(/1 × 100.000 ₫ · Khoản tự nhập/)).toBeInTheDocument();
  });

  it("requires a reason on a discount and shows the API's bound when it would go below zero", async () => {
    const user = userEvent.setup();
    renderInvoice(INVOICE_CYCLE_DRAFT);

    expect(await screen.findByText("Chưa có khoản giảm.")).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "+ Thêm khoản giảm" }));
    const form = screen.getByRole("form", { name: "Thêm khoản giảm" });
    await user.type(within(form).getByLabelText("Số tiền giảm (₫)"), "2500000");
    await user.click(within(form).getByRole("button", { name: "Thêm khoản giảm" }));
    expect(await within(form).findByText("Lý do phải có ít nhất 3 ký tự")).toBeInTheDocument();

    await user.type(within(form).getByLabelText("Lý do giảm (bắt buộc)"), "Học sinh cũ quay lại");
    await user.click(within(form).getByRole("button", { name: "Thêm khoản giảm" }));
    const bound = await within(form).findByText(/Chỉ giảm được tối đa/);
    expect(plain(bound.textContent ?? "")).toBe(
      "Khoản này làm tổng phiếu xuống dưới 0. Chỉ giảm được tối đa 2.000.000 ₫.",
    );

    const amount = within(form).getByLabelText("Số tiền giảm (₫)");
    await user.clear(amount);
    await user.type(amount, "300000");
    await user.click(within(form).getByRole("button", { name: "Thêm khoản giảm" }));
    await expectTotal("1.700.000 ₫");
    expect(screen.getByText("Học sinh cũ quay lại")).toBeInTheDocument();
  });

  it("drops a draft row outright when it is removed", async () => {
    const user = userEvent.setup();
    renderInvoice(INVOICE_CYCLE_DRAFT);

    await user.click(await screen.findByRole("button", { name: /Giáo trình/ }));
    await user.click(screen.getByRole("button", { name: "Thêm" }));
    await expectTotal("2.150.000 ₫");

    await user.click(screen.getByRole("button", { name: "Bỏ Giáo trình" }));
    await expectTotal("2.000.000 ₫");
    expect(screen.queryByText("Dòng ngược dấu sau phát hành")).toBeNull();
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("checks the message, then issues and leaves a copy-paste notice to mark sent", async () => {
    const user = userEvent.setup();
    renderInvoice(INVOICE_CYCLE_DRAFT);

    await user.click(await screen.findByRole("button", { name: "Tiếp: kiểm tra tin nhắn" }));
    const text = await screen.findByTestId("message-preview-text");
    expect(text).toHaveTextContent("Kính gửi phụ huynh em Phạm Gia Huy");
    expect(screen.getByText(/Phụ huynh sẽ nhận · Phạm Thị Lan/)).toBeInTheDocument();
    expect(screen.getByText(/\/ 640 ký tự/)).toBeInTheDocument();

    await user.click(screen.getByRole("button", { name: "Tiếp: phát hành và gửi" }));
    const checklist = await screen.findByRole("list", { name: "Kiểm tra trước khi phát hành" });
    expect(
      within(checklist).getByText("Có đủ 1 khoản thu và 0 khoản giảm trong tin"),
    ).toBeInTheDocument();
    expect(plain(within(checklist).getByText(/Tổng trong tin khớp phiếu/).textContent ?? "")).toBe(
      "Tổng trong tin khớp phiếu: 2.000.000 ₫",
    );
    const issueAndSend = screen.getByRole("button", { name: "Phát hành và gửi" });
    expect(issueAndSend).toBeDisabled();
    expect(screen.getByRole("button", { name: "Chỉ phát hành" })).toBeDisabled();
    expect(screen.getByText("Tích ô xác nhận để bật nút “Phát hành và gửi”.")).toBeInTheDocument();

    await user.click(screen.getByLabelText("Tôi đã kiểm tra số tiền và nội dung tin"));
    expect(issueAndSend).toBeEnabled();
    await user.click(issueAndSend);

    // Issued: the page switches to the issued view with the notice to copy.
    expect(await screen.findByText("Chưa đóng")).toBeInTheDocument();
    expect(
      screen.getByText("Đã phát hành. Thêm hoặc bỏ khoản bây giờ sẽ tạo dòng điều chỉnh."),
    ).toBeInTheDocument();
    const manual = await screen.findByRole("region", { name: "Tin cần gửi tay" });
    expect(within(manual).getByText(/Kính gửi phụ huynh em Phạm Gia Huy/)).toBeInTheDocument();
    await user.click(within(manual).getByRole("button", { name: "Đánh dấu đã gửi" }));
    expect(await screen.findByText("Đã gửi thông báo cho Phạm Thị Lan.")).toBeInTheDocument();
    expect(within(manual).getByText("Đã gửi")).toBeInTheDocument();
  });

  it("sends through the owner's linked Zalo without a copy step", async () => {
    server.use(
      http.get(`${API_URL}/me/zalo`, () =>
        HttpResponse.json(ok({ linked: true, status: "linked", display_name: "Cô Lan" })),
      ),
    );
    const user = userEvent.setup();
    renderInvoice(INVOICE_CYCLE_DRAFT);

    await user.click(await screen.findByRole("button", { name: "Tiếp: kiểm tra tin nhắn" }));
    await user.click(await screen.findByRole("button", { name: "Tiếp: phát hành và gửi" }));
    expect(await screen.findByText("Gửi cho Phạm Thị Lan qua Zalo")).toBeInTheDocument();
    await user.click(screen.getByLabelText("Tôi đã kiểm tra số tiền và nội dung tin"));
    await user.click(screen.getByRole("button", { name: "Phát hành và gửi" }));

    expect(await screen.findByText("Đã gửi thông báo cho Phạm Thị Lan.")).toBeInTheDocument();
    expect(screen.queryByRole("region", { name: "Tin cần gửi tay" })).toBeNull();
  });

  it("issues only, leaving the invoice unsent with its send action", async () => {
    const user = userEvent.setup();
    renderInvoice(INVOICE_CYCLE_DRAFT);

    await user.click(await screen.findByRole("button", { name: "Tiếp: kiểm tra tin nhắn" }));
    await user.click(await screen.findByRole("button", { name: "Tiếp: phát hành và gửi" }));
    await user.click(await screen.findByLabelText("Tôi đã kiểm tra số tiền và nội dung tin"));
    await user.click(screen.getByRole("button", { name: "Chỉ phát hành" }));

    expect(await screen.findByText("Chưa gửi thông báo cho Phạm Thị Lan.")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Gửi thông báo" })).toBeEnabled();
  });

  it("stays on the issued view with “Gửi thông báo” when the send fails after the issue", async () => {
    seedNoticeSendFails();
    const user = userEvent.setup();
    renderInvoice(INVOICE_CYCLE_DRAFT);

    await user.click(await screen.findByRole("button", { name: "Tiếp: kiểm tra tin nhắn" }));
    await user.click(await screen.findByRole("button", { name: "Tiếp: phát hành và gửi" }));
    await user.click(await screen.findByLabelText("Tôi đã kiểm tra số tiền và nội dung tin"));
    await user.click(screen.getByRole("button", { name: "Phát hành và gửi" }));

    expect(
      await screen.findByText("Phiên Zalo đã hết hạn. Quét lại mã ở trang cá nhân rồi gửi lại."),
    ).toBeInTheDocument();
    expect(await screen.findByText("Chưa gửi thông báo cho Phạm Thị Lan.")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Gửi thông báo" })).toBeInTheDocument();
    expect(screen.queryByRole("list", { name: "Các bước phát hành phiếu" })).toBeNull();
  });

  it("blocks the next step while the message is too long, naming what to shorten", async () => {
    seedNoticeTooLong();
    const user = userEvent.setup();
    renderInvoice(INVOICE_CYCLE_DRAFT);

    await user.click(await screen.findByRole("button", { name: "Tiếp: kiểm tra tin nhắn" }));
    expect(await screen.findByText("Tin dài quá giới hạn")).toBeInTheDocument();
    expect(
      screen.getByText(/Rút gọn tên khoản dài nhất ở Bước 1: Phí thi thử tiếng Anh cấp độ quốc tế/),
    ).toBeInTheDocument();
    expect(
      screen.getByText("Đã rút dòng liên hệ, lời cảm ơn để vừa giới hạn. Dòng tiền giữ nguyên."),
    ).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Tiếp: phát hành và gửi" })).toBeDisabled();
  });

  it("keeps issue closed until a due date is set, then saves the date at once", async () => {
    seedDraftWithoutDueDate();
    const user = userEvent.setup();
    renderInvoice(INVOICE_CYCLE_DRAFT);

    await user.click(await screen.findByRole("button", { name: "Tiếp: kiểm tra tin nhắn" }));
    await user.click(await screen.findByRole("button", { name: "Tiếp: phát hành và gửi" }));
    expect(
      await screen.findByText("Chưa có hạn đóng: quay lại Bước 1 để đặt hạn trước khi phát hành"),
    ).toBeInTheDocument();
    await user.click(screen.getByLabelText("Tôi đã kiểm tra số tiền và nội dung tin"));
    expect(screen.getByRole("button", { name: "Phát hành và gửi" })).toBeDisabled();

    await user.click(screen.getByRole("button", { name: "← Quay lại" }));
    await user.click(await screen.findByRole("button", { name: "← Quay lại sửa phiếu" }));
    const due = addDaysIso(localTodayIso(), 10);
    fireEvent.change(await screen.findByLabelText("Hạn nộp"), { target: { value: due } });
    await waitFor(() => expect(screen.getByLabelText("Hạn nộp")).toHaveValue(due));

    await user.click(screen.getByRole("button", { name: "Tiếp: kiểm tra tin nhắn" }));
    await user.click(await screen.findByRole("button", { name: "Tiếp: phát hành và gửi" }));
    await user.click(await screen.findByLabelText("Tôi đã kiểm tra số tiền và nội dung tin"));
    await waitFor(() =>
      expect(screen.getByRole("button", { name: "Phát hành và gửi" })).toBeEnabled(),
    );
  });

  it("deletes the draft after confirmation and returns to the cycle on the class page", async () => {
    const user = userEvent.setup();
    const { router } = renderInvoice(INVOICE_CYCLE_DRAFT);

    await user.click(await screen.findByRole("button", { name: "Xoá phiếu nháp" }));
    const dialog = await screen.findByRole("dialog");
    expect(within(dialog).getByText("Xoá phiếu nháp?")).toBeInTheDocument();
    await user.click(within(dialog).getByRole("button", { name: "Xoá phiếu nháp" }));

    expect(await screen.findByText("Trang lớp")).toBeInTheDocument();
    expect(router.state.location.pathname).toBe(`/classes/${fixtureCycleClassId}`);
    expect(router.state.location.search).toBe("?tab=tuition");
    expect(invoiceExists(INVOICE_CYCLE_DRAFT)).toBe(false);
  });
});

describe("InvoicePage — issued cycle invoice", () => {
  it("shows lines, charges, discounts, payments, outstanding, due date and status", async () => {
    renderInvoice(INVOICE_CYCLE_ISSUED);

    expect(await screen.findByText("Đóng thiếu")).toBeInTheDocument();
    expect(screen.queryByRole("list", { name: "Các bước phát hành phiếu" })).toBeNull();
    expect(screen.getByText("Học phí Đợt 2")).toBeInTheDocument();
    expect(screen.getByText("Giáo trình")).toBeInTheDocument();
    expect(screen.getByText("Anh chị em cùng học")).toBeInTheDocument();
    await expectTotal("1.950.000 ₫");
    expect(plain(screen.getByText("Đã thu · còn lại").nextElementSibling?.textContent ?? "")).toBe(
      "500.000 ₫ · 1.450.000 ₫",
    );
    const payments = screen.getByRole("region", { name: "Khoản đã thu" });
    expect(await within(payments).findByText(/Chuyển khoản · ghi bởi Cô Lan/)).toBeInTheDocument();
    expect(
      within(payments).getByText(
        "Không xoá khoản thu hay khoản hoàn tiền; ghi sai thì đảo bút toán có lý do.",
      ),
    ).toBeInTheDocument();
    expect(screen.getByText("Đã gửi thông báo cho Vũ Thị Hoa.")).toBeInTheDocument();
  });

  it("adds a charge as a new row and removes one with an opposite-sign row, then offers the update notice", async () => {
    const user = userEvent.setup();
    renderInvoice(INVOICE_CYCLE_ISSUED);

    await user.click(await screen.findByRole("button", { name: "Bỏ Giáo trình" }));
    const dialog = await screen.findByRole("dialog");
    await user.click(within(dialog).getByRole("button", { name: "Thêm dòng ngược dấu" }));

    await expectTotal("1.800.000 ₫");
    expect(screen.getByText("Dòng ngược dấu sau phát hành")).toBeInTheDocument();
    expect(screen.getByText(/đã bỏ bằng dòng ngược dấu/)).toBeInTheDocument();
    // Neither the reversed row nor its reversal can be removed again.
    expect(screen.queryByRole("button", { name: "Bỏ Giáo trình" })).toBeNull();

    await user.click(screen.getByRole("button", { name: "+ Thêm khoản giảm" }));
    const form = screen.getByRole("form", { name: "Thêm khoản giảm" });
    await user.type(within(form).getByLabelText("Số tiền giảm (₫)"), "100000");
    await user.type(within(form).getByLabelText("Lý do giảm (bắt buộc)"), "Nghỉ ốm một buổi");
    await user.click(within(form).getByRole("button", { name: "Thêm khoản giảm" }));
    await expectTotal("1.700.000 ₫");

    expect(
      await screen.findByText("Phiếu đã đổi sau lần gửi trước. Gửi lại để phụ huynh nhận số mới."),
    ).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Gửi thông báo cập nhật" })).toBeInTheDocument();
  });

  it("refuses a discount that would take the total below what was paid, with the API's bound", async () => {
    const user = userEvent.setup();
    renderInvoice(INVOICE_CYCLE_ISSUED);

    await user.click(await screen.findByRole("button", { name: "+ Thêm khoản giảm" }));
    const form = screen.getByRole("form", { name: "Thêm khoản giảm" });
    await user.type(within(form).getByLabelText("Số tiền giảm (₫)"), "1500000");
    await user.type(within(form).getByLabelText("Lý do giảm (bắt buộc)"), "Giảm cả đợt");
    await user.click(within(form).getByRole("button", { name: "Thêm khoản giảm" }));

    const bound = await within(form).findByText(/Chỉ giảm được tối đa/);
    expect(plain(bound.textContent ?? "")).toBe(
      "Khoản này làm tổng phiếu dưới số đã thu. Chỉ giảm được tối đa 1.450.000 ₫.",
    );
  });

  it("sends the update notice when the invoice changed after the last send", async () => {
    const user = userEvent.setup();
    renderInvoice(INVOICE_CYCLE_CHANGED);

    await user.click(await screen.findByRole("button", { name: "Gửi thông báo cập nhật" }));
    const manual = await screen.findByRole("region", { name: "Tin cần gửi tay" });
    await user.click(within(manual).getByRole("button", { name: "Đánh dấu đã gửi" }));
    expect(await screen.findByText("Đã gửi thông báo cho Đỗ Văn Nam.")).toBeInTheDocument();
  });

  it("reverses a payment with a required reason", async () => {
    const user = userEvent.setup();
    renderInvoice(INVOICE_CYCLE_ISSUED);

    const payments = await screen.findByRole("region", { name: "Khoản đã thu" });
    await user.click(
      await within(payments).findByRole("button", { name: /^Đảo bút toán 500.000/ }),
    );
    const dialog = await screen.findByRole("dialog", { name: "Đảo bút toán" });
    const submit = within(dialog).getByRole("button", { name: /^Đảo 500.000/ });
    await user.click(submit);
    expect(await within(dialog).findByText("Lý do phải có ít nhất 3 ký tự")).toBeInTheDocument();

    await user.type(within(dialog).getByLabelText("Lý do đảo (bắt buộc)"), "Ghi nhầm phụ huynh");
    await user.click(submit);

    expect(await within(payments).findByText("Bút toán đảo")).toBeInTheDocument();
    expect(within(payments).getByText(/· đã đảo$/)).toBeInTheDocument();
    expect(within(payments).queryByRole("button", { name: /^Đảo bút toán/ })).toBeNull();
    expect(screen.getByText("Chưa đóng")).toBeInTheDocument();
  });

  it("offers no reversal without `payments.reverse`", async () => {
    serveMember(["billing.read", "billing.view_all", "payments.list"]);
    seedInvoiceViewer("view_all");
    renderInvoice(INVOICE_CYCLE_ISSUED);

    const payments = await screen.findByRole("region", { name: "Khoản đã thu" });
    expect(await within(payments).findByText(/Chuyển khoản/)).toBeInTheDocument();
    expect(within(payments).queryByRole("button", { name: /Đảo bút toán/ })).toBeNull();
  });

  it("offers no add buttons on a fully paid invoice and points new charges to the next cycle", async () => {
    renderInvoice(INVOICE_CYCLE_PAID);

    expect(await screen.findByText("Đã đóng đủ")).toBeInTheDocument();
    expect(
      screen.getByText("Phiếu đã đóng đủ: khoản thu mới ghi vào phiếu đợt sau."),
    ).toBeInTheDocument();
    expect(screen.queryByRole("group", { name: "Thêm nhanh từ danh mục" })).toBeNull();
    expect(screen.queryByRole("button", { name: "+ Thêm khoản giảm" })).toBeNull();
    expect(screen.queryByRole("button", { name: /^Bỏ / })).toBeNull();
  });

  it("reads “Không phải nộp” on an issued invoice with nothing to pay", async () => {
    renderInvoice(INVOICE_CYCLE_ZERO);

    expect(await screen.findByText("Không phải nộp")).toBeInTheDocument();
    expect(screen.queryByText("Chưa đóng")).toBeNull();
    expect(screen.queryByText("Đã đóng đủ")).toBeNull();
    await expectTotal("0 ₫");
  });
});

describe("InvoicePage — month invoice", () => {
  it("has no issue step and keeps charges, discounts and the plain signed adjustment", async () => {
    const user = userEvent.setup();
    renderInvoice(INVOICE_MONTHLY);

    expect(await screen.findByText("Học phí · Toán 6A")).toBeInTheDocument();
    expect(screen.queryByRole("list", { name: "Các bước phát hành phiếu" })).toBeNull();
    expect(screen.queryByRole("button", { name: /Phát hành/ })).toBeNull();
    expect(screen.queryByRole("button", { name: "Xoá phiếu nháp" })).toBeNull();
    expect(screen.getByRole("group", { name: "Thêm nhanh từ danh mục" })).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "+ Thêm khoản giảm" })).toBeInTheDocument();
    await expectTotal("960.000 ₫");

    await user.click(screen.getByRole("button", { name: "+ Điều chỉnh thủ công" }));
    const form = screen.getByRole("form", { name: "Điều chỉnh thủ công" });
    // jsdom's number input drops a typed leading minus, so set the value whole.
    fireEvent.change(within(form).getByLabelText("Số tiền điều chỉnh (đồng)"), {
      target: { value: "-60000" },
    });
    expect(plain(within(form).getByText(/Tổng mới/).textContent ?? "")).toBe("Tổng mới: 900.000 ₫");
    await user.type(within(form).getByLabelText("Lý do"), "Nghỉ lễ một buổi");
    await user.click(within(form).getByRole("button", { name: "Lưu điều chỉnh" }));

    await expectTotal("900.000 ₫");
    expect(screen.getByText("Nghỉ lễ một buổi")).toBeInTheDocument();
  });

  it("lets a teacher with `billing.adjust_invoice` edit their month invoice, without the catalog link", async () => {
    serveMember(["billing.read", "billing.adjust_invoice"]);
    seedInvoiceViewer("teacher");
    renderInvoice(INVOICE_MONTHLY);

    const quickAdd = await screen.findByRole("group", { name: "Thêm nhanh từ danh mục" });
    expect(within(quickAdd).queryByRole("link", { name: "Quản lý danh mục" })).toBeNull();
    expect(screen.getByRole("button", { name: "+ Điều chỉnh thủ công" })).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Quay lại Chốt sổ" })).toBeInTheDocument();
  });

  it("is read-only without `billing.adjust_invoice`", async () => {
    serveMember(["billing.read", "billing.view_all"]);
    seedInvoiceViewer("view_all");
    renderInvoice(INVOICE_MONTHLY);

    await expectTotal("960.000 ₫");
    expect(screen.queryByRole("group", { name: "Thêm nhanh từ danh mục" })).toBeNull();
    expect(screen.queryByRole("button", { name: "+ Thêm khoản giảm" })).toBeNull();
    expect(screen.queryByRole("button", { name: "+ Điều chỉnh thủ công" })).toBeNull();
  });
});

describe("InvoicePage — read access", () => {
  it("shows a cycle draft read-only to a `billing.view_all` holder who is not the owner", async () => {
    serveMember(["billing.read", "billing.view_all", "payments.list", "payments.reverse"]);
    seedInvoiceViewer("view_all");
    renderInvoice(INVOICE_CYCLE_DRAFT);

    expect(
      await screen.findByText(
        "Đang xem với vai Kế toán: ghi nhận và đảo khoản thu được; soạn hoá đơn, phát hành, báo huỷ buổi, tạo đợt kế cần vai Chủ trung tâm.",
      ),
    ).toBeInTheDocument();
    expect(await screen.findByText("Bản nháp")).toBeInTheDocument();
    expect(screen.queryByRole("list", { name: "Các bước phát hành phiếu" })).toBeNull();
    expect(screen.queryByRole("group", { name: "Thêm nhanh từ danh mục" })).toBeNull();
    expect(screen.queryByRole("button", { name: "+ Thêm khoản giảm" })).toBeNull();
    expect(screen.queryByRole("button", { name: "Xoá phiếu nháp" })).toBeNull();
    expect(screen.queryByRole("button", { name: /Gửi thông báo/ })).toBeNull();
  });

  it("lets a `billing.view_all` holder with `payments.reverse` reverse a payment on an issued cycle invoice", async () => {
    serveMember(["billing.read", "billing.view_all", "payments.list", "payments.reverse"]);
    seedInvoiceViewer("view_all");
    renderInvoice(INVOICE_CYCLE_ISSUED);

    const payments = await screen.findByRole("region", { name: "Khoản đã thu" });
    expect(
      await within(payments).findByRole("button", { name: /^Đảo bút toán 500.000/ }),
    ).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Bỏ Giáo trình" })).toBeNull();
    expect(screen.queryByRole("button", { name: /Gửi thông báo/ })).toBeNull();
  });

  it("answers a cycle invoice the caller may not read exactly like a missing one", async () => {
    serveMember(["billing.read", "billing.adjust_invoice"]);
    seedInvoiceViewer("teacher");
    renderInvoice(INVOICE_CYCLE_ISSUED);

    expect(await screen.findByText("Không tìm thấy phiếu học phí")).toBeInTheDocument();
    expect(
      screen.getByText("Phiếu có thể đã bị xoá hoặc đường dẫn không đúng."),
    ).toBeInTheDocument();
    expect(screen.queryByText("Vũ Minh Châu")).toBeNull();
    expect(screen.queryByRole("button", { name: "Thử lại" })).toBeNull();
  });

  it("shows the same not-found state for an invoice that does not exist", async () => {
    renderInvoice("invoice-missing");

    expect(await screen.findByText("Không tìm thấy phiếu học phí")).toBeInTheDocument();
    expect(screen.getByRole("heading", { level: 1, name: "Phiếu học phí" })).toBeInTheDocument();
  });

  it("does not ask for the invoice without `billing.read`", async () => {
    serveMember([]);
    let asked = false;
    server.use(
      http.get(`${API_URL}/invoices/:invoiceId`, () => {
        asked = true;
        return HttpResponse.json(ok({}));
      }),
    );
    renderInvoice(INVOICE_CYCLE_ISSUED);

    expect(await screen.findByText("Không tìm thấy phiếu học phí")).toBeInTheDocument();
    expect(asked).toBe(false);
  });

  it("offers a retry when the invoice fails to load", async () => {
    server.use(
      http.get(`${API_URL}/invoices/:invoiceId`, () =>
        HttpResponse.json(
          { success: false, error: { code: "INTERNAL", message: "boom" } },
          { status: 500 },
        ),
      ),
    );
    renderInvoice(INVOICE_CYCLE_ISSUED);

    expect(await screen.findByText("Không tải được phiếu học phí")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Thử lại" })).toBeInTheDocument();
  });
});

describe("InvoicePage — refunded cycle invoice", () => {
  async function refundsRegion() {
    return screen.findByRole("region", { name: "Hoàn học phí" });
  }

  it("shows the refund, its payout as a “Hoàn tiền” row, and no action while the payout is live", async () => {
    renderInvoice(INVOICE_CYCLE_REFUNDED);

    const refunds = await refundsRegion();
    const row = within(refunds).getByTestId(`refund-${REFUND_ID}`);
    expect(within(row).getByText("Chuyển nhà")).toBeInTheDocument();
    expect(plain(row.textContent ?? "")).toContain("2 buổi chưa học · gợi ý 500.000 ₫");
    expect(plain(row.textContent ?? "")).toContain("-500.000 ₫");
    expect(plain(row.textContent ?? "")).toContain("Đã chi hoàn 500.000 ₫ cho phụ huynh.");
    expect(
      within(refunds).getByText(
        "Hệ thống chỉ ghi sổ; việc trả tiền cho phụ huynh làm ngoài hệ thống.",
      ),
    ).toBeInTheDocument();
    expect(within(refunds).queryByRole("button")).toBeNull();
    await expectTotal("1.500.000 ₫");

    const payments = screen.getByRole("region", { name: "Khoản đã thu" });
    expect(await within(payments).findByText("Hoàn tiền")).toBeInTheDocument();
    expect(plain(payments.textContent ?? "")).toContain("-500.000 ₫");
    expect(
      within(payments).getByRole("button", { name: /^Đảo khoản hoàn tiền 500.000/ }),
    ).toBeInTheDocument();
  });

  it("refuses to reverse the receipt while the refund payout is live, saying to reverse the payout first", async () => {
    const user = userEvent.setup();
    renderInvoice(INVOICE_CYCLE_REFUNDED);

    const payments = await screen.findByRole("region", { name: "Khoản đã thu" });
    await user.click(
      await within(payments).findByRole("button", { name: /^Đảo bút toán 2.000.000/ }),
    );
    const dialog = await screen.findByRole("dialog", { name: "Đảo bút toán" });
    await user.type(within(dialog).getByLabelText("Lý do đảo (bắt buộc)"), "Ghi nhầm phụ huynh");
    await user.click(within(dialog).getByRole("button", { name: /^Đảo 2.000.000/ }));

    expect(
      await within(dialog).findByText(
        "Một khoản hoàn tiền đang dựa vào khoản thu này. Đảo khoản hoàn tiền trước rồi mới đảo khoản thu.",
      ),
    ).toBeInTheDocument();
  });

  it("reverses the refund payout, after which the owner may record it again or cancel the refund", async () => {
    const user = userEvent.setup();
    renderInvoice(INVOICE_CYCLE_REFUNDED);

    const payments = await screen.findByRole("region", { name: "Khoản đã thu" });
    await user.click(
      await within(payments).findByRole("button", { name: /^Đảo khoản hoàn tiền 500.000/ }),
    );
    const dialog = await screen.findByRole("dialog", { name: "Đảo bút toán" });
    expect(
      within(dialog).getByText(/tiền coi như về lại trung tâm, dòng giảm trên phiếu giữ nguyên\.$/),
    ).toBeInTheDocument();
    await user.type(within(dialog).getByLabelText("Lý do đảo (bắt buộc)"), "Phụ huynh chưa nhận");
    await user.click(within(dialog).getByRole("button", { name: /^Đảo 500.000/ }));

    expect(await within(payments).findByText("Đảo hoàn tiền")).toBeInTheDocument();
    const refunds = await refundsRegion();
    expect(
      await within(refunds).findByText(
        "Khoản chi hoàn 500.000 ₫ đã bị đảo: tiền đang ở trung tâm.",
        {
          normalizer: (text) => plain(text).trim(),
        },
      ),
    ).toBeInTheDocument();
    expect(within(refunds).getByRole("button", { name: "Ghi lại khoản hoàn" })).toBeInTheDocument();
    expect(within(refunds).getByRole("button", { name: "Huỷ hoàn tiền" })).toBeInTheDocument();
  });

  it("records the payout again once it was reversed", async () => {
    const user = userEvent.setup();
    seedRefundPayoutReversed();
    renderInvoice(INVOICE_CYCLE_REFUNDED);

    const refunds = await refundsRegion();
    await user.click(await within(refunds).findByRole("button", { name: "Ghi lại khoản hoàn" }));
    const confirm = await screen.findByRole("dialog", { name: "Ghi lại khoản hoàn?" });
    await user.click(within(confirm).getByRole("button", { name: "Ghi lại khoản hoàn" }));

    expect(await screen.findByText("Đã ghi lại khoản hoàn.")).toBeInTheDocument();
    await waitFor(() =>
      expect(plain(within(refunds).getByTestId(`refund-${REFUND_ID}`).textContent ?? "")).toContain(
        "Đã chi hoàn 500.000 ₫ cho phụ huynh.",
      ),
    );
    expect(within(refunds).queryByRole("button")).toBeNull();
  });

  it("cancels the refund with an opposite-sign row, putting the invoice back to its old total", async () => {
    const user = userEvent.setup();
    seedRefundPayoutReversed();
    renderInvoice(INVOICE_CYCLE_REFUNDED);

    const refunds = await refundsRegion();
    await expectTotal("1.500.000 ₫");
    await user.click(await within(refunds).findByRole("button", { name: "Huỷ hoàn tiền" }));
    const confirm = await screen.findByRole("dialog", { name: "Huỷ hoàn tiền?" });
    expect(plain(confirm.textContent ?? "")).toContain(
      "Dòng giảm 500.000 ₫ được bù bằng một dòng ngược dấu, phiếu trở lại số cũ. Ghi danh của học sinh vẫn kết thúc.",
    );
    await user.click(within(confirm).getByRole("button", { name: "Huỷ hoàn tiền" }));

    expect(await screen.findByText("Đã huỷ hoàn tiền.")).toBeInTheDocument();
    expect(await within(refunds).findByText("Đã huỷ")).toBeInTheDocument();
    await expectTotal("2.000.000 ₫");
    expect(within(refunds).queryByRole("button")).toBeNull();
    expect(refundRecordOf(REFUND_ID)?.cancelled_at).not.toBeNull();
  });

  it("shows the refund to a `billing.view_all` holder without the owner-only actions", async () => {
    serveMember(["billing.read", "billing.view_all", "payments.list", "payments.reverse"]);
    seedInvoiceViewer("view_all");
    seedRefundPayoutReversed();
    renderInvoice(INVOICE_CYCLE_REFUNDED);

    const refunds = await refundsRegion();
    expect(within(refunds).getByText("Chuyển nhà")).toBeInTheDocument();
    expect(within(refunds).queryByRole("button")).toBeNull();
    const payments = screen.getByRole("region", { name: "Khoản đã thu" });
    expect(await within(payments).findByText("Đảo hoàn tiền")).toBeInTheDocument();
  });

  it("answers a member who may not read cycle invoices with not-found, refund included", async () => {
    serveMember(["billing.read"]);
    seedInvoiceViewer("teacher");
    renderInvoice(INVOICE_CYCLE_REFUNDED);

    expect(await screen.findByText("Không tìm thấy phiếu học phí")).toBeInTheDocument();
    expect(screen.queryByRole("region", { name: "Hoàn học phí" })).toBeNull();
    expect(screen.queryByText("Trần Minh Khoa")).toBeNull();
  });
});

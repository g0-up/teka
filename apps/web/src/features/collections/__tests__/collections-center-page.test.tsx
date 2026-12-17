import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { delay, http, HttpResponse } from "msw";
import { afterEach, beforeEach, describe, expect, it } from "vitest";

import { useAuthStore } from "@/features/auth";
import { formatMoney } from "@/lib/utils";
import { API_URL, fail, listMeta, ok } from "@/test/msw/handlers";
import { server } from "@/test/msw/server";
import { pickOption } from "@/test/pick-option";
import { renderWithProviders, signInAs, testPrimaryTeacher } from "@/test/utils";
import { mockViewport } from "@/test/viewport";

import { PeriodRedirect } from "../components/period-redirect";
import { CollectionsCenterPage } from "../pages/collections-center-page";
import {
  classMath,
  collectionsHandlers,
  contactCycleOwing,
  contactSingleChildOwing,
  contactTwoChildren,
  contactUnderpaid,
  cycleClass,
  cycleInvoiceOwing,
  cycleInvoicePartial,
  cycleStudentDraft,
  cycleStudentOwing,
  cycleStudentPartial,
  fixtureCycleId,
  fixturePeriod,
  getCollectionsRequestLog,
  hideCycleMoney,
  payElsewhere,
  quietCycleId,
  refundCycleInvoice,
  resetCollectionsStore,
  seedPayment,
  waiveCycleInvoice,
} from "./collections-handlers";

const owingLabel = `${cycleStudentOwing} · Đợt 2`;

function renderCenterPage(route = "/collections") {
  signInAs(testPrimaryTeacher);
  return renderWithProviders(<CollectionsCenterPage />, { route, path: "/collections" });
}

function renderPeriodMode(search = "") {
  return renderCenterPage(`/collections?view=all&period_id=${fixturePeriod.id}${search}`);
}

function signInAsMember(permissions: readonly string[]) {
  server.use(
    http.get(`${API_URL}/centers/me`, () =>
      HttpResponse.json(ok({ center_name: "Trung Tâm Bình Minh", permissions })),
    ),
  );
}

/** A collector with the center-wide cycle read but no owner role. */
const viewAllPermissions = [
  "billing.read",
  "billing.view_all",
  "payments.create",
  "payments.list",
  "reports.send",
] as const;

function searchOf(router: { state: { location: { search: string } } }): URLSearchParams {
  return new URLSearchParams(router.state.location.search);
}

/** Money as a text query sees it: the DOM text is whitespace-normalised, the matcher is not. */
function moneyText(amount: number): string {
  return formatMoney(amount).replace(/\s/g, " ");
}

function studentCard(name: string): HTMLElement {
  return screen.getByRole("group", { name });
}

/** The figure under one of the cycle header's totals: "Phải thu", "Đã thu" or "Còn lại". */
function cycleTotal(term: string): string | null | undefined {
  return screen.getByText(term, { selector: "dt" }).nextElementSibling?.textContent;
}

beforeEach(() => {
  mockViewport(1024);
  resetCollectionsStore();
  server.use(...collectionsHandlers);
});

afterEach(() => {
  useAuthStore.getState().clearSession();
});

describe("CollectionsCenterPage cycles view", () => {
  it("lands the owner on the cycles still collecting, the first one chosen", async () => {
    renderCenterPage();

    const views = await screen.findByRole("radiogroup", { name: "Cách xem" });
    expect(within(views).getByRole("radio", { name: "Theo đợt" })).toHaveAttribute(
      "aria-checked",
      "true",
    );
    const nav = screen.getByRole("navigation", { name: "Các đợt đang thu" });
    expect(within(nav).getByRole("button", { name: /Toán 7C · Đợt 2/ })).toHaveAttribute(
      "aria-current",
      "true",
    );
    expect(within(nav).getByRole("button", { name: /Anh Văn 8A · Đợt 1/ })).toBeInTheDocument();

    expect(
      await screen.findByRole("heading", { name: "Học sinh trong đợt · 3" }),
    ).toBeInTheDocument();
    expect(screen.getByRole("heading", { name: "Toán 7C · Đợt 2" })).toBeInTheDocument();
    // Drafts stay out of the money: two issued invoices of 1.200.000, 500.000 paid.
    expect(screen.getByText(moneyText(2_400_000))).toBeInTheDocument();
    expect(screen.getByText(moneyText(1_900_000))).toBeInTheDocument();

    const draft = studentCard(cycleStudentDraft);
    expect(within(draft).getByText("Chưa phát hành")).toBeInTheDocument();
    expect(within(draft).queryByRole("button", { name: /Thu tiền/ })).not.toBeInTheDocument();
    expect(
      within(draft).getByRole("link", { name: `Mở phiếu ${cycleStudentDraft} · Đợt 2` }),
    ).toBeInTheDocument();

    // The notice state comes from the outstanding list.
    expect(await within(studentCard(cycleStudentOwing)).findByText("Chưa gửi")).toBeInTheDocument();
    expect(
      within(studentCard(cycleStudentPartial)).queryByText("Chưa gửi"),
    ).not.toBeInTheDocument();
  });

  it("collapses the cycle list to one select on a phone", async () => {
    mockViewport(375);
    const user = userEvent.setup();
    const { router } = renderCenterPage();

    expect(
      await screen.findByRole("heading", { name: "Học sinh trong đợt · 3" }),
    ).toBeInTheDocument();
    expect(screen.queryByRole("navigation", { name: "Các đợt đang thu" })).not.toBeInTheDocument();
    await user.click(screen.getByRole("combobox", { name: "Các đợt đang thu" }));
    const sheet = await screen.findByRole("dialog", { name: "Các đợt đang thu" });
    await user.click(within(sheet).getByRole("option", { name: /Anh Văn 8A · Đợt 1/ }));

    expect(await screen.findByRole("heading", { name: "Anh Văn 8A · Đợt 1" })).toBeInTheDocument();
    expect(searchOf(router).get("cycle_id")).toBe(quietCycleId);
  });

  it("reads an issued invoice with nothing to pay as Không phải nộp, with no payment", async () => {
    waiveCycleInvoice(cycleInvoiceOwing);
    renderCenterPage();

    const card = await screen.findByRole("group", { name: cycleStudentOwing });
    expect(within(card).getByText("Không phải nộp")).toBeInTheDocument();
    expect(within(card).queryByRole("button", { name: /^Thu tiền/ })).not.toBeInTheDocument();
    expect(within(card).queryByRole("button", { name: /^Đã đóng đủ/ })).not.toBeInTheDocument();
    expect(within(card).getByRole("link", { name: `Mở phiếu ${owingLabel}` })).toBeInTheDocument();
  });

  it("takes a refund reduction off the cycle's totals and the student's outstanding", async () => {
    // 1.200.000 with 500.000 paid; a 300.000 refund leaves 900.000 due and nothing to pay out.
    refundCycleInvoice(cycleInvoicePartial, 300_000);
    renderCenterPage();

    const card = await screen.findByRole("group", { name: cycleStudentPartial });
    expect(cycleTotal("Phải thu")).toBe(formatMoney(2_100_000));
    expect(cycleTotal("Đã thu")).toBe(formatMoney(500_000));
    expect(cycleTotal("Còn lại")).toBe(formatMoney(1_600_000));
    expect(within(card).getByText(moneyText(400_000), { exact: false })).toBeInTheDocument();
  });

  it("opens the cycle named by cycle_id, as the class tuition tab links it", async () => {
    renderCenterPage(`/collections?view=cycles&cycle_id=${quietCycleId}`);

    expect(await screen.findByRole("heading", { name: "Anh Văn 8A · Đợt 1" })).toBeInTheDocument();
    expect(await screen.findByText("Đợt này chưa có phiếu nào.")).toBeInTheDocument();
    // Only the ending cycle carries the banner.
    expect(screen.queryByText(/buổi nữa hết Đợt/)).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: /^Tạo Đợt/ })).not.toBeInTheDocument();
  });

  it("keeps the chosen cycle in the URL", async () => {
    const user = userEvent.setup();
    const { router } = renderCenterPage();

    const nav = await screen.findByRole("navigation", { name: "Các đợt đang thu" });
    await user.click(within(nav).getByRole("button", { name: /Anh Văn 8A · Đợt 1/ }));

    expect(await screen.findByRole("heading", { name: "Anh Văn 8A · Đợt 1" })).toBeInTheDocument();
    expect(searchOf(router).get("cycle_id")).toBe(quietCycleId);
    expect(searchOf(router).get("view")).toBe("cycles");
  });

  it("warns of the ending cycle and lets the owner create the next one as drafts", async () => {
    const user = userEvent.setup();
    renderCenterPage();

    expect(
      await screen.findByText(/Toán 7C còn 1 buổi nữa hết Đợt 2 \(dự kiến kết thúc T6 18\/12\)/),
    ).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Tạo Đợt 3" }));

    const dialog = await screen.findByRole("dialog", { name: "Tạo Đợt 3 · Toán 7C" });
    const create = await within(dialog).findByRole("button", { name: "Tạo hoá đơn nháp" });
    await waitFor(() => expect(create).toBeEnabled());
    await user.click(create);

    await waitFor(() => expect(getCollectionsRequestLog().opens).toHaveLength(1));
    const open = getCollectionsRequestLog().opens[0]!;
    expect(open.classId).toBe(cycleClass.id);
    expect(open.body.cycle_no).toBe(3);
    // Every student still in Đợt 2 is carried over; the voided would not be.
    expect(open.body.enrollment_ids).toHaveLength(3);
    expect(
      await screen.findByText(
        "Đã tạo Toán 7C · Đợt 3 và 3 hoá đơn nháp. Chưa gửi gì cho phụ huynh.",
      ),
    ).toBeInTheDocument();
  });

  it("records a payment aimed at one student's invoice", async () => {
    const user = userEvent.setup();
    renderCenterPage();

    const card = await screen.findByRole("group", { name: cycleStudentOwing });
    await user.click(within(card).getByRole("button", { name: `Thu tiền ${owingLabel}` }));
    const form = within(card).getByRole("form", { name: `Ghi nhận khoản thu cho ${owingLabel}` });
    expect(within(form).getByRole("combobox", { name: "Ghi vào" })).toHaveAttribute(
      "data-value",
      cycleInvoiceOwing,
    );
    await user.click(within(form).getByRole("button", { name: "Điền số còn nợ" }));
    expect(cycleTotal("Còn lại")).toBe(formatMoney(1_900_000));
    await user.click(within(form).getByRole("button", { name: "Ghi nhận" }));

    expect(await within(card).findByText(/Đã ghi nhận/)).toBeInTheDocument();
    expect(within(card).getByText("đã đóng đủ")).toBeInTheDocument();
    // The cycle totals follow the payment without a reload.
    await waitFor(() => expect(cycleTotal("Còn lại")).toBe(formatMoney(700_000)));
    expect(cycleTotal("Đã thu")).toBe(formatMoney(1_700_000));
    expect(getCollectionsRequestLog().payments[0]).toMatchObject({
      contact_id: contactCycleOwing.id,
      amount: 1_200_000,
      target_invoice_id: cycleInvoiceOwing,
    });
  });

  it("asks again with the new figure when the invoice moved before Đã đóng đủ", async () => {
    const user = userEvent.setup();
    renderCenterPage();

    const card = await screen.findByRole("group", { name: cycleStudentOwing });
    await user.click(within(card).getByRole("button", { name: `Đã đóng đủ ${owingLabel}` }));
    const form = within(card).getByRole("form", { name: `Xác nhận ${owingLabel} đã đóng đủ` });
    // Another collector takes 200.000 while this form is open.
    payElsewhere(cycleInvoiceOwing, 200_000);
    await user.click(
      within(form).getByRole("button", { name: `Xác nhận đã đóng ${formatMoney(1_200_000)}` }),
    );

    expect(await within(form).findByText("Số còn nợ vừa thay đổi")).toBeInTheDocument();
    const retry = within(form).getByRole("button", {
      name: `Xác nhận đã đóng ${formatMoney(1_000_000)}`,
    });
    await user.click(retry);

    expect(
      await screen.findByText(
        `Đã ghi nhận ${moneyText(1_000_000)} từ ${contactCycleOwing.full_name}.`,
      ),
    ).toBeInTheDocument();
    const [refused, accepted] = getCollectionsRequestLog().payments;
    expect(refused).toMatchObject({ amount: 1_200_000, expect_target_outstanding: 1_200_000 });
    expect(accepted).toMatchObject({ amount: 1_000_000, expect_target_outstanding: 1_000_000 });
  });

  it("sends one student's reminder and leaves a manual copy to mark sent", async () => {
    const user = userEvent.setup();
    renderCenterPage();

    const card = await screen.findByRole("group", { name: cycleStudentOwing });
    await user.click(within(card).getByRole("button", { name: `Nhắc nợ ${owingLabel}` }));
    const dialog = await screen.findByRole("dialog", { name: `Nhắc nợ · ${cycleStudentOwing}` });
    expect(await within(dialog).findByText(/\[Nhắc học phí\] Toán 7C · Đợt 2/)).toBeInTheDocument();
    await user.click(within(dialog).getByRole("button", { name: "Gửi lời nhắc" }));

    await user.click(await within(dialog).findByRole("button", { name: "Đánh dấu đã gửi" }));
    expect(await within(dialog).findByText("Đã gửi")).toBeInTheDocument();
    expect(getCollectionsRequestLog().reminders).toEqual([
      {
        periodId: fixtureCycleId,
        body: {
          purpose: "reminder",
          channel: "zalo_manual",
          class_id: cycleClass.id,
          contact_ids: [contactCycleOwing.id],
        },
      },
    ]);
  });

  it("reverses a payment from the invoice's history with a reason", async () => {
    seedPayment({
      contact_id: contactCycleOwing.id,
      amount: 300_000,
      method: "cash",
      received_on: "2026-12-10",
      target_invoice_id: cycleInvoiceOwing,
    });
    const user = userEvent.setup();
    renderCenterPage();

    const card = await screen.findByRole("group", { name: cycleStudentOwing });
    await user.click(within(card).getByRole("button", { name: `Lịch sử thu ${owingLabel}` }));
    const history = await within(card).findByRole("region", { name: "Lịch sử thu" });
    expect(await within(history).findByText(`Khoản thu ${moneyText(300_000)}`)).toBeInTheDocument();
    expect(within(history).getByText(/ghi bởi Cô Lan/)).toBeInTheDocument();
    await user.click(
      within(history).getByRole("button", {
        name: `Đảo bút toán ${formatMoney(300_000)} ngày 10/12/2026`,
      }),
    );

    const dialog = await screen.findByRole("dialog", { name: "Đảo bút toán" });
    const reason = within(dialog).getByLabelText("Lý do đảo (bắt buộc)");
    await user.type(reason, "ab");
    await user.click(within(dialog).getByRole("button", { name: `Đảo ${formatMoney(300_000)}` }));
    expect(await within(dialog).findByText("Lý do phải có ít nhất 3 ký tự")).toBeInTheDocument();
    expect(getCollectionsRequestLog().reversals).toHaveLength(0);

    await user.type(reason, "c ghi nhầm");
    await user.click(within(dialog).getByRole("button", { name: `Đảo ${formatMoney(300_000)}` }));

    expect(
      await within(history).findByText(`Bút toán đảo ${moneyText(-300_000)}`),
    ).toBeInTheDocument();
    expect(getCollectionsRequestLog().reversals[0]?.reason).toBe("abc ghi nhầm");
    // The reversed payment stays listed, no longer reversible.
    expect(within(history).queryByRole("button", { name: /Đảo bút toán/ })).not.toBeInTheDocument();
  });

  it("switches to the all-invoices list and keeps the view in the URL", async () => {
    const user = userEvent.setup();
    const { router } = renderCenterPage();

    const views = await screen.findByRole("radiogroup", { name: "Cách xem" });
    await user.click(within(views).getByRole("radio", { name: "Tất cả phiếu" }));

    expect(searchOf(router).get("view")).toBe("all");
    const table = await screen.findByRole("region", { name: "Bảng phiếu học phí" });
    expect(await within(table).findByText(cycleStudentOwing)).toBeInTheDocument();
    expect(within(table).getByText(`Quá hạn 8 ngày`)).toBeInTheDocument();
    // A month row and the cycle rows share the list; a draft never shows.
    expect(within(table).getAllByText("Tháng 8/2026").length).toBeGreaterThan(0);
    expect(within(table).queryByText(cycleStudentDraft)).not.toBeInTheDocument();
  });

  it("shows the all-invoices list alone when the center has no cycle class", async () => {
    server.use(http.get(`${API_URL}/collections/cycles`, () => HttpResponse.json(ok([]))));
    renderCenterPage();

    expect(await screen.findByRole("region", { name: "Bảng phiếu học phí" })).toBeInTheDocument();
    expect(screen.queryByRole("radiogroup", { name: "Cách xem" })).not.toBeInTheDocument();
  });

  it("keeps the all-invoices list usable when the cycles fail to load", async () => {
    let requests = 0;
    server.use(
      http.get(`${API_URL}/collections/cycles`, () => {
        requests += 1;
        return HttpResponse.json(fail("INTERNAL_ERROR", "internal server error"), { status: 500 });
      }),
    );
    const user = userEvent.setup();
    renderCenterPage();

    expect(await screen.findByText("Không tải được các đợt đang thu")).toBeInTheDocument();
    expect(await screen.findByRole("region", { name: "Bảng phiếu học phí" })).toBeInTheDocument();
    const before = requests;
    await user.click(screen.getByRole("button", { name: "Thử lại" }));
    await waitFor(() => expect(requests).toBeGreaterThan(before));
  });
});

describe("CollectionsCenterPage all-invoices filters", () => {
  it("narrows to overdue invoices and keeps the filter in the URL", async () => {
    const user = userEvent.setup();
    const { router } = renderCenterPage("/collections?view=all");

    const table = await screen.findByRole("region", { name: "Bảng phiếu học phí" });
    expect(
      await within(table).findByText(contactSingleChildOwing.full_name, { exact: false }),
    ).toBeInTheDocument();
    const overdue = screen.getByRole("radiogroup", { name: "Lọc theo hạn nộp" });
    await user.click(within(overdue).getByRole("radio", { name: "Quá hạn" }));

    expect(searchOf(router).get("overdue")).toBe("true");
    await waitFor(() =>
      expect(
        within(table).queryByText(contactSingleChildOwing.full_name, { exact: false }),
      ).not.toBeInTheDocument(),
    );
    expect(within(table).getByText(cycleStudentOwing)).toBeInTheDocument();
    expect(within(table).queryByText(cycleStudentPartial)).not.toBeInTheDocument();
  });

  it("sends a month row's Nhắc nợ to that month's send page", async () => {
    const user = userEvent.setup();
    signInAs(testPrimaryTeacher);
    const { router } = renderWithProviders(<CollectionsCenterPage />, {
      route: "/collections?view=all",
      path: "/collections",
      extraRoutes: [{ path: "/notifications/:periodId", element: <div /> }],
    });

    const table = await screen.findByRole("region", { name: "Bảng phiếu học phí" });
    const monthLabel = `Tháng ${fixturePeriod.month}/${fixturePeriod.year}`;
    const reminders = await within(table).findAllByRole("button", {
      name: (name) => name.startsWith("Nhắc nợ ") && name.endsWith(` · ${monthLabel}`),
    });
    await user.click(reminders[0]!);

    await waitFor(() =>
      expect(router.state.location.pathname).toBe(`/notifications/${fixturePeriod.id}`),
    );
    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
  });

  it("narrows by kind and by period through the URL", async () => {
    const user = userEvent.setup();
    const { router } = renderCenterPage("/collections?view=all");

    const table = await screen.findByRole("region", { name: "Bảng phiếu học phí" });
    await within(table).findByText(cycleStudentOwing);
    const kinds = screen.getByRole("radiogroup", { name: "Loại phiếu" });
    await user.click(within(kinds).getByRole("radio", { name: "Theo tháng" }));

    expect(searchOf(router).get("kind")).toBe("teacher_month");
    await waitFor(() =>
      expect(within(table).queryByText(cycleStudentOwing)).not.toBeInTheDocument(),
    );

    await user.click(within(kinds).getByRole("radio", { name: "Mọi loại" }));
    await pickOption(user, screen, "Kỳ thu", "Toán 7C · Đợt 2");
    expect(searchOf(router).get("period_id")).toBe(fixtureCycleId);
    expect(searchOf(router).get("kind")).toBeNull();
    await waitFor(() => expect(within(table).queryByText("Tháng 8/2026")).not.toBeInTheDocument());
    expect(within(table).getByText(cycleStudentPartial)).toBeInTheDocument();
  });

  it("shows paid invoices only under Đã đóng", async () => {
    const user = userEvent.setup();
    renderCenterPage("/collections?view=all");

    const table = await screen.findByRole("region", { name: "Bảng phiếu học phí" });
    await within(table).findByText(cycleStudentOwing);
    expect(
      within(table).queryByText(contactTwoChildren.full_name, { exact: false }),
    ).not.toBeInTheDocument();
    const status = screen.getByRole("radiogroup", { name: "Lọc theo trạng thái" });
    expect(within(status).getByRole("radio", { name: "Còn nợ" })).toHaveAttribute(
      "aria-checked",
      "true",
    );
    await user.click(within(status).getByRole("radio", { name: "Đã đóng" }));

    expect(
      (await within(table).findAllByText(contactTwoChildren.full_name, { exact: false })).length,
    ).toBeGreaterThan(0);
    expect(within(table).queryByText(cycleStudentOwing)).not.toBeInTheDocument();
  });
});

describe("CollectionsCenterPage by role", () => {
  it("gives a billing.view_all holder the cycles view without the owner's actions", async () => {
    signInAsMember(viewAllPermissions);
    renderCenterPage();

    expect(await screen.findByRole("radiogroup", { name: "Cách xem" })).toBeInTheDocument();
    const card = await screen.findByRole("group", { name: cycleStudentOwing });
    expect(
      within(card).getByRole("button", { name: `Thu tiền ${owingLabel}` }),
    ).toBeInTheDocument();
    expect(screen.getByText(/Toán 7C còn 1 buổi nữa hết Đợt 2/)).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Tạo Đợt 3" })).not.toBeInTheDocument();
    expect(await screen.findByText(/tạo đợt kế cần vai Chủ trung tâm/)).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Báo huỷ buổi" })).not.toBeInTheDocument();
  });

  it("gives a member with billing.read the month invoices only, read-only", async () => {
    hideCycleMoney();
    let cycleReads = 0;
    server.use(
      http.get(`${API_URL}/collections/cycles`, () => {
        cycleReads += 1;
        return HttpResponse.json(fail("NOT_FOUND", "not found"), { status: 404 });
      }),
    );
    signInAsMember(["billing.read"]);
    renderCenterPage();

    const table = await screen.findByRole("region", { name: "Bảng phiếu học phí" });
    expect(
      (await within(table).findAllByText(contactSingleChildOwing.full_name, { exact: false }))
        .length,
    ).toBeGreaterThan(0);
    expect(within(table).queryByText(cycleStudentOwing)).not.toBeInTheDocument();
    expect(screen.queryByRole("radiogroup", { name: "Cách xem" })).not.toBeInTheDocument();
    expect(screen.queryByRole("radiogroup", { name: "Loại phiếu" })).not.toBeInTheDocument();
    expect(within(table).queryByRole("button", { name: /^Thu tiền/ })).not.toBeInTheDocument();
    expect(within(table).queryByRole("button", { name: /^Nhắc nợ/ })).not.toBeInTheDocument();
    expect(cycleReads).toBe(0);
  });

  it("tells a member without billing.read that the page is not theirs", async () => {
    signInAsMember([]);
    renderCenterPage();

    expect(await screen.findByText("Bạn chưa có quyền xem thu tiền")).toBeInTheDocument();
    expect(screen.queryByRole("group", { name: "Bộ lọc phiếu" })).not.toBeInTheDocument();
  });
});

describe("CollectionsCenterPage period mode", () => {
  it("groups a month by family by default", async () => {
    renderPeriodMode();

    expect(await screen.findByText(contactTwoChildren.full_name)).toBeInTheDocument();
    const grouping = screen.getByRole("radiogroup", { name: "Chế độ xem" });
    expect(within(grouping).getByRole("radio", { name: "Theo phụ huynh" })).toHaveAttribute(
      "aria-checked",
      "true",
    );
    expect(screen.getByRole("combobox", { name: "Kỳ thu" })).toHaveAttribute(
      "data-value",
      fixturePeriod.id,
    );
  });

  it("picks a class from the class picker when grouped by class", async () => {
    const user = userEvent.setup();
    const { router } = renderPeriodMode("&group=class");

    expect(await screen.findByText("Chọn một lớp để xem.")).toBeInTheDocument();
    expect(
      within(screen.getByRole("radiogroup", { name: "Chế độ xem" })).getByRole("radio", {
        name: "Theo lớp",
      }),
    ).toHaveAttribute("aria-checked", "true");
    await screen.findByRole("combobox", { name: "Lớp Chọn lớp" });

    await pickOption(user, screen, "Lớp Chọn lớp", classMath.name);

    expect(await screen.findByRole("combobox", { name: `Lớp ${classMath.name}` })).toHaveAttribute(
      "data-value",
      classMath.id,
    );
    expect(searchOf(router).get("class_id")).toBe(classMath.id);
  });

  it("reaches a class past the picker's first 20 by typing its name", async () => {
    const user = userEvent.setup();
    const many = Array.from({ length: 25 }, (_, index) => ({
      ...classMath,
      id: `94000000-0000-4000-8000-${String(index + 1).padStart(12, "0")}`,
      name: `Lớp ${String(index + 1).padStart(2, "0")}`,
    }));
    const queries: (string | null)[] = [];
    server.use(
      http.get(`${API_URL}/classes`, ({ request }) => {
        const q = new URL(request.url).searchParams.get("q");
        queries.push(q);
        const matches = many.filter((klass) => !q || klass.name.includes(q));
        return HttpResponse.json(ok(matches.slice(0, 20), listMeta(matches.length)));
      }),
    );
    // The phone picker carries the count hint and the search box.
    mockViewport(375);
    const { router } = renderPeriodMode("&group=class");

    await user.click(await screen.findByRole("combobox", { name: "Lớp Chọn lớp" }));
    expect(await screen.findByText("Hiển thị 20 / 25 — gõ để thu hẹp")).toBeInTheDocument();
    await user.type(screen.getByRole("searchbox", { name: "Tìm lớp" }), "Lớp 24");
    await waitFor(() => expect(queries).toContain("Lớp 24"));
    await user.click(await screen.findByRole("option", { name: "Lớp 24" }));
    expect(searchOf(router).get("class_id")).toBe(many[23]!.id);
  });

  it("reaches the unpaid filter in one interaction and reduces the row set", async () => {
    const user = userEvent.setup();
    renderPeriodMode();

    await screen.findByText(contactTwoChildren.full_name);
    expect(screen.getByText(contactSingleChildOwing.full_name)).toBeInTheDocument();
    expect(screen.getByText(contactUnderpaid.full_name)).toBeInTheDocument();

    const statusFilter = screen.getByRole("radiogroup", { name: "Lọc theo trạng thái" });
    expect(within(statusFilter).getByRole("radio", { name: "Tất cả" })).toHaveAttribute(
      "aria-checked",
      "true",
    );
    const unpaid = within(statusFilter).getByRole("radio", { name: "Chưa đóng" });
    await user.click(unpaid);
    expect(unpaid).toHaveAttribute("aria-checked", "true");

    expect(await screen.findByText(contactSingleChildOwing.full_name)).toBeInTheDocument();
    await waitFor(() =>
      expect(screen.queryByText(contactTwoChildren.full_name)).not.toBeInTheDocument(),
    );
    expect(screen.queryByText(contactUnderpaid.full_name)).not.toBeInTheDocument();
  });

  it("keeps Thu tiền but hides Nhắc nợ from a member who may take payments only", async () => {
    signInAsMember(["billing.read", "payments.create"]);
    renderPeriodMode();

    await screen.findByText(contactTwoChildren.full_name);
    expect((await screen.findAllByRole("button", { name: "Thu tiền" })).length).toBeGreaterThan(0);
    expect(screen.queryByRole("button", { name: "Nhắc nợ" })).not.toBeInTheDocument();
  });

  it("offers Nhắc nợ to the owner by default", async () => {
    renderPeriodMode();

    // findAll: the button appears only once /centers/me resolves owner-shaped.
    expect((await screen.findAllByRole("button", { name: "Nhắc nợ" })).length).toBeGreaterThan(0);
  });

  it("records a family's payment in place on its row", async () => {
    const user = userEvent.setup();
    renderPeriodMode();

    await screen.findByText(contactSingleChildOwing.full_name);
    const [firstPay] = await screen.findAllByRole("button", { name: "Thu tiền" });
    await user.click(firstPay!);
    expect(
      await screen.findByRole("form", { name: /^Ghi nhận khoản thu từ / }),
    ).toBeInTheDocument();
  });
});

describe("CollectionsCenterPage period mode load states", () => {
  const collectionsUrl = `${API_URL}/billing-periods/:id/collections`;

  it("shows a loading state while the contact rows load", async () => {
    server.use(
      http.get(collectionsUrl, async () => {
        await delay("infinite");
        return HttpResponse.json(ok([], listMeta(0)));
      }),
    );
    renderPeriodMode();

    expect(await screen.findByText("Đang tải công nợ phụ huynh…")).toBeInTheDocument();
  });

  it("holds back the list filters until the period_id is known to name a month", async () => {
    server.use(
      http.get(`${API_URL}/billing-periods`, async () => {
        await delay("infinite");
        return HttpResponse.json(ok([], listMeta(0)));
      }),
    );
    renderPeriodMode("&group=class");

    expect(await screen.findByText("Đang tải kỳ thu…")).toBeInTheDocument();
    expect(screen.getByRole("combobox", { name: "Kỳ thu" })).toBeInTheDocument();
    expect(screen.queryByRole("searchbox")).not.toBeInTheDocument();
    expect(screen.queryByRole("combobox", { name: /^Lớp/ })).not.toBeInTheDocument();
    expect(
      screen.queryByRole("radiogroup", { name: "Lọc theo trạng thái" }),
    ).not.toBeInTheDocument();
  });

  it("shows the empty state when the period has no contact rows", async () => {
    server.use(http.get(collectionsUrl, () => HttpResponse.json(ok([], listMeta(0)))));
    renderPeriodMode();

    expect(await screen.findByText("Không có phụ huynh nào.")).toBeInTheDocument();
  });

  it("shows a static error with a retry that refetches the contact rows", async () => {
    let requests = 0;
    server.use(
      http.get(collectionsUrl, () => {
        requests += 1;
        return HttpResponse.json(fail("INTERNAL_ERROR", "internal server error"), {
          status: 500,
        });
      }),
    );
    const user = userEvent.setup();
    renderPeriodMode();

    const alert = await screen.findByRole("alert");
    expect(alert).toHaveTextContent("Không tải được công nợ phụ huynh");
    expect(screen.queryByText(/internal server error/i)).not.toBeInTheDocument();

    const before = requests;
    await user.click(within(alert).getByRole("button", { name: "Thử lại" }));
    await waitFor(() => expect(requests).toBeGreaterThan(before));
  });
});

describe("the per-month address", () => {
  it("redirects to the same month in period mode, carrying the grouping and filters", async () => {
    signInAs(testPrimaryTeacher);
    const { router } = renderWithProviders(<PeriodRedirect />, {
      route: `/collections/${fixturePeriod.id}?view=class&status=unpaid&class_id=${classMath.id}`,
      path: "/collections/:periodId",
      extraRoutes: [{ path: "/collections", element: <CollectionsCenterPage /> }],
    });

    await waitFor(() => expect(router.state.location.pathname).toBe("/collections"));
    const search = searchOf(router);
    expect(search.get("view")).toBe("all");
    expect(search.get("period_id")).toBe(fixturePeriod.id);
    expect(search.get("group")).toBe("class");
    expect(search.get("status")).toBe("unpaid");
    expect(search.get("class_id")).toBe(classMath.id);
    expect(await screen.findByRole("radio", { name: "Theo lớp" })).toHaveAttribute(
      "aria-checked",
      "true",
    );
  });
});

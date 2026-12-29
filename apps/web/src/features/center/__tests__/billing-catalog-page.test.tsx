import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { afterEach, beforeEach, describe, expect, it } from "vitest";

import { useAuthStore } from "@/features/auth";
import { API_URL, fail } from "@/test/msw/handlers";
import { server } from "@/test/msw/server";
import { renderWithProviders, signInAs, testPrimaryTeacher } from "@/test/utils";
import { mockViewport } from "@/test/viewport";

import { BillingCatalogPage } from "../pages/billing-catalog-page";
import {
  makeCatalogItem,
  makeCenterMeMember,
  makeCenterMeOwner,
  makeMember,
  mockBillingCatalog,
  mockCenterMe,
} from "./center-handlers";

function renderCatalogPage() {
  signInAs(testPrimaryTeacher);
  return renderWithProviders(<BillingCatalogPage />, {
    route: "/billing-catalog",
    path: "/billing-catalog",
    extraRoutes: [{ path: "/", element: <p>Trang chủ</p> }],
  });
}

beforeEach(() => {
  mockViewport(1024);
});

afterEach(() => {
  useAuthStore.getState().clearSession();
});

describe("BillingCatalogPage — owner", () => {
  function renderOwnerCatalog(items = [] as ReturnType<typeof makeCatalogItem>[]) {
    mockCenterMe(
      makeCenterMeOwner({ members: [makeMember({ id: testPrimaryTeacher.id, is_owner: true })] }),
    );
    const catalog = mockBillingCatalog(items);
    renderCatalogPage();
    return { catalog, user: userEvent.setup() };
  }

  async function findCard(name: string) {
    return screen.findByRole("region", { name });
  }

  it("explains each list while it is empty", async () => {
    renderOwnerCatalog();

    expect(
      await screen.findByRole("heading", { level: 1, name: "Danh mục thu" }),
    ).toBeInTheDocument();
    const charges = await findCard("Khoản thu khác");
    expect(await within(charges).findByText("Chưa có khoản thu khác")).toBeInTheDocument();
    expect(within(charges).getByText(/chọn nhanh khi lập hoá đơn đợt/)).toBeInTheDocument();
    const reasons = await findCard("Lý do hoàn tiền");
    expect(within(reasons).getByText("Chưa có lý do hoàn tiền")).toBeInTheDocument();
    expect(within(reasons).getByText(/chỉ những lý do trong danh sách này/)).toBeInTheDocument();
  });

  it("lists other charges with their default price and refund reasons without one", async () => {
    renderOwnerCatalog([
      makeCatalogItem({ name: "Sách Toán 8 tập 1", default_amount: 120000 }),
      makeCatalogItem({ kind: "refund_reason", name: "Chuyển trường" }),
    ]);

    const charges = await findCard("Khoản thu khác");
    expect(await within(charges).findByText("Sách Toán 8 tập 1")).toBeInTheDocument();
    expect(within(charges).getByText(/Giá mặc định 120\.000/)).toBeInTheDocument();
    expect(within(charges).queryByText("Chuyển trường")).not.toBeInTheDocument();
    const reasons = await findCard("Lý do hoàn tiền");
    expect(within(reasons).getByText("Chuyển trường")).toBeInTheDocument();
    expect(within(reasons).queryByText(/Giá mặc định/)).not.toBeInTheDocument();
  });

  it("adds an other charge with its default price", async () => {
    const { catalog, user } = renderOwnerCatalog();

    await user.click(await screen.findByRole("button", { name: "Thêm khoản thu khác" }));
    const dialog = await screen.findByRole("dialog");
    await user.type(within(dialog).getByLabelText("Tên khoản thu"), "  Áo đồng phục ");
    await user.type(within(dialog).getByLabelText("Giá mặc định (₫)"), "150000");
    await user.click(within(dialog).getByRole("button", { name: "Thêm" }));

    expect(await screen.findByText("Đã thêm khoản thu khác")).toBeInTheDocument();
    expect(catalog.created).toEqual([
      { kind: "other_charge", name: "Áo đồng phục", default_amount: 150000 },
    ]);
    const charges = await findCard("Khoản thu khác");
    expect(await within(charges).findByText("Áo đồng phục")).toBeInTheDocument();
    expect(within(charges).getByText(/Giá mặc định 150\.000/)).toBeInTheDocument();
    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
  });

  it("blocks a blank name and a zero price before sending anything", async () => {
    const { catalog, user } = renderOwnerCatalog();

    await user.click(await screen.findByRole("button", { name: "Thêm khoản thu khác" }));
    const dialog = await screen.findByRole("dialog");
    await user.click(within(dialog).getByRole("button", { name: "Thêm" }));

    expect(await within(dialog).findByText("Vui lòng nhập tên khoản thu")).toBeInTheDocument();
    expect(within(dialog).getByText("Giá mặc định phải lớn hơn 0")).toBeInTheDocument();
    expect(catalog.created).toEqual([]);
  });

  it("adds a refund reason with no price field and a null price", async () => {
    const { catalog, user } = renderOwnerCatalog();

    await user.click(await screen.findByRole("button", { name: "Thêm lý do hoàn tiền" }));
    const dialog = await screen.findByRole("dialog");
    expect(within(dialog).queryByLabelText("Giá mặc định (₫)")).not.toBeInTheDocument();
    await user.type(within(dialog).getByLabelText("Lý do"), "Chuyển trường");
    await user.click(within(dialog).getByRole("button", { name: "Thêm" }));

    expect(await screen.findByText("Đã thêm lý do hoàn tiền")).toBeInTheDocument();
    expect(catalog.created).toEqual([
      { kind: "refund_reason", name: "Chuyển trường", default_amount: null },
    ]);
    const reasons = await findCard("Lý do hoàn tiền");
    expect(await within(reasons).findByText("Chuyển trường")).toBeInTheDocument();
  });

  it("shows a name already in the list on the name field and keeps the dialog open", async () => {
    const { user } = renderOwnerCatalog([makeCatalogItem({ name: "Vở bài tập" })]);

    await user.click(await screen.findByRole("button", { name: "Thêm khoản thu khác" }));
    const dialog = await screen.findByRole("dialog");
    await user.type(within(dialog).getByLabelText("Tên khoản thu"), "vở BÀI tập");
    await user.type(within(dialog).getByLabelText("Giá mặc định (₫)"), "45000");
    await user.click(within(dialog).getByRole("button", { name: "Thêm" }));

    expect(
      await within(dialog).findByText("Danh sách đã có khoản thu tên này."),
    ).toBeInTheDocument();
    expect(within(dialog).getByLabelText("Tên khoản thu")).toHaveAttribute("aria-invalid", "true");
  });

  it("renames an item and changes its default price", async () => {
    const item = makeCatalogItem({ name: "Sách", default_amount: 100000 });
    const { catalog, user } = renderOwnerCatalog([item]);

    await user.click(await screen.findByRole("button", { name: "Sửa Sách" }));
    const dialog = await screen.findByRole("dialog", { name: "Sửa khoản thu khác" });
    const name = within(dialog).getByLabelText("Tên khoản thu");
    expect(name).toHaveValue("Sách");
    await user.clear(name);
    await user.type(name, "Sách Toán 8 tập 1");
    const amount = within(dialog).getByLabelText("Giá mặc định (₫)");
    await user.clear(amount);
    await user.type(amount, "120000");
    await user.click(within(dialog).getByRole("button", { name: "Lưu thay đổi" }));

    expect(await screen.findByText("Đã lưu thay đổi")).toBeInTheDocument();
    expect(catalog.updated).toEqual([
      { id: item.id, body: { name: "Sách Toán 8 tập 1", default_amount: 120000 } },
    ]);
    const charges = await findCard("Khoản thu khác");
    expect(await within(charges).findByText("Sách Toán 8 tập 1")).toBeInTheDocument();
    expect(within(charges).getByText(/Giá mặc định 120\.000/)).toBeInTheDocument();
  });

  it("deletes an item only after a confirm that says history keeps its name", async () => {
    const reason = makeCatalogItem({ kind: "refund_reason", name: "Ốm dài ngày" });
    const { catalog, user } = renderOwnerCatalog([reason]);

    await user.click(await screen.findByRole("button", { name: "Xoá Ốm dài ngày" }));
    const dialog = await screen.findByRole("dialog");
    expect(within(dialog).getByText(/giữ nguyên lý do cũ/)).toBeInTheDocument();
    await user.click(within(dialog).getByRole("button", { name: "Huỷ" }));
    expect(catalog.deleted).toEqual([]);

    await user.click(screen.getByRole("button", { name: "Xoá Ốm dài ngày" }));
    await user.click(
      within(await screen.findByRole("dialog")).getByRole("button", { name: "Xoá" }),
    );

    expect(await screen.findByText("Đã xoá lý do hoàn tiền")).toBeInTheDocument();
    expect(catalog.deleted).toEqual([reason.id]);
    const reasons = await findCard("Lý do hoàn tiền");
    expect(await within(reasons).findByText("Chưa có lý do hoàn tiền")).toBeInTheDocument();
  });

  it("keeps the confirm open with a failure toast when the delete errors", async () => {
    const item = makeCatalogItem({ name: "Dụng cụ học tập" });
    const { user } = renderOwnerCatalog([item]);
    server.use(
      http.delete(`${API_URL}/billing-catalog/:id`, () =>
        HttpResponse.json(fail("INTERNAL_ERROR", "boom"), { status: 500 }),
      ),
    );

    await user.click(await screen.findByRole("button", { name: "Xoá Dụng cụ học tập" }));
    await user.click(
      within(await screen.findByRole("dialog")).getByRole("button", { name: "Xoá" }),
    );

    expect(await screen.findByText("Có lỗi xảy ra, thử lại sau")).toBeInTheDocument();
    expect(screen.getByRole("dialog")).toBeInTheDocument();
  });

  it("shows a retryable error when the catalog cannot be loaded", async () => {
    mockCenterMe(
      makeCenterMeOwner({ members: [makeMember({ id: testPrimaryTeacher.id, is_owner: true })] }),
    );
    let requests = 0;
    server.use(
      http.get(`${API_URL}/billing-catalog`, () => {
        requests += 1;
        return HttpResponse.json(fail("INTERNAL_ERROR", "internal server error"), { status: 500 });
      }),
    );
    renderCatalogPage();
    const user = userEvent.setup();

    const alert = await screen.findByRole("alert");
    expect(alert).toHaveTextContent("Không tải được danh mục thu");
    const before = requests;
    await user.click(within(alert).getByRole("button", { name: "Thử lại" }));
    await waitFor(() => expect(requests).toBeGreaterThan(before));
  });
});

describe("BillingCatalogPage — regular member", () => {
  it("goes to the dashboard without asking for the catalog", async () => {
    mockCenterMe(makeCenterMeMember());
    const catalog = mockBillingCatalog([makeCatalogItem({ name: "Áo đồng phục" })]);
    renderCatalogPage();

    expect(await screen.findByText("Trang chủ")).toBeInTheDocument();
    expect(screen.queryByText("Áo đồng phục")).not.toBeInTheDocument();
    expect(catalog.listCalls).toBe(0);
  });
});

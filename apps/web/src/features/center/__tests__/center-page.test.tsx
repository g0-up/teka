import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { useAuthStore } from "@/features/auth";
import { mockInvites } from "@/features/invitation/__tests__/invitation-handlers";
import { API_URL, CATALOG_VERSION, fail, ok } from "@/test/msw/handlers";
import { server } from "@/test/msw/server";
import { pickOption } from "@/test/pick-option";
import { renderWithProviders, signInAs, testPrimaryTeacher } from "@/test/utils";
import { mockViewport } from "@/test/viewport";

import { ClassConfigRedirect } from "../components/class-config-redirect";
import { CenterPage } from "../pages/center-page";
import {
  makeCatalogItem,
  makeCenterMeMember,
  makeCenterMeOwner,
  makeCenterPermissions,
  makeMember,
  makeMemberPermissions,
  mockBillingCatalog,
  mockCenterMe,
  mockCenterPermissions,
  mockSetTransferAccount,
  mockTransferBanks,
} from "./center-handlers";

function renderCenter(route = "/center") {
  signInAs(testPrimaryTeacher);
  return renderWithProviders(<CenterPage />, { route, path: "/center" });
}

/** The signed-in teacher as a roster row, so self-detection has an anchor. */
function selfMember(isOwner: boolean) {
  return makeMember({
    id: testPrimaryTeacher.id,
    full_name: testPrimaryTeacher.full_name,
    phone: testPrimaryTeacher.phone,
    is_owner: isOwner,
  });
}

beforeEach(() => {
  mockViewport(1024);
});

afterEach(() => {
  useAuthStore.getState().clearSession();
});

describe("CenterPage — owner", () => {
  // The owner view always mounts the billing catalog section.
  beforeEach(() => {
    mockBillingCatalog();
  });

  function mockSharedCenter() {
    mockInvites([]);
    return mockCenterMe(
      makeCenterMeOwner({
        members: [selfMember(true), makeMember({ full_name: "Giáo Viên A" })],
      }),
    );
  }

  it("shows the center header, the member roster, and the invite section", async () => {
    mockSharedCenter();
    renderCenter();

    expect(await screen.findByText("Trung Tâm Bình Minh")).toBeInTheDocument();
    expect(screen.getByText("Chủ trung tâm")).toBeInTheDocument();
    expect(screen.getByText("Giáo Viên A")).toBeInTheDocument();
    expect(await screen.findByLabelText("Số điện thoại")).toBeInTheDocument();
    // The role matrix moved to its own page; the card here is only a link.
    expect(screen.getByRole("link", { name: /Phân quyền vai trò/ })).toHaveAttribute(
      "href",
      "/center/permissions",
    );
  });

  it("renames the center through the owner-only dialog", async () => {
    mockSharedCenter();
    let received: { name?: string } = {};
    server.use(
      http.patch(`${API_URL}/centers/me`, async ({ request }) => {
        received = (await request.json()) as typeof received;
        return HttpResponse.json(
          ok(
            makeCenterMeOwner({
              center: { id: "c1", name: "Trung Tâm Hoa Sen", is_owner: true },
              members: [selfMember(true), makeMember({ full_name: "Giáo Viên A" })],
            }),
          ),
        );
      }),
    );
    renderCenter();
    const user = userEvent.setup();

    await user.click(await screen.findByRole("button", { name: "Đổi tên trung tâm" }));
    const input = await screen.findByLabelText("Tên trung tâm");
    await user.clear(input);
    await user.type(input, "Trung Tâm Hoa Sen");
    await user.click(screen.getByRole("button", { name: "Lưu thay đổi" }));

    expect(await screen.findByText("Đã đổi tên trung tâm")).toBeInTheDocument();
    expect(received).toEqual({ name: "Trung Tâm Hoa Sen" });
    expect(await screen.findByText("Trung Tâm Hoa Sen")).toBeInTheDocument();
  });

  it("disables a member's login after a confirm that says the data stays", async () => {
    // Post-refetch roster no longer contains the disabled teacher.
    mockInvites([]);
    mockCenterMe(
      makeCenterMeOwner({
        members: [selfMember(true), makeMember({ full_name: "Giáo Viên A" })],
      }),
      makeCenterMeOwner({ members: [selfMember(true)] }),
    );
    let deletedPath = "";
    server.use(
      http.delete(`${API_URL}/centers/me/members/:teacherId`, ({ params }) => {
        deletedPath = String(params.teacherId);
        return new HttpResponse(null, { status: 204 });
      }),
    );
    renderCenter();
    const user = userEvent.setup();

    const row = (await screen.findByText("Giáo Viên A")).closest("li");
    if (!row) {
      throw new Error("member row not rendered as a list item");
    }
    await user.click(within(row).getByRole("button", { name: "Xoá Giáo Viên A" }));
    expect(await screen.findByText(/ở lại trung tâm/)).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Vô hiệu hoá đăng nhập" }));

    expect(await screen.findByText("Đã vô hiệu hoá đăng nhập")).toBeInTheDocument();
    expect(deletedPath).not.toBe("");
    await waitFor(() => expect(screen.queryByText("Giáo Viên A")).not.toBeInTheDocument());
  });

  it("surfaces a failure toast when disabling a member errors", async () => {
    mockSharedCenter();
    server.use(
      http.delete(`${API_URL}/centers/me/members/:teacherId`, () =>
        HttpResponse.json(fail("INTERNAL_ERROR", "boom"), { status: 500 }),
      ),
    );
    renderCenter();
    const user = userEvent.setup();

    const row = (await screen.findByText("Giáo Viên A")).closest("li");
    if (!row) {
      throw new Error("member row not rendered as a list item");
    }
    await user.click(within(row).getByRole("button", { name: "Xoá Giáo Viên A" }));
    await user.click(await screen.findByRole("button", { name: "Vô hiệu hoá đăng nhập" }));

    expect(await screen.findByText("Có lỗi xảy ra, thử lại sau")).toBeInTheDocument();
    // Roster row + the still-open confirm dialog both name the member.
    expect(screen.getAllByText("Giáo Viên A").length).toBeGreaterThan(0);
  });

  it("shows a server error on the rename form without closing the dialog", async () => {
    mockSharedCenter();
    server.use(
      http.patch(`${API_URL}/centers/me`, () =>
        HttpResponse.json(fail("INTERNAL_ERROR", "Không đổi được tên"), { status: 500 }),
      ),
    );
    renderCenter();
    const user = userEvent.setup();

    await user.click(await screen.findByRole("button", { name: "Đổi tên trung tâm" }));
    await user.click(screen.getByRole("button", { name: "Lưu thay đổi" }));

    expect(await screen.findByText("Không đổi được tên")).toBeInTheDocument();
    expect(screen.getByLabelText("Tên trung tâm")).toBeInTheDocument();
  });

  it("converges on 404 when the member is already disabled — no red error", async () => {
    mockSharedCenter();
    server.use(
      http.delete(`${API_URL}/centers/me/members/:teacherId`, () =>
        HttpResponse.json(
          { success: false, error: { code: "NOT_FOUND", message: "member not found" } },
          { status: 404 },
        ),
      ),
    );
    renderCenter();
    const user = userEvent.setup();

    const row = (await screen.findByText("Giáo Viên A")).closest("li");
    if (!row) {
      throw new Error("member row not rendered as a list item");
    }
    await user.click(within(row).getByRole("button", { name: "Xoá Giáo Viên A" }));
    await user.click(await screen.findByRole("button", { name: "Vô hiệu hoá đăng nhập" }));

    expect(await screen.findByText("Đã vô hiệu hoá đăng nhập")).toBeInTheDocument();
    expect(screen.queryByText("Something went wrong")).not.toBeInTheDocument();
  });

  it("never offers a remove button on the owner's own row", async () => {
    mockSharedCenter();
    renderCenter();

    await screen.findByText("Giáo Viên A");
    expect(
      screen.queryByRole("button", { name: `Xoá ${testPrimaryTeacher.full_name}` }),
    ).not.toBeInTheDocument();
    expect(
      screen.queryByRole("button", {
        name: `Phân quyền cho ${testPrimaryTeacher.full_name}`,
      }),
    ).not.toBeInTheDocument();
  });

  it("grants reports.send through the permissions dialog", async () => {
    mockInvites([]);
    const memberA = makeMember({ full_name: "Giáo Viên A" });
    mockCenterMe(makeCenterMeOwner({ members: [selfMember(true), memberA] }));
    // A single scripted payload: the dialog's own mount refetch would consume
    // a "post-save" second payload early and erase the draft's dirtiness.
    mockCenterPermissions(makeCenterPermissions({ members: [makeMemberPermissions(memberA)] }));
    let targetId = "";
    let received: unknown;
    server.use(
      http.put(
        `${API_URL}/centers/me/members/:teacherId/overrides`,
        async ({ params, request }) => {
          targetId = String(params.teacherId);
          received = await request.json();
          return new HttpResponse(null, { status: 204 });
        },
      ),
    );
    renderCenter();
    const user = userEvent.setup();

    await user.click(await screen.findByRole("button", { name: "Phân quyền cho Giáo Viên A" }));
    const dialog = await screen.findByRole("dialog");
    await within(dialog).findByRole("combobox", { name: "Quyền Gửi báo cáo học phí" });
    await pickOption(user, within(dialog), "Quyền Gửi báo cáo học phí", "Cấp riêng");
    await user.click(within(dialog).getByRole("button", { name: "Lưu thay đổi" }));

    expect(await screen.findByText("Đã lưu phân quyền")).toBeInTheDocument();
    expect(targetId).toBe(memberA.id);
    expect(received).toEqual({
      grants: ["reports.send"],
      denies: [],
      catalog_version: CATALOG_VERSION,
      assignment_version: 1,
    });
  });

  it("clears the reports.send grant through the permissions dialog", async () => {
    mockInvites([]);
    const memberA = makeMember({ full_name: "Giáo Viên A" });
    mockCenterMe(makeCenterMeOwner({ members: [selfMember(true), memberA] }));
    mockCenterPermissions(
      makeCenterPermissions({
        members: [makeMemberPermissions(memberA, { grants: ["reports.send"] })],
      }),
    );
    let received: unknown;
    server.use(
      http.put(`${API_URL}/centers/me/members/:teacherId/overrides`, async ({ request }) => {
        received = await request.json();
        return new HttpResponse(null, { status: 204 });
      }),
    );
    renderCenter();
    const user = userEvent.setup();

    await user.click(await screen.findByRole("button", { name: "Phân quyền cho Giáo Viên A" }));
    const dialog = await screen.findByRole("dialog");
    await within(dialog).findByRole("combobox", { name: "Quyền Gửi báo cáo học phí" });
    await pickOption(user, within(dialog), "Quyền Gửi báo cáo học phí", "Theo vai trò");
    await user.click(within(dialog).getByRole("button", { name: "Lưu thay đổi" }));

    expect(await screen.findByText("Đã lưu phân quyền")).toBeInTheDocument();
    expect(received).toEqual({
      grants: [],
      denies: [],
      catalog_version: CATALOG_VERSION,
      assignment_version: 1,
    });
  });

  it("surfaces a failure toast when the override save errors", async () => {
    mockInvites([]);
    const memberA = makeMember({ full_name: "Giáo Viên A" });
    mockCenterMe(makeCenterMeOwner({ members: [selfMember(true), memberA] }));
    mockCenterPermissions(makeCenterPermissions({ members: [makeMemberPermissions(memberA)] }));
    server.use(
      http.put(`${API_URL}/centers/me/members/:teacherId/overrides`, () =>
        HttpResponse.json(fail("INTERNAL_ERROR", "boom"), { status: 500 }),
      ),
    );
    renderCenter();
    const user = userEvent.setup();

    await user.click(await screen.findByRole("button", { name: "Phân quyền cho Giáo Viên A" }));
    const dialog = await screen.findByRole("dialog");
    await within(dialog).findByRole("combobox", { name: "Quyền Gửi báo cáo học phí" });
    await pickOption(user, within(dialog), "Quyền Gửi báo cáo học phí", "Cấp riêng");
    await user.click(within(dialog).getByRole("button", { name: "Lưu thay đổi" }));

    expect(await screen.findByText("Có lỗi xảy ra, thử lại sau")).toBeInTheDocument();
  });
});

describe("CenterPage — regular member", () => {
  function mockMemberView() {
    return mockCenterMe(makeCenterMeMember({ center_name: "Trung Tâm Bình Minh" }));
  }

  it("never shows nor fetches the billing catalog", async () => {
    mockMemberView();
    const catalog = mockBillingCatalog([makeCatalogItem({ name: "Áo đồng phục" })]);
    renderCenter("/center#danh-muc-hoc-phi");

    expect(await screen.findByText("Thành viên")).toBeInTheDocument();
    expect(screen.queryByRole("heading", { name: "Danh mục học phí" })).not.toBeInTheDocument();
    expect(screen.queryByText("Áo đồng phục")).not.toBeInTheDocument();
    expect(catalog.listCalls).toBe(0);
  });

  it("shows only the center name and the member badge, no owner-only controls", async () => {
    mockMemberView();
    renderCenter();

    expect(await screen.findByText("Trung Tâm Bình Minh")).toBeInTheDocument();
    expect(screen.getByText("Thành viên")).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Đổi tên trung tâm" })).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: /^Xoá / })).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: /quyền gửi báo cáo/ })).not.toBeInTheDocument();
    expect(screen.queryByLabelText("Số điện thoại")).not.toBeInTheDocument();
    expect(screen.queryByText("Thông tin chuyển khoản")).not.toBeInTheDocument();
    expect(
      screen.queryByRole("button", { name: "Sửa thông tin chuyển khoản" }),
    ).not.toBeInTheDocument();
  });
});

describe("CenterPage — transfer account", () => {
  beforeEach(() => {
    mockBillingCatalog();
    mockInvites([]);
  });

  const saved = {
    bank_bin: "970436",
    bank_name: "Vietcombank",
    account_number: "0123456789",
    account_holder: "Trung tâm Bình Minh",
  };

  function mockOwner(account: typeof saved | null, updatedAt: string | null = null) {
    return mockCenterMe(
      makeCenterMeOwner({
        center: { transfer_account: account, transfer_info_updated_at: updatedAt },
        members: [selfMember(true)],
      }),
    );
  }

  async function openDialog() {
    const user = userEvent.setup();
    await user.click(await screen.findByRole("button", { name: "Sửa thông tin chuyển khoản" }));
    const dialog = await screen.findByRole("dialog", { name: "Sửa thông tin chuyển khoản" });
    return {
      user,
      dialog,
      number: within(dialog).getByLabelText("Số tài khoản"),
      holder: within(dialog).getByLabelText("Chủ tài khoản"),
    };
  }

  it("says the account is missing until the owner sets one", async () => {
    mockOwner(null);
    const banks = mockTransferBanks();
    renderCenter();

    expect(await screen.findByText("Chưa có")).toBeInTheDocument();
    expect(screen.queryByText(/Cập nhật lúc/)).not.toBeInTheDocument();
    expect(banks.calls).toBe(0);
  });

  it("shows the bank, number and holder and when they last changed", async () => {
    mockOwner(saved, "2026-12-15T02:00:00Z");
    renderCenter();

    expect(await screen.findByText("Vietcombank")).toBeInTheDocument();
    expect(screen.getByText("0123456789")).toBeInTheDocument();
    expect(screen.getByText("Trung tâm Bình Minh")).toBeInTheDocument();
    expect(screen.getByText("Ngân hàng")).toBeInTheDocument();
    expect(screen.getByText("Số tài khoản")).toBeInTheDocument();
    expect(screen.getByText("Chủ tài khoản")).toBeInTheDocument();
    expect(screen.getByText(/Cập nhật lúc \d{2}\/12\/2026/)).toBeInTheDocument();
  });

  it("saves the picked bank with a cleaned number and shows it without a refetch", async () => {
    const me = mockOwner(null);
    const banks = mockTransferBanks();
    const put = mockSetTransferAccount();
    renderCenter();
    const { user, dialog, number, holder } = await openDialog();

    await waitFor(() =>
      expect(within(dialog).getByRole("combobox", { name: /Ngân hàng/ })).toBeEnabled(),
    );
    await pickOption(user, within(dialog), /Ngân hàng/, /^ACB/);
    await user.type(number, " 9704 1234 5678 ");
    await user.type(holder, "  Cô Lan  ");
    await user.click(within(dialog).getByRole("button", { name: "Lưu thay đổi" }));

    expect(await screen.findByText("Đã lưu thông tin chuyển khoản")).toBeInTheDocument();
    expect(put.bodies).toEqual([
      { bank_bin: "970416", account_number: "970412345678", account_holder: "Cô Lan" },
    ]);
    expect(await screen.findByText("ACB")).toBeInTheDocument();
    expect(screen.getByText("970412345678")).toBeInTheDocument();
    expect(screen.getByText(/Cập nhật lúc/)).toBeInTheDocument();
    expect(me.calls).toBe(1);
    expect(banks.calls).toBe(1);
  });

  it("opens with the saved account and clears it with the delete action", async () => {
    mockOwner(saved);
    mockTransferBanks();
    const put = mockSetTransferAccount();
    renderCenter();
    const { user, dialog, number, holder } = await openDialog();

    expect(number).toHaveValue("0123456789");
    expect(holder).toHaveValue("Trung tâm Bình Minh");
    expect(within(dialog).getByRole("combobox", { name: /Ngân hàng/ })).toHaveTextContent(
      "Vietcombank",
    );
    await user.click(within(dialog).getByRole("button", { name: "Xoá thông tin chuyển khoản" }));

    expect(await screen.findByText("Đã xoá thông tin chuyển khoản")).toBeInTheDocument();
    expect(put.bodies).toEqual([{ bank_bin: "", account_number: "", account_holder: "" }]);
    expect(await screen.findByText("Chưa có")).toBeInTheDocument();
  });

  it("offers no delete action while nothing is saved", async () => {
    mockOwner(null);
    mockTransferBanks();
    renderCenter();
    const { dialog } = await openDialog();

    expect(
      within(dialog).queryByRole("button", { name: "Xoá thông tin chuyển khoản" }),
    ).not.toBeInTheDocument();
  });

  it("names each missing or invalid field without sending anything", async () => {
    mockOwner(null);
    mockTransferBanks();
    const put = mockSetTransferAccount();
    renderCenter();
    const { user, dialog, number } = await openDialog();

    await user.type(number, "12-34");
    await user.click(within(dialog).getByRole("button", { name: "Lưu thay đổi" }));

    await waitFor(() =>
      expect(
        within(dialog)
          .getAllByRole("alert")
          .map((alert) => alert.textContent),
      ).toEqual(["Chọn ngân hàng", "Số tài khoản gồm 4–30 chữ hoặc số", "Nhập tên chủ tài khoản"]),
    );
    expect(number).toHaveAttribute("aria-invalid", "true");
    expect(put.bodies).toEqual([]);
  });

  it("puts the server's field error on its input and keeps the dialog open", async () => {
    mockOwner(saved);
    mockTransferBanks();
    mockSetTransferAccount({
      status: 422,
      code: "VALIDATION_ERROR",
      message: "invalid transfer account",
      fields: { account_number: "must be 4 to 30 letters or digits" },
    });
    renderCenter();
    const { user, dialog, number } = await openDialog();

    await user.click(within(dialog).getByRole("button", { name: "Lưu thay đổi" }));

    expect(
      await within(dialog).findByText("must be 4 to 30 letters or digits"),
    ).toBeInTheDocument();
    expect(number).toHaveAttribute("aria-invalid", "true");
    expect(screen.getByRole("dialog", { name: "Sửa thông tin chuyển khoản" })).toBeInTheDocument();
    expect(screen.queryByText("Đã lưu thông tin chuyển khoản")).not.toBeInTheDocument();
  });

  it("says when the bank list cannot load", async () => {
    mockOwner(null);
    mockTransferBanks({ fails: true });
    renderCenter();
    const { dialog } = await openDialog();

    expect(
      await within(dialog).findByText("Không tải được danh sách ngân hàng"),
    ).toBeInTheDocument();
    expect(within(dialog).getByRole("combobox", { name: /Ngân hàng/ })).toBeDisabled();
  });
});

describe("CenterPage — billing catalog", () => {
  function renderOwnerCatalog(items = [] as ReturnType<typeof makeCatalogItem>[]) {
    mockInvites([]);
    mockCenterMe(makeCenterMeOwner({ members: [selfMember(true)] }));
    const catalog = mockBillingCatalog(items);
    renderCenter();
    return { catalog, user: userEvent.setup() };
  }

  async function findCard(name: string) {
    return screen.findByRole("region", { name });
  }

  it("explains each list while it is empty", async () => {
    renderOwnerCatalog();

    expect(await screen.findByRole("heading", { name: "Danh mục học phí" })).toBeInTheDocument();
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
    mockInvites([]);
    mockCenterMe(makeCenterMeOwner({ members: [selfMember(true)] }));
    let requests = 0;
    server.use(
      http.get(`${API_URL}/billing-catalog`, () => {
        requests += 1;
        return HttpResponse.json(fail("INTERNAL_ERROR", "internal server error"), { status: 500 });
      }),
    );
    renderCenter();
    const user = userEvent.setup();

    const alert = await screen.findByRole("alert");
    expect(alert).toHaveTextContent("Không tải được danh mục học phí");
    const before = requests;
    await user.click(within(alert).getByRole("button", { name: "Thử lại" }));
    await waitFor(() => expect(requests).toBeGreaterThan(before));
  });

  it("scrolls to the section when the page is opened at its anchor", async () => {
    const scroll = vi.spyOn(Element.prototype, "scrollIntoView");
    mockInvites([]);
    mockCenterMe(makeCenterMeOwner({ members: [selfMember(true)] }));
    mockBillingCatalog();
    renderCenter("/center#danh-muc-hoc-phi");

    const heading = await screen.findByRole("heading", { name: "Danh mục học phí" });
    const section = heading.closest("section");
    expect(section).toHaveAttribute("id", "danh-muc-hoc-phi");
    await waitFor(() => expect(scroll.mock.contexts).toContain(section));
    scroll.mockRestore();
  });
});

describe("CenterPage — degraded states", () => {
  it("shows a static error with a retry that refetches when the center cannot be loaded", async () => {
    let requests = 0;
    server.use(
      http.get(`${API_URL}/centers/me`, () => {
        requests += 1;
        return HttpResponse.json(fail("INTERNAL_ERROR", "internal server error"), { status: 500 });
      }),
    );
    const user = userEvent.setup();
    renderCenter();

    const alert = await screen.findByRole("alert");
    expect(alert).toHaveTextContent("Không tải được thông tin trung tâm");
    // The API's own message never reaches the page; the copy is the web's.
    expect(screen.queryByText(/internal server error/i)).not.toBeInTheDocument();

    const before = requests;
    await user.click(within(alert).getByRole("button", { name: "Thử lại" }));
    await waitFor(() => expect(requests).toBeGreaterThan(before));
  });
});

describe("ClassConfigRedirect", () => {
  it("replaces old /center/class-config links with the center page", async () => {
    const { router } = renderWithProviders(<ClassConfigRedirect />, {
      route: "/center/class-config",
      path: "/center/class-config",
      extraRoutes: [{ path: "/center", element: <p>Cài đặt trung tâm</p> }],
    });

    expect(await screen.findByText("Cài đặt trung tâm")).toBeInTheDocument();
    expect(router.state.location.pathname).toBe("/center");
    expect(router.state.historyAction).toBe("REPLACE");
  });
});

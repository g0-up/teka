import { act, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { afterEach, beforeEach, describe, expect, it } from "vitest";

import { useAuthStore } from "@/features/auth";
import { mockTemplates } from "@/features/group-notice/__tests__/group-notice-handlers";
import { API_URL } from "@/test/msw/handlers";
import { server } from "@/test/msw/server";
import { pickOption } from "@/test/pick-option";
import { renderWithProviders, signInAs, testPrimaryTeacher } from "@/test/utils";
import { mockViewport } from "@/test/viewport";

import { BillingSettingsPage } from "../pages/billing-settings-page";
import {
  makeCenterMeMember,
  makeCenterMeOwner,
  makeMember,
  mockCenterMe,
  mockSetTransferAccount,
  mockTransferBanks,
} from "./center-handlers";

function renderSettingsPage() {
  signInAs(testPrimaryTeacher);
  return renderWithProviders(<BillingSettingsPage />, {
    route: "/billing-settings",
    path: "/billing-settings",
    extraRoutes: [{ path: "/", element: <p>Trang chủ</p> }],
  });
}

beforeEach(() => {
  mockViewport(1024);
});

afterEach(() => {
  useAuthStore.getState().clearSession();
  server.events.removeAllListeners("request:start");
});

describe("BillingSettingsPage — transfer account", () => {
  beforeEach(() => {
    mockTemplates();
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
        members: [makeMember({ id: testPrimaryTeacher.id, is_owner: true })],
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
    renderSettingsPage();

    expect(await screen.findByText("Chưa có")).toBeInTheDocument();
    expect(screen.queryByText(/Cập nhật lúc/)).not.toBeInTheDocument();
    expect(banks.calls).toBe(0);
  });

  it("shows the bank, number and holder and when they last changed", async () => {
    mockOwner(saved, "2026-12-15T02:00:00Z");
    renderSettingsPage();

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
    renderSettingsPage();
    const { user, dialog, number, holder } = await openDialog();

    await waitFor(() =>
      expect(within(dialog).getByRole("combobox", { name: /Ngân hàng/ })).toBeEnabled(),
    );
    await pickOption(user, within(dialog), /Ngân hàng/, /^ACB/);
    await user.type(number, " 9704 1234 5678 ");
    await user.type(holder, "  Cô Lan  ");
    const readsBeforeSave = me.calls;
    await user.click(within(dialog).getByRole("button", { name: "Lưu thay đổi" }));

    expect(await screen.findByText("Đã lưu thông tin chuyển khoản")).toBeInTheDocument();
    expect(put.bodies).toEqual([
      { bank_bin: "970416", account_number: "970412345678", account_holder: "Cô Lan" },
    ]);
    expect(await screen.findByText("ACB")).toBeInTheDocument();
    expect(screen.getByText("970412345678")).toBeInTheDocument();
    expect(screen.getByText(/Cập nhật lúc/)).toBeInTheDocument();
    expect(me.calls).toBe(readsBeforeSave);
    expect(banks.calls).toBe(1);
  });

  it("opens with the saved account and clears it with the delete action", async () => {
    mockOwner(saved);
    mockTransferBanks();
    const put = mockSetTransferAccount();
    renderSettingsPage();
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
    renderSettingsPage();
    const { dialog } = await openDialog();

    expect(
      within(dialog).queryByRole("button", { name: "Xoá thông tin chuyển khoản" }),
    ).not.toBeInTheDocument();
  });

  it("names each missing or invalid field without sending anything", async () => {
    mockOwner(null);
    mockTransferBanks();
    const put = mockSetTransferAccount();
    renderSettingsPage();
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
    renderSettingsPage();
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
    renderSettingsPage();
    const { dialog } = await openDialog();

    expect(
      await within(dialog).findByText("Không tải được danh sách ngân hàng"),
    ).toBeInTheDocument();
    expect(within(dialog).getByRole("combobox", { name: /Ngân hàng/ })).toBeDisabled();
  });
});

describe("BillingSettingsPage — page sections", () => {
  it("shows the Zalo group templates under the transfer account", async () => {
    mockTemplates();
    mockCenterMe(makeCenterMeOwner());
    renderSettingsPage();

    const templates = await screen.findByRole("region", { name: "Mẫu tin nhóm Zalo" });
    expect(await within(templates).findByLabelText("Cách tính học phí")).toBeInTheDocument();
  });

  it("offers a retry when a reload of the center fails", async () => {
    mockTemplates();
    mockCenterMe(makeCenterMeOwner());
    const { queryClient } = renderSettingsPage();
    await screen.findByRole("region", { name: "Mẫu tin nhóm Zalo" });

    server.use(http.get(`${API_URL}/centers/me`, () => HttpResponse.error()));
    await act(() => queryClient.invalidateQueries());
    expect(await screen.findByText("Không tải được cấu hình học phí")).toBeInTheDocument();

    mockCenterMe(makeCenterMeOwner());
    await userEvent.click(screen.getByRole("button", { name: "Thử lại" }));
    expect(await screen.findByRole("region", { name: "Mẫu tin nhóm Zalo" })).toBeInTheDocument();
  });
});

describe("BillingSettingsPage — regular member", () => {
  it("goes to the dashboard without asking for the settings", async () => {
    mockCenterMe(makeCenterMeMember());
    const banks = mockTransferBanks();
    const requested: string[] = [];
    server.events.on("request:start", ({ request }) => {
      requested.push(new URL(request.url).pathname);
    });
    renderSettingsPage();

    expect(await screen.findByText("Trang chủ")).toBeInTheDocument();
    expect(banks.calls).toBe(0);
    expect(requested.filter((path) => path.includes("group-notice"))).toEqual([]);
  });
});

import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { afterEach, beforeEach, describe, expect, it } from "vitest";

import { useAuthStore } from "@/features/auth";
import { API_URL, fail, ok } from "@/test/msw/handlers";
import { server } from "@/test/msw/server";
import { renderWithProviders, signInAs, testPrimaryTeacher } from "@/test/utils";

import { NotificationsPage } from "../pages/notifications-page";
import {
  collectionsHandlers,
  contactTwoChildren,
  contactUnderpaid,
  fixturePeriod,
  resetCollectionsStore,
  seedOldRunFailure,
} from "./collections-handlers";

/**
 * Filled (`primary`/`secondary`) `HvButton`s inside one action area. A
 * `Link` styled with `hvButtonVariants` carries no `data-hv-variant`, so it is
 * deliberately not counted.
 */
function filledButtons(area: HTMLElement): Element[] {
  return Array.from(
    area.querySelectorAll('[data-hv-variant="primary"], [data-hv-variant="secondary"]'),
  );
}

function renderNotificationsPage() {
  signInAs(testPrimaryTeacher);
  return renderWithProviders(<NotificationsPage />, {
    route: `/notifications/${fixturePeriod.id}`,
    path: "/notifications/:periodId",
  });
}

beforeEach(() => {
  resetCollectionsStore();
  server.use(...collectionsHandlers);
});

afterEach(() => {
  useAuthStore.getState().clearSession();
});

describe("NotificationsPage", () => {
  it("shows an empty state with an explicit generate button and never auto-calls bulk on mount", async () => {
    renderNotificationsPage();

    // The empty state must be visible without any user interaction — proving
    // no effect fired the non-idempotent bulk-send call on mount.
    expect(await screen.findByText("Chưa có thông báo nào cho kỳ này.")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Tạo thông báo học phí" })).toBeInTheDocument();
    expect(screen.queryAllByRole("button", { name: "Sao chép" })).toHaveLength(0);
    expect(screen.queryByText(contactTwoChildren.full_name)).not.toBeInTheDocument();
  });

  it("renders exactly one message card per contact after an explicit generate click, never one per child", async () => {
    const user = userEvent.setup();
    renderNotificationsPage();

    // Wait for the ledger fetch to settle (empty state stable) before
    // clicking, so the click lands on the persistent empty-state button
    // rather than the transient header button shown while it's still loading.
    await screen.findByText("Chưa có thông báo nào cho kỳ này.");
    await user.click(screen.getByRole("button", { name: "Tạo thông báo học phí" }));

    // contactTwoChildren has two invoices (two children, two classes) but the
    // bulk-send response groups by contact, so its name must appear once.
    await waitFor(() => expect(screen.getAllByText(contactTwoChildren.full_name)).toHaveLength(1));

    // All four fixture contacts get a card for the "statements" purpose.
    expect(screen.getAllByRole("button", { name: "Sao chép" })).toHaveLength(4);
  });

  it("marks a contact's message as sent and reflects the status without affecting others", async () => {
    const user = userEvent.setup();
    renderNotificationsPage();

    await screen.findByText("Chưa có thông báo nào cho kỳ này.");
    await user.click(screen.getByRole("button", { name: "Tạo thông báo học phí" }));

    await waitFor(() => expect(screen.getAllByText(contactTwoChildren.full_name)).toHaveLength(1));
    expect(screen.queryByText("✓ Đã gửi")).not.toBeInTheDocument();

    // Fixture contacts are generated in the same order the store's invoices
    // list them: contactTwoChildren, contactSingleChildOwing, contactUnderpaid,
    // contactTwoChildrenOwing — so contactUnderpaid's card is index 2.
    const markSentButtons = screen.getAllByRole("button", { name: "Đã gửi" });
    expect(markSentButtons).toHaveLength(4);
    await user.click(markSentButtons[2]!);

    await waitFor(() => expect(screen.getAllByText("✓ Đã gửi")).toHaveLength(1));

    const updatedButtons = screen.getAllByRole("button", { name: "Đã gửi" });
    expect(updatedButtons[2]).toBeDisabled();
    // Every other contact's message stays untouched.
    expect(updatedButtons[0]).toBeEnabled();
    expect(updatedButtons[1]).toBeEnabled();
    expect(updatedButtons[3]).toBeEnabled();

    expect(screen.getByText(contactUnderpaid.full_name)).toBeInTheDocument();
  });
});

describe("NotificationsPage action hierarchy", () => {
  it("keeps at most one filled button in each action area, before and after generating", async () => {
    const user = userEvent.setup();
    renderNotificationsPage();

    // Empty state: the generate button is the panel's only filled action.
    await screen.findByText("Chưa có thông báo nào cho kỳ này.");
    const panel = screen.getByRole("tabpanel");
    expect(filledButtons(panel).map((button) => button.textContent)).toEqual([
      "Tạo thông báo học phí",
    ]);

    await user.click(screen.getByRole("button", { name: "Tạo thông báo học phí" }));
    await waitFor(() =>
      expect(screen.getAllByRole("button", { name: "Sao chép" })).toHaveLength(4),
    );

    const summary = screen.getByRole("button", { name: "Sao chép tất cả chưa gửi" }).parentElement!;
    expect(filledButtons(summary).length).toBeLessThanOrEqual(1);
    for (const copy of screen.getAllByRole("button", { name: "Sao chép" })) {
      const card = copy.parentElement!;
      expect(filledButtons(card).map((button) => button.textContent)).toEqual(["Đã gửi"]);
    }
  });
});

describe("NotificationsPage member gating (D8)", () => {
  it("renders a read-only ledger without send affordances for a plain member", async () => {
    server.use(
      http.get(`${API_URL}/centers/me`, () =>
        HttpResponse.json(ok({ center_name: "Trung Tâm Bình Minh" })),
      ),
    );
    // A failed personal row from an earlier run keeps the ledger non-empty.
    seedOldRunFailure("Phiên Zalo đã hết hạn");
    renderNotificationsPage();

    expect(
      await screen.findByText(/Việc gửi báo cáo do người được giao quyền hoặc chủ trung tâm/),
    ).toBeInTheDocument();
    // The member still sees what was sent for their period: who, how, status.
    expect(await screen.findByText(contactUnderpaid.full_name)).toBeInTheDocument();
    expect(screen.getByText("Zalo tự động")).toBeInTheDocument();
    expect(screen.getByText("Không gửi được")).toBeInTheDocument();
    // ...but every send affordance is gone (server 403s them regardless).
    expect(screen.queryByRole("button", { name: "Tạo thông báo học phí" })).not.toBeInTheDocument();
    expect(
      screen.queryByRole("button", { name: "Sao chép tất cả chưa gửi" }),
    ).not.toBeInTheDocument();
    expect(screen.queryByRole("radio")).not.toBeInTheDocument();
  });

  it("offers a member without reports.send no button that could start a send", async () => {
    server.use(
      http.get(`${API_URL}/centers/me`, () =>
        HttpResponse.json(ok({ center_name: "Trung Tâm Bình Minh", permissions: [] })),
      ),
    );
    seedOldRunFailure("Phiên Zalo đã hết hạn");
    renderNotificationsPage();

    expect(await screen.findByText(contactUnderpaid.full_name)).toBeInTheDocument();
    // Only the purpose tabs stay interactive: no generate, copy, mark-sent,
    // resume or send button of any variant.
    expect(screen.queryAllByRole("button")).toEqual([]);
    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
  });

  it("shows a static error with a retry when the read-only ledger cannot load", async () => {
    let requests = 0;
    server.use(
      http.get(`${API_URL}/centers/me`, () =>
        HttpResponse.json(ok({ center_name: "Trung Tâm Bình Minh" })),
      ),
      http.get(`${API_URL}/billing-periods/:id/notifications`, () => {
        requests += 1;
        return HttpResponse.json(fail("INTERNAL_ERROR", "internal server error"), {
          status: 500,
        });
      }),
    );
    const user = userEvent.setup();
    renderNotificationsPage();

    const alert = await screen.findByRole("alert");
    expect(alert).toHaveTextContent("Không tải được thông báo của kỳ này");
    expect(screen.queryByText(/internal server error/i)).not.toBeInTheDocument();
    expect(screen.queryByText("Chưa có thông báo nào cho kỳ này.")).not.toBeInTheDocument();

    const before = requests;
    await user.click(within(alert).getByRole("button", { name: "Thử lại" }));
    await waitFor(() => expect(requests).toBeGreaterThan(before));
  });

  it("keeps the full send UI for a member holding reports.send", async () => {
    server.use(
      http.get(`${API_URL}/centers/me`, () =>
        HttpResponse.json(
          ok({ center_name: "Trung Tâm Bình Minh", permissions: ["reports.send"] }),
        ),
      ),
    );
    renderNotificationsPage();

    expect(await screen.findByText("Chưa có thông báo nào cho kỳ này.")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Tạo thông báo học phí" })).toBeInTheDocument();
    expect(screen.getByRole("radio", { name: "Zalo thủ công" })).toBeInTheDocument();
  });
});

describe("NotificationsPage personal send conflicts", () => {
  it("explains a cross-teacher refusal instead of reporting a busy run", async () => {
    server.use(
      http.get(`${API_URL}/me/zalo`, () =>
        HttpResponse.json(
          ok({
            linked: true,
            display_name: "Cô Lan",
            status: "linked",
            linked_at: "2026-08-01T08:00:00Z",
          }),
        ),
      ),
      http.post(`${API_URL}/billing-periods/:id/notifications/bulk`, () =>
        HttpResponse.json(
          fail(
            "CONFLICT",
            "this period belongs to another teacher; zalo_personal sends only their own periods — ask them to send it, or use zalo_manual",
          ),
          { status: 409 },
        ),
      ),
    );
    const user = userEvent.setup();
    renderNotificationsPage();

    await screen.findByText("Chưa có thông báo nào cho kỳ này.");
    await user.click(screen.getByRole("radio", { name: "Gửi qua Zalo (tự động)" }));
    await user.click(screen.getByRole("button", { name: "Tạo thông báo học phí" }));
    const send = await screen.findByRole("button", { name: "Gửi" });
    await waitFor(() => expect(send).toBeEnabled());
    await user.click(send);

    expect(
      await screen.findByText(
        "Kỳ này của giáo viên khác — Zalo cá nhân chỉ gửi kỳ của bạn, hãy chọn Zalo thủ công",
      ),
    ).toBeInTheDocument();
    expect(screen.queryByText("Đang có lượt gửi chạy, đợi xong đã")).not.toBeInTheDocument();
  });

  it("explains a cross-teacher refusal in the confirm dialog when the preview is refused", async () => {
    server.use(
      http.get(`${API_URL}/me/zalo`, () =>
        HttpResponse.json(
          ok({
            linked: true,
            display_name: "Cô Lan",
            status: "linked",
            linked_at: "2026-08-01T08:00:00Z",
          }),
        ),
      ),
      http.get(`${API_URL}/billing-periods/:id/notifications/preview`, () =>
        HttpResponse.json(
          fail(
            "CONFLICT",
            "this period belongs to another teacher; zalo_personal sends only their own periods — ask them to send it, or use zalo_manual",
          ),
          { status: 409 },
        ),
      ),
    );
    const user = userEvent.setup();
    renderNotificationsPage();

    await screen.findByText("Chưa có thông báo nào cho kỳ này.");
    await user.click(screen.getByRole("radio", { name: "Gửi qua Zalo (tự động)" }));
    await user.click(screen.getByRole("button", { name: "Tạo thông báo học phí" }));

    expect(
      await screen.findByText(
        "Kỳ này của giáo viên khác — Zalo cá nhân chỉ gửi kỳ của bạn, hãy chọn Zalo thủ công",
      ),
    ).toBeInTheDocument();
    expect(screen.queryByText(/Không kiểm tra được danh sách bạn bè Zalo/)).not.toBeInTheDocument();
  });

  it("exposes the purpose switch as a keyboard tablist whose selected tab controls a rendered panel", async () => {
    const user = userEvent.setup();
    renderNotificationsPage();

    await screen.findByText("Chưa có thông báo nào cho kỳ này.");
    const tablist = screen.getByRole("tablist", { name: "Loại thông báo" });
    const statements = within(tablist).getByRole("tab", { name: "Thông báo học phí" });
    const reminder = within(tablist).getByRole("tab", { name: "Nhắc nợ" });
    expect(statements).toHaveAttribute("aria-selected", "true");
    expect(reminder).toHaveAttribute("aria-selected", "false");

    const panel = screen.getByRole("tabpanel", { name: "Thông báo học phí" });
    expect(statements).toHaveAttribute("aria-controls", panel.id);

    statements.focus();
    await user.keyboard("{ArrowRight}");
    expect(reminder).toHaveAttribute("aria-selected", "true");
    expect(reminder).toHaveFocus();
    expect(await screen.findByRole("button", { name: "Tạo nhắc nợ" })).toBeInTheDocument();
    const reminderPanel = screen.getByRole("tabpanel", { name: "Nhắc nợ" });
    expect(document.getElementById(reminder.getAttribute("aria-controls") ?? "")).toBe(
      reminderPanel,
    );

    await user.keyboard("{ArrowLeft}");
    expect(statements).toHaveAttribute("aria-selected", "true");
    expect(statements).toHaveFocus();
  });
});

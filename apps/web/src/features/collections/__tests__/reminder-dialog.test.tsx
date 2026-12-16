import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { useAuthStore } from "@/features/auth";
import { API_URL, fail, ok } from "@/test/msw/handlers";
import { server } from "@/test/msw/server";
import { renderWithProviders, signInAs, testPrimaryTeacher } from "@/test/utils";

import { ReminderDialog, type ReminderTarget } from "../components/reminder-dialog";
import {
  collectionsHandlers,
  contactCycleOwing,
  cycleClass,
  cycleInvoiceOwing,
  cycleStudentOwing,
  fixtureCycleId,
  getCollectionsRequestLog,
  resetCollectionsStore,
} from "./collections-handlers";

const target: ReminderTarget = {
  invoiceId: cycleInvoiceOwing,
  periodId: fixtureCycleId,
  classId: cycleClass.id,
  contactId: contactCycleOwing.id,
  contactName: contactCycleOwing.full_name,
  studentName: cycleStudentOwing,
};

const linkedZaloHandler = http.get(`${API_URL}/me/zalo`, () =>
  HttpResponse.json(
    ok({
      linked: true,
      display_name: "Cô Lan",
      status: "linked",
      linked_at: "2026-08-01T08:00:00Z",
    }),
  ),
);

function renderDialog(onClose = vi.fn()) {
  signInAs(testPrimaryTeacher);
  renderWithProviders(<ReminderDialog target={target} onClose={onClose} />);
  return onClose;
}

function dialog() {
  return screen.getByRole("dialog", { name: `Nhắc nợ · ${cycleStudentOwing}` });
}

beforeEach(() => {
  resetCollectionsStore();
  server.use(...collectionsHandlers);
});

afterEach(() => {
  useAuthStore.getState().clearSession();
});

describe("ReminderDialog", () => {
  it("shows the reminder as the parent reads it, then hands back the text to send by hand", async () => {
    const user = userEvent.setup();
    const onClose = renderDialog();

    expect(
      await within(dialog()).findByText(/\[Nhắc học phí\] Toán 7C · Đợt 2/),
    ).toBeInTheDocument();
    expect(
      within(dialog()).getByText("Zalo chưa liên kết: tạo tin để sao chép và gửi tay."),
    ).toBeInTheDocument();
    await user.click(within(dialog()).getByRole("button", { name: "Gửi lời nhắc" }));

    const manual = await within(dialog()).findByRole("region", { name: "Tin cần gửi tay" });
    expect(within(manual).getByText(`Gửi cho ${contactCycleOwing.full_name}`)).toBeInTheDocument();
    expect(getCollectionsRequestLog().reminders).toHaveLength(1);
    expect(getCollectionsRequestLog().reminders[0]?.body).toMatchObject({ channel: "zalo_manual" });

    await user.click(within(manual).getByRole("button", { name: "Đánh dấu đã gửi" }));
    expect(await within(manual).findByText("Đã gửi")).toBeInTheDocument();
    expect(
      within(dialog()).queryByRole("button", { name: "Gửi lời nhắc" }),
    ).not.toBeInTheDocument();

    await user.click(within(dialog()).getByRole("button", { name: "Xong" }));
    expect(onClose).toHaveBeenCalled();
  });

  it("sends through the linked Zalo account and closes", async () => {
    const user = userEvent.setup();
    server.use(
      linkedZaloHandler,
      http.post(`${API_URL}/billing-periods/:id/notifications/bulk`, () =>
        HttpResponse.json(
          ok({
            queued_count: 1,
            skipped_paid_count: 0,
            collapsed_count: 0,
            run_id: "run-1",
            personal_queued_count: 1,
            fallback_manual_count: 0,
            bulk_text: "",
            rows: [],
          }),
          { status: 201 },
        ),
      ),
    );
    const onClose = renderDialog();

    expect(await within(dialog()).findByText("Lời nhắc gửi qua Zalo của bạn.")).toBeInTheDocument();
    await user.click(await within(dialog()).findByRole("button", { name: "Gửi lời nhắc" }));

    expect(
      await screen.findByText(`Đang gửi lời nhắc cho ${contactCycleOwing.full_name} qua Zalo.`),
    ).toBeInTheDocument();
    await waitFor(() => expect(onClose).toHaveBeenCalled());
  });

  it("closes with a note when the parent no longer owes anything", async () => {
    const user = userEvent.setup();
    server.use(
      http.post(`${API_URL}/billing-periods/:id/notifications/bulk`, () =>
        HttpResponse.json(
          ok({
            queued_count: 0,
            skipped_paid_count: 1,
            collapsed_count: 0,
            run_id: null,
            personal_queued_count: 0,
            fallback_manual_count: 0,
            bulk_text: "",
            rows: [],
          }),
          { status: 201 },
        ),
      ),
    );
    const onClose = renderDialog();

    await within(dialog()).findByText(/\[Nhắc học phí\]/);
    await user.click(within(dialog()).getByRole("button", { name: "Gửi lời nhắc" }));

    expect(
      await screen.findByText("Không có tin nào được tạo: phụ huynh không còn khoản phải đóng."),
    ).toBeInTheDocument();
    expect(onClose).toHaveBeenCalled();
  });

  it("keeps the dialog open and says why when the API refuses the send", async () => {
    const user = userEvent.setup();
    server.use(
      http.post(`${API_URL}/billing-periods/:id/notifications/bulk`, () =>
        HttpResponse.json(fail("FORBIDDEN", "forbidden"), { status: 403 }),
      ),
    );
    const onClose = renderDialog();

    await within(dialog()).findByText(/\[Nhắc học phí\]/);
    await user.click(within(dialog()).getByRole("button", { name: "Gửi lời nhắc" }));

    await waitFor(() =>
      expect(within(dialog()).getByRole("button", { name: "Gửi lời nhắc" })).toBeEnabled(),
    );
    expect(onClose).not.toHaveBeenCalled();
  });

  it("offers a retry when the preview cannot be composed, and sends nothing", async () => {
    const user = userEvent.setup();
    let calls = 0;
    server.use(
      http.get(`${API_URL}/invoices/:id/notice-preview`, () => {
        calls += 1;
        return HttpResponse.json(fail("INTERNAL", "boom"), { status: 500 });
      }),
    );
    renderDialog();

    expect(await within(dialog()).findByText("Không soạn được lời nhắc")).toBeInTheDocument();
    expect(within(dialog()).getByRole("button", { name: "Gửi lời nhắc" })).toBeDisabled();
    await user.click(within(dialog()).getByRole("button", { name: "Thử lại" }));
    await waitFor(() => expect(calls).toBeGreaterThan(1));
    expect(getCollectionsRequestLog().reminders).toHaveLength(0);
  });
});

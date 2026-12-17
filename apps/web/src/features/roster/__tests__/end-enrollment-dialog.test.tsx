import { fireEvent, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { useAuthStore } from "@/features/auth";
import {
  getRefundRequestLog,
  REFUND_INVOICE_ID,
  refundHandlers,
  resetRefundRequestLog,
  seedRefunds,
} from "@/features/tuition/__tests__/tuition-handlers";
import { addDaysIso, localTodayIso } from "@/lib/utils";
import { API_URL, ok } from "@/test/msw/handlers";
import { server } from "@/test/msw/server";
import { pickOption } from "@/test/pick-option";
import { renderWithProviders, signInAs, testPrimaryTeacher } from "@/test/utils";

import { EndEnrollmentDialog } from "../components/end-enrollment-dialog";
import type { Enrollment } from "../schemas/roster-schemas";
import {
  enrollmentActive,
  enrollmentCycle,
  getRosterStore,
  resetRosterStore,
  rosterHandlers,
  seedCycleEnrollment,
} from "./roster-handlers";

/** Text with non-breaking spaces folded, as `formatMoney` writes them. */
function plain(text: string | null | undefined): string {
  return (text ?? "").replace(/\s+/g, " ");
}

function serveMember(permissions: string[]) {
  server.use(
    http.get(`${API_URL}/centers/me`, () =>
      HttpResponse.json(ok({ center_name: "Trung Tâm Bình Minh", permissions })),
    ),
  );
}

function renderDialog(enrollment: Enrollment = enrollmentCycle) {
  const onSuccess = vi.fn();
  const onOpenChange = vi.fn();
  signInAs(testPrimaryTeacher);
  renderWithProviders(
    <EndEnrollmentDialog
      open
      onOpenChange={onOpenChange}
      enrollment={enrollment}
      onSuccess={onSuccess}
    />,
  );
  return { onSuccess, onOpenChange };
}

async function chooseRefund(user: ReturnType<typeof userEvent.setup>) {
  const dialog = await screen.findByRole("dialog", { name: "Kết thúc ghi danh" });
  await user.click(await within(dialog).findByRole("radio", { name: "Có, hoàn học phí" }));
  await within(dialog).findByTestId("end-enrollment-refund-suggestion");
  return dialog;
}

function endedEnrollment(id: string) {
  return getRosterStore().enrollments.find((item) => item.id === id)?.ended_on ?? null;
}

beforeEach(() => {
  resetRosterStore();
  seedCycleEnrollment();
  seedRefunds();
  resetRefundRequestLog();
  server.use(...rosterHandlers, ...refundHandlers);
});

afterEach(() => {
  useAuthStore.getState().clearSession();
});

describe("EndEnrollmentDialog — owner, class billed by cycle", () => {
  it("asks whether to refund before ending", async () => {
    const user = userEvent.setup();
    renderDialog();

    const dialog = await screen.findByRole("dialog", { name: "Kết thúc ghi danh" });
    expect(await within(dialog).findByText("Có hoàn học phí không?")).toBeInTheDocument();
    await user.click(within(dialog).getByRole("button", { name: "Kết thúc" }));

    expect(await within(dialog).findByText("Chọn có hoàn học phí hay không")).toBeInTheDocument();
    expect(endedEnrollment(enrollmentCycle.id)).toBeNull();
    expect(getRefundRequestLog().previews).toHaveLength(0);
  });

  it("suggests the sessions left, summarises what it writes and refunds in one step", async () => {
    const user = userEvent.setup();
    const { onSuccess } = renderDialog();
    const today = localTodayIso();

    const dialog = await chooseRefund(user);
    expect(
      plain(within(dialog).getByTestId("end-enrollment-refund-suggestion").textContent),
    ).toMatch(/^Gợi ý: 3 buổi chưa học từ sau .+ × 200.000 ₫ = 600.000 ₫$/);
    await pickOption(user, within(dialog), /^Lý do hoàn/, "Chuyển nhà");

    const summary = plain(within(dialog).getByTestId("refund-summary").textContent);
    expect(summary).toContain(
      "Thêm dòng giảm 600.000 ₫ (Chuyển nhà) vào phiếu Đợt 2: phải nộp 1.200.000 ₫ → 600.000 ₫.",
    );
    expect(summary).toContain(
      "Ghi khoản chi hoàn tiền 600.000 ₫ cho phụ huynh (đã thu 1.200.000 ₫).",
    );
    expect(summary).toContain("Việc trả tiền cho phụ huynh (tiền mặt hoặc chuyển khoản) làm ngoài");
    expect(within(dialog).getByText("Ghi chú")).toBeInTheDocument();

    await user.click(within(dialog).getByRole("button", { name: "Kết thúc và hoàn tiền" }));

    expect(await screen.findByText("Đã kết thúc ghi danh và ghi khoản hoàn.")).toBeInTheDocument();
    expect(getRefundRequestLog().creates).toEqual([
      {
        enrollmentId: enrollmentCycle.id,
        body: { ended_on: today, reason_item_id: "reason-move", amount: 600000, note: null },
      },
    ]);
    expect(onSuccess).toHaveBeenCalledWith(expect.objectContaining({ ended_on: today }));
    // The refund ends the enrollment itself; the plain end route is not called.
    expect(endedEnrollment(enrollmentCycle.id)).toBeNull();
  });

  it("requires a note once the amount leaves the suggestion", async () => {
    const user = userEvent.setup();
    renderDialog();

    const dialog = await chooseRefund(user);
    await pickOption(user, within(dialog), /^Lý do hoàn/, "Sức khoẻ");
    const amount = within(dialog).getByLabelText("Số tiền hoàn (₫)");
    await user.clear(amount);
    await user.type(amount, "400000");
    expect(within(dialog).getByText("Ghi chú (bắt buộc)")).toBeInTheDocument();
    expect(plain(within(dialog).getByTestId("refund-summary").textContent)).toContain(
      "Ghi khoản chi hoàn tiền 400.000 ₫",
    );

    await user.click(within(dialog).getByRole("button", { name: "Kết thúc và hoàn tiền" }));
    expect(await within(dialog).findByText("Số tiền khác gợi ý: ghi rõ lý do")).toBeInTheDocument();
    expect(getRefundRequestLog().creates).toHaveLength(0);

    await user.type(within(dialog).getByLabelText("Ghi chú (bắt buộc)"), "Nghỉ 2 buổi có báo");
    await user.click(within(dialog).getByRole("button", { name: "Kết thúc và hoàn tiền" }));

    await waitFor(() => expect(getRefundRequestLog().creates).toHaveLength(1));
    expect(getRefundRequestLog().creates[0]?.body).toMatchObject({
      reason_item_id: "reason-health",
      amount: 400000,
      note: "Nghỉ 2 buổi có báo",
    });
  });

  it("asks the preview again for a past end date and then requires the note", async () => {
    const user = userEvent.setup();
    renderDialog();
    const past = addDaysIso(localTodayIso(), -3);

    const dialog = await chooseRefund(user);
    fireEvent.change(within(dialog).getByLabelText("Ngày kết thúc"), { target: { value: past } });

    await waitFor(() =>
      expect(
        plain(within(dialog).getByTestId("end-enrollment-refund-suggestion").textContent),
      ).toMatch(/^Gợi ý: 4 buổi chưa học/),
    );
    expect(getRefundRequestLog().previews.at(-1)).toEqual({
      enrollmentId: enrollmentCycle.id,
      endedOn: past,
    });
    expect(within(dialog).getByText("Ghi chú (bắt buộc)")).toBeInTheDocument();
    await pickOption(user, within(dialog), /^Lý do hoàn/, "Chuyển nhà");
    await user.click(within(dialog).getByRole("button", { name: "Kết thúc và hoàn tiền" }));
    expect(
      await within(dialog).findByText("Ngày kết thúc đã qua: ghi rõ lý do"),
    ).toBeInTheDocument();
  });

  it("says there is no payout when nothing was collected beyond the reduced total", async () => {
    const user = userEvent.setup();
    seedRefunds({ invoiceStatus: "issued", paid: 0 });
    renderDialog();

    const dialog = await chooseRefund(user);
    expect(plain(within(dialog).getByTestId("refund-summary").textContent)).toContain(
      "Không có khoản chi: số đã thu không vượt số còn phải nộp.",
    );
  });

  it("ends without a refund when the owner answers no", async () => {
    const user = userEvent.setup();
    const { onSuccess } = renderDialog();

    const dialog = await screen.findByRole("dialog", { name: "Kết thúc ghi danh" });
    await user.click(
      await within(dialog).findByRole("radio", { name: "Không, chỉ kết thúc ghi danh" }),
    );
    await user.click(within(dialog).getByRole("button", { name: "Kết thúc" }));

    await waitFor(() => expect(onSuccess).toHaveBeenCalled());
    expect(endedEnrollment(enrollmentCycle.id)).toBe(localTodayIso());
    expect(getRefundRequestLog().previews).toHaveLength(0);
    expect(getRefundRequestLog().creates).toHaveLength(0);
  });

  it("offers to delete a draft invoice, which has nothing to refund", async () => {
    const user = userEvent.setup();
    seedRefunds({ invoiceStatus: "draft" });
    renderDialog();

    const dialog = await screen.findByRole("dialog", { name: "Kết thúc ghi danh" });
    await user.click(await within(dialog).findByRole("radio", { name: "Có, hoàn học phí" }));
    expect(await within(dialog).findByText("Phiếu của học sinh còn là nháp")).toBeInTheDocument();
    await user.click(within(dialog).getByRole("button", { name: "Xoá phiếu nháp" }));
    const confirm = await screen.findByRole("dialog", { name: "Xoá phiếu nháp?" });
    await user.click(within(confirm).getByRole("button", { name: "Xoá phiếu nháp" }));

    expect(await screen.findByText("Đã xoá phiếu nháp.")).toBeInTheDocument();
    expect(getRefundRequestLog().discards).toEqual([REFUND_INVOICE_ID]);
    // The preview is asked again and now finds no invoice to refund.
    expect(await within(dialog).findByText("Không hoàn được")).toBeInTheDocument();
    expect(within(dialog).queryByRole("button", { name: "Xoá phiếu nháp" })).toBeNull();
    expect(within(dialog).getByRole("button", { name: "Kết thúc và hoàn tiền" })).toBeDisabled();
  });
});

describe("EndEnrollmentDialog — not the owner", () => {
  it.each([
    ["a `billing.view_all` holder", ["enrollments.end", "billing.read", "billing.view_all"]],
    ["a member", ["enrollments.end"]],
  ])("tells %s only the owner refunds, and ends without one", async (_who, permissions) => {
    const user = userEvent.setup();
    serveMember(permissions);
    const { onSuccess } = renderDialog();

    const dialog = await screen.findByRole("dialog", { name: "Kết thúc ghi danh" });
    expect(
      await within(dialog).findByText(/Chỉ chủ trung tâm mới hoàn học phí được/),
    ).toBeInTheDocument();
    expect(within(dialog).queryByRole("radio")).toBeNull();
    await user.click(within(dialog).getByRole("button", { name: "Kết thúc" }));

    await waitFor(() => expect(onSuccess).toHaveBeenCalled());
    expect(endedEnrollment(enrollmentCycle.id)).toBe(localTodayIso());
    expect(getRefundRequestLog().previews).toHaveLength(0);
  });
});

describe("EndEnrollmentDialog — class billed per session", () => {
  it("keeps the plain end with no refund question", async () => {
    const user = userEvent.setup();
    const { onSuccess } = renderDialog(enrollmentActive);

    const dialog = await screen.findByRole("dialog", { name: "Kết thúc ghi danh" });
    expect(
      await within(dialog).findByText(
        "Học phí được tính tới buổi cuối cùng. Nợ cũ (nếu có) vẫn được giữ.",
      ),
    ).toBeInTheDocument();
    const submit = within(dialog).getByRole("button", { name: "Kết thúc" });
    await waitFor(() => expect(submit).toBeEnabled());
    expect(within(dialog).queryByText("Có hoàn học phí không?")).toBeNull();
    await user.click(submit);

    await waitFor(() => expect(onSuccess).toHaveBeenCalled());
    expect(endedEnrollment(enrollmentActive.id)).toBe(localTodayIso());
    expect(getRefundRequestLog().previews).toHaveLength(0);
  });
});

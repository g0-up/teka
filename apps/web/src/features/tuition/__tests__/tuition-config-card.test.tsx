import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { API_URL, fail } from "@/test/msw/handlers";
import { server } from "@/test/msw/server";
import { renderWithProviders } from "@/test/utils";

import { TuitionConfigCard, type TuitionConfigCardProps } from "../components/tuition-config-card";
import type { ClassTuition } from "../schemas/tuition-schemas";
import {
  buildCycleSummary,
  getCycleRequestLog,
  getTuitionRequestLog,
  resetCycleRequestLog,
  resetTuitionRequestLog,
  seedCycles,
  tuitionClassId,
  tuitionClassWeekdays,
  tuitionHandlers,
} from "./tuition-handlers";

const PRICE_LABEL = "Học phí mỗi buổi (₫)";

const perSession: ClassTuition = {
  model: "per_session",
  session_count: null,
  due_days: null,
  remind_at: null,
};

const cycleOfEight: ClassTuition = { model: "cycle", session_count: 8, due_days: 7, remind_at: 3 };

function renderCard(props: Partial<TuitionConfigCardProps> = {}) {
  const user = userEvent.setup();
  const view = renderWithProviders(
    <TuitionConfigCard
      classId={tuitionClassId}
      classTitle="Toán 6A"
      tuition={perSession}
      defaultUnitPrice={150000}
      weekdays={tuitionClassWeekdays}
      scheduled
      canConfigure
      {...props}
    />,
  );
  const card = screen.getByRole("region", { name: "Học phí của lớp" });
  return { user, card, ...view };
}

describe("TuitionConfigCard", () => {
  beforeEach(() => {
    resetTuitionRequestLog();
    resetCycleRequestLog();
    seedCycles();
    server.use(...tuitionHandlers);
  });

  it("says a per-session class keeps the monthly close, notice and collection", () => {
    const { card } = renderCard();
    expect(within(card).getByRole("radio", { name: /Theo buổi · thu sau/ })).toBeChecked();
    expect(within(card).getByLabelText(PRICE_LABEL)).toHaveValue("150.000");
    expect(within(card).queryByLabelText("Số buổi mỗi đợt")).not.toBeInTheDocument();
    expect(
      within(card).getByText(/Quy trình giữ như hiện tại: Chốt sổ, Gửi thông báo, Thu tiền/),
    ).toBeInTheDocument();
    expect(within(card).getByRole("button", { name: "Lưu cấu hình" })).toBeDisabled();
  });

  it("previews the first cycle in place and saves the owner's cycle setting", async () => {
    const { user, card } = renderCard();

    await user.click(within(card).getByRole("radio", { name: /Theo đợt · thu trước/ }));
    expect(within(card).getByText("Có thay đổi chưa lưu.")).toBeInTheDocument();
    expect(within(card).getByRole("status", { name: "Học phí mỗi đợt" })).toHaveTextContent("…");
    await user.type(within(card).getByLabelText("Số buổi mỗi đợt"), "8");
    expect(within(card).getByRole("status", { name: "Học phí mỗi đợt" })).toHaveTextContent(
      "1.200.000",
    );

    // Mon/Wed/Fri from Monday 21/09: the eighth date is Wednesday 07/10, the
    // fifth (three left) Wednesday 30/09, and the due date a week after 21/09.
    expect(
      await within(card).findByText(
        /Đợt 1 gồm 8 buổi, từ T2 21\/09, học T2, T4, T6, dự kiến kết thúc T4 07\/10/,
      ),
    ).toBeInTheDocument();
    expect(within(card).getByText(/hạn nộp T2 28\/09/)).toBeInTheDocument();
    expect(
      within(card).getByText(/Sau buổi T4 30\/09, khi đợt còn 3 buổi, hệ thống nhắc tạo Đợt 2/),
    ).toBeInTheDocument();

    await user.click(within(card).getByRole("button", { name: "Lưu cấu hình" }));

    expect(await screen.findByText("Đã lưu. Toán 6A thu theo đợt 8 buổi.")).toBeInTheDocument();
    expect(getTuitionRequestLog().updates).toEqual([
      {
        classId: tuitionClassId,
        body: {
          model: "cycle",
          default_unit_price: 150000,
          session_count: 8,
          due_days: 7,
          remind_at: 3,
        },
      },
    ]);
    await waitFor(() =>
      expect(within(card).getByRole("button", { name: "Lưu cấu hình" })).toBeDisabled(),
    );
  });

  it("says when the class's calendar cannot hold a whole cycle", async () => {
    const { user, card } = renderCard({ tuition: cycleOfEight });

    const sessions = within(card).getByLabelText("Số buổi mỗi đợt");
    await user.clear(sessions);
    await user.type(sessions, "30");

    expect(await within(card).findByText("Lịch của lớp chưa đủ cho một đợt")).toBeInTheDocument();
    expect(
      within(card).getByText(
        "Từ T2 21/09 lịch của lớp chỉ còn 24 buổi, chưa đủ 30 buổi cho Đợt 1.",
      ),
    ).toBeInTheDocument();
  });

  it("checks every cycle field against the prototype's rules before saving", async () => {
    const { user, card } = renderCard({ defaultUnitPrice: 0 });

    await user.click(within(card).getByRole("radio", { name: /Theo đợt · thu trước/ }));
    const dueDays = within(card).getByLabelText("Hạn nộp");
    await user.clear(dueDays);
    await user.type(dueDays, "61");
    await user.click(within(card).getByRole("button", { name: "Lưu cấu hình" }));

    expect(await within(card).findByText("Học phí mỗi buổi phải lớn hơn 0.")).toBeInTheDocument();
    expect(within(card).getByText("Số buổi mỗi đợt từ 1 đến 60.")).toBeInTheDocument();
    expect(
      within(card).getByText("Hạn nộp từ 0 đến 60 ngày sau buổi đầu của đợt."),
    ).toBeInTheDocument();

    await user.type(within(card).getByLabelText("Số buổi mỗi đợt"), "3");
    expect(
      await within(card).findByText(
        "Số buổi còn lại để nhắc phải từ 1 và nhỏ hơn số buổi mỗi đợt.",
      ),
    ).toBeInTheDocument();
    expect(within(card).queryByText("Số buổi mỗi đợt từ 1 đến 60.")).not.toBeInTheDocument();
    expect(getTuitionRequestLog().updates).toHaveLength(0);
  });

  it("disables the cycle option for a class without a timetable", () => {
    const { card } = renderCard({ scheduled: false });
    expect(within(card).getByRole("radio", { name: /Theo đợt · thu trước/ })).toBeDisabled();
    expect(
      within(card).getByText("Lớp tự học không có lịch nên chỉ thu theo buổi."),
    ).toBeInTheDocument();
  });

  it("explains a refused cycle when the class lost its timetable meanwhile", async () => {
    server.use(
      http.put(`${API_URL}/classes/:id/tuition`, () =>
        HttpResponse.json(
          fail("TUITION_CYCLE_NEEDS_SCHEDULE", "cycle needs a scheduled class", {
            model: "cycle tuition needs a scheduled class",
          }),
          { status: 409 },
        ),
      ),
    );
    const { user, card } = renderCard();

    await user.click(within(card).getByRole("radio", { name: /Theo đợt · thu trước/ }));
    await user.type(within(card).getByLabelText("Số buổi mỗi đợt"), "8");
    await user.click(within(card).getByRole("button", { name: "Lưu cấu hình" }));

    expect(
      await within(card).findByText("Lớp tự học không có lịch nên chỉ thu theo buổi."),
    ).toBeInTheDocument();
  });

  it("shows a member who is not the owner the setting read-only", () => {
    const { card } = renderCard({ tuition: cycleOfEight, canConfigure: false });

    for (const radio of within(card).getAllByRole("radio")) expect(radio).toBeDisabled();
    expect(within(card).getByLabelText("Số buổi mỗi đợt")).toBeDisabled();
    expect(within(card).getByLabelText(PRICE_LABEL)).toBeDisabled();
    expect(within(card).getByLabelText("Hạn nộp")).toBeDisabled();
    expect(within(card).getByLabelText("Nhắc tạo đợt kế")).toBeDisabled();
    expect(
      within(card).getByText(/Sửa cấu hình học phí cần vai Chủ trung tâm/),
    ).toBeInTheDocument();
    expect(within(card).queryByRole("button", { name: "Lưu cấu hình" })).not.toBeInTheDocument();
  });

  it("keeps a cycle class read-only for a class editor: its price moves with the setting", () => {
    const onSavePrice = vi.fn(() => Promise.resolve());
    const { card } = renderCard({ tuition: cycleOfEight, canConfigure: false, onSavePrice });

    expect(within(card).getByLabelText(PRICE_LABEL)).toBeDisabled();
    expect(within(card).queryByRole("button", { name: "Lưu cấu hình" })).not.toBeInTheDocument();
  });

  it("lets a class editor change a per-session price without the model", async () => {
    const onSavePrice = vi.fn(() => Promise.resolve());
    const { user, card } = renderCard({ canConfigure: false, onSavePrice });

    for (const radio of within(card).getAllByRole("radio")) expect(radio).toBeDisabled();
    expect(
      within(card).getByText("Bạn sửa được học phí mỗi buổi. Đổi cách thu cần vai Chủ trung tâm."),
    ).toBeInTheDocument();
    const price = within(card).getByLabelText(PRICE_LABEL);
    await user.clear(price);
    await user.type(price, "180000");
    await user.click(within(card).getByRole("button", { name: "Lưu cấu hình" }));

    await waitFor(() => expect(onSavePrice).toHaveBeenCalledWith(180000));
    expect(
      await screen.findByText("Đã lưu. Toán 6A thu theo buổi, chốt sổ cuối tháng."),
    ).toBeInTheDocument();
    expect(getTuitionRequestLog().updates).toHaveLength(0);
  });

  it("points the owner to the first cycle once a class turns to cycles", async () => {
    const onOpenFirstCycle = vi.fn();
    const { user, card } = renderCard({ latestCycle: null, onOpenFirstCycle });

    await user.click(within(card).getByRole("radio", { name: /Theo đợt · thu trước/ }));
    await user.type(within(card).getByLabelText("Số buổi mỗi đợt"), "8");
    await user.click(within(card).getByRole("button", { name: "Lưu cấu hình" }));

    expect(
      await screen.findByText("Đã lưu. Toán 6A thu theo đợt 8 buổi. Bước tiếp: mở Đợt 1."),
    ).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Mở Đợt 1" }));
    expect(onOpenFirstCycle).toHaveBeenCalledTimes(1);
  });

  it("keeps a running cycle's figures and refuses a model change until it ends", async () => {
    const running = buildCycleSummary({ passed: 3, remaining: 5, running: true });
    const { user, card } = renderCard({
      tuition: cycleOfEight,
      latestCycle: running,
      modelLocked: true,
    });

    for (const radio of within(card).getAllByRole("radio")) expect(radio).toBeDisabled();
    expect(
      within(card).getByText("Đợt 1 đang chạy: đổi cách thu khi đợt này kết thúc."),
    ).toBeInTheDocument();
    const count = within(card).getByLabelText("Số buổi mỗi đợt");
    await user.clear(count);
    await user.type(count, "10");
    expect(
      within(card).getByText(/Áp dụng từ Đợt 2; Đợt 1 giữ 8 buổi × 150\.000/),
    ).toBeInTheDocument();
    await user.click(within(card).getByRole("button", { name: "Lưu cấu hình" }));

    expect(
      await screen.findByText(/^Đã lưu\. Áp dụng từ Đợt 2; Đợt 1 giữ 8 buổi × 150\.000/),
    ).toBeInTheDocument();
    expect(getTuitionRequestLog().updates[0]?.body.session_count).toBe(10);
  });

  it("asks how to price students who pay another price before leaving cycles", async () => {
    seedCycles().switchPreview = {
      allowed: true,
      coverage_until: "2026-10-07",
      running_cycle_no: null,
      blocking_dates: [],
      class_unit_price: 150000,
      price_mismatches: [
        {
          enrollment_id: "enrollment-9",
          student_id: "student-9",
          student_name: "Lê Chi",
          unit_price: 120000,
        },
      ],
      price_mode_options: ["apply_class_price", "keep"],
    };
    const { user, card } = renderCard({
      tuition: cycleOfEight,
      latestCycle: buildCycleSummary({ passed: 8, remaining: 0 }),
    });

    await user.click(within(card).getByRole("radio", { name: /Theo buổi · thu sau/ }));
    await user.click(within(card).getByRole("button", { name: "Lưu cấu hình" }));

    const dialog = await screen.findByRole("dialog", { name: "Đổi sang thu theo buổi?" });
    expect(
      await within(dialog).findByText(/Các buổi tới hết T4 07\/10 đã tính trong đợt/),
    ).toBeInTheDocument();
    expect(within(dialog).getByText("Lê Chi")).toBeInTheDocument();
    expect(getTuitionRequestLog().updates).toHaveLength(0);
    expect(getCycleRequestLog().switchPreviews).toEqual([150000]);

    const prices = within(dialog).getByRole("radiogroup", { name: "Giá của các học sinh này" });
    expect(within(prices).getByRole("radio", { name: "Áp giá lớp cho tất cả" })).toBeChecked();
    await user.click(within(prices).getByRole("radio", { name: "Giữ giá từng học sinh" }));
    await user.click(within(dialog).getByRole("button", { name: "Đổi sang thu theo buổi" }));

    await waitFor(() => expect(getTuitionRequestLog().updates).toHaveLength(1));
    expect(getTuitionRequestLog().updates[0]?.body).toMatchObject({
      model: "per_session",
      enrollment_price_mode: "keep",
    });
    expect(
      await screen.findByText("Đã lưu. Toán 6A thu theo buổi, chốt sổ cuối tháng."),
    ).toBeInTheDocument();
  });
});

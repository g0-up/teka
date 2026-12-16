import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { API_URL, fail } from "@/test/msw/handlers";
import { server } from "@/test/msw/server";
import { renderWithProviders } from "@/test/utils";

import type { CycleRosterStudent } from "../components/cycle-roster-card";
import { ClassTuitionTab, type ClassTuitionTabProps } from "../pages/class-tuition-tab";
import type { ClassTuition } from "../schemas/tuition-schemas";
import {
  buildCycleCandidate,
  buildCycleInvoice,
  buildCycleSessions,
  buildCycleSummary,
  cycleClassId,
  getCycleRequestLog,
  getCycleStore,
  resetCycleRequestLog,
  resetTuitionRequestLog,
  seedCycles,
  tuitionClassWeekdays,
  tuitionHandlers,
} from "./tuition-handlers";

const cycleOfEight: ClassTuition = { model: "cycle", session_count: 8, due_days: 7, remind_at: 3 };
const perSession: ClassTuition = {
  model: "per_session",
  session_count: null,
  due_days: null,
  remind_at: null,
};

const an: CycleRosterStudent = { enrollmentId: "enrollment-1", studentName: "Nguyễn An" };
const binh: CycleRosterStudent = { enrollmentId: "enrollment-2", studentName: "Trần Bình" };

/** A Monday a week before the seeded first session (Monday 21/09/2026). */
const TODAY = "2026-09-14";

function renderTab(props: Partial<ClassTuitionTabProps> = {}) {
  const user = userEvent.setup();
  const onAddStudent = vi.fn();
  const view = renderWithProviders(
    <ClassTuitionTab
      classId={cycleClassId}
      classTitle="Toán 6A"
      tuition={cycleOfEight}
      defaultUnitPrice={150000}
      weekdays={tuitionClassWeekdays}
      scheduled
      today={TODAY}
      isOwner
      canSeeMoney
      students={[an]}
      onAddStudent={onAddStudent}
      {...props}
    />,
  );
  return { user, onAddStudent, ...view };
}

/** A running first cycle: three of eight sessions behind, An billed, Bình enrolled since. */
function seedRunningCycle() {
  return seedCycles({
    step: 4,
    modelLocked: true,
    cycles: [buildCycleSummary({ passed: 3, remaining: 5, running: true, can_delete: false })],
    invoices: [buildCycleInvoice({ id: "invoice-an", status: "issued" })],
    candidates: [
      buildCycleCandidate(),
      buildCycleCandidate({
        enrollment_id: binh.enrollmentId,
        student_id: "student-2",
        student_name: binh.studentName,
        quantity: 5,
        amount: 750000,
      }),
    ],
    sessions: buildCycleSessions("2026-09-21", 24, { firstCycleNo: 1, perCycle: 8 }),
  });
}

describe("ClassTuitionTab", () => {
  beforeEach(() => {
    resetTuitionRequestLog();
    resetCycleRequestLog();
    seedCycles();
    server.use(...tuitionHandlers);
  });

  it("walks the owner from step 2 to an open first cycle with its own session count", async () => {
    const { user } = renderTab();

    const flow = await screen.findByRole("navigation", { name: "Luồng thu học phí của lớp" });
    expect(within(flow).getByText("Chưa có đợt nào")).toBeInTheDocument();
    const cyclesCard = screen.getByRole("region", { name: "Đợt học phí" });
    expect(
      within(cyclesCard).getByText(/Chưa có đợt nào. Mở Đợt 1 để tạo hoá đơn nháp cho 1 học sinh/),
    ).toBeInTheDocument();
    expect(screen.getByText("Có hoá đơn khi mở Đợt 1")).toBeInTheDocument();

    await user.click(within(flow).getByRole("button", { name: "Mở Đợt 1" }));
    const dialog = await screen.findByRole("dialog", { name: "Mở Đợt 1 · Toán 6A" });
    const count = within(dialog).getByLabelText("Số buổi trong đợt");
    expect(count).toHaveValue(8);
    await user.clear(count);
    await user.type(count, "10");

    // Mon/Wed/Fri from Monday 21/09: the tenth date is Monday 12/10.
    expect(
      await within(dialog).findByText(
        /Đợt 1 gồm 10 buổi, từ T2 21\/09, dự kiến kết thúc T2 12\/10/,
      ),
    ).toBeInTheDocument();
    expect(within(dialog).getByRole("checkbox", { name: /Nguyễn An/ })).toBeChecked();

    await user.click(within(dialog).getByRole("button", { name: "Mở đợt và tạo hoá đơn nháp" }));

    await waitFor(() => expect(getCycleRequestLog().opens).toHaveLength(1));
    expect(getCycleRequestLog().opens[0]?.body).toEqual({
      first_session: "2026-09-21",
      enrollment_ids: ["enrollment-1"],
      session_count: 10,
      due_on: "2026-09-28",
      cycle_no: 1,
    });
    expect(
      await screen.findByText(
        "Đã mở Toán 6A · Đợt 1 và tạo 1 hoá đơn nháp. Chưa gửi gì cho phụ huynh.",
      ),
    ).toBeInTheDocument();
    expect(await screen.findByRole("link", { name: "Mở hoá đơn của Nguyễn An" })).toHaveAttribute(
      "href",
      "/invoices/invoice-1-enrollment-1",
    );
    expect(screen.getByRole("heading", { name: "Đợt 1" })).toBeInTheDocument();
  });

  it("closes the dialog and reloads the cycles when the cycle was opened meanwhile", async () => {
    const { user } = renderTab();
    const flow = await screen.findByRole("navigation", { name: "Luồng thu học phí của lớp" });
    await user.click(within(flow).getByRole("button", { name: "Mở Đợt 1" }));
    const dialog = await screen.findByRole("dialog", { name: "Mở Đợt 1 · Toán 6A" });
    await within(dialog).findByText(/Đợt 1 gồm 8 buổi/);

    // Another tab opens Đợt 1 while this dialog still shows its draft.
    getCycleStore().cycles.push(buildCycleSummary());
    await user.click(within(dialog).getByRole("button", { name: "Mở đợt và tạo hoá đơn nháp" }));

    expect(
      await screen.findByText(
        "Toán 6A · Đợt 1 đã được mở trước đó. Danh sách đợt vừa được tải lại.",
      ),
    ).toBeInTheDocument();
    expect(getCycleRequestLog().opens[0]?.body.cycle_no).toBe(1);
    await waitFor(() =>
      expect(screen.queryByRole("dialog", { name: "Mở Đợt 1 · Toán 6A" })).not.toBeInTheDocument(),
    );
    const cyclesCard = screen.getByRole("region", { name: "Đợt học phí" });
    expect(await within(cyclesCard).findByRole("heading", { name: "Đợt 1" })).toBeInTheDocument();
    expect(getCycleStore().cycles).toHaveLength(1);
  });

  it("refuses an open with no student picked", async () => {
    const { user } = renderTab();
    await user.click(
      within(
        await screen.findByRole("navigation", { name: "Luồng thu học phí của lớp" }),
      ).getByRole("button", { name: "Mở Đợt 1" }),
    );
    const dialog = await screen.findByRole("dialog", { name: "Mở Đợt 1 · Toán 6A" });
    const box = await within(dialog).findByRole("checkbox", { name: /Nguyễn An/ });
    await user.click(box);
    await user.click(within(dialog).getByRole("button", { name: "Mở đợt và tạo hoá đơn nháp" }));
    expect(within(dialog).getByText("Chọn ít nhất một học sinh.")).toBeInTheDocument();
    expect(getCycleRequestLog().opens).toHaveLength(0);
  });

  it("blocks an open the class's calendar cannot hold", async () => {
    seedCycles({ sessions: buildCycleSessions("2026-09-21", 6, null) });
    const { user } = renderTab();
    await user.click(
      within(
        await screen.findByRole("navigation", { name: "Luồng thu học phí của lớp" }),
      ).getByRole("button", { name: "Mở Đợt 1" }),
    );
    const dialog = await screen.findByRole("dialog", { name: "Mở Đợt 1 · Toán 6A" });
    expect(
      await within(dialog).findByText(
        "Lịch của lớp chỉ còn 6 buổi, chưa đủ 8 buổi cho Đợt 1. Giảm số buổi trong đợt hoặc thêm lịch học.",
      ),
    ).toBeInTheDocument();
    expect(
      within(dialog).getByRole("button", { name: "Mở đợt và tạo hoá đơn nháp" }),
    ).toBeDisabled();
  });

  it("words a refused open in Vietnamese", async () => {
    seedCycles().failNext.open = HttpResponse.json(
      fail("CYCLE_CLOSED_MONTH", "the cycle would cover a closed month", undefined, {
        dates: ["2026-09-21"],
        first_allowed: "2026-10-02",
      }),
      { status: 409 },
    );
    const { user } = renderTab();
    await user.click(
      within(
        await screen.findByRole("navigation", { name: "Luồng thu học phí của lớp" }),
      ).getByRole("button", { name: "Mở Đợt 1" }),
    );
    const dialog = await screen.findByRole("dialog", { name: "Mở Đợt 1 · Toán 6A" });
    await within(dialog).findByText(/Đợt 1 gồm 8 buổi/);
    await user.click(within(dialog).getByRole("button", { name: "Mở đợt và tạo hoá đơn nháp" }));
    expect(
      await within(dialog).findByText(
        /Các buổi T2 21\/09 thuộc tháng đã chốt sổ nên không vào đợt được. Đợt sớm nhất bắt đầu T6 02\/10/,
      ),
    ).toBeInTheDocument();
  });

  it("locks the model while a cycle runs and keeps the running cycle's figures", async () => {
    seedRunningCycle();
    renderTab({ students: [an, binh] });

    const card = await screen.findByRole("region", { name: "Học phí của lớp" });
    await waitFor(() =>
      expect(within(card).getByRole("radio", { name: /Theo buổi · thu sau/ })).toBeDisabled(),
    );
    expect(
      within(card).getByText("Đợt 1 đang chạy: đổi cách thu khi đợt này kết thúc."),
    ).toBeInTheDocument();
    expect(
      within(card).getByText(/Áp dụng từ Đợt 2; Đợt 1 giữ 8 buổi × 150\.000/),
    ).toBeInTheDocument();

    const roster = screen.getByRole("region", { name: "Học sinh của lớp · 2" });
    expect(
      within(roster).getByText(
        /Đợt 1 đang chạy: học sinh thêm bây giờ chỉ đóng các buổi còn lại của đợt/,
      ),
    ).toBeInTheDocument();
    expect(await within(roster).findByText("Chưa có phiếu đợt này")).toBeInTheDocument();
    expect(within(roster).getByRole("link", { name: "Mở hoá đơn của Nguyễn An" })).toHaveAttribute(
      "href",
      "/invoices/invoice-an",
    );
  });

  it("creates the missing invoice of a student enrolled mid-cycle", async () => {
    seedRunningCycle();
    const { user } = renderTab({ students: [an, binh] });

    await user.click(await screen.findByRole("button", { name: "Tạo phiếu Đợt 1 cho Trần Bình" }));

    await waitFor(() =>
      expect(getCycleRequestLog().invoices).toEqual([
        { cycleId: "cycle-1", enrollmentId: "enrollment-2" },
      ]),
    );
    expect(await screen.findByText("Đã tạo hoá đơn nháp Đợt 1 cho Trần Bình.")).toBeInTheDocument();
    const roster = screen.getByRole("region", { name: "Học sinh của lớp · 2" });
    expect(await within(roster).findByText(/5 buổi \(vào giữa đợt\)/)).toBeInTheDocument();
  });

  it("offers the next cycle and links each cycle to its collections view", async () => {
    seedCycles({
      step: 5,
      modelLocked: true,
      cycles: [
        buildCycleSummary({
          passed: 6,
          remaining: 2,
          running: true,
          ending_soon: true,
          can_delete: false,
        }),
      ],
      invoices: [buildCycleInvoice({ status: "paid", paid_amount: 1200000 })],
      sessions: buildCycleSessions("2026-09-21", 24, { firstCycleNo: 1, perCycle: 8 }),
      candidates: [buildCycleCandidate({ in_previous_cycle: true })],
    });
    const { user } = renderTab();

    const cyclesCard = await screen.findByRole("region", { name: "Đợt học phí" });
    expect(
      await within(cyclesCard).findByText(/Đợt 1 còn 2 buổi: nên tạo Đợt 2/),
    ).toBeInTheDocument();
    expect(within(cyclesCard).getByRole("link", { name: "Thu tiền" })).toHaveAttribute(
      "href",
      "/collections?view=cycles&cycle_id=cycle-1",
    );
    expect(within(cyclesCard).queryByRole("button", { name: "Xoá đợt" })).not.toBeInTheDocument();

    await user.click(within(cyclesCard).getByRole("button", { name: "Tạo Đợt 2" }));
    const dialog = await screen.findByRole("dialog", { name: "Tạo Đợt 2 · Toán 6A" });
    // The second cycle starts on the ninth date: Friday 09/10.
    expect(await within(dialog).findByText("T6 09/10")).toBeInTheDocument();
    expect(within(dialog).getByText(/Đợt 1 kết thúc T4 07\/10/)).toBeInTheDocument();
    expect(within(dialog).getByRole("checkbox", { name: /Nguyễn An/ })).toBeChecked();
    await user.click(within(dialog).getByRole("button", { name: "Tạo hoá đơn nháp" }));

    await waitFor(() => expect(getCycleRequestLog().opens).toHaveLength(1));
    const body = getCycleRequestLog().opens[0]?.body;
    expect(body?.cycle_no).toBe(2);
    expect(body?.first_session).toBeUndefined();
    expect(
      await screen.findByText(
        "Đã tạo Toán 6A · Đợt 2 và 1 hoá đơn nháp. Chưa gửi gì cho phụ huynh.",
      ),
    ).toBeInTheDocument();
  });

  it("deletes the latest cycle with its draft invoices after confirmation", async () => {
    seedCycles({
      step: 3,
      cycles: [buildCycleSummary()],
      invoices: [buildCycleInvoice()],
    });
    const { user } = renderTab();

    const cyclesCard = await screen.findByRole("region", { name: "Đợt học phí" });
    await user.click(await within(cyclesCard).findByRole("button", { name: "Xoá đợt" }));
    const dialog = await screen.findByRole("dialog", { name: "Xoá Đợt 1 · Toán 6A?" });
    expect(
      await within(dialog).findByText("1 hoá đơn nháp sẽ bị xoá cùng đợt:"),
    ).toBeInTheDocument();
    await user.click(within(dialog).getByRole("button", { name: "Xoá đợt" }));

    await waitFor(() => expect(getCycleRequestLog().deletes).toEqual(["cycle-1"]));
    expect(
      await screen.findByText("Đã xoá Toán 6A · Đợt 1 và 1 hoá đơn nháp."),
    ).toBeInTheDocument();
    expect(await within(cyclesCard).findByText(/Chưa có đợt nào. Mở Đợt 1/)).toBeInTheDocument();
  });

  it("explains a delete the API refuses", async () => {
    const store = seedCycles({
      step: 3,
      cycles: [buildCycleSummary()],
      invoices: [buildCycleInvoice()],
    });
    store.failNext.delete = HttpResponse.json(
      fail("CYCLE_NOT_DELETABLE", "the cycle has issued invoices; void them or keep the cycle"),
      { status: 409 },
    );
    const { user } = renderTab();

    await user.click(await screen.findByRole("button", { name: "Xoá đợt" }));
    const dialog = await screen.findByRole("dialog", { name: "Xoá Đợt 1 · Toán 6A?" });
    await user.click(within(dialog).getByRole("button", { name: "Xoá đợt" }));
    expect(
      await screen.findByText(/Chỉ xoá được đợt mới nhất khi chưa có hoá đơn nào được phát hành/),
    ).toBeInTheDocument();
  });

  it("shows a billing reader the cycles without any owner action", async () => {
    seedRunningCycle();
    renderTab({ isOwner: false, students: [an, binh] });

    const cyclesCard = await screen.findByRole("region", { name: "Đợt học phí" });
    expect(within(cyclesCard).getByRole("heading", { name: "Đợt 1" })).toBeInTheDocument();
    expect(
      screen.getByText(/Đang xem với vai Kế toán: xem được cấu hình và các đợt/),
    ).toBeInTheDocument();
    expect(
      screen.queryByRole("button", { name: /Tạo Đợt|Xoá đợt|Mở Đợt 1/ }),
    ).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "+ Thêm học sinh" })).not.toBeInTheDocument();
    expect(await screen.findByText("Chưa có phiếu đợt này")).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: /Tạo phiếu/ })).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Lưu cấu hình" })).not.toBeInTheDocument();
  });

  it("shows any other member the setting without cycles or amounts", async () => {
    const cyclesRequests = vi.fn();
    server.use(
      http.get(`${API_URL}/classes/:id/cycles`, () => {
        cyclesRequests();
        return HttpResponse.json(fail("NOT_FOUND", "not found"), { status: 404 });
      }),
    );
    renderTab({ isOwner: false, canSeeMoney: false });

    const card = screen.getByRole("region", { name: "Học phí của lớp" });
    // Awaited so any cycles query the tab would start has had its turn to fire.
    expect(
      await within(card).findByText(/Số tiền, các đợt và hoá đơn chỉ Chủ trung tâm/),
    ).toBeInTheDocument();
    expect(within(card).queryByLabelText("Học phí mỗi buổi (₫)")).not.toBeInTheDocument();
    expect(within(card).queryByText(/1\.200\.000/)).not.toBeInTheDocument();
    expect(screen.queryByRole("region", { name: "Đợt học phí" })).not.toBeInTheDocument();
    expect(screen.queryByRole("navigation", { name: "Luồng thu học phí của lớp" })).toBeNull();
    expect(cyclesRequests).not.toHaveBeenCalled();
  });

  it("keeps a per-session class to its setting and the first flow step", async () => {
    const store = seedCycles({ step: 1 });
    store.tuition = { ...store.tuition, model: "per_session" };
    renderTab({ tuition: perSession });

    const flow = await screen.findByRole("navigation", { name: "Luồng thu học phí của lớp" });
    expect(within(flow).getByText("Đang thu theo buổi")).toBeInTheDocument();
    expect(within(flow).getByRole("link", { name: "Chọn “Theo đợt” ở cấu hình" })).toHaveAttribute(
      "href",
      `#tuition-config-${cycleClassId}-title`,
    );
    expect(screen.queryByRole("region", { name: "Đợt học phí" })).not.toBeInTheDocument();
    expect(screen.queryByRole("region", { name: /Học sinh của lớp/ })).not.toBeInTheDocument();
  });

  it("says when the cycles cannot be loaded", async () => {
    server.use(
      http.get(`${API_URL}/classes/:id/cycles`, () =>
        HttpResponse.json(fail("INTERNAL", "boom"), { status: 500 }),
      ),
    );
    renderTab();
    expect(await screen.findByText("Không tải được các đợt học phí")).toBeInTheDocument();
  });

  it("asks the class to enrol from the roster card", async () => {
    const { user, onAddStudent } = renderTab();
    await user.click(await screen.findByRole("button", { name: "+ Thêm học sinh" }));
    expect(onAddStudent).toHaveBeenCalledTimes(1);
  });
});

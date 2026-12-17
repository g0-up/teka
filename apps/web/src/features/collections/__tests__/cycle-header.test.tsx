import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { afterEach, beforeEach, describe, expect, it } from "vitest";

import { useAuthStore } from "@/features/auth";
import { formatWeekdayDate, useCycleDetail } from "@/features/tuition";
import { API_URL, ok } from "@/test/msw/handlers";
import { server } from "@/test/msw/server";
import { pickOption } from "@/test/pick-option";
import { renderWithProviders, signInAs, testPrimaryTeacher } from "@/test/utils";
import { mockViewport } from "@/test/viewport";

import { CycleHeader } from "../components/cycle-header";
import { SessionTrack } from "../components/session-track";
import {
  collectionsHandlers,
  collectionsServerToday,
  confirmCycleSession,
  cycleClass,
  fixtureCycleId,
  getCollectionsRequestLog,
  getCycleTrack,
  resetCollectionsStore,
} from "./collections-handlers";

function CycleHeaderHarness() {
  const detail = useCycleDetail(fixtureCycleId);
  return detail.data ? <CycleHeader detail={detail.data} today={collectionsServerToday} /> : null;
}

function signInAsMember() {
  signInAs(testPrimaryTeacher);
  server.use(
    http.get(`${API_URL}/centers/me`, () =>
      HttpResponse.json(
        ok({
          center_name: "Trung Tâm Bình Minh",
          permissions: ["billing.read", "billing.view_all"],
        }),
      ),
    ),
  );
}

async function renderHeader() {
  const result = renderWithProviders(<CycleHeaderHarness />);
  await screen.findByRole("heading", { name: `${cycleClass.name} · Đợt 2` });
  return result;
}

async function openForm(user: ReturnType<typeof userEvent.setup>) {
  // The owner's role arrives with the center context, after the cycle itself.
  await user.click(await screen.findByRole("button", { name: "Báo huỷ buổi" }));
  return screen.getByRole("form", { name: "Báo huỷ buổi" });
}

beforeEach(() => {
  mockViewport(1024);
  resetCollectionsStore();
  server.use(...collectionsHandlers);
});

afterEach(() => {
  useAuthStore.getState().clearSession();
});

describe("CycleHeader", () => {
  it("states the cycle by the calendar and keeps drafts out of the money", async () => {
    signInAs(testPrimaryTeacher);
    await renderHeader();

    expect(
      screen.getByText(
        `8 buổi từ ${formatWeekdayDate("2026-12-02")} · Đã qua 7/8 buổi theo lịch · dự kiến kết thúc ${formatWeekdayDate("2026-12-18")} · hạn nộp ${formatWeekdayDate("2026-12-09")}`,
      ),
    ).toBeInTheDocument();
    await screen.findByRole("button", { name: "Báo huỷ buổi" });
    expect(screen.queryByText(/cần vai Chủ trung tâm/)).not.toBeInTheDocument();
  });

  it("cancels a held session through its session row and pushes the cycle's end one date later", async () => {
    const user = userEvent.setup();
    signInAs(testPrimaryTeacher);
    await renderHeader();

    const form = await openForm(user);
    await pickOption(
      user,
      within(form),
      "Buổi bị huỷ",
      `${formatWeekdayDate("2026-12-16")} · đã qua`,
    );
    expect(
      within(form).getByText(/Buổi này đã qua nên số buổi đã qua của đợt giảm một/),
    ).toBeInTheDocument();
    await user.click(within(form).getByRole("button", { name: "Báo huỷ" }));

    expect(
      await screen.findByText(new RegExp(`Đã báo huỷ buổi ${formatWeekdayDate("2026-12-16")}`)),
    ).toBeInTheDocument();
    expect(getCollectionsRequestLog().cancellations).toEqual([
      { classId: cycleClass.id, date: "2026-12-16", reason: "Giáo viên ốm", via: "session" },
    ]);
    const newLast = getCycleTrack(fixtureCycleId).at(-1)!.date;
    expect(newLast).not.toBe("2026-12-18");
    expect(
      await screen.findByText(new RegExp(`dự kiến kết thúc ${formatWeekdayDate(newLast)}`)),
    ).toBeInTheDocument();
    expect(
      screen.getByText(new RegExp(`${formatWeekdayDate("2026-12-16")} · Giáo viên ốm`)),
    ).toBeInTheDocument();
  });

  it("cancels a date with no session yet by date, with a reason written out", async () => {
    const user = userEvent.setup();
    signInAs(testPrimaryTeacher);
    await renderHeader();

    const form = await openForm(user);
    await pickOption(user, within(form), "Buổi bị huỷ", formatWeekdayDate("2026-12-18"));
    expect(
      within(form).getByText(
        "Học phí không đổi: đợt vẫn đủ số buổi và kết thúc muộn hơn một buổi.",
      ),
    ).toBeInTheDocument();
    await pickOption(user, within(form), "Lý do", "Lý do khác…");
    await user.type(within(form).getByLabelText("Ghi lý do"), "Mất điện cả khu");
    await user.click(within(form).getByRole("button", { name: "Báo huỷ" }));

    await screen.findByText(new RegExp(`Đã báo huỷ buổi ${formatWeekdayDate("2026-12-18")}`));
    expect(getCollectionsRequestLog().cancellations).toEqual([
      { classId: cycleClass.id, date: "2026-12-18", reason: "Mất điện cả khu", via: "date" },
    ]);
  });

  it("asks for a date and a reason before sending anything", async () => {
    const user = userEvent.setup();
    signInAs(testPrimaryTeacher);
    await renderHeader();

    const form = await openForm(user);
    await pickOption(user, within(form), "Lý do", "Lý do khác…");
    await user.click(within(form).getByRole("button", { name: "Báo huỷ" }));

    expect(within(form).getByText("Chọn buổi bị huỷ")).toBeInTheDocument();
    expect(within(form).getByText("Bắt buộc nhập lý do")).toBeInTheDocument();
    expect(getCollectionsRequestLog().cancellations).toHaveLength(0);
  });

  it("explains the refusal of a session whose attendance is confirmed", async () => {
    const user = userEvent.setup();
    confirmCycleSession("2026-12-16");
    signInAs(testPrimaryTeacher);
    await renderHeader();

    const form = await openForm(user);
    await pickOption(
      user,
      within(form),
      "Buổi bị huỷ",
      `${formatWeekdayDate("2026-12-16")} · đã qua`,
    );
    await user.click(within(form).getByRole("button", { name: "Báo huỷ" }));

    expect(
      await within(form).findByText(
        "Buổi này đã chốt điểm danh nên không huỷ được. Bỏ chốt điểm danh ở màn Điểm danh trước.",
      ),
    ).toBeInTheDocument();
    expect(getCollectionsRequestLog().cancellations).toHaveLength(0);
  });

  it("closes the form on Thôi without sending", async () => {
    const user = userEvent.setup();
    signInAs(testPrimaryTeacher);
    await renderHeader();

    const form = await openForm(user);
    await user.click(within(form).getByRole("button", { name: "Thôi" }));

    expect(screen.queryByRole("form", { name: "Báo huỷ buổi" })).not.toBeInTheDocument();
    expect(getCollectionsRequestLog().cancellations).toHaveLength(0);
  });

  it("lets the class's teacher report a cancellation but not the owner's work", async () => {
    signInAsMember();
    server.use(
      http.get(`${API_URL}/classes/:id`, () =>
        HttpResponse.json(ok({ ...cycleClass, my_staff_roles: ["giao_vien"] })),
      ),
    );
    await renderHeader();

    expect(await screen.findByRole("button", { name: "Báo huỷ buổi" })).toBeInTheDocument();
    expect(
      screen.getByText(/^Soạn, phát hành phiếu và tạo đợt kế cần vai Chủ trung tâm\./),
    ).toBeInTheDocument();
  });

  it("hides Báo huỷ buổi from a member who does not teach the class", async () => {
    signInAsMember();
    await renderHeader();

    expect(
      await screen.findByText(/^Báo huỷ buổi cần vai Chủ trung tâm hoặc giáo viên của lớp/),
    ).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Báo huỷ buổi" })).not.toBeInTheDocument();
  });
});

describe("SessionTrack", () => {
  it("marks dates by the calendar alone and keeps a cancelled date on the track", () => {
    renderWithProviders(
      <SessionTrack
        today="2026-12-10"
        track={[
          {
            date: "2026-12-07",
            position: 1,
            status: "planned",
            counted: true,
            off_schedule: false,
            cancel_reason: null,
            session_id: null,
          },
          {
            date: "2026-12-09",
            position: 0,
            status: "cancelled",
            counted: false,
            off_schedule: false,
            cancel_reason: "Ngày lễ",
            session_id: "session-x",
          },
          {
            date: "2026-12-11",
            position: 2,
            status: "planned",
            counted: true,
            off_schedule: false,
            cancel_reason: null,
            session_id: null,
          },
        ]}
      />,
    );

    const items = within(screen.getByRole("list", { name: "Các buổi của đợt" })).getAllByRole(
      "listitem",
    );
    expect(items.map((item) => item.textContent)).toEqual([
      `${formatWeekdayDate("2026-12-07")} · đã qua`,
      `×${formatWeekdayDate("2026-12-09")} · đã huỷ, không tính vào đợt`,
      `${formatWeekdayDate("2026-12-11")} · sắp tới`,
    ]);
    expect(screen.getByText("Đã qua 1 buổi theo lịch, 1 buổi huỷ.")).toBeInTheDocument();
  });

  it("says so when the cycle has no dates yet", () => {
    renderWithProviders(<SessionTrack today="2026-12-10" track={[]} />);

    expect(screen.getByText("Đợt chưa có lịch buổi học.")).toBeInTheDocument();
  });
});

describe("CycleHeader refetch", () => {
  it("refreshes the cycle after a cancellation without a reload", async () => {
    const user = userEvent.setup();
    signInAs(testPrimaryTeacher);
    await renderHeader();
    const before = screen.getAllByRole("listitem").length;

    const form = await openForm(user);
    await pickOption(user, within(form), "Buổi bị huỷ", formatWeekdayDate("2026-12-18"));
    await user.click(within(form).getByRole("button", { name: "Báo huỷ" }));

    await waitFor(() => expect(screen.getAllByRole("listitem")).toHaveLength(before + 1));
  });
});

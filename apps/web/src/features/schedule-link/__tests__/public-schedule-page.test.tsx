import { screen, waitFor, within } from "@testing-library/react";
import { http, HttpResponse } from "msw";
import { describe, expect, it } from "vitest";

import { API_URL, fail } from "@/test/msw/handlers";
import { server } from "@/test/msw/server";

import { renderWithProviders, signInAs, testPrimaryTeacher } from "@/test/utils";

import { PublicSchedulePage } from "../pages/public-schedule-page";
import { makePublicSchedule, mockPublicSchedule } from "./schedule-link-handlers";

const PATH = "/lich/:token";
const DEAD = "Link không còn hiệu lực.";

function renderPage(token: string) {
  return renderWithProviders(<PublicSchedulePage />, {
    route: `/lich/${token}`,
    path: PATH,
    extraRoutes: [{ path: "/login", element: <p>Trang đăng nhập</p> }],
  });
}

describe("PublicSchedulePage", () => {
  it("shows the class, the weekly timetable and the dated sessions without a session", async () => {
    const record = mockPublicSchedule("good-token", makePublicSchedule());
    renderPage("good-token");

    expect(await screen.findByRole("heading", { level: 1, name: "Toán 9A" })).toBeInTheDocument();
    expect(screen.getByText("Trung Tâm Bình Minh")).toBeInTheDocument();
    expect(screen.getByText("Phòng P.201")).toBeInTheDocument();

    const timetable = screen.getByRole("region", { name: "Lịch hằng tuần" });
    expect(within(timetable).getByText("Thứ 4")).toBeInTheDocument();
    expect(within(timetable).getByText("18:00–19:30")).toBeInTheDocument();

    const thisWeek = screen.getByRole("region", { name: "Tuần này · 14/12 – 20/12" });
    const rows = within(thisWeek).getAllByRole("listitem");
    expect(rows).toHaveLength(2);
    expect(within(rows[0]!).getByText("Th 4, 16/12")).toBeInTheDocument();
    expect(within(rows[0]!).getByText("Đã học")).toBeInTheDocument();
    expect(within(rows[1]!).getByText("Học bù")).toBeInTheDocument();
    expect(within(rows[1]!).getByText("09:15")).toBeInTheDocument();

    const nextWeek = screen.getByRole("region", { name: "Tuần sau · 21/12 – 27/12" });
    expect(within(nextWeek).getByText("Nghỉ")).toBeInTheDocument();

    expect(record.sawAuthorization).toBe(false);
    expect(screen.queryByText("Trang đăng nhập")).not.toBeInTheDocument();
  });

  it("opens for a signed-in owner too, instead of redirecting", async () => {
    signInAs(testPrimaryTeacher);
    mockPublicSchedule("good-token", makePublicSchedule());
    renderPage("good-token");

    expect(await screen.findByRole("heading", { level: 1, name: "Toán 9A" })).toBeInTheDocument();
  });

  it("shows one neutral message for a dead link and never goes to login", async () => {
    mockPublicSchedule("good-token", makePublicSchedule());
    renderPage("some-other-token");

    expect(await screen.findByRole("heading", { name: DEAD })).toBeInTheDocument();
    expect(screen.getByText("Vui lòng liên hệ trung tâm.")).toBeInTheDocument();
    expect(screen.queryByText("Trang đăng nhập")).not.toBeInTheDocument();
  });

  it("says so when the class has no upcoming session and hides an empty room", async () => {
    mockPublicSchedule("good-token", makePublicSchedule({ room: "", timetable: [], sessions: [] }));
    renderPage("good-token");

    expect(
      await screen.findByText("Chưa có buổi học nào trong thời gian tới."),
    ).toBeInTheDocument();
    expect(screen.getByText("Lớp chưa có lịch học cố định.")).toBeInTheDocument();
    expect(screen.queryByText(/^Phòng/)).not.toBeInTheDocument();
  });

  it("keeps the page out of search results and referrers while mounted", async () => {
    mockPublicSchedule("good-token", makePublicSchedule());
    const { unmount } = renderPage("good-token");
    await screen.findByRole("heading", { level: 1, name: "Toán 9A" });

    expect(document.head.querySelector('meta[name="robots"]')?.getAttribute("content")).toBe(
      "noindex, nofollow",
    );
    expect(document.head.querySelector('meta[name="referrer"]')?.getAttribute("content")).toBe(
      "no-referrer",
    );
    unmount();
    expect(document.head.querySelector('meta[name="referrer"]')).toBeNull();
  });

  it("picks up a cancelled session when the reader comes back to the tab", async () => {
    const before = makePublicSchedule({
      sessions: [
        {
          date: "2026-12-16",
          start_time: "18:00",
          duration_min: 90,
          status: "planned",
          makeup: false,
        },
      ],
    });
    const after = makePublicSchedule({
      sessions: [
        {
          date: "2026-12-16",
          start_time: "18:00",
          duration_min: 90,
          status: "cancelled",
          makeup: false,
        },
      ],
    });
    const record = mockPublicSchedule("good-token", before, after);
    const { queryClient } = renderPage("good-token");
    await screen.findByText("Th 4, 16/12");
    expect(screen.queryByText("Nghỉ")).not.toBeInTheDocument();

    await queryClient.invalidateQueries();

    expect(await screen.findByText("Nghỉ")).toBeInTheDocument();
    await waitFor(() => expect(record.calls).toBe(2));
  });

  it("drops the schedule when the link dies while the page is open", async () => {
    mockPublicSchedule("good-token", makePublicSchedule());
    const { queryClient } = renderPage("good-token");
    await screen.findByRole("heading", { level: 1, name: "Toán 9A" });

    // The owner replaced the link: the token now opens nothing.
    mockPublicSchedule("replacement-token", makePublicSchedule());
    await queryClient.invalidateQueries();

    expect(await screen.findByRole("heading", { name: DEAD })).toBeInTheDocument();
    expect(screen.queryByText("Toán 9A")).not.toBeInTheDocument();
  });

  it("keeps the loaded schedule when a later reload fails for another reason", async () => {
    mockPublicSchedule("good-token", makePublicSchedule());
    const { queryClient } = renderPage("good-token");
    await screen.findByRole("heading", { level: 1, name: "Toán 9A" });

    let failed = false;
    server.use(
      http.post(`${API_URL}/schedule-links/view`, () => {
        failed = true;
        return HttpResponse.json(fail("INTERNAL_ERROR", "boom"), { status: 500 });
      }),
    );
    await queryClient.invalidateQueries();

    await waitFor(() => expect(failed).toBe(true));
    expect(screen.getByRole("heading", { level: 1, name: "Toán 9A" })).toBeInTheDocument();
    expect(screen.queryByRole("heading", { name: DEAD })).not.toBeInTheDocument();
  });
});

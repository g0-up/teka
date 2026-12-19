import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { describe, expect, it } from "vitest";

import { API_URL, fail, ok } from "@/test/msw/handlers";
import { server } from "@/test/msw/server";

import { renderWithProviders, signInAs, testPrimaryTeacher } from "@/test/utils";

import { PublicSchedulePage } from "../pages/public-schedule-page";
import type { PublicSchedule } from "../schemas/schedule-link-schemas";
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

const dayPanel = () => screen.getByRole("region", { name: "Ngày đã chọn" });

/** January 2027 as the server would send it: one planned session on 06/01. */
const january: PublicSchedule = makePublicSchedule({
  month: "2027-01",
  from: "2026-12-28",
  to: "2027-01-31",
  sessions: [
    { date: "2027-01-06", start_time: "18:00", duration_min: 90, status: "planned", makeup: false },
  ],
});

const byMonth = (month: string | undefined) =>
  month === "2027-01" ? january : makePublicSchedule();

describe("PublicSchedulePage", () => {
  it("shows the class, the month calendar and today's sessions without a session", async () => {
    const record = mockPublicSchedule("good-token", makePublicSchedule());
    renderPage("good-token");

    expect(await screen.findByRole("heading", { level: 1, name: "Toán 9A" })).toBeInTheDocument();
    expect(screen.getByText("Trung Tâm Bình Minh")).toBeInTheDocument();
    expect(screen.getByText("Phòng P.201")).toBeInTheDocument();
    expect(screen.getByRole("heading", { level: 2, name: "Tháng 12/2026" })).toBeInTheDocument();

    const timetable = screen.getByRole("region", { name: "Lịch hằng tuần" });
    expect(within(timetable).getByText("Thứ 4")).toBeInTheDocument();
    expect(within(timetable).getByText("18:00–19:30")).toBeInTheDocument();

    // Today is selected on open and carries its makeup session.
    const today = screen.getByRole("button", { name: "Th 7, 19/12: 09:15 Học bù" });
    expect(today).toHaveAttribute("aria-pressed", "true");
    expect(today).toHaveAttribute("aria-current", "date");
    expect(within(dayPanel()).getByText("Hôm nay · Th 7, 19/12")).toBeInTheDocument();
    expect(within(dayPanel()).getByText("09:15")).toBeInTheDocument();
    expect(within(dayPanel()).getByText("Học bù")).toBeInTheDocument();

    expect(screen.getByRole("button", { name: "Th 4, 16/12: 18:00–19:30 Đã học" })).toBeVisible();
    expect(record.months).toEqual([undefined]);
    expect(record.sawAuthorization).toBe(false);
    expect(screen.queryByText("Trang đăng nhập")).not.toBeInTheDocument();
  });

  it("shows a picked day's sessions, a cancelled one struck through", async () => {
    mockPublicSchedule("good-token", makePublicSchedule());
    renderPage("good-token");

    await userEvent.click(
      await screen.findByRole("button", { name: "Th 4, 23/12: 18:00–19:30 Nghỉ" }),
    );

    expect(within(dayPanel()).getByText("Th 4, 23/12")).toBeInTheDocument();
    expect(within(dayPanel()).getByText("Nghỉ")).toBeInTheDocument();
    expect(within(dayPanel()).getByText("18:00–19:30")).toHaveClass("line-through");

    await userEvent.click(screen.getByRole("button", { name: "Th 2, 21/12: không có buổi học" }));
    expect(within(dayPanel()).getByText("Không có buổi học.")).toBeInTheDocument();
  });

  it("moves between days with the arrow keys from a single tab stop", async () => {
    mockPublicSchedule("good-token", makePublicSchedule());
    renderPage("good-token");
    const todayButton = await screen.findByRole("button", { name: "Th 7, 19/12: 09:15 Học bù" });

    const grid = todayButton.parentElement!;
    const reachable = within(grid)
      .getAllByRole("button")
      .filter((button) => button.tabIndex === 0);
    expect(reachable).toEqual([todayButton]);

    todayButton.focus();
    await userEvent.keyboard("{ArrowRight}");
    const sunday = screen.getByRole("button", { name: /^CN, 20\/12:/ });
    expect(sunday).toHaveFocus();
    expect(sunday).toHaveAttribute("aria-pressed", "true");
    expect(sunday.tabIndex).toBe(0);
    expect(todayButton.tabIndex).toBe(-1);

    await userEvent.keyboard("{ArrowUp}");
    expect(screen.getByRole("button", { name: /^CN, 13\/12:/ })).toHaveFocus();
    expect(within(dayPanel()).getByRole("heading", { name: "CN, 13/12" })).toBeInTheDocument();
  });

  it("pages to the next month and back to today", async () => {
    const record = mockPublicSchedule("good-token", byMonth);
    renderPage("good-token");
    await screen.findByRole("heading", { level: 2, name: "Tháng 12/2026" });
    expect(screen.queryByRole("button", { name: "Hôm nay" })).not.toBeInTheDocument();

    await userEvent.click(screen.getByRole("button", { name: "Tháng sau" }));

    expect(
      await screen.findByRole("heading", { level: 2, name: "Tháng 1/2027" }),
    ).toBeInTheDocument();
    // Away from today the first day with a session opens.
    expect(await within(dayPanel()).findByText("Th 4, 06/01")).toBeInTheDocument();
    expect(within(dayPanel()).getByText("18:00–19:30")).toBeInTheDocument();
    expect(record.months).toEqual([undefined, "2027-01"]);
    // The header stays while the month changes.
    expect(screen.getByRole("heading", { level: 1, name: "Toán 9A" })).toBeInTheDocument();

    await userEvent.click(screen.getByRole("button", { name: "Hôm nay" }));

    expect(
      await screen.findByRole("heading", { level: 2, name: "Tháng 12/2026" }),
    ).toBeInTheDocument();
    expect(within(dayPanel()).getByText("Hôm nay · Th 7, 19/12")).toBeInTheDocument();
  });

  it("stops paging at the class's first and last months", async () => {
    mockPublicSchedule(
      "good-token",
      makePublicSchedule({ min_month: "2026-12", max_month: "2026-12" }),
    );
    renderPage("good-token");
    await screen.findByRole("heading", { level: 2, name: "Tháng 12/2026" });

    expect(screen.getByRole("button", { name: "Tháng trước" })).toBeDisabled();
    expect(screen.getByRole("button", { name: "Tháng sau" })).toBeDisabled();
  });

  it("leaves the days past the class's end date out of reach", async () => {
    mockPublicSchedule("good-token", makePublicSchedule({ to: "2026-12-26" }));
    renderPage("good-token");
    await screen.findByRole("heading", { level: 2, name: "Tháng 12/2026" });

    expect(screen.getByRole("button", { name: /^Th 7, 26\/12/ })).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: /^CN, 27\/12/ })).not.toBeInTheDocument();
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

  it("says so when the month has no session and hides an empty room", async () => {
    mockPublicSchedule("good-token", makePublicSchedule({ room: "", timetable: [], sessions: [] }));
    renderPage("good-token");

    expect(await screen.findByText("Tháng này lớp không có buổi học.")).toBeInTheDocument();
    expect(within(dayPanel()).getByText("Không có buổi học.")).toBeInTheDocument();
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
    const session = { date: "2026-12-19", start_time: "18:00", duration_min: 90, makeup: false };
    const before = makePublicSchedule({ sessions: [{ ...session, status: "planned" }] });
    const after = makePublicSchedule({ sessions: [{ ...session, status: "cancelled" }] });
    const record = mockPublicSchedule("good-token", before, after);
    const { queryClient } = renderPage("good-token");
    await within(await screen.findByRole("region", { name: "Ngày đã chọn" })).findByText(
      "18:00–19:30",
    );
    expect(within(dayPanel()).queryByText("Nghỉ")).not.toBeInTheDocument();

    await queryClient.invalidateQueries();

    expect(await within(dayPanel()).findByText("Nghỉ")).toBeInTheDocument();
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

  it("drops the schedule when the link turns out dead on another month", async () => {
    mockPublicSchedule("good-token", makePublicSchedule());
    renderPage("good-token");
    await screen.findByRole("heading", { level: 2, name: "Tháng 12/2026" });

    mockPublicSchedule("replacement-token", makePublicSchedule());
    await userEvent.click(screen.getByRole("button", { name: "Tháng sau" }));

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
    expect(screen.queryByRole("alert")).not.toBeInTheDocument();
  });

  it("offers a retry when another month fails to load, keeping the header", async () => {
    mockPublicSchedule("good-token", makePublicSchedule());
    renderPage("good-token");
    await screen.findByRole("heading", { level: 2, name: "Tháng 12/2026" });

    server.use(
      http.post(`${API_URL}/schedule-links/view`, () =>
        HttpResponse.json(fail("INTERNAL_ERROR", "boom"), { status: 500 }),
      ),
    );
    await userEvent.click(screen.getByRole("button", { name: "Tháng sau" }));

    const alert = await screen.findByRole("alert");
    expect(alert).toHaveTextContent("Không tải được tháng này.");
    expect(screen.getByRole("heading", { level: 2, name: "Tháng 1/2027" })).toBeInTheDocument();
    expect(screen.getByRole("heading", { level: 1, name: "Toán 9A" })).toBeInTheDocument();
    // An unloaded month is unknown, not empty.
    expect(within(dayPanel()).getByText("Chưa tải được ngày này.")).toBeInTheDocument();
    expect(within(dayPanel()).queryByText("Không có buổi học.")).not.toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Th 4, 06/01" })).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: /không có buổi học/ })).not.toBeInTheDocument();

    let release!: () => void;
    const held = new Promise<void>((resolve) => {
      release = resolve;
    });
    const months: (string | undefined)[] = [];
    server.use(
      http.post(`${API_URL}/schedule-links/view`, async ({ request }) => {
        const body = (await request.json()) as { month?: string };
        months.push(body.month);
        await held;
        return HttpResponse.json(ok(byMonth(body.month)));
      }),
    );
    await userEvent.click(within(alert).getByRole("button", { name: "Thử lại" }));

    // The retry in flight reads as loading, not as the old failure.
    expect(await within(dayPanel()).findByText("Đang tải…")).toBeInTheDocument();
    expect(screen.queryByRole("alert")).not.toBeInTheDocument();

    release();
    expect(await within(dayPanel()).findByText("Th 4, 06/01")).toBeInTheDocument();
    expect(screen.queryByRole("alert")).not.toBeInTheDocument();
    expect(months).toEqual(["2027-01"]);
  });

  it("follows the month the server settles on when it clamps the one asked for", async () => {
    const record = mockPublicSchedule(
      "good-token",
      makePublicSchedule({ max_month: "2027-01" }),
      makePublicSchedule({ max_month: "2026-12" }),
    );
    renderPage("good-token");
    await screen.findByRole("heading", { level: 2, name: "Tháng 12/2026" });

    await userEvent.click(screen.getByRole("button", { name: "Tháng sau" }));

    await waitFor(() => expect(record.months).toEqual([undefined, "2027-01"]));
    expect(
      await screen.findByRole("button", { name: "Th 7, 19/12: 09:15 Học bù" }),
    ).toBeInTheDocument();
    expect(screen.getByRole("heading", { level: 2, name: "Tháng 12/2026" })).toBeInTheDocument();
    expect(within(dayPanel()).queryByText("Đang tải…")).not.toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Tháng sau" })).toBeDisabled();
  });
});

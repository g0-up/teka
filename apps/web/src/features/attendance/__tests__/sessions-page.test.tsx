import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { delay, http, HttpResponse } from "msw";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { useAuthStore } from "@/features/auth";
import type { Class, Schedule } from "@/features/roster";
import type { Session } from "@/features/sessions";
import { formatSessionDate, localTodayIso } from "@/lib/utils";
import { API_URL, fail, listMeta, ok } from "@/test/msw/handlers";
import { server } from "@/test/msw/server";
import { pickOption } from "@/test/pick-option";
import { renderWithProviders, signInAs, testPrimaryTeacher } from "@/test/utils";

import { SessionsPage } from "../pages/sessions-page";
import {
  attendanceHandlers,
  fixtureClass,
  resetAttendanceStore,
  sessionConfirmed,
  sessionUnconfirmedPast,
  sessionUpcoming,
} from "./attendance-handlers";

const thursdayEvening: Schedule = {
  id: "92000000-0000-4000-8000-000000000001",
  weekday: 4,
  start_time: "18:00",
  duration_min: 90,
  effective_from: "2026-01-01",
  effective_to: null,
};

/** Six active classes; "Văn 6A" alone meets on Thursday (weekday 4). */
function sixClasses(): Class[] {
  return [
    fixtureClass,
    ...["Toán 7B", "Văn 6A", "Văn 8C", "Anh 9A", "Lý 8B"].map((name, index) => ({
      ...fixtureClass,
      id: `90000000-0000-4000-8000-00000000001${index}`,
      name,
      schedules: name === "Văn 6A" ? [thursdayEvening] : [],
    })),
  ];
}

/**
 * Serves the six classes, honoring the `q` (name) and `weekday` filters like
 * the API does, and records each request's query string. `extra` classes are
 * readable by id but never listed (past the first page, or archived).
 */
function useSixClasses(extra: Class[] = []) {
  const seen: URLSearchParams[] = [];
  server.use(
    http.get(`${API_URL}/classes/:classId`, ({ params }) => {
      const klass = [...sixClasses(), ...extra].find((row) => row.id === params.classId);
      return klass
        ? HttpResponse.json(ok(klass))
        : HttpResponse.json(fail("NOT_FOUND", "Không tìm thấy lớp"), { status: 404 });
    }),
    http.get(`${API_URL}/classes`, ({ request }) => {
      const params = new URL(request.url).searchParams;
      seen.push(params);
      const q = params.get("q")?.toLowerCase() ?? "";
      const weekday = params.get("weekday");
      const items = sixClasses().filter(
        (klass) =>
          (!q || klass.name.toLowerCase().includes(q)) &&
          (!weekday || klass.schedules.some((row) => String(row.weekday) === weekday)),
      );
      return HttpResponse.json(ok(items, listMeta(items.length)));
    }),
  );
  return seen;
}

/** The class picker is named "Lớp" plus its trigger text (class name or placeholder). */
const CLASS_PICKER_NAME = /^Lớp /;

/** Opens the class picker, reads its option names in order, then closes it again. */
async function classOptionNames(user: ReturnType<typeof userEvent.setup>) {
  await user.click(screen.getByRole("combobox", { name: CLASS_PICKER_NAME }));
  const listbox = await screen.findByRole("listbox", { name: "Chọn lớp" });
  const names = within(listbox)
    .getAllByRole("option")
    .map((option) => option.textContent);
  await user.keyboard("{Escape}");
  await waitFor(() => expect(screen.queryByRole("listbox")).not.toBeInTheDocument());
  return names;
}

function renderSessionsPage() {
  signInAs(testPrimaryTeacher);
  return renderWithProviders(<SessionsPage />, { route: "/sessions", path: "/sessions" });
}

/**
 * The trio's arrows and the calendar navigate to `/sessions/:id/attendance`;
 * a flat stub route lets tests assert the target pathname without mounting
 * the real attendance panel.
 */
function renderSessionsPageWithAttendanceStub() {
  signInAs(testPrimaryTeacher);
  return renderWithProviders(<SessionsPage />, {
    route: "/sessions",
    path: "/sessions",
    extraRoutes: [{ path: "/sessions/:id/attendance", element: <div /> }],
  });
}

beforeEach(() => {
  resetAttendanceStore();
  server.use(...attendanceHandlers);
});

afterEach(() => {
  useAuthStore.getState().clearSession();
});

describe("SessionsPage", () => {
  it("groups the unconfirmed past session under a dedicated heading, flagged first", async () => {
    renderSessionsPage();

    const heading = await screen.findByRole("heading", { name: "Cần điểm danh" });
    expect(heading).toBeInTheDocument();

    const flaggedRow = await screen.findByText(
      `${sessionUnconfirmedPast.class_name} — ${formatSessionDate(sessionUnconfirmedPast.session_date)}`,
    );
    expect(flaggedRow.closest("a")).toHaveTextContent("Chưa điểm danh");
  });

  it("shows the selected class in the class picker", async () => {
    renderSessionsPage();

    const picker = await screen.findByRole("combobox", { name: "Lớp Toán 6A" });
    expect(picker).toHaveAttribute("data-value", fixtureClass.id);
  });

  it("shows the class filters even with a single class", async () => {
    renderSessionsPage();

    await screen.findByRole("combobox", { name: "Lớp Toán 6A" });
    expect(screen.getByRole("searchbox", { name: "Tìm lớp học" })).toHaveAttribute(
      "placeholder",
      "Tìm kiếm theo tên, mã lớp học",
    );
    expect(screen.getByRole("combobox", { name: /Ngày học/ })).toBeInTheDocument();
    expect(screen.getByRole("combobox", { name: /Ca học/ })).toBeInTheDocument();
  });

  it("narrows the class picker server-side by the debounced search and keeps it in the URL", async () => {
    const user = userEvent.setup();
    const seen = useSixClasses();
    const { router } = renderSessionsPage();

    await screen.findByRole("combobox", { name: "Lớp Toán 6A" });
    expect(await classOptionNames(user)).toHaveLength(6);
    await user.type(screen.getByRole("searchbox", { name: "Tìm lớp học" }), "văn");

    // The selected class drops out of the narrowed list, so the picker falls
    // back to its placeholder once the filtered list arrives.
    await screen.findByRole("combobox", { name: "Lớp Chọn lớp" });
    expect(await classOptionNames(user)).toEqual(["Văn 6A", "Văn 8C"]);
    expect(seen.at(-1)!.get("q")).toBe("văn");
    expect(seen.at(-1)!.get("status")).toBe("active");
    expect(new URLSearchParams(router.state.location.search).get("class_q")).toBe("văn");
    // Filtering only narrows the picker — the selected class keeps its sessions.
    expect(screen.getByRole("heading", { name: "Cần điểm danh" })).toBeInTheDocument();
  });

  it("filters the class picker by weekday", async () => {
    const user = userEvent.setup();
    const seen = useSixClasses();
    const { router } = renderSessionsPage();

    await screen.findByRole("combobox", { name: "Lớp Toán 6A" });
    await user.click(screen.getByRole("combobox", { name: /Ngày học/ }));
    await user.click(
      within(await screen.findByRole("listbox")).getByRole("option", { name: "Thứ 5" }),
    );

    await screen.findByRole("combobox", { name: "Lớp Chọn lớp" });
    expect(await classOptionNames(user)).toEqual(["Văn 6A"]);
    expect(seen.at(-1)!.get("weekday")).toBe("4");
    expect(new URLSearchParams(router.state.location.search).get("weekday")).toBe("4");
  });

  it("notes when no class matches and keeps the selected class", async () => {
    useSixClasses();
    signInAs(testPrimaryTeacher);
    renderWithProviders(<SessionsPage />, {
      route: "/sessions?class_q=hoá 12",
      path: "/sessions",
    });

    expect(await screen.findByText("Không có lớp nào khớp bộ lọc.")).toBeInTheDocument();
    expect(screen.queryByRole("combobox", { name: CLASS_PICKER_NAME })).not.toBeInTheDocument();
    // The filter stays editable, and the first class's sessions still load.
    expect(screen.getByRole("searchbox", { name: "Tìm lớp học" })).toHaveValue("hoá 12");
    expect(await screen.findByRole("heading", { name: "Cần điểm danh" })).toBeInTheDocument();
  });

  it("keeps a ?class_id= selection the filters hide", async () => {
    const user = userEvent.setup();
    useSixClasses();
    const sessionClassIds: string[] = [];
    // Falls through to the shared handler; only records which class loads.
    server.use(
      http.get(`${API_URL}/classes/:classId/sessions`, ({ params }) => {
        sessionClassIds.push(params.classId as string);
      }),
    );
    signInAs(testPrimaryTeacher);
    renderWithProviders(<SessionsPage />, {
      route: "/sessions?class_id=90000000-0000-4000-8000-000000000011&class_q=toán",
      path: "/sessions",
    });

    // Neither listed class is the selection; the picker still names it.
    await screen.findByRole("combobox", { name: "Lớp Văn 6A" });
    expect(await classOptionNames(user)).toEqual(["Toán 6A", "Toán 7B"]);
    expect(new Set(sessionClassIds)).toEqual(new Set(["90000000-0000-4000-8000-000000000011"]));
  });

  it("keeps the query string when opening a session", async () => {
    useSixClasses();
    signInAs(testPrimaryTeacher);
    const { router } = renderWithProviders(<SessionsPage />, {
      route: `/sessions?class_id=${fixtureClass.id}&class_q=toán`,
      path: "/sessions",
      extraRoutes: [{ path: "/sessions/:id/attendance", element: <div /> }],
    });

    await screen.findByText("ĐANG XEM");
    const rowLinks = screen
      .getAllByRole("link")
      .filter((link) => link.getAttribute("href")?.startsWith("/sessions/"));
    expect(rowLinks.length).toBeGreaterThan(0);
    for (const link of rowLinks) {
      const linkSearch = new URL(link.getAttribute("href")!, "http://localhost").searchParams;
      expect(Object.fromEntries(linkSearch)).toEqual({
        class_id: fixtureClass.id,
        class_q: "toán",
      });
    }

    await userEvent.click(screen.getByRole("button", { name: "Buổi trước" }));

    expect(router.state.location.pathname).toBe(`/sessions/${sessionConfirmed.id}/attendance`);
    const search = new URLSearchParams(router.state.location.search);
    expect(search.get("class_id")).toBe(fixtureClass.id);
    expect(search.get("class_q")).toBe("toán");
  });

  it("selects the class named by ?class_id= (dashboard deep link)", async () => {
    useSixClasses();
    signInAs(testPrimaryTeacher);
    renderWithProviders(<SessionsPage />, {
      route: "/sessions?class_id=90000000-0000-4000-8000-000000000011",
      path: "/sessions",
    });

    expect(await screen.findByRole("combobox", { name: "Lớp Văn 6A" })).toHaveAttribute(
      "data-value",
      "90000000-0000-4000-8000-000000000011",
    );
  });

  it("selects a ?class_id= class beyond the picker's first page", async () => {
    const farClass = {
      ...fixtureClass,
      id: "90000000-0000-4000-8000-000000000099",
      name: "Anh 12Z",
    };
    useSixClasses([farClass]);
    signInAs(testPrimaryTeacher);
    renderWithProviders(<SessionsPage />, {
      route: `/sessions?class_id=${farClass.id}`,
      path: "/sessions",
    });

    expect(await screen.findByRole("combobox", { name: "Lớp Anh 12Z" })).toHaveAttribute(
      "data-value",
      farClass.id,
    );
  });

  it("ignores a ?class_id= naming an archived class", async () => {
    const archived: Class = {
      ...fixtureClass,
      id: "90000000-0000-4000-8000-000000000098",
      name: "Cũ 5A",
      status: "archived",
    };
    useSixClasses([archived]);
    signInAs(testPrimaryTeacher);
    renderWithProviders(<SessionsPage />, {
      route: `/sessions?class_id=${archived.id}`,
      path: "/sessions",
    });

    expect(
      await screen.findByRole("combobox", { name: `Lớp ${fixtureClass.name}` }),
    ).toHaveAttribute("data-value", fixtureClass.id);
  });

  it("ignores a ?class_id= not in the active list and falls back to the first class", async () => {
    useSixClasses();
    signInAs(testPrimaryTeacher);
    renderWithProviders(<SessionsPage />, {
      route: "/sessions?class_id=ffffffff-0000-4000-8000-000000000000",
      path: "/sessions",
    });

    expect(
      await screen.findByRole("combobox", { name: `Lớp ${fixtureClass.name}` }),
    ).toHaveAttribute("data-value", fixtureClass.id);
  });

  it("anchors the trio to the nearest upcoming session when today has none", async () => {
    renderSessionsPage();

    // No fixture session falls on today, so the anchor is the nearest
    // upcoming one and the center caption reads ĐANG XEM, never HÔM NAY.
    expect(await screen.findByText("ĐANG XEM")).toBeInTheDocument();
    expect(screen.queryByText("HÔM NAY")).not.toBeInTheDocument();

    const centerCard = screen.getByRole("link", {
      name: new RegExp(formatSessionDate(sessionUpcoming.session_date)),
    });
    expect(centerCard).toHaveTextContent("Sắp tới");

    // The previous slot shows the confirmed session with its summary badge.
    const prevCard = screen.getByRole("link", {
      name: new RegExp(formatSessionDate(sessionConfirmed.session_date)),
    });
    expect(prevCard).toHaveTextContent("Đã điểm danh");
    expect(prevCard).toHaveTextContent("27 đúng giờ · 1 muộn · 1 vắng · 1 có lý do");

    // The anchor is the last session in the window: forward is a boundary.
    expect(screen.getByRole("button", { name: "Buổi kế tiếp" })).toBeDisabled();
    expect(screen.getByRole("button", { name: "Buổi trước" })).toBeEnabled();
    expect(screen.getByText("Chưa có buổi")).toBeInTheDocument();
  });

  it("anchors the trio to today's session when one exists", async () => {
    const sessionToday: Session = {
      ...sessionUnconfirmedPast,
      id: "91000000-0000-4000-8000-000000000009",
      session_date: localTodayIso(),
    };
    server.use(
      http.get(`${API_URL}/classes/:classId/sessions`, () =>
        HttpResponse.json(
          ok([sessionUnconfirmedPast, sessionConfirmed, sessionToday, sessionUpcoming]),
        ),
      ),
    );
    renderSessionsPage();

    expect(await screen.findByText("HÔM NAY")).toBeInTheDocument();
    const centerCard = screen.getByRole("link", {
      name: new RegExp(formatSessionDate(sessionToday.session_date)),
    });
    // Today's pending session reads as overdue-style "chưa điểm danh".
    expect(centerCard).toHaveTextContent("Chưa điểm danh");
    expect(screen.getByRole("button", { name: "Buổi kế tiếp" })).toBeEnabled();
  });

  it("anchors to today's session in the early morning, before the UTC day turns over", async () => {
    // 06:00 in UTC+7 is still the previous day in UTC: a UTC "today" would
    // anchor on yesterday's session instead. Only Date is faked so msw keeps
    // its real timers.
    vi.useFakeTimers({ toFake: ["Date"] });
    vi.setSystemTime(new Date("2026-12-01T06:00:00+07:00"));
    const sessionYesterday: Session = {
      ...sessionUnconfirmedPast,
      id: "91000000-0000-4000-8000-000000000010",
      session_date: "2026-11-30",
    };
    const sessionToday: Session = {
      ...sessionUnconfirmedPast,
      id: "91000000-0000-4000-8000-000000000011",
      session_date: "2026-12-01",
    };
    const sessionLater: Session = {
      ...sessionUpcoming,
      id: "91000000-0000-4000-8000-000000000012",
      session_date: "2026-12-03",
    };
    server.use(
      http.get(`${API_URL}/classes/:classId/sessions`, () =>
        HttpResponse.json(ok([sessionYesterday, sessionToday, sessionLater])),
      ),
    );
    try {
      renderSessionsPage();

      expect(await screen.findByText("HÔM NAY")).toBeInTheDocument();
      expect(
        screen.getByRole("link", { name: new RegExp(formatSessionDate("2026-12-01")) }),
      ).toHaveTextContent("Chưa điểm danh");
      expect(screen.getByRole("button", { name: "Buổi trước" })).toBeEnabled();
      expect(screen.getByRole("button", { name: "Buổi kế tiếp" })).toBeEnabled();
    } finally {
      vi.useRealTimers();
    }
  });

  it("steps the anchor back one session with the previous arrow", async () => {
    const { router } = renderSessionsPageWithAttendanceStub();

    await screen.findByText("ĐANG XEM");
    await userEvent.click(screen.getByRole("button", { name: "Buổi trước" }));

    expect(router.state.location.pathname).toBe(`/sessions/${sessionConfirmed.id}/attendance`);
  });

  it("navigates to the picked day's session from the month calendar", async () => {
    const { router } = renderSessionsPageWithAttendanceStub();

    await screen.findByText("ĐANG XEM");
    await userEvent.click(screen.getByRole("button", { name: "Mở lịch tháng" }));

    const dialog = await screen.findByRole("dialog");
    await userEvent.click(
      await within(dialog).findByRole("button", {
        name: formatSessionDate(sessionUpcoming.session_date),
      }),
    );

    await waitFor(() => {
      expect(router.state.location.pathname).toBe(`/sessions/${sessionUpcoming.id}/attendance`);
    });
  });

  it("lets an explicit class pick override the ?class_id= link", async () => {
    const user = userEvent.setup();
    useSixClasses();
    signInAs(testPrimaryTeacher);
    renderWithProviders(<SessionsPage />, {
      route: "/sessions?class_id=90000000-0000-4000-8000-000000000011",
      path: "/sessions",
    });
    await screen.findByRole("combobox", { name: "Lớp Văn 6A" });

    await pickOption(user, screen, "Lớp Văn 6A", "Toán 7B");

    expect(await screen.findByRole("combobox", { name: "Lớp Toán 7B" })).toBeInTheDocument();
    expect(screen.queryByRole("combobox", { name: "Lớp Văn 6A" })).not.toBeInTheDocument();
  });
});

describe("SessionsPage load states", () => {
  it("shows a loading state while the classes load", async () => {
    server.use(
      http.get(`${API_URL}/classes`, async () => {
        await delay("infinite");
        return HttpResponse.json(ok([], listMeta(0)));
      }),
    );
    renderSessionsPage();

    expect(await screen.findByText("Đang tải danh sách lớp…")).toBeInTheDocument();
  });

  it("shows the empty state when the center has no active class", async () => {
    server.use(http.get(`${API_URL}/classes`, () => HttpResponse.json(ok([], listMeta(0)))));
    renderSessionsPage();

    expect(
      await screen.findByText("Chưa có lớp nào đang hoạt động. Tạo một lớp trước khi điểm danh."),
    ).toBeInTheDocument();
  });

  it("shows a static error with a retry that refetches the classes", async () => {
    let requests = 0;
    server.use(
      http.get(`${API_URL}/classes`, () => {
        requests += 1;
        return HttpResponse.json(fail("INTERNAL_ERROR", "internal server error"), {
          status: 500,
        });
      }),
    );
    const user = userEvent.setup();
    renderSessionsPage();

    const alert = await screen.findByRole("alert");
    expect(alert).toHaveTextContent("Không tải được danh sách lớp");
    expect(screen.queryByText(/internal server error/i)).not.toBeInTheDocument();

    const before = requests;
    await user.click(within(alert).getByRole("button", { name: "Thử lại" }));
    await waitFor(() => expect(requests).toBeGreaterThan(before));
  });

  it("shows a static error with a retry when the sessions of the class cannot load", async () => {
    let requests = 0;
    server.use(
      http.get(`${API_URL}/classes/:classId/sessions`, () => {
        requests += 1;
        return HttpResponse.json(fail("INTERNAL_ERROR", "internal server error"), {
          status: 500,
        });
      }),
    );
    const user = userEvent.setup();
    renderSessionsPage();

    const alert = await screen.findByRole("alert");
    expect(alert).toHaveTextContent("Không tải được buổi học");

    const before = requests;
    await user.click(within(alert).getByRole("button", { name: "Thử lại" }));
    await waitFor(() => expect(requests).toBeGreaterThan(before));
  });
});

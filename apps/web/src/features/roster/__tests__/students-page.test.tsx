import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { delay, http, HttpResponse } from "msw";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { useAuthStore } from "@/features/auth";
import { API_URL, fail, listMeta, ok } from "@/test/msw/handlers";
import { server } from "@/test/msw/server";
import { renderWithProviders, signInAs, testPrimaryTeacher } from "@/test/utils";
import { mockViewport } from "@/test/viewport";

import { StudentsPage } from "../pages/students-page";
import {
  classSchedule,
  classWithSchedule,
  dayOfCurrentMonth,
  enrollmentActive,
  getRosterStore,
  resetRosterStore,
  rosterHandlers,
  studentOnlyChild,
  studentSiblingTwo,
} from "./roster-handlers";

/**
 * Two more active classes next to the seeded "Toán 6A" (Tuesday evening):
 * "Văn 6A" meets Monday morning, "Văn 8C" has no timetable. The default
 * handler filters them by `q`, `weekday` and `shift` like the API.
 */
function seedMoreClasses() {
  getRosterStore().classes.push(
    {
      ...classWithSchedule,
      id: "70000000-0000-4000-8000-000000000010",
      name: "Văn 6A",
      code: "VAN6A",
      schedules: [
        {
          ...classSchedule,
          id: "60000000-0000-4000-8000-000000000010",
          weekday: 1,
          start_time: "08:00",
        },
      ],
    },
    {
      ...classWithSchedule,
      id: "70000000-0000-4000-8000-000000000011",
      name: "Văn 8C",
      code: "VAN8C",
      schedules: [],
    },
  );
}

/** Query strings of every `GET /classes` list request made from now on. */
function captureClassListRequests() {
  const seen: URLSearchParams[] = [];
  server.events.on("request:start", ({ request }) => {
    const url = new URL(request.url);
    if (url.pathname.endsWith("/classes")) {
      seen.push(url.searchParams);
    }
  });
  return seen;
}

function renderStudentsPage(route = "/students") {
  signInAs(testPrimaryTeacher);
  return renderWithProviders(<StudentsPage />, {
    route,
    path: "/students",
    extraRoutes: [{ path: "/contacts", element: <p>Trang phụ huynh</p> }],
  });
}

function pageTabs() {
  return screen.getByRole("tablist", { name: "Khu vực" });
}

/** The class picker is named "Lớp" plus its trigger text (class name or placeholder). */
const CLASS_PICKER_NAME = /^Lớp /;

function classPicker() {
  return screen.getByRole("combobox", { name: CLASS_PICKER_NAME });
}

/** Opens the class picker, reads its option names in order, then closes it again. */
async function classOptionNames(user: ReturnType<typeof userEvent.setup>) {
  await user.click(classPicker());
  const listbox = await screen.findByRole("listbox", { name: "Chọn lớp" });
  const names = within(listbox)
    .getAllByRole("option")
    .map((option) => option.textContent);
  await user.keyboard("{Escape}");
  await waitFor(() => expect(screen.queryByRole("listbox")).not.toBeInTheDocument());
  return names;
}

function urlParams(router: { state: { location: { search: string } } }) {
  return new URLSearchParams(router.state.location.search);
}

beforeEach(() => {
  resetRosterStore();
  server.use(...rosterHandlers);
  // Desktop: the enroll dialog's class picker opens as a popover, not the sheet.
  mockViewport(1024);
});

afterEach(() => {
  useAuthStore.getState().clearSession();
  server.events.removeAllListeners("request:start");
});

describe("StudentsPage tabs", () => {
  it("opens a bare URL on every student of the center, without the enrollment columns", async () => {
    renderStudentsPage();

    const tabs = await screen.findByRole("tablist", { name: "Khu vực" });
    expect(await within(tabs).findByRole("tab", { name: "Tất cả (3)" })).toHaveAttribute(
      "aria-selected",
      "true",
    );
    const table = await screen.findByRole("table");
    expect(await within(table).findByRole("link", { name: "Trần Minh Khôi" })).toBeInTheDocument();
    expect(within(table).getAllByRole("link", { name: "Nguyễn Văn An" })).toHaveLength(2);
    expect(screen.getAllByRole("columnheader").map((th) => th.textContent)).toEqual([
      "Học sinh",
      "Người liên hệ",
      "Ghi chú và hành động",
    ]);
    // The class picker belongs to the by-class tab only.
    expect(screen.queryByRole("combobox", { name: CLASS_PICKER_NAME })).not.toBeInTheDocument();
  });

  it("issues no class, session or enrollment queries on the all tab", async () => {
    const requested: string[] = [];
    const onRequest = ({ request }: { request: Request }) => {
      requested.push(request.url);
    };
    server.events.on("request:start", onRequest);
    try {
      renderStudentsPage();
      await within(await screen.findByRole("table")).findByRole("link", {
        name: "Trần Minh Khôi",
      });
      expect(
        requested.filter(
          (url) =>
            url.includes("/classes") || url.includes("/sessions") || url.includes("/enrollments"),
        ),
      ).toEqual([]);
    } finally {
      server.events.removeListener("request:start", onRequest);
    }
  });

  it("switches panels when clicking the page tabs", async () => {
    renderStudentsPage();

    await screen.findByRole("tablist", { name: "Khu vực" });
    await userEvent.click(within(pageTabs()).getByRole("tab", { name: "Theo lớp" }));
    // The by-class panel brings the class picker with it.
    expect(await screen.findByRole("combobox", { name: CLASS_PICKER_NAME })).toBeInTheDocument();
    expect(within(pageTabs()).getByRole("tab", { name: "Theo lớp" })).toHaveAttribute(
      "aria-selected",
      "true",
    );

    await userEvent.click(within(pageTabs()).getByRole("tab", { name: /^Chưa vào lớp/ }));
    const table = await screen.findByRole("table");
    expect(await within(table).findByRole("link", { name: "Trần Minh Khôi" })).toBeInTheDocument();
    expect(screen.queryByRole("combobox", { name: CLASS_PICKER_NAME })).not.toBeInTheDocument();
  });

  it("moves between the page tabs with the arrow keys and labels the panel by the selected tab", async () => {
    const user = userEvent.setup();
    renderStudentsPage();

    const all = await within(await screen.findByRole("tablist", { name: "Khu vực" })).findByRole(
      "tab",
      { name: "Tất cả (3)" },
    );
    expect(screen.getByRole("tabpanel", { name: "Tất cả (3)" })).toBeInTheDocument();
    all.focus();
    await user.keyboard("{ArrowRight}");

    const byClass = within(pageTabs()).getByRole("tab", { name: "Theo lớp" });
    expect(byClass).toHaveAttribute("aria-selected", "true");
    expect(byClass).toHaveFocus();
    expect(screen.getByRole("tabpanel", { name: "Theo lớp" })).toBeInTheDocument();
  });

  it("opens the by-class tab for a legacy ?class_id= link without a tab param", async () => {
    renderStudentsPage(`/students?class_id=${classWithSchedule.id}`);

    const picker = await screen.findByRole("combobox", { name: "Lớp Toán 6A" });
    expect(picker).toHaveAttribute("data-value", classWithSchedule.id);
    expect(within(pageTabs()).getByRole("tab", { name: "Theo lớp" })).toHaveAttribute(
      "aria-selected",
      "true",
    );
  });

  it.each(["classes", "students"])("maps the retired ?tab=%s to the by-class tab", async (tab) => {
    renderStudentsPage(`/students?tab=${tab}`);

    expect(await screen.findByRole("combobox", { name: "Lớp Toán 6A" })).toHaveAttribute(
      "data-value",
      classWithSchedule.id,
    );
    expect(within(pageTabs()).getByRole("tab", { name: "Theo lớp" })).toHaveAttribute(
      "aria-selected",
      "true",
    );
  });

  it("falls back to the all tab on an unknown ?tab= value", async () => {
    renderStudentsPage("/students?tab=bogus");

    const tabs = await screen.findByRole("tablist", { name: "Khu vực" });
    expect(await within(tabs).findByRole("tab", { name: "Tất cả (3)" })).toHaveAttribute(
      "aria-selected",
      "true",
    );
  });

  it("filters the list by the ?q= search from the URL", async () => {
    renderStudentsPage("/students?q=khôi");

    expect(await screen.findByRole("searchbox", { name: "Tìm theo tên học sinh" })).toHaveValue(
      "khôi",
    );
    const table = await screen.findByRole("table");
    expect(await within(table).findByRole("link", { name: "Trần Minh Khôi" })).toBeInTheDocument();
    expect(within(table).queryByRole("link", { name: "Nguyễn Văn An" })).not.toBeInTheDocument();
  });
});

describe("StudentsPage load states", () => {
  it("shows a loading state while the students load", async () => {
    server.use(
      http.get(`${API_URL}/students`, async () => {
        await delay("infinite");
        return HttpResponse.json(ok([], listMeta(0)));
      }),
    );
    renderStudentsPage();

    expect(await screen.findByText("Đang tải danh sách học sinh…")).toBeInTheDocument();
  });

  it("shows the empty state in place of the table when no student matches", async () => {
    server.use(http.get(`${API_URL}/students`, () => HttpResponse.json(ok([], listMeta(0)))));
    renderStudentsPage();

    expect(await screen.findByText("Không có học sinh nào.")).toBeInTheDocument();
    expect(screen.queryByRole("table")).not.toBeInTheDocument();
  });

  it("shows a static error with a retry instead of claiming the roster is empty", async () => {
    let requests = 0;
    server.use(
      http.get(`${API_URL}/students`, () => {
        requests += 1;
        return HttpResponse.json(fail("INTERNAL_ERROR", "internal server error"), {
          status: 500,
        });
      }),
    );
    const user = userEvent.setup();
    renderStudentsPage();

    const alert = await screen.findByRole("alert");
    expect(alert).toHaveTextContent("Không tải được danh sách học sinh");
    expect(screen.queryByText("Không có học sinh nào.")).not.toBeInTheDocument();
    expect(screen.queryByText(/internal server error/i)).not.toBeInTheDocument();

    const before = requests;
    await user.click(within(alert).getByRole("button", { name: "Thử lại" }));
    await waitFor(() => expect(requests).toBeGreaterThan(before));
  });
});

describe("StudentsPage v2 layout", () => {
  beforeEach(() => {
    // Freeze only Date (setTimeout stays real for msw/userEvent): the BUỔI
    // column and the session fixtures both derive from "today", so a real
    // clock would move the expected counts as the month progresses.
    vi.useFakeTimers({ toFake: ["Date"] });
    vi.setSystemTime(new Date("2026-08-20T10:00:00"));
    // Re-seed under the frozen clock so fixture dates land in the same month.
    resetRosterStore();
  });

  afterEach(() => {
    vi.useRealTimers();
  });

  it("shows the v2 data-minimization subtitle", async () => {
    renderStudentsPage();

    await screen.findByRole("tablist", { name: "Khu vực" });
    expect(
      screen.getByText(
        "Chỉ lưu: họ tên · ngày nhập học · lớp · người liên hệ. Không thu thập gì thêm.",
      ),
    ).toBeInTheDocument();
  });

  it("renders the v2 columns with the current month in the sessions header", async () => {
    renderStudentsPage("/students?tab=by-class");

    await screen.findByRole("table");
    const headers = screen.getAllByRole("columnheader").map((th) => th.textContent);
    expect(headers).toEqual([
      "Học sinh",
      "Người liên hệ",
      "Nhập học",
      "Buổi T8",
      "Ghi chú và hành động",
    ]);
  });

  it("keeps only the roster actions in the students-tab header, in order", async () => {
    renderStudentsPage("/students?tab=by-class");

    // Owner-gated: waits for `/centers/me` to resolve, not just `/classes`.
    const enrollExisting = await screen.findByRole("button", { name: "Ghi danh học sinh" });
    const addStudent = await screen.findByRole("button", { name: "Thêm học sinh" });
    // Enroll sits right before add-student: picking an existing student is
    // offered before creating a new record, to steer away from duplicates.
    expect(enrollExisting.compareDocumentPosition(addStudent)).toBe(
      Node.DOCUMENT_POSITION_FOLLOWING,
    );
    // Class management moved into the classes tab: no settings link and no
    // create-class button up here anymore. The member-only report-send button
    // died with member access — the reports/notifications screens own sending.
    expect(screen.queryByRole("link", { name: "⚙ Cài đặt lớp" })).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Tạo lớp mới" })).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Gửi báo cáo" })).not.toBeInTheDocument();
  });

  it("shows enrollment start and this month's non-cancelled session count", async () => {
    renderStudentsPage("/students?tab=by-class");

    const table = await screen.findByRole("table");
    const link = await within(table).findByRole("link", { name: "Nguyễn Văn An" });
    const row = link.closest("tr")!;
    // Enrolled since 2026-01-05, so every non-cancelled session up to the
    // frozen "today" (Aug 20) counts: days 5, 12, 19. The cancelled day-8
    // session is skipped and day 26 is beyond the queried range — the
    // sessions GET generates missing rows server-side, so the page must not
    // ask for future dates.
    expect(within(row).getByText("05/01")).toBeInTheDocument();
    expect(await within(row).findByText("3")).toBeInTheDocument();
  });

  it("counts only sessions inside the student's enrollment window", async () => {
    getRosterStore().enrollments.push({
      ...enrollmentActive,
      id: "80000000-0000-4000-8000-000000000002",
      student_id: studentSiblingTwo.id,
      student_name: studentSiblingTwo.full_name,
      started_on: dayOfCurrentMonth(15),
    });
    renderStudentsPage("/students?tab=by-class");

    const table = await screen.findByRole("table");
    // Two enrolled students share the same full name; the display-note badge
    // is the row's distinguishing mark.
    const badge = await within(table).findByText("Em, lớp 7B");
    const row = badge.closest("tr")!;
    // Joined day 15: of the queried sessions (up to Aug 20) only day 19
    // falls inside the enrollment window.
    expect(await within(row).findByText("1")).toBeInTheDocument();
    expect(within(row).getByText("15/08")).toBeInTheDocument();
  });

  it("issues no per-class queries on the unenrolled tab", async () => {
    const requested: string[] = [];
    const onRequest = ({ request }: { request: Request }) => {
      requested.push(request.url);
    };
    server.events.on("request:start", onRequest);
    try {
      // Legacy sentinel deep link — must still resolve to the unenrolled tab.
      renderStudentsPage("/students?class_id=none");
      await screen.findAllByRole("link", { name: "Trần Minh Khôi" });
      expect(within(pageTabs()).getByRole("tab", { name: /^Chưa vào lớp/ })).toHaveAttribute(
        "aria-selected",
        "true",
      );
      // No class is selected: neither the sessions nor the enrollments
      // query may fire (acceptance criterion 3 — no hidden fan-out).
      expect(
        requested.filter((url) => url.includes("/sessions") || url.includes("/enrollments")),
      ).toEqual([]);
    } finally {
      server.events.removeListener("request:start", onRequest);
    }
  });

  it("renders dashes for enrollment data on the unenrolled tab", async () => {
    renderStudentsPage();

    await screen.findByRole("tablist", { name: "Khu vực" });
    await userEvent.click(within(pageTabs()).getByRole("tab", { name: "Chưa vào lớp" }));
    const table = await screen.findByRole("table");
    const link = await within(table).findByRole("link", { name: "Trần Minh Khôi" });
    const row = link.closest("tr")!;
    // No enrollment for this tab: both NHẬP HỌC and BUỔI T{m} degrade to "—".
    expect(within(row).getAllByText("—")).toHaveLength(2);
  });
});

describe("StudentsPage roster flows", () => {
  it("opens the edit dialog from Sửa and the anonymize dialog from Xoá", async () => {
    renderStudentsPage("/students?tab=by-class");

    // Anchor on the class-scoped row: the first students fetch runs before
    // the classes list resolves the default class, so the initial unscoped
    // rows are replaced once the scope narrows — a click must wait for the
    // settled row, not the transient one.
    const table = await screen.findByRole("table");
    const row = (await within(table).findByRole("link", { name: "Nguyễn Văn An" })).closest("tr")!;
    await userEvent.click(within(row).getByRole("button", { name: "Sửa" }));
    expect(await screen.findByRole("dialog", { name: "Sửa học sinh" })).toBeInTheDocument();
    await userEvent.click(screen.getByRole("button", { name: "Huỷ" }));

    await userEvent.click(within(row).getByRole("button", { name: "Xoá" }));
    expect(await screen.findByRole("dialog", { name: "Xoá học sinh" })).toBeInTheDocument();
  });

  it("enrolling from the unenrolled tab lands on the class's students tab", async () => {
    renderStudentsPage("/students?tab=unenrolled");

    const table = await screen.findByRole("table");
    const row = (await within(table).findByRole("link", { name: "Trần Minh Khôi" })).closest("tr")!;
    await userEvent.click(within(row).getByRole("button", { name: "Ghi danh vào lớp" }));
    const dialog = await screen.findByRole("dialog", { name: "Ghi danh vào lớp" });
    await userEvent.click(within(dialog).getByRole("combobox", { name: "Lớp" }));
    await userEvent.click(await screen.findByRole("option", { name: /Toán 6A/ }));
    await userEvent.click(within(dialog).getByRole("button", { name: "Ghi danh vào lớp" }));

    // onSuccess switches tab AND selects the enrollment's class, so the new
    // student is visible immediately in the class just enrolled into.
    expect(await screen.findByRole("combobox", { name: "Lớp Toán 6A" })).toHaveAttribute(
      "data-value",
      classWithSchedule.id,
    );
    expect(within(pageTabs()).getByRole("tab", { name: "Theo lớp" })).toHaveAttribute(
      "aria-selected",
      "true",
    );
  });

  it("postponing step 2 of the add-student wizard opens the unenrolled tab", async () => {
    renderStudentsPage("/students?tab=by-class");

    await userEvent.click(await screen.findByRole("button", { name: "Thêm học sinh" }));
    const wizard = await screen.findByRole("dialog", { name: /Thêm học sinh/ });
    expect(within(wizard).getByText("Bước 1/2")).toBeInTheDocument();
    await userEvent.type(within(wizard).getByRole("textbox", { name: "Họ và tên" }), "Lê Thu Hà");
    await userEvent.click(await within(wizard).findByRole("option", { name: /Nguyễn Thị Lan/ }));
    await userEvent.click(within(wizard).getByRole("button", { name: "Tiếp tục: Ghi danh →" }));

    const stepTwo = await screen.findByRole("dialog", { name: /Ghi danh vào lớp/ });
    expect(within(stepTwo).getByText("Bước 2/2")).toBeInTheDocument();
    await userEvent.click(within(stepTwo).getByRole("button", { name: "Để sau" }));

    expect(
      await screen.findByText('Đã lưu hồ sơ — ghi danh sau ở tab "Chưa vào lớp"'),
    ).toBeInTheDocument();
    expect(within(pageTabs()).getByRole("tab", { name: /^Chưa vào lớp/ })).toHaveAttribute(
      "aria-selected",
      "true",
    );
  });
});

describe("StudentsPage class filters", () => {
  it("shows the class filters and the student search in one card, even with a single class", async () => {
    renderStudentsPage("/students?tab=by-class");

    await screen.findByRole("combobox", { name: "Lớp Toán 6A" });
    const classSearch = screen.getByRole("searchbox", { name: "Tìm lớp học" });
    const studentSearch = screen.getByRole("searchbox", { name: "Tìm theo tên học sinh" });
    expect(classSearch).toHaveAttribute("placeholder", "Tìm kiếm theo tên, mã lớp học");
    expect(screen.getByRole("combobox", { name: /Ngày học/ })).toBeInTheDocument();
    expect(screen.getByRole("combobox", { name: /Ca học/ })).toBeInTheDocument();
    // Order inside the card: class filters, class picker, student search.
    expect(classSearch.compareDocumentPosition(classPicker())).toBe(
      Node.DOCUMENT_POSITION_FOLLOWING,
    );
    expect(classPicker().compareDocumentPosition(studentSearch)).toBe(
      Node.DOCUMENT_POSITION_FOLLOWING,
    );
  });

  it("keeps the class filters off the other tabs", async () => {
    renderStudentsPage("/students?tab=unenrolled");

    expect(
      await screen.findByRole("searchbox", { name: "Tìm theo tên học sinh" }),
    ).toBeInTheDocument();
    expect(screen.queryByRole("searchbox", { name: "Tìm lớp học" })).not.toBeInTheDocument();
  });

  it("narrows the class picker server-side by the debounced search without touching tab or class", async () => {
    const user = userEvent.setup();
    seedMoreClasses();
    const seen = captureClassListRequests();
    const { router } = renderStudentsPage(
      `/students?tab=by-class&class_id=${classWithSchedule.id}`,
    );

    await screen.findByRole("combobox", { name: "Lớp Toán 6A" });
    expect(await classOptionNames(user)).toEqual(["Toán 6A", "Văn 6A", "Văn 8C"]);
    await user.type(screen.getByRole("searchbox", { name: "Tìm lớp học" }), "văn");

    // The selected class drops out of the narrowed list but stays selected,
    // so the picker keeps its name while offering only the matches.
    await waitFor(() => expect(seen.at(-1)!.get("q")).toBe("văn"));
    expect(await classOptionNames(user)).toEqual(["Văn 6A", "Văn 8C"]);
    expect(classPicker()).toHaveAccessibleName("Lớp Toán 6A");
    expect(urlParams(router).get("class_q")).toBe("văn");
    expect(urlParams(router).get("tab")).toBe("by-class");
    expect(urlParams(router).get("class_id")).toBe(classWithSchedule.id);
    // The page-level tabs are a separate tablist and never filter away.
    expect(within(pageTabs()).getAllByRole("tab")).toHaveLength(3);
  });

  it("filters the class picker by shift", async () => {
    const user = userEvent.setup();
    seedMoreClasses();
    const seen = captureClassListRequests();
    const { router } = renderStudentsPage("/students?tab=by-class");

    await screen.findByRole("combobox", { name: "Lớp Toán 6A" });
    await user.click(screen.getByRole("combobox", { name: /Ca học/ }));
    await user.click(
      within(await screen.findByRole("listbox")).getByRole("option", { name: "Sáng" }),
    );

    await waitFor(() => expect(seen.at(-1)!.get("shift")).toBe("morning"));
    expect(await classOptionNames(user)).toEqual(["Văn 6A"]);
    expect(classPicker()).toHaveAccessibleName("Lớp Toán 6A");
    expect(urlParams(router).get("shift")).toBe("morning");
  });

  it("keeps the selected class's roster and enroll action when the filters hide it from the picker", async () => {
    renderStudentsPage("/students?tab=by-class&class_q=hoá 12");

    expect(await screen.findByText("Không có lớp nào khớp bộ lọc.")).toBeInTheDocument();
    expect(screen.queryByRole("combobox", { name: CLASS_PICKER_NAME })).not.toBeInTheDocument();
    expect(screen.getByRole("searchbox", { name: "Tìm lớp học" })).toHaveValue("hoá 12");
    expect(await screen.findByRole("button", { name: "Ghi danh học sinh" })).toBeInTheDocument();
    const table = await screen.findByRole("table");
    expect(await within(table).findByRole("link", { name: "Nguyễn Văn An" })).toBeInTheDocument();
  });

  it("lets the student search and the class search write the URL without clobbering each other", async () => {
    const user = userEvent.setup();
    const { router } = renderStudentsPage(
      `/students?tab=by-class&class_id=${classWithSchedule.id}`,
    );

    await screen.findByRole("combobox", { name: "Lớp Toán 6A" });
    await user.type(screen.getByRole("searchbox", { name: "Tìm theo tên học sinh" }), "khôi");
    await user.type(screen.getByRole("searchbox", { name: "Tìm lớp học" }), "toán");

    await waitFor(() => {
      expect(urlParams(router).get("q")).toBe("khôi");
      expect(urlParams(router).get("class_q")).toBe("toán");
    });
    expect(urlParams(router).get("tab")).toBe("by-class");
    expect(urlParams(router).get("class_id")).toBe(classWithSchedule.id);
  });
});

/** A member-shaped `/centers/me` holding exactly `permissions`. */
function asMember(permissions: string[]) {
  server.use(
    http.get(`${API_URL}/centers/me`, () =>
      HttpResponse.json(ok({ center_name: "Trung Tâm Bình Minh", permissions })),
    ),
  );
}

/**
 * Adds `count` active classes after the fixture class and serves the class
 * list one page at a time, so only the first page is ever listed. The detail
 * read (`GET /classes/:id`) stays the shared roster handler over the store.
 */
function seedManyActiveClasses(count: number) {
  const store = getRosterStore();
  for (let index = 0; index < count; index += 1) {
    store.classes.push({
      ...classWithSchedule,
      id: `70000000-0000-4000-8000-${String(100 + index).padStart(12, "0")}`,
      name: `Lớp phụ ${String(index + 1).padStart(2, "0")}`,
      code: `PHU${index + 1}`,
      schedules: [],
    });
  }
  server.use(
    http.get(`${API_URL}/classes`, ({ request }) => {
      const params = new URL(request.url).searchParams;
      const page = Number(params.get("page") ?? "1");
      const perPage = Number(params.get("per_page") ?? "20");
      const q = params.get("q")?.toLowerCase() ?? "";
      const active = store.classes.filter(
        (klass) => klass.status === "active" && (!q || klass.name.toLowerCase().includes(q)),
      );
      const items = active.slice((page - 1) * perPage, page * perPage);
      return HttpResponse.json(ok(items, listMeta(active.length, page, perPage)));
    }),
  );
  return store.classes;
}

describe("StudentsPage class deep links", () => {
  it("selects a ?class_id= class beyond the first page of active classes", async () => {
    const classes = seedManyActiveClasses(24);
    const farClass = classes.at(-1)!;
    const studentRequests = captureRequests("/students");
    renderStudentsPage(`/students?tab=by-class&class_id=${farClass.id}`);

    expect(await screen.findByRole("combobox", { name: `Lớp ${farClass.name}` })).toHaveAttribute(
      "data-value",
      farClass.id,
    );
    await waitFor(() => expect(studentRequests.at(-1)?.get("class_id")).toBe(farClass.id));
    // The roster never asked for the default class while the link was validated.
    expect(studentRequests.every((params) => params.get("class_id") === farClass.id)).toBe(true);
  });

  it("falls back to the first active class when ?class_id= names an archived class", async () => {
    const archived = {
      ...classWithSchedule,
      id: "70000000-0000-4000-8000-000000000098",
      name: "Cũ 5A",
      code: "CU5A",
      status: "archived" as const,
    };
    getRosterStore().classes.push(archived);
    const studentRequests = captureRequests("/students");
    renderStudentsPage(`/students?tab=by-class&class_id=${archived.id}`);

    expect(
      await screen.findByRole("combobox", { name: `Lớp ${classWithSchedule.name}` }),
    ).toHaveAttribute("data-value", classWithSchedule.id);
    await waitFor(() => expect(studentRequests.at(-1)?.get("class_id")).toBe(classWithSchedule.id));
    expect(studentRequests.some((params) => params.get("class_id") === archived.id)).toBe(false);
  });

  it("falls back to the first active class when ?class_id= names an unreadable class", async () => {
    const studentRequests = captureRequests("/students");
    renderStudentsPage("/students?tab=by-class&class_id=ffffffff-0000-4000-8000-000000000000");

    expect(
      await screen.findByRole("combobox", { name: `Lớp ${classWithSchedule.name}` }),
    ).toHaveAttribute("data-value", classWithSchedule.id);
    await waitFor(() => expect(studentRequests.at(-1)?.get("class_id")).toBe(classWithSchedule.id));
  });
});

describe("StudentsPage permissions", () => {
  it("gives the owner every write action", async () => {
    renderStudentsPage("/students?tab=unenrolled");

    const table = await screen.findByRole("table");
    const row = (await within(table).findByRole("link", { name: "Trần Minh Khôi" })).closest("tr")!;
    expect(within(row).getByRole("button", { name: "Ghi danh vào lớp" })).toBeInTheDocument();
    expect(within(row).getByRole("button", { name: "Sửa" })).toBeInTheDocument();
    expect(within(row).getByRole("button", { name: "Xoá" })).toBeInTheDocument();
    expect(within(row).getByRole("link", { name: "Nguyễn Thị Lan" })).toHaveAttribute(
      "href",
      `/contacts/${studentOnlyChild.contact_id}`,
    );
    expect(screen.getByRole("button", { name: "Thêm học sinh" })).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Nhập từ Excel" })).toHaveAttribute(
      "href",
      "/students/import",
    );
    expect(
      screen.queryByText("Liên hệ chủ trung tâm để thêm hoặc sửa học sinh."),
    ).not.toBeInTheDocument();
  });

  it("shows a students.list-only teacher a read-only list", async () => {
    asMember(["students.list"]);
    renderStudentsPage("/students?tab=unenrolled");

    const table = await screen.findByRole("table");
    const row = (await within(table).findByRole("link", { name: "Trần Minh Khôi" })).closest("tr")!;
    expect(
      await screen.findByText("Liên hệ chủ trung tâm để thêm hoặc sửa học sinh."),
    ).toBeInTheDocument();
    expect(within(row).queryByRole("button")).not.toBeInTheDocument();
    // Without contacts.view_all the contact name is plain text, not a link
    // to a page that would redirect away.
    expect(within(row).getByText("Nguyễn Thị Lan")).toBeInTheDocument();
    expect(within(row).queryByRole("link", { name: "Nguyễn Thị Lan" })).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Thêm học sinh" })).not.toBeInTheDocument();
    expect(screen.queryByRole("link", { name: "Nhập từ Excel" })).not.toBeInTheDocument();
    expect(
      within(pageTabs())
        .getAllByRole("tab")
        .map((tab) => tab.textContent),
    ).toEqual(["Tất cả", "Theo lớp", "Chưa vào lớp (2)"]);
  });

  it("offers the three student tabs, contacts not among them", async () => {
    renderStudentsPage();

    await within(await screen.findByRole("tablist", { name: "Khu vực" })).findByRole("tab", {
      name: "Tất cả (3)",
    });
    expect(
      within(pageTabs())
        .getAllByRole("tab")
        .map((tab) => tab.textContent?.replace(/ \(\d+\)$/, "")),
    ).toEqual(["Tất cả", "Theo lớp", "Chưa vào lớp"]);
  });

  it("sends an old ?tab=contacts link to the contacts page with its other params", async () => {
    const { router } = renderStudentsPage(
      "/students?tab=contacts&q=lan&month=2026-12&page=2&per_page=50",
    );

    expect(await screen.findByText("Trang phụ huynh")).toBeInTheDocument();
    expect(router.state.location.pathname).toBe("/contacts");
    expect(router.state.location.search).toBe("?q=lan&month=2026-12&page=2&per_page=50");
  });

  it("sends the old contacts link on even without students.list", async () => {
    asMember(["contacts.view_all"]);
    renderStudentsPage("/students?tab=contacts");

    expect(await screen.findByText("Trang phụ huynh")).toBeInTheDocument();
  });

  it("falls back to the all tab when ?tab=contacts is opened without contacts.view_all", async () => {
    asMember(["students.list"]);
    renderStudentsPage("/students?tab=contacts");

    await screen.findByRole("tablist", { name: "Khu vực" });
    expect(await within(pageTabs()).findByRole("tab", { name: "Tất cả (3)" })).toHaveAttribute(
      "aria-selected",
      "true",
    );
    expect(screen.queryByRole("list", { name: "Danh sách người liên hệ" })).not.toBeInTheDocument();
  });

  it("offers the Excel import to a member holding imports.run", async () => {
    asMember(["students.list", "imports.run"]);
    renderStudentsPage();

    expect(await screen.findByRole("link", { name: "Nhập từ Excel" })).toHaveAttribute(
      "href",
      "/students/import",
    );
    expect(screen.queryByRole("button", { name: "Thêm học sinh" })).not.toBeInTheDocument();
  });

  it("redirects a member without students.list to the dashboard without any roster request", async () => {
    asMember([]);
    const requested: string[] = [];
    const onRequest = ({ request }: { request: Request }) => {
      requested.push(request.url);
    };
    server.events.on("request:start", onRequest);
    try {
      signInAs(testPrimaryTeacher);
      renderWithProviders(<StudentsPage />, {
        route: "/students",
        path: "/students",
        extraRoutes: [{ path: "/", element: <div>Trang tổng quan</div> }],
      });

      expect(await screen.findByText("Trang tổng quan")).toBeInTheDocument();
      // The guard is a shell around the content component, so the roster
      // queries never mount — zero requests beyond /centers/me itself.
      expect(
        requested.filter(
          (url) =>
            url.includes("/classes") ||
            url.includes("/students") ||
            url.includes("/contacts") ||
            url.includes("/sessions") ||
            url.includes("/enrollments"),
        ),
      ).toEqual([]);
    } finally {
      server.events.removeListener("request:start", onRequest);
    }
  });
});

/** Pushes students "Học sinh 03" … up to `total` rows in all; `enrollIn` also enrolls them there. */
function seedStudents(total: number, enrollIn?: string) {
  const store = getRosterStore();
  for (let index = store.students.length; index < total; index++) {
    const id = `50000000-0000-4000-8000-${String(100 + index).padStart(12, "0")}`;
    const fullName = `Học sinh ${String(index).padStart(2, "0")}`;
    store.students.push({ ...studentOnlyChild, id, full_name: fullName });
    if (enrollIn) {
      store.enrollments.push({
        ...enrollmentActive,
        id: `80000000-0000-4000-8000-${String(100 + index).padStart(12, "0")}`,
        student_id: id,
        student_name: fullName,
        class_id: enrollIn,
      });
    }
  }
}

/** Query strings of every `GET <path>` request made from now on. */
function captureRequests(path: string) {
  const seen: URLSearchParams[] = [];
  server.events.on("request:start", ({ request }) => {
    const url = new URL(request.url);
    if (url.pathname.endsWith(path)) {
      seen.push(url.searchParams);
    }
  });
  return seen;
}

/** Plain DOM count: role queries over a long table are slow. */
function bodyRowCount() {
  return screen.getByRole("table").querySelectorAll("tbody tr").length;
}

/**
 * Enrollments narrowed by `student_ids` like the API; the shared handler
 * ignores that filter.
 */
function serveEnrollmentsByStudentIds() {
  server.use(
    http.get(`${API_URL}/enrollments`, ({ request }) => {
      const url = new URL(request.url);
      const classId = url.searchParams.get("class_id");
      const ids = url.searchParams.get("student_ids")?.split(",");
      const items = getRosterStore().enrollments.filter(
        (enrollment) =>
          (!classId || enrollment.class_id === classId) &&
          !enrollment.ended_on &&
          (!ids || ids.includes(enrollment.student_id)),
      );
      return HttpResponse.json(ok(items, listMeta(items.length)));
    }),
  );
}

describe("StudentsPage paging", () => {
  it("pages the all tab 20 rows at a time and keeps the tab count on the total", async () => {
    seedStudents(25);
    const user = userEvent.setup();
    const seen = captureRequests("/students");
    const { router } = renderStudentsPage();

    expect(await screen.findByText("Hiển thị 1–20 / 25")).toBeInTheDocument();
    expect(bodyRowCount()).toBe(20);
    expect(within(pageTabs()).getByRole("tab", { name: "Tất cả (25)" })).toBeInTheDocument();
    expect(seen.at(-1)!.get("per_page")).toBe("20");

    await user.click(screen.getByRole("button", { name: "Trang 2" }));

    expect(await screen.findByText("Hiển thị 21–25 / 25")).toBeInTheDocument();
    expect(bodyRowCount()).toBe(5);
    expect(seen.at(-1)!.get("page")).toBe("2");
    expect(urlParams(router).get("page")).toBe("2");
    expect(within(pageTabs()).getByRole("tab", { name: "Tất cả (25)" })).toBeInTheDocument();
  });

  it("pages the unenrolled tab from the URL", async () => {
    seedStudents(25);
    const seen = captureRequests("/students");
    renderStudentsPage("/students?tab=unenrolled&page=2");

    // Two seeded students are unenrolled plus the 22 added ones.
    expect(await screen.findByText("Hiển thị 21–24 / 24")).toBeInTheDocument();
    expect(seen.at(-1)!.get("unenrolled")).toBe("true");
    expect(seen.at(-1)!.get("page")).toBe("2");
  });

  it("drops the page on a tab switch", async () => {
    seedStudents(25);
    const user = userEvent.setup();
    const seen = captureRequests("/students");
    const { router } = renderStudentsPage("/students?page=2");

    expect(await screen.findByText("Hiển thị 21–25 / 25")).toBeInTheDocument();
    await user.click(within(pageTabs()).getByRole("tab", { name: "Chưa vào lớp" }));

    expect(await screen.findByText("Hiển thị 1–20 / 24")).toBeInTheDocument();
    expect(urlParams(router).get("page")).toBeNull();
    expect(urlParams(router).get("tab")).toBe("unenrolled");
    expect(seen.at(-1)!.get("page")).toBe("1");
  });

  it("drops the page when the student search changes", async () => {
    seedStudents(25);
    const user = userEvent.setup();
    const { router } = renderStudentsPage("/students?page=2");

    expect(await screen.findByText("Hiển thị 21–25 / 25")).toBeInTheDocument();
    await user.type(screen.getByRole("searchbox", { name: "Tìm theo tên học sinh" }), "học sinh");

    await waitFor(() => expect(urlParams(router).get("q")).toBe("học sinh"));
    expect(urlParams(router).get("page")).toBeNull();
    expect(await screen.findByText("Hiển thị 1–20 / 22")).toBeInTheDocument();
  });

  it("returns to the last page when the URL runs past the end", async () => {
    seedStudents(25);
    const { router } = renderStudentsPage("/students?page=9");

    expect(await screen.findByText("Hiển thị 21–25 / 25")).toBeInTheDocument();
    expect(urlParams(router).get("page")).toBe("2");
  });

  it("joins the by-class page to the enrollments of exactly its visible students", async () => {
    seedStudents(25, classWithSchedule.id);
    serveEnrollmentsByStudentIds();
    const user = userEvent.setup();
    const students = captureRequests("/students");
    const enrollments = captureRequests("/enrollments");
    renderStudentsPage(`/students?tab=by-class&class_id=${classWithSchedule.id}`);

    // The older sibling and the 22 added students are enrolled in Toán 6A.
    expect(await screen.findByText("Hiển thị 1–20 / 23")).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Trang 2" }));
    expect(await screen.findByText("Hiển thị 21–23 / 23")).toBeInTheDocument();

    expect(students.at(-1)!.get("class_id")).toBe(classWithSchedule.id);
    expect(students.at(-1)!.get("page")).toBe("2");
    const table = screen.getByRole("table");
    const visibleIds = Array.from(table.querySelectorAll("tbody tr a[href^='/students/']")).map(
      (link) => link.getAttribute("href")!.replace("/students/", ""),
    );
    expect(visibleIds).toHaveLength(3);
    await waitFor(() =>
      expect(enrollments.at(-1)!.get("student_ids")?.split(",")).toEqual(visibleIds),
    );
    expect(enrollments.at(-1)!.get("class_id")).toBe(classWithSchedule.id);
    // The join lands: each visible row shows its enrollment start.
    const lastRow = table.querySelectorAll("tbody tr")[2] as HTMLElement;
    expect(await within(lastRow).findByText("05/01")).toBeInTheDocument();
  });

  it("drops the page when a class filter changes", async () => {
    seedMoreClasses();
    seedStudents(25, classWithSchedule.id);
    const user = userEvent.setup();
    const { router } = renderStudentsPage(
      `/students?tab=by-class&class_id=${classWithSchedule.id}&page=2`,
    );

    expect(await screen.findByText("Hiển thị 21–23 / 23")).toBeInTheDocument();
    await user.click(screen.getByRole("combobox", { name: /Ca học/ }));
    await user.click(
      within(await screen.findByRole("listbox")).getByRole("option", { name: "Sáng" }),
    );

    await waitFor(() => expect(urlParams(router).get("shift")).toBe("morning"));
    await waitFor(() => expect(urlParams(router).get("page")).toBeNull());
    // The filter narrows only the picker; the selected class's roster stays.
    expect(urlParams(router).get("class_id")).toBe(classWithSchedule.id);
    expect(await screen.findByText("Hiển thị 1–20 / 23")).toBeInTheDocument();
  });

  it("drops the page when another class is picked", async () => {
    seedMoreClasses();
    seedStudents(25, classWithSchedule.id);
    const user = userEvent.setup();
    const { router } = renderStudentsPage(
      `/students?tab=by-class&class_id=${classWithSchedule.id}&page=2`,
    );

    expect(await screen.findByText("Hiển thị 21–23 / 23")).toBeInTheDocument();
    await user.click(await screen.findByRole("combobox", { name: /^Lớp/ }));
    await user.click(await screen.findByRole("option", { name: /Văn 6A/ }));

    await waitFor(() =>
      expect(urlParams(router).get("class_id")).toBe("70000000-0000-4000-8000-000000000010"),
    );
    expect(urlParams(router).get("page")).toBeNull();
  });
});

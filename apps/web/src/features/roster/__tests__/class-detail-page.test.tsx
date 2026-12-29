import { screen, waitFor, within } from "@testing-library/react";
import { ClassSettingsRedirect } from "../components/class-settings-redirect";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { useAuthStore } from "@/features/auth";
import {
  buildCycleInvoice,
  buildCycleSessions,
  buildCycleSummary,
  resetCycleRequestLog,
  seedCycles,
} from "@/features/tuition/__tests__/tuition-handlers";
import { addDaysIso, localTodayIso } from "@/lib/utils";
import { API_URL, fail, listMeta, ok } from "@/test/msw/handlers";
import { server } from "@/test/msw/server";
import { pickOption } from "@/test/pick-option";
import { renderWithProviders, signInAs, testPrimaryTeacher } from "@/test/utils";

import { ClassDetailPage } from "../pages/class-detail-page";
import type { Enrollment, Student } from "../schemas/roster-schemas";
import {
  classWithSchedule,
  contactTwoChildren,
  enrollmentActive,
  getRosterStore,
  resetRosterStore,
  rosterHandlers,
  studentSiblingOne,
} from "./roster-handlers";

function renderPage(route = `/classes/${classWithSchedule.id}`) {
  return renderWithProviders(<ClassDetailPage />, {
    route,
    path: "/classes/:id",
    extraRoutes: [
      { path: "/classes", element: <div>class-list-stub</div> },
      { path: "/classes/:id/settings", element: <ClassSettingsRedirect /> },
      { path: "/billing/:periodId", element: <div>billing-review-stub</div> },
    ],
  });
}

/** Non-owner center member without any class staff role: read-only everywhere. */
const memberCenterHandler = http.get(`${API_URL}/centers/me`, () =>
  HttpResponse.json(ok({ center_name: "Trung Tâm Bình Minh", permissions: ["classes.read"] })),
);

/** Turns the stored class to cycles of eight sessions. */
function makeCycleClass() {
  getRosterStore().classes[0]!.tuition = {
    model: "cycle",
    session_count: 8,
    due_days: 7,
    remind_at: 3,
  };
}

describe("ClassDetailPage", () => {
  beforeEach(() => {
    resetRosterStore();
    resetCycleRequestLog();
    seedCycles();
    server.use(...rosterHandlers);
    signInAs(testPrimaryTeacher);
  });

  afterEach(() => {
    useAuthStore.getState().clearSession();
  });

  it("renders the header with code, phase chip, back link and edit button", async () => {
    renderPage();
    expect(await screen.findByRole("heading", { level: 1, name: "Toán 6A" })).toBeInTheDocument();
    expect(screen.getByText("Mã lớp: TOAN6A")).toBeInTheDocument();
    expect(screen.getByText("Đang học")).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Quay lại danh sách lớp" })).toHaveAttribute(
      "href",
      "/classes",
    );
    expect(screen.getByRole("button", { name: "Sửa lớp" })).toBeInTheDocument();
  });

  it("opens the edit dialog from the header and preserves the tab parameter", async () => {
    const user = userEvent.setup();
    const { router } = renderPage(`/classes/${classWithSchedule.id}?tab=students`);
    await user.click(await screen.findByRole("button", { name: "Sửa lớp" }));
    expect(await screen.findByRole("dialog", { name: "Sửa lớp học" })).toBeInTheDocument();
    expect(router.state.location.search).toContain("tab=students");
    expect(router.state.location.search).toContain("edit=1");
    await user.click(screen.getByRole("button", { name: "Huỷ" }));
    await waitFor(() => expect(router.state.location.search).not.toContain("edit=1"));
    expect(router.state.location.search).toContain("tab=students");
  });

  it("drops the students page when switching to another tab", async () => {
    const user = userEvent.setup();
    const { router } = renderPage(`/classes/${classWithSchedule.id}?tab=students&page=2`);
    await user.click(await screen.findByRole("tab", { name: "Buổi học" }));
    await waitFor(() => expect(router.state.location.search).toContain("tab=sessions"));
    expect(router.state.location.search).not.toContain("page=");
  });

  it("opens the dialog from ?edit=1 but not for a member without write permission", async () => {
    renderPage(`/classes/${classWithSchedule.id}?edit=1`);
    expect(await screen.findByRole("dialog", { name: "Sửa lớp học" })).toBeInTheDocument();
  });

  it("redirects old settings bookmarks to detail with the dialog open", async () => {
    const { router } = renderPage(`/classes/${classWithSchedule.id}/settings`);
    expect(await screen.findByRole("dialog", { name: "Sửa lớp học" })).toBeInTheDocument();
    expect(router.state.location.pathname).toBe(`/classes/${classWithSchedule.id}`);
    expect(router.state.location.search).toBe("?edit=1");
  });

  it("ignores ?edit=1 for a caller without write permission", async () => {
    server.use(memberCenterHandler);
    renderPage(`/classes/${classWithSchedule.id}?edit=1`);
    await screen.findByRole("heading", { level: 1, name: "Toán 6A" });
    expect(screen.queryByRole("dialog", { name: "Sửa lớp học" })).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Sửa lớp" })).not.toBeInTheDocument();
  });

  describe("teacher awaiting activation", () => {
    const period = {
      id: "b1000000-0000-4000-8000-000000000001",
      teacher_id: classWithSchedule.teacher_id,
      year: 2026,
      month: 12,
      period_start: "2026-12-01",
      period_end: "2026-12-31",
      status: "open",
      closed_at: null,
    };

    it("lets the owner open this month's period for the teacher and lands on its review", async () => {
      getRosterStore().classes[0]!.teacher_placeholder = true;
      let sent: unknown;
      server.use(
        http.post(`${API_URL}/billing-periods`, async ({ request }) => {
          sent = await request.json();
          return HttpResponse.json(ok(period), { status: 201 });
        }),
      );
      const user = userEvent.setup();
      const { router } = renderPage();
      await user.click(await screen.findByRole("button", { name: "Mở kỳ học phí tháng này" }));
      await waitFor(() => expect(router.state.location.pathname).toBe(`/billing/${period.id}`));
      const now = new Date();
      expect(sent).toEqual({
        year: now.getFullYear(),
        month: now.getMonth() + 1,
        teacher_id: classWithSchedule.teacher_id,
      });
    });

    it("keeps the owner on the class and says so when the period cannot be opened", async () => {
      getRosterStore().classes[0]!.teacher_placeholder = true;
      server.use(
        http.post(`${API_URL}/billing-periods`, () =>
          HttpResponse.json(fail("NOT_FOUND", "teacher not found"), { status: 404 }),
        ),
      );
      const user = userEvent.setup();
      const { router } = renderPage();
      await user.click(await screen.findByRole("button", { name: "Mở kỳ học phí tháng này" }));
      expect(await screen.findByText("Không mở được kỳ học phí")).toBeInTheDocument();
      expect(router.state.location.pathname).toBe(`/classes/${classWithSchedule.id}`);
    });

    it("offers nothing when the teacher can sign in", async () => {
      renderPage();
      await screen.findByRole("heading", { level: 1, name: "Toán 6A" });
      expect(
        screen.queryByRole("button", { name: "Mở kỳ học phí tháng này" }),
      ).not.toBeInTheDocument();
    });

    it("offers nothing to a member who is not the owner", async () => {
      server.use(memberCenterHandler);
      getRosterStore().classes[0]!.teacher_placeholder = true;
      renderPage();
      await screen.findByRole("heading", { level: 1, name: "Toán 6A" });
      expect(
        screen.queryByRole("button", { name: "Mở kỳ học phí tháng này" }),
      ).not.toBeInTheDocument();
    });
  });

  it("links the course chip to the catalog when the class is attached to a course", async () => {
    getRosterStore().classes[0]!.course = {
      id: "90000000-0000-4000-8000-000000000001",
      code: "TOAN-6",
      name: "Toán 6 nền tảng",
    };
    renderPage();
    expect(await screen.findByRole("heading", { level: 1, name: "Toán 6A" })).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Khóa: TOAN-6 · Toán 6 nền tảng" })).toHaveAttribute(
      "href",
      "/courses/90000000-0000-4000-8000-000000000001",
    );
  });

  it("shows the course as plain text when the member cannot open the catalog", async () => {
    server.use(memberCenterHandler);
    getRosterStore().classes[0]!.course = {
      id: "90000000-0000-4000-8000-000000000001",
      code: "TOAN-6",
      name: "Toán 6 nền tảng",
    };
    renderPage();
    expect(await screen.findByRole("heading", { level: 1, name: "Toán 6A" })).toBeInTheDocument();
    expect(screen.getByText("Khóa: TOAN-6 · Toán 6 nền tảng")).toBeInTheDocument();
    expect(
      screen.queryByRole("link", { name: "Khóa: TOAN-6 · Toán 6 nền tảng" }),
    ).not.toBeInTheDocument();
  });

  it("shows the not-found block for an unknown class", async () => {
    server.use(
      http.get(`${API_URL}/classes/:id`, () =>
        HttpResponse.json(fail("NOT_FOUND", "class not found"), { status: 404 }),
      ),
    );
    const user = userEvent.setup();
    renderPage("/classes/00000000-0000-4000-8000-000000000404");

    const alert = await screen.findByRole("alert");
    expect(alert).toHaveTextContent("Không tìm thấy lớp");
    expect(within(alert).queryByRole("button", { name: "Thử lại" })).not.toBeInTheDocument();

    await user.click(within(alert).getByRole("link", { name: "Về danh sách lớp học" }));
    expect(await screen.findByText("class-list-stub")).toBeInTheDocument();
  });

  it("offers a retry that refetches when the class fails to load", async () => {
    let requests = 0;
    server.use(
      http.get(`${API_URL}/classes/:id`, () => {
        requests += 1;
        return HttpResponse.json(fail("INTERNAL_ERROR", "internal server error"), {
          status: 500,
        });
      }),
    );
    const user = userEvent.setup();
    renderPage();

    const alert = await screen.findByRole("alert");
    expect(alert).toHaveTextContent("Không tải được lớp");
    expect(screen.queryByText(/internal server error/i)).not.toBeInTheDocument();

    const before = requests;
    await user.click(within(alert).getByRole("button", { name: "Thử lại" }));
    await waitFor(() => expect(requests).toBeGreaterThan(before));
  });

  it("copies the class code to the clipboard and confirms with a toast", async () => {
    const user = userEvent.setup();
    const writeText = vi.fn().mockResolvedValue(undefined);
    Object.defineProperty(navigator, "clipboard", { value: { writeText }, configurable: true });
    renderPage();
    await screen.findByRole("heading", { level: 1, name: "Toán 6A" });

    await user.click(screen.getByRole("button", { name: "Sao chép" }));

    expect(writeText).toHaveBeenCalledWith("TOAN6A");
    expect(await screen.findByText("Đã sao chép mã lớp")).toBeInTheDocument();
  });

  it("opens on the Thông tin tab with every tab enabled", async () => {
    renderPage();
    await screen.findByRole("heading", { level: 1, name: "Toán 6A" });
    for (const name of [
      "Thông tin",
      "Học viên",
      "Buổi học",
      "Học phí",
      "Chat",
      "Bài tập",
      "Tài liệu",
    ]) {
      expect(screen.getByRole("tab", { name })).toBeEnabled();
    }
    expect(screen.getByRole("tab", { name: "Thông tin" })).toHaveAttribute("aria-selected", "true");
  });

  describe("Thông tin tab", () => {
    it("shows the weekly schedule, the ops card and the shortcut cards", async () => {
      renderPage();
      await screen.findByRole("heading", { level: 1, name: "Toán 6A" });

      expect(screen.getByText("Lịch học hàng tuần")).toBeInTheDocument();
      expect(screen.getByText("Tối Thứ Ba")).toBeInTheDocument();
      expect(screen.getByText("Thông tin vận hành")).toBeInTheDocument();
      expect(screen.getByRole("switch", { name: "Cần tuyển sinh" })).not.toBeChecked();
      expect(screen.getByText("Khối 6")).toBeInTheDocument();

      expect(screen.getByRole("link", { name: "Sổ đầu bài" })).toHaveAttribute(
        "href",
        `/classbook?class_id=${classWithSchedule.id}`,
      );
      expect(screen.getByRole("link", { name: "Học sinh của lớp" })).toHaveAttribute(
        "href",
        `/students?class_id=${classWithSchedule.id}`,
      );
      expect(screen.getByRole("link", { name: "Điểm danh" })).toHaveAttribute("href", "/sessions");
      expect(screen.getByRole("button", { name: "Thiết lập lớp" })).toBeInTheDocument();
      expect(screen.queryByRole("link", { name: "Cấu hình lớp học" })).not.toBeInTheDocument();

      expect(screen.getByText("Lịch sử lớp")).toBeInTheDocument();
      expect(screen.getByText("Chương trình học")).toBeInTheDocument();
      expect(await screen.findByText("Lớp chưa áp dụng chương trình mẫu.")).toBeInTheDocument();
    });

    it("lists the teaching staff and the hoc_vu staff as the class contact", async () => {
      getRosterStore().classStaff.push({
        id: "90000000-0000-4000-8000-000000000002",
        class_id: classWithSchedule.id,
        teacher_id: "73000000-0000-4000-8000-000000000002",
        teacher_name: "Cô Hoa",
        role_key: "hoc_vu",
        role_label: "Học vụ",
        started_at: "2026-01-01T08:00:00Z",
        ended_at: null,
      });
      renderPage();
      const team = await screen.findByRole("region", { name: "Đội ngũ giảng dạy" });
      expect(await within(team).findByText("Cô Lan")).toBeInTheDocument();
      expect(within(team).getByText("Cô Hoa")).toBeInTheDocument();
      expect(within(team).getByRole("button", { name: "Mời GV" })).toBeEnabled();

      const contact = screen.getByRole("region", { name: "Nhân viên phụ trách" });
      expect(within(contact).getByText("Cô Hoa")).toBeInTheDocument();
      expect(within(contact).queryByText("Cô Lan")).not.toBeInTheDocument();
    });

    it("toggling Cần tuyển sinh sends only the changed catalog field", async () => {
      const user = userEvent.setup();
      let body: Record<string, unknown> | undefined;
      server.use(
        http.put(`${API_URL}/classes/:id`, async ({ request }) => {
          body = (await request.json()) as Record<string, unknown>;
          return HttpResponse.json(ok({ ...classWithSchedule, recruiting: true }));
        }),
      );
      renderPage();
      const toggle = await screen.findByRole("switch", { name: "Cần tuyển sinh" });

      await user.click(toggle);

      await waitFor(() => {
        expect(body).toEqual({
          name: "Toán 6A",
          start_date: "2026-01-05",
          end_date: "",
          default_unit_price: 150000,
          recruiting: true,
        });
      });
      expect(await screen.findByText("Đã lưu thay đổi")).toBeInTheDocument();
    });

    it("saves an edited note and tags through the same partial update", async () => {
      const user = userEvent.setup();
      let body: Record<string, unknown> | undefined;
      server.use(
        http.put(`${API_URL}/classes/:id`, async ({ request }) => {
          body = (await request.json()) as Record<string, unknown>;
          return HttpResponse.json(
            ok({ ...classWithSchedule, note: "Phòng 201", tags: ["Toán", "Khối 6", "Nâng cao"] }),
          );
        }),
      );
      renderPage();
      await screen.findByText("Thông tin vận hành");

      await user.click(screen.getByRole("button", { name: "Sửa thông tin vận hành" }));
      await user.type(screen.getByLabelText("Ghi chú"), "Phòng 201");
      await user.type(screen.getByLabelText("Thêm thẻ"), "Nâng cao{enter}");
      await user.click(screen.getByRole("button", { name: "Lưu thay đổi" }));

      await waitFor(() => {
        expect(body).toMatchObject({ note: "Phòng 201", tags: ["Toán", "Khối 6", "Nâng cao"] });
      });
      expect(body).not.toHaveProperty("recruiting");
    });

    it("hides the ops controls from a member who cannot write the class", async () => {
      server.use(memberCenterHandler);
      renderPage();
      await screen.findByText("Thông tin vận hành");
      await screen.findByText("Lịch học hàng tuần");
      expect(screen.queryByRole("switch", { name: "Cần tuyển sinh" })).not.toBeInTheDocument();
      expect(
        screen.queryByRole("button", { name: "Sửa thông tin vận hành" }),
      ).not.toBeInTheDocument();
    });
  });

  describe("Học viên tab", () => {
    it("lists the active enrollments with the contact and start date", async () => {
      renderPage(`/classes/${classWithSchedule.id}?tab=students`);
      const table = await screen.findByRole("table");
      expect(screen.getByRole("tab", { name: "Học viên" })).toHaveAttribute(
        "aria-selected",
        "true",
      );
      expect(screen.getByText("Học viên (1)")).toBeInTheDocument();
      expect(within(table).getByText("Nguyễn Văn An")).toBeInTheDocument();
      expect(within(table).getByText("05/01/2026")).toBeInTheDocument();
      expect(screen.getByRole("link", { name: "Thêm học viên" })).toHaveAttribute(
        "href",
        `/students?class_id=${classWithSchedule.id}`,
      );
    });

    it("hides Thêm học viên from a member who is not the owner", async () => {
      server.use(memberCenterHandler);
      renderPage(`/classes/${classWithSchedule.id}?tab=students`);
      await screen.findByRole("table");
      expect(screen.queryByRole("link", { name: "Thêm học viên" })).not.toBeInTheDocument();
    });

    describe("paging", () => {
      /** 45 active enrollments served page by page; the students join answers only the asked ids. */
      function servePagedRoster() {
        const enrollmentRequests: URLSearchParams[] = [];
        const studentRequests: URLSearchParams[] = [];
        const enrollments: Enrollment[] = Array.from({ length: 45 }, (_, index) => {
          const n = String(index + 1).padStart(2, "0");
          return {
            ...enrollmentActive,
            id: `80000000-0000-4000-8000-0000000001${n}`,
            student_id: `50000000-0000-4000-8000-0000000001${n}`,
            student_name: `Học viên ${index + 1}`,
          };
        });
        server.use(
          http.get(`${API_URL}/enrollments`, ({ request }) => {
            const params = new URL(request.url).searchParams;
            enrollmentRequests.push(params);
            const page = Number(params.get("page") ?? "1");
            const perPage = Number(params.get("per_page") ?? "20");
            const items = enrollments.slice((page - 1) * perPage, page * perPage);
            return HttpResponse.json(ok(items, listMeta(enrollments.length, page, perPage)));
          }),
          http.get(`${API_URL}/students`, ({ request }) => {
            const params = new URL(request.url).searchParams;
            studentRequests.push(params);
            const ids = params.get("ids")?.split(",") ?? [];
            const items: Student[] = ids.map((id, index) => ({
              ...studentSiblingOne,
              id,
              contact_name: `Phụ huynh ${id.slice(-2)}`,
              full_name: `Học viên ${index}`,
            }));
            return HttpResponse.json(ok(items, listMeta(items.length)));
          }),
        );
        return { enrollmentRequests, studentRequests };
      }

      it("pages the roster, keeps the total in the heading and joins only the visible students", async () => {
        const { enrollmentRequests, studentRequests } = servePagedRoster();
        renderPage(`/classes/${classWithSchedule.id}?tab=students`);
        const table = await screen.findByRole("table");

        expect(enrollmentRequests.at(-1)!.get("page")).toBe("1");
        expect(enrollmentRequests.at(-1)!.get("per_page")).toBe("20");
        expect(screen.getByText("Học viên (45)")).toBeInTheDocument();
        expect(within(table).getAllByRole("row").slice(1)).toHaveLength(20);
        expect(screen.getByText("Hiển thị 1–20 / 45")).toBeInTheDocument();
        // The truncation notice is gone: the pager reaches every student.
        expect(screen.queryByRole("note")).not.toBeInTheDocument();

        await waitFor(() => expect(studentRequests.length).toBeGreaterThan(0));
        const ids = studentRequests.at(-1)!.get("ids")!.split(",");
        expect(ids).toHaveLength(20);
        expect(ids[0]).toBe("50000000-0000-4000-8000-000000000101");
        expect(ids[19]).toBe("50000000-0000-4000-8000-000000000120");
        expect(studentRequests.at(-1)!.has("class_id")).toBe(false);
        expect(await within(table).findByText("Phụ huynh 01")).toBeInTheDocument();
      });

      it("moves to the next page and asks for that page's students", async () => {
        const user = userEvent.setup();
        const { enrollmentRequests, studentRequests } = servePagedRoster();
        const { router } = renderPage(`/classes/${classWithSchedule.id}?tab=students`);
        await screen.findByText("Học viên 1");

        await user.click(screen.getByRole("button", { name: "Trang 3" }));

        expect(await screen.findByText("Học viên 41")).toBeInTheDocument();
        expect(enrollmentRequests.at(-1)!.get("page")).toBe("3");
        expect(router.state.location.search).toContain("page=3");
        await waitFor(() => expect(studentRequests.at(-1)!.get("ids")!.split(",")).toHaveLength(5));
        expect(studentRequests.at(-1)!.get("ids")!.split(",")[0]).toBe(
          "50000000-0000-4000-8000-000000000141",
        );
      });

      it("asks for 50 rows from the size select", async () => {
        const user = userEvent.setup();
        const { enrollmentRequests } = servePagedRoster();
        renderPage(`/classes/${classWithSchedule.id}?tab=students&page=2`);
        await screen.findByText("Học viên 21");

        await pickOption(user, screen, /Số dòng/, "50");

        await waitFor(() => expect(enrollmentRequests.at(-1)!.get("per_page")).toBe("50"));
        expect(enrollmentRequests.at(-1)!.get("page")).toBe("1");
        expect(await screen.findByText("Học viên 45")).toBeInTheDocument();
      });

      it("skips the students join for a member without students.list", async () => {
        server.use(memberCenterHandler);
        const { studentRequests } = servePagedRoster();
        renderPage(`/classes/${classWithSchedule.id}?tab=students`);
        await screen.findByText("Học viên 1");
        expect(studentRequests).toHaveLength(0);
      });
    });

    it("shows the recruiting hint when the class has no student", async () => {
      getRosterStore().enrollments.length = 0;
      renderPage(`/classes/${classWithSchedule.id}?tab=students`);
      expect(
        await screen.findByText(
          "Lớp chưa có học viên. Bật “Cần tuyển sinh” để đưa lớp vào danh sách tuyển sinh.",
        ),
      ).toBeInTheDocument();
    });
  });

  describe("Buổi học tab", () => {
    it("queries the class window from start_date to end_date and labels the source", async () => {
      // A fixed end_date passes through verbatim; only an open-ended class reads today.
      const seen: URLSearchParams[] = [];
      server.use(
        http.get(`${API_URL}/classes/:classId/sessions`, ({ request }) => {
          seen.push(new URL(request.url).searchParams);
          return HttpResponse.json(ok(getRosterStore().sessions));
        }),
        http.get(`${API_URL}/classes/:id`, () =>
          HttpResponse.json(ok({ ...classWithSchedule, end_date: "2026-12-20" })),
        ),
      );
      renderPage(`/classes/${classWithSchedule.id}?tab=sessions`);
      const table = await screen.findByRole("table");

      expect(seen).toHaveLength(1);
      expect(seen[0]!.get("from")).toBe("2026-01-05");
      expect(seen[0]!.get("to")).toBe("2026-12-20");
      // Browsing must never materialise sessions.
      expect(seen[0]!.get("readonly")).toBe("true");

      const rows = within(table).getAllByRole("row").slice(1);
      expect(rows).toHaveLength(5);
      // The fixture sessions all start 18:00 on the weekly slot's weekday
      // only when the date falls on a Tuesday; the rest were added by hand.
      const sources = rows.map((row) => within(row).getAllByRole("cell").at(-1)!.textContent);
      const sessions = getRosterStore().sessions;
      sessions.forEach((session, index) => {
        const weekday = new Date(`${session.session_date}T00:00:00Z`).getUTCDay();
        expect(sources[index]).toBe(weekday === 2 ? "Lịch tuần" : "Thêm tay");
      });
      expect(screen.getByRole("link", { name: "Điểm danh" })).toHaveAttribute(
        "href",
        `/sessions?class_id=${classWithSchedule.id}`,
      );
      expect(
        screen
          .getAllByRole("link")
          .filter(
            (link) => link.getAttribute("href") === `/classbook?class_id=${classWithSchedule.id}`,
          ),
      ).toHaveLength(1);
    });

    it("caps an open-ended class at 90 days ahead and shows the empty copy", async () => {
      const seen: URLSearchParams[] = [];
      server.use(
        http.get(`${API_URL}/classes/:classId/sessions`, ({ request }) => {
          seen.push(new URL(request.url).searchParams);
          return HttpResponse.json(ok([]));
        }),
      );
      renderPage(`/classes/${classWithSchedule.id}?tab=sessions`);
      expect(
        await screen.findByText(
          "Chưa có buổi học. Áp dụng chương trình mẫu để sinh danh sách buổi theo lịch hàng tuần.",
        ),
      ).toBeInTheDocument();
      expect(seen[0]!.get("from")).toBe("2026-01-05");
      expect(seen[0]!.get("to")).toBe(addDaysIso(localTodayIso(), 90));
      expect(seen[0]!.get("readonly")).toBe("true");
    });

    it("spans a class longer than the generation cap in one read-only request", async () => {
      const seen: URLSearchParams[] = [];
      server.use(
        http.get(`${API_URL}/classes/:classId/sessions`, ({ request }) => {
          seen.push(new URL(request.url).searchParams);
          return HttpResponse.json(ok([]));
        }),
        http.get(`${API_URL}/classes/:id`, () =>
          HttpResponse.json(ok({ ...classWithSchedule, end_date: "2028-06-30" })),
        ),
      );
      renderPage(`/classes/${classWithSchedule.id}?tab=sessions`);
      await screen.findByText(
        "Chưa có buổi học. Áp dụng chương trình mẫu để sinh danh sách buổi theo lịch hàng tuần.",
      );
      expect(seen).toHaveLength(1);
      expect(seen[0]!.get("to")).toBe("2028-06-30");
      expect(seen[0]!.get("readonly")).toBe("true");
    });
  });

  describe("Buổi học tab of a cycle class", () => {
    it("places each date in its cycle and cancels a coming date with no session yet", async () => {
      const user = userEvent.setup();
      makeCycleClass();
      const today = localTodayIso();
      const placed = buildCycleSessions(addDaysIso(today, 40), 10, {
        firstCycleNo: 1,
        perCycle: 8,
      });
      // The second date is cancelled: the cycle skips it and ends one date later.
      const cancelled = placed[1]!;
      placed[1] = { ...cancelled, status: "cancelled", position: 0, cancel_reason: "Nghỉ lễ" };
      for (const [index, entry] of placed.slice(2).entries()) {
        placed[index + 2] = {
          ...entry,
          cycle_no: index + 2 <= 8 ? 1 : 2,
          position: index + 2 <= 8 ? index + 2 : index + 2 - 8,
        };
      }
      seedCycles({ sessions: placed });
      renderPage(`/classes/${classWithSchedule.id}?tab=sessions`);

      const table = await screen.findByRole("table");
      expect(within(table).getByRole("columnheader", { name: "Đợt" })).toBeInTheDocument();
      expect(await within(table).findByText("Đợt 1 · buổi 1/8")).toBeInTheDocument();
      expect(within(table).getByText("không tính vào Đợt 1")).toBeInTheDocument();
      expect(within(table).getAllByText(/^Đợt 1 dự kiến kết thúc /)).toHaveLength(1);

      const cancelButtons = within(table).getAllByRole("button", { name: /^Huỷ buổi / });
      // Every projected date can be cancelled but the one already cancelled.
      expect(cancelButtons).toHaveLength(placed.length - 1);
      await user.click(cancelButtons[0]!);
      const dialog = await screen.findByRole("dialog", { name: "Huỷ buổi học" });
      expect(
        within(dialog).getByText(/Buổi huỷ không tính vào đợt; đợt lùi thêm một buổi/),
      ).toBeInTheDocument();
      await user.type(within(dialog).getByLabelText("Lý do huỷ"), "Giáo viên ốm");
      await user.click(within(dialog).getByRole("button", { name: "Xác nhận huỷ" }));

      await waitFor(() =>
        expect(
          getRosterStore().sessions.find((session) => session.session_date === placed[0]!.date),
        ).toMatchObject({ status: "cancelled", cancel_reason: "Giáo viên ốm" }),
      );
    });

    it("lets a member who cannot write the class read the cycle column only", async () => {
      server.use(memberCenterHandler);
      makeCycleClass();
      seedCycles({
        sessions: buildCycleSessions(addDaysIso(localTodayIso(), 40), 4, {
          firstCycleNo: 1,
          perCycle: 8,
        }),
      });
      renderPage(`/classes/${classWithSchedule.id}?tab=sessions`);
      const table = await screen.findByRole("table");
      expect(await within(table).findByText("Đợt 1 · buổi 1/8")).toBeInTheDocument();
      expect(within(table).queryByRole("button", { name: /^Huỷ buổi / })).not.toBeInTheDocument();
    });
  });

  describe("Học phí tab", () => {
    const priceLabel = "Học phí mỗi buổi (₫)";

    /** A member who may edit classes, teaching this one as its giao_vien. */
    const classEditorCenterHandler = http.get(`${API_URL}/centers/me`, () =>
      HttpResponse.json(
        ok({ center_name: "Trung Tâm Bình Minh", permissions: ["classes.read", "classes.edit"] }),
      ),
    );

    it("lets the owner switch the class to cycles and keeps the class in step", async () => {
      const user = userEvent.setup();
      renderPage(`/classes/${classWithSchedule.id}?tab=tuition`);
      const card = await screen.findByRole("region", { name: "Học phí của lớp" });
      expect(screen.getByRole("tab", { name: "Học phí" })).toHaveAttribute("aria-selected", "true");
      expect(
        within(card).getByText(/Quy trình giữ như hiện tại: Chốt sổ, Gửi thông báo, Thu tiền/),
      ).toBeInTheDocument();

      await user.click(within(card).getByRole("radio", { name: /Theo đợt · thu trước/ }));
      await user.type(within(card).getByLabelText("Số buổi mỗi đợt"), "12");
      expect(await within(card).findByText(/Đợt 1 gồm 12 buổi/)).toBeInTheDocument();
      await user.click(within(card).getByRole("button", { name: "Lưu cấu hình" }));

      expect(
        await screen.findByText("Đã lưu. Toán 6A thu theo đợt 12 buổi. Bước tiếp: mở Đợt 1."),
      ).toBeInTheDocument();
      expect(getRosterStore().classes[0]!.tuition).toEqual({
        model: "cycle",
        session_count: 12,
        due_days: 7,
        remind_at: 3,
      });
      await waitFor(() =>
        expect(within(card).getByRole("radio", { name: /Theo đợt · thu trước/ })).toBeChecked(),
      );
      // The toast's next step opens the first cycle of the class just saved.
      const toast = screen.getByText(/Bước tiếp: mở Đợt 1\./).closest("[data-sonner-toast]");
      await user.click(within(toast as HTMLElement).getByRole("button", { name: "Mở Đợt 1" }));
      expect(
        await screen.findByRole("dialog", { name: `Mở Đợt 1 · ${classWithSchedule.name}` }),
      ).toBeInTheDocument();
    });

    it("lets a class editor change the per-session price through the class update", async () => {
      const user = userEvent.setup();
      getRosterStore().classes[0]!.my_staff_roles = ["giao_vien"];
      server.use(classEditorCenterHandler);
      renderPage(`/classes/${classWithSchedule.id}?tab=tuition`);
      const card = await screen.findByRole("region", { name: "Học phí của lớp" });
      await within(card).findByText(
        "Bạn sửa được học phí mỗi buổi. Đổi cách thu cần vai Chủ trung tâm.",
      );
      expect(within(card).getByRole("radio", { name: /Theo đợt · thu trước/ })).toBeDisabled();

      const price = within(card).getByLabelText(priceLabel);
      await user.clear(price);
      await user.type(price, "180000");
      await user.click(within(card).getByRole("button", { name: "Lưu cấu hình" }));

      await waitFor(() => expect(getRosterStore().classes[0]!.default_unit_price).toBe(180000));
      const saved = getRosterStore().classes[0]!;
      expect(saved.name).toBe(classWithSchedule.name);
      expect(saved.tuition.model).toBe("per_session");
      expect(
        await screen.findByText("Đã lưu. Toán 6A thu theo buổi, chốt sổ cuối tháng."),
      ).toBeInTheDocument();
    });

    it("follows a cycle class's cycles and students for the owner", async () => {
      const user = userEvent.setup();
      makeCycleClass();
      seedCycles({
        step: 3,
        cycles: [buildCycleSummary()],
        invoices: [
          buildCycleInvoice({
            enrollment_id: enrollmentActive.id,
            student_id: studentSiblingOne.id,
            student_name: studentSiblingOne.full_name,
          }),
        ],
      });
      renderPage(`/classes/${classWithSchedule.id}?tab=tuition`);

      const cycles = await screen.findByRole("region", { name: "Đợt học phí" });
      expect(within(cycles).getByRole("heading", { name: "Đợt 1" })).toBeInTheDocument();
      const roster = await screen.findByRole("region", { name: "Học sinh của lớp · 1" });
      expect(within(roster).getByText(studentSiblingOne.full_name)).toBeInTheDocument();
      expect(
        await within(roster).findByText(new RegExp(contactTwoChildren.full_name)),
      ).toBeInTheDocument();
      expect(
        await within(roster).findByRole("link", {
          name: `Mở hoá đơn của ${studentSiblingOne.full_name}`,
        }),
      ).toHaveAttribute("href", "/invoices/invoice-1");

      await user.click(within(roster).getByRole("button", { name: "+ Thêm học sinh" }));
      expect(
        await screen.findByRole("dialog", { name: `Ghi danh vào ${classWithSchedule.name}` }),
      ).toBeInTheDocument();
    });

    it("shows a billing reader a cycle class's cycles without owner actions", async () => {
      makeCycleClass();
      seedCycles({ step: 3, cycles: [buildCycleSummary()] });
      server.use(
        http.get(`${API_URL}/centers/me`, () =>
          HttpResponse.json(
            ok({
              center_name: "Trung Tâm Bình Minh",
              permissions: ["classes.read", "billing.view_all"],
            }),
          ),
        ),
      );
      renderPage(`/classes/${classWithSchedule.id}?tab=tuition`);

      const cycles = await screen.findByRole("region", { name: "Đợt học phí" });
      expect(within(cycles).getByRole("heading", { name: "Đợt 1" })).toBeInTheDocument();
      expect(screen.getByText(/Đang xem với vai Kế toán/)).toBeInTheDocument();
      expect(screen.queryByRole("button", { name: "+ Thêm học sinh" })).not.toBeInTheDocument();
      expect(screen.queryByRole("button", { name: /Xoá đợt|Tạo Đợt/ })).not.toBeInTheDocument();
    });

    it("hides a cycle class's cycles and amounts from a member without billing access", async () => {
      makeCycleClass();
      server.use(memberCenterHandler);
      renderPage(`/classes/${classWithSchedule.id}?tab=tuition`);
      const card = await screen.findByRole("region", { name: "Học phí của lớp" });
      expect(
        await within(card).findByText(/Số tiền, các đợt và hoá đơn chỉ Chủ trung tâm/),
      ).toBeInTheDocument();
      expect(within(card).queryByLabelText(priceLabel)).not.toBeInTheDocument();
      expect(screen.queryByRole("region", { name: "Đợt học phí" })).not.toBeInTheDocument();
      expect(screen.queryByRole("region", { name: /Học sinh của lớp/ })).not.toBeInTheDocument();
    });

    it("shows the setting read-only to a member who cannot edit the class", async () => {
      server.use(memberCenterHandler);
      renderPage(`/classes/${classWithSchedule.id}?tab=tuition`);
      const card = await screen.findByRole("region", { name: "Học phí của lớp" });
      await within(card).findByText(/Sửa cấu hình học phí cần vai Chủ trung tâm/);
      expect(within(card).getByLabelText(priceLabel)).toBeDisabled();
      expect(within(card).queryByRole("button", { name: "Lưu cấu hình" })).not.toBeInTheDocument();
    });
  });
});

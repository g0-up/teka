import { act, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { delay, http, HttpResponse } from "msw";
import { afterEach, describe, expect, it } from "vitest";

import { useAuthStore } from "@/features/auth";
import {
  resetTeachingApiStore,
  seedPlan,
  teachingHandlers,
} from "@/features/teaching/__tests__/teaching-handlers";
import { API_URL, fail, ok } from "@/test/msw/handlers";
import { server } from "@/test/msw/server";
import { renderWithProviders, signInAs, testPrimaryTeacher } from "@/test/utils";

import { DashboardLayout } from "../dashboard-layout";

function renderLayout(route = "/") {
  signInAs(testPrimaryTeacher);
  // "*" mounts the layout at every location so NavLink active state follows `route`.
  return renderWithProviders(<DashboardLayout />, { route, path: "*" });
}

/** The bottom tab bar is the nav that owns the "Thêm" tab. */
async function findBottomNav() {
  const moreTab = await screen.findByRole("button", { name: "Thêm" });
  const nav = moreTab.closest("nav");
  expect(nav).not.toBeNull();
  return { moreTab, nav: nav! };
}

/**
 * The role line under the sidebar's center card. The account trigger repeats
 * the role, so the card is found through the center name, which only it shows.
 * The role appearing at all proves `/centers/me` resolved.
 */
async function findCenterCardRole(role: string) {
  const name = await screen.findByText("Trung Tâm Bình Minh");
  return within(name.parentElement!).findByText(role);
}

afterEach(() => {
  useAuthStore.getState().clearSession();
  localStorage.clear();
});

/** A member-shaped `/centers/me` holding exactly `permissions`. */
function asMember(permissions: string[]) {
  server.use(
    http.get(`${API_URL}/centers/me`, () =>
      HttpResponse.json(ok({ center_name: "Trung Tâm Bình Minh", permissions })),
    ),
  );
}

/** The lg sidebar's nav, the first "Main" landmark in the document. */
function sidebar() {
  return screen.getAllByRole("navigation", { name: "Main" })[0]!;
}

type Menu = [header: string | null, labels: (string | null)[]][];

/** Each group's header (null for the leading ungrouped one) with its entry labels, in order. */
function readMenu(root: HTMLElement): Menu {
  const labels = (section: Element) =>
    [...section.querySelectorAll("a, [aria-disabled]")].map((entry) => entry.textContent);
  const groups: Menu = within(root)
    .getAllByRole("group")
    .map((group) => [group.getAttribute("aria-label"), labels(group)]);
  const grouped = new Set(groups.flatMap(([, entries]) => entries));
  return [[null, labels(root).filter((label) => !grouped.has(label))], ...groups];
}

const OWNER_MENU: Menu = [
  [null, ["Tổng quan", "Công việc"]],
  ["Dạy học", ["Điểm danh", "Sổ lớp", "Duyệt giáo án"]],
  ["Đào tạo", ["Học sinh", "Phụ huynh", "Lớp học", "Lời mời nhận lớp"]],
  ["Tài chính", ["Chốt sổ", "Gửi thông báo", "Thu tiền", "Danh mục thu", "Cấu hình học phí"]],
  [
    "Học liệu",
    ["Lộ trình học", "Khóa học", "Chương trình mẫu", "Ngân hàng nội dung", "Ngân hàng bài tập"],
  ],
  ["Quản trị", ["Nhân sự", "Phân quyền", "Nhật ký hoạt động"]],
];

/** What a teacher account holds before the owner grants or narrows anything. */
const DEFAULT_MEMBER_KEYS = [
  "tasks.list",
  "sessions.list",
  "teaching.read",
  "students.list",
  "classes.list",
  "billing.read",
  "paths.read",
  "courses.read",
  "library.read",
];

const DEFAULT_MEMBER_MENU: Menu = [
  [null, ["Tổng quan", "Công việc"]],
  ["Dạy học", ["Điểm danh", "Sổ lớp"]],
  ["Đào tạo", ["Học sinh", "Lớp học", "Lời mời nhận lớp"]],
  ["Tài chính", ["Chốt sổ", "Thu tiền"]],
  OWNER_MENU[4]!,
];

describe("menu per viewer", () => {
  it("gives the owner every entry, grouped and in order", async () => {
    renderLayout();
    await within(sidebar()).findByRole("link", { name: "Nhân sự" });

    expect(readMenu(sidebar())).toEqual(OWNER_MENU);
  });

  it("keeps the owner's entries and the review queue from a default member", async () => {
    asMember(DEFAULT_MEMBER_KEYS);
    renderLayout();
    await within(sidebar()).findByRole("link", { name: "Lớp học" });

    expect(readMenu(sidebar())).toEqual(DEFAULT_MEMBER_MENU);
  });

  it("adds Gửi thông báo and Phụ huynh for a member granted reports.send", async () => {
    // The API expands the grant to the reads the send flow needs.
    asMember([
      ...DEFAULT_MEMBER_KEYS,
      "reports.send",
      "contacts.view_all",
      "billing.view_all",
      "statements.view_all",
      "notifications.view_all",
    ]);
    renderLayout();
    await within(sidebar()).findByRole("link", { name: "Phụ huynh" });

    const menu = readMenu(sidebar());
    expect(menu[2]).toEqual(["Đào tạo", ["Học sinh", "Phụ huynh", "Lớp học", "Lời mời nhận lớp"]]);
    expect(menu[3]).toEqual(["Tài chính", ["Chốt sổ", "Gửi thông báo", "Thu tiền"]]);
    expect(menu.map(([header]) => header)).toEqual(DEFAULT_MEMBER_MENU.map(([header]) => header));
  });

  it("shows no gated entry before the viewer's permissions resolve", () => {
    server.use(http.get(`${API_URL}/centers/me`, () => delay("infinite")));
    renderLayout();

    expect(readMenu(sidebar())).toEqual([
      [null, ["Tổng quan"]],
      ["Đào tạo", ["Lời mời nhận lớp"]],
    ]);
  });

  it("lists every entry without a bottom tab under its group in the Thêm sheet", async () => {
    const user = userEvent.setup();
    renderLayout();
    await within(sidebar()).findByRole("link", { name: "Nhân sự" });
    const { moreTab } = await findBottomNav();

    await user.click(moreTab);
    const sheet = await screen.findByRole("dialog");
    const primary = ["Tổng quan", "Điểm danh", "Thu tiền"];
    expect(readMenu(sheet)).toEqual(
      OWNER_MENU.map(([header, labels]) => [
        header,
        labels.filter((label) => !primary.includes(label ?? "")),
      ]),
    );
    for (const header of ["Dạy học", "Đào tạo", "Tài chính", "Học liệu", "Quản trị"]) {
      expect(within(sheet).getByText(header)).toBeInTheDocument();
    }
  });
});

describe("active entry", () => {
  it.each([
    ["/contacts", "Phụ huynh"],
    ["/contacts/c1", "Phụ huynh"],
    ["/library", "Chương trình mẫu"],
    ["/library/materials", "Ngân hàng nội dung"],
    ["/library/exercises", "Ngân hàng bài tập"],
    ["/library/templates/new", "Chương trình mẫu"],
    ["/library/templates/t1", "Chương trình mẫu"],
    ["/library/templates/t1/lessons/l1", "Chương trình mẫu"],
    ["/billing-catalog", "Danh mục thu"],
    ["/billing-settings", "Cấu hình học phí"],
    ["/center", "Nhân sự"],
    ["/center/permissions", "Phân quyền"],
  ])("lights exactly one entry on %s: %s", async (route, label) => {
    renderLayout(route);
    await within(sidebar()).findByRole("link", { name: label });

    const lit = within(sidebar())
      .getAllByRole("link")
      .filter((link) => link.getAttribute("aria-current") === "page")
      .map((link) => link.textContent);
    expect(lit).toEqual([label]);
  });

  it("lights only Chốt sổ on the current period's page", async () => {
    const { router } = renderLayout();
    const link = await within(sidebar()).findByRole("link", { name: "Chốt sổ" });
    await act(async () => {
      await router.navigate(link.getAttribute("href") ?? "");
    });

    expect(within(sidebar()).getByRole("link", { name: "Chốt sổ" })).toHaveAttribute(
      "aria-current",
      "page",
    );
    for (const name of ["Danh mục thu", "Cấu hình học phí"]) {
      expect(within(sidebar()).getByRole("link", { name })).not.toHaveAttribute("aria-current");
    }
  });
});

describe("Thêm tab state", () => {
  it("is lit on a period's page while the period is still unknown", async () => {
    server.use(
      http.post(`${API_URL}/billing-periods`, () =>
        HttpResponse.json(fail("INTERNAL_ERROR", "boom"), { status: 500 }),
      ),
    );
    renderLayout("/billing/p1");
    const { moreTab } = await findBottomNav();
    expect(moreTab).toHaveClass("text-mint-600");
  });

  it.each([
    "/notifications/p1",
    "/students/import",
    "/tasks",
    "/library/exercises",
    "/billing-catalog",
    "/billing-settings",
    "/audit",
  ])("is lit on %s", async (route) => {
    renderLayout(route);
    const { moreTab } = await findBottomNav();
    expect(moreTab).toHaveClass("text-mint-600");
  });

  it.each(["/contacts/c1", "/center"])(
    "is lit on %s for a member who does not see its entry",
    async (route) => {
      asMember(DEFAULT_MEMBER_KEYS);
      renderLayout(route);
      await findCenterCardRole("Giáo viên");
      const { moreTab } = await findBottomNav();
      expect(moreTab).toHaveClass("text-mint-600");
    },
  );

  it.each(["/", "/sessions", "/collections", "/profile", "/invoices/i1"])(
    "is not lit on %s",
    async (route) => {
      renderLayout(route);
      await findCenterCardRole("Chủ trung tâm");
      const { moreTab } = await findBottomNav();
      expect(moreTab).not.toHaveClass("text-mint-600");
    },
  );
});

describe("Học sinh nav entry", () => {
  it("links to /students from the sidebar and the icon rail", async () => {
    renderLayout();

    // Sidebar (text label) + rail (aria-label); the bottom bar holds it only
    // inside the closed "Thêm" sheet, so exactly two links exist up front.
    const links = await screen.findAllByRole("link", { name: "Học sinh" });
    expect(links).toHaveLength(2);
    for (const link of links) {
      expect(link).toHaveAttribute("href", "/students");
    }
  });

  it("shows the entry to a member holding students.list", async () => {
    asMember(["students.list"]);
    renderLayout();
    const sidebarNav = screen.getAllByRole("navigation", { name: "Main" })[0]!;

    expect(await within(sidebarNav).findByRole("link", { name: "Học sinh" })).toHaveAttribute(
      "href",
      "/students",
    );
  });

  it("hides the entry from a member without students.list", async () => {
    asMember(["sessions.list"]);
    renderLayout();
    const sidebarNav = screen.getAllByRole("navigation", { name: "Main" })[0]!;

    await within(sidebarNav).findByRole("link", { name: "Điểm danh" });
    expect(within(sidebarNav).queryByRole("link", { name: "Học sinh" })).not.toBeInTheDocument();
  });

  it("drops the header of a group whose every entry is filtered away", async () => {
    // Every Học liệu, Tài chính and Quản trị entry is gated on a key this member lacks.
    asMember(["sessions.list"]);
    renderLayout();
    const sidebarNav = screen.getAllByRole("navigation", { name: "Main" })[0]!;

    await within(sidebarNav).findByRole("link", { name: "Điểm danh" });
    expect(within(sidebarNav).getByRole("group", { name: "Dạy học" })).toBeInTheDocument();
    // Lời mời nhận lớp is ungated, so Đào tạo stays.
    expect(within(sidebarNav).getByRole("group", { name: "Đào tạo" })).toBeInTheDocument();
    expect(within(sidebarNav).queryByRole("group", { name: "Học liệu" })).not.toBeInTheDocument();
    expect(within(sidebarNav).queryByRole("group", { name: "Tài chính" })).not.toBeInTheDocument();
    expect(within(sidebarNav).queryByRole("group", { name: "Quản trị" })).not.toBeInTheDocument();
  });
});

describe("center card", () => {
  it("shows the center card with name, prefix-stripped initial, and owner role", async () => {
    renderLayout();
    // Default /centers/me handler is owner-shaped for Trung Tâm Bình Minh.
    expect(await findCenterCardRole("Chủ trung tâm")).toBeInTheDocument();
    // The disc drops the generic "Trung Tâm" prefix: Bình Minh → B.
    expect(screen.getByText("B")).toBeInTheDocument();
  });
});

describe("bottom tab bar", () => {
  it("keeps three primary tabs plus a Thêm tab", async () => {
    renderLayout();
    const { nav } = await findBottomNav();

    await within(nav).findByRole("link", { name: "Thu tiền" });

    const tabLabels = within(nav)
      .getAllByRole("link")
      .map((link) => link.textContent);
    expect(tabLabels).toEqual(["Tổng quan", "Điểm danh", "Thu tiền"]);
    expect(within(nav).queryByText("Chốt sổ")).not.toBeInTheDocument();
    expect(within(nav).queryByText("Gửi thông báo")).not.toBeInTheDocument();
    // Reachable through the Thêm sheet, never a primary tab.
    expect(within(nav).queryByText("Học sinh")).not.toBeInTheDocument();
  });

  it("opens the Thêm sheet listing the overflow entries and navigates from it", async () => {
    const user = userEvent.setup();
    const { router } = renderLayout();
    const { moreTab } = await findBottomNav();

    await user.click(moreTab);
    const sheet = await screen.findByRole("dialog");

    const billing = await within(sheet).findByRole("link", { name: "Chốt sổ" });
    expect(billing.getAttribute("href")).toMatch(/^\/billing\//);
    expect(within(sheet).getByRole("link", { name: "Gửi thông báo" })).toHaveAttribute(
      "href",
      "/reports",
    );
    const students = await within(sheet).findByRole("link", { name: "Học sinh" });
    expect(students).toHaveAttribute("href", "/students");
    expect(within(sheet).getByRole("link", { name: "Nhân sự" })).toHaveAttribute("href", "/center");

    await user.click(students);
    await waitFor(() => expect(router.state.location.pathname).toBe("/students"));
    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
  });

  it("keeps Học sinh active on /students/import, which has no entry of its own", async () => {
    renderLayout("/students/import");
    const sidebarNav = screen.getAllByRole("navigation", { name: "Main" })[0]!;

    const studentsLink = await within(sidebarNav).findByRole("link", { name: "Học sinh" });
    expect(studentsLink).toHaveAttribute("aria-current", "page");
  });

  it("keeps the parent entry active on a student detail route", async () => {
    renderLayout("/students/42");
    const sidebarNav = screen.getAllByRole("navigation", { name: "Main" })[0]!;

    const studentsLink = await within(sidebarNav).findByRole("link", { name: "Học sinh" });
    // A genuine child (/students/:id) still highlights its parent nav entry.
    expect(studentsLink).toHaveAttribute("aria-current", "page");
  });

  it("marks Thêm active while on an overflow route", async () => {
    renderLayout("/contacts");
    const { moreTab } = await findBottomNav();
    expect(moreTab).toHaveClass("text-mint-600");
  });

  it("does not mark Thêm active on a primary route", async () => {
    renderLayout("/");
    const { moreTab } = await findBottomNav();
    expect(moreTab).not.toHaveClass("text-mint-600");
  });

  it("lists the teaching v2 entries inside the Thêm sheet", async () => {
    const user = userEvent.setup();
    renderLayout();
    const { moreTab } = await findBottomNav();

    await user.click(moreTab);
    const sheet = await screen.findByRole("dialog");

    expect(within(sheet).getByRole("link", { name: "Sổ lớp" })).toHaveAttribute(
      "href",
      "/classbook",
    );
    expect(await within(sheet).findByRole("link", { name: "Duyệt giáo án" })).toHaveAttribute(
      "href",
      "/lesson-plans",
    );
    // The owner-only roster entry lives here too, never on the primary tabs.
    expect(await within(sheet).findByRole("link", { name: "Học sinh" })).toHaveAttribute(
      "href",
      "/students",
    );
  });

  it("marks Thêm active on /students now that the entry moved to the sheet", async () => {
    renderLayout("/students");
    const { moreTab } = await findBottomNav();
    expect(moreTab).toHaveClass("text-mint-600");
  });

  it("renders only Chốt sổ disabled while no period resolves", async () => {
    server.use(
      http.post(`${API_URL}/billing-periods`, () =>
        HttpResponse.json(fail("INTERNAL_ERROR", "boom"), { status: 500 }),
      ),
    );
    const user = userEvent.setup();
    renderLayout();
    const { moreTab, nav } = await findBottomNav();
    // Thu tiền lists every period's debts, so it never waits on the current one.
    expect(await within(nav).findByRole("link", { name: "Thu tiền" })).toHaveAttribute(
      "href",
      "/collections",
    );

    await user.click(moreTab);
    const sheet = await screen.findByRole("dialog");

    expect(within(sheet).getByText("Chốt sổ")).toBeInTheDocument();
    expect(within(sheet).queryByRole("link", { name: "Chốt sổ" })).not.toBeInTheDocument();
    // Gửi thông báo opens the period list, so it never waits on the period.
    expect(within(sheet).getByRole("link", { name: "Gửi thông báo" })).toHaveAttribute(
      "href",
      "/reports",
    );
    // Học sinh is not period-scoped and stays a live link.
    expect(await within(sheet).findByRole("link", { name: "Học sinh" })).toBeInTheDocument();
  });
});

describe("teaching v2 nav", () => {
  it("shows Sổ lớp to a member holding teaching.read", async () => {
    asMember(["teaching.read"]);
    renderLayout();
    const sidebarNav = screen.getAllByRole("navigation", { name: "Main" })[0]!;
    expect(await within(sidebarNav).findByRole("link", { name: "Sổ lớp" })).toHaveAttribute(
      "href",
      "/classbook",
    );
  });

  it("hides Sổ lớp from a member without teaching.read, even with classes.list", async () => {
    asMember(["classes.list", "sessions.list"]);
    renderLayout();
    const sidebarNav = screen.getAllByRole("navigation", { name: "Main" })[0]!;
    await within(sidebarNav).findByRole("link", { name: "Điểm danh" });
    expect(within(sidebarNav).queryByText("Sổ lớp")).not.toBeInTheDocument();
  });

  it("shows Phân quyền to owners linking /center/permissions", async () => {
    renderLayout();
    const sidebarNav = screen.getAllByRole("navigation", { name: "Main" })[0]!;
    expect(await within(sidebarNav).findByRole("link", { name: "Phân quyền" })).toHaveAttribute(
      "href",
      "/center/permissions",
    );
  });

  it("hides Phân quyền from non-owner members", async () => {
    server.use(
      http.get(`${API_URL}/centers/me`, () =>
        HttpResponse.json(ok({ center_name: "Trung Tâm Bình Minh" })),
      ),
    );
    renderLayout();
    await findCenterCardRole("Giáo viên");
    expect(screen.queryByRole("link", { name: "Phân quyền" })).not.toBeInTheDocument();
  });

  it("shows Nhật ký hoạt động to owners linking /audit", async () => {
    renderLayout();
    const sidebarNav = screen.getAllByRole("navigation", { name: "Main" })[0]!;
    expect(
      await within(sidebarNav).findByRole("link", { name: "Nhật ký hoạt động" }),
    ).toHaveAttribute("href", "/audit");
  });

  it("hides Nhật ký hoạt động from non-owner members", async () => {
    server.use(
      http.get(`${API_URL}/centers/me`, () =>
        HttpResponse.json(ok({ center_name: "Trung Tâm Bình Minh" })),
      ),
    );
    renderLayout();
    // Member role label proves /centers/me resolved member-shaped.
    await findCenterCardRole("Giáo viên");
    expect(screen.queryByRole("link", { name: "Nhật ký hoạt động" })).not.toBeInTheDocument();
  });

  it("shows Công việc to owners linking /tasks, including inside the Thêm sheet", async () => {
    const user = userEvent.setup();
    renderLayout();
    const sidebarNav = screen.getAllByRole("navigation", { name: "Main" })[0]!;
    expect(await within(sidebarNav).findByRole("link", { name: "Công việc" })).toHaveAttribute(
      "href",
      "/tasks",
    );

    const { moreTab } = await findBottomNav();
    await user.click(moreTab);
    const sheet = await screen.findByRole("dialog");
    expect(within(sheet).getByRole("link", { name: "Công việc" })).toHaveAttribute(
      "href",
      "/tasks",
    );
  });

  it("hides Công việc from a member without tasks.list", async () => {
    server.use(
      http.get(`${API_URL}/centers/me`, () =>
        HttpResponse.json(ok({ center_name: "Trung Tâm Bình Minh" })),
      ),
    );
    renderLayout();
    // Member role label proves /centers/me resolved member-shaped.
    await findCenterCardRole("Giáo viên");
    expect(screen.queryByRole("link", { name: "Công việc" })).not.toBeInTheDocument();
  });

  it("shows Công việc to a member holding tasks.list", async () => {
    server.use(
      http.get(`${API_URL}/centers/me`, () =>
        HttpResponse.json(ok({ center_name: "Trung Tâm Bình Minh", permissions: ["tasks.list"] })),
      ),
    );
    renderLayout();
    const sidebarNav = screen.getAllByRole("navigation", { name: "Main" })[0]!;
    expect(await within(sidebarNav).findByRole("link", { name: "Công việc" })).toHaveAttribute(
      "href",
      "/tasks",
    );
  });

  it("shows granted surfaces to a member holding the matching permissions", async () => {
    server.use(
      http.get(`${API_URL}/centers/me`, () =>
        HttpResponse.json(
          ok({
            center_name: "Trung Tâm Bình Minh",
            permissions: ["audit.read", "students.list"],
          }),
        ),
      ),
    );
    renderLayout();
    const sidebarNav = screen.getAllByRole("navigation", { name: "Main" })[0]!;
    expect(
      await within(sidebarNav).findByRole("link", { name: "Nhật ký hoạt động" }),
    ).toHaveAttribute("href", "/audit");
    expect(within(sidebarNav).getByRole("link", { name: "Học sinh" })).toHaveAttribute(
      "href",
      "/students",
    );
    // Keys the member does not hold stay hidden.
    expect(screen.queryByRole("link", { name: "Duyệt giáo án" })).not.toBeInTheDocument();
  });

  it("shows main entries only for the member's effective keys", async () => {
    server.use(
      http.get(`${API_URL}/centers/me`, () =>
        HttpResponse.json(
          ok({
            center_name: "Trung Tâm Bình Minh",
            permissions: ["sessions.list", "students.list"],
          }),
        ),
      ),
    );
    renderLayout();
    const sidebarNav = screen.getAllByRole("navigation", { name: "Main" })[0]!;

    expect(await within(sidebarNav).findByRole("link", { name: "Điểm danh" })).toHaveAttribute(
      "href",
      "/sessions",
    );
    // students.list alone opens the unified students page.
    expect(within(sidebarNav).getByRole("link", { name: "Học sinh" })).toBeInTheDocument();
    // Entries whose route key the member lacks disappear entirely — no
    // disabled placeholder that would only 403 on click.
    expect(within(sidebarNav).queryByText("Sổ lớp")).not.toBeInTheDocument();
    expect(within(sidebarNav).queryByText("Chốt sổ")).not.toBeInTheDocument();
    expect(within(sidebarNav).queryByText("Thu tiền")).not.toBeInTheDocument();
    expect(within(sidebarNav).queryByText("Gửi thông báo")).not.toBeInTheDocument();
    // Ungated entries stay for every member.
    expect(within(sidebarNav).getByRole("link", { name: "Tổng quan" })).toBeInTheDocument();
    expect(within(sidebarNav).getByRole("link", { name: "Lời mời nhận lớp" })).toBeInTheDocument();
  });

  it("hides Duyệt giáo án from non-owner members and never fetches their queue", async () => {
    let queueRequests = 0;
    server.use(
      http.get(`${API_URL}/centers/me`, () =>
        HttpResponse.json(ok({ center_name: "Trung Tâm Bình Minh" })),
      ),
      http.get(`${API_URL}/teaching/review-queue`, () => {
        queueRequests += 1;
        return HttpResponse.json(fail("FORBIDDEN", "owner only"), { status: 403 });
      }),
    );
    renderLayout();
    // Member role label proves /centers/me resolved member-shaped.
    await findCenterCardRole("Giáo viên");
    expect(screen.queryByRole("link", { name: "Duyệt giáo án" })).not.toBeInTheDocument();
    // The nav-dot query is role-gated: a member must never hit the endpoint.
    expect(queueRequests).toBe(0);
  });

  it("gives the owner exactly one Gửi thông báo entry, linking the period list", async () => {
    const user = userEvent.setup();
    renderLayout();
    const sidebarNav = screen.getAllByRole("navigation", { name: "Main" })[0]!;
    // Owner-shaped default: wait for the slowest owner entry to appear first.
    await within(sidebarNav).findByRole("link", { name: "Duyệt giáo án" });

    const links = within(sidebarNav).getAllByRole("link", { name: "Gửi thông báo" });
    expect(links).toHaveLength(1);
    expect(links[0]).toHaveAttribute("href", "/reports");
    const group = within(sidebarNav).getByRole("group", { name: "Tài chính" });
    expect(within(group).getByRole("link", { name: "Gửi thông báo" })).toBeInTheDocument();
    expect(screen.queryByRole("link", { name: "Gửi báo cáo" })).not.toBeInTheDocument();

    // The entry also reaches the mobile Thêm sheet, never the primary tabs.
    const { moreTab } = await findBottomNav();
    await user.click(moreTab);
    const sheet = await screen.findByRole("dialog");
    expect(within(sheet).getAllByRole("link", { name: "Gửi thông báo" })).toHaveLength(1);
    expect(within(sheet).queryByRole("link", { name: "Gửi báo cáo" })).not.toBeInTheDocument();
  });

  it("gives a member holding reports.send the same single entry", async () => {
    asMember(["reports.send"]);
    renderLayout();
    const sidebarNav = screen.getAllByRole("navigation", { name: "Main" })[0]!;

    await within(sidebarNav).findByRole("link", { name: "Gửi thông báo" });
    const links = within(sidebarNav).getAllByRole("link", { name: "Gửi thông báo" });
    expect(links).toHaveLength(1);
    expect(links[0]).toHaveAttribute("href", "/reports");
    expect(screen.queryByRole("link", { name: "Gửi báo cáo" })).not.toBeInTheDocument();
  });

  it("hides Gửi thông báo from a plain member without reports.send", async () => {
    asMember([]);
    renderLayout();
    // Member role label proves /centers/me resolved member-shaped.
    await findCenterCardRole("Giáo viên");
    expect(screen.queryByText("Gửi thông báo")).not.toBeInTheDocument();
    expect(screen.queryByText("Gửi báo cáo")).not.toBeInTheDocument();
  });

  it("keeps Gửi thông báo active on the period list and on a period's send page", async () => {
    for (const route of ["/reports", "/notifications/p1"]) {
      const { unmount } = renderLayout(route);
      const sidebarNav = screen.getAllByRole("navigation", { name: "Main" })[0]!;
      const send = await within(sidebarNav).findByRole("link", { name: "Gửi thông báo" });
      expect(send).toHaveAttribute("aria-current", "page");
      unmount();
    }
  });

  it("marks Duyệt giáo án pending while a plan awaits review", async () => {
    resetTeachingApiStore();
    server.use(...teachingHandlers);
    seedPlan("class-1", 0, { status: "pending" });
    renderLayout();
    const sidebarNav = screen.getAllByRole("navigation", { name: "Main" })[0]!;
    const link = await within(sidebarNav).findByRole("link", { name: "Duyệt giáo án" });
    // The dot appears once the review-queue query resolves, after the link.
    await waitFor(() => expect(link.querySelector(".bg-coral-400")).not.toBeNull());
  });

  it("shows no pending dot on Duyệt giáo án when nothing awaits review", async () => {
    renderLayout();
    const sidebarNav = screen.getAllByRole("navigation", { name: "Main" })[0]!;
    const link = await within(sidebarNav).findByRole("link", { name: "Duyệt giáo án" });
    expect(link.querySelector(".bg-coral-400")).toBeNull();
  });
});

describe("Lớp học nav entry", () => {
  it("shows the entry to a member holding classes.list", async () => {
    server.use(
      http.get(`${API_URL}/centers/me`, () =>
        HttpResponse.json(
          ok({ center_name: "Trung Tâm Bình Minh", permissions: ["classes.list"] }),
        ),
      ),
    );
    renderLayout();
    const sidebarNav = screen.getAllByRole("navigation", { name: "Main" })[0]!;
    expect(await within(sidebarNav).findByRole("link", { name: "Lớp học" })).toHaveAttribute(
      "href",
      "/classes",
    );
  });

  it("hides the entry from a member without classes.list", async () => {
    server.use(
      http.get(`${API_URL}/centers/me`, () =>
        HttpResponse.json(
          ok({ center_name: "Trung Tâm Bình Minh", permissions: ["sessions.list"] }),
        ),
      ),
    );
    renderLayout();
    await findCenterCardRole("Giáo viên");
    expect(screen.queryByText("Lớp học")).not.toBeInTheDocument();
  });

  it("lists the entry inside the Thêm sheet and marks Thêm active on a class route", async () => {
    const user = userEvent.setup();
    renderLayout("/classes/abc");
    const { moreTab } = await findBottomNav();
    expect(moreTab).toHaveClass("text-mint-600");

    await user.click(moreTab);
    const sheet = await screen.findByRole("dialog");
    expect(await within(sheet).findByRole("link", { name: "Lớp học" })).toHaveAttribute(
      "href",
      "/classes",
    );
  });
});

describe("Học liệu nav group", () => {
  it("gates each entry on its own read key", async () => {
    server.use(
      http.get(`${API_URL}/centers/me`, () =>
        HttpResponse.json(
          ok({ center_name: "Trung Tâm Bình Minh", permissions: ["classes.list", "courses.read"] }),
        ),
      ),
    );
    renderLayout();
    const sidebarNav = screen.getAllByRole("navigation", { name: "Main" })[0]!;
    const group = await within(sidebarNav).findByRole("group", { name: "Học liệu" });
    await within(group).findByRole("link", { name: "Khóa học" });
    expect(within(group).getAllByRole("link")).toHaveLength(1);
    expect(screen.queryByText("Lộ trình học")).not.toBeInTheDocument();
  });

  it("lists the entries inside the Thêm sheet", async () => {
    const user = userEvent.setup();
    renderLayout();
    const { moreTab } = await findBottomNav();

    await user.click(moreTab);
    const sheet = await screen.findByRole("dialog");
    expect(await within(sheet).findByRole("link", { name: "Chương trình mẫu" })).toHaveAttribute(
      "href",
      "/library",
    );
    for (const [name, href] of [
      ["Lộ trình học", "/paths"],
      ["Khóa học", "/courses"],
      ["Ngân hàng nội dung", "/library/materials"],
      ["Ngân hàng bài tập", "/library/exercises"],
    ]) {
      expect(within(sheet).getByRole("link", { name })).toHaveAttribute("href", href);
    }
  });

  it("marks Khóa học active on a course detail route", async () => {
    renderLayout("/courses/c1");
    const sidebarNav = screen.getAllByRole("navigation", { name: "Main" })[0]!;
    const courses = await within(sidebarNav).findByRole("link", { name: "Khóa học" });
    expect(courses).toHaveAttribute("aria-current", "page");
  });
});

describe("top bar period chip", () => {
  it("links a billing.read holder to the current period's Chốt sổ", async () => {
    asMember(["billing.read"]);
    renderLayout();
    const chip = await screen.findByRole("link", {
      name: /^Kỳ hiện tại: tháng \d+\/\d+, đang mở$/,
    });
    expect(chip).toHaveAttribute("href", expect.stringMatching(/^\/billing\/.+/));
    expect(chip).toHaveAttribute("title", expect.stringMatching(/^Mở Chốt sổ tháng \d+\/\d+$/));
  });

  it("shows a static chip to a member who can open periods but not review them", async () => {
    asMember(["billing.create"]);
    renderLayout();
    const label = await screen.findByText(/^Kỳ hiện tại: tháng /);
    expect(label.closest("a")).toBeNull();
    expect(screen.queryByRole("link", { name: /^Kỳ hiện tại: tháng / })).not.toBeInTheDocument();
  });

  it("shows no chip when the current period cannot resolve", async () => {
    let lookedUp = false;
    server.use(
      http.post(`${API_URL}/billing-periods`, () => {
        lookedUp = true;
        return HttpResponse.json(fail("FORBIDDEN", "missing billing.create"), { status: 403 });
      }),
    );
    asMember(["sessions.list"]);
    renderLayout();
    await findCenterCardRole("Giáo viên");
    await waitFor(() => expect(lookedUp).toBe(true));
    expect(screen.queryByText(/^Kỳ hiện tại: tháng /)).not.toBeInTheDocument();
  });
});

describe("top bar breadcrumb", () => {
  const findCrumb = () => screen.findByRole("navigation", { name: "Vị trí hiện tại" });

  it("names only the entry on Tổng quan", async () => {
    renderLayout("/");
    const crumb = await findCrumb();
    expect(crumb).toHaveTextContent(/^Tổng quan$/);
    expect(within(crumb).getByText("Tổng quan")).toHaveAttribute("aria-current", "page");
  });

  it.each([
    ["/tasks", "Công việc"],
    ["/students/s1", "Đào tạo / Học sinh"],
    ["/contacts", "Đào tạo / Phụ huynh"],
    ["/contacts/c1", "Đào tạo / Phụ huynh"],
    ["/classes", "Đào tạo / Lớp học"],
    ["/billing/some-earlier-period", "Tài chính / Chốt sổ"],
    ["/billing-catalog", "Tài chính / Danh mục thu"],
    ["/billing-settings", "Tài chính / Cấu hình học phí"],
    ["/library/exercises", "Học liệu / Ngân hàng bài tập"],
    ["/center", "Quản trị / Nhân sự"],
    ["/center/permissions", "Quản trị / Phân quyền"],
  ])("reads %s as %s", async (route, expected) => {
    renderLayout(route);
    await within(sidebar()).findByRole("link", { name: "Nhân sự" });
    const crumb = await findCrumb();
    expect(crumb.textContent?.replace(/\s*\/\s*/, " / ")).toBe(expected);
  });

  it("shows a member no breadcrumb on /center, which has no entry for them", async () => {
    asMember(DEFAULT_MEMBER_KEYS);
    renderLayout("/center");
    await findCenterCardRole("Giáo viên");
    expect(screen.queryByRole("navigation", { name: "Vị trí hiện tại" })).not.toBeInTheDocument();
  });

  it("puts the profile page under Tài khoản", async () => {
    renderLayout("/profile");
    const crumb = await findCrumb();
    expect(crumb).toHaveTextContent(/^Tài khoản\s*\/\s*Hồ sơ giáo viên$/);
  });

  it("shows no breadcrumb on a route outside every entry", async () => {
    renderLayout("/no-such-page");
    await findCenterCardRole("Chủ trung tâm");
    expect(screen.queryByRole("navigation", { name: "Vị trí hiện tại" })).not.toBeInTheDocument();
  });
});

describe("account menu", () => {
  const findTrigger = () => screen.findByRole("button", { name: "Tài khoản: Cô Lan" });

  it("is the only home for profile and logout", async () => {
    renderLayout();
    await findTrigger();
    await findCenterCardRole("Chủ trung tâm");
    expect(screen.queryByRole("button", { name: "Đăng xuất" })).not.toBeInTheDocument();
    expect(screen.queryByRole("link", { name: "Hồ sơ giáo viên" })).not.toBeInTheDocument();
  });

  it("opens on click with who is signed in and where", async () => {
    const user = userEvent.setup();
    renderLayout();
    await findCenterCardRole("Chủ trung tâm");
    const trigger = await findTrigger();
    expect(trigger).toHaveAttribute("aria-expanded", "false");

    await user.click(trigger);

    const menu = await screen.findByRole("menu");
    expect(trigger).toHaveAttribute("aria-expanded", "true");
    expect(within(menu).getByText("Cô Lan")).toBeInTheDocument();
    expect(
      within(menu).getByText(testPrimaryTeacher.phone.replace(/^\+84/, "0")),
    ).toBeInTheDocument();
    expect(within(menu).getByText("Chủ trung tâm · Bình Minh")).toBeInTheDocument();
    const items = within(menu).getAllByRole("menuitem");
    expect(items.map((item) => item.textContent)).toEqual(["Hồ sơ giáo viên", "Đăng xuất"]);
    expect(items[0]).toHaveAttribute("href", "/profile");
    expect(items[0]).not.toHaveAttribute("aria-current");
  });

  it("follows the menu button keyboard pattern", async () => {
    const user = userEvent.setup();
    renderLayout();
    const trigger = await findTrigger();
    trigger.focus();

    await user.keyboard("{Enter}");
    const menu = await screen.findByRole("menu");
    const [profile, logout] = within(menu).getAllByRole("menuitem");
    await waitFor(() => expect(profile).toHaveFocus());

    await user.keyboard("{ArrowDown}");
    expect(logout).toHaveFocus();

    await user.keyboard("{Escape}");
    await waitFor(() => expect(screen.queryByRole("menu")).not.toBeInTheDocument());
    expect(trigger).toHaveFocus();
  });

  it("marks Hồ sơ giáo viên current on the profile page", async () => {
    const user = userEvent.setup();
    renderLayout("/profile");
    await user.click(await findTrigger());
    const menu = await screen.findByRole("menu");
    expect(within(menu).getByRole("menuitem", { name: "Hồ sơ giáo viên" })).toHaveAttribute(
      "aria-current",
      "page",
    );
  });

  it("navigates to the profile page and closes", async () => {
    const user = userEvent.setup();
    const { router } = renderLayout();
    await user.click(await findTrigger());
    await user.click(await screen.findByRole("menuitem", { name: "Hồ sơ giáo viên" }));
    await waitFor(() => expect(router.state.location.pathname).toBe("/profile"));
    await waitFor(() => expect(screen.queryByRole("menu")).not.toBeInTheDocument());
  });

  it("keeps the menu open on a disabled item while logout is in flight", async () => {
    let release!: () => void;
    const revoked = new Promise<void>((resolve) => {
      release = resolve;
    });
    let calls = 0;
    server.use(
      http.post(`${API_URL}/auth/logout`, async () => {
        calls += 1;
        await revoked;
        return HttpResponse.json(ok({ message: "logged out" }));
      }),
    );
    const user = userEvent.setup();
    renderLayout();
    await user.click(await findTrigger());
    await user.click(await screen.findByRole("menuitem", { name: "Đăng xuất" }));

    const pending = await screen.findByRole("menuitem", { name: "Đang đăng xuất…" });
    expect(pending).toHaveAttribute("aria-disabled", "true");
    await user.click(pending);
    expect(calls).toBe(1);
    expect(useAuthStore.getState().user).not.toBeNull();

    release();
    await waitFor(() => expect(useAuthStore.getState().user).toBeNull());
  });
});

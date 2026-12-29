import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { afterEach, beforeEach, describe, expect, it } from "vitest";

import { useAuthStore } from "@/features/auth";
import {
  getLibraryStore,
  libraryHandlers,
  resetLibraryStore,
  templateToan6,
  versionToan6Draft,
} from "@/features/library/__tests__/library-handlers";
import { API_URL, fail, listMeta, ok } from "@/test/msw/handlers";
import { server } from "@/test/msw/server";
import { pickOption } from "@/test/pick-option";
import { renderWithProviders, signInAs, testPrimaryTeacher } from "@/test/utils";

import { CourseDetailPage } from "../pages/course-detail-page";
import {
  classToan6A,
  coursesHandlers,
  courseToan6,
  courseVan9,
  getCoursesStore,
  resetCoursesStore,
} from "./courses-handlers";
import { pathsHandlers, resetPathsStore } from "./paths-handlers";

function renderPage(route = `/courses/${courseToan6.id}`) {
  return renderWithProviders(<CourseDetailPage />, {
    route,
    path: "/courses/:id",
    extraRoutes: [
      { path: "/courses", element: <div>courses-list-stub</div> },
      { path: "/classes/:id", element: <div>class-detail-stub</div> },
    ],
  });
}

function memberWith(...permissions: string[]) {
  return http.get(`${API_URL}/centers/me`, () =>
    HttpResponse.json(ok({ center_name: "Trung Tâm Bình Minh", permissions })),
  );
}

/** The course's own audit trail: one change by the owner, one failed write that is not a change. */
const courseLogs = [
  {
    id: "b1000000-0000-4000-8000-000000000001",
    occurred_at: "2026-09-10T08:00:00Z",
    actor_user_id: "aa000000-0000-4000-8000-000000000001",
    actor_name: "Cô Lan",
    actor_role: "owner",
    action: "course.set_tuition_packs",
    method: "PUT",
    path: `/api/v1/courses/${courseToan6.id}/tuition-packs`,
    entity_type: "course",
    entity_id: courseToan6.id,
    status_code: 200,
    ip: "203.0.113.10",
    user_agent: "Mozilla/5.0",
    metadata: null,
  },
  {
    id: "b1000000-0000-4000-8000-000000000002",
    occurred_at: "2026-09-09T08:00:00Z",
    actor_user_id: "aa000000-0000-4000-8000-000000000001",
    actor_name: "Cô Lan",
    actor_role: "owner",
    action: "course.update",
    method: "PUT",
    path: `/api/v1/courses/${courseToan6.id}`,
    entity_type: "course",
    entity_id: courseToan6.id,
    status_code: 422,
    ip: "203.0.113.10",
    user_agent: "Mozilla/5.0",
    metadata: null,
  },
];

const auditHandler = http.get(`${API_URL}/audit-logs`, ({ request }) => {
  const entityId = new URL(request.url).searchParams.get("entity_id");
  const items = courseLogs.filter((log) => log.entity_id === entityId);
  return HttpResponse.json(ok({ items, next_cursor: "" }));
});

function stored(id = courseToan6.id) {
  return getCoursesStore().courses.find((course) => course.id === id)!;
}

beforeEach(() => {
  resetCoursesStore();
  resetLibraryStore();
  resetPathsStore();
  // Course handlers go last so their `GET /classes` wins; the library
  // handlers serve the template, versions and lessons, the path handlers
  // the stage and path the course sits in.
  server.use(auditHandler, ...libraryHandlers, ...pathsHandlers, ...coursesHandlers);
  signInAs(testPrimaryTeacher);
});

afterEach(() => {
  useAuthStore.getState().clearSession();
});

describe("CourseDetailPage", () => {
  it("renders the header with code, status and where the course sits", async () => {
    const user = userEvent.setup();
    renderPage();
    expect(
      await screen.findByRole("heading", { level: 1, name: "Toán 6 nền tảng" }),
    ).toBeInTheDocument();
    expect(screen.getByText("TOAN-6")).toBeInTheDocument();
    expect(screen.getByText("Đang hoạt động")).toBeInTheDocument();
    expect(await screen.findByText("Lộ trình Toán THCS → Nền tảng")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Sửa khóa" })).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Dừng hoạt động" })).toBeInTheDocument();

    await user.click(screen.getByRole("link", { name: "Quay lại danh sách khoá học" }));
    expect(await screen.findByText("courses-list-stub")).toBeInTheDocument();
  });

  it("shows the eight tabs with Thông tin chung selected", async () => {
    renderPage();
    await screen.findByRole("heading", { level: 1, name: "Toán 6 nền tảng" });
    const tabs = screen.getAllByRole("tab").map((tab) => tab.textContent);
    expect(tabs).toEqual([
      "Thông tin chung",
      "Chương trình mẫu",
      "Lớp học",
      "Báo cáo",
      "Học viên",
      "Bài tập",
      "Đánh giá",
      "Công việc",
    ]);
    expect(screen.getByRole("tab", { name: "Thông tin chung" })).toHaveAttribute(
      "aria-selected",
      "true",
    );
  });

  it("moves to the next section with the arrow keys and keeps it in the URL", async () => {
    const user = userEvent.setup();
    const { router } = renderPage();
    await screen.findByRole("heading", { level: 1, name: "Toán 6 nền tảng" });
    expect(screen.getByRole("tabpanel", { name: "Thông tin chung" })).toBeInTheDocument();

    screen.getByRole("tab", { name: "Thông tin chung" }).focus();
    await user.keyboard("{ArrowRight}");

    const template = screen.getByRole("tab", { name: "Chương trình mẫu" });
    expect(template).toHaveAttribute("aria-selected", "true");
    expect(template).toHaveFocus();
    expect(router.state.location.search).toBe("?tab=template");
  });

  it("lists the general facts, the change history and the setup rows on the info tab", async () => {
    renderPage();
    await screen.findByRole("heading", { level: 1, name: "Toán 6 nền tảng" });
    const info = screen.getByRole("tabpanel");
    expect(within(info).getByText("90 phút")).toBeInTheDocument();
    expect(within(info).getByText(/^180\.000\s₫$/)).toBeInTheDocument();
    expect(await within(info).findByText("Nền tảng")).toBeInTheDocument();
    expect(within(info).getByText("Lộ trình Toán THCS")).toBeInTheDocument();

    expect(await within(info).findByText("cập nhật gói học phí")).toBeInTheDocument();
    expect(within(info).getByText("Cô Lan")).toBeInTheDocument();
    expect(within(info).queryByText("cập nhật thông tin khóa")).not.toBeInTheDocument();

    expect(
      within(info).getByRole("button", { name: /Chương trình học.*Toán 6 cơ bản · v1/ }),
    ).toBeInTheDocument();
    expect(
      await within(info).findByRole("button", {
        name: /Điểm thành phần buổi học.*1 mục đang áp dụng/,
      }),
    ).toBeInTheDocument();
    expect(within(info).getByRole("button", { name: /Gói học phí.*2 gói/ })).toBeInTheDocument();
  });

  it("marks unset rows for a course without a template or packs", async () => {
    renderPage(`/courses/${courseVan9.id}`);
    await screen.findByRole("heading", { level: 1, name: "Văn 9 luyện thi" });
    expect(screen.getByText("Nháp")).toBeInTheDocument();
    expect(
      screen.getByRole("button", { name: /Chương trình học.*Chưa thiết lập/ }),
    ).toBeInTheDocument();
    expect(screen.getByRole("button", { name: /Gói học phí.*Chưa thiết lập/ })).toBeInTheDocument();
  });

  it("edits the duration and price in place and says when nothing changed", async () => {
    const user = userEvent.setup();
    renderPage();
    await screen.findByRole("heading", { level: 1, name: "Toán 6 nền tảng" });

    await user.click(screen.getByRole("button", { name: "Chỉnh sửa" }));
    await user.click(screen.getByRole("button", { name: "Lưu thay đổi" }));
    expect(await screen.findByText("Không có gì thay đổi")).toBeInTheDocument();

    const duration = screen.getByLabelText("Thời lượng buổi (phút)");
    await user.clear(duration);
    await user.type(duration, "120");
    const price = screen.getByLabelText("Giá / buổi (đ)");
    await user.clear(price);
    await user.type(price, "200000");
    await user.click(screen.getByRole("button", { name: "Lưu thay đổi" }));

    expect(await screen.findByText("Đã lưu thay đổi — áp dụng cho lớp mở mới")).toBeInTheDocument();
    expect(stored()).toMatchObject({
      duration_min: 120,
      default_unit_price: 200000,
      default_template_version_id: courseToan6.default_template_version_id,
    });
  });

  it("hides the history from a member without audit.read", async () => {
    server.use(memberWith("courses.read", "classes.read"));
    renderPage();
    await screen.findByRole("heading", { level: 1, name: "Toán 6 nền tảng" });
    expect(screen.getByText("Chỉ chủ trung tâm xem được lịch sử thay đổi.")).toBeInTheDocument();
  });

  it("shows the not-found block with a way back and no retry for an unknown course", async () => {
    const user = userEvent.setup();
    renderPage("/courses/00000000-0000-4000-8000-000000000404");

    const alert = await screen.findByRole("alert");
    expect(alert).toHaveTextContent("Không tìm thấy khóa học");
    expect(within(alert).queryByRole("button", { name: "Thử lại" })).not.toBeInTheDocument();

    await user.click(within(alert).getByRole("link", { name: "Về danh sách khóa học" }));
    expect(await screen.findByText("courses-list-stub")).toBeInTheDocument();
  });

  it("offers a retry that refetches when the course fails to load", async () => {
    let requests = 0;
    server.use(
      http.get(`${API_URL}/courses/:id`, () => {
        requests += 1;
        return HttpResponse.json(fail("INTERNAL_ERROR", "internal server error"), {
          status: 500,
        });
      }),
    );
    const user = userEvent.setup();
    renderPage();

    const alert = await screen.findByRole("alert");
    expect(alert).toHaveTextContent("Không tải được khóa học");
    expect(screen.queryByText(/internal server error/i)).not.toBeInTheDocument();

    const before = requests;
    await user.click(within(alert).getByRole("button", { name: "Thử lại" }));
    await waitFor(() => expect(requests).toBeGreaterThan(before));
  });

  it("edits the course through the dialog and keeps the default template", async () => {
    const user = userEvent.setup();
    renderPage();
    await screen.findByRole("heading", { level: 1, name: "Toán 6 nền tảng" });

    await user.click(screen.getByRole("button", { name: "Sửa khóa" }));
    const dialog = await screen.findByRole("dialog", { name: "Sửa khóa học" });
    const name = within(dialog).getByLabelText("Tên khóa học");
    await user.clear(name);
    await user.type(name, "Toán 6 nền tảng mới");
    await user.click(within(dialog).getByRole("button", { name: "Lưu thay đổi" }));

    expect(
      await screen.findByRole("heading", { level: 1, name: "Toán 6 nền tảng mới" }),
    ).toBeInTheDocument();
    expect(stored().default_template_version_id).toBe(courseToan6.default_template_version_id);
    expect(stored().default_unit_price).toBe(180000);
  });

  it("unbinds the default template through the dialog", async () => {
    const user = userEvent.setup();
    renderPage();
    await screen.findByRole("heading", { level: 1, name: "Toán 6 nền tảng" });

    await user.click(screen.getByRole("button", { name: "Sửa khóa" }));
    const dialog = await screen.findByRole("dialog", { name: "Sửa khóa học" });
    const template = within(dialog).getByRole("combobox", { name: "Chương trình mẫu" });
    await within(dialog).findByText("v1 — Đã phát hành");
    await user.click(template);
    await user.click(await screen.findByRole("option", { name: "— Chưa gắn —" }));
    expect(within(dialog).getByRole("combobox", { name: "Phiên bản mặc định" })).toBeDisabled();
    await user.click(within(dialog).getByRole("button", { name: "Lưu thay đổi" }));

    await expect.poll(() => stored().default_template_version_id).toBeNull();
  });

  it("keeps a stored version that was archived after binding", async () => {
    const version = getLibraryStore().versions.find(
      (candidate) => candidate.id === courseToan6.default_template_version_id,
    )!;
    version.status = "archived";
    const user = userEvent.setup();
    renderPage();
    await screen.findByRole("heading", { level: 1, name: "Toán 6 nền tảng" });

    await user.click(screen.getByRole("button", { name: "Sửa khóa" }));
    const dialog = await screen.findByRole("dialog", { name: "Sửa khóa học" });
    expect(await within(dialog).findByText("v1 — Đã lưu trữ")).toBeInTheDocument();
    const name = within(dialog).getByLabelText("Tên khóa học");
    await user.clear(name);
    await user.type(name, "Toán 6 bản cũ");
    await user.click(within(dialog).getByRole("button", { name: "Lưu thay đổi" }));

    expect(
      await screen.findByRole("heading", { level: 1, name: "Toán 6 bản cũ" }),
    ).toBeInTheDocument();
    expect(stored().default_template_version_id).toBe(courseToan6.default_template_version_id);
  });

  it("clears a binding whose template was deleted", async () => {
    const orphan = stored(courseVan9.id);
    orphan.default_template_version_id = "81000000-0000-4000-8000-0000000000ff";
    orphan.default_template = null;
    const user = userEvent.setup();
    renderPage(`/courses/${courseVan9.id}`);
    await screen.findByRole("heading", { level: 1, name: "Văn 9 luyện thi" });

    await user.click(screen.getByRole("button", { name: "Sửa khóa" }));
    const dialog = await screen.findByRole("dialog", { name: "Sửa khóa học" });
    const template = within(dialog).getByRole("combobox", { name: "Chương trình mẫu" });
    expect(template).toHaveTextContent("Chương trình đã bị xoá");
    expect(
      within(dialog).getByText(/Chương trình mẫu đã gắn không còn trong kho/),
    ).toBeInTheDocument();
    await user.click(template);
    await user.click(await screen.findByRole("option", { name: "— Chưa gắn —" }));
    await user.click(within(dialog).getByRole("button", { name: "Lưu thay đổi" }));

    await expect.poll(() => stored(courseVan9.id).default_template_version_id).toBeNull();
  });

  it("shows the binding read-only to an editor who cannot read the library", async () => {
    server.use(memberWith("courses.read", "courses.edit", "classes.read"));
    const user = userEvent.setup();
    renderPage();
    await screen.findByRole("heading", { level: 1, name: "Toán 6 nền tảng" });

    await user.click(screen.getByRole("button", { name: "Sửa khóa" }));
    const dialog = await screen.findByRole("dialog", { name: "Sửa khóa học" });
    expect(within(dialog).getByLabelText("Chương trình mẫu")).toHaveValue("Toán 6 cơ bản");
    expect(within(dialog).getByLabelText("Phiên bản mặc định")).toHaveValue("v1 — Đã phát hành");
    expect(
      within(dialog).getByText("Cần quyền xem Chương trình mẫu để chọn chương trình mẫu."),
    ).toBeInTheDocument();
    await user.click(within(dialog).getByRole("button", { name: "Lưu thay đổi" }));

    expect(await screen.findByText("Đã lưu thay đổi")).toBeInTheDocument();
    expect(stored().default_template_version_id).toBe(courseToan6.default_template_version_id);
  });

  it("deletes a course from the dialog and returns to the list", async () => {
    const user = userEvent.setup();
    renderPage(`/courses/${courseVan9.id}`);
    await screen.findByRole("heading", { level: 1, name: "Văn 9 luyện thi" });

    await user.click(screen.getByRole("button", { name: "Sửa khóa" }));
    const dialog = await screen.findByRole("dialog", { name: "Sửa khóa học" });
    await user.click(within(dialog).getByRole("button", { name: "Xoá" }));
    const confirm = await screen.findByRole("dialog", { name: 'Xoá khóa "Văn 9 luyện thi"?' });
    expect(
      within(confirm).getByText(
        "Xoá vĩnh viễn khóa VAN-9 cùng lịch sử và gói học phí. Chương trình mẫu không bị ảnh hưởng.",
      ),
    ).toBeInTheDocument();
    await user.click(within(confirm).getByRole("button", { name: "Xoá khóa" }));

    expect(await screen.findByText("courses-list-stub")).toBeInTheDocument();
    expect(screen.getByText("Đã xoá khóa VAN-9")).toBeInTheDocument();
    expect(getCoursesStore().courses.some((course) => course.id === courseVan9.id)).toBe(false);
  });

  it("refuses to stop a course with open classes", async () => {
    const user = userEvent.setup();
    renderPage();
    await screen.findByRole("heading", { level: 1, name: "Toán 6 nền tảng" });

    await user.click(screen.getByRole("button", { name: "Dừng hoạt động" }));
    expect(
      await screen.findByText("Khóa còn 1 lớp đang mở — kết thúc lớp trước khi dừng"),
    ).toBeInTheDocument();
    expect(stored().status).toBe("active");
  });

  it("stops a course without open classes and reactivates it", async () => {
    const user = userEvent.setup();
    renderPage(`/courses/${courseVan9.id}`);
    await screen.findByRole("heading", { level: 1, name: "Văn 9 luyện thi" });

    await user.click(screen.getByRole("button", { name: "Dừng hoạt động" }));
    expect(
      await screen.findByText("Đã dừng hoạt động — không mở lớp mới từ khóa này"),
    ).toBeInTheDocument();
    expect(stored(courseVan9.id).status).toBe("archived");

    await user.click(await screen.findByRole("button", { name: "Kích hoạt lại" }));
    expect(await screen.findByText("Đã kích hoạt lại")).toBeInTheDocument();
    expect(stored(courseVan9.id).status).toBe("active");
  });

  it("binds a published template version from setup and can clear it", async () => {
    const user = userEvent.setup();
    renderPage(`/courses/${courseVan9.id}?tab=setup`);
    await screen.findByRole("heading", { level: 1, name: "Văn 9 luyện thi" });
    expect(screen.getByRole("tab", { name: "Thông tin chung" })).toHaveAttribute(
      "aria-selected",
      "true",
    );

    await pickOption(user, screen, "Chương trình mẫu", /Toán 6 cơ bản/);
    await user.click(await screen.findByRole("button", { name: "Gắn v1" }));

    expect(await screen.findByText("Đã gắn chương trình mẫu")).toBeInTheDocument();
    expect(stored(courseVan9.id).default_template_version_id).toBe(
      "81000000-0000-4000-8000-000000000001",
    );

    await user.click(await screen.findByRole("button", { name: "Bỏ chương trình mẫu" }));
    expect(await screen.findByText("Đã bỏ chương trình mẫu")).toBeInTheDocument();
    expect(stored(courseVan9.id).default_template_version_id).toBeNull();
  });

  it("searches setup templates on the server and keeps a pick from past the first page", async () => {
    const queries: (string | null)[] = [];
    const many = Array.from({ length: 25 }, (_, index) => {
      const n = String(index + 1).padStart(2, "0");
      return {
        ...templateToan6,
        id: `80000000-0000-4000-8000-0000000003${n}`,
        code: `MAU${n}`,
        name: `Mẫu ${n}`,
      };
    });
    server.use(
      http.get(`${API_URL}/library/templates`, ({ request }) => {
        const params = new URL(request.url).searchParams;
        queries.push(params.get("q"));
        const q = (params.get("q") ?? "").toLowerCase();
        const perPage = Number(params.get("per_page") ?? 20);
        const matches = many.filter((t) => t.name.toLowerCase().includes(q));
        return HttpResponse.json(
          ok(matches.slice(0, perPage), listMeta(matches.length, 1, perPage)),
        );
      }),
    );
    const user = userEvent.setup();
    renderPage(`/courses/${courseVan9.id}?tab=setup`);
    const picker = await screen.findByRole("combobox", { name: "Chương trình mẫu" });
    // Nothing is fetched until the picker opens.
    expect(queries).toHaveLength(0);

    await user.click(picker);
    const listbox = await screen.findByRole("listbox");
    await within(listbox).findByRole("option", { name: /Mẫu 01/ });
    expect(screen.getByText("Hiển thị 20 / 25 — gõ để thu hẹp")).toBeInTheDocument();

    await user.type(screen.getByRole("searchbox", { name: "Tìm chương trình" }), "24");
    await waitFor(() => expect(queries.at(-1)).toBe("24"));
    await user.click(await within(listbox).findByRole("option", { name: /Mẫu 24/ }));
    await waitFor(() => expect(picker).toHaveTextContent("Mẫu 24"));
  });

  it("marks draft versions as unbindable and refuses them", async () => {
    const user = userEvent.setup();
    renderPage(`/courses/${courseToan6.id}?tab=setup`);
    await screen.findByRole("heading", { level: 1, name: "Toán 6 nền tảng" });

    const picker = screen.getByRole("combobox", { name: "Phiên bản mặc định cho khóa" });
    await waitFor(() => expect(picker).toHaveTextContent("v1 — Đã phát hành"));
    await user.click(picker);
    const draft = await screen.findByRole("option", { name: "v2 — Bản nháp (không thể gắn)" });
    expect(screen.getByRole("option", { name: "v1 — Đã phát hành" })).toBeInTheDocument();

    await user.click(draft);
    expect(await screen.findByText("v2 còn nháp — kích hoạt trước khi gắn")).toBeInTheDocument();
    expect(stored().default_template_version_id).toBe(courseToan6.default_template_version_id);
  });

  it("binds the published version picked in setup and sends its id", async () => {
    const user = userEvent.setup();
    getLibraryStore().versions.find((version) => version.id === versionToan6Draft.id)!.status =
      "published";
    const sent: Promise<unknown>[] = [];
    const onRequest = ({ request }: { request: Request }) => {
      if (request.method === "PUT" && request.url.endsWith(`/courses/${courseToan6.id}`)) {
        sent.push(request.clone().json());
      }
    };
    server.events.on("request:start", onRequest);
    try {
      renderPage(`/courses/${courseToan6.id}?tab=setup`);
      await screen.findByRole("heading", { level: 1, name: "Toán 6 nền tảng" });

      const picker = screen.getByRole("combobox", { name: "Phiên bản mặc định cho khóa" });
      await waitFor(() => expect(picker).toHaveTextContent("v1 — Đã phát hành"));
      // Re-picking the bound version is a no-op, not a write.
      await pickOption(user, screen, "Phiên bản mặc định cho khóa", "v1 — Đã phát hành");
      await pickOption(user, screen, "Phiên bản mặc định cho khóa", "v2 — Đã phát hành");

      expect(
        await screen.findByText("Khóa dùng v2 — lớp đang chạy giữ phiên bản cũ"),
      ).toBeInTheDocument();
      const bodies = (await Promise.all(sent)) as { default_template_version_id: string }[];
      expect(bodies.map((body) => body.default_template_version_id)).toEqual([
        versionToan6Draft.id,
      ]);
      expect(stored().default_template_version_id).toBe(versionToan6Draft.id);
    } finally {
      server.events.removeListener("request:start", onRequest);
    }
  });

  it("reports a default version that was archived since it was chosen", async () => {
    stored().default_template = { ...stored().default_template!, status: "archived" };
    renderPage(`/courses/${courseToan6.id}?tab=setup`);
    await screen.findByRole("heading", { level: 1, name: "Toán 6 nền tảng" });
    expect(
      screen.getByText("Phiên bản này đã lưu trữ; chọn phiên bản đã phát hành khác cho lớp mới."),
    ).toBeInTheDocument();
  });

  it("keeps the stored id but says so when the template was deleted", async () => {
    stored().default_template = null;
    renderPage(`/courses/${courseToan6.id}?tab=setup`);
    await screen.findByRole("heading", { level: 1, name: "Toán 6 nền tảng" });
    expect(
      screen.getByText("Chương trình mẫu đã gắn không còn trong kho; chọn chương trình khác."),
    ).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Bỏ chương trình mẫu" })).toBeInTheDocument();
  });

  it("explains instead of showing the picker to an editor who cannot read the library", async () => {
    server.use(memberWith("courses.read", "courses.edit", "classes.read"));
    renderPage(`/courses/${courseVan9.id}?tab=setup`);
    await screen.findByRole("heading", { level: 1, name: "Văn 9 luyện thi" });
    expect(screen.queryByRole("combobox", { name: "Chương trình mẫu" })).not.toBeInTheDocument();
    expect(
      screen.getByText("Cần quyền xem Chương trình mẫu để chọn chương trình mẫu."),
    ).toBeInTheDocument();
  });

  it("lists the classes and the version each one runs in setup", async () => {
    const user = userEvent.setup();
    renderPage(`/courses/${courseToan6.id}?tab=setup`);
    await screen.findByRole("heading", { level: 1, name: "Toán 6 nền tảng" });

    expect(await screen.findByText("Toán 6A")).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Đổi phiên bản" }));
    expect(await screen.findByText("class-detail-stub")).toBeInTheDocument();
  });

  it("adds and removes tuition packs, saving them wholesale", async () => {
    const user = userEvent.setup();
    renderPage(`/courses/${courseToan6.id}?tab=setup`);
    await screen.findByRole("heading", { level: 1, name: "Toán 6 nền tảng" });

    // 12 × 180.000đ = 2.160.000đ, so the 2.000.000đ pack saves 7%.
    expect(screen.getByText("−7%")).toBeInTheDocument();

    await user.type(screen.getByRole("textbox", { name: "Tên gói" }), "Gói 36 buổi");
    await user.type(screen.getByRole("spinbutton", { name: "Số buổi" }), "36");
    await user.type(screen.getByRole("spinbutton", { name: "Giá gói" }), "5400000");
    await user.click(screen.getByRole("button", { name: "Thêm gói" }));
    expect(await screen.findByText("Đã thêm gói")).toBeInTheDocument();

    await user.click(await screen.findByRole("button", { name: "Xoá Gói 12 buổi" }));
    expect(await screen.findByText("Đã xoá Gói 12 buổi")).toBeInTheDocument();
    expect(stored().tuition_packs.map((pack) => [pack.name, pack.sessions, pack.price])).toEqual([
      ["Gói 24 buổi", 24, 3800000],
      ["Gói 36 buổi", 36, 5400000],
    ]);
  });

  it("rejects a pack without a name before calling the API", async () => {
    const user = userEvent.setup();
    renderPage(`/courses/${courseVan9.id}?tab=setup`);
    await screen.findByRole("heading", { level: 1, name: "Văn 9 luyện thi" });

    await user.click(screen.getByRole("button", { name: "Thêm gói" }));
    expect(await screen.findByText("Điền tên gói, số buổi và giá")).toBeInTheDocument();
    expect(stored(courseVan9.id).tuition_packs).toEqual([]);
  });

  it("shows the bound version's lessons on the template tab", async () => {
    renderPage(`/courses/${courseToan6.id}?tab=template`);
    await screen.findByRole("heading", { level: 1, name: "Toán 6 nền tảng" });
    const lessons = await screen.findByRole("tabpanel", { name: "Buổi học" });
    expect(await within(lessons).findByText("Buổi 1 Số tự nhiên")).toBeInTheDocument();
    expect(within(lessons).getByText("Buổi 2 Phân số")).toBeInTheDocument();
    expect(screen.getByText("Toán 6 cơ bản · v1 · 2 buổi")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Mở chương trình mẫu →" })).toBeInTheDocument();
  });

  it("points an unbound course's template tab at setup", async () => {
    const user = userEvent.setup();
    const { router } = renderPage(`/courses/${courseVan9.id}?tab=template`);
    await screen.findByRole("heading", { level: 1, name: "Văn 9 luyện thi" });
    expect(screen.getByText("Khóa chưa gắn chương trình mẫu")).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Mở thiết lập" }));
    expect(router.state.location.search).toBe("?tab=setup");
  });

  it("lists the attached classes on the classes tab and opens one", async () => {
    const user = userEvent.setup();
    renderPage(`/courses/${courseToan6.id}?tab=classes`);
    await screen.findByRole("heading", { level: 1, name: "Toán 6 nền tảng" });

    const row = await screen.findByRole("row", { name: /Toán 6A/ });
    expect(within(row).getByText("0 HV")).toBeInTheDocument();
    await user.click(within(row).getByText("Toán 6A"));
    expect(await screen.findByText("class-detail-stub")).toBeInTheDocument();
  });

  it("pages the classes tab and drops the page when switching tabs", async () => {
    const user = userEvent.setup();
    const requests: URLSearchParams[] = [];
    const classes = Array.from({ length: 25 }, (_, index) => ({
      ...classToan6A,
      id: `c6000000-0000-4000-8000-${String(index + 100).padStart(12, "0")}`,
      name: `Lớp ${String(index + 1).padStart(2, "0")}`,
    }));
    server.use(
      http.get(`${API_URL}/classes`, ({ request }) => {
        const params = new URL(request.url).searchParams;
        requests.push(params);
        const page = Number(params.get("page") ?? "1");
        const perPage = Number(params.get("per_page") ?? "20");
        const items = classes.slice((page - 1) * perPage, page * perPage);
        return HttpResponse.json(ok(items, listMeta(classes.length, page, perPage)));
      }),
    );
    const { router } = renderPage(`/courses/${courseToan6.id}?tab=classes`);

    await screen.findByRole("row", { name: /Lớp 01/ });
    expect(requests.at(-1)!.get("course_id")).toBe(courseToan6.id);
    expect(requests.at(-1)!.get("page")).toBe("1");
    expect(screen.getByText("Hiển thị 1–20 / 25")).toBeInTheDocument();
    expect(screen.queryByRole("row", { name: /Lớp 21/ })).not.toBeInTheDocument();

    await user.click(screen.getByRole("button", { name: "Trang 2" }));

    expect(await screen.findByRole("row", { name: /Lớp 25/ })).toBeInTheDocument();
    expect(requests.at(-1)!.get("page")).toBe("2");
    expect(router.state.location.search).toBe("?tab=classes&page=2");

    await user.click(screen.getByRole("tab", { name: "Báo cáo" }));
    expect(router.state.location.search).toBe("?tab=report");
  });

  it("explains the operations tabs that have no screen yet", async () => {
    renderPage(`/courses/${courseToan6.id}?tab=report`);
    await screen.findByRole("heading", { level: 1, name: "Toán 6 nền tảng" });
    expect(screen.getByText("Báo cáo — chưa có màn hình chi tiết")).toBeInTheDocument();
  });

  it("hides every editing control from a member who can only read", async () => {
    server.use(memberWith("courses.read", "classes.read"));
    renderPage(`/courses/${courseToan6.id}?tab=setup`);
    await screen.findByRole("heading", { level: 1, name: "Toán 6 nền tảng" });

    expect(screen.queryByRole("button", { name: "Sửa khóa" })).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Dừng hoạt động" })).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Thêm gói" })).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: /^Xoá / })).not.toBeInTheDocument();
    expect(screen.getByText("Gói 12 buổi")).toBeInTheDocument();
  });
});

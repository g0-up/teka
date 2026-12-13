import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { afterEach, beforeEach, describe, expect, it } from "vitest";

import { useAuthStore } from "@/features/auth";
import { API_URL, listMeta, ok } from "@/test/msw/handlers";
import { server } from "@/test/msw/server";
import { renderWithProviders, signInAs, testPrimaryTeacher } from "@/test/utils";

import { TemplateLessonPage } from "../pages/template-lesson-page";
import type { Exercise, Material } from "../schemas/library-schemas";
import {
  exerciseBai1,
  exerciseBai2,
  getLibraryStore,
  lessonDraftSoTuNhien,
  libraryHandlers,
  materialSlide,
  materialVideo,
  resetLibraryStore,
  templateToan6,
} from "./library-handlers";

let requests: URLSearchParams[] = [];

/** Serves a bank list from the store with the API's search and paging. */
function pagedBank<T extends { title: string; active: boolean }>(path: string, rows: () => T[]) {
  return http.get(`${API_URL}${path}`, ({ request }) => {
    const params = new URL(request.url).searchParams;
    requests.push(params);
    const q = (params.get("q") ?? "").toLowerCase();
    const active = params.get("active");
    const page = Number(params.get("page") ?? 1);
    const perPage = Number(params.get("per_page") ?? 20);
    const matches = rows()
      .filter((row) => q === "" || row.title.toLowerCase().includes(q))
      .filter((row) => active === null || row.active === (active === "true"))
      .sort((a, b) => a.title.localeCompare(b.title));
    return HttpResponse.json(
      ok(
        matches.slice((page - 1) * perPage, page * perPage),
        listMeta(matches.length, page, perPage),
      ),
    );
  });
}

function renderPage() {
  return renderWithProviders(<TemplateLessonPage />, {
    route: `/library/templates/${templateToan6.id}/lessons/${lessonDraftSoTuNhien.id}`,
    path: "/library/templates/:id/lessons/:lessonId",
    extraRoutes: [{ path: "/library/templates/:id", element: <div>template-stub</div> }],
  });
}

function linkedIds<K extends "material_id" | "exercise_id">(
  links: ({ lesson_id: string; position: number } & Record<K, string>)[],
  key: K,
) {
  return links
    .filter((link) => link.lesson_id === lessonDraftSoTuNhien.id)
    .sort((a, b) => a.position - b.position)
    .map((link) => link[key]);
}

beforeEach(() => {
  resetLibraryStore();
  requests = [];
  server.use(...libraryHandlers);
  server.use(
    pagedBank<Material>("/library/materials", () => getLibraryStore().materials),
    pagedBank<Exercise>("/library/exercises", () => getLibraryStore().exercises),
  );
  signInAs(testPrimaryTeacher);
});

afterEach(() => {
  useAuthStore.getState().clearSession();
});

describe("lesson bank pickers", () => {
  it("pages the content bank, keeping picks across pages and listing attached items as added", async () => {
    const user = userEvent.setup();
    // 24 more materials put "Video phân số" on page 2, after "Slide…" and "Tài liệu 01–19".
    for (let index = 1; index <= 24; index += 1) {
      const n = String(index).padStart(2, "0");
      getLibraryStore().materials.push({
        ...materialVideo,
        id: `83000000-0000-4000-8000-0000000001${n}`,
        title: `Tài liệu ${n}`,
      });
    }
    renderPage();
    await screen.findByRole("heading", { level: 1, name: "Buổi 1 · Số tự nhiên" });

    await user.click(screen.getByRole("button", { name: "Thêm nội dung" }));
    await user.click(await screen.findByRole("menuitem", { name: "Chọn từ ngân hàng nội dung" }));
    const picker = await screen.findByRole("dialog", { name: "Chọn từ ngân hàng nội dung" });

    const attached = await within(picker).findByRole("checkbox", { name: materialSlide.title });
    expect(attached).toBeChecked();
    expect(attached).toBeDisabled();
    expect(attached).toHaveAccessibleDescription("Đã có trong buổi học");
    expect(within(picker).getByText("Đã thêm")).toBeInTheDocument();
    expect(
      within(picker).queryByRole("checkbox", { name: materialVideo.title }),
    ).not.toBeInTheDocument();
    expect(requests.at(-1)?.get("active")).toBe("true");
    expect(requests.at(-1)?.get("per_page")).toBe("20");

    await user.click(within(picker).getByRole("checkbox", { name: "Tài liệu 01" }));
    await user.click(within(picker).getByRole("button", { name: "Trang 2" }));
    await user.click(await within(picker).findByRole("checkbox", { name: materialVideo.title }));
    expect(requests.at(-1)?.get("page")).toBe("2");

    await user.click(within(picker).getByRole("button", { name: "Thêm 2 nội dung" }));
    expect(await screen.findByText("Đã thêm nội dung vào buổi học")).toBeInTheDocument();
    expect(linkedIds(getLibraryStore().materialLinks, "material_id")).toEqual([
      materialSlide.id,
      "83000000-0000-4000-8000-000000000101",
      materialVideo.id,
    ]);
  });

  it("searches the content bank on the server and returns to page 1", async () => {
    const user = userEvent.setup();
    for (let index = 1; index <= 24; index += 1) {
      const n = String(index).padStart(2, "0");
      getLibraryStore().materials.push({
        ...materialVideo,
        id: `83000000-0000-4000-8000-0000000001${n}`,
        title: `Tài liệu ${n}`,
      });
    }
    renderPage();
    await screen.findByRole("heading", { level: 1, name: "Buổi 1 · Số tự nhiên" });
    await user.click(screen.getByRole("button", { name: "Thêm nội dung" }));
    await user.click(await screen.findByRole("menuitem", { name: "Chọn từ ngân hàng nội dung" }));
    const picker = await screen.findByRole("dialog", { name: "Chọn từ ngân hàng nội dung" });
    await within(picker).findByRole("checkbox", { name: "Tài liệu 01" });

    await user.click(within(picker).getByRole("button", { name: "Trang 2" }));
    await within(picker).findByRole("checkbox", { name: "Tài liệu 24" });
    await user.type(within(picker).getByRole("searchbox", { name: "Tìm nội dung" }), "phân số");

    await waitFor(() => expect(requests.at(-1)?.get("q")).toBe("phân số"));
    expect(requests.at(-1)?.get("page")).toBe("1");
    expect(
      await within(picker).findByRole("checkbox", { name: materialVideo.title }),
    ).toBeEnabled();
    await waitFor(() =>
      expect(
        within(picker).queryByRole("checkbox", { name: "Tài liệu 24" }),
      ).not.toBeInTheDocument(),
    );
  });

  it("searches the exercise bank, listing the attached exercise as added", async () => {
    const user = userEvent.setup();
    renderPage();
    await user.click(await screen.findByRole("tab", { name: "Bài tập" }));
    await user.click(await screen.findByRole("button", { name: "Bài tập có sẵn" }));
    const picker = await screen.findByRole("dialog", { name: "Chọn từ ngân hàng bài tập" });

    const attached = await within(picker).findByRole("checkbox", { name: exerciseBai1.title });
    expect(attached).toBeDisabled();
    expect(within(picker).getByText("Đã thêm")).toBeInTheDocument();

    await user.type(within(picker).getByRole("searchbox", { name: "Tìm bài tập" }), "phân số");
    await waitFor(() => expect(requests.at(-1)?.get("q")).toBe("phân số"));
    await waitFor(() =>
      expect(
        within(picker).queryByRole("checkbox", { name: exerciseBai1.title }),
      ).not.toBeInTheDocument(),
    );
    await user.click(within(picker).getByRole("checkbox", { name: exerciseBai2.title }));
    await user.click(within(picker).getByRole("button", { name: "Thêm 1 bài tập" }));

    expect(await screen.findByText("Đã thêm bài tập vào buổi học")).toBeInTheDocument();
    expect(linkedIds(getLibraryStore().exerciseLinks, "exercise_id")).toEqual([
      exerciseBai1.id,
      exerciseBai2.id,
    ]);
  });
});

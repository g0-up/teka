import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { useAuthStore } from "@/features/auth";
import {
  libraryHandlers,
  resetLibraryStore,
  templateToan6,
} from "@/features/library/__tests__/library-handlers";
import { API_URL, listMeta, ok } from "@/test/msw/handlers";
import { server } from "@/test/msw/server";
import { renderWithProviders, signInAs, testPrimaryTeacher } from "@/test/utils";

import { CourseDialog } from "../components/course-dialog";
import { coursesHandlers, courseToan6, resetCoursesStore } from "./courses-handlers";

/** 25 templates other than the course's own, so a few sit past the first page. */
const templates = Array.from({ length: 25 }, (_, index) => {
  const n = String(index + 1).padStart(2, "0");
  return {
    ...templateToan6,
    id: `80000000-0000-4000-8000-0000000002${n}`,
    code: `MAU${n}`,
    name: `Mẫu ${n}`,
  };
});

let queries: (string | null)[] = [];

function renderDialog() {
  return renderWithProviders(
    <CourseDialog
      open
      onOpenChange={vi.fn()}
      mode="edit"
      course={courseToan6}
      onDeleted={vi.fn()}
    />,
  );
}

beforeEach(() => {
  resetCoursesStore();
  resetLibraryStore();
  queries = [];
  server.use(...coursesHandlers, ...libraryHandlers);
  // Registered last so it takes precedence over the library list handler.
  server.use(
    http.get(`${API_URL}/library/templates`, ({ request }) => {
      const params = new URL(request.url).searchParams;
      queries.push(params.get("q"));
      const q = (params.get("q") ?? "").toLowerCase();
      const perPage = Number(params.get("per_page") ?? 20);
      const matches = templates.filter((t) => q === "" || t.name.toLowerCase().includes(q));
      return HttpResponse.json(ok(matches.slice(0, perPage), listMeta(matches.length, 1, perPage)));
    }),
  );
  signInAs(testPrimaryTeacher);
});

afterEach(() => {
  useAuthStore.getState().clearSession();
});

describe("CourseDialog template picker", () => {
  it("shows the stored template even when it is not among the results", async () => {
    const user = userEvent.setup();
    renderDialog();
    const dialog = await screen.findByRole("dialog", { name: "Sửa khóa học" });
    const picker = await within(dialog).findByRole("combobox", { name: "Chương trình mẫu" });
    expect(picker).toHaveTextContent("Toán 6 cơ bản");
    expect(queries).toHaveLength(0);

    await user.click(picker);
    const listbox = await screen.findByRole("listbox");
    await within(listbox).findByRole("option", { name: /Mẫu 01/ });
    expect(within(listbox).getByRole("option", { name: "— Chưa gắn —" })).toBeInTheDocument();
    expect(within(listbox).queryByRole("option", { name: /Toán 6/ })).not.toBeInTheDocument();
    expect(picker).toHaveTextContent("Toán 6 cơ bản");
  });

  it("searches on the server and keeps a pick from past the first page", async () => {
    const user = userEvent.setup();
    renderDialog();
    const dialog = await screen.findByRole("dialog", { name: "Sửa khóa học" });
    const picker = await within(dialog).findByRole("combobox", { name: "Chương trình mẫu" });

    await user.click(picker);
    const listbox = await screen.findByRole("listbox");
    await within(listbox).findByRole("option", { name: /Mẫu 01/ });
    expect(within(listbox).queryByRole("option", { name: /Mẫu 24/ })).not.toBeInTheDocument();

    await user.type(screen.getByRole("searchbox", { name: "Tìm chương trình" }), "24");
    await waitFor(() => expect(queries.at(-1)).toBe("24"));
    const match = await within(listbox).findByRole("option", { name: /Mẫu 24/ });
    // A search narrows the results, so the "— Chưa gắn —" lead row steps aside.
    expect(within(listbox).queryByRole("option", { name: "— Chưa gắn —" })).not.toBeInTheDocument();
    await user.click(match);

    await waitFor(() => expect(picker).toHaveTextContent("Mẫu 24"));
  });
});

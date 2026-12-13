import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { API_URL, listMeta, ok } from "@/test/msw/handlers";
import { server } from "@/test/msw/server";
import { renderWithProviders } from "@/test/utils";
import { mockViewport } from "@/test/viewport";

import { CoursePickerList } from "../components/course-picker-list";
import type { Course } from "../schemas/courses-schemas";
import type { Stage } from "../schemas/paths-schemas";
import { courseToan6 } from "./courses-handlers";

/** 25 active courses, so the last five sit past the picker's first page. */
const catalog: Course[] = Array.from({ length: 25 }, (_, index) => {
  const n = String(index + 1).padStart(2, "0");
  return {
    ...courseToan6,
    id: `90000000-0000-4000-8000-0000000001${n}`,
    code: `KH-${n}`,
    name: `Khóa ${n}`,
  };
});

let requests: URLSearchParams[] = [];

function stageHolding(courses: { id: string; name: string }[]): Stage {
  return {
    id: "stage-1",
    position: 1,
    name: "Nền tảng",
    goal: null,
    courses: courses.map((course, index) => ({
      id: course.id,
      code: `HELD${index}`,
      name: course.name,
      status: "active" as const,
      position: index + 1,
    })),
  };
}

function renderPicker(stage: Stage, onChange = vi.fn(), stageNoun = "chặng") {
  renderWithProviders(
    <CoursePickerList stage={stage} onChange={onChange} disabled={false} stageNoun={stageNoun} />,
  );
  return onChange;
}

beforeEach(() => {
  mockViewport(1024);
  requests = [];
  server.use(
    http.get(`${API_URL}/courses`, ({ request }) => {
      const params = new URL(request.url).searchParams;
      requests.push(params);
      const q = (params.get("q") ?? "").toLowerCase();
      const perPage = Number(params.get("per_page") ?? 20);
      const page = Number(params.get("page") ?? 1);
      const matches = catalog.filter((course) => q === "" || course.name.toLowerCase().includes(q));
      const items = matches.slice((page - 1) * perPage, page * perPage);
      return HttpResponse.json(ok(items, listMeta(matches.length, page, perPage)));
    }),
  );
});

describe("CoursePickerList", () => {
  it("fetches only once opened and lists a held course as added instead of hiding it", async () => {
    const user = userEvent.setup();
    const onChange = renderPicker(stageHolding([catalog[1]!]));
    expect(requests).toHaveLength(0);

    await user.click(screen.getByRole("combobox", { name: "Thêm khóa học vào Nền tảng" }));
    const listbox = await screen.findByRole("listbox");
    const held = await within(listbox).findByRole("option", { name: /Khóa 02/ });
    expect(held).toHaveTextContent("Đã thêm");
    expect(held).toHaveAttribute("aria-disabled", "true");
    expect(requests[0]?.get("status")).toBe("active");
    expect(requests[0]?.get("per_page")).toBe("20");
    expect(screen.getByText(/20 \/ 25/)).toBeInTheDocument();

    await user.click(within(listbox).getByRole("option", { name: /Khóa 01/ }));
    expect(onChange).toHaveBeenCalledWith([catalog[1]!.id, catalog[0]!.id]);
    expect(screen.queryByText(/tối đa/)).not.toBeInTheDocument();
  });

  it("searches the server and picks a course past the first page", async () => {
    const user = userEvent.setup();
    const onChange = renderPicker(stageHolding([]));

    await user.click(screen.getByRole("combobox", { name: "Thêm khóa học vào Nền tảng" }));
    const listbox = await screen.findByRole("listbox");
    await within(listbox).findByRole("option", { name: /Khóa 01/ });
    expect(within(listbox).queryByRole("option", { name: /Khóa 24/ })).not.toBeInTheDocument();

    await user.type(screen.getByRole("searchbox", { name: "Tìm khóa học" }), "24");
    await waitFor(() => expect(requests.at(-1)?.get("q")).toBe("24"));
    await user.click(await within(listbox).findByRole("option", { name: /Khóa 24/ }));
    expect(onChange).toHaveBeenCalledWith([catalog[23]!.id]);
  });

  it("closes the picker at the cap and names the stage the way the caller does", () => {
    renderPicker(stageHolding(catalog.slice(0, 20)), vi.fn(), "giai đoạn");

    expect(screen.getByRole("combobox", { name: "Thêm khóa học vào Nền tảng" })).toBeDisabled();
    expect(screen.getByText("Mỗi giai đoạn tối đa 20 khóa học.")).toBeInTheDocument();
    expect(requests).toHaveLength(0);
  });
});

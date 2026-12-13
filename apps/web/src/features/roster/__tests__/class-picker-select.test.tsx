import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { API_URL, fail, listMeta, makeClass, ok } from "@/test/msw/handlers";
import { server } from "@/test/msw/server";
import { pickOption } from "@/test/pick-option";
import { renderWithProviders } from "@/test/utils";
import { mockViewport } from "@/test/viewport";

import { ClassPickerSelect } from "../components/class-picker-select";

/** Class `n`'s id: a uuid ending in n. */
const cid = (n: number) => `93000000-0000-4000-8000-${String(n).padStart(12, "0")}`;

/** 45 active classes, "Lớp 01" … "Lớp 45". */
const classes = Array.from({ length: 45 }, (_, index) =>
  makeClass({ id: cid(index + 1), name: `Lớp ${String(index + 1).padStart(2, "0")}` }),
);

/** Serves `GET /classes` like the API: `q` on the name, then the requested page. */
function serveClasses() {
  const seen: URLSearchParams[] = [];
  server.use(
    http.get(`${API_URL}/classes`, ({ request }) => {
      const params = new URL(request.url).searchParams;
      seen.push(params);
      const q = params.get("q")?.toLowerCase() ?? "";
      const perPage = Number(params.get("per_page") ?? 20);
      const matches = classes.filter((klass) => klass.name.toLowerCase().includes(q));
      return HttpResponse.json(ok(matches.slice(0, perPage), listMeta(matches.length, 1, perPage)));
    }),
    http.get(`${API_URL}/classes/:id`, ({ params }) => {
      const klass = classes.find((row) => row.id === params.id);
      return klass
        ? HttpResponse.json(ok(klass))
        : HttpResponse.json(fail("NOT_FOUND", "not found"), { status: 404 });
    }),
  );
  return seen;
}

function renderPicker(props: Partial<Parameters<typeof ClassPickerSelect>[0]> = {}) {
  const onSelect = vi.fn();
  renderWithProviders(
    <ClassPickerSelect
      params={{ status: "active" }}
      selectedId={cid(1)}
      onSelect={onSelect}
      {...props}
    />,
  );
  return { onSelect };
}

describe("ClassPickerSelect", () => {
  beforeEach(() => mockViewport(1280));

  it("shows the first page with a capped-total footer and reports a picked class", async () => {
    const user = userEvent.setup();
    const seen = serveClasses();
    const { onSelect } = renderPicker();

    const trigger = await screen.findByRole("combobox", { name: "Lớp Lớp 01" });
    expect(seen[0]?.get("per_page")).toBe("20");
    expect(seen[0]?.get("status")).toBe("active");

    await user.click(trigger);
    const listbox = await screen.findByRole("listbox", { name: "Chọn lớp" });
    expect(within(listbox).getAllByRole("option")).toHaveLength(20);
    expect(screen.getByText("Hiển thị 20 / 45 — gõ để thu hẹp")).toBeInTheDocument();
    await user.keyboard("{Escape}");

    await pickOption(user, screen, "Lớp Lớp 01", "Lớp 02");
    expect(onSelect).toHaveBeenCalledWith(cid(2));
  });

  it("searches the server to reach a class past the first page", async () => {
    const user = userEvent.setup();
    const seen = serveClasses();
    const { onSelect } = renderPicker();

    await user.click(await screen.findByRole("combobox", { name: "Lớp Lớp 01" }));
    await user.type(await screen.findByRole("searchbox", { name: "Tìm lớp" }), "43");
    const option = await screen.findByRole("option", { name: "Lớp 43" });
    expect(seen.at(-1)?.get("q")).toBe("43");
    expect(screen.queryByText(/gõ để thu hẹp/)).not.toBeInTheDocument();

    await user.click(option);
    expect(onSelect).toHaveBeenCalledWith(cid(43));
  });

  it("names a selected class outside the first page from its detail", async () => {
    serveClasses();
    renderPicker({ selectedId: cid(40) });

    expect(await screen.findByRole("combobox", { name: "Lớp Lớp 40" })).toHaveAttribute(
      "data-value",
      cid(40),
    );
  });

  it("keeps the placeholder for a selected id the server cannot find", async () => {
    serveClasses();
    renderPicker({ selectedId: cid(99) });

    const trigger = await screen.findByRole("combobox", { name: "Lớp Chọn lớp" });
    expect(trigger).toHaveAttribute("data-placeholder");
  });

  it("renders the empty label instead of a select when the filters match nothing", async () => {
    server.use(http.get(`${API_URL}/classes`, () => HttpResponse.json(ok([], listMeta(0)))));
    renderPicker({ emptyLabel: "Không có lớp nào khớp bộ lọc." });

    expect(await screen.findByText("Không có lớp nào khớp bộ lọc.")).toBeInTheDocument();
    expect(screen.queryByRole("combobox")).not.toBeInTheDocument();
  });

  it("keeps the select open with an empty note when its own search matches nothing", async () => {
    const user = userEvent.setup();
    serveClasses();
    renderPicker();

    await user.click(await screen.findByRole("combobox", { name: "Lớp Lớp 01" }));
    await user.type(await screen.findByRole("searchbox", { name: "Tìm lớp" }), "zzz");
    expect(await screen.findByText('Không có lớp nào khớp "zzz"')).toBeInTheDocument();
    await waitFor(() => expect(screen.queryByText("Đang tìm…")).not.toBeInTheDocument());
    expect(screen.getByRole("listbox", { name: "Chọn lớp" })).toBeInTheDocument();
  });
});

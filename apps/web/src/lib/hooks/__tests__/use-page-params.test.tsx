import { act, render } from "@testing-library/react";
import { useState } from "react";
import { createMemoryRouter, RouterProvider } from "react-router";
import { describe, expect, it } from "vitest";

import type { Meta } from "@/lib/api/envelope";

import {
  paginateLocal,
  parsePage,
  parsePerPage,
  useClampPage,
  usePageParams,
  withFirstPage,
  type PageParams,
} from "../use-page-params";

function mountAt(url: string) {
  const state: { current: PageParams | null; setMeta: (meta: Meta) => void } = {
    current: null,
    setMeta: () => undefined,
  };
  function Probe() {
    const [meta, setMeta] = useState<Meta | undefined>(undefined);
    const params = usePageParams();
    useClampPage(meta, params.setPage);
    state.current = params;
    state.setMeta = setMeta;
    return null;
  }
  const router = createMemoryRouter([{ path: "/", element: <Probe /> }], {
    initialEntries: [url],
  });
  render(<RouterProvider router={router} />);
  const rerender = (meta: Meta) => state.setMeta(meta);
  return { state, router, rerender };
}

const search = (router: ReturnType<typeof createMemoryRouter>) => router.state.location.search;

describe("parsePage / parsePerPage", () => {
  it.each([
    [null, 1],
    ["", 1],
    ["garbage", 1],
    ["0", 1],
    ["-1", 1],
    ["2.5", 1],
    ["3", 3],
    ["37", 37],
  ])("page %j reads as %d", (raw, want) => {
    expect(parsePage(raw)).toBe(want);
  });

  it.each([
    [null, 20],
    ["garbage", 20],
    ["37", 20],
    ["0", 20],
    ["20", 20],
    ["50", 50],
    ["100", 100],
    ["1000", 20],
  ])("per_page %j reads as %d", (raw, want) => {
    expect(parsePerPage(raw)).toBe(want);
  });
});

describe("withFirstPage", () => {
  it("drops page and keeps the other params", () => {
    const next = withFirstPage(new URLSearchParams("q=an&page=3&per_page=50"));
    expect(next.toString()).toBe("q=an&per_page=50");
  });
});

describe("usePageParams", () => {
  it("reads the URL and falls back to defaults for invalid values", () => {
    const { state } = mountAt("/?page=-1&per_page=37");
    expect(state.current?.page).toBe(1);
    expect(state.current?.perPage).toBe(20);
  });

  it("drops defaults from the URL and keeps other params", () => {
    const { state, router } = mountAt("/?view=active&page=2");
    act(() => state.current?.setPage(3));
    expect(search(router)).toBe("?view=active&page=3");
    act(() => state.current?.setPage(1));
    expect(search(router)).toBe("?view=active");
  });

  it("pushes history on a page change so Back returns to the previous page", () => {
    const { state, router } = mountAt("/?page=2");
    act(() => state.current?.setPage(3));
    expect(search(router)).toBe("?page=3");
    act(() => {
      void router.navigate(-1);
    });
    expect(search(router)).toBe("?page=2");
  });

  it("returns to page 1 when the size changes, and drops the default size", () => {
    const { state, router } = mountAt("/?q=a&page=4");
    act(() => state.current?.setPerPage(50));
    expect(search(router)).toBe("?q=a&per_page=50");
    expect(state.current?.page).toBe(1);
    expect(state.current?.perPage).toBe(50);
    act(() => state.current?.setPerPage(20));
    expect(search(router)).toBe("?q=a");
  });
});

describe("useClampPage", () => {
  it("replaces a page past the end with the last page", () => {
    const { router, rerender } = mountAt("/?page=7");
    act(() => rerender({ page: 7, per_page: 20, total: 45, total_pages: 3 }));
    expect(search(router)).toBe("?page=3");
    expect(router.state.historyAction).toBe("REPLACE");
  });

  it("leaves an in-range page and an empty list alone", () => {
    const { router, rerender } = mountAt("/?page=2");
    act(() => rerender({ page: 2, per_page: 20, total: 45, total_pages: 3 }));
    expect(search(router)).toBe("?page=2");
    act(() => rerender({ page: 2, per_page: 20, total: 0, total_pages: 0 }));
    expect(search(router)).toBe("?page=2");
  });
});

describe("paginateLocal", () => {
  const items = Array.from({ length: 45 }, (_, i) => i + 1);

  it("slices the page and builds the same meta a server page has", () => {
    const page = paginateLocal(items, 3, 20);
    expect(page.items).toEqual([41, 42, 43, 44, 45]);
    expect(page.meta).toEqual({ page: 3, per_page: 20, total: 45, total_pages: 3 });
  });

  it("yields no rows past the end and zero pages for an empty list", () => {
    expect(paginateLocal(items, 4, 20).items).toEqual([]);
    expect(paginateLocal([], 1, 20).meta).toEqual({
      page: 1,
      per_page: 20,
      total: 0,
      total_pages: 0,
    });
  });
});

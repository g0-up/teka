import { act, renderHook } from "@testing-library/react";
import type { ReactNode } from "react";
import { MemoryRouter, useLocation } from "react-router";
import { describe, expect, it } from "vitest";

import { useClassPickerFilters } from "../hooks/use-class-picker-filters";

function renderFilters(route: string, options?: Parameters<typeof useClassPickerFilters>[0]) {
  const wrapper = ({ children }: { children: ReactNode }) => (
    <MemoryRouter initialEntries={[route]}>{children}</MemoryRouter>
  );
  return renderHook(() => ({ filters: useClassPickerFilters(options), location: useLocation() }), {
    wrapper,
  });
}

describe("useClassPickerFilters", () => {
  it("reads class_q, weekday and shift into API params", () => {
    const { result } = renderFilters("/sessions?class_q=ly&weekday=4&shift=evening");

    expect(result.current.filters).toMatchObject({
      q: "ly",
      weekday: "4",
      shift: "evening",
      active: true,
      params: { q: "ly", weekday: 4, shift: "evening" },
    });
  });

  it("ignores the page's own q and malformed weekday / shift values", () => {
    const { result } = renderFilters("/students?q=an&weekday=9&shift=night");

    expect(result.current.filters).toMatchObject({
      q: "",
      weekday: "",
      shift: "",
      active: false,
      params: {},
    });
  });

  it("writes only its own keys and drops a cleared one", () => {
    const { result } = renderFilters(
      "/students?tab=by-class&class_id=c1&q=an&class_q=ly&weekday=4",
    );

    act(() => result.current.filters.set({ q: "", shift: "morning" }));

    const search = new URLSearchParams(result.current.location.search);
    expect(search.get("class_q")).toBeNull();
    expect(search.get("weekday")).toBe("4");
    expect(search.get("shift")).toBe("morning");
    expect(search.get("tab")).toBe("by-class");
    expect(search.get("class_id")).toBe("c1");
    expect(search.get("q")).toBe("an");
  });

  it("keeps the page by default", () => {
    const { result } = renderFilters("/sessions?page=3");

    act(() => result.current.filters.set({ shift: "morning" }));

    const search = new URLSearchParams(result.current.location.search);
    expect(search.get("shift")).toBe("morning");
    expect(search.get("page")).toBe("3");
  });

  it("drops the page in the same write when asked to", () => {
    const { result } = renderFilters("/students?tab=by-class&class_id=c1&page=3&per_page=50", {
      resetPage: true,
    });

    act(() => result.current.filters.set({ q: "ly" }));

    const search = new URLSearchParams(result.current.location.search);
    expect(search.get("class_q")).toBe("ly");
    expect(search.get("page")).toBeNull();
    expect(search.get("per_page")).toBe("50");
    expect(search.get("class_id")).toBe("c1");
  });
});

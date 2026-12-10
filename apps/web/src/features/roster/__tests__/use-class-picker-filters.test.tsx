import { act, renderHook } from "@testing-library/react";
import type { ReactNode } from "react";
import { MemoryRouter, useLocation } from "react-router";
import { describe, expect, it } from "vitest";

import { useClassPickerFilters } from "../hooks/use-class-picker-filters";

function renderFilters(route: string) {
  const wrapper = ({ children }: { children: ReactNode }) => (
    <MemoryRouter initialEntries={[route]}>{children}</MemoryRouter>
  );
  return renderHook(() => ({ filters: useClassPickerFilters(), location: useLocation() }), {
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
});

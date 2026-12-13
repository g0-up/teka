import { act, render, renderHook } from "@testing-library/react";
import { createMemoryRouter, RouterProvider, useSearchParams } from "react-router";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { usePageParams, withFirstPage } from "../use-page-params";
import { useSearch } from "../use-search";

describe("useSearch", () => {
  beforeEach(() => vi.useFakeTimers());
  afterEach(() => vi.useRealTimers());

  it("commits the trimmed text after 300 ms and reports it once", () => {
    const onCommit = vi.fn();
    const { result } = renderHook(() => useSearch("", onCommit));
    act(() => result.current.setQuery("  an "));
    expect(result.current.q).toBe("");
    act(() => {
      vi.advanceTimersByTime(300);
    });
    expect(result.current.q).toBe("an");
    expect(onCommit).toHaveBeenCalledExactlyOnceWith("an");
  });

  it("does not report on mount or when only whitespace changed", () => {
    const onCommit = vi.fn();
    const { result } = renderHook(() => useSearch("an", onCommit));
    act(() => {
      vi.advanceTimersByTime(300);
    });
    act(() => result.current.setQuery("an "));
    act(() => {
      vi.advanceTimersByTime(300);
    });
    expect(onCommit).not.toHaveBeenCalled();
  });

  it("never renders the committed text with the page it replaces", async () => {
    const seen: string[] = [];
    let setQuery: (value: string) => void = () => undefined;
    function Probe() {
      const { page } = usePageParams();
      const [, setSearchParams] = useSearchParams();
      const search = useSearch("", () => {
        setSearchParams((prev) => withFirstPage(new URLSearchParams(prev)));
      });
      setQuery = search.setQuery;
      seen.push(`${search.q}@${page}`);
      return null;
    }
    const router = createMemoryRouter([{ path: "/", element: <Probe /> }], {
      initialEntries: ["/?page=2"],
    });
    render(<RouterProvider router={router} />);

    act(() => setQuery("an"));
    await act(async () => {
      vi.advanceTimersByTime(300);
      await vi.runAllTimersAsync();
    });

    expect(seen.at(-1)).toBe("an@1");
    expect(seen).not.toContain("an@2");
  });
});

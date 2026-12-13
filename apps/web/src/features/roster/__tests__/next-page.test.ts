import { describe, expect, it } from "vitest";

import { keepWhileSearching } from "../hooks/next-page";

const rows = { items: ["previous rows"] };

describe("keepWhileSearching", () => {
  it("keeps the previous rows while only the search text changes", () => {
    const placeholder = keepWhileSearching({ query: "an", per_page: 20 });
    expect(placeholder(rows, { queryKey: ["list", { query: "a", per_page: 20 }] })).toBe(rows);
  });

  it("keeps the previous rows while only the page or page size changes", () => {
    const placeholder = keepWhileSearching({ query: "", class_id: "c1", page: 2, per_page: 50 });
    expect(
      placeholder(rows, {
        queryKey: ["list", { query: "", class_id: "c1", page: 1, per_page: 20 }],
      }),
    ).toBe(rows);
  });

  it("keeps the previous rows when the first page drops its page param", () => {
    const placeholder = keepWhileSearching({ query: "", page: undefined, per_page: 20 });
    expect(placeholder(rows, { queryKey: ["list", { query: "", page: 3, per_page: 20 }] })).toBe(
      rows,
    );
  });

  it("starts blank when the list itself changes", () => {
    const placeholder = keepWhileSearching({ query: "", unenrolled: true, page: 1, per_page: 20 });
    expect(
      placeholder(rows, { queryKey: ["list", { query: "", page: 1, per_page: 20 }] }),
    ).toBeUndefined();
  });

  it("starts blank when the class changes, even on the same page", () => {
    const placeholder = keepWhileSearching({ query: "", class_id: "c2", page: 2 });
    expect(
      placeholder(rows, { queryKey: ["list", { query: "", class_id: "c1", page: 2 }] }),
    ).toBeUndefined();
  });

  it("starts blank with no previous query", () => {
    expect(keepWhileSearching({ query: "" })(rows, undefined)).toBeUndefined();
  });
});

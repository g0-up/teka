import { render, screen } from "@testing-library/react";
import { MemoryRouter } from "react-router";
import { describe, expect, it } from "vitest";

import { HvPageHeader } from "@/components/hv";
import type { HvPageHeaderProps } from "@/components/hv";

function renderHeader(props: HvPageHeaderProps, state?: unknown) {
  return render(
    <MemoryRouter initialEntries={[{ pathname: "/courses/c-1", state }]}>
      <HvPageHeader {...props} />
    </MemoryRouter>,
  );
}

describe("HvPageHeader", () => {
  it("renders the title as the single h1 with subtitle, meta and actions", () => {
    renderHeader({
      title: "Khoá học",
      description: "Danh sách khoá học của trung tâm",
      meta: <span>Đang mở</span>,
      actions: <button type="button">Tạo khoá học</button>,
    });

    expect(screen.getAllByRole("heading", { level: 1 })).toHaveLength(1);
    expect(screen.getByRole("heading", { level: 1, name: "Khoá học" })).toBeInTheDocument();
    expect(screen.getByText("Danh sách khoá học của trung tâm")).toHaveClass("text-ink-500");
    expect(screen.getByText("Đang mở")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Tạo khoá học" })).toBeInTheDocument();
  });

  it("sizes the h1 by page level", () => {
    const { rerender } = renderHeader({ title: "Trang" });
    const heading = screen.getByRole("heading", { level: 1 });
    expect(heading).toHaveClass("font-display", "font-extrabold", "text-ink-900");
    expect(heading).toHaveClass("text-[length:var(--text-h1-page,26px)]");

    rerender(
      <MemoryRouter>
        <HvPageHeader title="Chi tiết" level="detail" />
      </MemoryRouter>,
    );
    expect(screen.getByRole("heading", { level: 1 })).toHaveClass(
      "text-[length:var(--text-h1-detail,22px)]",
    );
  });

  it("renders neither a back link nor an actions slot when not given", () => {
    renderHeader({ title: "Trang" });

    expect(screen.queryByRole("link")).not.toBeInTheDocument();
    expect(screen.queryByRole("button")).not.toBeInTheDocument();
  });

  it("renders a named back link with a 44px target to the fallback destination", () => {
    renderHeader({
      title: "Toán 1",
      level: "detail",
      back: { to: "/courses", label: "Quay lại danh sách khoá học" },
    });

    const link = screen.getByRole("link", { name: "Quay lại danh sách khoá học" });
    expect(link).toHaveAttribute("href", "/courses");
    expect(link).toHaveClass("min-h-[44px]");
  });

  it("returns to the in-app path the page was opened from", () => {
    renderHeader(
      {
        title: "Toán 1",
        level: "detail",
        back: { to: "/courses", label: "Quay lại danh sách khoá học" },
      },
      { from: "/courses?status=active&q=to%C3%A1n" },
    );

    expect(screen.getByRole("link", { name: "Quay lại danh sách khoá học" })).toHaveAttribute(
      "href",
      "/courses?status=active&q=to%C3%A1n",
    );
  });

  it.each([
    ["a protocol-relative URL", "//evil.example"],
    ["a backslash host", "/\\evil.example"],
    ["a tab before a second slash", "/\t/evil.example"],
    ["an absolute URL", "https://evil.example/"],
    ["a relative path", "courses"],
    ["a non-string value", 42],
  ])("ignores %s in state.from", (_label, from) => {
    renderHeader(
      { title: "Toán 1", back: { to: "/courses", label: "Quay lại danh sách khoá học" } },
      { from },
    );

    expect(screen.getByRole("link", { name: "Quay lại danh sách khoá học" })).toHaveAttribute(
      "href",
      "/courses",
    );
  });

  it("renders the back link only for state.from when there is no fallback", () => {
    const back = { label: "Quay lại" };
    const { unmount } = renderHeader({ title: "Học sinh A", back });
    expect(screen.queryByRole("link")).not.toBeInTheDocument();
    unmount();

    renderHeader({ title: "Học sinh A", back }, { from: "/classes/k-1?tab=students" });
    expect(screen.getByRole("link", { name: "Quay lại" })).toHaveAttribute(
      "href",
      "/classes/k-1?tab=students",
    );
  });
});

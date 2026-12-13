import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { HvPagination, pageWindow } from "@/components/hv";
import type { Meta } from "@/lib/api/envelope";
import { pickOption } from "@/test/pick-option";
import { mockViewport } from "@/test/viewport";

function renderPager(meta: Meta) {
  const onPageChange = vi.fn();
  const onPerPageChange = vi.fn();
  const view = render(
    <HvPagination
      meta={meta}
      label="lớp học"
      onPageChange={onPageChange}
      onPerPageChange={onPerPageChange}
    />,
  );
  return { ...view, onPageChange, onPerPageChange };
}

describe("pageWindow", () => {
  it.each([
    [1, 1, [1]],
    [1, 2, [1, 2]],
    [4, 7, [1, 2, 3, 4, 5, 6, 7]],
    [1, 7, [1, 2, "ellipsis-end", 7]],
    [7, 7, [1, "ellipsis-start", 6, 7]],
    [25, 50, [1, "ellipsis-start", 24, 25, 26, "ellipsis-end", 50]],
    [3, 50, [1, 2, 3, 4, "ellipsis-end", 50]],
  ])("page %d of %d", (current, total, want) => {
    expect(pageWindow(current, total)).toEqual(want);
  });
});

describe("HvPagination", () => {
  beforeEach(() => mockViewport(1280));

  it("shows the range and marks the current page", () => {
    renderPager({ page: 2, per_page: 20, total: 134, total_pages: 7 });
    expect(screen.getByText("Hiển thị 21–40 / 134")).toBeInTheDocument();
    const nav = screen.getByRole("navigation", { name: "Phân trang lớp học" });
    expect(within(nav).getByRole("button", { name: "Trang 2" })).toHaveAttribute(
      "aria-current",
      "page",
    );
    expect(within(nav).getByRole("button", { name: "Trang 1" })).not.toHaveAttribute(
      "aria-current",
    );
  });

  it("stays visible for a single page with both ends disabled", () => {
    renderPager({ page: 1, per_page: 20, total: 12, total_pages: 1 });
    expect(screen.getByText("Hiển thị 1–12 / 12")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Trước" })).toHaveAttribute("aria-disabled", "true");
    expect(screen.getByRole("button", { name: "Sau" })).toHaveAttribute("aria-disabled", "true");
    expect(screen.getByRole("combobox", { name: /Số dòng/ })).toBeInTheDocument();
  });

  it("keeps focus on Sau when it reaches the last page, and ignores it there", async () => {
    const user = userEvent.setup();
    const { onPageChange, rerender } = renderPager({
      page: 6,
      per_page: 20,
      total: 134,
      total_pages: 7,
    });
    const next = screen.getByRole("button", { name: "Sau" });
    await user.click(next);
    expect(onPageChange).toHaveBeenLastCalledWith(7);

    rerender(
      <HvPagination
        meta={{ page: 7, per_page: 20, total: 134, total_pages: 7 }}
        label="lớp học"
        onPageChange={onPageChange}
        onPerPageChange={vi.fn()}
      />,
    );
    expect(next).toHaveAttribute("aria-disabled", "true");
    expect(next).toHaveFocus();
    await user.keyboard("{Enter}");
    expect(onPageChange).toHaveBeenCalledTimes(1);
  });

  it("renders nothing for an empty list", () => {
    const { container } = renderPager({ page: 1, per_page: 20, total: 0, total_pages: 0 });
    expect(container).toBeEmptyDOMElement();
  });

  it("reports page and size changes", async () => {
    const user = userEvent.setup();
    const { onPageChange, onPerPageChange } = renderPager({
      page: 2,
      per_page: 20,
      total: 134,
      total_pages: 7,
    });
    await user.click(screen.getByRole("button", { name: "Sau" }));
    expect(onPageChange).toHaveBeenLastCalledWith(3);
    await user.click(screen.getByRole("button", { name: "Trước" }));
    expect(onPageChange).toHaveBeenLastCalledWith(1);
    await user.click(screen.getByRole("button", { name: "Trang 7" }));
    expect(onPageChange).toHaveBeenLastCalledWith(7);
    await pickOption(user, screen, /Số dòng/, "50");
    expect(onPerPageChange).toHaveBeenCalledWith(50);
  });

  it("does not report a click on the current page", async () => {
    const user = userEvent.setup();
    const { onPageChange } = renderPager({ page: 2, per_page: 20, total: 134, total_pages: 7 });
    await user.click(screen.getByRole("button", { name: "Trang 2" }));
    expect(onPageChange).not.toHaveBeenCalled();
  });
});

import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";

import { StatusFilterBar, type StatusFilterOption } from "../components/status-filter-bar";

type Filter = "all" | "draft" | "active";

const options: readonly StatusFilterOption<Filter>[] = [
  { value: "all", label: "Tất cả" },
  { value: "draft", label: "Nháp" },
  { value: "active", label: "Đang hoạt động" },
];

const counts = { all: 3, draft: 1, active: 2 };

describe("StatusFilterBar", () => {
  it("names each option with the number of rows it would list", () => {
    render(
      <StatusFilterBar options={options} value="all" onValueChange={vi.fn()} counts={counts} />,
    );

    const group = screen.getByRole("radiogroup", { name: "Lọc theo trạng thái" });
    expect(group).toBeInTheDocument();
    expect(screen.getByRole("radio", { name: "Tất cả 3" })).toHaveAttribute("aria-checked", "true");
    expect(screen.getByRole("radio", { name: "Nháp 1" })).toHaveAttribute("aria-checked", "false");
    expect(screen.getByRole("radio", { name: "Đang hoạt động 2" })).toBeInTheDocument();
  });

  it("leaves a count out until it is loaded", () => {
    render(
      <StatusFilterBar
        options={options}
        value="all"
        onValueChange={vi.fn()}
        counts={{ all: undefined, draft: 0 }}
      />,
    );

    expect(screen.getByRole("radio", { name: "Tất cả" })).toBeInTheDocument();
    expect(screen.getByRole("radio", { name: "Nháp 0" })).toBeInTheDocument();
    expect(screen.getByRole("radio", { name: "Đang hoạt động" })).toBeInTheDocument();
  });

  it("reports the picked option", async () => {
    const user = userEvent.setup();
    const onValueChange = vi.fn();
    render(
      <StatusFilterBar
        options={options}
        value="all"
        onValueChange={onValueChange}
        counts={counts}
      />,
    );

    await user.click(screen.getByRole("radio", { name: "Đang hoạt động 2" }));
    expect(onValueChange).toHaveBeenLastCalledWith("active");
  });
});

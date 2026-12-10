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

const rows = [{ status: "draft" }, { status: "active" }, { status: "active" }];

describe("StatusFilterBar", () => {
  it("names each option with the number of loaded rows it would show", () => {
    render(<StatusFilterBar options={options} value="all" onValueChange={vi.fn()} rows={rows} />);

    const group = screen.getByRole("radiogroup", { name: "Lọc theo trạng thái" });
    expect(group).toBeInTheDocument();
    expect(screen.getByRole("radio", { name: "Tất cả 3" })).toHaveAttribute("aria-checked", "true");
    expect(screen.getByRole("radio", { name: "Nháp 1" })).toHaveAttribute("aria-checked", "false");
    expect(screen.getByRole("radio", { name: "Đang hoạt động 2" })).toBeInTheDocument();
  });

  it("leaves the counts out until the rows are loaded", () => {
    render(
      <StatusFilterBar options={options} value="all" onValueChange={vi.fn()} rows={undefined} />,
    );

    expect(screen.getByRole("radio", { name: "Tất cả" })).toBeInTheDocument();
    expect(screen.getByRole("radio", { name: "Nháp" })).toBeInTheDocument();
  });

  it("reports the picked option", async () => {
    const user = userEvent.setup();
    const onValueChange = vi.fn();
    render(
      <StatusFilterBar options={options} value="all" onValueChange={onValueChange} rows={rows} />,
    );

    await user.click(screen.getByRole("radio", { name: "Đang hoạt động 2" }));
    expect(onValueChange).toHaveBeenLastCalledWith("active");
  });
});

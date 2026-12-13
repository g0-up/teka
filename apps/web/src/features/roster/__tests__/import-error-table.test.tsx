import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it } from "vitest";

import { ImportErrorTable } from "../components/import-error-table";
import type { ImportErrorsPayload } from "../schemas/import-schemas";

function payloadWith(count: number, sheet = "Học sinh"): ImportErrorsPayload {
  return {
    errors: Array.from({ length: count }, (_, index) => ({
      sheet,
      line: index + 2,
      column: "SĐT",
      code: "invalid",
      message: `Lỗi số ${index + 1}`,
    })),
  };
}

function errorRows() {
  // The header row is the first row of the table.
  return within(screen.getByRole("table")).getAllByRole("row").slice(1);
}

describe("ImportErrorTable", () => {
  it("pages 45 defects into three pages, the last holding five", async () => {
    const user = userEvent.setup();
    render(<ImportErrorTable payload={payloadWith(45)} />);

    // The summary still counts every defect, not only the visible page.
    expect(screen.getByText(/File có 45 dòng cần sửa/)).toBeInTheDocument();
    expect(errorRows()).toHaveLength(20);
    expect(screen.getByText("Hiển thị 1–20 / 45")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Trang 3" })).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Trang 4" })).not.toBeInTheDocument();

    await user.click(screen.getByRole("button", { name: "Trang 3" }));

    expect(errorRows()).toHaveLength(5);
    expect(screen.getByText("Hiển thị 41–45 / 45")).toBeInTheDocument();
    expect(screen.getByText("Lỗi số 41")).toBeInTheDocument();
    expect(screen.getByText("Lỗi số 45")).toBeInTheDocument();
    expect(screen.queryByText("Lỗi số 40")).not.toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Sau" })).toHaveAttribute("aria-disabled", "true");
  });

  it("starts a new check result back on page 1", async () => {
    const user = userEvent.setup();
    const { rerender } = render(<ImportErrorTable payload={payloadWith(45)} />);
    await user.click(screen.getByRole("button", { name: "Trang 3" }));
    expect(screen.getByText("Hiển thị 41–45 / 45")).toBeInTheDocument();

    rerender(<ImportErrorTable payload={payloadWith(30, "Lớp")} />);

    expect(screen.getByText("Hiển thị 1–20 / 30")).toBeInTheDocument();
    expect(errorRows()).toHaveLength(20);
    expect(screen.getByText("Lỗi số 1")).toBeInTheDocument();
  });
});

import { screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";

import { renderWithProviders } from "@/test/utils";

import { MonthStepper } from "../components/month-stepper";

describe("MonthStepper", () => {
  it("steps back and forward across a year boundary through named arrow buttons", async () => {
    const user = userEvent.setup();
    const onChange = vi.fn();
    renderWithProviders(<MonthStepper month="2026-01" onChange={onChange} />);

    expect(screen.getByText("Tháng 1/2026")).toBeInTheDocument();

    await user.click(screen.getByRole("button", { name: "Tháng trước" }));
    expect(onChange).toHaveBeenLastCalledWith("2025-12");

    await user.click(screen.getByRole("button", { name: "Tháng sau" }));
    expect(onChange).toHaveBeenLastCalledWith("2026-02");
  });

  it("renders both arrows as 44px kit buttons", () => {
    renderWithProviders(<MonthStepper month="2026-09" onChange={vi.fn()} />);

    for (const name of ["Tháng trước", "Tháng sau"]) {
      const arrow = screen.getByRole("button", { name });
      expect(arrow).toHaveAttribute("data-hv-variant", "outline");
      expect(arrow).toHaveClass("min-h-[44px]", "w-11");
    }
  });
});

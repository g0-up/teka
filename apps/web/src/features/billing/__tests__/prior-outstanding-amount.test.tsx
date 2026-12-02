import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import { PriorOutstandingAmount } from "../components/prior-outstanding-amount";

describe("PriorOutstandingAmount", () => {
  it("shows a debt as the amount owed", () => {
    render(<PriorOutstandingAmount amount={250000} />);
    expect(screen.getByText("250.000 ₫")).toHaveClass("text-coral-600");
  });

  it("shows a credit as money paid ahead, never as a negative debt", () => {
    render(<PriorOutstandingAmount amount={-60000} />);
    const credit = screen.getByText("Dư 60.000 ₫");
    expect(credit).toHaveClass("text-mint-600");
    expect(screen.queryByText(/-60\.000/)).not.toBeInTheDocument();
  });

  it("shows zero without the debt colour", () => {
    render(<PriorOutstandingAmount amount={0} />);
    expect(screen.getByText("0 ₫")).not.toHaveClass("text-coral-600");
  });
});

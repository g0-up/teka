import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useState } from "react";
import { describe, expect, it, vi } from "vitest";

import { MoneyInput, type MoneyInputProps } from "../money-input";

/** Owns the value the way a form does, so typing round-trips through `value`. */
function Controlled({
  initial = 0,
  onChange,
  ...props
}: Partial<MoneyInputProps> & { initial?: number }) {
  const [value, setValue] = useState(initial);
  return (
    <MoneyInput
      aria-label="Số tiền"
      {...props}
      value={value}
      onChange={(next) => {
        setValue(next);
        onChange?.(next);
      }}
    />
  );
}

describe("MoneyInput", () => {
  it("keeps raw digits while typing and groups them on blur", async () => {
    const user = userEvent.setup();
    const onChange = vi.fn();
    render(<Controlled onChange={onChange} />);
    const input = screen.getByRole("textbox", { name: "Số tiền" });

    await user.click(input);
    await user.type(input, "1500000");
    expect(input).toHaveValue("1500000");
    expect(onChange).toHaveBeenLastCalledWith(1500000);

    await user.tab();
    expect(input).toHaveValue("1.500.000");
  });

  it("shows an empty field, not 0, for a zero value", () => {
    render(<MoneyInput aria-label="Số tiền" value={0} onChange={() => undefined} />);
    expect(screen.getByRole("textbox", { name: "Số tiền" })).toHaveValue("");
  });

  it("moves the amount by step with the −/+ buttons", async () => {
    const user = userEvent.setup();
    const onChange = vi.fn();
    render(<MoneyInput aria-label="Số tiền" value={10000} step={5000} onChange={onChange} />);

    await user.click(screen.getByRole("button", { name: "Tăng 5.000 đồng" }));
    expect(onChange).toHaveBeenLastCalledWith(15000);
    await user.click(screen.getByRole("button", { name: "Giảm 5.000 đồng" }));
    expect(onChange).toHaveBeenLastCalledWith(5000);
  });

  it("never steps below zero", async () => {
    const user = userEvent.setup();
    const onChange = vi.fn();
    render(<MoneyInput aria-label="Số tiền" value={2000} step={5000} onChange={onChange} />);

    await user.click(screen.getByRole("button", { name: "Giảm 5.000 đồng" }));
    expect(onChange).toHaveBeenLastCalledWith(0);
  });

  it("renders no step buttons without a step", () => {
    render(<MoneyInput aria-label="Số tiền" value={10000} onChange={() => undefined} />);
    expect(screen.queryByRole("button")).not.toBeInTheDocument();
  });

  it("disables the field and its step buttons", () => {
    render(
      <MoneyInput
        aria-label="Số tiền"
        value={10000}
        step={5000}
        disabled
        onChange={() => undefined}
      />,
    );
    expect(screen.getByRole("textbox", { name: "Số tiền" })).toBeDisabled();
    for (const button of screen.getAllByRole("button")) {
      expect(button).toBeDisabled();
    }
  });

  it("previews the amount in the shared money format", () => {
    render(<MoneyInput aria-label="Số tiền" value={150000} onChange={() => undefined} />);
    expect(screen.getByText(/^150\.000\s₫$/)).toBeInTheDocument();
  });
});

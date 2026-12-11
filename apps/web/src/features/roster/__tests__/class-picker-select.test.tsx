import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { pickOption } from "@/test/pick-option";
import { mockViewport } from "@/test/viewport";

import { ClassPickerSelect } from "../components/class-picker-select";

const twoClasses = [
  { id: "c1", name: "Toán 6A" },
  { id: "c2", name: "Văn 7B" },
];

const sixClasses = [
  ...twoClasses,
  { id: "c3", name: "Lý 8C" },
  { id: "c4", name: "Hoá 9A" },
  { id: "c5", name: "Sinh 6B" },
  { id: "c6", name: "Sử 7A" },
];

describe("ClassPickerSelect", () => {
  beforeEach(() => mockViewport(1280));

  it("names the trigger after the selected class and reports a picked class id", async () => {
    const user = userEvent.setup();
    const onSelect = vi.fn();
    render(<ClassPickerSelect classes={twoClasses} selectedId="c1" onSelect={onSelect} />);

    expect(screen.getByRole("combobox", { name: "Lớp Toán 6A" })).toHaveAttribute(
      "data-value",
      "c1",
    );

    await pickOption(user, screen, "Lớp Toán 6A", "Văn 7B");

    expect(onSelect).toHaveBeenCalledWith("c2");
  });

  it("shows the placeholder when the selected class is not in the list", () => {
    render(<ClassPickerSelect classes={twoClasses} selectedId="gone" onSelect={vi.fn()} />);

    const trigger = screen.getByRole("combobox", { name: "Lớp Chọn lớp" });
    expect(trigger).toHaveAttribute("data-value", "");
    expect(trigger).toHaveAttribute("data-placeholder");
  });

  it("renders the empty label instead of a select when there is no class", () => {
    const { rerender } = render(
      <ClassPickerSelect
        classes={[]}
        selectedId={null}
        onSelect={vi.fn()}
        emptyLabel="Không có lớp nào khớp bộ lọc."
      />,
    );

    expect(screen.getByText("Không có lớp nào khớp bộ lọc.")).toBeInTheDocument();
    expect(screen.queryByRole("combobox")).not.toBeInTheDocument();

    rerender(<ClassPickerSelect classes={[]} selectedId={null} onSelect={vi.fn()} />);
    expect(screen.queryByRole("combobox")).not.toBeInTheDocument();
    expect(screen.queryByText("Không có lớp nào khớp bộ lọc.")).not.toBeInTheDocument();
  });

  it("offers a class search box only once the list has more than five classes", async () => {
    const user = userEvent.setup();
    const { rerender } = render(
      <ClassPickerSelect classes={sixClasses.slice(0, 5)} selectedId="c1" onSelect={vi.fn()} />,
    );

    await user.click(screen.getByRole("combobox", { name: "Lớp Toán 6A" }));
    await screen.findByRole("listbox", { name: "Chọn lớp" });
    expect(screen.queryByRole("searchbox")).not.toBeInTheDocument();
    await user.keyboard("{Escape}");

    rerender(<ClassPickerSelect classes={sixClasses} selectedId="c1" onSelect={vi.fn()} />);
    await user.click(screen.getByRole("combobox", { name: "Lớp Toán 6A" }));
    expect(await screen.findByRole("searchbox", { name: "Tìm lớp" })).toBeInTheDocument();
  });
});

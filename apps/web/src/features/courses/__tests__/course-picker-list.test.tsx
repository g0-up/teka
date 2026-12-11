import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";

import { pickOption } from "@/test/pick-option";
import { mockViewport } from "@/test/viewport";

import { CoursePickerList } from "../components/course-picker-list";
import type { Stage } from "../schemas/paths-schemas";
import { courseToan6, courseVan9 } from "./courses-handlers";

function stageHolding(count: number): Stage {
  return {
    id: "stage-1",
    position: 1,
    name: "Nền tảng",
    goal: null,
    courses: Array.from({ length: count }, (_, index) => ({
      id: `held-${index}`,
      code: `HELD${index}`,
      name: `Khóa ${index}`,
      status: "active" as const,
      position: index + 1,
    })),
  };
}

describe("CoursePickerList", () => {
  it("offers only courses the stage does not hold and appends the pick to its list", async () => {
    mockViewport(1024);
    const user = userEvent.setup();
    const onChange = vi.fn();
    const stage = stageHolding(1);
    const heldCourse = { ...courseVan9, id: stage.courses[0]!.id };
    render(
      <CoursePickerList
        stage={stage}
        courses={[courseToan6, heldCourse]}
        onChange={onChange}
        disabled={false}
        stageNoun="chặng"
      />,
    );

    await user.click(screen.getByRole("combobox", { name: "Thêm khóa học vào Nền tảng" }));
    expect(screen.queryByRole("option", { name: /Văn 9/ })).not.toBeInTheDocument();
    await user.keyboard("{Escape}");

    await pickOption(user, screen, "Thêm khóa học vào Nền tảng", /Toán 6/);
    expect(onChange).toHaveBeenCalledWith(["held-0", courseToan6.id]);
    expect(screen.queryByText(/tối đa/)).not.toBeInTheDocument();
  });

  it("closes the picker at the cap and names the stage the way the caller does", () => {
    render(
      <CoursePickerList
        stage={stageHolding(20)}
        courses={[courseToan6]}
        onChange={vi.fn()}
        disabled={false}
        stageNoun="giai đoạn"
      />,
    );

    expect(screen.getByRole("combobox", { name: "Thêm khóa học vào Nền tảng" })).toBeDisabled();
    expect(screen.getByText("Mỗi giai đoạn tối đa 20 khóa học.")).toBeInTheDocument();
  });
});

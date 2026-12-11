import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";

import { FormDialogFooter } from "../form-dialog-footer";

describe("FormDialogFooter", () => {
  it("offers create without a delete action and submits the named form", () => {
    render(
      <FormDialogFooter
        formId="f"
        pending={false}
        editing={false}
        createLabel="Tạo khóa học"
        onCancel={vi.fn()}
      />,
    );

    expect(screen.queryByRole("button", { name: "Xoá" })).not.toBeInTheDocument();
    const submit = screen.getByRole("button", { name: "Tạo khóa học" });
    expect(submit).toHaveAttribute("type", "submit");
    expect(submit).toHaveAttribute("form", "f");
  });

  it("locks submit and delete while saving but keeps cancel usable", async () => {
    const user = userEvent.setup();
    const onCancel = vi.fn();
    render(
      <FormDialogFooter
        formId="f"
        pending
        editing
        createLabel="Tạo khóa học"
        onCancel={onCancel}
        onDelete={vi.fn()}
      />,
    );

    expect(screen.getByRole("button", { name: "Đang lưu…" })).toBeDisabled();
    expect(screen.getByRole("button", { name: "Xoá" })).toBeDisabled();
    await user.click(screen.getByRole("button", { name: "Huỷ" }));
    expect(onCancel).toHaveBeenCalledOnce();
  });

  it("labels an edit save and runs the delete action", async () => {
    const user = userEvent.setup();
    const onDelete = vi.fn();
    render(
      <FormDialogFooter
        formId="f"
        pending={false}
        editing
        createLabel="Tạo khóa học"
        onCancel={vi.fn()}
        onDelete={onDelete}
      />,
    );

    expect(screen.getByRole("button", { name: "Lưu thay đổi" })).toBeEnabled();
    await user.click(screen.getByRole("button", { name: "Xoá" }));
    expect(onDelete).toHaveBeenCalledOnce();
  });
});

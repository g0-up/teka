import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it } from "vitest";

import { useAuthStore } from "@/features/auth";
import { server } from "@/test/msw/server";
import { renderWithProviders, signInAs, testPrimaryTeacher } from "@/test/utils";

import { EnrollExistingStudentDialog } from "../components/enroll-existing-student-dialog";
import {
  classWithSchedule,
  contactSingleChild,
  getRosterStore,
  resetRosterStore,
  rosterHandlers,
  studentOnlyChild,
} from "./roster-handlers";

beforeEach(() => {
  resetRosterStore();
  server.use(...rosterHandlers);
  signInAs(testPrimaryTeacher);
});

afterEach(() => {
  useAuthStore.getState().clearSession();
});

describe("EnrollExistingStudentDialog", () => {
  it("enrolls an existing student found by name, without ever showing a phone", async () => {
    const user = userEvent.setup();
    renderWithProviders(
      <EnrollExistingStudentDialog open onOpenChange={() => undefined} klass={classWithSchedule} />,
    );

    // Under two characters the picker explains itself instead of searching.
    expect(screen.getByText("Nhập ít nhất 2 ký tự để tìm theo tên.")).toBeInTheDocument();

    await user.type(screen.getByRole("combobox", { name: "Học sinh" }), "khôi");
    const option = await screen.findByRole("option", { name: studentOnlyChild.full_name });
    // The picker is names-only: no phone and no contact name anywhere in it.
    expect(screen.queryByText(contactSingleChild.phone)).not.toBeInTheDocument();
    expect(screen.queryByText(contactSingleChild.full_name)).not.toBeInTheDocument();
    await user.click(option);

    // Price is inherited from the class and only displayed, never entered.
    expect(screen.getByText("150.000 ₫/buổi")).toBeInTheDocument();

    await user.click(screen.getByRole("button", { name: "Ghi danh vào lớp" }));

    expect(
      await screen.findByText(
        new RegExp(
          `Đã ghi danh ${studentOnlyChild.full_name} vào ${classWithSchedule.name} — tính tiền từ buổi có mặt đầu tiên`,
        ),
      ),
    ).toBeInTheDocument();
    expect(
      getRosterStore().enrollments.some(
        (enrollment) =>
          enrollment.student_id === studentOnlyChild.id &&
          enrollment.class_id === classWithSchedule.id,
      ),
    ).toBe(true);
  });

  it("tracks the open listbox and the keyboard-active option on the combobox", async () => {
    const user = userEvent.setup();
    renderWithProviders(
      <EnrollExistingStudentDialog open onOpenChange={() => undefined} klass={classWithSchedule} />,
    );

    const combobox = screen.getByRole("combobox", { name: "Học sinh" });
    expect(combobox).toHaveAttribute("aria-expanded", "false");
    expect(screen.queryByRole("listbox")).not.toBeInTheDocument();

    await user.type(combobox, "văn");
    const listbox = await screen.findByRole("listbox", { name: "Học sinh" });
    expect(combobox).toHaveAttribute("aria-expanded", "true");
    expect(combobox).toHaveAttribute("aria-controls", listbox.id);
    const options = within(listbox).getAllByRole("option");
    expect(options).toHaveLength(2);
    const [first, second] = options as [HTMLElement, HTMLElement];
    expect(first).toHaveAttribute("aria-selected", "false");
    expect(combobox).not.toHaveAttribute("aria-activedescendant");

    await user.keyboard("{ArrowDown}");
    expect(first).toHaveAttribute("aria-selected", "true");
    expect(combobox).toHaveAttribute("aria-activedescendant", first.id);
    expect(combobox).toHaveFocus();

    await user.keyboard("{ArrowDown}");
    expect(second).toHaveAttribute("aria-selected", "true");
    expect(first).toHaveAttribute("aria-selected", "false");

    await user.keyboard("{ArrowUp}");
    expect(first).toHaveAttribute("aria-selected", "true");

    await user.clear(combobox);
    await user.type(combobox, "không có ai");
    await screen.findByText("Không tìm thấy học sinh.");
    await waitFor(() => expect(combobox).toHaveAttribute("aria-expanded", "false"));
    expect(screen.queryByRole("listbox")).not.toBeInTheDocument();
  });

  it("picks the active option with Enter instead of submitting the form", async () => {
    const user = userEvent.setup();
    renderWithProviders(
      <EnrollExistingStudentDialog open onOpenChange={() => undefined} klass={classWithSchedule} />,
    );

    await user.type(screen.getByRole("combobox", { name: "Học sinh" }), "khôi");
    await screen.findByRole("option", { name: studentOnlyChild.full_name });
    await user.keyboard("{ArrowDown}{Enter}");

    expect(screen.getByText(studentOnlyChild.full_name)).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Đổi" })).toBeInTheDocument();
    expect(screen.queryByRole("combobox")).not.toBeInTheDocument();
    expect(screen.queryByText("Chọn một học sinh")).not.toBeInTheDocument();
    expect(getRosterStore().enrollments.some((e) => e.student_id === studentOnlyChild.id)).toBe(
      false,
    );
  });
});

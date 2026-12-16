import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { afterEach, beforeEach, describe, expect, it } from "vitest";

import { useAuthStore } from "@/features/auth";
import {
  buildCycleSessions,
  buildCycleSummary,
  getCycleRequestLog,
  resetCycleRequestLog,
  seedCycles,
} from "@/features/tuition/__tests__/tuition-handlers";
import { addDaysIso, localTodayIso } from "@/lib/utils";
import { API_URL, fail } from "@/test/msw/handlers";
import { server } from "@/test/msw/server";
import { renderWithProviders, signInAs, testPrimaryTeacher } from "@/test/utils";

import { EnrollExistingStudentDialog } from "../components/enroll-existing-student-dialog";
import type { Class } from "../schemas/roster-schemas";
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
  resetCycleRequestLog();
  seedCycles();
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

  it("sends only student, class and the chosen start date, and offers no field to type a price", async () => {
    const user = userEvent.setup();
    const bodies: unknown[] = [];
    server.use(
      http.post(`${API_URL}/enrollments`, async ({ request }) => {
        bodies.push(await request.clone().json());
      }),
    );
    renderWithProviders(
      <EnrollExistingStudentDialog open onOpenChange={() => undefined} klass={classWithSchedule} />,
    );

    await user.click(screen.getByRole("button", { name: "Ghi danh vào lớp" }));
    expect(await screen.findByText("Chọn một học sinh")).toBeInTheDocument();
    expect(bodies).toHaveLength(0);

    await user.type(screen.getByRole("combobox", { name: "Học sinh" }), "khôi");
    await user.click(await screen.findByRole("option", { name: studentOnlyChild.full_name }));
    // With the picker closed the only input left is the start date; nothing accepts a price.
    expect(screen.queryByRole("textbox")).not.toBeInTheDocument();
    expect(screen.queryByRole("spinbutton")).not.toBeInTheDocument();
    expect(screen.queryByLabelText(/Học phí/)).not.toBeInTheDocument();
    expect(screen.getByText("150.000 ₫/buổi")).toBeInTheDocument();

    const startedOn = screen.getByLabelText("Ngày bắt đầu");
    await user.clear(startedOn);
    await user.type(startedOn, "2026-12-07");
    await user.click(screen.getByRole("button", { name: "Ghi danh vào lớp" }));
    await screen.findByText(/Đã ghi danh/);
    expect(bodies).toEqual([
      { student_id: studentOnlyChild.id, class_id: classWithSchedule.id, started_on: "2026-12-07" },
    ]);
  });

  describe("in a class that collects tuition by cycle", () => {
    const cycleClass: Class = {
      ...classWithSchedule,
      tuition: { model: "cycle", session_count: 8, due_days: 7, remind_at: 3 },
    };

    /** Đợt 1 began a week ago on the Mon/Wed/Fri calendar; returns the first coming date. */
    function seedRunningCycle() {
      const today = localTodayIso();
      const sessions = buildCycleSessions(addDaysIso(today, -7), 24, {
        firstCycleNo: 1,
        perCycle: 8,
      });
      seedCycles({
        step: 4,
        modelLocked: true,
        sessions,
        cycles: [
          buildCycleSummary({
            anchor_start: sessions[0]!.date,
            first: sessions[0]!.date,
            last: sessions[7]!.date,
            running: true,
          }),
        ],
      });
      const next = sessions.find((session) => session.date > today)!;
      return next;
    }

    async function pickStudent(user: ReturnType<typeof userEvent.setup>) {
      await user.type(screen.getByRole("combobox", { name: "Học sinh" }), "khôi");
      await user.click(await screen.findByRole("option", { name: studentOnlyChild.full_name }));
    }

    it("starts the student at a coming session and creates their invoice for the rest of the cycle", async () => {
      const next = seedRunningCycle();
      const left = next.session_count! - next.position! + 1;
      const user = userEvent.setup();
      renderWithProviders(
        <EnrollExistingStudentDialog open onOpenChange={() => undefined} klass={cycleClass} />,
      );
      await pickStudent(user);

      expect(
        await screen.findByText(
          new RegExp(
            `Em vào từ buổi ${next.position}/8, tính ${left} buổi còn lại của Đợt 1: ${left} × 150\\.000`,
          ),
        ),
      ).toBeInTheDocument();
      expect(screen.queryByLabelText("Ngày bắt đầu")).not.toBeInTheDocument();
      expect(
        screen.getByText(/Lớp thu theo đợt: em đóng trước các buổi còn lại của đợt/),
      ).toBeInTheDocument();

      await user.click(screen.getByRole("button", { name: "Ghi danh vào lớp" }));

      expect(
        await screen.findByText(`Đã ghi danh ${studentOnlyChild.full_name} vào ${cycleClass.name}`),
      ).toBeInTheDocument();
      const enrollment = getRosterStore().enrollments.find(
        (item) => item.student_id === studentOnlyChild.id,
      );
      expect(enrollment?.started_on).toBe(next.date);
      await waitFor(() =>
        expect(getCycleRequestLog().invoices).toEqual([
          { cycleId: "cycle-1", enrollmentId: enrollment!.id },
        ]),
      );
      expect(await screen.findByText(/Đã tạo hoá đơn nháp Đợt 1 cho/)).toBeInTheDocument();
    });

    it("keeps the enrolment when its invoice cannot be created and says where to retry", async () => {
      seedRunningCycle();
      failCycleInvoices();
      const user = userEvent.setup();
      renderWithProviders(
        <EnrollExistingStudentDialog open onOpenChange={() => undefined} klass={cycleClass} />,
      );
      await pickStudent(user);
      await screen.findByText(/Em vào từ buổi/);
      await user.click(screen.getByRole("button", { name: "Ghi danh vào lớp" }));

      expect(
        await screen.findByText(
          "Đã ghi danh nhưng chưa tạo được hoá đơn đợt. Vào tab Học phí của lớp để tạo lại.",
        ),
      ).toBeInTheDocument();
      expect(
        getRosterStore().enrollments.some((item) => item.student_id === studentOnlyChild.id),
      ).toBe(true);
    });

    it("enrols without an invoice while the class has no cycle yet", async () => {
      const today = localTodayIso();
      seedCycles({ sessions: buildCycleSessions(addDaysIso(today, 1), 12, null) });
      const user = userEvent.setup();
      renderWithProviders(
        <EnrollExistingStudentDialog open onOpenChange={() => undefined} klass={cycleClass} />,
      );
      await pickStudent(user);
      expect(
        await screen.findByText(
          "Lớp chưa mở đợt: em vào danh sách lớp và có hoá đơn khi mở Đợt 1.",
        ),
      ).toBeInTheDocument();
      await user.click(screen.getByRole("button", { name: "Ghi danh vào lớp" }));
      await screen.findByText(/Đã ghi danh/);
      // Cycles and calendar are read to place the student; nothing is billed.
      await waitFor(() => expect(getCycleRequestLog().invoices).toEqual([]));
      expect(screen.queryByText(/chưa tạo được hoá đơn đợt/)).not.toBeInTheDocument();
    });
  });
});

function failCycleInvoices() {
  server.use(
    http.post(`${API_URL}/billing-cycles/:id/invoices`, () =>
      HttpResponse.json(fail("INTERNAL", "boom"), { status: 500 }),
    ),
  );
}

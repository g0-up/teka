import { screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http } from "msw";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { useAuthStore } from "@/features/auth";
import {
  buildCycleSessions,
  buildCycleSummary,
  getCycleRequestLog,
  resetCycleRequestLog,
  seedCycles,
} from "@/features/tuition/__tests__/tuition-handlers";
import { addDaysIso, localTodayIso } from "@/lib/utils";
import { API_URL } from "@/test/msw/handlers";
import { server } from "@/test/msw/server";
import { renderWithProviders, signInAs, testPrimaryTeacher } from "@/test/utils";
import { mockViewport } from "@/test/viewport";

import { EnrollStudentDialog } from "../components/enroll-student-dialog";
import {
  classWithSchedule,
  getRosterStore,
  resetRosterStore,
  rosterHandlers,
  studentOnlyChild,
} from "./roster-handlers";

beforeEach(() => {
  mockViewport(1024);
  resetRosterStore();
  resetCycleRequestLog();
  seedCycles();
  server.use(...rosterHandlers);
  signInAs(testPrimaryTeacher);
});

afterEach(() => {
  vi.useRealTimers();
  useAuthStore.getState().clearSession();
});

describe("EnrollStudentDialog", () => {
  it("defaults the start date to the local day in the early morning, while the UTC day lags behind", async () => {
    // Only Date is faked so msw keeps its real timers.
    vi.useFakeTimers({ toFake: ["Date"] });
    vi.setSystemTime(new Date("2026-12-01T06:30:00+07:00"));
    renderWithProviders(
      <EnrollStudentDialog open onOpenChange={() => undefined} studentId={studentOnlyChild.id} />,
    );

    expect(await screen.findByText(studentOnlyChild.full_name)).toBeInTheDocument();
    expect(screen.getByLabelText("Ngày bắt đầu")).toHaveValue("2026-12-01");
  });

  it("enrolls a fixed student through the class picker with the inherited price", async () => {
    const user = userEvent.setup();
    renderWithProviders(
      <EnrollStudentDialog
        open
        onOpenChange={() => undefined}
        studentId={studentOnlyChild.id}
        stepBadge="Bước 2/2"
        onLater={() => undefined}
      />,
    );

    // The wizard's second step echoes the just-created student back and
    // offers the postpone path instead of a plain cancel.
    expect(await screen.findByText(studentOnlyChild.full_name)).toBeInTheDocument();
    expect(screen.getByText(studentOnlyChild.contact_name)).toBeInTheDocument();
    expect(screen.getByText("Bước 2/2")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Để sau" })).toBeInTheDocument();

    await user.click(screen.getByRole("combobox", { name: "Lớp" }));
    await user.click(await screen.findByRole("option", { name: /Toán 6A/ }));

    // Price is inherited from the class and only displayed, never entered.
    expect(screen.getByText("150.000 ₫/buổi")).toBeInTheDocument();

    await user.click(screen.getByRole("button", { name: "Ghi danh vào lớp" }));

    expect(
      await screen.findByText(
        new RegExp(
          `Đã ghi danh ${studentOnlyChild.full_name} vào Toán 6A — tính tiền từ buổi có mặt đầu tiên`,
        ),
      ),
    ).toBeInTheDocument();
  });

  it("sends only student, class and start date, and offers no field to type a price", async () => {
    const user = userEvent.setup();
    const bodies: unknown[] = [];
    server.use(
      http.post(`${API_URL}/enrollments`, async ({ request }) => {
        bodies.push(await request.clone().json());
      }),
    );
    renderWithProviders(
      <EnrollStudentDialog open onOpenChange={() => undefined} studentId={studentOnlyChild.id} />,
    );

    expect(await screen.findByText(studentOnlyChild.full_name)).toBeInTheDocument();
    expect(screen.getByText("—")).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Ghi danh vào lớp" }));
    expect(await screen.findByText("Chọn một lớp")).toBeInTheDocument();
    expect(bodies).toHaveLength(0);

    await user.click(screen.getByRole("combobox", { name: "Lớp" }));
    await user.click(await screen.findByRole("option", { name: /Toán 6A/ }));
    // The only textbox-like control is the start date; nothing accepts a price.
    expect(screen.queryByRole("textbox")).not.toBeInTheDocument();
    expect(screen.queryByRole("spinbutton")).not.toBeInTheDocument();
    expect(screen.queryByLabelText(/Học phí/)).not.toBeInTheDocument();

    await user.click(screen.getByRole("button", { name: "Ghi danh vào lớp" }));
    await screen.findByText(/Đã ghi danh/);
    expect(bodies).toEqual([
      {
        student_id: studentOnlyChild.id,
        class_id: classWithSchedule.id,
        started_on: localTodayIso(),
      },
    ]);
  });

  it("starts a student in a cycle class at a coming session and bills the rest of the cycle", async () => {
    const user = userEvent.setup();
    getRosterStore().classes[0]!.tuition = {
      model: "cycle",
      session_count: 8,
      due_days: 7,
      remind_at: 3,
    };
    const sessions = buildCycleSessions(addDaysIso(localTodayIso(), 1), 8, {
      firstCycleNo: 1,
      perCycle: 8,
    });
    seedCycles({ step: 3, sessions, cycles: [buildCycleSummary()] });
    renderWithProviders(
      <EnrollStudentDialog open onOpenChange={() => undefined} studentId={studentOnlyChild.id} />,
    );
    expect(await screen.findByText(studentOnlyChild.full_name)).toBeInTheDocument();

    await user.click(screen.getByRole("combobox", { name: "Lớp" }));
    await user.click(await screen.findByRole("option", { name: /Toán 6A/ }));
    expect(
      await screen.findByText(/Em vào từ buổi 1\/8, tính 8 buổi còn lại của Đợt 1/),
    ).toBeInTheDocument();
    expect(screen.getByRole("combobox", { name: "Bắt đầu học từ buổi" })).toBeInTheDocument();

    await user.click(screen.getByRole("button", { name: "Ghi danh vào lớp" }));
    await waitFor(() => expect(getCycleRequestLog().invoices).toHaveLength(1));
    const enrollment = getRosterStore().enrollments.find(
      (item) => item.student_id === studentOnlyChild.id,
    );
    expect(enrollment?.started_on).toBe(sessions[0]!.date);
  });
});

import { screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { afterEach, beforeEach, describe, expect, it } from "vitest";

import { useAuthStore } from "@/features/auth";
import { API_URL, fail } from "@/test/msw/handlers";
import { server } from "@/test/msw/server";
import { renderWithProviders, signInAs, testPrimaryTeacher } from "@/test/utils";

import { StudentDetailPage } from "../pages/student-detail-page";
import { resetRosterStore, rosterHandlers, studentSiblingOne } from "./roster-handlers";

beforeEach(() => {
  resetRosterStore();
  server.use(...rosterHandlers);
  signInAs(testPrimaryTeacher);
});

afterEach(() => {
  useAuthStore.getState().clearSession();
});

function renderStudentDetail(studentId = studentSiblingOne.id) {
  return renderWithProviders(<StudentDetailPage />, {
    route: `/students/${studentId}`,
    path: "/students/:id",
  });
}

describe("StudentDetailPage load states", () => {
  it("announces loading before the student arrives", async () => {
    renderStudentDetail();

    expect(screen.getByRole("status")).toHaveTextContent("Đang tải học sinh");
    expect(
      await screen.findByRole("heading", { level: 1, name: studentSiblingOne.full_name }),
    ).toBeInTheDocument();
  });

  it("shows a retryable load error, not 'not found', when the API fails", async () => {
    let calls = 0;
    server.use(
      http.get(`${API_URL}/students/:id`, () => {
        calls += 1;
        return HttpResponse.json(fail("INTERNAL", "database exploded"), { status: 500 });
      }),
    );
    const user = userEvent.setup();
    renderStudentDetail();

    const alert = await screen.findByRole("alert");
    expect(alert).toHaveTextContent("Không tải được học sinh");
    // The API's own message never reaches the screen.
    expect(screen.queryByText(/database exploded/)).not.toBeInTheDocument();
    expect(screen.queryByText("Không tìm thấy học sinh.")).not.toBeInTheDocument();

    const before = calls;
    await user.click(screen.getByRole("button", { name: "Thử lại" }));
    await expect.poll(() => calls).toBeGreaterThan(before);
  });

  it("recovers once a retry succeeds", async () => {
    let failing = true;
    server.use(
      // Returning nothing falls through to the roster handler's real answer.
      http.get(`${API_URL}/students/:id`, () =>
        failing ? HttpResponse.json(fail("INTERNAL", "boom"), { status: 500 }) : undefined,
      ),
    );
    const user = userEvent.setup();
    renderStudentDetail();

    await screen.findByRole("alert");
    failing = false;
    await user.click(screen.getByRole("button", { name: "Thử lại" }));

    expect(
      await screen.findByRole("heading", { level: 1, name: studentSiblingOne.full_name }),
    ).toBeInTheDocument();
  });

  it("says the student is not found on a 404", async () => {
    renderStudentDetail("50000000-0000-4000-8000-0000000000ff");

    expect(await screen.findByText("Không tìm thấy học sinh.")).toBeInTheDocument();
    expect(screen.queryByRole("alert")).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Thử lại" })).not.toBeInTheDocument();
  });
});

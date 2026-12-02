import { screen, within } from "@testing-library/react";
import { http, HttpResponse } from "msw";
import { afterEach, beforeEach, describe, expect, it } from "vitest";

import { useAuthStore } from "@/features/auth";
import { API_URL, ok } from "@/test/msw/handlers";
import { server } from "@/test/msw/server";
import { renderWithProviders, signInAs, testPrimaryTeacher } from "@/test/utils";

import { BillingReviewPage } from "../pages/billing-review-page";
import {
  billingHandlers,
  fixtureBlockingSession,
  fixturePeriodOpen,
  fixturePriorOnlyStudent,
  resetBillingStore,
  seedBlockingSession,
  seedClosedPeriod,
  seedNoBilledStudents,
  seedPriorOnlyStudent,
} from "./billing-handlers";

function renderReviewPage() {
  signInAs(testPrimaryTeacher);
  return renderWithProviders(<BillingReviewPage />, {
    route: `/billing/${fixturePeriodOpen.id}`,
    path: "/billing/:periodId",
  });
}

beforeEach(() => {
  resetBillingStore();
  server.use(...billingHandlers);
});

afterEach(() => {
  useAuthStore.getState().clearSession();
});

describe("BillingReviewPage", () => {
  it("renders one row per student, with a multi-class student showing two class lines and one total", async () => {
    renderReviewPage();

    const table = await screen.findByRole("table");
    const tableUtils = within(table);

    // rowSpan collapses the two class lines onto one logical row: the
    // student name appears exactly once despite Toán and Văn both showing.
    expect(tableUtils.getAllByText("Nguyễn Văn An")).toHaveLength(1);
    // "Toán 6A" shows twice — once for the multi-class student's first line,
    // once for the single-class student's line — while "Văn 6A" is
    // unique to the multi-class student's second line.
    expect(tableUtils.getAllByText("Toán 6A")).toHaveLength(2);
    expect(tableUtils.getByText("Văn 6A")).toBeInTheDocument();

    expect(tableUtils.getAllByText("Trần Thị Cúc")).toHaveLength(1);
    // Each total covers this period only: no column copies an earlier
    // period's debt into the row.
    expect(tableUtils.queryByText("Nợ cũ")).not.toBeInTheDocument();
  });

  it("shows each student's live prior debt beside this period's total, never inside it", async () => {
    renderReviewPage();

    const table = await screen.findByRole("table");
    const tableUtils = within(table);
    expect(tableUtils.getByRole("columnheader", { name: "Nợ kỳ trước" })).toBeInTheDocument();

    const debtRow = tableUtils.getByText("Trần Thị Cúc").closest("tr");
    expect(debtRow).not.toBeNull();
    const debtCells = within(debtRow as HTMLElement);
    expect(debtCells.getByText("400.000 ₫")).toBeInTheDocument();
    // The total stays this period's own charge: the class line and the
    // total cell both read 600k, the prior 400k is not added in.
    expect(debtCells.getAllByText("600.000 ₫", { selector: "td" })).toHaveLength(2);
    expect(debtCells.queryByText("1.000.000 ₫")).not.toBeInTheDocument();

    // The footer keeps this period's grand total and adds the prior debt
    // as its own small line.
    expect(screen.getByText("1.560.000 ₫")).toBeInTheDocument();
    const footerLine = screen.getByText(/^Nợ kỳ trước:/);
    expect(within(footerLine).getByText("400.000 ₫")).toBeInTheDocument();
  });

  it("lists a student who owes only on earlier periods apart, and counts that debt in the footer", async () => {
    seedPriorOnlyStudent();
    renderReviewPage();

    const section = await screen.findByRole("region", { name: "Chỉ còn nợ kỳ trước (1)" });
    const sectionUtils = within(section);
    expect(sectionUtils.getByText(fixturePriorOnlyStudent.student_name)).toBeInTheDocument();
    expect(sectionUtils.getByText(fixturePriorOnlyStudent.contact_name)).toBeInTheDocument();
    expect(sectionUtils.getByText("300.000 ₫")).toBeInTheDocument();
    // Not a review row: nothing to adjust, and not counted as a billed student.
    expect(
      within(screen.getByRole("table")).queryByText(fixturePriorOnlyStudent.student_name),
    ).toBeNull();
    expect(screen.getByText(/^2 học sinh/)).toBeInTheDocument();

    // The footer's prior debt is the rows' 400k plus the departed student's 300k,
    // while this period's grand total is unchanged.
    expect(screen.getByText("1.560.000 ₫")).toBeInTheDocument();
    const footerLine = screen.getByText(/^Nợ kỳ trước:/);
    expect(within(footerLine).getByText("700.000 ₫")).toBeInTheDocument();
  });

  it("still shows earlier debt in a period where nobody has a fee", async () => {
    seedNoBilledStudents();
    seedPriorOnlyStudent();
    renderReviewPage();

    expect(await screen.findByText("Kỳ này chưa có buổi học nào")).toBeInTheDocument();
    const section = screen.getByRole("region", { name: "Chỉ còn nợ kỳ trước (1)" });
    expect(within(section).getByText(fixturePriorOnlyStudent.student_name)).toBeInTheDocument();
    const footerLine = screen.getByText(/^Nợ kỳ trước:/);
    expect(within(footerLine).getByText("300.000 ₫")).toBeInTheDocument();
  });

  it("disables close and links the blocking session's attendance screen", async () => {
    seedBlockingSession();
    renderReviewPage();

    expect(
      await screen.findByRole("heading", { level: 1, name: /^Chốt sổ tháng / }),
    ).toBeInTheDocument();
    expect(await screen.findByText("Chưa thể chốt sổ")).toBeInTheDocument();
    const link = screen.getByRole("link", { name: "Điểm danh buổi còn thiếu (1)" });
    expect(link).toHaveAttribute(
      "href",
      `/sessions/${fixtureBlockingSession.session_id}/attendance`,
    );

    const closeButton = screen.getByRole("button", { name: /Chốt kỳ/ });
    expect(closeButton).toBeDisabled();
  });

  it("renders a closed period as a locked read-only view without a draft error", async () => {
    // A closed period 409s on /draft; the page must read it through /preview
    // and reach the locked footer instead of the error state.
    seedClosedPeriod();
    renderReviewPage();

    expect(await screen.findByText("✓ Đã chốt — kỳ đã khóa")).toBeInTheDocument();
    expect(screen.getByRole("link", { name: /Gửi thông báo/ })).toHaveAttribute(
      "href",
      `/notifications/${fixturePeriodOpen.id}`,
    );
    // The review still renders (from preview), and no close button is offered.
    expect(screen.getByRole("table")).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: /Chốt kỳ/ })).not.toBeInTheDocument();
    expect(screen.queryByText("Không tải được kỳ thu học phí này.")).not.toBeInTheDocument();
  });

  it("hides the notifications link from a plain member on a closed period (D8)", async () => {
    server.use(
      http.get(`${API_URL}/centers/me`, () =>
        HttpResponse.json(ok({ center_name: "Trung Tâm Bình Minh" })),
      ),
    );
    seedClosedPeriod();
    renderReviewPage();

    // The locked footer still renders; only the send entry point is gone.
    expect(await screen.findByText("✓ Đã chốt — kỳ đã khóa")).toBeInTheDocument();
    expect(screen.queryByRole("link", { name: /Gửi thông báo/ })).not.toBeInTheDocument();
  });
});

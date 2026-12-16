import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { afterEach, beforeEach, describe, expect, it } from "vitest";

import { useAuthStore } from "@/features/auth";
import { API_URL, ok } from "@/test/msw/handlers";
import { server } from "@/test/msw/server";
import { renderWithProviders, signInAs, testPrimaryTeacher } from "@/test/utils";

import { BillingReviewPage } from "../pages/billing-review-page";
import type { ReviewRow } from "../schemas/billing-schemas";
import {
  billingHandlers,
  fixtureBlockingSession,
  fixtureCycleCoveredSession,
  fixturePeriodOpen,
  fixturePriorOnlyStudent,
  resetBillingStore,
  seedBlockingSession,
  seedClosedPeriod,
  seedCycleCoveredSession,
  seedNoBilledStudents,
  seedPriorOnlyStudent,
} from "./billing-handlers";

function renderReviewPage(search = "") {
  signInAs(testPrimaryTeacher);
  return renderWithProviders(<BillingReviewPage />, {
    route: `/billing/${fixturePeriodOpen.id}${search}`,
    path: "/billing/:periodId",
  });
}

/** Serves a draft of `count` single-class students, each owing a distinct amount. */
function serveLargeDraft(count: number) {
  const invoices: ReviewRow[] = Array.from({ length: count }, (_, index) => {
    const number = String(index + 1).padStart(2, "0");
    const amount = 100000 + index * 1000;
    return {
      invoice_id: `invoice-${number}`,
      student_id: `student-${number}`,
      contact_id: `contact-${number}`,
      student_name: `Học sinh ${number}`,
      contact_name: `Phụ huynh ${number}`,
      lines: [
        {
          enrollment_id: `enrollment-${number}`,
          class_id: "class-toan",
          class_name: "Toán 6A",
          billable_count: 1,
          absent_count: 0,
          present_count: 1,
          unit_price: amount,
          amount,
        },
      ],
      current_charge: amount,
      adjustment_total: 0,
      total_due: amount,
      prior_outstanding: 0,
    };
  });
  const totalDue = invoices.reduce((sum, row) => sum + row.total_due, 0);
  server.use(
    http.post(`${API_URL}/billing-periods/:id/draft`, () =>
      HttpResponse.json(
        ok({
          invoices,
          prior_only: [],
          totals: {
            student_count: count,
            total_charge: totalDue,
            total_adjustment: 0,
            total_due: totalDue,
            total_prior_outstanding: 0,
          },
        }),
      ),
    ),
  );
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

  it("counts only the sessions the close gate reports, not cycle-covered pending ones", async () => {
    seedBlockingSession();
    seedCycleCoveredSession();
    renderReviewPage();

    expect(await screen.findByText("Chưa thể chốt sổ")).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Điểm danh buổi còn thiếu (1)" })).toHaveAttribute(
      "href",
      `/sessions/${fixtureBlockingSession.session_id}/attendance`,
    );
    expect(screen.queryByText(`${fixtureCycleCoveredSession.class_name} — 1 buổi`)).toBeNull();
  });

  it("keeps close enabled when the only pending session is covered by a tuition cycle", async () => {
    seedCycleCoveredSession();
    let gateAnswered = false;
    const onResponse = ({ request }: { request: Request }) => {
      if (new URL(request.url).pathname.endsWith("/blocking-sessions")) {
        gateAnswered = true;
      }
    };
    server.events.on("response:mocked", onResponse);
    try {
      renderReviewPage();

      expect(
        await screen.findByRole("heading", { level: 1, name: /^Chốt sổ tháng / }),
      ).toBeInTheDocument();
      await waitFor(() => expect(gateAnswered).toBe(true));
      const closeButton = screen.getByRole("button", { name: /Chốt kỳ/ });
      await waitFor(() => expect(closeButton).toBeEnabled());
      expect(screen.queryByText("Chưa thể chốt sổ")).not.toBeInTheDocument();
    } finally {
      server.events.removeListener("response:mocked", onResponse);
    }
  });

  it("links each student's invoice page from both the table and the card list", async () => {
    renderReviewPage();

    const table = await screen.findByRole("table");
    expect(within(table).getByRole("link", { name: "Mở phiếu Nguyễn Văn An" })).toHaveAttribute(
      "href",
      "/invoices/invoice-multi",
    );
    expect(within(table).getByRole("link", { name: "Mở phiếu Trần Thị Cúc" })).toHaveAttribute(
      "href",
      "/invoices/invoice-debt",
    );
    // The mobile card list renders alongside the table in jsdom.
    const links = screen.getAllByRole("link", { name: "Mở phiếu Nguyễn Văn An" });
    expect(links).toHaveLength(2);
    for (const link of links) expect(link).toHaveAttribute("href", "/invoices/invoice-multi");
    expect(screen.queryByRole("button", { name: /^Sửa/ })).not.toBeInTheDocument();
  });

  it("offers no invoice link on a closed period, whose preview carries no invoice ids", async () => {
    seedClosedPeriod();
    renderReviewPage();

    expect(await screen.findByText("✓ Đã chốt — kỳ đã khóa")).toBeInTheDocument();
    expect(screen.queryByRole("link", { name: /^Mở phiếu/ })).not.toBeInTheDocument();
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

  it("pages the invoices locally while the footer totals cover the whole period", async () => {
    // 45 × 100.000 ₫ plus 1.000 ₫ × (0 + 1 + … + 44).
    serveLargeDraft(45);
    const user = userEvent.setup();
    renderReviewPage();

    const table = await screen.findByRole("table");
    expect(within(table).getByText("Học sinh 01")).toBeInTheDocument();
    expect(within(table).getByText("Học sinh 20")).toBeInTheDocument();
    expect(within(table).queryByText("Học sinh 21")).not.toBeInTheDocument();
    expect(screen.getByText("5.490.000 ₫")).toBeInTheDocument();
    expect(screen.getByText(/^45 học sinh · 45 phụ huynh/)).toBeInTheDocument();

    await user.click(screen.getByRole("button", { name: "Trang 2" }));

    const pageTwo = screen.getByRole("table");
    expect(within(pageTwo).queryByText("Học sinh 20")).not.toBeInTheDocument();
    expect(within(pageTwo).getByText("Học sinh 21")).toBeInTheDocument();
    expect(within(pageTwo).getByText("Học sinh 40")).toBeInTheDocument();
    expect(within(pageTwo).queryByText("Học sinh 41")).not.toBeInTheDocument();
    expect(screen.getByText("Hiển thị 21–40 / 45")).toBeInTheDocument();
    // Totals and the contact count still read the whole period.
    expect(screen.getByText("5.490.000 ₫")).toBeInTheDocument();
    expect(screen.getByText(/^45 học sinh · 45 phụ huynh/)).toBeInTheDocument();
  });

  it("pulls a page past the end back to the last page", async () => {
    serveLargeDraft(45);
    renderReviewPage("?page=5");

    const table = await screen.findByRole("table");
    expect(await within(table).findByText("Học sinh 41")).toBeInTheDocument();
    expect(within(table).getByText("Học sinh 45")).toBeInTheDocument();
    expect(screen.getByText("Hiển thị 41–45 / 45")).toBeInTheDocument();
  });
});

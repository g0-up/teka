import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { afterEach, beforeEach, describe, expect, it } from "vitest";

import { useAuthStore } from "@/features/auth";
import { API_URL, fail, listMeta, ok } from "@/test/msw/handlers";
import { server } from "@/test/msw/server";
import { renderWithProviders, signInAs, testPrimaryTeacher } from "@/test/utils";
import { mockViewport } from "@/test/viewport";

import { OutstandingTable } from "../components/outstanding-table";
import type { OutstandingRow } from "../schemas/collections-schemas";
import { collectionsHandlers, resetCollectionsStore } from "./collections-handlers";

function monthRow(index: number, overrides: Partial<OutstandingRow> = {}): OutstandingRow {
  return {
    invoice_id: `invoice-${index}`,
    student_id: `student-${index}`,
    student_name: `Học sinh ${index}`,
    contact_id: `contact-${index}`,
    contact_name: `Phụ huynh ${index}`,
    phone: null,
    class_id: null,
    class_name: null,
    period_id: "period-1",
    period_kind: "teacher_month",
    period_label: "Tháng 8/2026",
    cycle_no: null,
    period_year: 2026,
    period_month: 8,
    total_due: 600_000,
    paid_amount: 100_000,
    outstanding: 500_000,
    due_on: null,
    overdue: false,
    days_overdue: 0,
    status: "partially_paid",
    payment_status: "partial",
    notice_state: null,
    ...overrides,
  };
}

/** A center with `total` month invoices owing, paged like the API pages them. */
function serveRows(total: number, extra: (row: OutstandingRow) => OutstandingRow = (row) => row) {
  const pages: number[] = [];
  server.use(
    http.get(`${API_URL}/collections/outstanding`, ({ request }) => {
      const url = new URL(request.url);
      const page = Number(url.searchParams.get("page") ?? "1");
      const perPage = Number(url.searchParams.get("per_page") ?? "20");
      pages.push(page);
      const start = (page - 1) * perPage;
      const items = Array.from({ length: Math.max(0, Math.min(perPage, total - start)) }, (_, i) =>
        extra(monthRow(start + i + 1)),
      );
      return HttpResponse.json(ok(items, listMeta(total, page, perPage)));
    }),
  );
  return pages;
}

function renderTable(filters: Parameters<typeof OutstandingTable>[0]["filters"] = {}) {
  signInAs(testPrimaryTeacher);
  return renderWithProviders(<OutstandingTable filters={filters} />, {
    route: "/collections?view=all",
    path: "/collections",
  });
}

beforeEach(() => {
  mockViewport(1024);
  resetCollectionsStore();
  server.use(...collectionsHandlers);
});

afterEach(() => {
  useAuthStore.getState().clearSession();
});

describe("OutstandingTable", () => {
  it("names a month invoice over several classes and leaves its missing due date blank", async () => {
    serveRows(1);
    renderTable();

    const table = await screen.findByRole("region", { name: "Bảng phiếu học phí" });
    const row = within(table).getByText("Học sinh 1").closest("tr")!;
    expect(within(row).getByText("Nhiều lớp")).toBeInTheDocument();
    expect(within(row).getByText("—")).toBeInTheDocument();
    expect(within(row).getByText("Phụ huynh 1")).toBeInTheDocument();
  });

  it("flags an overdue invoice by its days and an unsent notice", async () => {
    serveRows(1, (row) => ({
      ...row,
      class_id: "class-1",
      class_name: "Toán 7C",
      period_kind: "class_cycle",
      period_label: "Đợt 2",
      due_on: "2026-12-09",
      overdue: true,
      days_overdue: 8,
      notice_state: "not_sent",
    }));
    renderTable();

    const table = await screen.findByRole("region", { name: "Bảng phiếu học phí" });
    expect(within(table).getByText("Toán 7C")).toBeInTheDocument();
    expect(within(table).getByText("09/12/2026")).toBeInTheDocument();
    expect(within(table).getByText("Quá hạn 8 ngày")).toBeInTheDocument();
    expect(within(table).getByText("Chưa gửi")).toBeInTheDocument();
  });

  it("pages through the invoices with the page held in the URL", async () => {
    const user = userEvent.setup();
    const pages = serveRows(25);
    const { router } = renderTable();

    await screen.findByText("Học sinh 1");
    await user.click(screen.getByRole("button", { name: "Trang 2" }));

    expect(await screen.findByText("Học sinh 21")).toBeInTheDocument();
    expect(new URLSearchParams(router.state.location.search).get("page")).toBe("2");
    expect(pages).toContain(2);
  });

  it("shows the empty state per filter", async () => {
    serveRows(0);
    renderTable({ status: "paid" });

    expect(await screen.findByText("Không có phiếu nào đã đóng.")).toBeInTheDocument();
  });

  it("offers a retry when the list cannot load", async () => {
    const user = userEvent.setup();
    let calls = 0;
    server.use(
      http.get(`${API_URL}/collections/outstanding`, () => {
        calls += 1;
        return HttpResponse.json(fail("INTERNAL", "boom"), { status: 500 });
      }),
    );
    renderTable();

    expect(await screen.findByText("Không tải được danh sách phiếu")).toBeInTheDocument();
    const before = calls;
    await user.click(screen.getByRole("button", { name: "Thử lại" }));
    await waitFor(() => expect(calls).toBeGreaterThan(before));
  });
});

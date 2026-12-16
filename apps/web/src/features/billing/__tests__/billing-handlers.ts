import { http, HttpResponse } from "msw";

import { addDaysIso, localTodayIso } from "@/lib/utils";
import { API_URL, fail, listMeta, ok } from "@/test/msw/handlers";

import type {
  Adjustment,
  CloseResponse,
  InvoiceLine,
  Period,
  PriorOnlyStudent,
  ReviewRow,
  UnconfirmedSession,
} from "../schemas/billing-schemas";

/**
 * Fixture dates key off the current month so the period stays "open" and
 * inside a stable window as real time moves on, following
 * `attendance-handlers.ts`'s `daysAgo()` convention.
 */
function monthRange(): { start: string; end: string } {
  const now = new Date();
  const year = now.getFullYear();
  const month = now.getMonth();
  const start = new Date(Date.UTC(year, month, 1)).toISOString().slice(0, 10);
  const end = new Date(Date.UTC(year, month + 1, 0)).toISOString().slice(0, 10);
  return { start, end };
}

function daysAgo(count: number): string {
  return addDaysIso(localTodayIso(), -count);
}

const { start: periodStart, end: periodEnd } = monthRange();

export const fixturePeriodOpen: Period = {
  id: "80000000-0000-4000-8000-000000000001",
  year: new Date().getFullYear(),
  month: new Date().getMonth() + 1,
  period_start: periodStart,
  period_end: periodEnd,
  status: "open",
  closed_at: null,
};

/** Two-class student (R1 AC 2 / R4): one row, two class lines, one total. */
const multiClassLines: InvoiceLine[] = [
  {
    enrollment_id: "enrollment-toan",
    class_id: "class-toan",
    class_name: "Toán 6A",
    billable_count: 4,
    absent_count: 1,
    present_count: 3,
    unit_price: 150000,
    amount: 600000,
  },
  {
    enrollment_id: "enrollment-van",
    class_id: "class-van",
    class_name: "Văn 6A",
    billable_count: 3,
    absent_count: 0,
    present_count: 3,
    unit_price: 120000,
    amount: 360000,
  },
];

/** Single-class student, billed for this period only. */
const singleClassLines: InvoiceLine[] = [
  {
    enrollment_id: "enrollment-toan-b",
    class_id: "class-toan",
    class_name: "Toán 6A",
    billable_count: 4,
    absent_count: 0,
    present_count: 4,
    unit_price: 150000,
    amount: 600000,
  },
];

function buildRows(adjustmentByInvoice: Map<string, number>): ReviewRow[] {
  const multiClassAdjustment = adjustmentByInvoice.get("invoice-multi") ?? 0;
  const singleClassAdjustment = adjustmentByInvoice.get("invoice-debt") ?? 0;
  return [
    {
      invoice_id: "invoice-multi",
      student_id: "student-multi",
      contact_id: "contact-multi",
      student_name: "Nguyễn Văn An",
      contact_name: "Nguyễn Thị Bình",
      lines: multiClassLines,
      current_charge: 960000,
      adjustment_total: multiClassAdjustment,
      total_due: 960000 + multiClassAdjustment,
      prior_outstanding: 0,
    },
    {
      invoice_id: "invoice-debt",
      student_id: "student-debt",
      contact_id: "contact-debt",
      student_name: "Trần Thị Cúc",
      contact_name: "Trần Văn Dũng",
      lines: singleClassLines,
      current_charge: 600000,
      adjustment_total: singleClassAdjustment,
      total_due: 600000 + singleClassAdjustment,
      // Still owes on an earlier period of the same teacher.
      prior_outstanding: 400000,
    },
  ];
}

/**
 * The `PreviewResponse` both `/draft` and `/preview` return — identical shape,
 * differing only in whether `invoice_id` is populated (`false` = the preview
 * read, which nulls it as the real backend does).
 */
function buildReviewResponse(nullInvoiceIds: boolean) {
  const rows = store.noBilledStudents ? [] : buildRows(store.adjustmentsByInvoice);
  const invoices = nullInvoiceIds ? rows.map((row) => ({ ...row, invoice_id: null })) : rows;
  const totals = invoices.reduce(
    (acc, row) => ({
      student_count: acc.student_count + 1,
      total_charge: acc.total_charge + row.current_charge,
      total_adjustment: acc.total_adjustment + row.adjustment_total,
      total_due: acc.total_due + row.total_due,
      total_prior_outstanding: 0,
    }),
    {
      student_count: 0,
      total_charge: 0,
      total_adjustment: 0,
      total_due: 0,
      total_prior_outstanding: 0,
    },
  );
  // Like the real backend: prior-only students are not billed students. The
  // footer nets earlier debt per contact and counts the contacts a reminder
  // goes to: every billed contact, plus any other contact that still owes.
  // A row with nothing charged or adjusted is voided at close, so it does
  // not bill its contact.
  const priorByContact = new Map<string, number>();
  for (const row of [...invoices, ...store.priorOnly]) {
    priorByContact.set(
      row.contact_id,
      (priorByContact.get(row.contact_id) ?? 0) + row.prior_outstanding,
    );
  }
  const billedContacts = new Set(
    invoices
      .filter((row) => row.current_charge !== 0 || row.adjustment_total !== 0)
      .map((row) => row.contact_id),
  );
  for (const [contactId, amount] of priorByContact) {
    if (billedContacts.has(contactId) || amount > 0) {
      totals.total_prior_outstanding += amount;
    }
  }
  return { invoices, prior_only: store.priorOnly, totals };
}

/** A student who left after an earlier period and still owes on it. */
export const fixturePriorOnlyStudent: PriorOnlyStudent = {
  student_id: "student-left",
  contact_id: "contact-left",
  student_name: "Lê Minh Khang",
  contact_name: "Lê Thị Hạnh",
  prior_outstanding: 300000,
};

export const fixtureBlockingSession: UnconfirmedSession = {
  session_id: "session-blocking-001",
  class_id: "class-toan",
  class_name: "Toán 6A",
  session_date: daysAgo(3),
  status: "planned",
};

/**
 * A past unconfirmed session of a class billed by tuition cycle: the
 * dashboard's `GET /sessions/pending` feed still lists it, but the cycle
 * bills it, so it never blocks the month's close.
 */
export const fixtureCycleCoveredSession: UnconfirmedSession = {
  session_id: "session-cycle-001",
  class_id: "class-ielts",
  class_name: "IELTS 7.0",
  session_date: daysAgo(2),
  status: "planned",
};

interface Store {
  periodStatus: "open" | "closed";
  blockingSessions: UnconfirmedSession[];
  cycleCoveredSessions: UnconfirmedSession[];
  adjustmentsByInvoice: Map<string, number>;
  priorOnly: PriorOnlyStudent[];
  noBilledStudents: boolean;
}

function seedStore(): Store {
  return {
    periodStatus: "open",
    blockingSessions: [],
    cycleCoveredSessions: [],
    adjustmentsByInvoice: new Map(),
    priorOnly: [],
    noBilledStudents: false,
  };
}

let store = seedStore();

export function resetBillingStore() {
  store = seedStore();
}

/** Test hook: makes the close gate report a blocking session. */
export function seedBlockingSession() {
  store.blockingSessions = [fixtureBlockingSession];
}

/** Test hook: an unconfirmed session a tuition cycle covers (pending, not blocking). */
export function seedCycleCoveredSession() {
  store.cycleCoveredSessions = [fixtureCycleCoveredSession];
}

/** Test hook: adds a student who owes only on an earlier period. */
export function seedPriorOnlyStudent() {
  store.priorOnly = [fixturePriorOnlyStudent];
}

/** Test hook: a period where no student has a fee (no sessions billed). */
export function seedNoBilledStudents() {
  store.noBilledStudents = true;
}

/** Test hook: starts the period already closed (drives the read-only view). */
export function seedClosedPeriod() {
  store.periodStatus = "closed";
}

let idCounter = 0;
function nextId(prefix: string) {
  idCounter += 1;
  return `${prefix}${String(idCounter).padStart(8, "0")}`;
}

export const billingHandlers = [
  http.get(`${API_URL}/billing-periods/:id`, ({ params }) => {
    if (params.id !== fixturePeriodOpen.id) {
      return HttpResponse.json(fail("NOT_FOUND", "billing period not found"), { status: 404 });
    }
    return HttpResponse.json(ok({ ...fixturePeriodOpen, status: store.periodStatus }));
  }),

  http.get(`${API_URL}/billing-periods`, () => {
    const items = [{ ...fixturePeriodOpen, status: store.periodStatus }];
    return HttpResponse.json(ok(items, listMeta(items.length)));
  }),

  http.post(`${API_URL}/billing-periods/:id/draft`, ({ params }) => {
    if (params.id !== fixturePeriodOpen.id) {
      return HttpResponse.json(fail("NOT_FOUND", "billing period not found"), { status: 404 });
    }
    // The real `billing.Service.Draft` rejects a closed period with 409; the
    // client must fall back to `GET /preview` rather than surfacing an error.
    if (store.periodStatus === "closed") {
      return HttpResponse.json(fail("CONFLICT", "period is closed"), { status: 409 });
    }
    return HttpResponse.json(ok(buildReviewResponse(false)));
  }),

  // Pure read, valid in any period state; the real backend always nulls
  // invoice_id on preview (adjustments target draft-issued ids only).
  http.get(`${API_URL}/billing-periods/:id/preview`, ({ params }) => {
    if (params.id !== fixturePeriodOpen.id) {
      return HttpResponse.json(fail("NOT_FOUND", "billing period not found"), { status: 404 });
    }
    return HttpResponse.json(ok(buildReviewResponse(true)));
  }),

  // The close gate: what `POST /close` would refuse, without cycle-covered sessions.
  http.get(`${API_URL}/billing-periods/:id/blocking-sessions`, ({ params }) => {
    if (params.id !== fixturePeriodOpen.id) {
      return HttpResponse.json(fail("NOT_FOUND", "billing period not found"), { status: 404 });
    }
    const items = store.periodStatus === "open" ? store.blockingSessions : [];
    return HttpResponse.json(ok({ items }));
  }),

  // The dashboard's pending feed, which still lists cycle-covered sessions.
  http.get(`${API_URL}/sessions/pending`, () => {
    const pending =
      store.periodStatus === "open"
        ? [...store.blockingSessions, ...store.cycleCoveredSessions]
        : [];
    const items = pending.map((session) => ({
      ...session,
      start_time: "18:00",
      expected_student_count: 28,
      days_overdue: 1,
    }));
    return HttpResponse.json(ok({ total: items.length, items }));
  }),

  http.post(`${API_URL}/billing-periods/:id/close`, ({ params }) => {
    if (params.id !== fixturePeriodOpen.id) {
      return HttpResponse.json(fail("NOT_FOUND", "billing period not found"), { status: 404 });
    }
    if (store.blockingSessions.length > 0) {
      return HttpResponse.json(fail("CONFLICT", "period has unconfirmed sessions"), {
        status: 409,
      });
    }
    store.periodStatus = "closed";
    const rows = buildRows(store.adjustmentsByInvoice);
    const totalDue = rows.reduce((sum, row) => sum + row.total_due, 0);
    const response: CloseResponse = {
      period: { ...fixturePeriodOpen, status: "closed", closed_at: new Date().toISOString() },
      issued_count: rows.length,
      voided_count: 0,
      total_due: totalDue,
      warnings: { future_unconfirmed_sessions: [] },
    };
    return HttpResponse.json(ok(response));
  }),

  http.post(`${API_URL}/invoices/:invoiceId/adjustments`, async ({ params, request }) => {
    const invoiceId = params.invoiceId as string;
    const body = (await request.json()) as { amount: number; reason: string };
    if (body.amount === 0) {
      return HttpResponse.json(
        fail("VALIDATION_ERROR", "validation failed", { amount: "must not be zero" }),
        { status: 422 },
      );
    }
    if (body.reason.trim().length < 3) {
      return HttpResponse.json(
        fail("VALIDATION_ERROR", "validation failed", {
          reason: "must be between 3 and 500 characters",
        }),
        { status: 422 },
      );
    }
    const previous = store.adjustmentsByInvoice.get(invoiceId) ?? 0;
    store.adjustmentsByInvoice.set(invoiceId, previous + body.amount);
    const response: Adjustment = {
      id: nextId("adjustment-"),
      invoice_id: invoiceId,
      amount: body.amount,
      reason: body.reason,
      source_session_id: null,
      created_at: new Date().toISOString(),
    };
    return HttpResponse.json(ok(response), { status: 201 });
  }),
];

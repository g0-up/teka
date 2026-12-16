import { http, HttpResponse } from "msw";

import type { Refund } from "@/features/tuition";
import { addDaysIso, formatMoney, localTodayIso } from "@/lib/utils";
import { API_URL, fail, listMeta, ok } from "@/test/msw/handlers";

import type {
  Adjustment,
  AdjustmentKind,
  CatalogItem,
  CloseResponse,
  InvoiceDetail,
  InvoicePayment,
  InvoiceStatus,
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
  invoiceStore = seedInvoiceStore();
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

  ...invoiceHandlers(),
];

// ---------------------------------------------------------------------------
// Invoice page: `GET /invoices/:id` and the actions on it, mirroring the
// API's gates (who reads a cycle invoice, who edits, the total's floor).
// ---------------------------------------------------------------------------

/**
 * Who the invoice API answers: the owner; a non-owner with
 * `billing.view_all` (reads every invoice, edits none); or a teacher with
 * `billing.read` and `billing.adjust_invoice`, who edits their own month
 * invoices and gets a 404 for any cycle invoice.
 */
export type InvoiceViewer = "owner" | "view_all" | "teacher";

export const fixtureCycleClassId = "class-ielts";
export const fixtureCyclePeriodId = "cycle-period-ielts-2";

export const INVOICE_CYCLE_DRAFT = "invoice-cycle-draft";
export const INVOICE_CYCLE_ISSUED = "invoice-cycle-issued";
export const INVOICE_CYCLE_CHANGED = "invoice-cycle-changed";
export const INVOICE_CYCLE_PAID = "invoice-cycle-paid";
export const INVOICE_CYCLE_ZERO = "invoice-cycle-zero";
export const INVOICE_MONTHLY = "invoice-multi";
/** Paid in full, then a student left: a 500.000 refund with its payout recorded. */
export const INVOICE_CYCLE_REFUNDED = "invoice-cycle-refunded";
export const REFUND_ID = "refund-1";

export const fixtureCatalog: CatalogItem[] = [
  { id: "catalog-book", kind: "other_charge", name: "Giáo trình", default_amount: 150000 },
  { id: "catalog-exam", kind: "other_charge", name: "Phí thi thử", default_amount: null },
];

type NoticeState = "not_sent" | "sent" | "changed_after_send";

interface InvoiceRecord {
  id: string;
  student_id: string;
  student_name: string;
  contact_id: string;
  contact_name: string;
  period: InvoiceDetail["period"];
  /** draft, issued or void; paid and partially paid follow from the payments. */
  status: "draft" | "issued" | "void";
  due_on: string | null;
  void_reason: string | null;
  lines: InvoiceDetail["lines"];
  adjustments: Adjustment[];
  payments: InvoicePayment[];
  refunds: RefundRecord[];
  /** The total the contact was last told; null until a notice reached them. */
  sentTotal: number | null;
}

/** A refund as stored; the payout state and the owner's actions are read at answer time. */
type RefundRecord = Omit<
  Refund,
  "payout_amount" | "payout_state" | "can_record_payout" | "can_cancel"
>;

interface InvoiceStore {
  viewer: InvoiceViewer;
  invoices: Map<string, InvoiceRecord>;
  /** Notifications awaiting "Đánh dấu đã gửi", by id, with the total they print. */
  manualNotices: Map<string, { invoiceId: string; total: number }>;
  noticeTooLong: boolean;
  sendFails: boolean;
}

const cyclePeriod: InvoiceDetail["period"] = {
  id: fixtureCyclePeriodId,
  kind: "class_cycle",
  label: "Đợt 2",
  year: null,
  month: null,
  cycle_no: 2,
  class_id: fixtureCycleClassId,
  class_name: "IELTS 7.0",
  period_start: addDaysIso(localTodayIso(), -7),
  period_end: addDaysIso(localTodayIso(), 21),
};

const monthPeriod: InvoiceDetail["period"] = {
  id: fixturePeriodOpen.id,
  kind: "teacher_month",
  label: `Tháng ${fixturePeriodOpen.month}/${fixturePeriodOpen.year}`,
  year: fixturePeriodOpen.year,
  month: fixturePeriodOpen.month,
  cycle_no: null,
  class_id: null,
  class_name: null,
  period_start: fixturePeriodOpen.period_start,
  period_end: fixturePeriodOpen.period_end,
};

function cycleLine(id: string) {
  return {
    id: `${id}-line`,
    enrollment_id: `${id}-enrollment`,
    class_name: "IELTS 7.0",
    billable_count: 8,
    absent_count: 0,
    unit_price: 250000,
    amount: 2000000,
  };
}

function adjustmentRow(
  invoiceId: string,
  id: string,
  kind: AdjustmentKind,
  amount: number,
  reason: string,
  extra: Partial<Adjustment> = {},
): Adjustment {
  return {
    id,
    invoice_id: invoiceId,
    kind,
    amount,
    reason,
    catalog_item_id: null,
    quantity: null,
    unit_amount: null,
    source_session_id: null,
    reverses_adjustment_id: null,
    created_at: "2026-12-01T03:00:00Z",
    ...extra,
  };
}

function paymentRow(
  id: string,
  amount: number,
  kind: InvoicePayment["kind"] = "receipt",
): InvoicePayment {
  return {
    allocation_id: `${id}-allocation`,
    payment_id: id,
    kind,
    amount,
    received_on: addDaysIso(localTodayIso(), -2),
    method: "transfer",
    reference_code: "CK 0412",
    allocated_by: "auto",
    allocated_at: "2026-12-10T03:00:00Z",
    recorded_by: "teacher-owner",
    recorded_by_name: "Cô Lan",
    is_reversal: false,
    reverses_payment_id: null,
    reversed: false,
    reversed_at: null,
  };
}

function cycleRecord(
  id: string,
  student: string,
  contact: string,
  overrides: Partial<InvoiceRecord>,
): InvoiceRecord {
  return {
    id,
    student_id: `${id}-student`,
    student_name: student,
    contact_id: `${id}-contact`,
    contact_name: contact,
    period: cyclePeriod,
    status: "issued",
    due_on: addDaysIso(localTodayIso(), 7),
    void_reason: null,
    lines: [cycleLine(id)],
    adjustments: [],
    payments: [],
    refunds: [],
    sentTotal: null,
    ...overrides,
  };
}

function seedInvoiceStore(): InvoiceStore {
  const book = (invoiceId: string) =>
    adjustmentRow(invoiceId, `${invoiceId}-book`, "other_charge", 150000, "Giáo trình", {
      catalog_item_id: "catalog-book",
      quantity: 1,
      unit_amount: 150000,
    });
  const records: InvoiceRecord[] = [
    cycleRecord(INVOICE_CYCLE_DRAFT, "Phạm Gia Huy", "Phạm Thị Lan", {
      status: "draft",
      adjustments: [],
    }),
    cycleRecord(INVOICE_CYCLE_ISSUED, "Vũ Minh Châu", "Vũ Thị Hoa", {
      adjustments: [
        book(INVOICE_CYCLE_ISSUED),
        adjustmentRow(
          INVOICE_CYCLE_ISSUED,
          "issued-discount",
          "discount",
          -200000,
          "Anh chị em cùng học",
        ),
      ],
      payments: [paymentRow("payment-issued-1", 500000)],
      sentTotal: 1950000,
    }),
    cycleRecord(INVOICE_CYCLE_CHANGED, "Đỗ Khánh Linh", "Đỗ Văn Nam", {
      adjustments: [book(INVOICE_CYCLE_CHANGED)],
      sentTotal: 2000000,
    }),
    cycleRecord(INVOICE_CYCLE_PAID, "Hoàng Bảo Ngọc", "Hoàng Thị Yến", {
      payments: [paymentRow("payment-paid-1", 2000000)],
      sentTotal: 2000000,
    }),
    cycleRecord(INVOICE_CYCLE_ZERO, "Lý Thanh Tâm", "Lý Văn Phúc", {
      adjustments: [
        adjustmentRow(INVOICE_CYCLE_ZERO, "zero-discount", "discount", -2000000, "Học bổng cả đợt"),
      ],
      sentTotal: 0,
    }),
    {
      id: INVOICE_MONTHLY,
      student_id: "student-multi",
      student_name: "Nguyễn Văn An",
      contact_id: "contact-multi",
      contact_name: "Nguyễn Thị Bình",
      period: monthPeriod,
      status: "draft",
      due_on: null,
      void_reason: null,
      lines: multiClassLines.map((line) => ({
        id: `line-${line.enrollment_id}`,
        enrollment_id: line.enrollment_id,
        class_name: line.class_name,
        billable_count: line.billable_count,
        absent_count: line.absent_count,
        unit_price: line.unit_price,
        amount: line.amount,
      })),
      adjustments: [],
      payments: [],
      refunds: [],
      sentTotal: null,
    },
    cycleRecord(INVOICE_CYCLE_REFUNDED, "Trần Minh Khoa", "Trần Thị Mai", {
      adjustments: [
        adjustmentRow(
          INVOICE_CYCLE_REFUNDED,
          "refunded-reduction",
          "refund",
          -500000,
          "Hoàn học phí: Chuyển nhà",
        ),
      ],
      payments: [
        paymentRow("payment-refunded-1", 2000000),
        paymentRow("payment-refund-payout", -500000, "refund"),
      ],
      refunds: [
        {
          id: REFUND_ID,
          invoice_id: INVOICE_CYCLE_REFUNDED,
          cycle_id: fixtureCyclePeriodId,
          enrollment_id: `${INVOICE_CYCLE_REFUNDED}-enrollment`,
          reason_item_id: "reason-move",
          reason_name: "Chuyển nhà",
          ended_on: addDaysIso(localTodayIso(), -1),
          remaining_sessions: 2,
          suggested_amount: 500000,
          amount: 500000,
          note: null,
          adjustment_id: "refunded-reduction",
          payout_payment_id: "payment-refund-payout",
          created_by: "teacher-owner",
          created_at: "2026-12-12T03:00:00Z",
          cancelled_at: null,
          cancelled_by: null,
        },
      ],
      sentTotal: 2000000,
    }),
  ];
  return {
    viewer: "owner",
    invoices: new Map(records.map((record) => [record.id, record])),
    manualNotices: new Map(),
    noticeTooLong: false,
    sendFails: false,
  };
}

let invoiceStore = seedInvoiceStore();

/** Test hook: who the invoice API answers. */
export function seedInvoiceViewer(viewer: InvoiceViewer) {
  invoiceStore.viewer = viewer;
}

/** Test hook: the cycle notice renders past the message limit. */
export function seedNoticeTooLong() {
  invoiceStore.noticeTooLong = true;
}

/** Test hook: the notice send fails after the issue went through. */
export function seedNoticeSendFails() {
  invoiceStore.sendFails = true;
}

/** Test hook: clears the draft's due date, so it cannot be issued yet. */
export function seedDraftWithoutDueDate() {
  const record = invoiceStore.invoices.get(INVOICE_CYCLE_DRAFT);
  if (record) record.due_on = null;
}

/** Test hook: the refund's payout was reversed, so the money sits with the center again. */
export function seedRefundPayoutReversed() {
  const record = invoiceStore.invoices.get(INVOICE_CYCLE_REFUNDED);
  const payout = record?.payments.find((entry) => entry.payment_id === "payment-refund-payout");
  if (!record || !payout) return;
  payout.reversed = true;
  payout.reversed_at = "2026-12-13T03:00:00Z";
  record.payments.push({
    ...payout,
    allocation_id: "payment-refund-payout-reversal-allocation",
    payment_id: "payment-refund-payout-reversal",
    amount: -payout.amount,
    is_reversal: true,
    reverses_payment_id: payout.payment_id,
    reversed: false,
    reversed_at: null,
  });
}

/** Test hook: the refund as stored, cancelled or not. */
export function refundRecordOf(refundId: string): Readonly<RefundRecord> | undefined {
  for (const record of invoiceStore.invoices.values()) {
    const refund = record.refunds.find((entry) => entry.id === refundId);
    if (refund) return refund;
  }
  return undefined;
}

/** Test hook: the payments currently allocated to an invoice. */
export function invoicePaymentsOf(invoiceId: string): readonly InvoicePayment[] {
  return invoiceStore.invoices.get(invoiceId)?.payments ?? [];
}

/** Test hook: whether an invoice still exists. */
export function invoiceExists(invoiceId: string): boolean {
  return invoiceStore.invoices.has(invoiceId);
}

function sum(values: readonly number[]): number {
  return values.reduce((total, value) => total + value, 0);
}

function invoiceTotals(record: InvoiceRecord) {
  const byKind = (kind: AdjustmentKind) =>
    sum(record.adjustments.filter((row) => row.kind === kind).map((row) => row.amount));
  const tuition = sum(record.lines.map((line) => line.amount));
  const adjustmentTotal = sum(record.adjustments.map((row) => row.amount));
  const totalDue = tuition + adjustmentTotal;
  const paid = sum(record.payments.map((payment) => payment.amount));
  return {
    tuition,
    other_charges: byKind("other_charge"),
    discounts: byKind("discount"),
    adjustments: byKind("adjustment"),
    refunds: byKind("refund"),
    adjustment_total: adjustmentTotal,
    total_due: totalDue,
    paid,
    outstanding: totalDue - paid,
  };
}

function invoiceStatus(record: InvoiceRecord): InvoiceStatus {
  if (record.status !== "issued") return record.status;
  const { total_due: totalDue, paid } = invoiceTotals(record);
  if (totalDue > 0 && paid >= totalDue) return "paid";
  if (paid > 0) return "partially_paid";
  return "issued";
}

function isCycle(record: InvoiceRecord): boolean {
  return record.period.kind === "class_cycle";
}

/** The API's read gate: a cycle invoice is the owner's or a `billing.view_all` holder's. */
function readable(record: InvoiceRecord): boolean {
  return !isCycle(record) || invoiceStore.viewer !== "teacher";
}

function editable(record: InvoiceRecord): boolean {
  const status = invoiceStatus(record);
  if (status === "void" || status === "paid") return false;
  if (isCycle(record)) return invoiceStore.viewer === "owner";
  return invoiceStore.viewer !== "view_all";
}

function notRemovableReason(row: Adjustment, reversedIds: ReadonlySet<string>): string | null {
  if (row.kind === "refund") return "refund";
  if (row.reverses_adjustment_id) return "reversal";
  if (row.source_session_id) return "attendance";
  if (reversedIds.has(row.id)) return "already_reversed";
  return null;
}

function payoutOf(record: InvoiceRecord, refund: RefundRecord): InvoicePayment | undefined {
  return record.payments.find((entry) => entry.payment_id === refund.payout_payment_id);
}

/** The refund as the API answers it: payout state from the payment row, owner-only actions. */
function refundView(record: InvoiceRecord, refund: RefundRecord): Refund {
  const payout = payoutOf(record, refund);
  const payoutState: Refund["payout_state"] = !payout
    ? "none"
    : payout.reversed
      ? "reversed"
      : "live";
  const { total_due: totalDue, paid } = invoiceTotals(record);
  const canCancel =
    invoiceStore.viewer === "owner" &&
    refund.cancelled_at === null &&
    payoutState !== "live" &&
    record.status !== "void";
  return {
    ...refund,
    payout_amount: payout ? Math.abs(payout.amount) : null,
    payout_state: payoutState,
    can_cancel: canCancel,
    can_record_payout: canCancel && Math.min(refund.amount, Math.max(paid - totalDue, 0)) > 0,
  };
}

function findRefund(refundId: string) {
  for (const record of invoiceStore.invoices.values()) {
    const refund = record.refunds.find((entry) => entry.id === refundId);
    if (refund) return { record, refund };
  }
  return undefined;
}

function refundResult(record: InvoiceRecord, refund: RefundRecord) {
  const { total_due: totalDue, paid } = invoiceTotals(record);
  return ok({
    refund: refundView(record, refund),
    invoice: {
      id: record.id,
      status: invoiceStatus(record),
      total_due: totalDue,
      paid_amount: paid,
    },
  });
}

function refundConflict(code: string, message: string) {
  return HttpResponse.json(fail(code, message), { status: 409 });
}

function invoiceDetail(record: InvoiceRecord): InvoiceDetail {
  const canEdit = editable(record);
  const status = invoiceStatus(record);
  const totals = invoiceTotals(record);
  const reversedIds = new Set(
    record.adjustments.flatMap((row) =>
      row.reverses_adjustment_id ? [row.reverses_adjustment_id] : [],
    ),
  );
  const rows = record.adjustments.map((row) => ({
    ...row,
    reversed: reversedIds.has(row.id),
    removable: canEdit && notRemovableReason(row, reversedIds) === null,
  }));
  const ownerDraft = isCycle(record) && invoiceStore.viewer === "owner" && status === "draft";
  let noticeState: NoticeState | null = null;
  if (isCycle(record)) {
    if (record.sentTotal === null) noticeState = "not_sent";
    else noticeState = record.sentTotal === totals.total_due ? "sent" : "changed_after_send";
  }
  return {
    id: record.id,
    student_id: record.student_id,
    student_name: record.student_name,
    contact_id: record.contact_id,
    contact_name: record.contact_name,
    period: record.period,
    status,
    due_on: record.due_on,
    void_reason: record.void_reason,
    lines: record.lines,
    adjustments: {
      other_charge: rows.filter((row) => row.kind === "other_charge"),
      discount: rows.filter((row) => row.kind === "discount"),
      adjustment: rows.filter((row) => row.kind === "adjustment"),
      refund: rows.filter((row) => row.kind === "refund"),
    },
    totals,
    can_edit: canEdit,
    can_issue: ownerDraft && record.due_on !== null,
    can_discard: ownerDraft,
    notice_state: noticeState,
    refunds: record.refunds.map((refund) => refundView(record, refund)),
  };
}

function noticeText(record: InvoiceRecord): string {
  const totals = invoiceTotals(record);
  const lines = [
    `Kính gửi phụ huynh em ${record.student_name},`,
    `Học phí ${record.period.class_name ?? ""} · ${record.period.label}:`,
    ...record.lines.map(
      (line) => `- Học phí ${line.billable_count} buổi: ${formatMoney(line.amount)}`,
    ),
    ...record.adjustments.map((row) => `- ${row.reason}: ${formatMoney(row.amount)}`),
    `Tổng cần đóng: ${formatMoney(totals.total_due)}`,
  ];
  if (record.due_on) lines.push(`Hạn đóng: ${record.due_on.split("-").reverse().join("/")}`);
  if (!invoiceStore.noticeTooLong) lines.push("Cảm ơn quý phụ huynh.");
  return lines.join("\n");
}

const NOTICE_MAX_LENGTH = 640;

/** Syncs a month invoice's adjustments into the "Chốt sổ" review rows. */
function syncReviewAdjustment(record: InvoiceRecord) {
  if (isCycle(record)) return;
  store.adjustmentsByInvoice.set(record.id, sum(record.adjustments.map((row) => row.amount)));
}

/** A change may not take the total below zero, or below what was already paid. */
const totalFloor = (record: InvoiceRecord) =>
  invoiceStatus(record) === "draft" ? 0 : Math.max(invoiceTotals(record).paid, 0);

function notFound() {
  return HttpResponse.json(fail("NOT_FOUND", "invoice not found"), { status: 404 });
}

function conflict(message: string) {
  return HttpResponse.json(fail("CONFLICT", message), { status: 409 });
}

function invalid(fields: Record<string, string>) {
  return HttpResponse.json(fail("VALIDATION_ERROR", "validation failed", fields), { status: 422 });
}

function forbidden() {
  return HttpResponse.json(fail("FORBIDDEN", "insufficient permission"), { status: 403 });
}

interface AdjustmentBody {
  kind?: AdjustmentKind;
  amount?: number;
  reason?: string;
  catalog_item_id?: string | null;
  quantity?: number;
  unit_amount?: number;
}

/** Validates a typed adjustment body as the API does; returns the row to post or a 422. */
function adjustmentFromBody(record: InvoiceRecord, body: AdjustmentBody): Adjustment | Response {
  const kind = body.kind ?? "adjustment";
  const reason = (body.reason ?? "").trim();
  const id = nextId("adjustment-");
  if (kind === "other_charge") {
    const quantity = body.quantity ?? 1;
    if (!Number.isInteger(quantity) || quantity < 1 || quantity > 99) {
      return invalid({ quantity: "must be between 1 and 99" });
    }
    const item = body.catalog_item_id
      ? fixtureCatalog.find((entry) => entry.id === body.catalog_item_id)
      : undefined;
    if (body.catalog_item_id && !item) return invalid({ catalog_item_id: "unknown catalog item" });
    if (item && reason !== "") return invalid({ reason: "must be empty with a catalog item" });
    if (!item && (reason.length < 1 || reason.length > 100)) {
      return invalid({ reason: "must be between 1 and 100 characters" });
    }
    const unit = body.unit_amount ?? item?.default_amount ?? undefined;
    if (unit === undefined) return invalid({ unit_amount: "is required" });
    if (unit <= 0) return invalid({ unit_amount: "must be greater than 0" });
    return adjustmentRow(record.id, id, "other_charge", quantity * unit, item?.name ?? reason, {
      catalog_item_id: item?.id ?? null,
      quantity,
      unit_amount: unit,
      created_at: new Date().toISOString(),
    });
  }
  if (reason.length < 3 || reason.length > 500) {
    return invalid({ reason: "must be between 3 and 500 characters" });
  }
  const amount = body.amount ?? 0;
  if (kind === "discount") {
    if (amount <= 0) return invalid({ amount: "must be greater than 0" });
    return adjustmentRow(record.id, id, "discount", -amount, reason, {
      created_at: new Date().toISOString(),
    });
  }
  if (amount === 0) return invalid({ amount: "must not be zero" });
  return adjustmentRow(record.id, id, "adjustment", amount, reason, {
    created_at: new Date().toISOString(),
  });
}

function invoiceHandlers() {
  return [
    http.get(`${API_URL}/invoices/:invoiceId`, ({ params }) => {
      const record = invoiceStore.invoices.get(params.invoiceId as string);
      if (!record || !readable(record)) return notFound();
      return HttpResponse.json(ok(invoiceDetail(record)));
    }),

    http.post(`${API_URL}/invoices/:invoiceId/adjustments`, async ({ params, request }) => {
      const record = invoiceStore.invoices.get(params.invoiceId as string);
      if (!record || !readable(record)) return notFound();
      const status = invoiceStatus(record);
      if (status === "void") return conflict("invoice is void; adjustments cannot be posted");
      if (status === "paid") {
        return conflict(
          isCycle(record)
            ? "invoice is fully paid; post the charge on the next cycle's invoice instead"
            : "invoice is fully paid; post the adjustment on the next period instead",
        );
      }
      if (!editable(record)) return forbidden();
      const row = adjustmentFromBody(record, (await request.json()) as AdjustmentBody);
      if (row instanceof Response) return row;
      const totals = invoiceTotals(record);
      const floor = totalFloor(record);
      if (row.amount < 0 && totals.total_due + row.amount < floor) {
        return HttpResponse.json(
          fail(
            "ADJUSTMENT_EXCEEDS_TOTAL",
            floor > 0
              ? "the change would take the invoice total below the amount already paid"
              : "the change would take the invoice total below zero",
            undefined,
            { max_decrease: totals.total_due - floor },
          ),
          { status: 409 },
        );
      }
      record.adjustments.push(row);
      syncReviewAdjustment(record);
      return HttpResponse.json(ok(row), { status: 201 });
    }),

    http.delete(`${API_URL}/invoices/:invoiceId/adjustments/:adjustmentId`, ({ params }) => {
      const record = invoiceStore.invoices.get(params.invoiceId as string);
      if (!record || !readable(record)) return notFound();
      const row = record.adjustments.find((entry) => entry.id === params.adjustmentId);
      if (!row)
        return HttpResponse.json(fail("NOT_FOUND", "adjustment not found"), { status: 404 });
      const status = invoiceStatus(record);
      if (status === "void") return conflict("invoice is void; adjustments cannot be removed");
      if (status === "paid")
        return conflict("invoice is fully paid; adjustments cannot be removed");
      if (!editable(record)) return forbidden();
      const reversedIds = new Set(
        record.adjustments.flatMap((entry) =>
          entry.reverses_adjustment_id ? [entry.reverses_adjustment_id] : [],
        ),
      );
      const reason = notRemovableReason(row, reversedIds);
      if (reason) {
        return HttpResponse.json(
          fail("ADJUSTMENT_NOT_REMOVABLE", "this adjustment cannot be removed", undefined, {
            reason,
          }),
          { status: 409 },
        );
      }
      if (status === "draft") {
        record.adjustments = record.adjustments.filter((entry) => entry.id !== row.id);
        syncReviewAdjustment(record);
        return HttpResponse.json(ok({ mode: "deleted", reversal: null }));
      }
      if (invoiceTotals(record).total_due - row.amount < totalFloor(record)) {
        return HttpResponse.json(
          fail(
            "ADJUSTMENT_EXCEEDS_TOTAL",
            "the change would take the invoice total below the amount already paid",
            undefined,
            { max_decrease: invoiceTotals(record).total_due - totalFloor(record) },
          ),
          { status: 409 },
        );
      }
      const reversal = adjustmentRow(
        record.id,
        nextId("adjustment-"),
        row.kind,
        -row.amount,
        row.reason,
        {
          catalog_item_id: row.catalog_item_id,
          quantity: row.quantity,
          unit_amount: row.unit_amount,
          reverses_adjustment_id: row.id,
          created_at: new Date().toISOString(),
        },
      );
      record.adjustments.push(reversal);
      syncReviewAdjustment(record);
      return HttpResponse.json(ok({ mode: "reversed", reversal }));
    }),

    http.post(`${API_URL}/invoices/:invoiceId/issue`, ({ params }) => {
      const record = invoiceStore.invoices.get(params.invoiceId as string);
      if (!record || !readable(record)) return notFound();
      if (!isCycle(record) || invoiceStore.viewer !== "owner") return forbidden();
      if (record.status !== "draft") return conflict("only a draft invoice can be issued");
      if (!record.due_on)
        return invalid({ due_on: "due_on must be set before the invoice is issued" });
      record.status = "issued";
      return HttpResponse.json(ok(invoiceDetail(record)));
    }),

    http.patch(`${API_URL}/invoices/:invoiceId/due-date`, async ({ params, request }) => {
      const record = invoiceStore.invoices.get(params.invoiceId as string);
      if (!record || !readable(record)) return notFound();
      if (!isCycle(record) || invoiceStore.viewer !== "owner") return forbidden();
      const status = invoiceStatus(record);
      if (status === "paid" || status === "void") {
        return conflict("a paid or void invoice keeps its due date");
      }
      const body = (await request.json()) as { due_on?: string };
      if (!body.due_on || !/^\d{4}-\d{2}-\d{2}$/.test(body.due_on)) {
        return invalid({ due_on: "must be a date" });
      }
      record.due_on = body.due_on;
      return HttpResponse.json(ok(invoiceDetail(record)));
    }),

    http.delete(`${API_URL}/invoices/:invoiceId`, ({ params }) => {
      const record = invoiceStore.invoices.get(params.invoiceId as string);
      if (!record || !readable(record)) return notFound();
      if (!isCycle(record) || invoiceStore.viewer !== "owner") return forbidden();
      if (record.status !== "draft") return conflict("only a draft cycle invoice can be deleted");
      invoiceStore.invoices.delete(record.id);
      return new HttpResponse(null, { status: 204 });
    }),

    http.get(`${API_URL}/invoices/:invoiceId/notice-preview`, ({ params }) => {
      const record = invoiceStore.invoices.get(params.invoiceId as string);
      if (!record || !readable(record) || !isCycle(record)) return notFound();
      const text = noticeText(record);
      const totals = invoiceTotals(record);
      const tooLong = invoiceStore.noticeTooLong;
      return HttpResponse.json(
        ok({
          invoice_id: record.id,
          contact_id: record.contact_id,
          text,
          char_count: tooLong ? NOTICE_MAX_LENGTH + 120 : text.length,
          max_length: NOTICE_MAX_LENGTH,
          trimmed: tooLong ? ["contact", "thanks"] : [],
          too_long: tooLong,
          longest_charges: tooLong ? ["Phí thi thử tiếng Anh cấp độ quốc tế"] : [],
          total_due: totals.total_due,
          amount_to_pay: Math.max(totals.outstanding, 0),
          due_on: record.due_on,
        }),
      );
    }),

    http.post(
      `${API_URL}/billing-periods/:periodId/notifications/bulk`,
      async ({ params, request }) => {
        const body = (await request.json()) as {
          purpose?: string;
          channel?: string;
          class_id?: string;
          contact_ids?: string[];
        };
        if (!body.class_id) return conflict("class_id is required for a class cycle");
        if (invoiceStore.sendFails) {
          return conflict("the linked Zalo session has expired; relink the account first");
        }
        const targets = [...invoiceStore.invoices.values()].filter(
          (record) =>
            record.period.id === params.periodId &&
            record.status !== "draft" &&
            (body.contact_ids ?? []).includes(record.contact_id),
        );
        if (targets.length === 0) return conflict("the cycle has no issued invoice to send");
        const personal = body.channel === "zalo_personal";
        const rows = targets.map((record) => {
          const notificationId = nextId("notification-");
          const total = invoiceTotals(record).total_due;
          if (personal) record.sentTotal = total;
          else invoiceStore.manualNotices.set(notificationId, { invoiceId: record.id, total });
          return {
            notification_id: notificationId,
            contact_id: record.contact_id,
            contact_name: record.contact_name,
            channel: personal ? "zalo_personal" : "zalo_manual",
            status: "queued",
            message_text: noticeText(record),
          };
        });
        return HttpResponse.json(
          ok({
            queued_count: rows.length,
            personal_queued_count: personal ? rows.length : 0,
            rows,
          }),
          { status: 201 },
        );
      },
    ),

    http.post(`${API_URL}/notifications/mark-sent`, async ({ request }) => {
      const body = (await request.json()) as { ids?: string[] };
      for (const id of body.ids ?? []) {
        const notice = invoiceStore.manualNotices.get(id);
        const record = notice ? invoiceStore.invoices.get(notice.invoiceId) : undefined;
        if (notice && record) record.sentTotal = notice.total;
        invoiceStore.manualNotices.delete(id);
      }
      return HttpResponse.json(ok({ updated: body.ids?.length ?? 0 }));
    }),

    http.get(`${API_URL}/invoices/:invoiceId/payments`, ({ params }) => {
      const record = invoiceStore.invoices.get(params.invoiceId as string);
      if (!record || !readable(record)) return notFound();
      return HttpResponse.json(ok({ items: record.payments }));
    }),

    http.post(`${API_URL}/payments/:paymentId/reverse`, async ({ params, request }) => {
      const body = (await request.json()) as { reason?: string };
      const reason = (body.reason ?? "").trim();
      if (reason.length < 3 || reason.length > 1000) {
        return invalid({ reason: "must be between 3 and 1000 characters" });
      }
      for (const record of invoiceStore.invoices.values()) {
        const payment = record.payments.find((entry) => entry.payment_id === params.paymentId);
        if (!payment) continue;
        if (payment.reversed || payment.is_reversal) {
          return conflict("payment has already been reversed, or is itself a reversal entry");
        }
        const livePayout =
          payment.kind === "receipt" &&
          record.refunds.some(
            (refund) =>
              refund.cancelled_at === null && payoutOf(record, refund)?.reversed === false,
          );
        if (livePayout) {
          return HttpResponse.json(
            fail(
              "REVERSE_REFUND_PAYOUT_FIRST",
              "a refund payout depends on this receipt; reverse the payout first",
              undefined,
              { invoice_ids: [record.id] },
            ),
            { status: 409 },
          );
        }
        const reversedAt = new Date().toISOString();
        payment.reversed = true;
        payment.reversed_at = reversedAt;
        const reversalId = nextId("payment-");
        record.payments.push({
          ...payment,
          allocation_id: `${reversalId}-allocation`,
          payment_id: reversalId,
          amount: -payment.amount,
          received_on: localTodayIso(),
          is_reversal: true,
          reverses_payment_id: payment.payment_id,
          reversed: false,
          reversed_at: null,
        });
        return HttpResponse.json(ok({ id: reversalId }), { status: 201 });
      }
      return HttpResponse.json(fail("NOT_FOUND", "payment not found"), { status: 404 });
    }),

    http.post(`${API_URL}/refunds/:refundId/payout`, ({ params }) => {
      if (invoiceStore.viewer !== "owner") return forbidden();
      const found = findRefund(params.refundId as string);
      if (!found) return HttpResponse.json(fail("NOT_FOUND", "refund not found"), { status: 404 });
      const { record, refund } = found;
      if (refund.cancelled_at !== null) {
        return refundConflict("REFUND_CANCELLED", "refund is cancelled");
      }
      if (payoutOf(record, refund)?.reversed === false) {
        return refundConflict("REFUND_PAYOUT_LIVE", "refund payout is still live");
      }
      const { total_due: totalDue, paid } = invoiceTotals(record);
      const amount = Math.min(refund.amount, Math.max(paid - totalDue, 0));
      if (amount <= 0) {
        return refundConflict("REFUND_NOT_OVER_COLLECTED", "invoice is not over-collected");
      }
      const payoutId = nextId("payment-");
      record.payments.push({
        ...paymentRow(payoutId, -amount, "refund"),
        received_on: localTodayIso(),
      });
      refund.payout_payment_id = payoutId;
      return HttpResponse.json(refundResult(record, refund));
    }),

    http.post(`${API_URL}/refunds/:refundId/cancel`, ({ params }) => {
      if (invoiceStore.viewer !== "owner") return forbidden();
      const found = findRefund(params.refundId as string);
      if (!found) return HttpResponse.json(fail("NOT_FOUND", "refund not found"), { status: 404 });
      const { record, refund } = found;
      if (refund.cancelled_at !== null) {
        return refundConflict("REFUND_CANCELLED", "refund is cancelled");
      }
      if (payoutOf(record, refund)?.reversed === false) {
        return refundConflict("REFUND_PAYOUT_LIVE", "refund payout is still live");
      }
      record.adjustments.push(
        adjustmentRow(
          record.id,
          nextId("adjustment-"),
          "refund",
          refund.amount,
          "Huỷ hoàn học phí",
          {
            reverses_adjustment_id: refund.adjustment_id,
          },
        ),
      );
      refund.cancelled_at = new Date().toISOString();
      refund.cancelled_by = "teacher-owner";
      return HttpResponse.json(refundResult(record, refund));
    }),

    http.get(`${API_URL}/billing-catalog`, ({ request }) => {
      const kind = new URL(request.url).searchParams.get("kind");
      const items = kind ? fixtureCatalog.filter((item) => item.kind === kind) : fixtureCatalog;
      return HttpResponse.json(ok(items));
    }),
  ];
}

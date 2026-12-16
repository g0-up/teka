import { http, HttpResponse } from "msw";

import type { InvoicePayment, Period } from "@/features/billing";
import type { Class } from "@/features/roster";
import type { Session } from "@/features/sessions";
import {
  cycleInvoiceSchema,
  type CycleDetail,
  type CycleInvoice,
  type CycleSummary,
  type CycleTrackEntry,
} from "@/features/tuition";
import { addDaysIso, localTodayIso } from "@/lib/utils";
import { API_URL, fail, listMeta, ok, primaryTeacher } from "@/test/msw/handlers";

import type {
  AllocationResponse,
  BulkSendRow,
  ClassCollectionRow,
  CollectionCycle,
  CollectionPeriod,
  CollectionsSummary,
  ContactBalanceRow,
  NoticeState,
  NotificationRow,
  OutstandingRow,
  PaymentResponse,
  RecordPaymentInput,
} from "../schemas/collections-schemas";

export const fixturePeriod: Period = {
  id: "c0000000-0000-4000-8000-000000000001",
  year: 2026,
  month: 8,
  period_start: "2026-08-01",
  period_end: "2026-08-31",
  status: "open",
  closed_at: null,
};

export const classMath: Class = {
  id: "c1000000-0000-4000-8000-000000000001",
  name: "Toán 6A",
  teacher_id: "c2000000-0000-4000-8000-000000000001",
  start_date: "2026-01-05",
  end_date: null,
  default_unit_price: 150000,
  status: "active",
  schedules: [],
  created_at: "2026-01-01T08:00:00Z",
  my_staff_roles: [],
  student_count: 0,
  teacher_placeholder: false,
  code: "",
  tags: [],
  recruiting: false,
  note: null,
  phase: "running",
  course: null,
  parent_class_id: null,
  lineage_note: null,
  room: "",
  study_mode: "scheduled",
  next_class_id: null,
  tuition: { model: "per_session", session_count: null, due_days: null, remind_at: null },
};

export const classEnglish: Class = {
  id: "c1000000-0000-4000-8000-000000000002",
  name: "Anh Văn 7B",
  teacher_id: "c2000000-0000-4000-8000-000000000002",
  start_date: "2026-01-05",
  end_date: null,
  default_unit_price: 150000,
  status: "active",
  schedules: [],
  created_at: "2026-01-01T08:00:00Z",
  my_staff_roles: [],
  student_count: 0,
  teacher_placeholder: false,
  code: "",
  tags: [],
  recruiting: false,
  note: null,
  phase: "running",
  course: null,
  parent_class_id: null,
  lineage_note: null,
  room: "",
  study_mode: "scheduled",
  next_class_id: null,
  tuition: { model: "per_session", session_count: null, due_days: null, remind_at: null },
};

/** No sessions fell in the fixture period — never produces a collections/invoice row. */
export const classEmpty: Class = {
  id: "c1000000-0000-4000-8000-000000000003",
  name: "Vẽ 5A",
  teacher_id: "c2000000-0000-4000-8000-000000000003",
  start_date: "2026-01-05",
  end_date: null,
  default_unit_price: 150000,
  status: "active",
  schedules: [],
  created_at: "2026-01-01T08:00:00Z",
  my_staff_roles: [],
  student_count: 0,
  teacher_placeholder: false,
  code: "",
  tags: [],
  recruiting: false,
  note: null,
  phase: "running",
  course: null,
  parent_class_id: null,
  lineage_note: null,
  room: "",
  study_mode: "scheduled",
  next_class_id: null,
  tuition: { model: "per_session", session_count: null, due_days: null, remind_at: null },
};

// --- Contacts ---
// Two children in two different classes, both fully paid.
export const contactTwoChildren = {
  id: "c2000000-0000-4000-8000-000000000001",
  full_name: "Phạm Văn Hùng",
  phone: "+84987654321",
};

/** Single child, fully unpaid this period. */
export const contactSingleChildOwing = {
  id: "c2000000-0000-4000-8000-000000000002",
  full_name: "Nguyễn Thị Lan",
  phone: "+84912345678",
};

/** Single child, partially paid this period — the underpayment/shortfall case. */
export const contactUnderpaid = {
  id: "c2000000-0000-4000-8000-000000000003",
  full_name: "Trần Văn Bình",
  phone: "+84900000000",
};

/** Two children across two classes, both still unpaid — the record-payment target. */
export const contactTwoChildrenOwing = {
  id: "c2000000-0000-4000-8000-000000000004",
  full_name: "Lê Thị Mai",
  phone: "+84911111111",
};

interface Invoice {
  id: string;
  contact_id: string;
  contact_name: string;
  phone: string;
  student_id: string;
  student_name: string;
  class_id: string;
  class_name: string;
  billable_count: number;
  absent_count: number;
  line_amount: number;
  total_due: number;
  paid_amount: number;
  outstanding: number;
}

export const invoiceStudentA1 = "c3000000-0000-4000-8000-000000000001";
export const invoiceStudentA2 = "c3000000-0000-4000-8000-000000000002";
export const invoiceStudentB = "c3000000-0000-4000-8000-000000000003";
export const invoiceStudentC = "c3000000-0000-4000-8000-000000000004";
export const invoiceStudentD1 = "c3000000-0000-4000-8000-000000000005";
export const invoiceStudentD2 = "c3000000-0000-4000-8000-000000000006";

function buildInvoices(): Invoice[] {
  return [
    {
      id: invoiceStudentA1,
      contact_id: contactTwoChildren.id,
      contact_name: contactTwoChildren.full_name,
      phone: contactTwoChildren.phone,
      student_id: "c4000000-0000-4000-8000-000000000001",
      student_name: "Phạm Minh Anh",
      class_id: classMath.id,
      class_name: classMath.name,
      billable_count: 8,
      absent_count: 0,
      line_amount: 500000,
      total_due: 500000,
      paid_amount: 500000,
      outstanding: 0,
    },
    {
      id: invoiceStudentA2,
      contact_id: contactTwoChildren.id,
      contact_name: contactTwoChildren.full_name,
      phone: contactTwoChildren.phone,
      student_id: "c4000000-0000-4000-8000-000000000002",
      student_name: "Phạm Minh Châu",
      class_id: classEnglish.id,
      class_name: classEnglish.name,
      billable_count: 6,
      absent_count: 1,
      line_amount: 450000,
      total_due: 450000,
      paid_amount: 450000,
      outstanding: 0,
    },
    {
      id: invoiceStudentB,
      contact_id: contactSingleChildOwing.id,
      contact_name: contactSingleChildOwing.full_name,
      phone: contactSingleChildOwing.phone,
      student_id: "c4000000-0000-4000-8000-000000000003",
      student_name: "Nguyễn Minh Khôi",
      class_id: classMath.id,
      class_name: classMath.name,
      billable_count: 8,
      absent_count: 0,
      line_amount: 500000,
      total_due: 500000,
      paid_amount: 0,
      outstanding: 500000,
    },
    {
      id: invoiceStudentC,
      contact_id: contactUnderpaid.id,
      contact_name: contactUnderpaid.full_name,
      phone: contactUnderpaid.phone,
      student_id: "c4000000-0000-4000-8000-000000000004",
      student_name: "Trần Gia Bảo",
      class_id: classMath.id,
      class_name: classMath.name,
      billable_count: 8,
      absent_count: 0,
      line_amount: 500000,
      total_due: 500000,
      paid_amount: 300000,
      outstanding: 200000,
    },
    {
      id: invoiceStudentD1,
      contact_id: contactTwoChildrenOwing.id,
      contact_name: contactTwoChildrenOwing.full_name,
      phone: contactTwoChildrenOwing.phone,
      student_id: "c4000000-0000-4000-8000-000000000005",
      student_name: "Lê Gia Hân",
      class_id: classMath.id,
      class_name: classMath.name,
      billable_count: 8,
      absent_count: 0,
      line_amount: 500000,
      total_due: 500000,
      paid_amount: 0,
      outstanding: 500000,
    },
    {
      id: invoiceStudentD2,
      contact_id: contactTwoChildrenOwing.id,
      contact_name: contactTwoChildrenOwing.full_name,
      phone: contactTwoChildrenOwing.phone,
      student_id: "c4000000-0000-4000-8000-000000000006",
      student_name: "Lê Gia Bảo",
      class_id: classEnglish.id,
      class_name: classEnglish.name,
      billable_count: 6,
      absent_count: 1,
      line_amount: 450000,
      total_due: 450000,
      paid_amount: 0,
      outstanding: 450000,
    },
  ];
}

type StoredPayment = PaymentResponse;

interface StoredNotification {
  id: string;
  contact_id: string;
  contact_name: string;
  phone: string | null;
  channel: "zalo_manual" | "zalo_zns" | "sms" | "zalo_personal";
  purpose: "statements" | "reminder";
  status: "queued" | "sent" | "delivered" | "failed";
  error_message: string | null;
  run_id: string | null;
  sent_at: string | null;
  created_at: string;
  message_text: string;
}

interface StoredRun {
  id: string;
  status: "running" | "completed" | "interrupted" | "expired";
  purpose: "statements" | "reminder";
  notification_ids: string[];
}

/**
 * Contacts the teacher has bound to a Zalo friend. Lan and Mai are mapped;
 * Hùng and Bình are not — so a statements send splits 2 auto / 2 manual and a
 * reminder send (Hùng fully paid) splits 2 auto / 1 manual.
 */
export const zaloMappedContacts: Record<string, { zalo_user_id: string; zalo_name: string }> = {
  [contactSingleChildOwing.id]: { zalo_user_id: "zalo-uid-lan", zalo_name: "Lan Nguyễn" },
  [contactTwoChildrenOwing.id]: { zalo_user_id: "zalo-uid-mai", zalo_name: "Mai Lê" },
};

// --- Cycle classes ---
// The month fixtures above stay untouched by these: the cycle invoices belong
// to their own contacts, so a month payment's oldest-first split never walks
// into a cycle invoice.

/** The day the fake API reckons overdue from. */
export const collectionsServerToday = "2026-12-17";

export const cycleClass: Class = {
  ...classMath,
  id: "c1000000-0000-4000-8000-000000000004",
  name: "Toán 7C",
  tuition: { model: "cycle", session_count: 8, due_days: 7, remind_at: 2 },
};

export const cycleClassQuiet: Class = {
  ...classEnglish,
  id: "c1000000-0000-4000-8000-000000000005",
  name: "Anh Văn 8A",
  tuition: { model: "cycle", session_count: 12, due_days: 7, remind_at: 3 },
};

/** Đợt 2 of Toán 7C: one buổi left, so it is ending soon. */
export const fixtureCycleId = "c5000000-0000-4000-8000-000000000002";
/** Đợt 1 of Anh Văn 8A: running, nothing billed yet. */
export const quietCycleId = "c5000000-0000-4000-8000-000000000011";

/** Issued, nothing paid, past its due date. */
export const contactCycleOwing = {
  id: "c2000000-0000-4000-8000-000000000005",
  full_name: "Võ Thị Hạnh",
  phone: "+84933333333",
};

/** Issued and partly paid; the parent was already told. */
export const contactCyclePartial = {
  id: "c2000000-0000-4000-8000-000000000006",
  full_name: "Đặng Văn Toàn",
  phone: "+84944444444",
};

/** Only a draft invoice, never sent. */
export const contactCycleDraft = {
  id: "c2000000-0000-4000-8000-000000000007",
  full_name: "Bùi Văn Long",
  phone: "+84955555555",
};

export const cycleInvoiceOwing = "c3000000-0000-4000-8000-000000000011";
export const cycleInvoicePartial = "c3000000-0000-4000-8000-000000000012";
export const cycleInvoiceDraft = "c3000000-0000-4000-8000-000000000013";

export const cycleStudentOwing = "Võ Minh Quân";
export const cycleStudentPartial = "Đặng Gia Huy";
export const cycleStudentDraft = "Bùi Thu Trang";

/** Mon/Wed/Fri dates of Đợt 2; the last one has no session row yet. */
export const fixtureCycleDates = [
  "2026-12-02",
  "2026-12-04",
  "2026-12-07",
  "2026-12-09",
  "2026-12-11",
  "2026-12-14",
  "2026-12-16",
  "2026-12-18",
] as const;

const CYCLE_UNIT_PRICE = 150000;

interface StoredCycleInvoice extends CycleInvoice {
  phone: string;
  notice_state: NoticeState;
}

interface StoredCycle {
  summary: CycleSummary;
  className: string;
  track: CycleTrackEntry[];
}

function buildTrack(dates: readonly string[], heldThrough: string): CycleTrackEntry[] {
  return dates.map((date, index) => ({
    date,
    position: index + 1,
    status: date <= heldThrough ? "held" : "planned",
    counted: true,
    off_schedule: false,
    cancel_reason: null,
    session_id: date <= heldThrough ? `session-${date}` : null,
  }));
}

function buildStoredCycleInvoice(
  overrides: Partial<StoredCycleInvoice> &
    Pick<StoredCycleInvoice, "id" | "cycle_id" | "student_name" | "contact_id" | "contact_name">,
): StoredCycleInvoice {
  const quantity = overrides.quantity ?? 8;
  return {
    enrollment_id: `enrollment-${overrides.id}`,
    student_id: `student-${overrides.id}`,
    status: "issued",
    quantity,
    unit_price: CYCLE_UNIT_PRICE,
    current_charge: quantity * CYCLE_UNIT_PRICE,
    adjustment_total: 0,
    total_due: quantity * CYCLE_UNIT_PRICE,
    paid_amount: 0,
    due_on: "2026-12-09",
    created_at: "2026-11-25T08:00:00Z",
    phone: "",
    notice_state: "not_sent",
    ...overrides,
  };
}

function seedCycles(): StoredCycle[] {
  return [
    {
      className: cycleClass.name,
      track: buildTrack(fixtureCycleDates, "2026-12-16"),
      summary: {
        id: fixtureCycleId,
        class_id: cycleClass.id,
        no: 2,
        session_count: 8,
        unit_price: CYCLE_UNIT_PRICE,
        anchor_start: "2026-12-02",
        first: "2026-12-02",
        last: "2026-12-18",
        passed: 7,
        remaining: 1,
        due_on: "2026-12-09",
        running: true,
        ending_soon: true,
        can_delete: false,
        frozen: false,
        coverage_until: null,
        invoices: emptyStats(),
      },
    },
    {
      className: cycleClassQuiet.name,
      track: buildTrack(["2026-12-15", "2026-12-17", "2026-12-22"], "2026-12-15"),
      summary: {
        id: quietCycleId,
        class_id: cycleClassQuiet.id,
        no: 1,
        session_count: 12,
        unit_price: CYCLE_UNIT_PRICE,
        anchor_start: "2026-12-15",
        first: "2026-12-15",
        last: "2027-01-21",
        passed: 1,
        remaining: 11,
        due_on: "2026-12-22",
        running: true,
        ending_soon: false,
        can_delete: true,
        frozen: false,
        coverage_until: null,
        invoices: emptyStats(),
      },
    },
  ];
}

function seedCycleInvoices(): StoredCycleInvoice[] {
  return [
    buildStoredCycleInvoice({
      id: cycleInvoiceOwing,
      cycle_id: fixtureCycleId,
      student_name: cycleStudentOwing,
      contact_id: contactCycleOwing.id,
      contact_name: contactCycleOwing.full_name,
      phone: contactCycleOwing.phone,
    }),
    buildStoredCycleInvoice({
      id: cycleInvoicePartial,
      cycle_id: fixtureCycleId,
      student_name: cycleStudentPartial,
      contact_id: contactCyclePartial.id,
      contact_name: contactCyclePartial.full_name,
      phone: contactCyclePartial.phone,
      status: "partially_paid",
      paid_amount: 500000,
      due_on: "2026-12-20",
      notice_state: "sent",
    }),
    buildStoredCycleInvoice({
      id: cycleInvoiceDraft,
      cycle_id: fixtureCycleId,
      student_name: cycleStudentDraft,
      contact_id: contactCycleDraft.id,
      contact_name: contactCycleDraft.full_name,
      phone: contactCycleDraft.phone,
      status: "draft",
    }),
  ];
}

/** Requests the cycle-side handlers received, for assertions on what was sent. */
export interface CollectionsRequestLog {
  payments: RecordPaymentInput[];
  reversals: { paymentId: string; reason: string }[];
  reminders: { periodId: string; body: Record<string, unknown> }[];
  cancellations: { classId: string; date: string; reason: string; via: "session" | "date" }[];
  opens: { classId: string; body: Record<string, unknown> }[];
}

function emptyLog(): CollectionsRequestLog {
  return { payments: [], reversals: [], reminders: [], cancellations: [], opens: [] };
}

interface Store {
  classes: Class[];
  invoices: Invoice[];
  cycles: StoredCycle[];
  cycleInvoices: StoredCycleInvoice[];
  /**
   * The caller is neither the owner nor a `billing.view_all` holder: cycle
   * reads answer 404, the outstanding list keeps month rows only and cycle
   * allocations come back without their invoice figures.
   */
  cycleMoneyHidden: boolean;
  /** Session ids whose attendance is confirmed: cancelling them is refused. */
  confirmedSessions: Set<string>;
  log: CollectionsRequestLog;
  payments: Map<string, StoredPayment>;
  notifications: StoredNotification[];
  run: StoredRun | null;
  /** Contact ids whose run row must fail (with this reason) instead of delivering. */
  runFailures: Map<string, string>;
  /** When true, snapshot reads stop advancing the run — it stays running. */
  runHeld: boolean;
  /** Mapped contacts the preview reports as not (yet) Zalo friends. */
  notFriendContacts: Set<string>;
  /** The preview's `max_run_size`; 0 means no cap, like the real config default. */
  previewMaxRunSize: number;
}

function seedCollectionsStore(): Store {
  return {
    classes: [
      { ...classMath },
      { ...classEnglish },
      { ...classEmpty },
      { ...cycleClass },
      { ...cycleClassQuiet },
    ],
    invoices: buildInvoices(),
    cycles: seedCycles(),
    cycleInvoices: seedCycleInvoices(),
    cycleMoneyHidden: false,
    confirmedSessions: new Set(),
    log: emptyLog(),
    payments: new Map(),
    notifications: [],
    run: null,
    runFailures: new Map(),
    runHeld: false,
    notFriendContacts: new Set(),
    previewMaxRunSize: 0,
  };
}

let store = seedCollectionsStore();

export function resetCollectionsStore() {
  store = seedCollectionsStore();
}

/** What the handlers received since the last reset. */
export function getCollectionsRequestLog(): CollectionsRequestLog {
  return store.log;
}

/** Answers as the API does to a caller outside the cycle-money gate. */
export function hideCycleMoney() {
  store.cycleMoneyHidden = true;
}

/** Marks a held session of Đợt 2 as attendance-confirmed. */
export function confirmCycleSession(date: string) {
  store.confirmedSessions.add(`session-${date}`);
}

/** Records a payment straight into the fake ledger, as if taken earlier. */
export function seedPayment(input: RecordPaymentInput): PaymentResponse {
  const result = applyPayment(input);
  if ("error" in result) throw new Error(`seedPayment refused with ${result.error.status}`);
  return result.payment;
}

/** The cycle invoice as the fake API holds it now. */
export function getCycleInvoice(invoiceId: string): CycleInvoice | undefined {
  return store.cycleInvoices.find((invoice) => invoice.id === invoiceId);
}

/** The track of a cycle as the fake API holds it now. */
export function getCycleTrack(cycleId: string): readonly CycleTrackEntry[] {
  return store.cycles.find((cycle) => cycle.summary.id === cycleId)?.track ?? [];
}

/** Discounts an issued cycle invoice down to nothing owed, as a full waiver would. */
export function waiveCycleInvoice(invoiceId: string) {
  const invoice = store.cycleInvoices.find((item) => item.id === invoiceId);
  if (!invoice) throw new Error(`no cycle invoice ${invoiceId}`);
  invoice.adjustment_total = -invoice.current_charge;
  invoice.total_due = 0;
}

/**
 * Refunds `amount` off an issued cycle invoice as the API would: the total
 * drops by the reduction and, when what was collected now exceeds it, the
 * excess goes back to the parent as a refund payout on the invoice.
 */
export function refundCycleInvoice(invoiceId: string, amount: number) {
  const invoice = store.cycleInvoices.find((item) => item.id === invoiceId);
  if (!invoice) throw new Error(`no cycle invoice ${invoiceId}`);
  invoice.adjustment_total -= amount;
  invoice.total_due -= amount;
  const payout = Math.min(amount, Math.max(invoice.paid_amount - invoice.total_due, 0));
  if (payout > 0) {
    addPaid(invoiceId, -payout);
    const payment: StoredPayment = {
      id: nextId("payment-"),
      contact_id: invoice.contact_id,
      kind: "refund",
      amount: payout,
      method: "cash",
      received_on: collectionsServerToday,
      reference_code: null,
      note: null,
      reverses_payment_id: null,
      reversed_at: null,
      target_invoice_id: invoiceId,
      allocations: [allocationOf(invoiceId, payout, "manual")],
      unallocated_amount: 0,
      created_at: new Date().toISOString(),
    };
    store.payments.set(payment.id, payment);
  }
  invoice.status = cycleStatusOf(invoice);
}

/** Moves money onto an invoice behind the screen's back, as another collector would. */
export function payElsewhere(invoiceId: string, amount: number) {
  addPaid(invoiceId, amount);
}

/** Makes the run row for this contact fail with `reason` instead of delivering. */
export function failRunRowFor(contactId: string, reason: string) {
  store.runFailures.set(contactId, reason);
}

/** Moves a mapped contact into the preview's `mapped_not_friend` bucket. */
export function markZaloNotFriend(contactId: string) {
  store.notFriendContacts.add(contactId);
}

/** Sets the preview's `max_run_size` cap (0 = no cap). */
export function setPreviewMaxRunSize(size: number) {
  store.previewMaxRunSize = size;
}

/** Freezes run progression so a test can act while the run is still running. */
export function holdRunProgress() {
  store.runHeld = true;
}

/** Simulates a server restart mid-run: the run stops advancing until resumed. */
export function interruptRun() {
  if (store.run) {
    store.run.status = "interrupted";
  }
}

/**
 * Seeds a run already half-way through delivering — what a teacher who closed
 * the tab mid-run finds when they reopen the page: one row delivered, one
 * still queued, nothing generated in this session.
 */
export function seedRunMidFlight() {
  const runId = nextId("run-");
  const delivered: StoredNotification = {
    id: nextId("notification-"),
    contact_id: contactSingleChildOwing.id,
    contact_name: contactSingleChildOwing.full_name,
    phone: contactSingleChildOwing.phone,
    channel: "zalo_personal",
    purpose: "statements",
    status: "delivered",
    error_message: null,
    run_id: runId,
    sent_at: new Date().toISOString(),
    created_at: new Date().toISOString(),
    message_text: messageTextFor(contactSingleChildOwing.id, "statements"),
  };
  const queued: StoredNotification = {
    id: nextId("notification-"),
    contact_id: contactTwoChildrenOwing.id,
    contact_name: contactTwoChildrenOwing.full_name,
    phone: contactTwoChildrenOwing.phone,
    channel: "zalo_personal",
    purpose: "statements",
    status: "queued",
    error_message: null,
    run_id: runId,
    sent_at: null,
    created_at: new Date().toISOString(),
    message_text: messageTextFor(contactTwoChildrenOwing.id, "statements"),
  };
  store.notifications.push(delivered, queued);
  store.run = {
    id: runId,
    status: "running",
    purpose: "statements",
    notification_ids: [delivered.id, queued.id],
  };
}

/**
 * A failed personal row left behind by an earlier, finished run. Its reason
 * belongs to that old run only — a newer run's banner must not adopt it.
 */
export function seedOldRunFailure(reason: string) {
  store.notifications.push({
    id: nextId("notification-"),
    contact_id: contactUnderpaid.id,
    contact_name: contactUnderpaid.full_name,
    phone: contactUnderpaid.phone,
    channel: "zalo_personal",
    purpose: "statements",
    status: "failed",
    error_message: reason,
    run_id: nextId("run-"),
    sent_at: null,
    created_at: new Date().toISOString(),
    message_text: messageTextFor(contactUnderpaid.id, "statements"),
  });
}

let idCounter = 0;
function nextId(prefix: string) {
  idCounter += 1;
  return `${prefix}${String(idCounter).padStart(8, "0")}`;
}

/** Mirrors the API: a row with nothing due is never "paid", only money received makes it partial. */
function paymentStatusOf(paidAmount: number, totalDue: number): "unpaid" | "partial" | "paid" {
  if (totalDue > 0 && paidAmount >= totalDue) {
    return "paid";
  }
  if (paidAmount > 0) {
    return "partial";
  }
  return "unpaid";
}

function buildContactRows(): ContactBalanceRow[] {
  const byContact = new Map<string, Invoice[]>();
  for (const invoice of store.invoices) {
    const list = byContact.get(invoice.contact_id) ?? [];
    list.push(invoice);
    byContact.set(invoice.contact_id, list);
  }
  const rows: ContactBalanceRow[] = [];
  for (const [contactId, invoices] of byContact) {
    const totalDue = invoices.reduce((sum, inv) => sum + inv.total_due, 0);
    const totalPaid = invoices.reduce((sum, inv) => sum + inv.paid_amount, 0);
    rows.push({
      contact_id: contactId,
      full_name: invoices[0]!.contact_name,
      phone: invoices[0]!.phone,
      contact_archived: false,
      student_count: invoices.length,
      total_due: totalDue,
      total_paid: totalPaid,
      outstanding: totalDue - totalPaid,
      payment_status: paymentStatusOf(totalPaid, totalDue),
      invoices: invoices.map((inv) => ({
        invoice_id: inv.id,
        student_name: inv.student_name,
        total_due: inv.total_due,
        paid_amount: inv.paid_amount,
        outstanding: inv.outstanding,
      })),
    });
  }
  return rows;
}

function toClassRow(invoice: Invoice): ClassCollectionRow {
  return {
    invoice_id: invoice.id,
    student_id: invoice.student_id,
    student_name: invoice.student_name,
    contact_id: invoice.contact_id,
    contact_name: invoice.contact_name,
    class_name: invoice.class_name,
    billable_count: invoice.billable_count,
    absent_count: invoice.absent_count,
    line_amount: invoice.line_amount,
    invoice_total_due: invoice.total_due,
    invoice_paid_amount: invoice.paid_amount,
    invoice_outstanding: invoice.outstanding,
    payment_status: paymentStatusOf(invoice.paid_amount, invoice.total_due),
  };
}

function buildSummary(): CollectionsSummary {
  const rows = buildContactRows();
  const invoices = store.invoices;
  return {
    student_count: invoices.length,
    contact_count: rows.length,
    total_due: invoices.reduce((sum, inv) => sum + inv.total_due, 0),
    total_paid: invoices.reduce((sum, inv) => sum + inv.paid_amount, 0),
    total_outstanding: invoices.reduce((sum, inv) => sum + inv.outstanding, 0),
    paid_contact_count: rows.filter((row) => row.payment_status === "paid").length,
    unpaid_contact_count: rows.filter((row) => row.payment_status === "unpaid").length,
    partial_contact_count: rows.filter((row) => row.payment_status === "partial").length,
    unallocated_credit: 0,
  };
}

// --- One ledger over month and cycle invoices, as the payment endpoints see it ---

function emptyStats(): CycleSummary["invoices"] {
  return {
    count: 0,
    draft: 0,
    issued: 0,
    partially_paid: 0,
    paid: 0,
    void: 0,
    total_due: 0,
    total_paid: 0,
    total_remaining: 0,
    draft_total: 0,
  };
}

interface Payable {
  id: string;
  contactId: string;
  studentId: string;
  studentName: string;
  periodId: string;
  cycle: boolean;
  totalDue: number;
  paid: number;
}

/** Month invoices (August) come before the December cycle: oldest debt first. */
function payables(): Payable[] {
  return [
    ...store.invoices.map((invoice) => ({
      id: invoice.id,
      contactId: invoice.contact_id,
      studentId: invoice.student_id,
      studentName: invoice.student_name,
      periodId: fixturePeriod.id,
      cycle: false,
      totalDue: invoice.total_due,
      paid: invoice.paid_amount,
    })),
    ...store.cycleInvoices
      .filter((invoice) => invoice.status !== "draft" && invoice.status !== "void")
      .map((invoice) => ({
        id: invoice.id,
        contactId: invoice.contact_id,
        studentId: invoice.student_id,
        studentName: invoice.student_name,
        periodId: invoice.cycle_id,
        cycle: true,
        totalDue: invoice.total_due,
        paid: invoice.paid_amount,
      })),
  ];
}

function cycleStatusOf(invoice: StoredCycleInvoice): CycleInvoice["status"] {
  if (invoice.total_due > 0 && invoice.paid_amount >= invoice.total_due) return "paid";
  if (invoice.paid_amount > 0) return "partially_paid";
  return "issued";
}

function addPaid(invoiceId: string, delta: number) {
  const month = store.invoices.find((invoice) => invoice.id === invoiceId);
  if (month) {
    month.paid_amount += delta;
    month.outstanding -= delta;
    return;
  }
  const cycleInvoice = store.cycleInvoices.find((invoice) => invoice.id === invoiceId);
  if (cycleInvoice) {
    cycleInvoice.paid_amount += delta;
    cycleInvoice.status = cycleStatusOf(cycleInvoice);
  }
}

function allocationOf(
  invoiceId: string,
  amount: number,
  allocatedBy: AllocationResponse["allocated_by"],
): AllocationResponse {
  const payable = payables().find((item) => item.id === invoiceId)!;
  const hidden = payable.cycle && store.cycleMoneyHidden;
  return {
    invoice_id: payable.id,
    student_id: payable.studentId,
    student_name: payable.studentName,
    period_id: payable.periodId,
    amount,
    allocated_by: allocatedBy,
    total_due: hidden ? null : payable.totalDue,
    paid_amount: hidden ? null : payable.paid,
    outstanding: hidden ? null : payable.totalDue - payable.paid,
  };
}

/** The API stores an omitted or empty optional text as null. */
function blankToNull(value: string | undefined): string | null {
  return value === undefined || value === "" ? null : value;
}

/** `POST /payments`: the target first when given, then the contact's oldest debt. */
function applyPayment(input: RecordPaymentInput): { payment: StoredPayment } | { error: Response } {
  const all = payables();
  let target: Payable | undefined;
  if (input.target_invoice_id) {
    target = all.find((item) => item.id === input.target_invoice_id);
    if (target?.contactId !== input.contact_id) {
      return {
        error: HttpResponse.json(
          fail("VALIDATION_ERROR", "the target invoice is not the contact's", {
            target_invoice_id: "invalid",
          }),
          { status: 422 },
        ),
      };
    }
    const current = target.totalDue - target.paid;
    if (
      input.expect_target_outstanding !== undefined &&
      input.expect_target_outstanding !== current
    ) {
      return {
        error: HttpResponse.json(
          fail(
            "TARGET_OUTSTANDING_CHANGED",
            "the target invoice's outstanding changed",
            undefined,
            {
              current_outstanding: current,
            },
          ),
          { status: 409 },
        ),
      };
    }
  }
  const own = all.filter((item) => item.contactId === input.contact_id && item.id !== target?.id);
  const order = target ? [target, ...own] : own;
  let remaining = input.amount;
  const allocations: AllocationResponse[] = [];
  for (const item of order) {
    if (remaining <= 0) break;
    const amount = Math.min(item.totalDue - item.paid, remaining);
    if (amount <= 0) continue;
    addPaid(item.id, amount);
    remaining -= amount;
    allocations.push(allocationOf(item.id, amount, "auto"));
  }
  const payment: StoredPayment = {
    id: nextId("payment-"),
    contact_id: input.contact_id,
    kind: "receipt",
    amount: input.amount,
    method: input.method,
    received_on: input.received_on,
    reference_code: blankToNull(input.reference_code),
    note: blankToNull(input.note),
    reverses_payment_id: null,
    reversed_at: null,
    target_invoice_id: input.target_invoice_id ?? null,
    allocations,
    unallocated_amount: remaining,
    created_at: new Date().toISOString(),
  };
  store.payments.set(payment.id, payment);
  return { payment };
}

function invoicePaymentsOf(invoiceId: string): InvoicePayment[] {
  const items: InvoicePayment[] = [];
  for (const payment of store.payments.values()) {
    for (const allocation of payment.allocations) {
      if (allocation.invoice_id !== invoiceId) continue;
      items.push({
        allocation_id: `${payment.id}:${invoiceId}`,
        payment_id: payment.id,
        kind: payment.kind,
        // The invoice reads a refund payout as money going out.
        amount: payment.kind === "refund" ? -allocation.amount : allocation.amount,
        received_on: payment.received_on,
        method: payment.method,
        reference_code: payment.reference_code ?? null,
        allocated_by: allocation.allocated_by,
        allocated_at: payment.created_at,
        recorded_by: primaryTeacher.id,
        recorded_by_name: primaryTeacher.full_name,
        is_reversal: Boolean(payment.reverses_payment_id),
        reverses_payment_id: payment.reverses_payment_id ?? null,
        reversed: Boolean(payment.reversed_at),
        reversed_at: payment.reversed_at ?? null,
      });
    }
  }
  return items;
}

function findCycle(cycleId: string): StoredCycle | undefined {
  return store.cycles.find((cycle) => cycle.summary.id === cycleId);
}

function cycleStatsOf(cycleId: string): CycleSummary["invoices"] {
  const stats = emptyStats();
  for (const invoice of store.cycleInvoices) {
    if (invoice.cycle_id !== cycleId) continue;
    stats.count += 1;
    stats[invoice.status] += 1;
    if (invoice.status === "void") continue;
    if (invoice.status === "draft") {
      stats.draft_total += invoice.total_due;
      continue;
    }
    stats.total_due += invoice.total_due;
    stats.total_paid += invoice.paid_amount;
    stats.total_remaining += invoice.total_due - invoice.paid_amount;
  }
  return stats;
}

function cycleSummaryOf(cycle: StoredCycle): CycleSummary {
  return { ...cycle.summary, invoices: cycleStatsOf(cycle.summary.id) };
}

function cycleDetailOf(cycle: StoredCycle): CycleDetail {
  return {
    cycle: cycleSummaryOf(cycle),
    class_name: cycle.className,
    track: cycle.track.map((entry) => ({ ...entry })),
    invoices: store.cycleInvoices
      .filter((invoice) => invoice.cycle_id === cycle.summary.id)
      // The schema parse drops the store-only phone and notice state.
      .map((invoice) => cycleInvoiceSchema.parse(invoice)),
    without_invoice: [],
  };
}

function collectionCycleOf(cycle: StoredCycle): CollectionCycle {
  const summary = cycleSummaryOf(cycle);
  return {
    id: summary.id,
    class_id: summary.class_id,
    class_name: cycle.className,
    no: summary.no,
    label: `Đợt ${summary.no}`,
    session_count: summary.session_count,
    first: summary.first,
    last: summary.last,
    passed: summary.passed,
    remaining: summary.remaining,
    due_on: summary.due_on,
    running: summary.running,
    ending_soon: summary.ending_soon,
    frozen: summary.frozen,
    invoices: summary.invoices,
  };
}

function daysBetween(from: string, to: string): number {
  return Math.round((Date.parse(`${to}T00:00:00Z`) - Date.parse(`${from}T00:00:00Z`)) / 86_400_000);
}

function outstandingRows(): OutstandingRow[] {
  const months: OutstandingRow[] = store.invoices.map((invoice) => ({
    invoice_id: invoice.id,
    student_id: invoice.student_id,
    student_name: invoice.student_name,
    contact_id: invoice.contact_id,
    contact_name: invoice.contact_name,
    phone: invoice.phone,
    class_id: invoice.class_id,
    class_name: invoice.class_name,
    period_id: fixturePeriod.id,
    period_kind: "teacher_month",
    period_label: `Tháng ${fixturePeriod.month}/${fixturePeriod.year}`,
    cycle_no: null,
    period_year: fixturePeriod.year,
    period_month: fixturePeriod.month,
    total_due: invoice.total_due,
    paid_amount: invoice.paid_amount,
    outstanding: invoice.outstanding,
    due_on: null,
    overdue: false,
    days_overdue: 0,
    status:
      invoice.outstanding <= 0 ? "paid" : invoice.paid_amount > 0 ? "partially_paid" : "issued",
    payment_status: paymentStatusOf(invoice.paid_amount, invoice.total_due),
    notice_state: null,
  }));
  if (store.cycleMoneyHidden) return months;
  const cycles: OutstandingRow[] = [];
  for (const invoice of store.cycleInvoices) {
    if (invoice.status === "draft" || invoice.status === "void") continue;
    const cycle = findCycle(invoice.cycle_id)!;
    const outstanding = invoice.total_due - invoice.paid_amount;
    const late =
      outstanding > 0 && invoice.due_on !== null && invoice.due_on < collectionsServerToday;
    cycles.push({
      invoice_id: invoice.id,
      student_id: invoice.student_id,
      student_name: invoice.student_name,
      contact_id: invoice.contact_id,
      contact_name: invoice.contact_name,
      phone: invoice.phone,
      class_id: cycle.summary.class_id,
      class_name: cycle.className,
      period_id: cycle.summary.id,
      period_kind: "class_cycle",
      period_label: `Đợt ${cycle.summary.no}`,
      cycle_no: cycle.summary.no,
      period_year: null,
      period_month: null,
      total_due: invoice.total_due,
      paid_amount: invoice.paid_amount,
      outstanding,
      due_on: invoice.due_on,
      overdue: late,
      days_overdue:
        late && invoice.due_on ? daysBetween(invoice.due_on, collectionsServerToday) : 0,
      status:
        invoice.status === "paid"
          ? "paid"
          : invoice.status === "partially_paid"
            ? "partially_paid"
            : "issued",
      payment_status: paymentStatusOf(invoice.paid_amount, invoice.total_due),
      notice_state: invoice.notice_state,
    });
  }
  return [...months, ...cycles];
}

/** The next Mon/Wed/Fri after `date`. */
function nextClassDay(date: string): string {
  let day = addDaysIso(date, 1);
  while (![1, 3, 5].includes(new Date(`${day}T00:00:00Z`).getUTCDay())) day = addDaysIso(day, 1);
  return day;
}

/** A cancelled date stops counting; the cycle takes the next class day to stay at N. */
function cancelTrackEntry(cycle: StoredCycle, entry: CycleTrackEntry, reason: string) {
  entry.status = "cancelled";
  entry.counted = false;
  entry.cancel_reason = reason;
  const lastDate = cycle.track[cycle.track.length - 1]!.date;
  cycle.track.push({
    date: nextClassDay(lastDate),
    position: 0,
    status: "planned",
    counted: true,
    off_schedule: false,
    cancel_reason: null,
    session_id: null,
  });
  let position = 0;
  for (const item of cycle.track) {
    if (item.counted) position += 1;
    item.position = item.counted ? position : 0;
  }
  cycle.summary.last = cycle.track.filter((item) => item.counted).at(-1)?.date ?? null;
}

function cancelledSession(cycle: StoredCycle, entry: CycleTrackEntry): Session {
  return {
    id: entry.session_id ?? `session-${entry.date}`,
    class_id: cycle.summary.class_id,
    class_name: cycle.className,
    session_date: entry.date,
    start_time: null,
    status: "cancelled",
    cancel_reason: entry.cancel_reason,
    attendance_confirmed_at: null,
    student_count: 3,
    attendance_summary: null,
    created_at: "2026-11-25T08:00:00Z",
  };
}

function latestCycleOf(classId: string): StoredCycle | undefined {
  return store.cycles
    .filter((cycle) => cycle.summary.class_id === classId)
    .sort((a, b) => b.summary.no - a.summary.no)[0];
}

/** The draft of the cycle after `previous`, every student of it picked. */
function nextCycleDraft(previous: StoredCycle, sessionCount: number) {
  const dueOn = addDaysIso(localTodayIso(), 7);
  return {
    kind: "next" as const,
    cycle_no: previous.summary.no + 1,
    status: "ok" as const,
    first_session: nextClassDay(previous.summary.last ?? previous.summary.anchor_start),
    projected_end: null,
    session_count: sessionCount,
    available_sessions: 24,
    unit_price: CYCLE_UNIT_PRICE,
    due_on: dueOn,
    blocking_dates: [] as string[],
    first_allowed: null,
    students: store.cycleInvoices
      .filter((invoice) => invoice.cycle_id === previous.summary.id && invoice.status !== "void")
      .map((invoice) => ({
        enrollment_id: invoice.enrollment_id ?? `enrollment-${invoice.student_id}`,
        student_id: invoice.student_id,
        student_name: invoice.student_name,
        started_on: "2026-09-01",
        ended_on: null,
        quantity: sessionCount,
        amount: sessionCount * CYCLE_UNIT_PRICE,
        due_on: dueOn,
        in_previous_cycle: true,
      })),
  };
}

/** A reminder narrowed to some contacts of one cycle: one notification per contact still owing. */
function sendCycleReminder(
  cycle: StoredCycle,
  body: { channel?: StoredNotification["channel"]; contact_ids?: string[] },
) {
  const contactIds = new Set(body.contact_ids ?? []);
  const owing = store.cycleInvoices.filter(
    (invoice) =>
      invoice.cycle_id === cycle.summary.id &&
      contactIds.has(invoice.contact_id) &&
      invoice.status !== "draft" &&
      invoice.status !== "void" &&
      invoice.total_due > invoice.paid_amount,
  );
  const rows = owing.map((invoice) => {
    const personal = body.channel === "zalo_personal" && invoice.contact_id in zaloMappedContacts;
    const record: StoredNotification = {
      id: nextId("notification-"),
      contact_id: invoice.contact_id,
      contact_name: invoice.contact_name,
      phone: invoice.phone,
      channel: personal ? "zalo_personal" : "zalo_manual",
      purpose: "reminder",
      status: "queued",
      error_message: null,
      run_id: null,
      sent_at: null,
      created_at: new Date().toISOString(),
      message_text: `[Nhắc học phí] ${cycle.className} · Đợt ${cycle.summary.no}\nKính gửi ${invoice.contact_name},`,
    };
    store.notifications.push(record);
    return record;
  });
  const personalCount = rows.filter((row) => row.channel === "zalo_personal").length;
  return {
    queued_count: rows.length,
    skipped_paid_count: contactIds.size - rows.length,
    collapsed_count: 0,
    run_id: personalCount > 0 ? nextId("run-") : null,
    personal_queued_count: personalCount,
    fallback_manual_count: 0,
    bulk_text: rows
      .filter((row) => row.channel !== "zalo_personal")
      .map((row) => row.message_text)
      .join("\n\n"),
    rows: rows.map((row) => ({
      notification_id: row.id,
      contact_id: row.contact_id,
      contact_name: row.contact_name,
      phone: row.phone,
      channel: row.channel,
      purpose: row.purpose,
      status: row.status,
      message_text: row.message_text,
      url: "",
      collapsed: false,
    })),
  };
}

function messageTextFor(contactId: string, purpose: "statements" | "reminder"): string {
  const invoices = store.invoices.filter((inv) => inv.contact_id === contactId);
  const contactName = invoices[0]?.contact_name ?? "";
  const lines = invoices.map(
    (inv) =>
      `${inv.student_name}: ${inv.billable_count} buổi, ${inv.line_amount.toLocaleString("vi-VN")}đ`,
  );
  const totalDue = invoices.reduce((sum, inv) => sum + inv.total_due, 0);
  const header =
    purpose === "reminder"
      ? "[Nhắc học phí]"
      : `[Học phí T${fixturePeriod.month}/${fixturePeriod.year}]`;
  return [
    header,
    `Kính gửi ${contactName},`,
    ...lines,
    `Tổng: ${totalDue.toLocaleString("vi-VN")}đ`,
  ].join("\n");
}

export const collectionsHandlers = [
  http.get(`${API_URL}/classes`, ({ request }) => {
    const url = new URL(request.url);
    const status = url.searchParams.get("status");
    const items = store.classes.filter(
      (klass) => !status || status === "all" || klass.status === status,
    );
    return HttpResponse.json(ok(items, listMeta(items.length)));
  }),

  http.get(`${API_URL}/billing-periods/:id`, ({ params }) => {
    if (params.id !== fixturePeriod.id) {
      return HttpResponse.json(fail("NOT_FOUND", "period not found"), { status: 404 });
    }
    return HttpResponse.json(ok(fixturePeriod));
  }),

  http.get(`${API_URL}/billing-periods/:id/collections`, ({ request }) => {
    const url = new URL(request.url);
    const view = url.searchParams.get("view");
    const status = url.searchParams.get("status");

    if (view === "class") {
      const classId = url.searchParams.get("class_id");
      if (!classId) {
        return HttpResponse.json(fail("VALIDATION_ERROR", "class_id is required"), { status: 422 });
      }
      let rows = store.invoices.filter((invoice) => invoice.class_id === classId).map(toClassRow);
      if (status) {
        rows = rows.filter((row) => row.payment_status === status);
      }
      return HttpResponse.json(ok(rows, listMeta(rows.length)));
    }

    let rows = buildContactRows();
    if (status) {
      rows = rows.filter((row) => row.payment_status === status);
    }
    return HttpResponse.json(ok(rows, listMeta(rows.length)));
  }),

  http.get(`${API_URL}/billing-periods/:id/collections/summary`, () => {
    return HttpResponse.json(ok(buildSummary()));
  }),

  http.post(`${API_URL}/payments`, async ({ request }) => {
    const body = (await request.json()) as RecordPaymentInput;
    store.log.payments.push(body);
    const result = applyPayment(body);
    if ("error" in result) return result.error;
    return HttpResponse.json(ok(result.payment), { status: 201 });
  }),

  http.put(`${API_URL}/payments/:id/allocations`, async ({ params, request }) => {
    const payment = store.payments.get(params.id as string);
    if (!payment) {
      return HttpResponse.json(fail("NOT_FOUND", "payment not found"), { status: 404 });
    }
    const body = (await request.json()) as {
      allocations: { invoice_id: string; amount: number }[];
    };
    const sum = body.allocations.reduce((total, line) => total + line.amount, 0);
    if (sum > payment.amount) {
      return HttpResponse.json(
        fail("VALIDATION_ERROR", "allocations exceed the payment", { allocations: "too_much" }),
        { status: 422 },
      );
    }
    for (const previous of payment.allocations) addPaid(previous.invoice_id, -previous.amount);
    const nextAllocations: AllocationResponse[] = [];
    for (const line of body.allocations) {
      if (!payables().some((item) => item.id === line.invoice_id)) continue;
      addPaid(line.invoice_id, line.amount);
      nextAllocations.push(allocationOf(line.invoice_id, line.amount, "manual"));
    }
    payment.allocations = nextAllocations;
    payment.unallocated_amount =
      payment.amount - nextAllocations.reduce((total, line) => total + line.amount, 0);
    return HttpResponse.json(ok(payment));
  }),

  http.get(`${API_URL}/payments/:id`, ({ params }) => {
    const payment = store.payments.get(params.id as string);
    return payment
      ? HttpResponse.json(ok(payment))
      : HttpResponse.json(fail("NOT_FOUND", "payment not found"), { status: 404 });
  }),

  http.post(`${API_URL}/payments/:id/reverse`, async ({ params, request }) => {
    const payment = store.payments.get(params.id as string);
    if (!payment) {
      return HttpResponse.json(fail("NOT_FOUND", "payment not found"), { status: 404 });
    }
    const body = (await request.json()) as { reason?: string };
    const reason = (body.reason ?? "").trim();
    if (reason.length < 3) {
      return HttpResponse.json(
        fail("VALIDATION_ERROR", "reason is too short", {
          reason: "Lý do phải có ít nhất 3 ký tự",
        }),
        { status: 422 },
      );
    }
    if (payment.reversed_at || payment.reverses_payment_id) {
      return HttpResponse.json(
        fail("CONFLICT", "payment has already been reversed, or is itself a reversal entry"),
        { status: 409 },
      );
    }
    if (payment.kind === "receipt") {
      const invoiceIds = new Set(payment.allocations.map((allocation) => allocation.invoice_id));
      const blocked = [...store.payments.values()]
        .filter(
          (entry) => entry.kind === "refund" && !entry.reversed_at && !entry.reverses_payment_id,
        )
        .flatMap((entry) => entry.allocations.map((allocation) => allocation.invoice_id))
        .filter((invoiceId) => invoiceIds.has(invoiceId));
      if (blocked.length > 0) {
        return HttpResponse.json(
          fail(
            "REVERSE_REFUND_PAYOUT_FIRST",
            "a refund payout depends on this receipt; reverse the payout first",
            undefined,
            { invoice_ids: [...new Set(blocked)] },
          ),
          { status: 409 },
        );
      }
    }
    store.log.reversals.push({ paymentId: payment.id, reason });
    const now = new Date().toISOString();
    // A payout took money off the invoice; reversing it puts the money back.
    const sign = payment.kind === "refund" ? 1 : -1;
    for (const allocation of payment.allocations)
      addPaid(allocation.invoice_id, sign * allocation.amount);
    const reversal: StoredPayment = {
      ...payment,
      id: nextId("payment-"),
      amount: -payment.amount,
      reverses_payment_id: payment.id,
      reversed_at: null,
      allocations: payment.allocations.map((allocation) => ({
        ...allocationOf(allocation.invoice_id, -allocation.amount, allocation.allocated_by),
      })),
      unallocated_amount: -payment.unallocated_amount,
      created_at: now,
    };
    payment.reversed_at = now;
    store.payments.set(reversal.id, reversal);
    return HttpResponse.json(ok(reversal), { status: 201 });
  }),

  http.get(`${API_URL}/invoices/:id/payments`, ({ params }) =>
    HttpResponse.json(ok({ items: invoicePaymentsOf(params.id as string) })),
  ),

  http.get(`${API_URL}/invoices/:id/notice-preview`, ({ params }) => {
    const invoice = store.cycleInvoices.find((item) => item.id === params.id);
    if (!invoice) {
      return HttpResponse.json(fail("NOT_FOUND", "invoice not found"), { status: 404 });
    }
    const cycle = findCycle(invoice.cycle_id)!;
    const owed = invoice.total_due - invoice.paid_amount;
    const text = [
      `[Nhắc học phí] ${cycle.className} · Đợt ${cycle.summary.no}`,
      `Kính gửi ${invoice.contact_name},`,
      `${invoice.student_name}: còn ${owed.toLocaleString("vi-VN")}đ.`,
    ].join("\n");
    return HttpResponse.json(
      ok({
        invoice_id: invoice.id,
        contact_id: invoice.contact_id,
        text,
        char_count: text.length,
        max_length: 2000,
        trimmed: [],
        too_long: false,
        longest_charges: [],
        total_due: invoice.total_due,
        amount_to_pay: owed,
        due_on: invoice.due_on,
      }),
    );
  }),

  http.get(`${API_URL}/billing-periods`, () => {
    const items: CollectionPeriod[] = [
      {
        ...fixturePeriod,
        teacher_id: classMath.teacher_id,
        teacher_name: primaryTeacher.full_name,
      },
    ];
    return HttpResponse.json(ok(items, listMeta(items.length, 1, 100)));
  }),

  http.get(`${API_URL}/classes/:id`, ({ params }) => {
    const klass = store.classes.find((item) => item.id === params.id);
    return klass
      ? HttpResponse.json(ok(klass))
      : HttpResponse.json(fail("NOT_FOUND", "class not found"), { status: 404 });
  }),

  http.get(`${API_URL}/collections/cycles`, () => {
    if (store.cycleMoneyHidden) {
      return HttpResponse.json(fail("NOT_FOUND", "not found"), { status: 404 });
    }
    return HttpResponse.json(ok(store.cycles.map(collectionCycleOf)));
  }),

  http.get(`${API_URL}/billing-cycles/:id`, ({ params }) => {
    const cycle = findCycle(params.id as string);
    if (!cycle || store.cycleMoneyHidden) {
      return HttpResponse.json(fail("NOT_FOUND", "not found"), { status: 404 });
    }
    return HttpResponse.json(ok(cycleDetailOf(cycle)));
  }),

  http.get(`${API_URL}/collections/outstanding`, ({ request }) => {
    const url = new URL(request.url);
    const query = url.searchParams;
    const status = query.get("status");
    const q = (query.get("q") ?? "").toLowerCase();
    let rows = outstandingRows().filter((row) =>
      status ? row.payment_status === status : row.outstanding > 0,
    );
    const periodId = query.get("period_id");
    const classId = query.get("class_id");
    const kind = query.get("kind");
    if (periodId) rows = rows.filter((row) => row.period_id === periodId);
    if (classId) rows = rows.filter((row) => row.class_id === classId);
    if (kind) rows = rows.filter((row) => row.period_kind === kind);
    if (query.get("overdue") === "true") rows = rows.filter((row) => row.overdue);
    if (q) {
      rows = rows.filter(
        (row) =>
          row.student_name.toLowerCase().includes(q) ||
          row.contact_name.toLowerCase().includes(q) ||
          (row.phone ?? "").includes(q),
      );
    }
    rows.sort(
      (a, b) =>
        b.days_overdue - a.days_overdue ||
        (a.due_on ?? "9999").localeCompare(b.due_on ?? "9999") ||
        a.student_name.localeCompare(b.student_name, "vi"),
    );
    const page = Math.max(1, Number(query.get("page") ?? 1));
    const perPage = Math.max(1, Number(query.get("per_page") ?? 20));
    const items = rows.slice((page - 1) * perPage, page * perPage);
    return HttpResponse.json(ok(items, listMeta(rows.length, page, perPage)));
  }),

  http.post(`${API_URL}/sessions/:id/cancel`, async ({ params, request }) => {
    const sessionId = params.id as string;
    const body = (await request.json()) as { reason: string };
    for (const cycle of store.cycles) {
      const entry = cycle.track.find((item) => item.session_id === sessionId);
      if (!entry) continue;
      if (store.confirmedSessions.has(sessionId)) {
        return HttpResponse.json(
          fail("CONFLICT", "cannot cancel a session with confirmed attendance"),
          { status: 409 },
        );
      }
      store.log.cancellations.push({
        classId: cycle.summary.class_id,
        date: entry.date,
        reason: body.reason,
        via: "session",
      });
      cancelTrackEntry(cycle, entry, body.reason);
      return HttpResponse.json(ok(cancelledSession(cycle, entry)));
    }
    return HttpResponse.json(fail("NOT_FOUND", "session not found"), { status: 404 });
  }),

  http.post(`${API_URL}/classes/:id/sessions/cancel-on-date`, async ({ params, request }) => {
    const body = (await request.json()) as { date: string; reason: string };
    const cycle = store.cycles.find((item) => item.summary.class_id === params.id);
    const entry = cycle?.track.find(
      (item) => item.date === body.date && item.status !== "cancelled",
    );
    if (!cycle || !entry) {
      return HttpResponse.json(
        fail("VALIDATION_ERROR", "no session on that date", { date: "invalid" }),
        { status: 422 },
      );
    }
    store.log.cancellations.push({
      classId: cycle.summary.class_id,
      date: entry.date,
      reason: body.reason,
      via: "date",
    });
    cancelTrackEntry(cycle, entry, body.reason);
    return HttpResponse.json(ok(cancelledSession(cycle, entry)), { status: 201 });
  }),

  http.get(`${API_URL}/classes/:id/cycles/draft`, ({ params, request }) => {
    const cycle = latestCycleOf(params.id as string);
    if (!cycle) return HttpResponse.json(fail("NOT_FOUND", "not found"), { status: 404 });
    const count = Number(new URL(request.url).searchParams.get("session_count") ?? 8);
    return HttpResponse.json(ok(nextCycleDraft(cycle, count)));
  }),

  http.post(`${API_URL}/classes/:id/cycles`, async ({ params, request }) => {
    const classId = params.id as string;
    const body = (await request.json()) as {
      enrollment_ids: string[];
      session_count?: number;
      due_on?: string;
      cycle_no: number;
    };
    store.log.opens.push({ classId, body });
    const previous = latestCycleOf(classId);
    if (!previous) return HttpResponse.json(fail("NOT_FOUND", "not found"), { status: 404 });
    const draft = nextCycleDraft(previous, body.session_count ?? previous.summary.session_count);
    if (body.cycle_no !== draft.cycle_no) {
      return HttpResponse.json(fail("CYCLE_ALREADY_EXISTS", "the cycle is already open"), {
        status: 409,
      });
    }
    previous.summary.ending_soon = false;
    const cycle: StoredCycle = {
      className: previous.className,
      track: [],
      summary: {
        ...previous.summary,
        id: nextId("cycle-"),
        no: draft.cycle_no,
        session_count: draft.session_count,
        anchor_start: draft.first_session,
        first: draft.first_session,
        last: null,
        passed: 0,
        remaining: draft.session_count,
        due_on: body.due_on ?? draft.due_on,
        running: false,
        ending_soon: false,
        can_delete: true,
      },
    };
    store.cycles.push(cycle);
    for (const student of draft.students) {
      if (!body.enrollment_ids.includes(student.enrollment_id)) continue;
      const source = store.cycleInvoices.find(
        (invoice) => invoice.student_id === student.student_id,
      )!;
      store.cycleInvoices.push(
        buildStoredCycleInvoice({
          id: nextId("invoice-"),
          cycle_id: cycle.summary.id,
          student_id: student.student_id,
          student_name: student.student_name,
          contact_id: source.contact_id,
          contact_name: source.contact_name,
          phone: source.phone,
          status: "draft",
          quantity: draft.session_count,
          due_on: cycle.summary.due_on,
        }),
      );
    }
    return HttpResponse.json(ok(cycleDetailOf(cycle)), { status: 201 });
  }),

  // Mirrors the real preview: the purpose's full target set split by the
  // caller's live Zalo state — mapped+friend, mapped-not-friend, unmapped —
  // each bucket sorted by contact name, plus the run-size cap.
  http.get(`${API_URL}/billing-periods/:id/notifications/preview`, ({ request }) => {
    const url = new URL(request.url);
    const purpose = url.searchParams.get("purpose");
    const rows = buildContactRows().filter((row) =>
      purpose === "reminder" ? row.outstanding > 0 : true,
    );
    const contact = (row: ContactBalanceRow) => ({
      contact_id: row.contact_id,
      contact_name: row.full_name,
    });
    const byName = (a: { contact_name: string }, b: { contact_name: string }) =>
      a.contact_name.localeCompare(b.contact_name);
    return HttpResponse.json(
      ok({
        auto_send: rows
          .filter(
            (row) =>
              row.contact_id in zaloMappedContacts && !store.notFriendContacts.has(row.contact_id),
          )
          .map(contact)
          .sort(byName),
        mapped_not_friend: rows
          .filter(
            (row) =>
              row.contact_id in zaloMappedContacts && store.notFriendContacts.has(row.contact_id),
          )
          .map(contact)
          .sort(byName),
        unmapped: rows
          .filter((row) => !(row.contact_id in zaloMappedContacts))
          .map(contact)
          .sort(byName),
        max_run_size: store.previewMaxRunSize,
      }),
    );
  }),

  http.post(`${API_URL}/billing-periods/:id/notifications/bulk`, async ({ params, request }) => {
    const body = (await request.json()) as {
      purpose: "statements" | "reminder";
      channel?: "zalo_manual" | "zalo_zns" | "sms" | "zalo_personal";
      class_id?: string;
      contact_ids?: string[];
    };
    const cycle = findCycle(params.id as string);
    if (cycle) {
      store.log.reminders.push({ periodId: cycle.summary.id, body });
      if (body.purpose !== "reminder" || !body.contact_ids?.length) {
        return HttpResponse.json(
          fail("VALIDATION_ERROR", "a cycle send names its contacts", { contact_ids: "required" }),
          { status: 422 },
        );
      }
      return HttpResponse.json(ok(sendCycleReminder(cycle, body)));
    }
    const personal = body.channel === "zalo_personal";
    if (personal && store.run?.status === "running") {
      return HttpResponse.json(
        fail("CONFLICT", "a zalo_personal run is already sending; wait for it to finish"),
        { status: 409 },
      );
    }
    const rows = buildContactRows().filter((row) =>
      body.purpose === "reminder" ? row.outstanding > 0 : true,
    );
    const runNotificationIds: string[] = [];
    const generated: BulkSendRow[] = rows.map((row) => {
      const mapped = personal && row.contact_id in zaloMappedContacts;
      const channel = mapped
        ? "zalo_personal"
        : personal
          ? "zalo_manual"
          : (body.channel ?? "zalo_manual");
      const record: StoredNotification = {
        id: nextId("notification-"),
        contact_id: row.contact_id,
        contact_name: row.full_name,
        // The phone rule masks both the source row and the send response, so
        // a hidden phone stays null end to end.
        phone: row.phone,
        channel,
        purpose: body.purpose,
        status: "queued",
        error_message: null,
        run_id: null,
        sent_at: null,
        created_at: new Date().toISOString(),
        message_text: messageTextFor(row.contact_id, body.purpose),
      };
      store.notifications.push(record);
      if (mapped) {
        runNotificationIds.push(record.id);
      }
      return {
        notification_id: record.id,
        contact_id: record.contact_id,
        contact_name: record.contact_name,
        phone: record.phone,
        channel: record.channel,
        purpose: record.purpose,
        status: record.status,
        message_text: record.message_text,
        url: "",
        collapsed: false,
      };
    });
    let runId: string | null = null;
    if (runNotificationIds.length > 0) {
      runId = nextId("run-");
      store.run = {
        id: runId,
        status: "running",
        purpose: body.purpose,
        notification_ids: runNotificationIds,
      };
      for (const notification of store.notifications) {
        if (runNotificationIds.includes(notification.id)) {
          notification.run_id = runId;
        }
      }
    }
    // BulkText is the copy-paste bundle — auto-sent personal rows stay out.
    const manualRows = generated.filter((row) => row.channel !== "zalo_personal");
    return HttpResponse.json(
      ok({
        queued_count: generated.length,
        skipped_paid_count: buildContactRows().length - rows.length,
        collapsed_count: 0,
        run_id: runId,
        personal_queued_count: runNotificationIds.length,
        fallback_manual_count: personal ? manualRows.length : 0,
        bulk_text: manualRows.map((row) => row.message_text).join("\n\n"),
        rows: generated,
      }),
    );
  }),

  http.get(`${API_URL}/billing-periods/:id/notifications/run`, () => {
    const run = store.run;
    if (!run) {
      return HttpResponse.json(ok({ active: false, run_id: null, total: 0, sent: 0, failed: 0 }));
    }
    // Each poll delivers (or fails) one more queued row — the background
    // sender's pacing compressed to "one row per snapshot read" so tests can
    // watch x/y advance without real waiting.
    if (run.status === "running" && !store.runHeld) {
      const next = store.notifications.find(
        (item) => run.notification_ids.includes(item.id) && item.status === "queued",
      );
      if (next) {
        const reason = store.runFailures.get(next.contact_id);
        if (reason) {
          next.status = "failed";
          next.error_message = reason;
        } else {
          next.status = "delivered";
          next.sent_at = new Date().toISOString();
        }
      }
      const queuedLeft = store.notifications.some(
        (item) => run.notification_ids.includes(item.id) && item.status === "queued",
      );
      if (!queuedLeft) {
        run.status = "completed";
      }
    }
    const rows = store.notifications.filter((item) => run.notification_ids.includes(item.id));
    return HttpResponse.json(
      ok({
        active: run.status === "running",
        run_id: run.id,
        status: run.status,
        purpose: run.purpose,
        total: rows.length,
        sent: rows.filter((item) => item.status === "delivered").length,
        failed: rows.filter((item) => item.status === "failed").length,
      }),
    );
  }),

  http.post(`${API_URL}/billing-periods/:id/notifications/run/resume`, () => {
    const run = store.run;
    if (!run) {
      return HttpResponse.json(fail("NOT_FOUND", "notification run not found"), { status: 404 });
    }
    if (run.status !== "interrupted") {
      return HttpResponse.json(fail("CONFLICT", "only an interrupted run can be resumed"), {
        status: 409,
      });
    }
    run.status = "running";
    const rows = store.notifications.filter((item) => run.notification_ids.includes(item.id));
    return HttpResponse.json(
      ok({
        active: true,
        run_id: run.id,
        status: run.status,
        purpose: run.purpose,
        total: rows.length,
        sent: rows.filter((item) => item.status === "delivered").length,
        failed: rows.filter((item) => item.status === "failed").length,
      }),
    );
  }),

  // The roster feature owns the real `/contacts` handler; the notifications
  // page only needs id + zalo mapping to split auto vs manual counts, so this
  // suite serves its own contacts consistent with the collections fixtures.
  http.get(`${API_URL}/contacts`, () => {
    const contacts = buildContactRows().map((row) => ({
      id: row.contact_id,
      full_name: row.full_name,
      phone: row.phone,
      student_count: row.student_count,
      created_at: "2026-01-01T08:00:00Z",
      ...(zaloMappedContacts[row.contact_id] ?? {}),
    }));
    return HttpResponse.json(ok(contacts, listMeta(contacts.length)));
  }),

  http.get(`${API_URL}/billing-periods/:id/notifications`, ({ request }) => {
    const url = new URL(request.url);
    const purpose = url.searchParams.get("purpose");
    const status = url.searchParams.get("status");
    let items: NotificationRow[] = store.notifications.map((notification) => ({
      id: notification.id,
      contact_id: notification.contact_id,
      contact_name: notification.contact_name,
      phone: notification.phone,
      channel: notification.channel,
      purpose: notification.purpose,
      status: notification.status,
      error_message: notification.error_message ?? undefined,
      run_id: notification.run_id ?? undefined,
      sent_at: notification.sent_at,
      created_at: notification.created_at,
    }));
    if (purpose) {
      items = items.filter((item) => item.purpose === purpose);
    }
    if (status) {
      items = items.filter((item) => item.status === status);
    }
    // The real handler answers a bare array with no meta block — the mock
    // must match the wire, or a paginated-envelope regression hides here.
    return HttpResponse.json(ok(items));
  }),

  http.post(`${API_URL}/notifications/mark-sent`, async ({ request }) => {
    const body = (await request.json()) as { ids: string[] };
    const idSet = new Set(body.ids);
    const now = new Date().toISOString();
    for (const notification of store.notifications) {
      if (idSet.has(notification.id)) {
        notification.status = "sent";
        notification.sent_at = now;
      }
    }
    return new HttpResponse(null, { status: 204 });
  }),
];

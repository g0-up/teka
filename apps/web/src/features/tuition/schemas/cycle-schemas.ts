import { z } from "zod";

import { MAX_CYCLE_SESSIONS, MIN_CYCLE_SESSIONS, tuitionModels } from "./tuition-schemas";

/** Invoice counts and money of one cycle (`billing.CycleInvoiceStats`). */
export const cycleInvoiceStatsSchema = z.object({
  count: z.number().int(),
  draft: z.number().int(),
  issued: z.number().int(),
  partially_paid: z.number().int(),
  paid: z.number().int(),
  void: z.number().int(),
  total_due: z.number().int(),
  total_paid: z.number().int(),
  total_remaining: z.number().int(),
  draft_total: z.number().int(),
});

export type CycleInvoiceStats = z.infer<typeof cycleInvoiceStatsSchema>;

/**
 * One cycle of a class (`billing.CycleSummary`). `first` and `last` are the
 * projected first and last counted sessions; `passed` counts the sessions
 * already behind today by the calendar, never by attendance.
 */
export const cycleSummarySchema = z.object({
  id: z.string(),
  class_id: z.string(),
  no: z.number().int(),
  session_count: z.number().int(),
  unit_price: z.number().int(),
  anchor_start: z.string(),
  first: z.string().nullable(),
  last: z.string().nullable(),
  passed: z.number().int(),
  remaining: z.number().int(),
  due_on: z.string(),
  running: z.boolean(),
  ending_soon: z.boolean(),
  can_delete: z.boolean(),
  frozen: z.boolean(),
  coverage_until: z.string().nullable(),
  invoices: cycleInvoiceStatsSchema,
});

export type CycleSummary = z.infer<typeof cycleSummarySchema>;

/** The flow step the API derives: 1 per-session, 2 open, 3 draft and issue, 4 collect, 5 next cycle. */
export const cycleFlowSteps = [1, 2, 3, 4, 5] as const;
export type CycleFlowStep = (typeof cycleFlowSteps)[number];

/** `GET /classes/:id/cycles` (`billing.ClassCyclesResponse`), newest cycle first or last as stored. */
export const classCyclesSchema = z.object({
  class_id: z.string(),
  tuition: z.object({
    model: z.enum(tuitionModels),
    session_count: z.number().int().nullable(),
    due_days: z.number().int().nullable(),
    remind_at: z.number().int().nullable(),
    unit_price: z.number().int(),
  }),
  step: z.union([z.literal(1), z.literal(2), z.literal(3), z.literal(4), z.literal(5)]),
  model_locked: z.boolean(),
  cycles: z.array(cycleSummarySchema),
});

export type ClassCycles = z.infer<typeof classCyclesSchema>;

export const cycleSessionStatuses = ["planned", "held", "cancelled"] as const;
export type CycleSessionStatus = (typeof cycleSessionStatuses)[number];

/** One date of a cycle's track; `position` is 0 for a cancelled date. */
export const cycleTrackEntrySchema = z.object({
  date: z.string(),
  position: z.number().int(),
  status: z.enum(cycleSessionStatuses),
  counted: z.boolean(),
  off_schedule: z.boolean(),
  cancel_reason: z.string().nullable(),
  session_id: z.string().nullable(),
});

export type CycleTrackEntry = z.infer<typeof cycleTrackEntrySchema>;

export const cycleInvoiceStatuses = ["draft", "issued", "partially_paid", "paid", "void"] as const;
export type CycleInvoiceStatus = (typeof cycleInvoiceStatuses)[number];

/** One student's invoice in a cycle (`billing.CycleInvoiceResponse`). */
export const cycleInvoiceSchema = z.object({
  id: z.string(),
  cycle_id: z.string(),
  enrollment_id: z.string().nullable(),
  student_id: z.string(),
  contact_id: z.string(),
  student_name: z.string(),
  contact_name: z.string(),
  status: z.enum(cycleInvoiceStatuses),
  quantity: z.number().int(),
  unit_price: z.number().int(),
  current_charge: z.number().int(),
  adjustment_total: z.number().int(),
  total_due: z.number().int(),
  paid_amount: z.number().int(),
  due_on: z.string().nullable(),
  created_at: z.string(),
});

export type CycleInvoice = z.infer<typeof cycleInvoiceSchema>;

/** An enrollment the cycle can bill, with what it would bill (`billing.CycleCandidate`). */
export const cycleCandidateSchema = z.object({
  enrollment_id: z.string(),
  student_id: z.string(),
  student_name: z.string(),
  started_on: z.string(),
  ended_on: z.string().nullable(),
  quantity: z.number().int(),
  amount: z.number().int(),
  due_on: z.string(),
  in_previous_cycle: z.boolean(),
});

export type CycleCandidate = z.infer<typeof cycleCandidateSchema>;

/** `GET /billing-cycles/:id` and `POST /classes/:id/cycles` (`billing.CycleDetailResponse`). */
export const cycleDetailSchema = z.object({
  cycle: cycleSummarySchema,
  class_name: z.string(),
  track: z.array(cycleTrackEntrySchema),
  invoices: z.array(cycleInvoiceSchema),
  without_invoice: z.array(cycleCandidateSchema),
});

export type CycleDetail = z.infer<typeof cycleDetailSchema>;

/**
 * One date of a class's calendar placed in its cycle
 * (`billing.CycleSessionResponse`). The cycle fields are null outside every
 * cycle; `position` is 0 on a cancelled date of a cycle.
 */
export const cycleSessionSchema = z.object({
  date: z.string(),
  cycle_no: z.number().int().nullable(),
  position: z.number().int().nullable(),
  session_count: z.number().int().nullable(),
  status: z.enum(cycleSessionStatuses),
  off_schedule: z.boolean(),
  cancel_reason: z.string().nullable(),
  session_id: z.string().nullable(),
});

export type CycleSession = z.infer<typeof cycleSessionSchema>;

export const cycleDraftStatuses = [
  "ok",
  "schedule_too_short",
  "closed_month",
  "successor_exists",
] as const;
export type CycleDraftStatus = (typeof cycleDraftStatuses)[number];

/** `GET /classes/:id/cycles/draft`: what opening a cycle would create now. */
export const cycleDraftSchema = z.object({
  kind: z.enum(["first", "next"]),
  cycle_no: z.number().int(),
  status: z.enum(cycleDraftStatuses),
  first_session: z.string().nullable(),
  projected_end: z.string().nullable(),
  session_count: z.number().int(),
  available_sessions: z.number().int(),
  unit_price: z.number().int(),
  due_on: z.string().nullable(),
  blocking_dates: z.array(z.string()),
  first_allowed: z.string().nullable(),
  students: z.array(cycleCandidateSchema),
});

export type CycleDraft = z.infer<typeof cycleDraftSchema>;

export const enrollmentPriceModes = ["apply_class_price", "keep"] as const;
export type EnrollmentPriceMode = (typeof enrollmentPriceModes)[number];

/** An open enrollment priced other than the class (`billing.PriceMismatch`). */
export const priceMismatchSchema = z.object({
  enrollment_id: z.string(),
  student_id: z.string(),
  student_name: z.string(),
  unit_price: z.number().int(),
});

export type PriceMismatch = z.infer<typeof priceMismatchSchema>;

/** `GET /classes/:id/tuition/switch-preview`: what returning to per-session billing would do. */
export const switchPreviewSchema = z.object({
  allowed: z.boolean(),
  coverage_until: z.string().nullable(),
  running_cycle_no: z.number().int().nullable(),
  blocking_dates: z.array(z.string()),
  class_unit_price: z.number().int(),
  price_mismatches: z.array(priceMismatchSchema),
  price_mode_options: z.array(z.string()),
});

export type SwitchPreview = z.infer<typeof switchPreviewSchema>;

/** `error.details` of a 409 `CYCLE_CLOSED_MONTH`. */
export const closedMonthDetailsSchema = z.object({
  dates: z.array(z.string()),
  first_allowed: z.string().nullable().optional(),
});

/** `error.details` of a 422 `ENROLLMENT_PRICE_MODE_REQUIRED`. */
export const priceMismatchDetailsSchema = z.object({
  enrollments: z.array(priceMismatchSchema),
});

/** Query of `GET /classes/:id/cycles/draft`. `first_session` only for a class's first cycle. */
export interface CycleDraftParams {
  first_session?: string;
  session_count?: number;
}

/** Body of `POST /classes/:id/cycles`. */
export interface OpenCycleInput {
  first_session?: string;
  enrollment_ids: string[];
  session_count?: number;
  due_on?: string;
  /**
   * The number the caller expects to open, taken from the draft's `cycle_no`.
   * Required: a second click or a concurrent open is refused with
   * `CYCLE_ALREADY_EXISTS` instead of opening the cycle after it.
   */
  cycle_no: number;
}

/** A dated window of the class calendar, at most 400 days wide. */
export interface CycleSessionsWindow {
  from: string;
  to: string;
}

/** The widest window `GET /classes/:id/cycle-sessions` answers, in days. */
export const MAX_CYCLE_SESSIONS_WINDOW_DAYS = 400;

export const cycleSessionCountMessage = `Số buổi từ ${MIN_CYCLE_SESSIONS} đến ${MAX_CYCLE_SESSIONS}.`;

export function isCycleSessionCount(value: number | null): value is number {
  return (
    value !== null &&
    Number.isInteger(value) &&
    value >= MIN_CYCLE_SESSIONS &&
    value <= MAX_CYCLE_SESSIONS
  );
}

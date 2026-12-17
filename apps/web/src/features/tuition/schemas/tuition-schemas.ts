import { z } from "zod";

/** How a class collects tuition: billed after the month closes, or paid up front per cycle. */
export const tuitionModels = ["per_session", "cycle"] as const;
export type TuitionModel = (typeof tuitionModels)[number];

export const MIN_CYCLE_SESSIONS = 1;
export const MAX_CYCLE_SESSIONS = 60;
export const MAX_CYCLE_DUE_DAYS = 60;

/**
 * `classes.TuitionResponse` — the class's stored tuition setting. The price
 * is not here: it stays in the class's `default_unit_price`. The cycle
 * fields are null for a per-session class.
 */
export const classTuitionSchema = z.object({
  model: z.enum(tuitionModels),
  session_count: z.number().int().nullable().default(null),
  due_days: z.number().int().nullable().default(null),
  remind_at: z.number().int().nullable().default(null),
});

export type ClassTuition = z.infer<typeof classTuitionSchema>;

/** The setting a class read before tuition existed carries: per-session, no cycle. */
export const defaultClassTuition: ClassTuition = {
  model: "per_session",
  session_count: null,
  due_days: null,
  remind_at: null,
};

/**
 * `classes.TuitionPreviewResponse`. `schedule_too_short` means the class's
 * calendar holds fewer than `session_count` dates from `from`; then the
 * projected end, due date and prompt date are null, and the first day is
 * null too when no date is left at all.
 */
export const tuitionPreviewSchema = z.object({
  status: z.enum(["ok", "schedule_too_short"]),
  from: z.string(),
  session_count: z.number().int(),
  available_sessions: z.number().int(),
  first_day: z.string().nullable(),
  projected_end: z.string().nullable(),
  due_date: z.string().nullable(),
  prompt_date: z.string().nullable(),
  default_unit_price: z.number().int(),
  tuition_per_cycle: z.number().int(),
});

export type TuitionPreview = z.infer<typeof tuitionPreviewSchema>;

/**
 * The tuition field group the config card and the create-class form share.
 * Counts are null while their input is blank.
 */
export interface TuitionFieldsValue {
  model: TuitionModel;
  default_unit_price: number;
  session_count: number | null;
  due_days: number | null;
  remind_at: number | null;
}

export type TuitionFieldKey = keyof TuitionFieldsValue;
export type TuitionFieldErrors = Partial<Record<TuitionFieldKey, string>>;

export const tuitionFieldMessages = {
  price: "Học phí mỗi buổi phải lớn hơn 0.",
  sessionCount: `Số buổi mỗi đợt từ ${MIN_CYCLE_SESSIONS} đến ${MAX_CYCLE_SESSIONS}.`,
  dueDays: `Hạn nộp từ 0 đến ${MAX_CYCLE_DUE_DAYS} ngày sau buổi đầu của đợt.`,
  remindAt: "Số buổi còn lại để nhắc phải từ 1 và nhỏ hơn số buổi mỗi đợt.",
} as const;

export function isValidSessionCount(n: number | null): n is number {
  return n !== null && Number.isInteger(n) && n >= MIN_CYCLE_SESSIONS && n <= MAX_CYCLE_SESSIONS;
}

export function isValidDueDays(days: number | null): days is number {
  return days !== null && Number.isInteger(days) && days >= 0 && days <= MAX_CYCLE_DUE_DAYS;
}

export function isValidRemindAt(k: number | null, n: number | null): k is number {
  return k !== null && Number.isInteger(k) && k >= 1 && n !== null && k < n;
}

/**
 * The save rules of the field group, shared by every surface that edits it:
 * a price above zero, and for a cycle N in 1–60, due days in 0–60 and
 * 1 ≤ k < N. The API enforces the same bounds; checking here keeps the
 * message next to the input.
 */
export function validateTuitionFields(value: TuitionFieldsValue): TuitionFieldErrors {
  const errors: TuitionFieldErrors = {};
  if (!(value.default_unit_price > 0)) errors.default_unit_price = tuitionFieldMessages.price;
  if (value.model !== "cycle") return errors;
  if (!isValidSessionCount(value.session_count)) {
    errors.session_count = tuitionFieldMessages.sessionCount;
  }
  if (!isValidDueDays(value.due_days)) errors.due_days = tuitionFieldMessages.dueDays;
  if (!isValidRemindAt(value.remind_at, value.session_count)) {
    errors.remind_at = tuitionFieldMessages.remindAt;
  }
  return errors;
}

/** Form schema of the config card. */
export const tuitionFieldsSchema = z
  .object({
    model: z.enum(tuitionModels),
    default_unit_price: z.number().int(),
    session_count: z.number().int().nullable(),
    due_days: z.number().int().nullable(),
    remind_at: z.number().int().nullable(),
  })
  .superRefine((value, ctx) => {
    for (const [path, message] of Object.entries(validateTuitionFields(value))) {
      ctx.addIssue({ code: "custom", path: [path], message });
    }
  });

/** Tuition per cycle, or null until N and the price are both valid. Displayed, never typed. */
export function tuitionPerCycle(value: TuitionFieldsValue): number | null {
  return isValidSessionCount(value.session_count) && value.default_unit_price > 0
    ? value.session_count * value.default_unit_price
    : null;
}

/** The field group a stored class starts from. */
export function toTuitionFieldsValue(
  tuition: ClassTuition,
  defaultUnitPrice: number,
): TuitionFieldsValue {
  return {
    model: tuition.model,
    default_unit_price: defaultUnitPrice,
    session_count: tuition.session_count,
    due_days: tuition.due_days,
    remind_at: tuition.remind_at,
  };
}

/**
 * Whether the field group differs from what the class stores. A per-session
 * class compares only the model and the price: its cycle fields are
 * discarded on save.
 */
export function isTuitionDirty(value: TuitionFieldsValue, stored: TuitionFieldsValue): boolean {
  const keys: TuitionFieldKey[] =
    value.model === "cycle"
      ? ["model", "default_unit_price", "session_count", "due_days", "remind_at"]
      : ["model", "default_unit_price"];
  return keys.some((key) => value[key] !== stored[key]);
}

/**
 * Defaults offered when a form first switches to a cycle: the due date a
 * week after the first session and the reminder three sessions before the
 * end. The session count stays blank: the owner decides it.
 */
export const cycleFieldDefaults = { due_days: 7, remind_at: 3 } as const;

/** `PUT /classes/:id/tuition` body. Per-session sends no cycle fields: the API clears them. */
export interface UpdateClassTuitionInput {
  model: TuitionModel;
  default_unit_price: number;
  session_count?: number;
  due_days?: number;
  remind_at?: number;
  /**
   * On a return to per-session billing, how open enrollments priced other
   * than the class are settled; required by the API only when there are some.
   */
  enrollment_price_mode?: "apply_class_price" | "keep";
}

export function toUpdateClassTuitionInput(value: TuitionFieldsValue): UpdateClassTuitionInput {
  if (value.model !== "cycle") {
    return { model: "per_session", default_unit_price: value.default_unit_price };
  }
  return {
    model: "cycle",
    default_unit_price: value.default_unit_price,
    session_count: value.session_count ?? undefined,
    due_days: value.due_days ?? undefined,
    remind_at: value.remind_at ?? undefined,
  };
}

/** The tuition group of `POST /classes` (`classes.CreateTuitionRequest`); the price travels beside it. */
export interface CreateClassTuitionInput {
  model: TuitionModel;
  session_count?: number;
  due_days?: number;
  remind_at?: number;
}

/**
 * The create body's tuition group, or undefined for per-session: the API
 * defaults a new class to per-session, and a member who is not the owner
 * may not send a cycle at all.
 */
export function toCreateClassTuitionInput(
  value: TuitionFieldsValue,
): CreateClassTuitionInput | undefined {
  if (value.model !== "cycle") return undefined;
  return {
    model: "cycle",
    session_count: value.session_count ?? undefined,
    due_days: value.due_days ?? undefined,
    remind_at: value.remind_at ?? undefined,
  };
}

/** Query of `GET /classes/:id/tuition-preview`; every value overrides the stored one. */
export interface ClassTuitionPreviewParams {
  session_count: number;
  default_unit_price: number;
  due_days?: number;
  remind_at?: number;
}

/** One weekly row of a draft timetable, as `POST /classes/tuition-preview` takes it. */
export interface DraftScheduleInput {
  weekday: number;
  start_time: string;
  duration_min: number;
  effective_from?: string;
}

/** The dates and timetable a create form has so far. */
export interface DraftTimetable {
  start_date: string;
  end_date?: string;
  schedules: DraftScheduleInput[];
}

/** Body of `POST /classes/tuition-preview`. */
export interface DraftTuitionPreviewInput extends DraftTimetable, ClassTuitionPreviewParams {}

/**
 * The preview request a field group allows, or null while N or the price
 * is not valid yet: the API would refuse it. Due days and the reminder go
 * along only when valid, so the preview shows what it can.
 */
export function toPreviewParams(value: TuitionFieldsValue): ClassTuitionPreviewParams | null {
  if (value.model !== "cycle") return null;
  if (!isValidSessionCount(value.session_count) || !(value.default_unit_price > 0)) return null;
  const params: ClassTuitionPreviewParams = {
    session_count: value.session_count,
    default_unit_price: value.default_unit_price,
  };
  if (isValidDueDays(value.due_days)) params.due_days = value.due_days;
  if (isValidRemindAt(value.remind_at, value.session_count)) params.remind_at = value.remind_at;
  return params;
}

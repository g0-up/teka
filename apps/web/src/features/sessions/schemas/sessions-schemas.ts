import { z } from "zod";

/**
 * `sessions.AttendanceSummary` — per-status counts over the session's live
 * attendance records. Null (not zeros) until the session is first confirmed;
 * a confirmed-empty roster is the all-zero non-null object, so calendar
 * badges can tell "chưa điểm danh" apart from "đã điểm danh, lớp trống".
 */
export const attendanceSummarySchema = z.object({
  present: z.number().int(),
  late: z.number().int(),
  absent: z.number().int(),
  excused: z.number().int(),
});

export type AttendanceSummary = z.infer<typeof attendanceSummarySchema>;

/**
 * `sessions.SessionResponse` (`apps/api/internal/features/sessions/dto.go`).
 * `status` is `'planned' | 'held' | 'cancelled'`
 * (`docs/schema_design.sql:201`); `student_count` previews the roster size
 * attendance confirmation would cover, while `attendance_summary` is the
 * live confirmed split (null until first confirm).
 */
export const sessionSchema = z.object({
  id: z.string(),
  class_id: z.string(),
  class_name: z.string(),
  session_date: z.string(),
  start_time: z.string().nullable(),
  status: z.enum(["planned", "held", "cancelled"]),
  cancel_reason: z.string().nullable(),
  attendance_confirmed_at: z.string().nullable(),
  student_count: z.number().int(),
  attendance_summary: attendanceSummarySchema.nullable(),
  created_at: z.string(),
});

export type Session = z.infer<typeof sessionSchema>;

/** `sessions.CancelRequest` — field is `reason`, free text up to 500 chars. */
export const cancelSessionInputSchema = z.object({
  reason: z.string().trim().min(1, "Bắt buộc nhập lý do").max(500, "Tối đa 500 ký tự"),
});

export type CancelSessionInput = z.infer<typeof cancelSessionInputSchema>;

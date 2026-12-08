import { z } from "zod";

/**
 * `attendance.RowResponse` (`apps/api/internal/features/attendance/dto.go`).
 * `status` is one of the four marks (`present` = Đúng giờ, `late` = Muộn,
 * `absent` = Vắng, `excused` = Có lý do) or null when the session has never
 * been confirmed. All four statuses are billable — attendance never changes
 * what a family owes, only what the record shows.
 */
export const attendanceRowSchema = z.object({
  student_id: z.string(),
  student_name: z.string(),
  display_note: z.string().nullable(),
  enrollment_id: z.string(),
  status: z.enum(["present", "late", "absent", "excused"]).nullable(),
  billable: z.boolean(),
  note: z.string().nullable(),
});

export type AttendanceRow = z.infer<typeof attendanceRowSchema>;

/**
 * `attendance.Response` — flat, no nested `session`/`students`/`records`
 * objects: one row per student enrolled as of the session date, present
 * students included. `warning` is set only by confirm, only when the
 * session's date falls inside an already-closed period and the automatic
 * billing reconciliation failed after the attendance write itself succeeded.
 */
export const attendanceResponseSchema = z.object({
  session_id: z.string(),
  session_date: z.string(),
  status: z.enum(["planned", "held", "cancelled"]),
  attendance_confirmed_at: z.string().nullable(),
  rows: z.array(attendanceRowSchema),
  warning: z.string().nullable().optional(),
});

export type AttendanceResponse = z.infer<typeof attendanceResponseSchema>;

/**
 * `attendance.ConfirmMark` — one student's exception from the all-present
 * default. `present` is never sent: an unlisted roster student defaults to
 * it, which is what keeps a normal session at one tap.
 */
export const attendanceMarkSchema = z.object({
  student_id: z.string(),
  status: z.enum(["late", "absent", "excused"]),
  note: z.string().trim().max(500, "Tối đa 500 ký tự").optional(),
});

export type AttendanceMark = z.infer<typeof attendanceMarkSchema>;

/**
 * `attendance.ConfirmRequest`. `marks` deliberately has no `.min()` — an
 * empty array is the legitimate "everyone on time" case. (The server still
 * accepts the deprecated `absent_student_ids` body, but this client only
 * ever sends `marks`.)
 */
export const confirmAttendanceInputSchema = z.object({
  marks: z.array(attendanceMarkSchema),
  note: z.string().trim().max(500, "Tối đa 500 ký tự").optional(),
});

export type ConfirmAttendanceInput = z.infer<typeof confirmAttendanceInputSchema>;

/** `sessions.CancelRequest` — field is `reason`, free text up to 500 chars. */
export const cancelSessionInputSchema = z.object({
  reason: z.string().trim().min(1, "Bắt buộc nhập lý do").max(500, "Tối đa 500 ký tự"),
});

export type CancelSessionInput = z.infer<typeof cancelSessionInputSchema>;

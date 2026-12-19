import { z } from "zod";

/**
 * `schedulelinks.LinkResponse`. Every field is null while the class has no
 * link. `active` is false when no link exists and when a stored link no
 * longer opens (class archived, or more than three days past its end date).
 */
export const classScheduleLinkSchema = z.object({
  url: z.string().nullable(),
  created_at: z.string().nullable(),
  expires_on: z.string().nullable(),
  active: z.boolean(),
});

export type ClassScheduleLink = z.infer<typeof classScheduleLinkSchema>;

export const publicTimetableRowSchema = z.object({
  weekday: z.number().int().min(0).max(6),
  start_time: z.string(),
  duration_min: z.number().int(),
});

export const publicSessionSchema = z.object({
  date: z.string(),
  start_time: z.string().nullable(),
  duration_min: z.number().int().nullable(),
  status: z.enum(["planned", "held", "cancelled"]),
  makeup: z.boolean(),
});

/** `schedulelinks.PublicSchedule` — everything a family sees, and nothing else. */
export const publicScheduleSchema = z.object({
  center_name: z.string(),
  class_name: z.string(),
  room: z.string(),
  from: z.string(),
  to: z.string(),
  timetable: z.array(publicTimetableRowSchema),
  sessions: z.array(publicSessionSchema),
});

export type PublicTimetableRow = z.infer<typeof publicTimetableRowSchema>;
export type PublicSession = z.infer<typeof publicSessionSchema>;
export type PublicSchedule = z.infer<typeof publicScheduleSchema>;

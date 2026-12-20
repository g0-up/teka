import { z } from "zod";

/**
 * A Go nil slice serialises as `null`; every list here reads as an array so
 * components never branch on it.
 */
function list<T extends z.ZodTypeAny>(item: T) {
  return z
    .array(item)
    .nullable()
    .transform((value): z.infer<T>[] => value ?? []);
}

export const tuitionModels = ["cycle", "per_session"] as const;
export const tuitionModelSchema = z.enum(tuitionModels);
export type TuitionModel = z.infer<typeof tuitionModelSchema>;

// --- Class Zalo group binding (`classgroups`) ---

export const groupStates = ["ok", "account_changed", "not_linked"] as const;

/**
 * `classgroups.GroupResponse`. `group_name` and `picked_at` are null while the
 * class has no group. `group_id` and `state` reach the owner only.
 */
export const classZaloGroupSchema = z.object({
  group_id: z.string().optional(),
  group_name: z.string().nullable(),
  picked_at: z.string().nullable(),
  state: z.enum(groupStates).optional(),
});

export type ClassZaloGroup = z.infer<typeof classZaloGroupSchema>;

export const groupRoles = ["owner", "deputy", "member"] as const;
export type GroupRole = (typeof groupRoles)[number];

export const boundClassRefSchema = z.object({
  id: z.string(),
  name: z.string(),
});

export type BoundClassRef = z.infer<typeof boundClassRefSchema>;

/** `classgroups.CandidateGroup`: one group of the owner's Zalo account. */
export const candidateGroupSchema = z.object({
  group_id: z.string(),
  name: z.string(),
  member_count: z.number().int(),
  role: z.enum(groupRoles),
  community: z.boolean(),
  e2ee: z.boolean(),
  locked: z.boolean(),
  may_mention_all: z.boolean(),
  bound_class: boundClassRefSchema.nullable(),
  disabled_reason: z.enum(["e2ee"]).nullable(),
});

export type CandidateGroup = z.infer<typeof candidateGroupSchema>;

export const candidatesSchema = z.object({
  groups: list(candidateGroupSchema),
});

/** `error.details` of a 409 GROUP_BOUND. */
export const groupBoundDetailsSchema = z.object({
  bound_class: boundClassRefSchema,
});

// --- Templates and preview (`groupnotice`) ---

export const variableSchema = z.object({
  key: z.string(),
  label: z.string(),
});

export type NoticeVariable = z.infer<typeof variableSchema>;

export const storedTemplateSchema = z.object({
  body: z.string(),
  updated_at: z.string(),
  updated_by: z.string().nullable(),
});

/** `groupnotice.ModelTemplates`: `template` is null while the system default applies. */
export const modelTemplatesSchema = z.object({
  model: tuitionModelSchema,
  template: storedTemplateSchema.nullable(),
  default: z.string(),
  catalog: list(variableSchema),
});

export type ModelTemplates = z.infer<typeof modelTemplatesSchema>;

/** `groupnotice.CenterTemplatesResponse`. `max_units` counts UTF-16 code units. */
export const centerTemplatesSchema = z.object({
  max_units: z.number().int(),
  monthly_due_day: z.number().int().nullable(),
  cycle: modelTemplatesSchema,
  per_session: modelTemplatesSchema,
});

export type CenterTemplates = z.infer<typeof centerTemplatesSchema>;

export const templateLevels = ["class", "center", "system"] as const;
export type TemplateLevel = (typeof templateLevels)[number];

/** `groupnotice.ClassTemplateResponse`: the template that applies to the class now. */
export const classTemplateSchema = z.object({
  class_id: z.string(),
  model: tuitionModelSchema,
  level: z.enum(templateLevels),
  body: z.string(),
  stored: storedTemplateSchema.nullable(),
  max_units: z.number().int(),
  catalog: list(variableSchema),
});

export type ClassTemplate = z.infer<typeof classTemplateSchema>;

/** `groupnotice.Problem`; `line` is 0 for a problem of the whole template. */
export const problemSchema = z.object({
  line: z.number().int(),
  code: z.string(),
  variable: z.string().optional(),
  message: z.string(),
});

export type TemplateProblem = z.infer<typeof problemSchema>;

export const droppedLineSchema = z.object({
  line: z.number().int(),
  variable: z.string(),
});

export type DroppedLine = z.infer<typeof droppedLineSchema>;

export const previewPeriodSchema = z.object({
  id: z.string(),
  kind: z.enum(["cycle", "month"]),
  label: z.string(),
  issued: z.boolean(),
  closed: z.boolean(),
});

/** `groupnotice.PreviewResponse`. `period` is null when the class has none yet. */
export const previewSchema = z.object({
  text: z.string(),
  units: z.number().int(),
  max_units: z.number().int(),
  mentions: list(z.object({ pos: z.number().int(), len: z.number().int() })),
  dropped: list(droppedLineSchema),
  problems: list(problemSchema),
  model: tuitionModelSchema,
  level: z.enum(templateLevels).optional(),
  period: previewPeriodSchema.nullable(),
});

export type NoticePreview = z.infer<typeof previewSchema>;

/** `error.details` of a 422 TEMPLATE_INVALID. */
export const templateProblemsDetailsSchema = z.object({
  problems: list(problemSchema),
});

export const monthlyDueDaySchema = z.object({
  day: z.number().int().nullable(),
});

/** The fields of `GET /classes` the center editor's class selector needs. */
export const classOptionSchema = z.object({
  id: z.string(),
  name: z.string(),
  tuition: z.object({ model: tuitionModelSchema }).optional(),
});

export type ClassOption = z.infer<typeof classOptionSchema>;

// --- Sending (`groupnotice` send) ---

export const noticeChannels = ["zalo_group", "zalo_manual"] as const;
export const noticeStatuses = ["sending", "sent", "failed", "unknown"] as const;

/** `groupnotice.NoticeRecord`. `finished_at` is null while sending. */
export const noticeRecordSchema = z.object({
  id: z.string(),
  period_id: z.string(),
  notice_key: z.string(),
  channel: z.enum(noticeChannels),
  status: z.enum(noticeStatuses),
  error_code: z.string().nullable(),
  group_name: z.string(),
  rendered_text: z.string(),
  sent_by: z.string().nullable(),
  sent_by_name: z.string().nullable(),
  created_at: z.string(),
  finished_at: z.string().nullable(),
});

export type NoticeRecord = z.infer<typeof noticeRecordSchema>;

export const noticeHistorySchema = z.object({
  notice_key: z.string(),
  records: list(noticeRecordSchema),
});

export type NoticeHistory = z.infer<typeof noticeHistorySchema>;

/**
 * `groupnotice.SendErrorDetails`: present on a send refused or failed after
 * the notice was rendered, so the owner can still copy the text.
 */
export const sendErrorDetailsSchema = z.object({
  rendered_text: z.string(),
  record_id: z.string().optional(),
  previous_at: z.string().optional(),
  units: z.number().int().optional(),
  max_units: z.number().int().optional(),
});

export type SendErrorDetails = z.infer<typeof sendErrorDetailsSchema>;

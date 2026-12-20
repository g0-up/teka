import type { TuitionModel } from "../schemas/group-notice-schemas";

/**
 * One root so a template or due-day change can reach every preview and every
 * class template at once: either may now render differently.
 */
export const groupNoticeKeys = {
  all: ["group-notice"] as const,
  group: (classId: string) => [...groupNoticeKeys.all, "group", classId] as const,
  candidates: (classId: string) => [...groupNoticeKeys.all, "candidates", classId] as const,
  centerTemplates: () => [...groupNoticeKeys.all, "center-templates"] as const,
  classTemplates: () => [...groupNoticeKeys.all, "class-template"] as const,
  /** Keyed by the model too: a model change reads the other model's template. */
  classTemplate: (classId: string, model: TuitionModel) =>
    [...groupNoticeKeys.classTemplates(), classId, model] as const,
  classesOfModel: (model: TuitionModel) => [...groupNoticeKeys.all, "classes", model] as const,
  previews: () => [...groupNoticeKeys.all, "preview"] as const,
  previewsOfClass: (classId: string) => [...groupNoticeKeys.previews(), classId] as const,
  preview: (classId: string, body: string | null, periodId: string | null) =>
    [...groupNoticeKeys.previewsOfClass(classId), periodId ?? "latest", body] as const,
  history: (classId: string, periodId: string) =>
    [...groupNoticeKeys.all, "history", classId, periodId] as const,
};

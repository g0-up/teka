import { keepPreviousData, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";

import {
  getCenterTemplates,
  getClassTemplate,
  listActiveClassesOfModel,
  previewNotice,
  resetCenterTemplate,
  resetClassTemplate,
  saveCenterTemplate,
  saveClassTemplate,
  setMonthlyDueDay,
} from "../api/group-notice-api";
import type {
  CenterTemplates,
  ClassTemplate,
  ModelTemplates,
  TuitionModel,
} from "../schemas/group-notice-schemas";

import { groupNoticeKeys } from "./group-notice-keys";

/** How long typing must pause before the draft is previewed on the server. */
export const PREVIEW_DEBOUNCE_MS = 400;

export function useCenterTemplates() {
  return useQuery({
    queryKey: groupNoticeKeys.centerTemplates(),
    queryFn: getCenterTemplates,
  });
}

export function useClassTemplate(classId: string, model: TuitionModel) {
  return useQuery({
    queryKey: groupNoticeKeys.classTemplate(classId, model),
    queryFn: () => getClassTemplate(classId),
  });
}

/**
 * The center editor's class selector. Classes change elsewhere, so the list is
 * read once per mount of the tab and not shared with the class pages.
 */
export function useActiveClassesOfModel(model: TuitionModel) {
  return useQuery({
    queryKey: groupNoticeKeys.classesOfModel(model),
    queryFn: () => listActiveClassesOfModel(model),
  });
}

export interface PreviewArgs {
  /** The class whose data fills the variables; nothing is read without one. */
  classId: string | null;
  /** A draft body; null renders the template that applies to the class. */
  body: string | null;
  /** Null renders the class's latest cycle or month. */
  periodId: string | null;
  /**
   * Read again on every mount or enable, never served from the cache alone:
   * the text an owner approves before sending must be what the server sends,
   * and schedules, bank details and period data change elsewhere.
   */
  fresh?: boolean;
}

/**
 * The server render of a template. While the next draft renders, the last
 * answer stays on screen so the preview does not flash empty on each pause.
 */
export function useNoticePreview({ classId, body, periodId, fresh = false }: PreviewArgs) {
  return useQuery({
    queryKey: groupNoticeKeys.preview(classId ?? "", body, periodId),
    queryFn: () =>
      previewNotice(classId!, {
        body: body ?? undefined,
        periodId: periodId ?? undefined,
      }),
    enabled: classId !== null,
    placeholderData: keepPreviousData,
    ...(fresh ? { staleTime: 0, refetchOnMount: "always" as const } : {}),
  });
}

/**
 * A center template feeds every class without its own and the preview of
 * each; the center read is patched, the class reads are refreshed.
 */
function useAfterCenterChange() {
  const queryClient = useQueryClient();
  return (saved: ModelTemplates) => {
    queryClient.setQueryData<CenterTemplates>(groupNoticeKeys.centerTemplates(), (previous) =>
      previous ? { ...previous, [saved.model]: saved } : previous,
    );
    return Promise.all([
      queryClient.invalidateQueries({ queryKey: groupNoticeKeys.classTemplates() }),
      queryClient.invalidateQueries({ queryKey: groupNoticeKeys.previews() }),
    ]);
  };
}

export function useSaveCenterTemplate(model: TuitionModel) {
  const afterChange = useAfterCenterChange();
  return useMutation({
    mutationFn: (body: string) => saveCenterTemplate(model, body),
    onSuccess: afterChange,
  });
}

export function useResetCenterTemplate(model: TuitionModel) {
  const afterChange = useAfterCenterChange();
  return useMutation({
    mutationFn: () => resetCenterTemplate(model),
    onSuccess: afterChange,
  });
}

function useAfterClassChange(classId: string) {
  const queryClient = useQueryClient();
  return (saved: ClassTemplate) => {
    queryClient.setQueryData(groupNoticeKeys.classTemplate(classId, saved.model), saved);
    return queryClient.invalidateQueries({ queryKey: groupNoticeKeys.previewsOfClass(classId) });
  };
}

export function useSaveClassTemplate(classId: string) {
  const afterChange = useAfterClassChange(classId);
  return useMutation({
    mutationFn: (body: string) => saveClassTemplate(classId, body),
    onSuccess: afterChange,
  });
}

/** "Dùng mẫu của trung tâm": drops the class's own template. */
export function useResetClassTemplate(classId: string) {
  const afterChange = useAfterClassChange(classId);
  return useMutation({
    mutationFn: () => resetClassTemplate(classId),
    onSuccess: afterChange,
  });
}

/** The due line of every per-session notice reads this day. */
export function useSetMonthlyDueDay() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (day: number | null) => setMonthlyDueDay(day),
    onSuccess: (day) => {
      queryClient.setQueryData<CenterTemplates>(groupNoticeKeys.centerTemplates(), (previous) =>
        previous ? { ...previous, monthly_due_day: day } : previous,
      );
      return queryClient.invalidateQueries({ queryKey: groupNoticeKeys.previews() });
    },
  });
}

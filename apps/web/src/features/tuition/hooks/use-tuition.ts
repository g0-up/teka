import {
  keepPreviousData,
  skipToken,
  useMutation,
  useQuery,
  useQueryClient,
} from "@tanstack/react-query";

import { useDebouncedValue } from "@/lib/hooks/use-debounced-value";

import {
  getClassTuitionPreview,
  previewDraftTuition,
  updateClassTuition,
} from "../api/tuition-api";
import type { CycleDraftParams, CycleSessionsWindow } from "../schemas/cycle-schemas";
import type {
  ClassTuitionPreviewParams,
  DraftTuitionPreviewInput,
  UpdateClassTuitionInput,
} from "../schemas/tuition-schemas";

export const tuitionKeys = {
  all: ["tuition"] as const,
  previews: () => [...tuitionKeys.all, "preview"] as const,
  classPreviews: (classId: string) => [...tuitionKeys.previews(), "class", classId] as const,
  classPreview: (classId: string, params: ClassTuitionPreviewParams) =>
    [...tuitionKeys.classPreviews(classId), params] as const,
  draftPreview: (input: DraftTuitionPreviewInput) =>
    [...tuitionKeys.previews(), "draft", input] as const,
  /**
   * Everything derived from a class's cycles. One prefix, invalidated whole
   * after any write that can move a cycle: opening, deleting, an invoice, an
   * enrolment, a tuition save, a session cancel (which `sessions` matches by
   * value).
   */
  cycles: () => [...tuitionKeys.all, "cycles"] as const,
  classCycles: (classId: string) => [...tuitionKeys.cycles(), "class", classId] as const,
  cycleDetail: (cycleId: string) => [...tuitionKeys.cycles(), "detail", cycleId] as const,
  cycleSessions: (classId: string, window: CycleSessionsWindow) =>
    [...tuitionKeys.cycles(), "sessions", classId, window] as const,
  cycleDraft: (classId: string, params: CycleDraftParams) =>
    [...tuitionKeys.cycles(), "draft", classId, params] as const,
  switchPreview: (classId: string, defaultUnitPrice: number) =>
    [...tuitionKeys.cycles(), "switch-preview", classId, defaultUnitPrice] as const,
  refundPreview: (enrollmentId: string, endedOn: string) =>
    [...tuitionKeys.cycles(), "refund-preview", enrollmentId, endedOn] as const,
};

/**
 * The roster's class cache prefix. A tuition save changes the class row, so
 * every class query refetches; the prefix is matched here rather than
 * imported, since `roster` depends on this feature and not the reverse.
 */
const ROSTER_CLASSES_PREFIX = ["roster", "classes"] as const;

/** How long typing settles before a preview is requested. */
export const PREVIEW_DEBOUNCE_MS = 300;

/**
 * Preview of a stored class's next cycle under the values being edited.
 * `params` null (N or the price not valid yet) asks nothing.
 */
export function useClassTuitionPreview(classId: string, params: ClassTuitionPreviewParams | null) {
  const settled = useDebouncedValue(params, PREVIEW_DEBOUNCE_MS);
  return useQuery({
    queryKey: settled
      ? tuitionKeys.classPreview(classId, settled)
      : tuitionKeys.classPreviews(classId),
    queryFn: settled ? () => getClassTuitionPreview(classId, settled) : skipToken,
    placeholderData: keepPreviousData,
  });
}

/**
 * Preview of the first cycle of a class the create form describes. `input`
 * null (timetable incomplete, or N or the price not valid) asks nothing.
 */
export function useDraftTuitionPreview(input: DraftTuitionPreviewInput | null) {
  const settled = useDebouncedValue(input, PREVIEW_DEBOUNCE_MS);
  return useQuery({
    queryKey: settled ? tuitionKeys.draftPreview(settled) : [...tuitionKeys.previews(), "draft"],
    queryFn: settled ? () => previewDraftTuition(settled) : skipToken,
    placeholderData: keepPreviousData,
  });
}

/** Owner-only save of a class's tuition setting and price. */
export function useUpdateClassTuition(classId: string) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (input: UpdateClassTuitionInput) => updateClassTuition(classId, input),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ROSTER_CLASSES_PREFIX });
      void queryClient.invalidateQueries({ queryKey: tuitionKeys.classPreviews(classId) });
      void queryClient.invalidateQueries({ queryKey: tuitionKeys.cycles() });
    },
  });
}

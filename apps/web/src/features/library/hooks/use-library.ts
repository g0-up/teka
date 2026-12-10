import {
  keepPreviousData,
  useMutation,
  useQuery,
  useQueryClient,
  type QueryClient,
} from "@tanstack/react-query";

import {
  archiveVersion,
  clearLessons,
  createExercise,
  createExerciseGroup,
  createLesson,
  createMaterial,
  createTemplate,
  createVersion,
  deleteExercise,
  deleteExerciseGroup,
  deleteLesson,
  deleteMaterial,
  deleteTemplate,
  duplicateLesson,
  getLesson,
  getTemplate,
  getVersion,
  listExerciseGroups,
  listExercises,
  listLessons,
  listMaterials,
  listTemplates,
  listVersions,
  publishVersion,
  reorderLessons,
  setExerciseStatus,
  setLessonExercises,
  setLessonMaterials,
  setLogFields,
  setMaterialStatus,
  setScoreSet,
  updateExercise,
  updateLesson,
  updateMaterial,
  updateTemplate,
  type ListItemsParams,
  type ListTemplatesParams,
} from "../api/library-api";
import type {
  ExerciseGroupInput,
  ExerciseInput,
  LessonExerciseInput,
  LessonInput,
  LessonMaterialInput,
  LogFieldInput,
  MaterialInput,
  ScoreSetGroupInput,
  TemplateInput,
} from "../schemas/library-schemas";
import {
  exerciseGroupsKeys,
  exercisesKeys,
  lessonsKeys,
  materialsKeys,
  templatesKeys,
  versionsKeys,
} from "./library-keys";

export {
  exerciseGroupsKeys,
  exercisesKeys,
  lessonsKeys,
  materialsKeys,
  templatesKeys,
  versionsKeys,
};

/**
 * A write that marks `keys` stale once it settles. Settled, not success:
 * a failed write (a 409 VERSION_LOCKED or IN_USE, a lost response) still
 * means the cache may be behind the server, and the refetch is what swaps
 * stale rows and buttons for the current state.
 */
function useInvalidatingMutation<TVars, TData>(
  mutationFn: (vars: TVars) => Promise<TData>,
  keys: readonly (readonly unknown[])[],
) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn,
    onSettled: () => {
      for (const queryKey of keys) void queryClient.invalidateQueries({ queryKey });
    },
  });
}

export function useTemplatesList(params: ListTemplatesParams = {}, enabled = true) {
  return useQuery({
    queryKey: templatesKeys.list(params),
    queryFn: () => listTemplates(params),
    enabled,
    placeholderData: keepPreviousData,
  });
}

export function useTemplate(id: string | undefined) {
  return useQuery({
    queryKey: templatesKeys.detail(id ?? ""),
    queryFn: () => getTemplate(id ?? ""),
    enabled: Boolean(id),
  });
}

export function useCreateTemplate() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (input: TemplateInput) => createTemplate(input),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: templatesKeys.lists() });
    },
  });
}

export function useUpdateTemplate(id: string) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (input: TemplateInput) => updateTemplate(id, input),
    onSuccess: (template) => {
      queryClient.setQueryData(templatesKeys.detail(id), template);
      void queryClient.invalidateQueries({ queryKey: templatesKeys.lists() });
    },
  });
}

export function useDeleteTemplate() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (id: string) => deleteTemplate(id),
    onSuccess: (_data, id) => {
      queryClient.removeQueries({ queryKey: templatesKeys.detail(id) });
      void queryClient.invalidateQueries({ queryKey: templatesKeys.lists() });
    },
  });
}

export function useVersions(templateId: string | undefined) {
  return useQuery({
    queryKey: versionsKeys.list(templateId ?? ""),
    queryFn: () => listVersions(templateId ?? ""),
    enabled: Boolean(templateId),
  });
}

/** Version writes refetch the template too: its draft/published summary and version count moved. */
function versionWriteKeys(templateId: string) {
  return [versionsKeys.list(templateId), templatesKeys.detail(templateId), templatesKeys.lists()];
}

export function useCreateVersion(templateId: string) {
  return useInvalidatingMutation(
    (changelog: string | null) => createVersion(templateId, changelog),
    versionWriteKeys(templateId),
  );
}

export function usePublishVersion(templateId: string) {
  return useInvalidatingMutation(
    (versionId: string) => publishVersion(versionId),
    versionWriteKeys(templateId),
  );
}

export function useArchiveVersion(templateId: string) {
  return useInvalidatingMutation(
    (versionId: string) => archiveVersion(versionId),
    versionWriteKeys(templateId),
  );
}

export function useLessons(versionId: string | undefined) {
  return useQuery({
    queryKey: lessonsKeys.list(versionId ?? ""),
    queryFn: () => listLessons(versionId ?? ""),
    enabled: Boolean(versionId),
  });
}

export function useLesson(id: string | undefined) {
  return useQuery({
    queryKey: lessonsKeys.detail(id ?? ""),
    queryFn: () => getLesson(id ?? ""),
    enabled: Boolean(id),
  });
}

/**
 * Every cache a version's lesson or exercise-group content changes stale:
 * the lessons list and every cached lesson detail (a group delete clears the
 * `group_id` those details embed), the version's own detail (its aggregate
 * exercises/materials tabs) and its exercise groups, and — because lesson
 * and group counts roll up into the template's card counts and the
 * material/exercise banks' "Dùng trong" column — the template lists/detail
 * and the catalog bank lists too.
 */
function versionContentKeys(versionId: string, templateId?: string) {
  return [
    lessonsKeys.list(versionId),
    lessonsKeys.details(),
    versionsKeys.detail(versionId),
    exerciseGroupsKeys.list(versionId),
    templatesKeys.lists(),
    materialsKeys.lists(),
    exercisesKeys.lists(),
    ...(templateId ? [versionsKeys.list(templateId), templatesKeys.detail(templateId)] : []),
  ];
}

export function invalidateVersionContent(
  queryClient: QueryClient,
  versionId: string,
  templateId?: string,
) {
  for (const queryKey of versionContentKeys(versionId, templateId)) {
    void queryClient.invalidateQueries({ queryKey });
  }
}

/**
 * Lesson writes change the version's lesson count, so the version list
 * refetches alongside the lessons. Reorder and delete also renumber the
 * sibling lessons, so every cached lesson detail goes stale with them.
 */
export function useCreateLesson(versionId: string, templateId: string) {
  return useInvalidatingMutation(
    (input: LessonInput) => createLesson(versionId, input),
    versionContentKeys(versionId, templateId),
  );
}

export function useDeleteLesson(versionId: string, templateId: string) {
  return useInvalidatingMutation(
    (id: string) => deleteLesson(id),
    versionContentKeys(versionId, templateId),
  );
}

export function useReorderLessons(versionId: string, templateId: string) {
  return useInvalidatingMutation(
    (lessonIds: string[]) => reorderLessons(versionId, lessonIds),
    versionContentKeys(versionId, templateId),
  );
}

export function useUpdateLesson(id: string, versionId: string, templateId: string) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (input: LessonInput) => updateLesson(id, input),
    onSuccess: (lesson) => {
      queryClient.setQueryData(lessonsKeys.detail(id), lesson);
    },
    // Settled, not success: a 409 VERSION_LOCKED means the version was
    // published under the author, and refetching the versions is what
    // swaps the editor for the locked read-only view.
    onSettled: () => {
      void queryClient.invalidateQueries({ queryKey: lessonsKeys.list(versionId) });
      void queryClient.invalidateQueries({ queryKey: lessonsKeys.detail(id) });
      void queryClient.invalidateQueries({ queryKey: versionsKeys.list(templateId) });
    },
  });
}

export function useDuplicateLesson(versionId: string, templateId: string) {
  return useInvalidatingMutation(
    (id: string) => duplicateLesson(id),
    versionContentKeys(versionId, templateId),
  );
}

export function useClearLessons(versionId: string, templateId: string) {
  return useInvalidatingMutation(
    () => clearLessons(versionId),
    versionContentKeys(versionId, templateId),
  );
}

/**
 * A version's own content: score set, log fields and lesson details. Read
 * separately from the version list because it is only needed by the
 * grading panel of one version at a time.
 */
export function useVersionDetail(versionId: string | undefined) {
  return useQuery({
    queryKey: versionsKeys.detail(versionId ?? ""),
    queryFn: () => getVersion(versionId ?? ""),
    enabled: Boolean(versionId),
  });
}

/**
 * Wholesale replace of one version-level list. A 409 VERSION_LOCKED means
 * the version was published under the author, and refetching the versions
 * is what swaps the editor for the read-only view.
 */
export function useSetLogFields(versionId: string, templateId: string) {
  return useInvalidatingMutation(
    (items: LogFieldInput[]) => setLogFields(versionId, items),
    [versionsKeys.detail(versionId), versionsKeys.list(templateId)],
  );
}

export function useSetScoreSet(versionId: string, templateId: string) {
  return useInvalidatingMutation(
    (items: ScoreSetGroupInput[]) => setScoreSet(versionId, items),
    [versionsKeys.detail(versionId), versionsKeys.list(templateId)],
  );
}

export function useExerciseGroups(versionId: string | undefined) {
  return useQuery({
    queryKey: exerciseGroupsKeys.list(versionId ?? ""),
    queryFn: () => listExerciseGroups(versionId ?? ""),
    enabled: Boolean(versionId),
  });
}

/** Exercise-group writes also change the version's own lesson-exercise `group_id` links. */
export function useCreateExerciseGroup(versionId: string, templateId: string) {
  return useInvalidatingMutation(
    (input: ExerciseGroupInput) => createExerciseGroup(versionId, input),
    versionContentKeys(versionId, templateId),
  );
}

export function useDeleteExerciseGroup(versionId: string, templateId: string) {
  return useInvalidatingMutation(
    (groupId: string) => deleteExerciseGroup(versionId, groupId),
    versionContentKeys(versionId, templateId),
  );
}

/**
 * Attachment writes change the lesson detail; `versionContentKeys` already
 * covers it via `lessonsKeys.details()`, plus the lessons list, the
 * version's aggregate tabs and the material/exercise banks' "Dùng trong"
 * column, which all roll up the same attached counts.
 */
export function useSetLessonMaterials(lessonId: string, versionId: string, templateId: string) {
  return useInvalidatingMutation(
    (items: LessonMaterialInput[]) => setLessonMaterials(lessonId, items),
    versionContentKeys(versionId, templateId),
  );
}

export function useSetLessonExercises(lessonId: string, versionId: string, templateId: string) {
  return useInvalidatingMutation(
    (items: LessonExerciseInput[]) => setLessonExercises(lessonId, items),
    versionContentKeys(versionId, templateId),
  );
}

export function useMaterialsList(params: ListItemsParams = {}, enabled = true) {
  return useQuery({
    queryKey: materialsKeys.list(params),
    queryFn: () => listMaterials(params),
    enabled,
    placeholderData: keepPreviousData,
  });
}

export function useExercisesList(params: ListItemsParams = {}, enabled = true) {
  return useQuery({
    queryKey: exercisesKeys.list(params),
    queryFn: () => listExercises(params),
    enabled,
    placeholderData: keepPreviousData,
  });
}

/**
 * Catalog writes: the list refetches, and because lessons embed the
 * catalog row (title, kind, tags) every cached lesson and version detail
 * goes stale too. Delete cannot be undone by a refetch, so 409 IN_USE is
 * left to the caller to surface.
 */
function catalogWriteKeys(listsKey: readonly unknown[]) {
  return [listsKey, lessonsKeys.details(), versionsKeys.details()];
}

export function useCreateMaterial() {
  return useInvalidatingMutation(
    (input: MaterialInput) => createMaterial(input),
    catalogWriteKeys(materialsKeys.lists()),
  );
}

export function useUpdateMaterial(id: string) {
  return useInvalidatingMutation(
    (input: MaterialInput) => updateMaterial(id, input),
    catalogWriteKeys(materialsKeys.lists()),
  );
}

export function useDeleteMaterial() {
  return useInvalidatingMutation(
    (id: string) => deleteMaterial(id),
    catalogWriteKeys(materialsKeys.lists()),
  );
}

export function useSetMaterialStatus() {
  return useInvalidatingMutation(
    (vars: { id: string; active: boolean }) => setMaterialStatus(vars.id, vars.active),
    catalogWriteKeys(materialsKeys.lists()),
  );
}

export function useCreateExercise() {
  return useInvalidatingMutation(
    (input: ExerciseInput) => createExercise(input),
    catalogWriteKeys(exercisesKeys.lists()),
  );
}

export function useUpdateExercise(id: string) {
  return useInvalidatingMutation(
    (input: ExerciseInput) => updateExercise(id, input),
    catalogWriteKeys(exercisesKeys.lists()),
  );
}

export function useDeleteExercise() {
  return useInvalidatingMutation(
    (id: string) => deleteExercise(id),
    catalogWriteKeys(exercisesKeys.lists()),
  );
}

export function useSetExerciseStatus() {
  return useInvalidatingMutation(
    (vars: { id: string; active: boolean }) => setExerciseStatus(vars.id, vars.active),
    catalogWriteKeys(exercisesKeys.lists()),
  );
}

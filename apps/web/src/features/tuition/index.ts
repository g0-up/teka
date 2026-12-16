// Public surface of class tuition. `roster` renders these pieces on the class
// page and the create form; this feature never imports `roster`.
export { TuitionConfigCard } from "./components/tuition-config-card";
export type { TuitionConfigCardProps } from "./components/tuition-config-card";
export { TuitionDraftFields } from "./components/tuition-draft-fields";
export type { TuitionDraftFieldsProps } from "./components/tuition-draft-fields";
export { TuitionFields, TuitionPreviewBox } from "./components/tuition-fields";
export type {
  TuitionFieldsEditable,
  TuitionFieldsProps,
  TuitionPreviewBoxProps,
  TuitionPreviewState,
} from "./components/tuition-fields";
export {
  tuitionKeys,
  useClassTuitionPreview,
  useDraftTuitionPreview,
  useUpdateClassTuition,
} from "./hooks/use-tuition";
export {
  classTuitionSchema,
  defaultClassTuition,
  toCreateClassTuitionInput,
  toTuitionFieldsValue,
  tuitionModels,
  validateTuitionFields,
} from "./schemas/tuition-schemas";
export type {
  ClassTuition,
  CreateClassTuitionInput,
  DraftScheduleInput,
  DraftTimetable,
  TuitionFieldErrors,
  TuitionFieldsValue,
  TuitionModel,
  TuitionPreview,
  UpdateClassTuitionInput,
} from "./schemas/tuition-schemas";

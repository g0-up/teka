import { TuitionFields, TuitionPreviewBox, type TuitionFieldsEditable } from "./tuition-fields";
import { useDraftTuitionPreview } from "../hooks/use-tuition";
import {
  toPreviewParams,
  type DraftTimetable,
  type TuitionFieldErrors,
  type TuitionFieldsValue,
} from "../schemas/tuition-schemas";

export interface TuitionDraftFieldsProps {
  idPrefix: string;
  value: TuitionFieldsValue;
  onChange: (next: TuitionFieldsValue) => void;
  errors?: TuitionFieldErrors;
  /**
   * "all" for the owner; "price" for any other member, who creates
   * per-session classes only and so sees no cycle option to pick.
   */
  editable: Exclude<TuitionFieldsEditable, "none">;
  /** The form's dates and complete weekly rows; null while no row is complete. */
  timetable: DraftTimetable | null;
}

/**
 * The tuition field group of the create-class form, previewing the first
 * cycle from the timetable typed so far. A member other than the owner only
 * sets the per-session price.
 */
export function TuitionDraftFields({
  idPrefix,
  value,
  onChange,
  errors,
  editable,
  timetable,
}: TuitionDraftFieldsProps) {
  const params = toPreviewParams(value);
  const preview = useDraftTuitionPreview(
    editable === "all" && params && timetable ? { ...timetable, ...params } : null,
  );
  const weekdays = timetable?.schedules.map((row) => row.weekday) ?? [];

  return (
    <div className="flex flex-col gap-4">
      <TuitionFields
        idPrefix={idPrefix}
        value={value}
        onChange={onChange}
        errors={errors}
        editable={editable}
        showModel={editable === "all"}
      />
      {editable === "all" ? (
        <TuitionPreviewBox
          value={value}
          weekdays={weekdays}
          timetableMissing={
            timetable ? undefined : "Chọn lịch học trong tuần để xem trước đợt đầu tiên."
          }
          preview={{
            data: preview.data,
            isError: preview.isError,
            error: preview.error,
            isFetching: preview.isFetching,
          }}
        />
      ) : null}
    </div>
  );
}

import { zodResolver } from "@hookform/resolvers/zod";
import { useEffect, useState, type ReactNode } from "react";
import { useForm } from "react-hook-form";

import { HvButton, HvCard, HvNotice, hvToast } from "@/components/hv";
import { FieldError } from "@/components/ui/field";
import { ApiError, apiErrorMessage } from "@/lib/api/errors";

import { TuitionFields, TuitionPreviewBox, type TuitionFieldsEditable } from "./tuition-fields";
import { useClassTuitionPreview, useUpdateClassTuition } from "../hooks/use-tuition";
import {
  isTuitionDirty,
  toPreviewParams,
  toTuitionFieldsValue,
  toUpdateClassTuitionInput,
  tuitionFieldMessages,
  tuitionFieldsSchema,
  type ClassTuition,
  type TuitionFieldErrors,
  type TuitionFieldKey,
  type TuitionFieldsValue,
} from "../schemas/tuition-schemas";

export interface TuitionConfigCardProps {
  classId: string;
  /** Class name for the save toast. */
  classTitle: string;
  tuition: ClassTuition;
  defaultUnitPrice: number;
  /** Weekdays of the class's active timetable (0 = CN), for the preview. */
  weekdays: readonly number[];
  /** False for a self-paced class: it has no calendar to count a cycle on. */
  scheduled: boolean;
  /** The center owner: may change how the class collects and every cycle field. */
  canConfigure: boolean;
  /**
   * Saves a new per-session price through the class update, for a member
   * who may edit the class but not its tuition setting. Absent when the
   * viewer may not. Rejects with the API error.
   */
  onSavePrice?: (price: number) => Promise<unknown>;
  /** Line shown under the preview, e.g. which cycle a change applies from. */
  nextCycleNote?: ReactNode;
}

const CYCLE_NEEDS_SCHEDULE = "Lớp tự học không có lịch nên chỉ thu theo buổi.";

/** Vietnamese text for the field-level errors the tuition save can return. */
const serverFieldMessages: Record<TuitionFieldKey, string> = {
  model: CYCLE_NEEDS_SCHEDULE,
  default_unit_price: tuitionFieldMessages.price,
  session_count: tuitionFieldMessages.sessionCount,
  due_days: tuitionFieldMessages.dueDays,
  remind_at: tuitionFieldMessages.remindAt,
};

function isFieldKey(key: string): key is TuitionFieldKey {
  return key in serverFieldMessages;
}

function savedToast(classTitle: string, value: TuitionFieldsValue): string {
  return value.model === "cycle"
    ? `Đã lưu. ${classTitle} thu theo đợt ${value.session_count} buổi.`
    : `Đã lưu. ${classTitle} thu theo buổi, chốt sổ cuối tháng.`;
}

/**
 * "Học phí của lớp" (prototype `cfgCard`): the class's tuition setting with
 * an in-place preview of what it does. Only the owner changes the setting;
 * a member allowed to edit the class may still change a per-session price;
 * everyone else reads it.
 */
export function TuitionConfigCard({
  classId,
  classTitle,
  tuition,
  defaultUnitPrice,
  weekdays,
  scheduled,
  canConfigure,
  onSavePrice,
  nextCycleNote,
}: TuitionConfigCardProps) {
  const stored = toTuitionFieldsValue(tuition, defaultUnitPrice);
  const storedKey = JSON.stringify(stored);
  const form = useForm<TuitionFieldsValue>({
    resolver: zodResolver(tuitionFieldsSchema),
    defaultValues: stored,
  });
  const update = useUpdateClassTuition(classId);
  const [savingPrice, setSavingPrice] = useState(false);
  // What the form compares against: the stored setting, or the one just
  // saved while the class refetch is still on its way.
  const [baseline, setBaseline] = useState(stored);

  function resetTo(next: TuitionFieldsValue) {
    setBaseline(next);
    form.reset(next);
  }

  // A refetched setting becomes the new baseline.
  useEffect(() => {
    resetTo(JSON.parse(storedKey) as TuitionFieldsValue);
    // resetTo only touches state setters and the stable form.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [storedKey]);

  const editable: TuitionFieldsEditable = canConfigure
    ? "all"
    : onSavePrice && baseline.model === "per_session"
      ? "price"
      : "none";
  const value = form.watch();
  const dirty = isTuitionDirty(value, baseline);
  const pending = update.isPending || savingPrice;
  const preview = useClassTuitionPreview(classId, toPreviewParams(value));
  const { errors } = form.formState;
  const fieldErrors: TuitionFieldErrors = {
    model: errors.model?.message,
    default_unit_price: errors.default_unit_price?.message,
    session_count: errors.session_count?.message,
    due_days: errors.due_days?.message,
    remind_at: errors.remind_at?.message,
  };

  function change(next: TuitionFieldsValue) {
    for (const key of Object.keys(next) as TuitionFieldKey[]) {
      if (next[key] !== form.getValues(key)) {
        form.setValue(key, next[key], { shouldDirty: true });
      }
    }
    form.clearErrors("root");
    // The rules span fields (the reminder must stay below N), so after a
    // failed save every field is rechecked, not only the one edited.
    if (form.formState.isSubmitted) void form.trigger();
  }

  function showSaveError(error: unknown) {
    if (error instanceof ApiError) {
      const keys = Object.keys(error.fields ?? {}).filter(isFieldKey);
      if (keys.length > 0) {
        for (const key of keys) {
          form.setError(key, { type: "server", message: serverFieldMessages[key] });
        }
        return;
      }
      if (error.code === "TUITION_CYCLE_NEEDS_SCHEDULE") {
        form.setError("model", { type: "server", message: CYCLE_NEEDS_SCHEDULE });
        return;
      }
      if (error.code === "TUITION_PRICE_LOCKED") {
        form.setError("root", {
          type: "server",
          message: "Lớp đang thu theo đợt: học phí chỉ đổi được cùng cấu hình học phí.",
        });
        return;
      }
    }
    form.setError("root", {
      type: "server",
      message: apiErrorMessage(error, "Không lưu được cấu hình học phí. Thử lại."),
    });
  }

  const onSubmit = form.handleSubmit(async (values) => {
    if (editable === "all") {
      try {
        const saved = await update.mutateAsync(toUpdateClassTuitionInput(values));
        const next = toTuitionFieldsValue(saved.tuition, saved.default_unit_price);
        resetTo(next);
        hvToast(savedToast(classTitle, next), { variant: "success" });
      } catch (error) {
        showSaveError(error);
      }
      return;
    }
    if (editable === "price" && onSavePrice) {
      setSavingPrice(true);
      try {
        await onSavePrice(values.default_unit_price);
        resetTo({ ...baseline, default_unit_price: values.default_unit_price });
        hvToast(savedToast(classTitle, baseline), { variant: "success" });
      } catch (error) {
        showSaveError(error);
      } finally {
        setSavingPrice(false);
      }
    }
  });

  return (
    <HvCard as="section" aria-labelledby={`tuition-config-${classId}-title`}>
      <form className="flex flex-col gap-4" noValidate onSubmit={(event) => void onSubmit(event)}>
        <h2
          id={`tuition-config-${classId}-title`}
          className="font-display text-[length:var(--text-lg)] font-extrabold text-ink-900"
        >
          Học phí của lớp
        </h2>

        <TuitionFields
          idPrefix={`tuition-config-${classId}`}
          value={value}
          onChange={change}
          errors={fieldErrors}
          editable={pending ? "none" : editable}
          cycleUnavailableReason={scheduled ? undefined : CYCLE_NEEDS_SCHEDULE}
        />

        <TuitionPreviewBox
          value={value}
          weekdays={weekdays}
          preview={{
            data: preview.data,
            isError: preview.isError,
            error: preview.error,
            isFetching: preview.isFetching,
          }}
        />

        {nextCycleNote ? <div>{nextCycleNote}</div> : null}

        {editable === "none" ? (
          <HvNotice tone="info">
            Bạn xem được cấu hình học phí của lớp. Sửa cấu hình học phí cần vai Chủ trung tâm.
          </HvNotice>
        ) : editable === "price" ? (
          <HvNotice tone="info">
            Bạn sửa được học phí mỗi buổi. Đổi cách thu cần vai Chủ trung tâm.
          </HvNotice>
        ) : null}

        <FieldError errors={[errors.root]} />

        {editable !== "none" ? (
          <div className="flex flex-wrap items-center justify-end gap-3">
            {dirty ? (
              <span className="text-[length:var(--text-xs)] text-ink-500">
                Có thay đổi chưa lưu.
              </span>
            ) : null}
            <HvButton
              type="button"
              variant="outline"
              size="sm"
              disabled={!dirty || pending}
              onClick={() => form.reset(baseline)}
            >
              Hoàn tác
            </HvButton>
            <HvButton type="submit" size="sm" disabled={!dirty || pending}>
              {pending ? "Đang lưu…" : "Lưu cấu hình"}
            </HvButton>
          </div>
        ) : null}
      </form>
    </HvCard>
  );
}

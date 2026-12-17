import { zodResolver } from "@hookform/resolvers/zod";
import { useEffect, useState, type ReactNode } from "react";
import { useForm } from "react-hook-form";

import { HvButton, HvCard, HvNotice, hvToast } from "@/components/hv";
import { FieldError } from "@/components/ui/field";
import { ApiError, apiErrorMessage } from "@/lib/api/errors";
import { formatMoney } from "@/lib/utils";

import { SwitchToPerSessionDialog } from "./switch-to-per-session-dialog";
import { TuitionFields, TuitionPreviewBox, type TuitionFieldsEditable } from "./tuition-fields";
import type { SavedClassTuition } from "../api/tuition-api";
import { useClassTuitionPreview, useUpdateClassTuition } from "../hooks/use-tuition";
import type { CycleSummary } from "../schemas/cycle-schemas";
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
  /**
   * The class's latest cycle that is still billed (not part of a left
   * chain): a saved change applies from the one after it. Null when the
   * class has none; undefined when the viewer may not read cycles.
   */
  latestCycle?: CycleSummary | null;
  /** The latest cycle still has sessions to come, so the model cannot change. */
  modelLocked?: boolean;
  /** False hides the price and every amount, for a viewer who may not read tuition money. */
  showAmounts?: boolean;
  /** Replaces the default read-only notice, e.g. to say who may see the money. */
  viewerNote?: ReactNode;
  /** Opens the first cycle; offered by the toast after the first cycle setting is saved. */
  onOpenFirstCycle?: () => void;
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

/** "Đợt n giữ N buổi × giá": what the running cycle keeps while the setting changes. */
function keepsLine(cycle: CycleSummary, showAmounts: boolean): string {
  return `Áp dụng từ Đợt ${cycle.no + 1}; Đợt ${cycle.no} giữ ${cycle.session_count} buổi${
    showAmounts ? ` × ${formatMoney(cycle.unit_price)}` : ""
  }.`;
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
  latestCycle,
  modelLocked = false,
  showAmounts = true,
  viewerNote,
  onOpenFirstCycle,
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
  // The per-session setting waiting for the switch-back confirmation.
  const [switchValue, setSwitchValue] = useState<TuitionFieldsValue | null>(null);
  const runningCycle = modelLocked && latestCycle ? latestCycle : null;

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

  function announceSaved(saved: SavedClassTuition) {
    const next = toTuitionFieldsValue(saved.tuition, saved.default_unit_price);
    resetTo(next);
    if (next.model !== "cycle" || latestCycle === undefined) {
      hvToast(savedToast(classTitle, next), { variant: "success" });
    } else if (runningCycle) {
      hvToast(`Đã lưu. ${keepsLine(runningCycle, showAmounts)}`, { variant: "success" });
    } else if (latestCycle === null) {
      hvToast(`${savedToast(classTitle, next)} Bước tiếp: mở Đợt 1.`, {
        variant: "success",
        duration: 8000,
        ...(onOpenFirstCycle ? { action: { label: "Mở Đợt 1", onClick: onOpenFirstCycle } } : {}),
      });
    } else {
      hvToast("Đã lưu cấu hình.", { variant: "success" });
    }
  }

  const onSubmit = form.handleSubmit(async (values) => {
    if (editable === "all") {
      if (runningCycle && values.model !== baseline.model) {
        form.setError("model", {
          type: "client",
          message: `Đợt ${runningCycle.no} đang chạy: đổi cách thu khi đợt này kết thúc.`,
        });
        return;
      }
      // Leaving cycles goes through the switch preview and its price choice.
      if (baseline.model === "cycle" && values.model === "per_session") {
        setSwitchValue(values);
        return;
      }
      try {
        announceSaved(await update.mutateAsync(toUpdateClassTuitionInput(values)));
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
          modelLockedReason={
            runningCycle
              ? `Đợt ${runningCycle.no} đang chạy: đổi cách thu khi đợt này kết thúc.`
              : undefined
          }
          showAmounts={showAmounts}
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
          cycleNumber={latestCycle ? latestCycle.no + 1 : 1}
          showAmounts={showAmounts}
        />

        {runningCycle && value.model === "cycle" ? (
          <p className="text-[length:var(--text-sm)] font-bold text-ink-700">
            {keepsLine(runningCycle, showAmounts)}
          </p>
        ) : null}

        {viewerNote ? (
          <HvNotice tone="info">{viewerNote}</HvNotice>
        ) : editable === "none" ? (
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
      <SwitchToPerSessionDialog
        value={switchValue}
        onOpenChange={(open) => {
          if (!open) setSwitchValue(null);
        }}
        classId={classId}
        onSaved={announceSaved}
      />
    </HvCard>
  );
}

import { useId, useState } from "react";

import { HvButton, HvSelect } from "@/components/hv";
import { Field, FieldError, FieldGroup, FieldLabel } from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import { useCancelSession, type CancelSessionTarget } from "@/features/sessions";
import { formatWeekdayDate, type CycleDetail, type CycleTrackEntry } from "@/features/tuition";

import { useInvalidateCollectionViews } from "../hooks/use-collections";
import { cancellationErrorMessage } from "../lib/collections-format";

const CANCEL_REASON_PRESETS = [
  "Giáo viên ốm",
  "Ngày lễ",
  "Trung tâm có việc",
  "Thời tiết",
] as const;

const OTHER_REASON = "other";
const REASON_MAX = 500;

export interface ReportCancellationFormProps {
  detail: CycleDetail;
  today: string;
  onCancelled: (date: string) => void;
  onClose: () => void;
}

function targetOf(entry: CycleTrackEntry | undefined, classId: string): CancelSessionTarget | null {
  if (!entry) return null;
  return entry.session_id
    ? { kind: "session", sessionId: entry.session_id }
    : { kind: "date", classId, date: entry.date };
}

/**
 * "Báo huỷ buổi": any uncancelled date of the cycle, past or future. A date
 * the class already has a session row for cancels that session; a projected
 * date is cancelled by date. Either way the cycle keeps its session count and
 * ends one date later. The API refuses a session whose attendance is
 * confirmed, or a chain the class no longer uses; its refusal is shown.
 */
export function ReportCancellationForm({
  detail,
  today,
  onCancelled,
  onClose,
}: ReportCancellationFormProps) {
  const idBase = useId();
  const choices = detail.track.filter((entry) => entry.status !== "cancelled");
  const [date, setDate] = useState("");
  const [preset, setPreset] = useState<string>(CANCEL_REASON_PRESETS[0]);
  const [otherReason, setOtherReason] = useState("");
  const [errors, setErrors] = useState<{ date?: string; reason?: string; root?: string }>({});
  const entry = choices.find((item) => item.date === date);
  const target = targetOf(entry, detail.cycle.class_id);
  // The hook needs a target before one is picked; the submit refuses without one.
  const cancel = useCancelSession(target ?? { kind: "date", classId: detail.cycle.class_id, date });
  const invalidate = useInvalidateCollectionViews();

  function submit(event: React.FormEvent) {
    event.preventDefault();
    const reason = (preset === OTHER_REASON ? otherReason : preset).trim();
    const next: typeof errors = {};
    if (!target) next.date = "Chọn buổi bị huỷ";
    if (!reason) next.reason = "Bắt buộc nhập lý do";
    else if (reason.length > REASON_MAX) next.reason = `Tối đa ${REASON_MAX} ký tự`;
    setErrors(next);
    if (next.date || next.reason) return;
    cancel.mutate(
      { reason },
      {
        onSuccess: () => {
          invalidate();
          onCancelled(date);
        },
        onError: (error) => setErrors({ root: cancellationErrorMessage(error) }),
      },
    );
  }

  return (
    <form
      aria-label="Báo huỷ buổi"
      className="flex flex-col gap-3 rounded-[var(--radius-lg)] border border-line-200 bg-cream-100 p-3"
      onSubmit={submit}
      noValidate
    >
      <FieldGroup>
        <div className="grid gap-3 sm:grid-cols-2">
          <Field data-invalid={Boolean(errors.date)}>
            <FieldLabel htmlFor={`${idBase}-date`}>Buổi bị huỷ</FieldLabel>
            <HvSelect
              id={`${idBase}-date`}
              sheetTitle="Buổi bị huỷ"
              searchNoun="buổi"
              placeholder="Chọn buổi…"
              className="w-full"
              options={choices.map((item) => ({
                value: item.date,
                label: `${formatWeekdayDate(item.date)}${item.date <= today ? " · đã qua" : ""}`,
              }))}
              value={date}
              onValueChange={setDate}
              aria-invalid={Boolean(errors.date)}
            />
            {errors.date ? <FieldError>{errors.date}</FieldError> : null}
          </Field>
          <Field data-invalid={Boolean(errors.reason) && preset !== OTHER_REASON}>
            <FieldLabel htmlFor={`${idBase}-reason`}>Lý do</FieldLabel>
            <HvSelect
              id={`${idBase}-reason`}
              sheetTitle="Lý do"
              className="w-full"
              options={[
                ...CANCEL_REASON_PRESETS.map((reason) => ({ value: reason, label: reason })),
                { value: OTHER_REASON, label: "Lý do khác…" },
              ]}
              value={preset}
              onValueChange={setPreset}
            />
          </Field>
        </div>
        {preset === OTHER_REASON ? (
          <Field data-invalid={Boolean(errors.reason)}>
            <FieldLabel htmlFor={`${idBase}-other`}>Ghi lý do</FieldLabel>
            <Input
              id={`${idBase}-other`}
              value={otherReason}
              maxLength={REASON_MAX}
              aria-invalid={Boolean(errors.reason)}
              onChange={(event) => setOtherReason(event.target.value)}
            />
          </Field>
        ) : null}
        {errors.reason ? <FieldError>{errors.reason}</FieldError> : null}
        <p className="text-[length:var(--text-xs)] text-ink-500" aria-live="polite">
          {entry
            ? entry.date <= today
              ? "Buổi này đã qua nên số buổi đã qua của đợt giảm một. Học phí không đổi: đợt vẫn đủ số buổi và kết thúc muộn hơn một buổi."
              : "Học phí không đổi: đợt vẫn đủ số buổi và kết thúc muộn hơn một buổi."
            : "Chọn buổi để báo huỷ."}
        </p>
        {errors.root ? <FieldError>{errors.root}</FieldError> : null}
        <div className="flex flex-wrap justify-end gap-2">
          <HvButton type="button" variant="ghost" size="sm" onClick={onClose}>
            Thôi
          </HvButton>
          <HvButton type="submit" variant="danger" size="sm" disabled={cancel.isPending}>
            {cancel.isPending ? "Đang báo huỷ…" : "Báo huỷ"}
          </HvButton>
        </div>
      </FieldGroup>
    </form>
  );
}

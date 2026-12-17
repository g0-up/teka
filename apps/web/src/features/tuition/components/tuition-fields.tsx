import { MoneyInput } from "@/components/shared/money-input";
import { Field, FieldError, FieldLabel } from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import { apiErrorMessage } from "@/lib/api/errors";
import { cn, formatMoney } from "@/lib/utils";

import { formatWeekdayDate, formatWeekdayList } from "../lib/tuition-format";
import {
  cycleFieldDefaults,
  MAX_CYCLE_DUE_DAYS,
  MAX_CYCLE_SESSIONS,
  MIN_CYCLE_SESSIONS,
  toPreviewParams,
  tuitionPerCycle,
  type TuitionFieldErrors,
  type TuitionFieldsValue,
  type TuitionModel,
  type TuitionPreview,
} from "../schemas/tuition-schemas";

/**
 * What the viewer may change: everything (the owner), only the per-session
 * price (a `classes.edit` holder on a per-session class), or nothing.
 */
export type TuitionFieldsEditable = "all" | "price" | "none";

const MODEL_OPTIONS: { value: TuitionModel; title: string; description: string }[] = [
  {
    value: "per_session",
    title: "Theo buổi · thu sau",
    description: "Cuối tháng chốt sổ, tiền tính theo số buổi đã điểm danh. Đây là cách hiện có.",
  },
  {
    value: "cycle",
    title: "Theo đợt · thu trước",
    description:
      "Thu trước cho một đợt N buổi theo lịch của lớp. Điểm danh không ảnh hưởng tới học phí.",
  },
];

const hintClassName = "text-[length:var(--text-2xs)] text-ink-500";

export interface TuitionFieldsProps {
  /** Prefix of every input id, unique on the page. */
  idPrefix: string;
  value: TuitionFieldsValue;
  onChange: (next: TuitionFieldsValue) => void;
  errors?: TuitionFieldErrors;
  editable: TuitionFieldsEditable;
  /** Set when the class cannot collect by cycle (no timetable): the option is disabled with this reason. */
  cycleUnavailableReason?: string;
  /** False hides the "Cách thu" choice, for a form that only sets a per-session price. */
  showModel?: boolean;
  /** Set while a cycle runs: the choice of model is locked with this reason. */
  modelLockedReason?: string;
  /** False hides the price and every amount, for a viewer who may not read tuition money. */
  showAmounts?: boolean;
}

/** Parses a count input: blank is null, anything else its integer value. */
function parseCount(raw: string): number | null {
  if (raw.trim() === "") return null;
  const parsed = Number(raw);
  return Number.isFinite(parsed) ? Math.trunc(parsed) : null;
}

/**
 * The tuition field group (prototype `cfgCard`): how the class collects,
 * the per-session price and, for a cycle, N, the due days and the reminder.
 * Tuition per cycle is shown, never typed. Controlled: the owning form keeps
 * the value and runs `validateTuitionFields`.
 */
export function TuitionFields({
  idPrefix,
  value,
  onChange,
  errors = {},
  editable,
  cycleUnavailableReason,
  showModel = true,
  modelLockedReason,
  showAmounts = true,
}: TuitionFieldsProps) {
  const cycle = value.model === "cycle";
  const cycleFieldsDisabled = editable !== "all";
  const perCycle = tuitionPerCycle(value);
  const set = <K extends keyof TuitionFieldsValue>(key: K, next: TuitionFieldsValue[K]) =>
    onChange({ ...value, [key]: next });

  function pickModel(model: TuitionModel) {
    if (model === value.model) return;
    onChange(
      model === "cycle"
        ? {
            ...value,
            model,
            due_days: value.due_days ?? cycleFieldDefaults.due_days,
            remind_at: value.remind_at ?? cycleFieldDefaults.remind_at,
          }
        : { ...value, model },
    );
  }

  return (
    <div className="flex flex-col gap-4">
      {showModel ? (
        <fieldset className="m-0 border-0 p-0">
          <legend className="mb-2 text-[length:var(--text-xs)] font-extrabold text-ink-500">
            Cách thu
          </legend>
          <div className="grid gap-3 sm:grid-cols-2">
            {MODEL_OPTIONS.map((option) => {
              const on = value.model === option.value;
              const unavailable = option.value === "cycle" && cycleUnavailableReason !== undefined;
              const disabled =
                editable !== "all" || modelLockedReason !== undefined || (unavailable && !on);
              return (
                <label
                  key={option.value}
                  className={cn(
                    "flex gap-3 rounded-[var(--radius-md)] border-[1.5px] p-3 transition-colors",
                    on ? "border-mint-400 bg-mint-50" : "border-line-200 bg-white",
                    disabled
                      ? "cursor-not-allowed opacity-70"
                      : "cursor-pointer hover:border-mint-300",
                  )}
                >
                  <input
                    type="radio"
                    name={`${idPrefix}-model`}
                    value={option.value}
                    checked={on}
                    disabled={disabled}
                    onChange={() => pickModel(option.value)}
                    className="mt-1 size-4 shrink-0 accent-mint-500"
                  />
                  <span className="min-w-0">
                    <span className="block font-display text-[length:var(--text-sm)] font-bold text-ink-900">
                      {option.title}
                    </span>
                    <span className={cn("block", hintClassName)}>{option.description}</span>
                    {unavailable ? (
                      <span className="mt-1 block text-[length:var(--text-2xs)] font-bold text-sun-600">
                        {cycleUnavailableReason}
                      </span>
                    ) : null}
                  </span>
                </label>
              );
            })}
          </div>
          {modelLockedReason ? (
            <p className="mt-2 text-[length:var(--text-xs)] font-bold text-sun-600">
              {modelLockedReason}
            </p>
          ) : null}
          <FieldError
            className="mt-2"
            errors={[errors.model ? { message: errors.model } : undefined]}
          />
        </fieldset>
      ) : null}

      <div className="grid gap-4 sm:grid-cols-2">
        {cycle ? (
          <Field data-invalid={Boolean(errors.session_count)}>
            <FieldLabel htmlFor={`${idPrefix}-session-count`}>Số buổi mỗi đợt</FieldLabel>
            <Input
              id={`${idPrefix}-session-count`}
              type="number"
              inputMode="numeric"
              min={MIN_CYCLE_SESSIONS}
              max={MAX_CYCLE_SESSIONS}
              disabled={cycleFieldsDisabled}
              aria-invalid={Boolean(errors.session_count)}
              value={value.session_count ?? ""}
              onChange={(event) => set("session_count", parseCount(event.target.value))}
            />
            <FieldError
              errors={[errors.session_count ? { message: errors.session_count } : undefined]}
            />
          </Field>
        ) : null}
        {showAmounts ? (
          <Field data-invalid={Boolean(errors.default_unit_price)}>
            <FieldLabel htmlFor={`${idPrefix}-unit-price`}>Học phí mỗi buổi (₫)</FieldLabel>
            <MoneyInput
              id={`${idPrefix}-unit-price`}
              autoComplete="off"
              disabled={editable === "none"}
              aria-invalid={Boolean(errors.default_unit_price)}
              value={value.default_unit_price}
              onChange={(price) => set("default_unit_price", price)}
            />
            <FieldError
              errors={[
                errors.default_unit_price ? { message: errors.default_unit_price } : undefined,
              ]}
            />
          </Field>
        ) : null}
        {cycle ? (
          <>
            {showAmounts ? (
              <div className="flex flex-col gap-2">
                <span
                  id={`${idPrefix}-per-cycle-label`}
                  className="text-[length:var(--text-sm)] leading-snug font-medium select-none"
                >
                  Học phí mỗi đợt
                </span>
                <output
                  aria-labelledby={`${idPrefix}-per-cycle-label`}
                  className="flex h-9 items-center rounded-[var(--radius-md)] border border-line-200 bg-cream-100 px-3 font-display font-bold text-ink-900"
                >
                  {perCycle === null ? "…" : formatMoney(perCycle)}
                </output>
                <span className={hintClassName}>Tự tính: số buổi × học phí mỗi buổi</span>
              </div>
            ) : null}
            <Field data-invalid={Boolean(errors.due_days)}>
              <FieldLabel htmlFor={`${idPrefix}-due-days`}>Hạn nộp</FieldLabel>
              <div className="flex items-center gap-2">
                <Input
                  id={`${idPrefix}-due-days`}
                  type="number"
                  inputMode="numeric"
                  min={0}
                  max={MAX_CYCLE_DUE_DAYS}
                  className="w-20"
                  disabled={cycleFieldsDisabled}
                  aria-invalid={Boolean(errors.due_days)}
                  aria-describedby={`${idPrefix}-due-days-suffix`}
                  value={value.due_days ?? ""}
                  onChange={(event) => set("due_days", parseCount(event.target.value))}
                />
                <span id={`${idPrefix}-due-days-suffix`} className={hintClassName}>
                  ngày sau buổi đầu của đợt
                </span>
              </div>
              <FieldError errors={[errors.due_days ? { message: errors.due_days } : undefined]} />
            </Field>
            <Field data-invalid={Boolean(errors.remind_at)}>
              <FieldLabel htmlFor={`${idPrefix}-remind-at`}>Nhắc tạo đợt kế</FieldLabel>
              <div className="flex items-center gap-2">
                <span className={hintClassName}>khi còn</span>
                <Input
                  id={`${idPrefix}-remind-at`}
                  type="number"
                  inputMode="numeric"
                  min={1}
                  max={MAX_CYCLE_SESSIONS - 1}
                  className="w-20"
                  disabled={cycleFieldsDisabled}
                  aria-invalid={Boolean(errors.remind_at)}
                  aria-describedby={`${idPrefix}-remind-at-suffix`}
                  value={value.remind_at ?? ""}
                  onChange={(event) => set("remind_at", parseCount(event.target.value))}
                />
                <span id={`${idPrefix}-remind-at-suffix`} className={hintClassName}>
                  buổi
                </span>
              </div>
              <FieldError errors={[errors.remind_at ? { message: errors.remind_at } : undefined]} />
            </Field>
          </>
        ) : null}
      </div>
    </div>
  );
}

/** The preview query state a `TuitionPreviewBox` renders. */
export interface TuitionPreviewState {
  data: TuitionPreview | undefined;
  isError: boolean;
  error: unknown;
  /** True while the request for the current values is still on its way. */
  isFetching: boolean;
}

export interface TuitionPreviewBoxProps {
  value: TuitionFieldsValue;
  /** Weekdays the class meets on (0 = CN), for "học T4, T6". */
  weekdays: readonly number[];
  preview: TuitionPreviewState;
  /** The cycle the preview describes; 1 until the class has cycles. */
  cycleNumber?: number;
  /**
   * Shown instead of a cycle preview when the timetable is not complete
   * enough to project, e.g. a create form with no weekly slot yet.
   */
  timetableMissing?: string;
  /** False leaves every amount out, for a viewer who may not read tuition money. */
  showAmounts?: boolean;
}

const listClassName = "mt-1 flex list-disc flex-col gap-1 pl-5";

/**
 * What the values on screen will do, in place before saving (prototype
 * `cfgPreview`). A cycle's dates come from the API's projection of the
 * class's calendar; nothing here recomputes them.
 */
export function TuitionPreviewBox({
  value,
  weekdays,
  preview,
  cycleNumber = 1,
  timetableMissing,
  showAmounts = true,
}: TuitionPreviewBoxProps) {
  return (
    <div
      aria-live="polite"
      className="rounded-[var(--radius-md)] bg-cream-100 p-[var(--space-3)] text-[length:var(--text-sm)] leading-snug text-ink-700"
    >
      <PreviewContent
        value={value}
        weekdays={weekdays}
        preview={preview}
        cycleNumber={cycleNumber}
        timetableMissing={timetableMissing}
        showAmounts={showAmounts}
      />
    </div>
  );
}

function PreviewContent({
  value,
  weekdays,
  preview,
  cycleNumber,
  timetableMissing,
  showAmounts,
}: Required<Omit<TuitionPreviewBoxProps, "timetableMissing">> & { timetableMissing?: string }) {
  if (value.model !== "cycle") {
    return (
      <>
        <strong>Với cấu hình này</strong>
        <ul className={listClassName}>
          <li>
            Cuối mỗi tháng chốt sổ: tiền = số buổi tính tiền theo điểm danh
            {showAmounts
              ? ` × ${value.default_unit_price > 0 ? formatMoney(value.default_unit_price) : "…"}`
              : " × học phí mỗi buổi"}
            .
          </li>
          <li>
            Không có đợt và không thu trước. Quy trình giữ như hiện tại: Chốt sổ, Gửi thông báo, Thu
            tiền theo kỳ.
          </li>
        </ul>
      </>
    );
  }
  if (toPreviewParams(value) === null) {
    return (
      <span>Nhập số buổi mỗi đợt và học phí mỗi buổi để xem trước đợt, số tiền và hạn nộp.</span>
    );
  }
  if (timetableMissing !== undefined) return <span>{timetableMissing}</span>;
  if (preview.isError) {
    return (
      <span>
        Chưa xem trước được đợt: {apiErrorMessage(preview.error, "kiểm tra kết nối rồi thử lại.")}
      </span>
    );
  }
  const data = preview.data;
  if (data === undefined) return <span>Đang tính lịch của đợt…</span>;

  const days = formatWeekdayList(weekdays);
  if (data.status === "schedule_too_short") {
    return (
      <div className={cn(preview.isFetching && "opacity-70")}>
        <strong>Lịch của lớp chưa đủ cho một đợt</strong>
        <ul className={listClassName}>
          <li>
            {data.available_sessions === 0
              ? `Từ ${formatWeekdayDate(data.from)} lớp không còn buổi nào theo lịch.`
              : `Từ ${formatWeekdayDate(data.first_day ?? data.from)} lịch của lớp chỉ còn ${data.available_sessions} buổi, chưa đủ ${data.session_count} buổi cho Đợt ${cycleNumber}.`}
          </li>
          <li>Giảm số buổi mỗi đợt, hoặc thêm lịch học hay lùi ngày kết thúc của lớp.</li>
        </ul>
      </div>
    );
  }

  return (
    <div className={cn(preview.isFetching && "opacity-70")}>
      <strong>Với cấu hình này</strong>
      <ul className={listClassName}>
        <li>
          Đợt {cycleNumber} gồm {data.session_count} buổi
          {data.first_day ? `, từ ${formatWeekdayDate(data.first_day)}` : ""}
          {days ? `, học ${days}` : ""}
          {data.projected_end
            ? `, dự kiến kết thúc ${formatWeekdayDate(data.projected_end)} nếu không có buổi huỷ`
            : ""}
          .
        </li>
        {showAmounts ? (
          <li>
            Mỗi học sinh đóng trước {data.session_count} × {formatMoney(data.default_unit_price)} ={" "}
            <b>{formatMoney(data.tuition_per_cycle)}</b>
            {data.due_date
              ? `, hạn nộp ${formatWeekdayDate(data.due_date)} (sửa được khi mở đợt)`
              : ""}
            .
          </li>
        ) : data.due_date ? (
          <li>Hạn nộp {formatWeekdayDate(data.due_date)} (sửa được khi mở đợt).</li>
        ) : null}
        {data.prompt_date && value.remind_at !== null ? (
          <li>
            Sau buổi {formatWeekdayDate(data.prompt_date)}, khi đợt còn {value.remind_at} buổi, hệ
            thống nhắc tạo Đợt {cycleNumber + 1}.
          </li>
        ) : null}
        <li>
          Điểm danh không làm đổi số tiền, tiến độ đợt hay ngày kết thúc. Chỉ buổi bị huỷ trên lịch
          mới làm đợt lùi.
        </li>
      </ul>
    </div>
  );
}

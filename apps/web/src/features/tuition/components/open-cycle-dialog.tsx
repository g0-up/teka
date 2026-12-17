import { useState, type FormEvent, type ReactNode } from "react";

import {
  HvButton,
  HvModal,
  HvNotice,
  HvSelect,
  hvToast,
  type HvSelectOption,
} from "@/components/hv";
import { Field, FieldError, FieldLabel } from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import { apiErrorMessage } from "@/lib/api/errors";
import { addDaysIso, cn, formatMoney } from "@/lib/utils";

import { useCycleDraft, useCycleSessions, useOpenCycle } from "../hooks/use-cycles";
import { cycleErrorMessage, isCycleAlreadyOpen } from "../lib/cycle-errors";
import { formatWeekdayDate } from "../lib/tuition-format";
import {
  cycleSessionCountMessage,
  isCycleSessionCount,
  type CycleCandidate,
  type CycleDraft,
  type CycleDraftParams,
  type CycleSummary,
} from "../schemas/cycle-schemas";
import { MAX_CYCLE_SESSIONS, MIN_CYCLE_SESSIONS } from "../schemas/tuition-schemas";

/** Projected sessions offered as the first one of Đợt 1. */
const FIRST_SESSION_OPTIONS = 12;
/** How far ahead the first-session picker looks, in days. */
const FIRST_SESSION_HORIZON_DAYS = 120;

const DUE_ON_REQUIRED = "Chọn hạn nộp.";
const DUE_ON_PAST = "Hạn nộp không được trước hôm nay.";
const STUDENTS_REQUIRED = "Chọn ít nhất một học sinh.";

function parseCount(raw: string): number | null {
  if (raw.trim() === "") return null;
  const parsed = Number(raw);
  return Number.isFinite(parsed) ? Math.trunc(parsed) : null;
}

function datesList(dates: readonly string[]): string {
  return dates.map(formatWeekdayDate).join(", ");
}

/** Why the draft cannot be opened as it stands, or null when it can. */
function draftBlocker(draft: CycleDraft): ReactNode {
  switch (draft.status) {
    case "ok":
      return null;
    case "schedule_too_short":
      return draft.available_sessions === 0
        ? "Lịch của lớp không còn buổi nào cho đợt này. Thêm lịch học hoặc lùi ngày kết thúc của lớp."
        : `Lịch của lớp chỉ còn ${draft.available_sessions} buổi, chưa đủ ${draft.session_count} buổi cho Đợt ${draft.cycle_no}. Giảm số buổi trong đợt hoặc thêm lịch học.`;
    case "closed_month":
      return `Các buổi ${datesList(draft.blocking_dates)} thuộc tháng đã chốt sổ nên không vào đợt được.${
        draft.first_allowed
          ? ` Đợt sớm nhất bắt đầu ${formatWeekdayDate(draft.first_allowed)}.`
          : ""
      }`;
    case "successor_exists":
      return `Đợt ${draft.cycle_no} đã được mở. Đóng hộp này để xem đợt đó.`;
  }
}

export interface CycleDraftDialogProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  classId: string;
  /** Class name for the title and the toast. */
  classTitle: string;
  kind: "first" | "next";
  /** The class's configured session count, the dialog's default. */
  defaultSessionCount: number | null;
  /** The cycle being followed, for the next cycle's heading. */
  previous?: CycleSummary;
  today: string;
  onOpened?: () => void;
}

/**
 * The form both cycle dialogs share: session count, due date and students,
 * with the draft endpoint as the preview of what opening creates. Opening
 * creates draft invoices only; nothing reaches parents until each is issued.
 */
export function CycleDraftDialog({
  open,
  onOpenChange,
  classId,
  classTitle,
  kind,
  defaultSessionCount,
  previous,
  today,
  onOpened,
}: CycleDraftDialogProps) {
  const [firstSession, setFirstSession] = useState<string | null>(null);
  // Undefined follows the class's configured count until the owner types one.
  const [sessionCountEdit, setSessionCount] = useState<number | null | undefined>(undefined);
  const sessionCount = sessionCountEdit === undefined ? defaultSessionCount : sessionCountEdit;
  // Null follows the draft's due date until the owner picks one.
  const [dueOn, setDueOn] = useState<string | null>(null);
  const [picks, setPicks] = useState<ReadonlyMap<string, boolean>>(new Map());
  const [submitted, setSubmitted] = useState(false);
  const [rootError, setRootError] = useState<string | null>(null);
  const openMutation = useOpenCycle(classId);

  const sessions = useCycleSessions(
    classId,
    open && kind === "first"
      ? { from: today, to: addDaysIso(today, FIRST_SESSION_HORIZON_DAYS) }
      : null,
  );
  const sessionOptions: HvSelectOption[] = (sessions.data ?? [])
    .filter((session) => session.status !== "cancelled" && session.date >= today)
    .slice(0, FIRST_SESSION_OPTIONS)
    .map((session) => ({
      value: session.date,
      label: formatWeekdayDate(session.date),
      meta: session.off_schedule ? "Buổi bù" : undefined,
    }));

  const countValid = isCycleSessionCount(sessionCount);
  const params: CycleDraftParams | null =
    open && countValid
      ? {
          session_count: sessionCount,
          ...(kind === "first" && firstSession ? { first_session: firstSession } : {}),
        }
      : null;
  const draft = useCycleDraft(classId, params);
  const data = countValid ? draft.data : undefined;
  const effectiveDue = dueOn ?? data?.due_on ?? "";
  const firstValue = firstSession ?? data?.first_session ?? "";
  if (firstValue && !sessionOptions.some((option) => option.value === firstValue)) {
    sessionOptions.unshift({ value: firstValue, label: formatWeekdayDate(firstValue) });
  }
  const students = data?.students ?? [];

  function isPicked(candidate: CycleCandidate): boolean {
    return picks.get(candidate.enrollment_id) ?? (kind === "first" || candidate.in_previous_cycle);
  }
  const picked = students.filter(isPicked);

  function reset() {
    setFirstSession(null);
    setSessionCount(undefined);
    setDueOn(null);
    setPicks(new Map());
    setSubmitted(false);
    setRootError(null);
  }

  function handleOpenChange(next: boolean) {
    if (!next) reset();
    onOpenChange(next);
  }

  const errors = {
    session_count: countValid ? undefined : cycleSessionCountMessage,
    due_on: !effectiveDue ? DUE_ON_REQUIRED : effectiveDue < today ? DUE_ON_PAST : undefined,
    students: data && picked.length === 0 ? STUDENTS_REQUIRED : undefined,
  };
  const blocker = data ? draftBlocker(data) : null;
  const showCountError =
    Boolean(errors.session_count) && (submitted || sessionCountEdit !== undefined);

  function submit(event: FormEvent) {
    event.preventDefault();
    setSubmitted(true);
    setRootError(null);
    if (!data || !countValid || errors.due_on || errors.students || blocker) return;
    openMutation.mutate(
      {
        ...(kind === "first" && data.first_session ? { first_session: data.first_session } : {}),
        enrollment_ids: picked.map((candidate) => candidate.enrollment_id),
        session_count: sessionCount,
        due_on: effectiveDue,
        cycle_no: data.cycle_no,
      },
      {
        onSuccess: (detail) => {
          const count = detail.invoices.length;
          hvToast(
            kind === "first"
              ? `Đã mở ${classTitle} · Đợt ${detail.cycle.no} và tạo ${count} hoá đơn nháp. Chưa gửi gì cho phụ huynh.`
              : `Đã tạo ${classTitle} · Đợt ${detail.cycle.no} và ${count} hoá đơn nháp. Chưa gửi gì cho phụ huynh.`,
            { variant: "success" },
          );
          handleOpenChange(false);
          onOpened?.();
        },
        onError: (error) => {
          if (isCycleAlreadyOpen(error)) {
            // Staying open would offer the cycle after the one that won;
            // close instead and let the reloaded list show what is open.
            hvToast(
              `${classTitle} · Đợt ${data.cycle_no} đã được mở trước đó. Danh sách đợt vừa được tải lại.`,
            );
            handleOpenChange(false);
            return;
          }
          setRootError(cycleErrorMessage(error, "Không mở được đợt. Thử lại."));
        },
      },
    );
  }

  const cycleNo = data?.cycle_no ?? (kind === "first" ? 1 : (previous?.no ?? 0) + 1);
  const formId = `cycle-${kind}-form-${classId}`;
  const title =
    kind === "first" ? `Mở Đợt 1 · ${classTitle}` : `Tạo Đợt ${cycleNo} · ${classTitle}`;
  const description =
    kind === "first" ? (
      "Số buổi và học phí lấy từ cấu hình lớp rồi chốt vào đợt này. Sửa cấu hình lớp sau đó chỉ áp dụng cho đợt kế."
    ) : (
      <>
        {previous?.last ? `Đợt ${previous.no} kết thúc ${formatWeekdayDate(previous.last)}. ` : ""}
        Đợt mới bắt đầu ở buổi chưa huỷ đầu tiên sau đó
        {data?.first_session ? (
          <>
            : <b>{formatWeekdayDate(data.first_session)}</b>
          </>
        ) : null}
        .
      </>
    );

  return (
    <HvModal
      open={open}
      onOpenChange={handleOpenChange}
      size="lg"
      stickyFooter
      title={title}
      description={description}
      footer={
        <>
          <HvButton type="button" variant="ghost" onClick={() => handleOpenChange(false)}>
            Huỷ
          </HvButton>
          <HvButton
            type="submit"
            form={formId}
            disabled={openMutation.isPending || !data || blocker !== null}
          >
            {openMutation.isPending
              ? "Đang tạo…"
              : kind === "first"
                ? "Mở đợt và tạo hoá đơn nháp"
                : "Tạo hoá đơn nháp"}
          </HvButton>
        </>
      }
    >
      <form id={formId} noValidate onSubmit={submit} className="flex flex-col gap-4">
        <div className="grid gap-4 sm:grid-cols-3">
          {kind === "first" ? (
            <Field>
              <FieldLabel htmlFor={`${formId}-first`}>Buổi đầu của đợt</FieldLabel>
              <HvSelect
                id={`${formId}-first`}
                sheetTitle="Buổi đầu của đợt"
                placeholder={sessions.isPending ? "Đang tải lịch…" : "Chọn buổi"}
                className="w-full"
                options={sessionOptions}
                value={firstValue}
                onValueChange={setFirstSession}
              />
            </Field>
          ) : null}
          <Field data-invalid={showCountError}>
            <FieldLabel htmlFor={`${formId}-count`}>Số buổi trong đợt</FieldLabel>
            <Input
              id={`${formId}-count`}
              type="number"
              inputMode="numeric"
              min={MIN_CYCLE_SESSIONS}
              max={MAX_CYCLE_SESSIONS}
              aria-invalid={showCountError}
              value={sessionCount ?? ""}
              onChange={(event) => setSessionCount(parseCount(event.target.value))}
            />
            {showCountError ? <FieldError>{errors.session_count}</FieldError> : null}
          </Field>
          <Field data-invalid={submitted && Boolean(errors.due_on)}>
            <FieldLabel htmlFor={`${formId}-due`}>Hạn nộp</FieldLabel>
            <Input
              id={`${formId}-due`}
              type="date"
              min={today}
              aria-invalid={submitted && Boolean(errors.due_on)}
              value={effectiveDue}
              onChange={(event) => setDueOn(event.target.value)}
            />
            {submitted && errors.due_on ? <FieldError>{errors.due_on}</FieldError> : null}
          </Field>
        </div>

        <fieldset className="m-0 flex flex-col gap-2 border-0 p-0">
          <legend className="mb-2 text-[length:var(--text-xs)] font-extrabold text-ink-500">
            {kind === "first"
              ? "Học sinh trong đợt (mỗi em một hoá đơn nháp)"
              : "Học sinh còn học (mỗi em một hoá đơn nháp)"}
          </legend>
          {data && students.length === 0 ? (
            <p className="text-[length:var(--text-sm)] text-ink-500">
              Lớp chưa có học sinh nào đang học trong đợt này.
            </p>
          ) : null}
          <ul className="flex max-h-60 flex-col gap-1 overflow-y-auto">
            {students.map((candidate) => (
              <li key={candidate.enrollment_id}>
                <label className="flex cursor-pointer items-center gap-3 rounded-[var(--radius-sm)] px-2 py-1.5 hover:bg-cream-100">
                  <input
                    type="checkbox"
                    className="size-4 accent-mint-500"
                    checked={isPicked(candidate)}
                    onChange={(event) =>
                      setPicks((current) =>
                        new Map(current).set(candidate.enrollment_id, event.target.checked),
                      )
                    }
                  />
                  <span className="min-w-0 flex-1 font-bold text-ink-900">
                    {candidate.student_name}
                  </span>
                  <span className="text-[length:var(--text-xs)] text-ink-500">
                    {candidate.quantity} buổi · {formatMoney(candidate.amount)}
                  </span>
                </label>
              </li>
            ))}
          </ul>
          {submitted && errors.students ? <FieldError>{errors.students}</FieldError> : null}
        </fieldset>

        <DraftPreview
          kind={kind}
          draft={data}
          isError={countValid && draft.isError}
          error={draft.error}
          isFetching={draft.isFetching}
          pickedCount={picked.length}
          dueOn={effectiveDue}
        />

        {blocker ? <HvNotice tone="warning">{blocker}</HvNotice> : null}
        {data?.status === "closed_month" && kind === "first" && data.first_allowed ? (
          <HvButton
            type="button"
            size="xs"
            variant="outline"
            className="self-start"
            onClick={() => setFirstSession(data.first_allowed)}
          >
            Bắt đầu từ {formatWeekdayDate(data.first_allowed)}
          </HvButton>
        ) : null}
        {rootError ? <FieldError>{rootError}</FieldError> : null}
      </form>
    </HvModal>
  );
}

function DraftPreview({
  kind,
  draft,
  isError,
  error,
  isFetching,
  pickedCount,
  dueOn,
}: {
  kind: "first" | "next";
  draft: CycleDraft | undefined;
  isError: boolean;
  error: unknown;
  isFetching: boolean;
  pickedCount: number;
  dueOn: string;
}) {
  let content: ReactNode;
  if (isError) {
    content = `Chưa xem trước được đợt: ${apiErrorMessage(error, "kiểm tra kết nối rồi thử lại.")}`;
  } else if (!draft) {
    content = isFetching
      ? "Đang tính lịch của đợt…"
      : `Nhập số buổi từ ${MIN_CYCLE_SESSIONS} đến ${MAX_CYCLE_SESSIONS} để xem trước.`;
  } else if (draft.status !== "ok") {
    content = null;
  } else {
    const perInvoice = `${draft.session_count} buổi × ${formatMoney(draft.unit_price)} = ${formatMoney(
      draft.session_count * draft.unit_price,
    )}`;
    const partial = draft.students.some((student) => student.quantity < draft.session_count);
    content = (
      <>
        {kind === "first" ? (
          <>
            Đợt {draft.cycle_no} gồm {draft.session_count} buổi
            {draft.first_session ? `, từ ${formatWeekdayDate(draft.first_session)}` : ""}
            {draft.projected_end
              ? `, dự kiến kết thúc ${formatWeekdayDate(draft.projected_end)}`
              : ""}
            .{" "}
          </>
        ) : null}
        Sẽ tạo <b>{pickedCount} hoá đơn nháp</b>, mỗi hoá đơn {perInvoice}
        {kind === "first" && dueOn ? `, hạn nộp ${formatWeekdayDate(dueOn)}` : ""}.
        {partial ? " Học sinh vào sau buổi đầu chỉ tính các buổi còn lại." : ""} Chưa gửi gì cho phụ
        huynh; chủ trung tâm xem từng hoá đơn rồi mới phát hành.
      </>
    );
  }
  if (content === null) return null;
  return (
    <p
      aria-live="polite"
      className={cn(
        "rounded-[var(--radius-md)] bg-cream-100 p-[var(--space-3)] text-[length:var(--text-sm)] leading-snug text-ink-700",
        isFetching && draft && "opacity-70",
      )}
    >
      {content}
    </p>
  );
}

export interface OpenCycleDialogProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  classId: string;
  /** Class name for the title and the toast. */
  classTitle: string;
  /** The class's configured session count, the dialog's default. */
  defaultSessionCount: number | null;
  today: string;
  onOpened?: () => void;
}

/** "Mở Đợt 1" (prototype dialog `open`): the class's first cycle with its draft invoices. */
export function OpenCycleDialog(props: OpenCycleDialogProps) {
  return <CycleDraftDialog {...props} kind="first" />;
}

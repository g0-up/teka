import { useEffect, useRef, useState } from "react";
import { Link } from "react-router";

import { HvBadge, HvButton, HvConfirmDialog, HvModal, HvNotice, hvToast } from "@/components/hv";
import { ApiError, apiErrorMessage, NETWORK_ERROR } from "@/lib/api/errors";
import { copyToClipboard, formatDateTime } from "@/lib/utils";

import {
  useNoticeHistory,
  useRecordManualNotice,
  useSendGroupNotice,
} from "../hooks/use-group-notice-send";
import { useNoticePreview } from "../hooks/use-group-notice-templates";
import {
  classSettingsPath,
  DM_RUNS_PATH,
  offersManualSend,
  PROFILE_ZALO_PATH,
  recordStatusLabel,
  sendFailureCopy,
  type SendFailureCopy,
  type SendFailureKind,
} from "../lib/group-notice-copy";
import {
  sendErrorDetailsSchema,
  type NoticePreview,
  type NoticeRecord,
} from "../schemas/group-notice-schemas";

export interface GroupNoticeSendDialogProps {
  classId: string;
  periodId: string;
  groupName: string;
  open: boolean;
  onOpenChange: (open: boolean) => void;
}

interface Failure extends SendFailureCopy {
  code: string;
  /** The notice as the server rendered it for this attempt, when it got that far. */
  renderedText: string | null;
  /** Whether the failed attempt was a confirmed resend; a retry keeps it. */
  resend: boolean;
}

/**
 * Anything but an `ApiError` (a response that would not parse included) means
 * the server's answer was not read, which is as unknown as no answer at all.
 */
function toFailure(error: unknown, resend: boolean): Failure {
  const apiError = error instanceof ApiError ? error : null;
  // No envelope (a proxy 502/504, a cut-off body) means the API never said how
  // the send ended: it may still go out, so it reads like a send with no answer.
  const code = !apiError || apiError.code === "UNKNOWN_ERROR" ? NETWORK_ERROR : apiError.code;
  const details = sendErrorDetailsSchema.safeParse(apiError?.details);
  const parsed = details.success ? details.data : null;
  return {
    code,
    renderedText: parsed?.rendered_text ?? null,
    resend,
    ...sendFailureCopy(code, parsed?.previous_at),
  };
}

/**
 * The server refuses to send (or record) a cycle with nothing issued or a
 * month not closed yet; the preview already says which, so the dialog says it
 * before the owner tries.
 */
function periodBlockCode(period: NoticePreview["period"] | undefined): string | null {
  if (!period) return null;
  if (period.kind === "cycle" && !period.issued) return "NOTHING_ISSUED";
  if (period.kind === "month" && !period.closed) return "MONTH_NOT_CLOSED";
  return null;
}

const FAILURE_TITLES: Partial<Record<SendFailureKind, string>> = {
  confirm: "Đã có lượt gửi trước",
  unknown: "Chưa rõ kết quả gửi",
};

/**
 * Posts this period's tuition notice into the class's Zalo group. Shows what
 * will be sent and what was sent before. A refusal keeps the text at hand so
 * the owner can paste it by hand and record that, unless the server would
 * refuse that record too or the outcome of the send is not known yet.
 */
export function GroupNoticeSendDialog({
  classId,
  periodId,
  groupName,
  open,
  onOpenChange,
}: GroupNoticeSendDialogProps) {
  const preview = useNoticePreview({
    classId: open ? classId : null,
    body: null,
    periodId,
    fresh: true,
  });
  const history = useNoticeHistory(classId, periodId, open);
  const send = useSendGroupNotice(classId, periodId);
  const manual = useRecordManualNotice(classId, periodId);
  const [failure, setFailure] = useState<Failure | null>(null);
  const [confirming, setConfirming] = useState<Failure | null>(null);
  // A request outlives a dialog closed by its parent; its answer must not
  // reopen a prompt (or leave a stale failure) once the owner has moved on.
  const openRef = useRef(open);
  useEffect(() => {
    openRef.current = open;
  }, [open]);

  const text = failure?.renderedText ?? preview.data?.text ?? "";
  const problems = preview.data?.problems ?? [];
  const busy = send.isPending || manual.isPending;
  const blockCode = periodBlockCode(preview.data?.period);
  const manualOffered =
    blockCode === null && (failure ? offersManualSend(failure.code) : problems.length > 0);

  function handleOpenChange(next: boolean) {
    // Closing mid-request would hide its outcome while the server may still
    // deliver the notice.
    if (!next && busy) return;
    if (!next) {
      setFailure(null);
      setConfirming(null);
    }
    onOpenChange(next);
  }

  function closeAfterSuccess() {
    setFailure(null);
    setConfirming(null);
    onOpenChange(false);
  }

  function handleSend(resend: boolean) {
    setConfirming(null);
    send.mutate(resend, {
      onSuccess: () => {
        if (!openRef.current) return;
        hvToast(`Đã gửi thông báo vào nhóm ${groupName}`, { variant: "success" });
        closeAfterSuccess();
      },
      onError: (error) => {
        if (!openRef.current) return;
        const next = toFailure(error, resend);
        setFailure(next);
        // An unknown outcome needs no extra read: the history is refreshed
        // after every attempt (see useSendGroupNotice).
        if (next.kind === "confirm") setConfirming(next);
      },
    });
  }

  function handleManual() {
    manual.mutate(undefined, {
      onSuccess: () => {
        if (!openRef.current) return;
        hvToast("Đã ghi nhận gửi tay", { variant: "success" });
        closeAfterSuccess();
      },
      onError: (error) => {
        if (!openRef.current) return;
        if (error instanceof ApiError && error.code === "SEND_IN_PROGRESS") {
          setFailure(toFailure(error, false));
          return;
        }
        hvToast(apiErrorMessage(error, "Không ghi nhận được. Thử lại sau."), {
          variant: "danger",
        });
      },
    });
  }

  async function handleCopy() {
    const copied = await copyToClipboard(text);
    hvToast(copied ? "Đã sao chép" : "Không thể sao chép", {
      variant: copied ? "success" : "danger",
    });
  }

  return (
    <HvModal
      open={open}
      onOpenChange={handleOpenChange}
      title="Gửi thông báo vào nhóm Zalo"
      description={`Nhóm: ${groupName}`}
      size="lg"
      footer={
        <>
          <HvButton
            type="button"
            variant="ghost"
            disabled={busy}
            onClick={() => handleOpenChange(false)}
          >
            Đóng
          </HvButton>
          <HvButton
            type="button"
            disabled={
              busy ||
              preview.isPending ||
              preview.isFetching ||
              text === "" ||
              problems.length > 0 ||
              blockCode !== null
            }
            onClick={() => handleSend(false)}
          >
            {send.isPending ? "Đang gửi…" : "Gửi"}
          </HvButton>
        </>
      }
    >
      <div className="flex flex-col gap-4">
        {failure ? (
          <FailureNotice
            failure={failure}
            classId={classId}
            busy={busy}
            onRetry={() => handleSend(failure.resend)}
            onReloadHistory={() => void history.refetch()}
          />
        ) : blockCode !== null ? (
          <HvNotice tone="warning" title="Chưa gửi được">
            {sendFailureCopy(blockCode).message}
          </HvNotice>
        ) : null}

        <section aria-label="Nội dung thông báo" className="flex flex-col gap-2">
          {preview.data?.period ? (
            <p className="text-[length:var(--text-sm)] font-bold text-ink-900">
              Thông báo {preview.data.period.label}
            </p>
          ) : null}
          {preview.isPending ? (
            <p role="status" className="text-[length:var(--text-xs)] text-ink-500">
              Đang dựng thông báo…
            </p>
          ) : preview.isError && failure === null ? (
            <HvNotice tone="danger">
              {apiErrorMessage(preview.error, "Không dựng được thông báo.")}{" "}
              <button
                type="button"
                className="font-bold underline"
                onClick={() => void preview.refetch()}
              >
                Thử lại
              </button>
            </HvNotice>
          ) : null}
          {problems.length > 0 && failure === null ? (
            <HvNotice tone="danger" title="Mẫu tin có lỗi">
              <ul className="list-disc pl-4">
                {problems.map((problem, index) => (
                  <li key={`${problem.line}-${problem.code}-${index}`}>{problem.message}</li>
                ))}
              </ul>
            </HvNotice>
          ) : null}
          {text !== "" ? (
            <div
              data-testid="group-notice-text"
              className="max-h-72 overflow-y-auto whitespace-pre-wrap break-words rounded-[var(--radius-lg)] bg-sky-50 p-3 text-[length:var(--text-xs)] text-ink-700"
            >
              {text}
            </div>
          ) : null}
          {manualOffered && text !== "" ? (
            <div className="flex flex-wrap gap-2">
              <HvButton
                type="button"
                variant="secondary"
                size="sm"
                onClick={() => void handleCopy()}
              >
                Sao chép
              </HvButton>
              <HvButton
                type="button"
                variant="secondary"
                size="sm"
                disabled={busy}
                onClick={handleManual}
              >
                Đã gửi tay
              </HvButton>
            </div>
          ) : null}
        </section>

        <section aria-label="Lịch sử gửi" className="flex flex-col gap-2">
          <p className="text-[length:var(--text-sm)] font-bold text-ink-900">Lịch sử gửi</p>
          {history.isPending ? (
            <p role="status" className="text-[length:var(--text-xs)] text-ink-500">
              Đang tải lịch sử…
            </p>
          ) : history.isError ? (
            <p className="text-[length:var(--text-xs)] text-coral-600">
              Không tải được lịch sử gửi.
            </p>
          ) : history.data.records.length === 0 ? (
            <p className="text-[length:var(--text-xs)] text-ink-500">Chưa gửi lần nào.</p>
          ) : (
            <ul className="flex flex-col gap-1.5">
              {history.data.records.map((record) => (
                <HistoryRow key={record.id} record={record} />
              ))}
            </ul>
          )}
        </section>
      </div>

      {/* Nested inside the send dialog so it closes with it and never stands alone. */}
      <HvConfirmDialog
        open={open && confirming !== null}
        onOpenChange={(next) => {
          if (!next) setConfirming(null);
        }}
        title={
          confirming?.code === "OUTCOME_UNKNOWN" ? "Kiểm tra nhóm trước" : "Gửi lại thông báo?"
        }
        description={confirming?.message}
        confirmLabel="Gửi lại"
        pending={send.isPending}
        onConfirm={() => handleSend(true)}
      />
    </HvModal>
  );
}

interface FailureNoticeProps {
  failure: Failure;
  classId: string;
  busy: boolean;
  onRetry: () => void;
  onReloadHistory: () => void;
}

function FailureNotice({ failure, classId, busy, onRetry, onReloadHistory }: FailureNoticeProps) {
  return (
    <HvNotice
      tone={failure.kind === "confirm" || failure.kind === "unknown" ? "warning" : "danger"}
      title={FAILURE_TITLES[failure.kind] ?? "Chưa gửi được"}
    >
      <p>{failure.message}</p>
      <div className="mt-2 flex flex-wrap gap-2">
        {failure.kind === "retry" ? (
          <HvButton type="button" size="sm" variant="secondary" disabled={busy} onClick={onRetry}>
            Thử lại
          </HvButton>
        ) : null}
        {failure.kind === "in_progress" || failure.kind === "unknown" ? (
          <HvButton type="button" size="sm" variant="secondary" onClick={onReloadHistory}>
            Xem kết quả
          </HvButton>
        ) : null}
        {failure.kind === "dm_run" ? (
          <Link to={DM_RUNS_PATH} className="font-bold underline">
            Xem các lượt gửi tin riêng
          </Link>
        ) : null}
        {failure.kind === "relink" ? (
          <Link to={PROFILE_ZALO_PATH} className="font-bold underline">
            Mở hồ sơ để liên kết Zalo
          </Link>
        ) : null}
        {failure.kind === "repick" ? (
          <Link to={classSettingsPath(classId)} className="font-bold underline">
            Chọn nhóm trong thông tin lớp
          </Link>
        ) : null}
      </div>
    </HvNotice>
  );
}

const STATUS_BADGE = {
  sent: "success",
  failed: "danger",
  unknown: "warning",
  sending: "info",
} as const;

function HistoryRow({ record }: { record: NoticeRecord }) {
  const variant = record.channel === "zalo_manual" ? "neutral" : STATUS_BADGE[record.status];
  return (
    <li className="flex flex-wrap items-center gap-2 text-[length:var(--text-xs)] text-ink-700">
      <HvBadge variant={variant} size="sm">
        {recordStatusLabel(record.channel, record.status)}
      </HvBadge>
      <span>{formatDateTime(record.finished_at ?? record.created_at)}</span>
      {record.sent_by_name ? <span className="text-ink-500">· {record.sent_by_name}</span> : null}
      {record.error_code ? (
        <span className="text-ink-500">· {sendFailureCopy(record.error_code).message}</span>
      ) : null}
    </li>
  );
}

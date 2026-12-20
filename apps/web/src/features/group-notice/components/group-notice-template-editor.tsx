import { useId, useRef, useState, type ReactNode } from "react";

import { HvButton, HvNotice, hvToast } from "@/components/hv";
import { ApiError, apiErrorMessage } from "@/lib/api/errors";
import { textareaClassName } from "@/lib/forms/textarea-class";
import { useDebouncedValue } from "@/lib/hooks/use-debounced-value";
import { cn } from "@/lib/utils";

import { PREVIEW_DEBOUNCE_MS, useNoticePreview } from "../hooks/use-group-notice-templates";
import {
  templateProblemsDetailsSchema,
  type NoticePreview,
  type NoticeVariable,
  type TemplateProblem,
} from "../schemas/group-notice-schemas";

/** Inserted by the "@All" chip; the server turns it into a mention of everyone. */
const MENTION_ALL = "@All";

/**
 * The server reads "@All" as a mention only where a word ends after it, so
 * "@AllThông" stays plain text. A variable counts as a word start too: its
 * value is what follows the token once rendered.
 */
const CONTINUES_WORD = /^[\p{L}\p{Nd}_{]/u;

/** The "@All" token, padded so the text after the cursor cannot glue onto it. */
function mentionAllBefore(rest: string): string {
  return CONTINUES_WORD.test(rest) ? `${MENTION_ALL} ` : MENTION_ALL;
}

export interface GroupNoticeTemplateEditorProps {
  /** The template stored now (or the default); the draft starts from it. */
  initialBody: string;
  /** In UTF-16 code units of the NFC text, as the server counts a template it stores. */
  maxUnits: number;
  catalog: NoticeVariable[];
  /** The class whose data fills the preview; null shows no preview. */
  previewClassId: string | null;
  /** Rendered above the preview, e.g. the center editor's class selector. */
  previewControls?: ReactNode;
  /** Shown in the preview's place when there is no class to preview with. */
  previewEmpty?: ReactNode;
  /** Rejects with the API's error; a TEMPLATE_INVALID lists its problems inline. */
  onSave: (body: string) => Promise<unknown>;
  saving: boolean;
  /** Further buttons beside "Lưu mẫu" (reset to the default or the center's). */
  actions?: ReactNode;
  /** Names the textarea for assistive tech and tests. */
  label: string;
}

interface SaveProblems {
  body: string;
  problems: TemplateProblem[];
}

function problemText(problem: TemplateProblem): string {
  return problem.line > 0 ? `Dòng ${problem.line}: ${problem.message}` : problem.message;
}

/**
 * A notice rendered over the limit is a property of one class's data, not of
 * the template, so it warns without blocking the save; a template over the
 * limit is caught by the counter.
 */
function isRenderOverflow(problem: TemplateProblem, draftUnits: number, maxUnits: number) {
  return problem.code === "too_long" && draftUnits <= maxUnits;
}

/**
 * The editor shared by the center and class levels: a textarea, chips that
 * insert a variable at the cursor, a counter in the server's unit, and a
 * server preview of the draft that names the lines it would drop.
 */
export function GroupNoticeTemplateEditor({
  initialBody,
  maxUnits,
  catalog,
  previewClassId,
  previewControls,
  previewEmpty,
  onSave,
  saving,
  actions,
  label,
}: GroupNoticeTemplateEditorProps) {
  const textareaId = useId();
  const counterId = useId();
  const textareaRef = useRef<HTMLTextAreaElement>(null);
  const [draft, setDraft] = useState(initialBody);
  const [saveProblems, setSaveProblems] = useState<SaveProblems | null>(null);
  const settled = useDebouncedValue(draft, PREVIEW_DEBOUNCE_MS);
  const preview = useNoticePreview({ classId: previewClassId, body: settled, periodId: null });

  const units = draft.normalize("NFC").length;
  const overLimit = units > maxUnits;
  const blank = draft.trim() === "";
  const previewIsCurrent =
    preview.data !== undefined && !preview.isPlaceholderData && settled === draft;
  const previewProblems = preview.data?.problems ?? [];
  const failedSave = saveProblems?.body === draft ? saveProblems.problems : [];
  const overflows = (problem: TemplateProblem) => isRenderOverflow(problem, units, maxUnits);
  const blocks = (problem: TemplateProblem) => !overflows(problem);
  const shownProblems = (failedSave.length > 0 ? failedSave : previewProblems).filter(blocks);
  const renderOverflow = previewProblems.find(overflows);
  const draftProblems = [...failedSave, ...(previewIsCurrent ? previewProblems : [])].filter(
    blocks,
  );
  const canSave =
    draft !== initialBody && !blank && !overLimit && draftProblems.length === 0 && !saving;

  function insert(chip: string | ((rest: string) => string)) {
    const area = textareaRef.current;
    const start = area?.selectionStart ?? draft.length;
    const end = area?.selectionEnd ?? draft.length;
    const rest = draft.slice(end);
    const token = typeof chip === "string" ? chip : chip(rest);
    const next = draft.slice(0, start) + token + rest;
    setDraft(next);
    const caret = start + token.length;
    requestAnimationFrame(() => {
      area?.focus();
      area?.setSelectionRange(caret, caret);
    });
  }

  async function handleSave() {
    const body = draft;
    try {
      await onSave(body);
      setSaveProblems(null);
      hvToast("Đã lưu mẫu tin", { variant: "success" });
    } catch (error) {
      if (error instanceof ApiError && error.code === "TEMPLATE_INVALID") {
        const details = templateProblemsDetailsSchema.safeParse(error.details);
        setSaveProblems({ body, problems: details.success ? details.data.problems : [] });
      }
      hvToast(apiErrorMessage(error, "Không lưu được mẫu tin. Thử lại sau."), {
        variant: "danger",
      });
    }
  }

  return (
    <div className="flex flex-col gap-4 lg:grid lg:grid-cols-2">
      <div className="flex min-w-0 flex-col gap-2">
        <label htmlFor={textareaId} className="text-[length:var(--text-sm)] font-bold text-ink-900">
          {label}
        </label>
        <textarea
          id={textareaId}
          ref={textareaRef}
          value={draft}
          onChange={(event) => setDraft(event.target.value)}
          rows={12}
          aria-describedby={counterId}
          aria-invalid={overLimit || shownProblems.length > 0 ? true : undefined}
          className={cn(textareaClassName, "font-mono text-[length:var(--text-sm)]")}
        />
        <p
          id={counterId}
          aria-live="polite"
          className={cn(
            "self-end text-[length:var(--text-xs)] tabular-nums",
            overLimit ? "font-bold text-coral-600" : "text-ink-500",
          )}
        >
          {units}/{maxUnits} ký tự
        </p>
        <div role="group" aria-label="Chèn biến" className="flex flex-wrap gap-1.5">
          <HvButton
            type="button"
            size="xs"
            variant="outline"
            aria-label={`Chèn ${MENTION_ALL}`}
            onClick={() => insert(mentionAllBefore)}
          >
            {MENTION_ALL}
          </HvButton>
          {catalog.map((variable) => (
            <HvButton
              key={variable.key}
              type="button"
              size="xs"
              variant="outline"
              title={`{${variable.key}}`}
              aria-label={`Chèn ${variable.label}`}
              onClick={() => insert(`{${variable.key}}`)}
            >
              {variable.label}
            </HvButton>
          ))}
        </div>
        {shownProblems.length > 0 ? (
          <HvNotice tone="danger" title="Mẫu tin có lỗi">
            <ul className="list-disc pl-4">
              {shownProblems.map((problem, index) => (
                <li key={`${problem.line}-${problem.code}-${index}`}>{problemText(problem)}</li>
              ))}
            </ul>
          </HvNotice>
        ) : null}
        <div className="flex flex-wrap gap-2">
          <HvButton type="button" size="sm" disabled={!canSave} onClick={() => void handleSave()}>
            {saving ? "Đang lưu…" : "Lưu mẫu"}
          </HvButton>
          {actions}
        </div>
      </div>

      <div className="flex min-w-0 flex-col gap-2">
        {previewControls}
        {previewClassId === null ? (
          previewEmpty
        ) : preview.isPending ? (
          <p role="status" className="text-[length:var(--text-xs)] text-ink-500">
            Đang dựng bản xem trước…
          </p>
        ) : preview.isError ? (
          <HvNotice tone="danger">
            Không dựng được bản xem trước.{" "}
            <button
              type="button"
              className="font-bold underline"
              onClick={() => void preview.refetch()}
            >
              Thử lại
            </button>
          </HvNotice>
        ) : (
          <PreviewPanel
            preview={preview.data}
            stale={!previewIsCurrent}
            renderOverflow={renderOverflow}
          />
        )}
      </div>
    </div>
  );
}

interface PreviewPanelProps {
  preview: NoticePreview;
  stale: boolean;
  renderOverflow: TemplateProblem | undefined;
}

function PreviewPanel({ preview, stale, renderOverflow }: PreviewPanelProps) {
  return (
    <section aria-label="Xem trước" className="flex flex-col gap-2">
      <p className="text-[length:var(--text-sm)] font-bold text-ink-900">
        {preview.period
          ? `Xem trước với ${preview.period.label}`
          : "Xem trước (lớp chưa có đợt hay tháng nào)"}
      </p>
      {preview.period === null ? (
        <p className="text-[length:var(--text-xs)] text-ink-500">
          Các dòng dùng biến của đợt hoặc tháng sẽ bị bỏ cho tới khi lớp có kỳ thu đầu tiên.
        </p>
      ) : null}
      <div
        aria-busy={stale || undefined}
        className={cn(
          "min-h-24 whitespace-pre-wrap break-words rounded-[var(--radius-lg)] bg-sky-50 p-3 text-[length:var(--text-xs)] text-ink-700",
          stale && "opacity-60",
        )}
      >
        {preview.text === "" ? (
          <span className="text-ink-500">Sửa lỗi của mẫu để xem trước.</span>
        ) : (
          preview.text
        )}
      </div>
      <p className="self-end text-[length:var(--text-xs)] tabular-nums text-ink-500">
        Thông báo dài {preview.units}/{preview.max_units} ký tự
      </p>
      <p className="self-end text-[length:var(--text-xs)] text-ink-500">
        Gắn @All: {preview.mentions.length > 0 ? "có" : "không"}
      </p>
      {renderOverflow ? (
        <HvNotice tone="warning">
          {renderOverflow.message}. Gửi tự động cho lớp này sẽ bị từ chối.
        </HvNotice>
      ) : null}
      {preview.dropped.length > 0 ? (
        <div className="text-[length:var(--text-xs)] text-ink-700">
          <p className="font-bold">Dòng bị bỏ vì biến trống:</p>
          <ul aria-label="Dòng bị bỏ" className="list-disc pl-4">
            {preview.dropped.map((drop) => (
              <li key={`${drop.line}-${drop.variable}`}>
                Dòng {drop.line}: {`{${drop.variable}}`}
              </li>
            ))}
          </ul>
        </div>
      ) : null}
    </section>
  );
}

import { useState } from "react";

import { HvButton, HvCard } from "@/components/hv";

import type { LessonPlan } from "../lib/teaching-store";
import { PlanStatusPill } from "./plan-status-pill";
import { PlanSummary } from "./plan-summary";

interface PlanReviewPanelProps {
  classTitle: string;
  /** Submitting teacher, or "—" when no submission carried a name yet. */
  teacher: string;
  /** "Bài 3/6" eyebrow; empty when the class has no curriculum. */
  lessonNumber: string;
  lessonTitle: string | undefined;
  plan: LessonPlan | undefined;
  onApprove: (comment: string) => void;
  onRequestRedo: (comment: string) => void;
  onReopen: () => void;
  onRemind: () => void;
  /**
   * Whether the viewer may approve/redo/reopen. The API's write gate is
   * owner-only, so a `teaching.review_queue` grantee gets a read-only panel —
   * rendering the buttons would only manufacture 403s.
   */
  canAct: boolean;
}

const statusSubtitles: Record<string, string> = {
  none: "Giáo án buổi tới · chưa nộp",
  draft: "Giáo án buổi tới · giáo viên đang soạn, chưa nộp",
};

/**
 * Owner's detail panel for one class's upcoming giáo án. The comment draft is
 * local; the parent keys this component by class id so it resets on
 * selection change. Yêu cầu sửa stays disabled until a comment exists — a
 * redo without a reason gives the teacher nothing to act on.
 */
export function PlanReviewPanel({
  classTitle,
  teacher,
  lessonNumber,
  lessonTitle,
  plan,
  onApprove,
  onRequestRedo,
  onReopen,
  onRemind,
  canAct,
}: PlanReviewPanelProps) {
  const [comment, setComment] = useState("");
  const status = plan?.status ?? "none";
  const notSubmitted = status === "none" || status === "draft";
  const hasComment = comment.trim().length > 0;

  return (
    <HvCard as="section" padding="none" className="min-w-[min(340px,100%)] flex-1">
      <div className="bg-sky-300 px-[18px] py-[14px] text-on-brand">
        <h2 className="font-display text-[length:var(--text-md)] font-bold">
          {classTitle} — {teacher}
        </h2>
        <div className="text-[length:var(--text-2xs)] opacity-95">
          {statusSubtitles[status] ?? "Giáo án buổi tới · đã nộp duyệt"}
        </div>
      </div>

      <div className="px-[18px] pt-4 pb-[18px]">
        <div className="flex items-center gap-2">
          {lessonNumber ? (
            <div className="text-[length:var(--text-2xs)] font-extrabold tracking-[0.3px] text-ink-500">
              {lessonNumber}
            </div>
          ) : null}
          <PlanStatusPill status={status} />
        </div>
        {lessonTitle ? (
          <div className="mt-1 font-display text-[length:var(--text-sm)] font-bold text-ink-900">
            {lessonTitle}
          </div>
        ) : null}
        {plan ? <PlanSummary plan={plan} /> : null}
        {plan?.submittedBy ? (
          <div className="mt-2 text-[length:var(--text-2xs)] font-bold text-sky-500">
            Soạn trực tiếp bởi {plan.submittedBy}
          </div>
        ) : null}
        {status === "redo" && plan?.redoNote ? (
          <div className="mt-3 rounded-xl bg-coral-100 px-3 py-[9px] text-[length:var(--text-xs)] text-coral-600">
            <b>Yêu cầu sửa:</b> {plan.redoNote}
          </div>
        ) : null}

        {notSubmitted ? (
          <>
            <div className="mt-3.5 rounded-[var(--radius-sm)] bg-cream-100 px-3.5 py-3 text-[length:var(--text-xs)] text-ink-500">
              Chưa có giáo án để duyệt — giáo viên nộp trong màn Sổ lớp.
            </div>
            <HvButton variant="ghost" size="sm" block onClick={onRemind} className="mt-2.5">
              Nhắc giáo viên nộp qua Zalo
            </HvButton>
          </>
        ) : null}

        {status === "pending" && canAct ? (
          <>
            <label
              htmlFor="owner-review-comment"
              className="mt-3.5 block text-[length:var(--text-2xs)] font-extrabold tracking-[0.3px] text-ink-500"
            >
              NHẬN XÉT CỦA CHỦ TRUNG TÂM
            </label>
            <textarea
              id="owner-review-comment"
              rows={2}
              value={comment}
              onChange={(event) => setComment(event.target.value)}
              placeholder="Góp ý về mục tiêu, thời lượng, độ khó…"
              className="mt-1.5 w-full resize-y rounded-[var(--radius-control)] border-2 border-line-200 px-3 py-2.5 text-[length:var(--text-xs)] outline-none focus:border-mint-400"
            />
            <div className="mt-3 flex gap-2.5">
              <HvButton
                variant="primary"
                size="sm"
                onClick={() => onApprove(comment.trim())}
                className="flex-1"
              >
                Duyệt giáo án
              </HvButton>
              <HvButton
                variant="danger-outline"
                size="sm"
                disabled={!hasComment}
                onClick={() => onRequestRedo(comment.trim())}
                className="flex-1"
              >
                Yêu cầu sửa
              </HvButton>
            </div>
            {!hasComment ? (
              <p className="mt-1.5 text-[length:var(--text-2xs)] text-ink-500">
                Ghi rõ cần sửa gì để giáo viên biết đường sửa.
              </p>
            ) : null}
          </>
        ) : null}

        {(status === "approved" || status === "redo") && canAct ? (
          <HvButton variant="ghost" size="sm" onClick={onReopen} className="mt-3">
            Mở lại để duyệt lại
          </HvButton>
        ) : null}
      </div>
    </HvCard>
  );
}

import { HvButton, HvCard } from "@/components/hv";

import type { LessonPlan } from "../lib/teaching-store";
import { PlanStatusPill } from "./plan-status-pill";

interface NextPlanCardProps {
  nextIndex: number;
  totalLessons: number;
  lessonTitle: string | undefined;
  plan: LessonPlan | undefined;
  onEdit: () => void;
  /** Called with the picked file's name — the UI stores the name only, no upload. */
  onAttachFile: (fileName: string) => void;
  onSubmit: () => void;
  /** Whether the viewer may edit/submit this giáo án — see `SessionExpandRow`'s prop of the same name. */
  canWrite: boolean;
}

/**
 * GIÁO ÁN BUỔI TỚI card: status chip, the owner's redo note when changes were
 * requested, direct editing, file-name attach, and submit-for-review.
 */
export function NextPlanCard({
  nextIndex,
  totalLessons,
  lessonTitle,
  plan,
  onEdit,
  onAttachFile,
  onSubmit,
  canWrite,
}: NextPlanCardProps) {
  const status = plan?.status ?? "none";
  const canSubmit = canWrite && plan !== undefined && (status === "draft" || status === "redo");
  // The status machine has no "save" from pending/approved: content under or
  // after review is locked until the owner responds or reopens it.
  const canEdit = canWrite && status !== "pending" && status !== "approved";

  return (
    <HvCard as="section">
      <div className="flex items-center gap-2">
        <div className="text-[length:var(--text-2xs)] font-extrabold tracking-[0.4px] text-ink-500">
          GIÁO ÁN BUỔI TỚI
        </div>
        <PlanStatusPill status={status} />
      </div>
      <div className="mt-2 text-[length:var(--text-body-sm)] font-extrabold text-ink-900">
        Bài {nextIndex + 1}/{totalLessons}
        {lessonTitle ? ` · ${lessonTitle}` : ""}
      </div>
      {status === "redo" && plan?.redoNote ? (
        <div className="mt-2 rounded-xl bg-coral-100 px-3 py-2 text-[length:var(--text-2xs)] text-coral-600">
          <b>Chủ trung tâm yêu cầu sửa:</b> {plan.redoNote}
        </div>
      ) : null}
      {plan?.fileName ? (
        <div className="mt-2 overflow-hidden rounded-[var(--radius-xs)] bg-cream-100 px-2.5 py-1.5 text-[length:var(--text-2xs)] whitespace-nowrap text-ellipsis text-ink-500">
          📎 {plan.fileName}
        </div>
      ) : null}
      {canEdit ? (
        <>
          <HvButton variant="ghost" size="sm" block onClick={onEdit} className="mt-2.5">
            ✎ Soạn giáo án trực tiếp
          </HvButton>
          <label className="mt-2 block cursor-pointer rounded-[var(--radius-sm)] border-2 border-dashed border-line-300 px-3.5 py-2 text-center text-[length:var(--text-2xs)] font-extrabold text-ink-500 hover:border-sky-300 hover:bg-sky-50">
            hoặc đính kèm file Word/PDF
            <input
              type="file"
              accept=".doc,.docx,.pdf"
              className="hidden"
              onChange={(event) => {
                const file = event.target.files?.[0];
                if (file) {
                  onAttachFile(file.name);
                }
                event.target.value = "";
              }}
            />
          </label>
        </>
      ) : (
        <div className="mt-2.5 rounded-[var(--radius-sm)] bg-cream-100 px-3.5 py-2.5 text-[length:var(--text-2xs)] text-ink-500">
          {!canWrite
            ? "Chỉ giáo viên phụ trách hoặc chủ trung tâm mới soạn được giáo án."
            : status === "pending"
              ? "Đã nộp duyệt — chờ chủ trung tâm phản hồi trước khi sửa."
              : "Đã duyệt — cần sửa thì nhờ chủ trung tâm mở lại để duyệt lại."}
        </div>
      )}
      {canSubmit ? (
        <HvButton variant="primary" size="sm" block onClick={onSubmit} className="mt-2">
          Nộp duyệt giáo án
        </HvButton>
      ) : null}
    </HvCard>
  );
}

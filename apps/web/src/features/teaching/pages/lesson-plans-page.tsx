import { useState } from "react";
import { Navigate } from "react-router";
import { useQueries } from "@tanstack/react-query";

import { HvPageHeader, HvPagination, HvStateBlock, hvToast } from "@/components/hv";
import { useCenterContext } from "@/features/center";
import { currentMonth, useClassesList } from "@/features/roster";
import { listClassSessions, sessionsKeys } from "@/features/sessions";
import { useClampPage, usePageParams } from "@/lib/hooks/use-page-params";

import { getCurriculum, listPlans } from "../api/teaching-api";
import { PlanReviewPanel } from "../components/plan-review-panel";
import { ReviewQueueTable, type ReviewQueueRow } from "../components/review-queue-table";
import { toLessonPlan } from "../hooks/use-class-teaching";
import { teachingKeys } from "../hooks/teaching-keys";
import { usePendingPlanCount } from "../hooks/use-review-queue";
import { usePlanAction } from "../hooks/use-teaching-mutations";
import { nextLessonIndex } from "../lib/classbook-stats";
import { transitionLessonPlanStatus, type LessonPlanAction } from "../lib/teaching-store";

/**
 * Duyệt giáo án — review queue across all active classes, closing the loop
 * the teacher's classbook screen opens. Reading takes the
 * `teaching.review_queue` permission (the owner always holds it); the
 * approve/redo/reopen writes stay owner-only, so a grantee gets a read-only
 * panel. Nav hiding alone is not a guard: accounts without the permission
 * landing here (deep link, stale bookmark) are routed back to the classbook
 * once the permission resolves.
 */
export function LessonPlansPage() {
  const { centerId, isOwner, isResolved, isError, has } = useCenterContext();
  const [selectedClassId, setSelectedClassId] = useState<string | null>(null);

  const month = currentMonth();
  const { page, perPage, setPage, setPerPage } = usePageParams();
  // The class list pages on the server, and the three per-class queries below
  // fan out only for the classes on the current page.
  const classesQuery = useClassesList({ status: "active", page, per_page: perPage });
  const classesPage = classesQuery.data;
  const classes = classesPage?.items ?? [];
  useClampPage(classesPage?.meta, setPage);
  // Center-wide, like the sidebar dot: the server counts pending plans for any
  // lesson, so the header cannot promise they are all for the next one.
  const pendingCount = usePendingPlanCount();

  // Held-session counts drive which lesson is "buổi tới" per class — the
  // same axis the teacher's next-plan card uses, cached under the same keys.
  const sessionQueries = useQueries({
    queries: classes.map((klass) => ({
      queryKey: sessionsKeys.list(klass.id, { from: month.from, to: month.to }),
      queryFn: () => listClassSessions(klass.id, { from: month.from, to: month.to }),
    })),
  });
  // Curricula and plans share the classbook's query keys, so a teacher tab on
  // the same client and this queue read one cache.
  const curriculumQueries = useQueries({
    queries: classes.map((klass) => ({
      queryKey: teachingKeys.curriculum(klass.id),
      queryFn: () => getCurriculum(klass.id),
    })),
  });
  const planQueries = useQueries({
    queries: classes.map((klass) => ({
      queryKey: teachingKeys.plans(klass.id),
      queryFn: () => listPlans(klass.id),
    })),
  });

  const queue = classes.map((klass, index) => {
    const sessions = sessionQueries[index]?.data ?? [];
    const doneCount = sessions.filter((session) => session.status === "held").length;
    const curriculumData = curriculumQueries[index]?.data;
    const curriculum =
      curriculumData && curriculumData.lessons.length > 0 ? curriculumData : undefined;
    const total = curriculum?.lessons.length ?? 0;
    const nextIndex = nextLessonIndex(total, doneCount);
    const wirePlan = (planQueries[index]?.data ?? []).find(
      (plan) => plan.lesson_index === nextIndex,
    );
    const plan = wirePlan ? toLessonPlan(wirePlan) : undefined;
    const lessonTitle = curriculum?.lessons[nextIndex];
    const lessonNumber = curriculum ? `Bài ${nextIndex + 1}/${total}` : "";
    const row: ReviewQueueRow = {
      classId: klass.id,
      className: klass.name,
      teacher: plan?.submittedBy ?? "—",
      lessonLabel: curriculum
        ? `${lessonNumber}${lessonTitle ? ` · ${lessonTitle}` : ""}`
        : "Chưa có chương trình học",
      status: plan?.status ?? "none",
    };
    return { row, nextIndex, plan, lessonTitle, lessonNumber };
  });

  const selected =
    queue.find((entry) => entry.row.classId === selectedClassId) ??
    queue.find((entry) => entry.row.status === "pending") ??
    queue[0];

  const planActionMutation = usePlanAction(selected?.row.classId ?? "");

  /** Runs one review action after the shared transition table allows it; false = no-op. */
  function applyAction(action: LessonPlanAction, comment?: string) {
    if (!centerId || !selected?.plan) {
      return false;
    }
    // The server enforces the same table (409 on an illegal move); this gate
    // just avoids a doomed call from a stale click.
    if (transitionLessonPlanStatus(selected.plan.status, action) === null) {
      return false;
    }
    const wireAction = action === "requestRedo" ? "request-redo" : action;
    if (wireAction === "save" || wireAction === "submit") {
      return false;
    }
    planActionMutation.mutate({ lessonIndex: selected.nextIndex, action: wireAction, comment });
    return true;
  }

  function approve(comment: string) {
    if (selected && applyAction("approve", comment || undefined)) {
      hvToast(
        `Đã duyệt giáo án ${selected.row.className} — giáo viên thấy trạng thái trong sổ lớp`,
      );
    }
  }

  function requestRedo(comment: string) {
    if (!comment || !selected) {
      return;
    }
    if (applyAction("requestRedo", comment)) {
      hvToast(`Đã yêu cầu sửa giáo án ${selected.row.className} — ghi chú hiển thị trong sổ lớp`);
    }
  }

  function reopen() {
    applyAction("reopen");
  }

  function remind() {
    if (!selected) {
      return;
    }
    // UI-only: no Zalo integration exists — the copy must not claim delivery.
    hvToast(`Đã tạo lời nhắc nộp giáo án ${selected.row.className} — chưa gửi Zalo tự động`);
  }

  if (!isResolved && !isError) {
    return null;
  }
  // Unresolvable permissions (query failed) degrade like no permission — a
  // redirect, never a permanently blank page.
  if (!has("teaching.review_queue")) {
    return <Navigate to="/classbook" replace />;
  }

  return (
    <div className="flex flex-col gap-[18px]">
      <HvPageHeader
        title="Duyệt giáo án"
        description={
          pendingCount > 0
            ? `Còn ${pendingCount} giáo án chờ duyệt — duyệt xong giáo viên mới lên lớp.`
            : "Không có giáo án nào chờ duyệt."
        }
      />

      {classesQuery.isPending ? (
        <HvStateBlock state="loading" title="Đang tải danh sách lớp…" />
      ) : classesQuery.isError ? (
        <HvStateBlock
          state="error"
          title="Không tải được danh sách lớp"
          description="Kiểm tra kết nối rồi thử lại."
          onRetry={() => void classesQuery.refetch()}
        />
      ) : queue.length === 0 ? (
        <HvStateBlock state="empty" title="Chưa có lớp nào đang hoạt động." />
      ) : (
        <div className="flex flex-wrap items-start gap-4">
          <div className="flex flex-[1.4] flex-col">
            <ReviewQueueTable
              rows={queue.map((entry) => entry.row)}
              selectedClassId={selected?.row.classId}
              onSelect={setSelectedClassId}
            />
            {classesPage ? (
              <HvPagination
                meta={classesPage.meta}
                label="lớp"
                onPageChange={setPage}
                onPerPageChange={setPerPage}
                className="px-0"
              />
            ) : null}
          </div>
          {selected ? (
            <PlanReviewPanel
              // Selection change must reset the comment draft.
              key={selected.row.classId}
              classTitle={selected.row.className}
              teacher={selected.row.teacher}
              lessonNumber={selected.lessonNumber}
              lessonTitle={selected.lessonTitle}
              plan={selected.plan}
              onApprove={approve}
              onRequestRedo={requestRedo}
              onReopen={reopen}
              onRemind={remind}
              canAct={isOwner}
            />
          ) : null}
        </div>
      )}
    </div>
  );
}

import { Link } from "react-router";

import { HvBadge, HvButton, HvCard, HvIcon, hvTableClasses, HvTableScroll } from "@/components/hv";
import { cn } from "@/lib/utils";

import { formatDuration, lessonModeLabel } from "../lib/library-labels";
import type { TemplateLesson } from "../schemas/library-schemas";

const headCell = hvTableClasses.headCell({ sticky: true });
const bodyCell = hvTableClasses.cell();

interface LessonsTableProps {
  lessons: TemplateLesson[];
  templateId: string;
  /** Present only when the version is a draft the viewer may author. */
  editing?: {
    pending: boolean;
    onMove: (lesson: TemplateLesson, direction: -1 | 1) => void;
    onDelete: (lesson: TemplateLesson) => void;
    onDuplicate: (lesson: TemplateLesson) => void;
  };
}

/** Ordered lessons of one version. Callers pass `lessons` already sorted by position. */
export function LessonsTable({ lessons, templateId, editing }: LessonsTableProps) {
  return (
    <HvCard variant="flat" padding="none">
      <HvTableScroll aria-label="Bảng danh sách buổi học">
        <table className="w-full min-w-[760px] border-collapse text-left text-[length:var(--text-body-sm)]">
          <thead>
            <tr>
              <th className={cn(headCell, "w-[64px]")}>STT</th>
              <th className={headCell}>Buổi học</th>
              <th className={headCell}>Hình thức</th>
              <th className={headCell}>Phút</th>
              <th className={headCell}>Bài tập</th>
              <th className={headCell}>Nội dung</th>
              {editing ? (
                <th className={headCell}>
                  <span className="sr-only">Thao tác</span>
                </th>
              ) : null}
            </tr>
          </thead>
          <tbody>
            {lessons.map((lesson, index) => (
              <tr key={lesson.id} className="transition-colors hover:bg-cream-100">
                <td className={cn(bodyCell, "font-mono text-[length:var(--text-xs)] text-ink-500")}>
                  {lesson.position}
                </td>
                <td className={cn(bodyCell, "font-extrabold text-ink-900")}>
                  <Link
                    to={`/library/templates/${templateId}/lessons/${lesson.id}`}
                    className="hover:text-mint-600"
                  >
                    {lesson.title}
                  </Link>
                  {lesson.unit ? (
                    <div className="text-[length:var(--text-2xs)] font-normal text-ink-500">
                      {lesson.unit}
                    </div>
                  ) : null}
                </td>
                <td className={bodyCell}>
                  <HvBadge variant="neutral" size="sm">
                    {lessonModeLabel[lesson.mode]}
                  </HvBadge>
                </td>
                <td className={cn(bodyCell, "text-ink-700")}>
                  {formatDuration(lesson.duration_min)}
                </td>
                <td className={cn(bodyCell, "text-ink-700")}>{lesson.exercise_count}</td>
                <td className={cn(bodyCell, "text-ink-700")}>{lesson.material_count}</td>
                {editing ? (
                  <td className={cn(bodyCell, "whitespace-nowrap text-right")}>
                    <div className="inline-flex items-center gap-1">
                      <HvButton
                        type="button"
                        size="sm"
                        variant="ghost"
                        aria-label="Chuyển lên"
                        disabled={editing.pending || index === 0}
                        onClick={() => editing.onMove(lesson, -1)}
                      >
                        <HvIcon name="arrow-up" size={16} />
                      </HvButton>
                      <HvButton
                        type="button"
                        size="sm"
                        variant="ghost"
                        aria-label="Chuyển xuống"
                        disabled={editing.pending || index === lessons.length - 1}
                        onClick={() => editing.onMove(lesson, 1)}
                      >
                        <HvIcon name="arrow-down" size={16} />
                      </HvButton>
                      <HvButton
                        type="button"
                        size="sm"
                        variant="ghost"
                        disabled={editing.pending}
                        onClick={() => editing.onDuplicate(lesson)}
                      >
                        Nhân bản
                      </HvButton>
                      <HvButton
                        type="button"
                        size="sm"
                        variant="ghost"
                        disabled={editing.pending}
                        onClick={() => editing.onDelete(lesson)}
                      >
                        Xoá
                      </HvButton>
                    </div>
                  </td>
                ) : null}
              </tr>
            ))}
          </tbody>
        </table>
      </HvTableScroll>
    </HvCard>
  );
}

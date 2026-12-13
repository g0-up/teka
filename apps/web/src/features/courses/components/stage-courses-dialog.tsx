import { XIcon } from "lucide-react";

import { HvButton, HvModal, hvToast } from "@/components/hv";
import { apiErrorMessage } from "@/lib/api/errors";

import { useCoursePickerOptions } from "../hooks/use-course-picker-options";
import { useSetStageCourses } from "../hooks/use-paths";
import type { Stage } from "../schemas/paths-schemas";
import { CoursePickerList } from "./course-picker-list";

interface StageCoursesDialogProps {
  pathId: string;
  stage: Stage;
  open: boolean;
  onOpenChange: (open: boolean) => void;
}

/**
 * "Khóa" on a stage row: add an active catalog course to the stage or drop
 * one it holds. Each change saves at once — the stage's course set is
 * replaced wholesale by the API, so there is no draft to lose.
 */
export function StageCoursesDialog({ pathId, stage, open, onOpenChange }: StageCoursesDialogProps) {
  const setCourses = useSetStageCourses(pathId);
  // A stage keeps an archived course it already holds until an editor drops it,
  // but only active courses can be added. The picker's first page doubles as
  // the check that the catalog loads at all.
  const catalog = useCoursePickerOptions("", open);
  function save(courseIds: string[]) {
    setCourses.mutate(
      { stageId: stage.id, courseIds },
      {
        onError: (error) =>
          hvToast(apiErrorMessage(error, "Không lưu được khóa học của chặng."), {
            variant: "danger",
          }),
      },
    );
  }

  return (
    <HvModal
      open={open}
      onOpenChange={onOpenChange}
      title={`Khóa học của chặng ${stage.name}`}
      description="Khóa học đang hoạt động có thể gắn vào chặng. Một khóa có thể nằm trong nhiều lộ trình."
      footer={
        <HvButton type="button" variant="ghost" onClick={() => onOpenChange(false)}>
          Đóng
        </HvButton>
      }
    >
      <div className="flex flex-col gap-3">
        {stage.courses.length === 0 ? (
          <p className="text-[length:var(--text-body-sm)] text-ink-500">Chưa gắn khóa học nào.</p>
        ) : (
          <ul className="flex flex-wrap gap-2">
            {stage.courses.map((course) => (
              <li
                key={course.id}
                className="inline-flex items-center gap-1.5 rounded-full bg-cream-100 py-1 pr-1 pl-3 text-[length:var(--text-xs)] font-bold text-ink-700"
              >
                {course.code} · {course.name}
                <button
                  type="button"
                  aria-label={`Gỡ ${course.name}`}
                  disabled={setCourses.isPending}
                  onClick={() =>
                    save(stage.courses.map((c) => c.id).filter((id) => id !== course.id))
                  }
                  className="flex size-6 items-center justify-center rounded-full text-ink-500 hover:bg-cream-200 hover:text-coral-600 disabled:opacity-50"
                >
                  <XIcon aria-hidden="true" className="size-3.5" />
                </button>
              </li>
            ))}
          </ul>
        )}
        {catalog.isError ? (
          <p role="alert" className="text-[length:var(--text-xs)] text-coral-600">
            Không tải được danh sách khóa học. Bạn vẫn có thể gỡ khóa đã gắn.
          </p>
        ) : null}
        <CoursePickerList
          stage={stage}
          onChange={save}
          disabled={catalog.isError || setCourses.isPending}
          stageNoun="chặng"
          className="w-full"
        />
      </div>
    </HvModal>
  );
}

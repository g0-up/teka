import { HvSelect } from "@/components/hv";

import type { Course } from "../schemas/courses-schemas";
import type { Stage } from "../schemas/paths-schemas";

/** The API caps a stage's recommendations; the picker closes at the cap. */
const MAX_STAGE_COURSES = 20;

interface CoursePickerListProps {
  stage: Stage;
  /** Active catalog courses; the ones the stage already holds are left out. */
  courses: readonly Course[];
  /** Receives the stage's whole course list with the picked course appended. */
  onChange: (courseIds: string[]) => void;
  disabled: boolean;
  /** What the page calls a stage in the cap notice ("chặng", "giai đoạn"). */
  stageNoun: string;
  className?: string;
}

/**
 * "Thêm khóa học…" picker for one stage, plus the notice shown once the stage
 * reaches the API's cap. Renders siblings so the caller keeps its own layout.
 */
export function CoursePickerList({
  stage,
  courses,
  onChange,
  disabled,
  stageNoun,
  className,
}: CoursePickerListProps) {
  const heldIds = stage.courses.map((course) => course.id);
  const held = new Set(heldIds);
  const options = courses
    .filter((course) => !held.has(course.id))
    .map((course) => ({ value: course.id, label: course.name, meta: course.code }));
  const full = stage.courses.length >= MAX_STAGE_COURSES;

  return (
    <>
      <HvSelect
        options={options}
        value=""
        onValueChange={(courseId) => onChange([...heldIds, courseId])}
        sheetTitle="Chọn khóa học"
        placeholder="Thêm khóa học…"
        searchNoun="khóa học"
        searchThreshold={5}
        aria-label={`Thêm khóa học vào ${stage.name}`}
        disabled={full || disabled}
        className={className}
      />
      {full ? (
        <span className="text-[length:var(--text-xs)] text-ink-500">
          Mỗi {stageNoun} tối đa {MAX_STAGE_COURSES} khóa học.
        </span>
      ) : null}
    </>
  );
}

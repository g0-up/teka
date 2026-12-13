import { useState } from "react";

import { HvSelect } from "@/components/hv";
import { useSearch } from "@/lib/hooks/use-search";

import { useCoursePickerOptions } from "../hooks/use-course-picker-options";
import type { Stage } from "../schemas/paths-schemas";

/** The API caps a stage's recommendations; the picker closes at the cap. */
const MAX_STAGE_COURSES = 20;

interface CoursePickerListProps {
  stage: Stage;
  /** Receives the stage's whole course list with the picked course appended. */
  onChange: (courseIds: string[]) => void;
  disabled: boolean;
  /** What the page calls a stage in the cap notice ("chặng", "giai đoạn"). */
  stageNoun: string;
  className?: string;
}

/**
 * "Thêm khóa học…" picker for one stage, plus the notice shown once the stage
 * reaches the API's cap. It searches the active catalog on the server while
 * open; a course the stage already holds stays listed as "Đã thêm" but cannot
 * be picked, so the count matches the search. Renders siblings so the caller
 * keeps its own layout.
 */
export function CoursePickerList({
  stage,
  onChange,
  disabled,
  stageNoun,
  className,
}: CoursePickerListProps) {
  const [open, setOpen] = useState(false);
  const search = useSearch();
  const catalog = useCoursePickerOptions(search.q, open);
  const heldIds = stage.courses.map((course) => course.id);
  const held = new Set(heldIds);
  const options = (catalog.data?.items ?? []).map((course) => {
    const added = held.has(course.id);
    return {
      value: course.id,
      label: course.name,
      meta: added ? "Đã thêm" : course.code,
      disabled: added,
    };
  });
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
        aria-label={`Thêm khóa học vào ${stage.name}`}
        disabled={full || disabled}
        className={className}
        onSearchChange={search.setQuery}
        onOpenChange={setOpen}
        loading={catalog.isFetching || search.pending}
        total={catalog.data?.meta.total}
      />
      {full ? (
        <span className="text-[length:var(--text-xs)] text-ink-500">
          Mỗi {stageNoun} tối đa {MAX_STAGE_COURSES} khóa học.
        </span>
      ) : null}
    </>
  );
}

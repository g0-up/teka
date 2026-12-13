import { useState } from "react";

import { HvSelect, type HvSelectOption } from "@/components/hv";
import { useSearch } from "@/lib/hooks/use-search";

import { useCourseOptions } from "../hooks/use-classes";
import type { CourseOption } from "../schemas/roster-schemas";

function toOption(course: CourseOption): HvSelectOption {
  return { value: course.id, label: course.name, meta: course.code };
}

interface CourseOptionSelectProps {
  id: string;
  value: string;
  /** Receives the picked value and its course row; `null` for a lead option. */
  onPick: (value: string, course: CourseOption | null) => void;
  /** Fixed rows above the courses ("Không gắn khóa học"), offered while the search is empty. */
  leadOptions?: HvSelectOption[];
  /** Names the trigger for a stored course that is not in the current results. */
  selectedOption?: HvSelectOption;
  placeholder: string;
  "aria-invalid"?: boolean;
}

/**
 * "Khóa học" for the class dialog and wizard: searches the center's active
 * courses on the server and only while open, showing the first page of
 * matches. A course picked from a search keeps its label after the results
 * move on; a stored course outside them comes in through `selectedOption`.
 */
export function CourseOptionSelect({
  id,
  value,
  onPick,
  leadOptions = [],
  selectedOption,
  placeholder,
  "aria-invalid": ariaInvalid,
}: CourseOptionSelectProps) {
  const [open, setOpen] = useState(false);
  const [picked, setPicked] = useState<HvSelectOption>();
  const search = useSearch();
  const courses = useCourseOptions(search.q, open);
  const rows = courses.data?.items ?? [];
  const lead = search.q ? [] : leadOptions;

  function pick(next: string) {
    const course = rows.find((row) => row.id === next) ?? null;
    if (course) setPicked(toOption(course));
    onPick(next, course);
  }

  return (
    <HvSelect
      id={id}
      aria-label="Khóa học"
      value={value}
      onValueChange={pick}
      options={[...lead, ...rows.map(toOption)]}
      sheetTitle="Chọn khóa học"
      placeholder={placeholder}
      searchNoun="khóa học"
      aria-invalid={ariaInvalid}
      onSearchChange={search.setQuery}
      onOpenChange={setOpen}
      loading={courses.isFetching || search.pending}
      total={courses.data ? courses.data.meta.total + lead.length : undefined}
      selectedOption={picked?.value === value ? picked : selectedOption}
    />
  );
}

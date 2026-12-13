import { useCoursesList } from "./use-courses";

/** Rows per course-picker page; typing narrows the rest on the server. */
export const COURSE_PICKER_PER_PAGE = 20;

/**
 * The active catalog courses a stage picker offers: the first page of
 * matches for `q`, by name. A screen that only needs to know whether the
 * catalog loads calls it with `q = ""`, sharing the picker's first query.
 */
export function useCoursePickerOptions(q: string, enabled: boolean) {
  return useCoursesList(
    { status: "active", q: q || undefined, per_page: COURSE_PICKER_PER_PAGE, sort: "name" },
    enabled,
  );
}

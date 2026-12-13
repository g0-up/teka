import { useSearchParams } from "react-router";
import { z } from "zod";

import { withFirstPage } from "@/lib/hooks/use-page-params";

import type { ListClassesParams } from "../api/classes-api";
import {
  classShiftValues,
  classWeekdayValues,
  type ClassListUrlValues,
} from "./use-class-list-url-state";

export type ClassPickerFilterValues = Pick<ClassListUrlValues, "q" | "weekday" | "shift">;

/**
 * The search box writes `class_q`, not `q`: the students page already owns
 * `q` for its student search, and both live in the same URL.
 */
const URL_KEYS: Record<keyof ClassPickerFilterValues, string> = {
  q: "class_q",
  weekday: "weekday",
  shift: "shift",
};

// Same enums as the /classes filters: a malformed value degrades to "no filter".
const classPickerFiltersSchema = z.object({
  q: z.string().catch("").default(""),
  weekday: z.enum(classWeekdayValues).catch("").default(""),
  shift: z.enum(classShiftValues).catch("").default(""),
});

export interface ClassPickerFilters extends ClassPickerFilterValues {
  /** At least one filter narrows the list. */
  active: boolean;
  /** Only the filters in use, so an unfiltered list shares its query key with the plain one. */
  params: Partial<ListClassesParams>;
  /** Writes only this hook's keys; every other URL key (`tab`, `class_id`, `q`) is kept. */
  set: (partial: Partial<ClassPickerFilterValues>) => void;
}

export interface ClassPickerFiltersOptions {
  /**
   * Also drop `page` in the same URL write, for a screen whose paged table
   * sits under the picker: a filter change reads as a new search there.
   */
  resetPage?: boolean;
}

/**
 * URL-backed filters for the class picker (/sessions, the by-class tab of
 * /students). They narrow which classes the picker offers, never which class
 * is selected.
 */
export function useClassPickerFilters(options: ClassPickerFiltersOptions = {}): ClassPickerFilters {
  const { resetPage = false } = options;
  const [searchParams, setSearchParams] = useSearchParams();

  const values = classPickerFiltersSchema.parse({
    q: searchParams.get(URL_KEYS.q) ?? undefined,
    weekday: searchParams.get(URL_KEYS.weekday) ?? undefined,
    shift: searchParams.get(URL_KEYS.shift) ?? undefined,
  });

  const params: Partial<ListClassesParams> = {};
  if (values.q !== "") {
    params.q = values.q;
  }
  if (values.weekday !== "") {
    params.weekday = Number(values.weekday);
  }
  if (values.shift !== "") {
    params.shift = values.shift;
  }

  // Rebuilt every render on purpose: ClassFilterBar re-arms its debounce
  // timer when `onChange` changes, so a pending write always goes through the
  // setter of the latest URL.
  const set = (partial: Partial<ClassPickerFilterValues>): void => {
    setSearchParams(
      (prev) => {
        const next = new URLSearchParams(prev);
        if (resetPage) {
          withFirstPage(next);
        }
        (Object.keys(partial) as (keyof ClassPickerFilterValues)[]).forEach((key) => {
          const value = partial[key];
          if (value === undefined) {
            return;
          }
          if (value === "") {
            next.delete(URL_KEYS[key]);
          } else {
            next.set(URL_KEYS[key], value);
          }
        });
        return next;
      },
      { replace: true },
    );
  };

  return { ...values, active: Object.keys(params).length > 0, params, set };
}

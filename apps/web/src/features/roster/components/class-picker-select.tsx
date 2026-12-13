import { useId } from "react";

import { HvSelect } from "@/components/hv";
import { DEFAULT_PAGE_SIZE } from "@/lib/hooks/use-page-params";
import { useSearch } from "@/lib/hooks/use-search";

import type { ListClassesParams } from "../api/classes-api";
import { useClass, useClassesList } from "../hooks/use-classes";

interface ClassPickerSelectProps {
  /**
   * The list filters (status, weekday, shift, a filter bar's `q`). The
   * picker asks for their first page and narrows it with its own search box.
   */
  params: Omit<ListClassesParams, "page" | "per_page">;
  selectedId: string | null | undefined;
  /** Also called when the current class is picked again; callers must be idempotent. */
  onSelect: (classId: string) => void;
  /** Shown in place of the select when the filters match no class. */
  emptyLabel?: string;
}

/**
 * Single-class picker over a class list of any length. It shows the first
 * page of `params` and searches the server as the user types, so a class past
 * the first page is one search away. The trigger is named "Lớp {class}"
 * through a screen-reader label; a selected class outside the current results
 * (filtered out, or past the first page) keeps its name, read from its detail.
 */
export function ClassPickerSelect({
  params,
  selectedId,
  onSelect,
  emptyLabel,
}: ClassPickerSelectProps) {
  const labelId = useId();
  const search = useSearch();
  // The picker's own search replaces a filter bar's text; the other filters
  // still apply.
  const list = useClassesList({
    ...params,
    q: search.q || params.q,
    per_page: DEFAULT_PAGE_SIZE,
  });
  const items = list.data?.items ?? [];
  const selectedInList = Boolean(selectedId && items.some((klass) => klass.id === selectedId));
  const selectedDetail = useClass(selectedId && !selectedInList ? selectedId : undefined);

  if (!list.data) {
    return null;
  }
  if (search.q === "" && search.query.trim() === "" && list.data.meta.total === 0) {
    return emptyLabel ? (
      <p className="text-[length:var(--text-xs)] font-bold text-ink-500">{emptyLabel}</p>
    ) : null;
  }

  const options = items.map((klass) => ({ value: klass.id, label: klass.name }));
  const detail = selectedDetail.data;
  const selectedOption =
    detail && detail.id === selectedId ? { value: detail.id, label: detail.name } : undefined;

  return (
    <>
      <span id={labelId} className="sr-only">
        Lớp
      </span>
      <HvSelect
        options={options}
        value={selectedId ?? ""}
        selectedOption={selectedOption}
        onValueChange={onSelect}
        onSearchChange={search.setQuery}
        loading={list.isFetching || search.pending}
        total={list.data.meta.total}
        sheetTitle="Chọn lớp"
        searchNoun="lớp"
        placeholder="Chọn lớp"
        labelId={labelId}
        className="w-full sm:w-auto sm:min-w-[260px] sm:max-w-full sm:self-start"
      />
    </>
  );
}

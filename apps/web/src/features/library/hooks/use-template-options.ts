import { useState } from "react";

import type { HvSelectOption } from "@/components/hv";
import { useSearch } from "@/lib/hooks/use-search";

import type { ProgramTemplate } from "../schemas/library-schemas";
import { useTemplatesList } from "./use-library";

/** Rows per template-picker page; typing narrows the rest on the server. */
export const TEMPLATE_OPTIONS_PER_PAGE = 20;

/** A template as a "Chương trình mẫu" option: its name, with the code as meta. */
export function toTemplateOption(template: ProgramTemplate): HvSelectOption {
  return { value: template.id, label: template.name, meta: template.code };
}

export interface TemplateOptions {
  /** The first page of templates matching the search, by name. */
  templates: ProgramTemplate[];
  /** A search narrows the results, so fixed lead rows ("— Chưa gắn —") step aside. */
  searching: boolean;
  /** `meta.total` of the search; undefined until the first page arrives. */
  total: number | undefined;
  /** Spread onto the `HvSelect` to switch it to server search. */
  selectProps: {
    onSearchChange: (query: string) => void;
    onOpenChange: (open: boolean) => void;
    loading: boolean;
  };
}

/**
 * Server-searched options for a "Chương trình mẫu" `HvSelect`: fetches only
 * while the select is open (and `enabled`), the first page of matches for
 * the typed text. The caller keeps the label of a picked or stored template
 * itself and passes it as `selectedOption`, since it may leave the results.
 */
export function useTemplateOptions(enabled = true): TemplateOptions {
  const [open, setOpen] = useState(false);
  const search = useSearch();
  const list = useTemplatesList(
    { q: search.q || undefined, per_page: TEMPLATE_OPTIONS_PER_PAGE, sort: "name" },
    enabled && open,
  );
  return {
    templates: list.data?.items ?? [],
    searching: search.q !== "",
    total: list.data?.meta.total,
    selectProps: {
      onSearchChange: search.setQuery,
      onOpenChange: setOpen,
      loading: list.isFetching || search.pending,
    },
  };
}

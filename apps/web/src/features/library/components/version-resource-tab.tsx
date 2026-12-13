import { SearchIcon } from "lucide-react";
import type { ReactNode } from "react";

import { HvCard, HvStateBlock, hvTableClasses, HvTableScroll } from "@/components/hv";
import { Input } from "@/components/ui/input";
import { cn } from "@/lib/utils";

import { useVersionDetail } from "../hooks/use-library";
import { useSearch } from "@/lib/hooks/use-search";
import type { TemplateLessonDetail, TemplateVersion } from "../schemas/library-schemas";

const headCell = hvTableClasses.headCell({ sticky: true });
const bodyCell = hvTableClasses.cell();

interface VersionResourceTabProps<T extends { id: string; title: string }> {
  version: TemplateVersion;
  /** Lower-case item noun used in labels and states, e.g. "bài tập". */
  noun: string;
  searchPlaceholder: string;
  /** The items one lesson links. */
  itemsOf: (lesson: TemplateLessonDetail) => T[];
  /** Texts the search box matches against, case-insensitively. */
  searchFields: (item: T) => string[];
  /** Headers of the item's own columns, between STT and Dùng trong. */
  columns: readonly string[];
  renderCells: (item: T) => ReactNode;
}

/**
 * Read-only roll-up of every item of one kind used by the version's lessons,
 * deduped by id and sorted by title, with the lessons that use each one.
 */
export function VersionResourceTab<T extends { id: string; title: string }>({
  version,
  noun,
  searchPlaceholder,
  itemsOf,
  searchFields,
  columns,
  renderCells,
}: VersionResourceTabProps<T>) {
  const detail = useVersionDetail(version.id);
  const { query, setQuery, q } = useSearch();

  if (detail.isPending) return <HvStateBlock state="loading" title={`Đang tải ${noun}`} />;
  if (detail.isError) {
    return (
      <HvStateBlock
        state="error"
        title={`Không tải được ${noun}`}
        onRetry={() => void detail.refetch()}
      />
    );
  }

  const byId = new Map<string, { item: T; lessonTitles: string[] }>();
  for (const lesson of detail.data.lessons) {
    for (const item of itemsOf(lesson)) {
      const row = byId.get(item.id) ?? { item, lessonTitles: [] };
      row.lessonTitles.push(lesson.title);
      byId.set(item.id, row);
    }
  }
  const rows = [...byId.values()].sort((a, b) => a.item.title.localeCompare(b.item.title));
  const needle = q.toLowerCase();
  const filtered =
    needle === ""
      ? rows
      : rows.filter((row) =>
          searchFields(row.item).some((field) => field.toLowerCase().includes(needle)),
        );

  return (
    <div className="flex flex-col gap-3">
      <div className="relative w-[260px]">
        <SearchIcon
          aria-hidden="true"
          className="pointer-events-none absolute top-1/2 left-3 size-4 -translate-y-1/2 text-ink-500"
        />
        <Input
          type="search"
          aria-label={searchPlaceholder}
          placeholder={searchPlaceholder}
          value={query}
          onChange={(event) => setQuery(event.target.value)}
          className="pl-9"
        />
      </div>
      {filtered.length === 0 ? (
        <HvStateBlock state="empty" title={`Không có ${noun} nào khớp.`} />
      ) : (
        <HvCard variant="flat" padding="none">
          <HvTableScroll aria-label={`Bảng ${noun} của phiên bản`}>
            <table className="w-full min-w-[720px] border-collapse text-left text-[length:var(--text-body-sm)]">
              <thead>
                <tr>
                  <th className={cn(headCell, "w-[64px]")}>STT</th>
                  {columns.map((column) => (
                    <th key={column} className={headCell}>
                      {column}
                    </th>
                  ))}
                  <th className={headCell}>Dùng trong</th>
                </tr>
              </thead>
              <tbody>
                {filtered.map((row, index) => (
                  <tr key={row.item.id} className="border-t border-line-100">
                    <td
                      className={cn(
                        bodyCell,
                        "font-mono text-[length:var(--text-xs)] text-ink-500",
                      )}
                    >
                      {index + 1}
                    </td>
                    {renderCells(row.item)}
                    <td
                      className={cn(bodyCell, "text-ink-700")}
                      title={row.lessonTitles.join(", ")}
                    >
                      {row.lessonTitles.length} buổi
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </HvTableScroll>
        </HvCard>
      )}
    </div>
  );
}

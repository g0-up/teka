import { PlusIcon, SearchIcon } from "lucide-react";
import type { ReactNode } from "react";

import {
  HvButton,
  HvCard,
  HvPagination,
  HvSegmented,
  HvStateBlock,
  hvTableClasses,
  HvTableScroll,
} from "@/components/hv";
import type { HvSegmentedOption } from "@/components/hv";
import { Input } from "@/components/ui/input";
import type { Paginated } from "@/lib/api/envelope";
import { useClampPage } from "@/lib/hooks/use-page-params";
import { cn } from "@/lib/utils";

import type { BankFilters, BankStatusFilter } from "../hooks/use-bank-filters";

const headCell = hvTableClasses.headCell({ sticky: true });
const bodyCell = hvTableClasses.cell();

const statusFilterOptions: HvSegmentedOption<BankStatusFilter>[] = [
  { value: "all", label: "Tất cả" },
  { value: "active", label: "Hoạt động" },
  { value: "inactive", label: "Ngừng" },
];

interface ResourceBankCopy {
  /** Lower-case item noun used in labels and states, e.g. "bài tập". */
  noun: string;
  searchPlaceholder: string;
  addLabel: string;
  /** Empty-state hint shown to editors before the first item exists. */
  emptyCreateHint: string;
  tableLabel: string;
}

interface ResourceBankProps<T> {
  copy: ResourceBankCopy;
  columns: readonly string[];
  filters: BankFilters;
  list: {
    isPending: boolean;
    isError: boolean;
    data?: Paginated<T>;
    refetch: () => Promise<unknown>;
  };
  canEdit: boolean;
  onAdd: () => void;
  /** One `<tr>` per item; editors' rows end with a `BankRowActions` cell. */
  children: (rows: T[]) => ReactNode;
  footnote?: ReactNode;
}

/**
 * Frame of a center content bank: search, status filter, the add button, the
 * loading/error/empty states, the table shell and its pager. Columns, row
 * cells, dialogs and every mutation stay with the bank that owns them.
 */
export function ResourceBank<T>({
  copy,
  columns,
  filters,
  list,
  canEdit,
  onAdd,
  children,
  footnote,
}: ResourceBankProps<T>) {
  const { search, pageParams } = filters;
  const rows = list.data?.items ?? [];
  const meta = list.data?.meta;
  useClampPage(meta, pageParams.setPage);
  const table = (
    <HvCard variant="flat" padding="none">
      <HvTableScroll aria-label={copy.tableLabel}>
        <table className="w-full min-w-[860px] border-collapse text-left text-[length:var(--text-body-sm)]">
          <thead>
            <tr>
              {columns.map((column) => (
                <th key={column} className={headCell}>
                  {column}
                </th>
              ))}
              {canEdit ? (
                <th className={headCell}>
                  <span className="sr-only">Thao tác</span>
                </th>
              ) : null}
            </tr>
          </thead>
          <tbody>{children(rows)}</tbody>
        </table>
      </HvTableScroll>
    </HvCard>
  );

  return (
    <div className="flex flex-col gap-3">
      <div className="flex flex-col gap-2 sm:flex-row sm:items-center">
        <div className="relative flex-1">
          <SearchIcon
            aria-hidden="true"
            className="pointer-events-none absolute top-1/2 left-3 size-4 -translate-y-1/2 text-ink-500"
          />
          <Input
            type="search"
            aria-label={`Tìm ${copy.noun}`}
            placeholder={copy.searchPlaceholder}
            value={search.query}
            onChange={(event) => search.setQuery(event.target.value)}
            className="pl-9"
          />
        </div>
        <HvSegmented
          aria-label={`Lọc trạng thái ${copy.noun}`}
          options={statusFilterOptions}
          value={filters.statusFilter}
          onValueChange={filters.setStatusFilter}
        />
        {canEdit ? (
          <HvButton size="sm" onClick={onAdd}>
            <PlusIcon aria-hidden="true" className="size-4" />
            {copy.addLabel}
          </HvButton>
        ) : null}
      </div>

      {list.isPending ? (
        <HvStateBlock state="loading" title={`Đang tải ${copy.noun}`} />
      ) : list.isError ? (
        <HvStateBlock
          state="error"
          title={`Không tải được ${copy.noun}`}
          onRetry={() => void list.refetch()}
        />
      ) : rows.length === 0 ? (
        <HvStateBlock
          state="empty"
          title={search.q ? `Không có ${copy.noun} nào khớp từ khoá.` : `Chưa có ${copy.noun} nào.`}
          description={
            search.q
              ? "Đổi từ khoá hoặc xoá ô tìm."
              : canEdit
                ? copy.emptyCreateHint
                : `Người có quyền soạn sẽ thêm ${copy.noun} tại đây.`
          }
        />
      ) : (
        <>
          {table}
          {meta ? (
            <HvPagination
              meta={meta}
              label={copy.noun}
              onPageChange={pageParams.setPage}
              onPerPageChange={pageParams.setPerPage}
              className="px-0"
            />
          ) : null}
          {footnote}
        </>
      )}
    </div>
  );
}

interface BankRowActionsProps {
  item: { title: string; active: boolean; lesson_count: number };
  /** Tooltip on the disabled delete button while a template lesson links the item. */
  inUseHint: string;
  statusPending: boolean;
  onEdit: () => void;
  onToggleStatus: () => void;
  onDelete: () => void;
}

/** Trailing Sửa / Ngừng–Kích hoạt / Xoá cell of an editable bank row. */
export function BankRowActions({
  item,
  inUseHint,
  statusPending,
  onEdit,
  onToggleStatus,
  onDelete,
}: BankRowActionsProps) {
  const inUse = item.lesson_count > 0;
  return (
    <td className={cn(bodyCell, "whitespace-nowrap text-right")}>
      <div className="inline-flex items-center gap-1">
        <HvButton
          type="button"
          size="sm"
          variant="ghost"
          aria-label={`Sửa ${item.title}`}
          onClick={onEdit}
        >
          Sửa
        </HvButton>
        <HvButton
          type="button"
          size="sm"
          variant="ghost"
          aria-label={`${item.active ? "Ngừng" : "Kích hoạt"} ${item.title}`}
          disabled={statusPending}
          onClick={onToggleStatus}
        >
          {item.active ? "Ngừng" : "Kích hoạt"}
        </HvButton>
        <HvButton
          type="button"
          size="sm"
          variant="ghost"
          aria-label={`Xoá ${item.title}`}
          disabled={inUse}
          title={inUse ? inUseHint : undefined}
          onClick={onDelete}
        >
          Xoá
        </HvButton>
      </div>
    </td>
  );
}

import { SearchIcon } from "lucide-react";
import { type ReactNode, useId, useState } from "react";

import { HvBadge, HvButton, HvModal, HvPagination, HvStateBlock } from "@/components/hv";
import { Input } from "@/components/ui/input";
import type { Meta } from "@/lib/api/envelope";
import { useClampPage, type PageSize } from "@/lib/hooks/use-page-params";
import type { SearchState } from "@/lib/hooks/use-search";
import { cn } from "@/lib/utils";

export interface BankPickerModalProps<T extends { id: string }> {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  title: string;
  /** Vietnamese noun for the picked kind ("nội dung", "bài tập"), used in status and confirm copy. */
  noun: string;
  searchLabel: string;
  search: SearchState;
  /** The page on screen; rows already on the lesson are included and shown disabled. */
  items: T[] | undefined;
  /** `meta` of that page, for the pager. */
  meta: Meta | undefined;
  onPageChange: (page: number) => void;
  onPerPageChange: (size: PageSize) => void;
  /** Ids already attached to the lesson: listed as "Đã thêm", never selectable. */
  addedIds: ReadonlySet<string>;
  isPending: boolean;
  isError: boolean;
  /** Re-runs the catalog query after a load error. */
  onRetry: () => void;
  getLabel: (item: T) => string;
  renderMeta?: (item: T) => ReactNode;
  onConfirm: (items: T[]) => void;
  confirmPending?: boolean;
}

/**
 * Generic multi-select picker over one active-only catalog list, reused by
 * the lesson's content and exercise sections to "add from the bank". The
 * caller pages and searches the catalog on the server; the selection holds
 * across pages and resets every time the modal reopens. The caller owns the
 * actual attach call.
 */
export function BankPickerModal<T extends { id: string }>({
  open,
  onOpenChange,
  title,
  noun,
  searchLabel,
  search,
  items,
  meta,
  onPageChange,
  onPerPageChange,
  addedIds,
  isPending,
  isError,
  onRetry,
  getLabel,
  renderMeta,
  onConfirm,
  confirmPending = false,
}: BankPickerModalProps<T>) {
  const listId = useId();
  const [selected, setSelected] = useState<ReadonlyMap<string, T>>(new Map());
  useClampPage(meta, onPageChange);
  // Reset the selection when the modal transitions from closed to open,
  // following React's "adjusting state when a prop changes" pattern:
  // comparing during render and calling setState there avoids the extra
  // commit an effect would cost.
  const [prevOpen, setPrevOpen] = useState(open);
  if (open !== prevOpen) {
    setPrevOpen(open);
    if (open) setSelected(new Map());
  }

  function toggle(item: T) {
    setSelected((current) => {
      const next = new Map(current);
      if (next.has(item.id)) next.delete(item.id);
      else next.set(item.id, item);
      return next;
    });
  }

  function confirm() {
    if (selected.size === 0) return;
    onConfirm([...selected.values()]);
  }

  return (
    <HvModal
      open={open}
      onOpenChange={onOpenChange}
      title={title}
      size="lg"
      stickyFooter
      footer={
        <>
          <HvButton type="button" variant="ghost" onClick={() => onOpenChange(false)}>
            Huỷ
          </HvButton>
          <HvButton
            type="button"
            disabled={selected.size === 0 || confirmPending}
            onClick={confirm}
          >
            {confirmPending ? "Đang thêm…" : `Thêm ${selected.size} ${noun}`}
          </HvButton>
        </>
      }
    >
      <div className="flex flex-col gap-3">
        <div className="relative">
          <SearchIcon
            aria-hidden="true"
            className="pointer-events-none absolute left-3 top-1/2 size-4 -translate-y-1/2 text-ink-500"
          />
          <Input
            type="search"
            aria-label={searchLabel}
            placeholder="Tìm theo tên…"
            value={search.query}
            onChange={(event) => search.setQuery(event.target.value)}
            className="pl-9"
          />
        </div>
        {isPending ? (
          <HvStateBlock state="loading" title={`Đang tải ${noun}`} compact />
        ) : isError ? (
          <HvStateBlock state="error" title={`Không tải được ${noun}`} compact onRetry={onRetry} />
        ) : !items || items.length === 0 ? (
          <HvStateBlock
            state="empty"
            title={search.q ? `Không có ${noun} nào khớp từ khoá.` : `Kho chưa có ${noun} nào.`}
            compact
          />
        ) : (
          <>
            <ul className="flex max-h-[50vh] flex-col overflow-y-auto">
              {items.map((item) => {
                const added = addedIds.has(item.id);
                return (
                  <li
                    key={item.id}
                    className="flex items-center gap-3 border-t border-line-100 py-2 first:border-t-0"
                  >
                    <label
                      className={cn(
                        "flex min-w-0 flex-1 items-center gap-3 text-[length:var(--text-body-sm)] text-ink-900",
                        added && "text-ink-500",
                      )}
                    >
                      <input
                        type="checkbox"
                        className="size-4 accent-mint-600 disabled:cursor-not-allowed"
                        aria-label={getLabel(item)}
                        aria-describedby={added ? `${listId}-added` : undefined}
                        checked={added || selected.has(item.id)}
                        disabled={added}
                        onChange={() => toggle(item)}
                      />
                      <span className="min-w-0 flex-1 truncate font-bold">{getLabel(item)}</span>
                      {added ? (
                        <HvBadge variant="neutral" size="sm">
                          Đã thêm
                        </HvBadge>
                      ) : renderMeta ? (
                        renderMeta(item)
                      ) : null}
                    </label>
                  </li>
                );
              })}
            </ul>
            <p id={`${listId}-added`} className="sr-only">
              Đã có trong buổi học
            </p>
            {meta ? (
              <HvPagination
                meta={meta}
                onPageChange={onPageChange}
                onPerPageChange={onPerPageChange}
                label={noun}
                className="px-0"
              />
            ) : null}
          </>
        )}
      </div>
    </HvModal>
  );
}

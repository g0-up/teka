import { PlusIcon } from "lucide-react";
import { useId } from "react";

import { HvButton, HvCard, HvStateBlock } from "@/components/hv";
import { formatMoney } from "@/lib/utils";

import type { CatalogItem } from "../schemas/billing-catalog-schemas";

export interface CatalogCardProps {
  title: string;
  /** Accessible name of the add button, e.g. "Thêm khoản thu khác". */
  addLabel: string;
  emptyTitle: string;
  /** What the list is for, shown while it is empty. */
  emptyDescription: string;
  items: CatalogItem[];
  onAdd: () => void;
  onEdit: (item: CatalogItem) => void;
  onDelete: (item: CatalogItem) => void;
}

/** One catalog list: a titled card of items, each with its own edit and delete actions. */
export function CatalogCard({
  title,
  addLabel,
  emptyTitle,
  emptyDescription,
  items,
  onAdd,
  onEdit,
  onDelete,
}: CatalogCardProps) {
  const headingId = useId();
  return (
    <HvCard as="section" aria-labelledby={headingId} className="min-w-0">
      <div className="flex items-center gap-3">
        <h3
          id={headingId}
          className="min-w-0 flex-1 font-display text-[length:var(--text-md)] font-bold text-ink-900"
        >
          {title}
        </h3>
        <HvButton type="button" variant="ghost" size="sm" aria-label={addLabel} onClick={onAdd}>
          <PlusIcon aria-hidden className="size-4" />
          Thêm
        </HvButton>
      </div>
      {items.length === 0 ? (
        <HvStateBlock state="empty" compact title={emptyTitle} description={emptyDescription} />
      ) : (
        <ul className="mt-2 flex flex-col divide-y divide-line-200">
          {items.map((item) => (
            <li key={item.id} className="flex items-center gap-3 py-3">
              <div className="min-w-0 flex-1">
                <p className="break-words text-[length:var(--text-body-sm)] font-extrabold text-ink-900">
                  {item.name}
                </p>
                {item.default_amount !== null ? (
                  <p className="text-[length:var(--text-2xs)] text-ink-500">
                    Giá mặc định {formatMoney(item.default_amount)}
                  </p>
                ) : null}
              </div>
              <HvButton
                type="button"
                variant="outline"
                size="xs"
                aria-label={`Sửa ${item.name}`}
                onClick={() => onEdit(item)}
              >
                Sửa
              </HvButton>
              <HvButton
                type="button"
                variant="danger-outline"
                size="xs"
                aria-label={`Xoá ${item.name}`}
                onClick={() => onDelete(item)}
              >
                Xoá
              </HvButton>
            </li>
          ))}
        </ul>
      )}
    </HvCard>
  );
}

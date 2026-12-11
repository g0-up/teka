import { useId } from "react";

import { HvBadge, HvCard, HvStateBlock } from "@/components/hv";
import { cn } from "@/lib/utils";

import type { ClassStaff } from "../schemas/roster-schemas";

/**
 * A titled region card, with an optional header action. Class detail cards use
 * the default h2; the edit wizard nests its sections under the dialog title, so
 * it renders h3 and passes the `id` its section nav scrolls to.
 */
export function SectionCard({
  id,
  title,
  headingLevel = 2,
  action,
  contentClassName,
  children,
}: {
  id?: string;
  title: string;
  headingLevel?: 2 | 3;
  action?: React.ReactNode;
  contentClassName?: string;
  children: React.ReactNode;
}) {
  const headingId = useId();
  const Heading = headingLevel === 3 ? "h3" : "h2";
  return (
    <HvCard id={id} role="region" aria-labelledby={headingId}>
      <div className="flex flex-wrap items-center justify-between gap-2">
        <Heading
          id={headingId}
          className="font-display text-[length:var(--text-sm)] font-bold text-ink-900"
        >
          {title}
        </Heading>
        {action}
      </div>
      <div className={cn("mt-3", contentClassName)}>{children}</div>
    </HvCard>
  );
}

/** Name + role badge per stint, with the shared loading / error / empty states. */
export function StaffList({
  staff,
  isPending,
  isError,
  onRetry,
  emptyText,
}: {
  staff: ClassStaff[];
  isPending: boolean;
  isError: boolean;
  onRetry: () => void;
  emptyText: string;
}) {
  if (isPending) {
    return <HvStateBlock state="loading" compact title="Đang tải nhân sự lớp…" />;
  }
  if (isError) {
    return (
      <HvStateBlock state="error" compact title="Không tải được nhân sự lớp" onRetry={onRetry} />
    );
  }
  if (staff.length === 0) {
    return <HvStateBlock state="empty" compact title={emptyText} />;
  }
  return (
    <ul className="flex flex-col gap-2">
      {staff.map((item) => (
        <li
          key={item.id}
          className="flex items-center justify-between gap-2 text-[length:var(--text-body-sm)]"
        >
          <span className="font-bold text-ink-900">{item.teacher_name}</span>
          <HvBadge variant="neutral" size="sm">
            {item.role_label}
          </HvBadge>
        </li>
      ))}
    </ul>
  );
}

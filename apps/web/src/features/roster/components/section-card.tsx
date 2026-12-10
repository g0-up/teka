import { useId } from "react";

import { HvBadge, HvButton, HvCard, HvStateBlock } from "@/components/hv";

import type { ClassStaff } from "../schemas/roster-schemas";

/** A titled region card on the class detail's "Thông tin" tab, with an optional header action. */
export function SectionCard({
  title,
  action,
  children,
}: {
  title: string;
  action?: React.ReactNode;
  children: React.ReactNode;
}) {
  const headingId = useId();
  return (
    <HvCard role="region" aria-labelledby={headingId}>
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h2 id={headingId} className="font-display text-[16px] font-bold text-ink-900">
          {title}
        </h2>
        {action}
      </div>
      <div className="mt-3">{children}</div>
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
      <HvStateBlock
        state="error"
        compact
        title="Không tải được nhân sự lớp"
        action={
          <HvButton type="button" size="sm" variant="ghost" onClick={onRetry}>
            Thử lại
          </HvButton>
        }
      />
    );
  }
  if (staff.length === 0) {
    return <HvStateBlock state="empty" compact title={emptyText} />;
  }
  return (
    <ul className="flex flex-col gap-2">
      {staff.map((item) => (
        <li key={item.id} className="flex items-center justify-between gap-2 text-[14px]">
          <span className="font-bold text-ink-900">{item.teacher_name}</span>
          <HvBadge variant="neutral" size="sm">
            {item.role_label}
          </HvBadge>
        </li>
      ))}
    </ul>
  );
}

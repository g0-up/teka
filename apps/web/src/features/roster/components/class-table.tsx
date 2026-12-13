import { Link } from "react-router";

import {
  HvBadge,
  HvButton,
  HvCard,
  HvStateBlock,
  hvTableClasses,
  HvTableScroll,
} from "@/components/hv";
import { useBackState } from "@/lib/hooks/use-back-state";
import { cn } from "@/lib/utils";

import type { ClassShift } from "../api/classes-api";
import { phaseLabel, phaseVariant } from "../lib/class-labels";
import { formatFullDate, formatScheduleLines } from "../lib/roster-format";
import type { Class } from "../schemas/roster-schemas";

// Cell padding carries the prototype grid's 8px gap; the outer cells add the row's 18px inset.
const headCell = hvTableClasses.headCell({ density: "compact" });
const bodyCell = hvTableClasses.cell({ density: "compact" });

/** Session dot per shift: morning mint, afternoon sun, evening sky. */
const shiftDotClassName: Record<ClassShift, string> = {
  morning: "bg-mint-400",
  afternoon: "bg-sun-400",
  evening: "bg-sky-400",
};

interface ClassTableProps {
  classes: Class[];
  /** ISO date used to pick the schedule rows effective now. */
  today: string;
  onOpen: (klass: Class) => void;
  onEdit?: (klass: Class) => void;
  canEdit?: (klass: Class) => boolean;
  /** Shown in place of the rows when `classes` is empty. */
  emptyLabel?: string;
  /** Rows before this page, so STT keeps counting across pages. */
  rowOffset?: number;
}

/**
 * The class catalog table (prototype "Danh mục lớp"). The whole row
 * opens the detail; the trailing "Sửa" / "Mở" actions stop the row click.
 */
export function ClassTable({
  classes,
  today,
  onOpen,
  onEdit,
  canEdit,
  emptyLabel,
  rowOffset = 0,
}: ClassTableProps) {
  // Detail pages return here with the list's filters intact.
  const backState = useBackState();
  // An empty row inside the wide table would sit off-screen on a phone.
  if (classes.length === 0 && emptyLabel) return <HvStateBlock state="empty" title={emptyLabel} />;

  return (
    <HvCard padding="none">
      <HvTableScroll aria-label="Bảng danh sách lớp">
        <table className="w-full min-w-[980px] table-fixed border-collapse text-left text-[length:var(--text-xs)]">
          <colgroup>
            <col className="w-[62px]" />
            <col className="w-[26%]" />
            <col className="w-[24%]" />
            <col className="w-[11%]" />
            <col className="w-[13%]" />
            <col className="w-[13%]" />
            <col className="w-[13%]" />
            <col className="w-[138px]" />
          </colgroup>
          <thead>
            <tr>
              <th className={headCell}>STT</th>
              <th className={headCell}>Lớp học</th>
              <th className={headCell}>Lịch học</th>
              <th className={headCell}>Gắn thẻ</th>
              <th className={headCell}>Trạng thái</th>
              <th className={headCell}>Ngày bắt đầu</th>
              <th className={headCell}>Ngày kết thúc</th>
              <th className={headCell}>
                <span className="sr-only">Thao tác</span>
              </th>
            </tr>
          </thead>
          <tbody>
            {classes.map((klass, index) => {
              const lines = formatScheduleLines(klass.schedules, today);
              const courseLine = [klass.course?.name, klass.code].filter(Boolean).join(" · ");
              return (
                <tr
                  key={klass.id}
                  onClick={() => onOpen(klass)}
                  className="cursor-pointer align-middle transition-colors hover:bg-cream-100"
                >
                  <td className={cn(bodyCell, "font-extrabold text-ink-500")}>
                    {rowOffset + index + 1}
                  </td>
                  <td className={bodyCell}>
                    <Link
                      to={`/classes/${klass.id}`}
                      state={backState}
                      onClick={(event) => event.stopPropagation()}
                      className="font-extrabold text-ink-900 hover:text-mint-600"
                    >
                      {klass.name}
                    </Link>
                    {courseLine ? (
                      <div
                        title={courseLine}
                        className="mt-0.5 truncate text-[length:var(--text-2xs)] text-ink-500"
                      >
                        {courseLine}
                      </div>
                    ) : null}
                  </td>
                  <td className={bodyCell}>
                    {lines.length === 0 ? (
                      <span className="font-bold text-ink-500">Chưa có lịch</span>
                    ) : (
                      <div className="flex flex-col gap-1">
                        {lines.map((line) => (
                          <div
                            key={line.key}
                            className="flex items-center gap-2 text-[length:var(--text-xs)] text-ink-700"
                          >
                            <span
                              aria-hidden="true"
                              className={cn(
                                "size-1.5 shrink-0 rounded-full",
                                shiftDotClassName[line.shift],
                              )}
                            />
                            {line.text}
                          </div>
                        ))}
                      </div>
                    )}
                  </td>
                  <td className={bodyCell}>
                    {klass.tags.length === 0 ? (
                      <span className="text-ink-500">-</span>
                    ) : (
                      <div className="flex flex-wrap gap-1">
                        {klass.tags.map((tag) => (
                          <span
                            key={tag}
                            className="rounded-[var(--radius-xs)] bg-sky-50 px-2 py-0.5 text-[length:var(--text-2xs)] font-extrabold text-sky-600"
                          >
                            {tag}
                          </span>
                        ))}
                      </div>
                    )}
                  </td>
                  <td className={bodyCell}>
                    <HvBadge variant={phaseVariant[klass.phase]} size="sm">
                      {phaseLabel[klass.phase]}
                    </HvBadge>
                  </td>
                  <td className={cn(bodyCell, "text-ink-700")}>
                    {formatFullDate(klass.start_date)}
                  </td>
                  <td className={cn(bodyCell, "text-ink-700")}>
                    {klass.end_date ? formatFullDate(klass.end_date) : "—"}
                  </td>
                  <td className={bodyCell}>
                    <div className="flex justify-end gap-1">
                      {onEdit && (!canEdit || canEdit(klass)) ? (
                        <HvButton
                          variant="outline"
                          size="xs"
                          aria-label={`Sửa lớp ${klass.name}`}
                          onClick={(event) => {
                            event.stopPropagation();
                            onEdit(klass);
                          }}
                        >
                          Sửa
                        </HvButton>
                      ) : null}
                      <HvButton
                        variant="outline"
                        size="xs"
                        aria-label={`Mở lớp ${klass.name}`}
                        onClick={(event) => {
                          event.stopPropagation();
                          onOpen(klass);
                        }}
                      >
                        Mở
                      </HvButton>
                    </div>
                  </td>
                </tr>
              );
            })}
          </tbody>
        </table>
      </HvTableScroll>
    </HvCard>
  );
}

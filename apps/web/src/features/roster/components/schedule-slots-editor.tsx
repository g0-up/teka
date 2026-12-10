import { PlusIcon } from "lucide-react";
import { useEffect, useRef } from "react";

import { Input } from "@/components/ui/input";

import { WeekdayChipsMulti } from "./weekday-chips";
import { emptySlot } from "../lib/schedule-diff";
import type { ScheduleSlotInput } from "../schemas/roster-schemas";

export interface SlotErrors {
  time?: string;
  days?: string;
}

export interface ScheduleSlotsEditorProps {
  value: ScheduleSlotInput[];
  onChange: (slots: ScheduleSlotInput[]) => void;
  /** Per-slot validation messages, index-aligned with `value`. */
  slotErrors?: (SlotErrors | undefined)[];
  /** Prefixes each slot's time-input id so two editors can coexist. */
  idPrefix: string;
}

/**
 * The khung-giờ list shared by class create and edit dialogs
 * (prototype `modalClass.slots`): each card pairs one
 * start time with the weekdays it repeats on; "Thêm khung giờ khác"
 * appends the starter slot and "Xoá" only renders while another slot
 * remains, so a class can never edit its way to zero khung giờ.
 */
export function ScheduleSlotsEditor({
  value,
  onChange,
  slotErrors,
  idPrefix,
}: ScheduleSlotsEditorProps) {
  const listRef = useRef<HTMLDivElement>(null);
  const slotCount = useRef(value.length);
  // The list scrolls past 280px; bring a just-added khung giờ into view.
  useEffect(() => {
    if (value.length > slotCount.current) {
      listRef.current?.lastElementChild?.scrollIntoView?.({ block: "nearest" });
    }
    slotCount.current = value.length;
  }, [value.length]);

  function updateSlot(index: number, patch: Partial<ScheduleSlotInput>) {
    onChange(value.map((slot, i) => (i === index ? { ...slot, ...patch } : slot)));
  }

  return (
    <div className="flex flex-col gap-2">
      <div ref={listRef} className="flex max-h-[280px] flex-col gap-2 overflow-auto">
        {value.map((slot, index) => (
          <div
            key={index}
            className="rounded-[var(--radius-md)] border-[1.5px] border-line-200 bg-cream-100 px-3 py-2.5"
          >
            <div className="flex flex-wrap items-center gap-2.5">
              <span className="text-[length:var(--text-2xs)] font-extrabold tracking-[0.3px] text-ink-500">
                KHUNG GIỜ {index + 1}
              </span>
              <Input
                id={`${idPrefix}-slot-time-${index + 1}`}
                aria-label={`Giờ học khung ${index + 1}`}
                type="time"
                className="w-auto py-1.5 text-[length:var(--text-xs)]"
                aria-invalid={Boolean(slotErrors?.[index]?.time)}
                value={slot.start_time}
                onChange={(event) => updateSlot(index, { start_time: event.target.value })}
              />
              <span
                className={
                  slot.days.length
                    ? "text-[length:var(--text-2xs)] font-extrabold text-mint-600"
                    : "text-[length:var(--text-2xs)] font-bold text-ink-500"
                }
              >
                {slot.days.length ? `${slot.days.length} buổi/tuần` : "Chưa chọn ngày"}
              </span>
              {value.length > 1 ? (
                <button
                  type="button"
                  onClick={() => onChange(value.filter((_, i) => i !== index))}
                  className="ml-auto px-1.5 py-1 text-[length:var(--text-2xs)] font-extrabold rounded-md text-coral-600 hover:bg-coral-100"
                >
                  Xoá
                </button>
              ) : null}
            </div>
            <div className="mt-2">
              <WeekdayChipsMulti
                label={`Ngày học khung ${index + 1}`}
                value={slot.days}
                onChange={(days) => updateSlot(index, { days })}
              />
            </div>
            {(slotErrors?.[index]?.time ?? slotErrors?.[index]?.days) ? (
              <p role="alert" className="mt-1.5 text-sm text-destructive">
                {slotErrors?.[index]?.time ?? slotErrors?.[index]?.days}
              </p>
            ) : null}
          </div>
        ))}
      </div>
      <button
        type="button"
        onClick={() => onChange([...value, emptySlot()])}
        className="flex w-full items-center justify-center gap-1.5 rounded-[var(--radius-sm)] border-2 border-dashed border-line-300 px-3.5 py-2 text-[length:var(--text-2xs)] font-extrabold text-mint-600 hover:border-mint-400 hover:bg-mint-50"
      >
        <PlusIcon aria-hidden="true" className="size-4" />
        Thêm khung giờ khác
      </button>
    </div>
  );
}

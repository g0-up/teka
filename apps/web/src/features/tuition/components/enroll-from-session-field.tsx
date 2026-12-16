import { useEffect } from "react";

import { HvSelect, type HvSelectOption } from "@/components/hv";
import { Field, FieldLabel } from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import { addDaysIso, formatMoney } from "@/lib/utils";

import { useClassCycles, useCycleSessions } from "../hooks/use-cycles";
import { formatWeekdayDate } from "../lib/tuition-format";
import type { CycleSession } from "../schemas/cycle-schemas";

/** How far ahead the start picker offers sessions, in days. */
const ENROL_HORIZON_DAYS = 365;

export interface EnrollFromSessionFieldProps {
  /** Id of the picker, unique per dialog. */
  id: string;
  classId: string;
  today: string;
  /** The chosen start date (`started_on` of the enrollment). */
  value: string;
  onChange: (date: string) => void;
  /** The viewer may read tuition money: the line then says what the student pays. */
  showAmounts: boolean;
}

function optionLabel(session: CycleSession): string {
  const date = formatWeekdayDate(session.date);
  return session.cycle_no !== null && session.position !== null && session.session_count !== null
    ? `Buổi ${session.position}/${session.session_count} · ${date}`
    : date;
}

/**
 * "Bắt đầu học từ buổi" for enrolling in a cycle class: the class's coming
 * sessions with their place in the cycle, defaulting to the first one after
 * today, and what the student pays for the rest of that cycle. Falls back to
 * a plain date when the calendar has no coming session.
 */
export function EnrollFromSessionField({
  id,
  classId,
  today,
  value,
  onChange,
  showAmounts,
}: EnrollFromSessionFieldProps) {
  const sessions = useCycleSessions(classId, {
    from: addDaysIso(today, 1),
    to: addDaysIso(today, ENROL_HORIZON_DAYS),
  });
  const cycles = useClassCycles(classId, showAmounts);
  const upcoming = (sessions.data ?? []).filter((session) => session.status !== "cancelled");
  const first = upcoming[0]?.date;
  const picked = upcoming.find((session) => session.date === value);

  // The first coming session is the default start until one is picked.
  useEffect(() => {
    if (first && !upcoming.some((session) => session.date === value)) onChange(first);
    // Only a new calendar resets the pick; `upcoming` is derived from it.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [first, sessions.data]);

  if (sessions.isPending) {
    return <p className="text-[length:var(--text-xs)] text-ink-500">Đang tải lịch của lớp…</p>;
  }

  if (upcoming.length === 0) {
    return (
      <Field>
        <FieldLabel htmlFor={id}>Ngày bắt đầu</FieldLabel>
        <Input
          id={id}
          type="date"
          value={value}
          onChange={(event) => onChange(event.target.value)}
        />
        <p className="text-[length:var(--text-2xs)] text-ink-500">
          Lớp chưa có buổi nào sắp tới trên lịch. Em có hoá đơn khi lớp mở đợt chứa buổi đầu tiên em
          học.
        </p>
      </Field>
    );
  }

  const options: HvSelectOption[] = upcoming.map((session) => ({
    value: session.date,
    label: optionLabel(session),
    meta: session.off_schedule ? "Buổi bù" : undefined,
  }));
  const cycle =
    picked?.cycle_no != null
      ? cycles.data?.cycles.find((item) => !item.frozen && item.no === picked.cycle_no)
      : undefined;

  let line: string;
  if (!picked) {
    line = "Chọn buổi em bắt đầu học.";
  } else if (
    picked.cycle_no === null ||
    picked.position === null ||
    picked.session_count === null
  ) {
    line = !cycles.data
      ? "Buổi này chưa thuộc đợt nào: em có hoá đơn khi lớp mở đợt chứa buổi này."
      : cycles.data.cycles.some((item) => !item.frozen)
        ? "Đợt hiện tại không còn buổi nào: em có hoá đơn từ đợt kế."
        : "Lớp chưa mở đợt: em vào danh sách lớp và có hoá đơn khi mở Đợt 1.";
  } else {
    const left = picked.session_count - picked.position + 1;
    line = `Em vào từ buổi ${picked.position}/${picked.session_count}, tính ${left} buổi còn lại của Đợt ${picked.cycle_no}`;
    line +=
      cycle && showAmounts
        ? `: ${left} × ${formatMoney(cycle.unit_price)} = ${formatMoney(left * cycle.unit_price)}.`
        : ".";
  }

  return (
    <Field>
      <FieldLabel htmlFor={id}>Bắt đầu học từ buổi</FieldLabel>
      <HvSelect
        id={id}
        sheetTitle="Bắt đầu học từ buổi"
        className="w-full"
        options={options}
        value={picked ? picked.date : ""}
        placeholder="Chọn buổi"
        onValueChange={onChange}
      />
      <p aria-live="polite" className="text-[length:var(--text-xs)] text-ink-700">
        {line}
      </p>
    </Field>
  );
}

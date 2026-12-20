import { HvSelect, hvToast, type HvSelectOption } from "@/components/hv";
import { apiErrorMessage } from "@/lib/api/errors";

import { useSetMonthlyDueDay } from "../hooks/use-group-notice-templates";

const UNSET = "none";
const MIN_DAY = 1;
const MAX_DAY = 28;

const OPTIONS: HvSelectOption[] = [
  { value: UNSET, label: "Chưa đặt" },
  ...Array.from({ length: MAX_DAY - MIN_DAY + 1 }, (_, index) => {
    const day = String(MIN_DAY + index);
    return { value: day, label: `Ngày ${day}` };
  }),
];

interface MonthlyDueDaySelectProps {
  /** 1..28, or null while unset. */
  value: number | null;
}

/**
 * The day of the following month by which a per-session month is due. Saved
 * on pick; while unset the due line is left out of per-session notices.
 */
export function MonthlyDueDaySelect({ value }: MonthlyDueDaySelectProps) {
  const save = useSetMonthlyDueDay();

  function handleChange(next: string) {
    const day = next === UNSET ? null : Number(next);
    if (day === value) return;
    save.mutate(day, {
      onSuccess: (saved) =>
        hvToast(saved === null ? "Đã bỏ hạn đóng" : `Đã đặt hạn đóng ngày ${saved}`, {
          variant: "success",
        }),
      onError: (error) =>
        hvToast(apiErrorMessage(error, "Không lưu được hạn đóng. Thử lại sau."), {
          variant: "danger",
        }),
    });
  }

  return (
    <div className="flex flex-col gap-1.5">
      <div className="flex flex-wrap items-center gap-2 text-[length:var(--text-sm)] text-ink-900">
        <span aria-hidden="true" className="font-bold">
          Hạn đóng học phí theo buổi: ngày
        </span>
        <HvSelect
          options={OPTIONS}
          value={value === null ? UNSET : String(value)}
          onValueChange={handleChange}
          sheetTitle="Hạn đóng học phí theo buổi"
          aria-label="Hạn đóng học phí theo buổi"
          disabled={save.isPending}
          searchThreshold={Number.POSITIVE_INFINITY}
          className="w-36"
        />
        <span aria-hidden="true">của tháng sau</span>
      </div>
      <p className="text-[length:var(--text-xs)] text-ink-500">
        Chưa đặt thì thông báo của lớp tính theo buổi không có dòng hạn đóng.
      </p>
    </div>
  );
}

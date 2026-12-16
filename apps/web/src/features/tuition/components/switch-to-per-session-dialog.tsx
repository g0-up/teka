import { useState, type ReactNode } from "react";

import { HvButton, HvModal, HvNotice, HvStateBlock } from "@/components/hv";
import { FieldError } from "@/components/ui/field";
import { ApiError } from "@/lib/api/errors";
import { formatMoney } from "@/lib/utils";

import type { SavedClassTuition } from "../api/tuition-api";
import { useSwitchPreview } from "../hooks/use-cycles";
import { useUpdateClassTuition } from "../hooks/use-tuition";
import { cycleErrorMessage } from "../lib/cycle-errors";
import { formatWeekdayDate } from "../lib/tuition-format";
import type { EnrollmentPriceMode } from "../schemas/cycle-schemas";
import { toUpdateClassTuitionInput, type TuitionFieldsValue } from "../schemas/tuition-schemas";

export interface SwitchToPerSessionDialogProps {
  /** The per-session setting about to be saved; null keeps the dialog closed. */
  value: TuitionFieldsValue | null;
  onOpenChange: (open: boolean) => void;
  classId: string;
  onSaved: (saved: SavedClassTuition) => void;
}

const priceModeLabels: Record<EnrollmentPriceMode, string> = {
  apply_class_price: "Áp giá lớp cho tất cả",
  keep: "Giữ giá từng học sinh",
};

/**
 * Returning a cycle class to per-session billing: what the switch preview
 * says happens to the calendar, what blocks it, and how the students priced
 * other than the class are billed from then on.
 */
export function SwitchToPerSessionDialog({
  value,
  onOpenChange,
  classId,
  onSaved,
}: SwitchToPerSessionDialogProps) {
  const open = value !== null;
  const preview = useSwitchPreview(classId, open ? value.default_unit_price : null);
  const update = useUpdateClassTuition(classId);
  const [priceMode, setPriceMode] = useState<EnrollmentPriceMode>("apply_class_price");
  const [error, setError] = useState<string | null>(null);
  const data = preview.data;
  const mismatches = data?.price_mismatches ?? [];

  function handleOpenChange(next: boolean) {
    if (!next) {
      setPriceMode("apply_class_price");
      setError(null);
    }
    onOpenChange(next);
  }

  function confirm() {
    if (!value || !data?.allowed) return;
    setError(null);
    update.mutate(
      {
        ...toUpdateClassTuitionInput(value),
        ...(mismatches.length > 0 ? { enrollment_price_mode: priceMode } : {}),
      },
      {
        onSuccess: (saved) => {
          handleOpenChange(false);
          onSaved(saved);
        },
        onError: (err) => {
          // The preview went stale (a cycle opened, a price changed): show the
          // refreshed one next to the refusal.
          if (err instanceof ApiError && (err.status === 409 || err.status === 422)) {
            void preview.refetch();
          }
          setError(cycleErrorMessage(err, "Không đổi được cách thu. Thử lại."));
        },
      },
    );
  }

  let body: ReactNode;
  if (preview.isPending) {
    body = <HvStateBlock state="loading" compact title="Đang kiểm tra lịch của các đợt…" />;
  } else if (preview.isError || !data) {
    body = (
      <HvNotice tone="danger" title="Chưa kiểm tra được">
        {cycleErrorMessage(preview.error, "Không tải được thông tin đổi cách thu. Thử lại.")}
      </HvNotice>
    );
  } else {
    body = (
      <div className="flex flex-col gap-4">
        {data.running_cycle_no !== null ? (
          <HvNotice tone="warning">
            Đợt {data.running_cycle_no} đang chạy: đổi cách thu khi đợt này kết thúc.
          </HvNotice>
        ) : null}
        {data.blocking_dates.length > 0 ? (
          <HvNotice tone="warning" title="Có buổi thuộc tháng đã chốt sổ">
            Các buổi {data.blocking_dates.map(formatWeekdayDate).join(", ")} nằm sau đợt cuối nhưng
            thuộc tháng đã chốt sổ. Mở thêm một đợt cho các buổi này rồi mới đổi cách thu.
          </HvNotice>
        ) : null}
        {data.allowed ? (
          <p className="text-[length:var(--text-sm)] text-ink-700">
            {data.coverage_until
              ? `Các buổi tới hết ${formatWeekdayDate(data.coverage_until)} đã tính trong đợt. Từ buổi sau đó lớp tính tiền theo buổi, chốt sổ cuối tháng.`
              : "Lớp chưa có đợt nào: từ giờ lớp tính tiền theo buổi, chốt sổ cuối tháng."}{" "}
            Học phí mỗi buổi: {formatMoney(data.class_unit_price)}.
          </p>
        ) : null}
        {data.allowed && mismatches.length > 0 ? (
          <fieldset className="m-0 flex flex-col gap-2 border-0 p-0">
            <legend className="mb-2 text-[length:var(--text-sm)] font-bold text-ink-900">
              {mismatches.length} học sinh đang học giá khác giá lớp (
              {formatMoney(data.class_unit_price)}/buổi)
            </legend>
            <ul className="flex flex-col gap-1 text-[length:var(--text-sm)] text-ink-700">
              {mismatches.map((row) => (
                <li key={row.enrollment_id} className="flex justify-between gap-3">
                  <span>{row.student_name}</span>
                  <span>{formatMoney(row.unit_price)}/buổi</span>
                </li>
              ))}
            </ul>
            <div
              role="radiogroup"
              aria-label="Giá của các học sinh này"
              className="flex flex-col gap-2"
            >
              {(Object.keys(priceModeLabels) as EnrollmentPriceMode[]).map((mode) => (
                <label key={mode} className="flex cursor-pointer items-center gap-2">
                  <input
                    type="radio"
                    name={`switch-price-mode-${classId}`}
                    className="size-4 accent-mint-500"
                    checked={priceMode === mode}
                    onChange={() => setPriceMode(mode)}
                  />
                  <span className="text-[length:var(--text-sm)] font-bold text-ink-900">
                    {priceModeLabels[mode]}
                  </span>
                </label>
              ))}
            </div>
          </fieldset>
        ) : null}
        {error ? <FieldError>{error}</FieldError> : null}
      </div>
    );
  }

  return (
    <HvModal
      open={open}
      onOpenChange={handleOpenChange}
      size="md"
      title="Đổi sang thu theo buổi?"
      description="Các đợt đã mở giữ nguyên hoá đơn; chỉ các buổi sau đợt cuối mới tính tiền theo buổi."
      footer={
        <>
          <HvButton type="button" variant="ghost" onClick={() => handleOpenChange(false)}>
            Huỷ
          </HvButton>
          <HvButton type="button" disabled={!data?.allowed || update.isPending} onClick={confirm}>
            {update.isPending ? "Đang lưu…" : "Đổi sang thu theo buổi"}
          </HvButton>
        </>
      }
    >
      {body}
    </HvModal>
  );
}

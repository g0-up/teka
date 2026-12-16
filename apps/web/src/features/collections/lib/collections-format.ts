import type { HvSelectOption } from "@/components/hv";
import { invoiceErrorMessage } from "@/features/billing";
import { cycleErrorMessage } from "@/features/tuition";
import { ApiError } from "@/lib/api/errors";
import { formatMoney } from "@/lib/utils";

import { targetOutstandingChangedSchema, type PaymentMethod } from "../schemas/collections-schemas";

export const paymentMethodLabels: Readonly<Record<PaymentMethod, string>> = {
  cash: "Tiền mặt",
  transfer: "Chuyển khoản",
  other: "Khác",
};

export const paymentMethodOptions: HvSelectOption[] = (
  Object.keys(paymentMethodLabels) as PaymentMethod[]
).map((method) => ({ value: method, label: paymentMethodLabels[method] }));

/** `2026-09-23` as `23/09/2026`. */
export function formatDayMonthYear(isoDate: string): string {
  const [year, month, day] = isoDate.split("-");
  return year && month && day ? `${day}/${month}/${year}` : isoDate;
}

/**
 * What the target invoice owes now, when the API refused a guarded payment
 * because that amount moved since the screen read it. Null for any other
 * failure.
 */
export function changedTargetOutstanding(error: unknown): number | null {
  if (!(error instanceof ApiError) || error.code !== "TARGET_OUTSTANDING_CHANGED") return null;
  const details = targetOutstandingChangedSchema.safeParse(error.details);
  return details.success ? details.data.current_outstanding : null;
}

/** Vietnamese text for a refused payment write; the field-level 422s go to the form instead. */
export function paymentErrorMessage(error: unknown, fallback: string): string {
  const current = changedTargetOutstanding(error);
  if (current !== null) {
    return current === 0
      ? "Phiếu vừa được đóng đủ ở nơi khác. Không cần thu thêm."
      : `Số còn nợ của phiếu vừa đổi thành ${formatMoney(current)}. Kiểm tra lại rồi ghi nhận.`;
  }
  if (error instanceof ApiError && error.code === "REVERSE_REFUND_PAYOUT_FIRST") {
    return "Khoản thu này đã được hoàn một phần cho phụ huynh. Huỷ khoản chi hoàn trước rồi mới đảo.";
  }
  return invoiceErrorMessage(error, fallback);
}

/**
 * The API refuses a cancel in English; the two refusals a collector meets
 * here get their Vietnamese text, any other keeps the API's own words.
 */
export function cancellationErrorMessage(error: unknown): string {
  const fallback = "Không báo huỷ được buổi này. Thử lại sau.";
  if (!(error instanceof ApiError)) return fallback;
  if (error.code === "CONFLICT" && error.message.includes("confirmed attendance")) {
    return "Buổi này đã chốt điểm danh nên không huỷ được. Bỏ chốt điểm danh ở màn Điểm danh trước.";
  }
  if (error.code === "FORBIDDEN") {
    return "Chỉ chủ trung tâm hoặc giáo viên của lớp được báo huỷ buổi.";
  }
  return cycleErrorMessage(error, fallback);
}

import { ApiError, apiErrorMessage } from "@/lib/api/errors";

import { closedMonthDetailsSchema } from "../schemas/cycle-schemas";
import { formatWeekdayDate } from "./tuition-format";

/**
 * Vietnamese text for the cycle refusals the API sends with English
 * messages. Unknown codes keep the API's own message.
 */
const CYCLE_ERROR_TEXT: Readonly<Record<string, string>> = {
  CYCLE_ALREADY_EXISTS: "Đợt này đã được mở trước đó. Danh sách đợt vừa được tải lại.",
  CYCLE_SCHEDULE_TOO_SHORT:
    "Lịch của lớp không còn đủ buổi cho đợt này. Thêm lịch học hoặc giảm số buổi trong đợt.",
  CLASS_NOT_CYCLE: "Lớp không thu học phí theo đợt.",
  CYCLE_CHAIN_FROZEN: "Đợt thuộc chuỗi đợt cũ mà lớp đã thôi dùng, không sửa được nữa.",
  CYCLE_NOT_DELETABLE:
    "Chỉ xoá được đợt mới nhất khi chưa có hoá đơn nào được phát hành. Huỷ các hoá đơn đã phát hành hoặc giữ đợt.",
  CYCLE_RUNNING: "Đợt hiện tại còn buổi chưa học. Đổi cách thu khi đợt này kết thúc.",
  CYCLE_CLOSED_MONTH: "Có buổi thuộc tháng đã chốt sổ nên không vào đợt được.",
  ENROLLMENT_PRICE_MODE_REQUIRED: "Chọn cách áp giá cho học sinh đang học giá khác.",
  INVOICE_NOT_CYCLE: "Hoá đơn này thuộc kỳ thu theo tháng.",
};

/** The open was refused because the cycle it named is already open. */
export function isCycleAlreadyOpen(error: unknown): boolean {
  return error instanceof ApiError && error.code === "CYCLE_ALREADY_EXISTS";
}

export function cycleErrorMessage(error: unknown, fallback: string): string {
  if (!(error instanceof ApiError)) return fallback;
  if (error.code === "CYCLE_CLOSED_MONTH") {
    const details = closedMonthDetailsSchema.safeParse(error.details);
    if (details.success && details.data.dates.length > 0) {
      const dates = details.data.dates.map(formatWeekdayDate).join(", ");
      const from = details.data.first_allowed
        ? ` Đợt sớm nhất bắt đầu ${formatWeekdayDate(details.data.first_allowed)}.`
        : "";
      return `Các buổi ${dates} thuộc tháng đã chốt sổ nên không vào đợt được.${from}`;
    }
  }
  return CYCLE_ERROR_TEXT[error.code] ?? apiErrorMessage(error, fallback);
}

import { z } from "zod";

import { ApiError, apiErrorMessage } from "@/lib/api/errors";

import { closedMonthDetailsSchema } from "../schemas/cycle-schemas";
import { formatWeekdayDate } from "./tuition-format";

const refundInvoiceDetailsSchema = z.object({ invoice_id: z.string() });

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
  REFUND_NO_INVOICE:
    "Học sinh chưa có phiếu học phí đã phát hành trong đợt này nên không có gì để hoàn.",
  REFUND_DRAFT_INVOICE:
    "Phiếu học phí của học sinh trong đợt này còn là nháp, chưa thu tiền nên không hoàn được.",
  REFUND_EXISTS: "Học sinh đã có một khoản hoàn cho phiếu này.",
  REFUND_INVOICE_AMBIGUOUS:
    "Học sinh có nhiều hơn một phiếu trong đợt đang chạy. Kiểm tra lại các phiếu trước khi hoàn.",
  REFUND_CANCELLED: "Khoản hoàn này đã được huỷ.",
  REFUND_PAYOUT_LIVE: "Khoản chi hoàn tiền vẫn còn hiệu lực. Đảo khoản hoàn tiền trước.",
  REFUND_NOT_OVER_COLLECTED: "Phiếu không còn thu vượt nên không có gì để chi hoàn lại.",
  REFUND_INVOICE_VOID: "Phiếu này đã huỷ nên không sửa được khoản hoàn.",
  REVERSE_REFUND_PAYOUT_FIRST:
    "Một khoản hoàn tiền đang dựa vào khoản thu này. Đảo khoản hoàn tiền trước rồi mới đảo khoản thu.",
};

/** The refund was refused because the student's invoice is still a draft. */
export function refundDraftInvoiceId(error: unknown): string | null {
  if (!(error instanceof ApiError) || error.code !== "REFUND_DRAFT_INVOICE") return null;
  const details = refundInvoiceDetailsSchema.safeParse(error.details);
  return details.success ? details.data.invoice_id : null;
}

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

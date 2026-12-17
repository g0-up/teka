import { z } from "zod";

import { cycleErrorMessage } from "@/features/tuition";
import { ApiError } from "@/lib/api/errors";
import { formatMoney } from "@/lib/utils";

const exceedsTotalDetailsSchema = z.object({ max_decrease: z.number().int() });
const notRemovableDetailsSchema = z.object({ reason: z.string() });
const tooLongDetailsSchema = z.object({ longest_charges: z.array(z.string()) });

const NOT_REMOVABLE_TEXT: Readonly<Record<string, string>> = {
  refund: "Khoản hoàn tiền chỉ đổi được ở luồng hoàn tiền.",
  reversal: "Dòng ngược dấu không bỏ được.",
  attendance: "Dòng này do điểm danh tạo ra, sửa bằng điểm danh của buổi đó.",
  already_reversed: "Khoản này đã được bỏ bằng dòng ngược dấu.",
};

/**
 * Vietnamese text for a refused invoice write. The bound on a decrease is
 * the server's: its `max_decrease` is what the invoice can still lose.
 */
export function invoiceErrorMessage(error: unknown, fallback: string): string {
  if (!(error instanceof ApiError)) return fallback;
  switch (error.code) {
    case "ADJUSTMENT_EXCEEDS_TOTAL": {
      const details = exceedsTotalDetailsSchema.safeParse(error.details);
      const floor = error.message.includes("already paid") ? "dưới số đã thu" : "xuống dưới 0";
      return details.success
        ? `Khoản này làm tổng phiếu ${floor}. Chỉ giảm được tối đa ${formatMoney(details.data.max_decrease)}.`
        : `Khoản này làm tổng phiếu ${floor}.`;
    }
    case "ADJUSTMENT_NOT_REMOVABLE": {
      const details = notRemovableDetailsSchema.safeParse(error.details);
      return (details.success ? NOT_REMOVABLE_TEXT[details.data.reason] : undefined) ?? fallback;
    }
    case "NOTICE_TOO_LONG": {
      const details = tooLongDetailsSchema.safeParse(error.details);
      const names = details.success ? details.data.longest_charges.join(", ") : "";
      return names
        ? `Tin nhắn dài quá giới hạn. Rút gọn tên khoản: ${names}.`
        : "Tin nhắn dài quá giới hạn. Rút gọn tên các khoản thu hoặc khoản giảm.";
    }
    case "CONFLICT":
      return conflictText(error.message, fallback);
    case "FORBIDDEN":
      return "Bạn không có quyền làm việc này với phiếu.";
    default:
      return cycleErrorMessage(error, fallback);
  }
}

/** The API words its 409s in English; the known ones get their Vietnamese text. */
function conflictText(message: string, fallback: string): string {
  if (message.includes("fully paid")) {
    return message.includes("next cycle")
      ? "Phiếu đã đóng đủ: khoản thu mới ghi vào phiếu đợt sau."
      : "Phiếu đã đóng đủ: khoản điều chỉnh mới ghi vào kỳ sau.";
  }
  if (message.includes("already been reversed")) {
    return "Khoản thu này đã được đảo, hoặc chính nó là bút toán đảo.";
  }
  if (message.includes("void")) return "Phiếu đã huỷ, không sửa được nữa.";
  if (message.includes("Zalo session has expired")) {
    return "Phiên Zalo đã hết hạn. Quét lại mã ở trang cá nhân rồi gửi lại.";
  }
  if (message.includes("no issued invoice") || message.includes("not closed")) {
    return "Phiếu chưa phát hành nên chưa gửi được thông báo.";
  }
  if (message.includes("another teacher")) {
    return "Kỳ thu này của giáo viên khác nên không gửi qua Zalo cá nhân của bạn được.";
  }
  if (message.includes("already sending")) {
    return "Đang có một lượt gửi Zalo chạy cho lớp này. Đợi lượt đó xong rồi gửi lại.";
  }
  return `${fallback} Phiếu vừa thay đổi, trang đã tải lại số mới nhất.`;
}

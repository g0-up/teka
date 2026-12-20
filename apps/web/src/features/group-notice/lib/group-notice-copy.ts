import { ApiError, NETWORK_ERROR } from "@/lib/api/errors";
import { formatDateTime } from "@/lib/utils";

import type { GroupRole, TemplateLevel, TuitionModel } from "../schemas/group-notice-schemas";

/**
 * Shown on a picker row where the owner may not mention @All. Kept in one
 * place: the wording follows what the live Zalo check finds.
 */
export const MENTION_ALL_UNAVAILABLE =
  "Bạn là thành viên thường trong nhóm này nên không gắn được @All; mẫu có @All sẽ bị từ chối khi gửi tự động.";

/**
 * Shown on a picker row whose group lets only its owner and deputies post
 * while the owner is a plain member there: every send would be refused.
 */
export const GROUP_LOCKED_FOR_MEMBER =
  "Nhóm chỉ cho trưởng nhóm và phó nhóm gửi tin, mà bạn là thành viên thường nên không gửi tự động được.";

export const E2EE_UNSUPPORTED = "Nhóm mã hoá đầu cuối, chưa hỗ trợ";

export const NO_GROUP = "Chưa gắn nhóm Zalo";

export const ROLE_LABELS: Record<GroupRole, string> = {
  owner: "Trưởng nhóm",
  deputy: "Phó nhóm",
  member: "Thành viên",
};

export const MODEL_LABELS: Record<TuitionModel, string> = {
  cycle: "Lớp thu theo đợt",
  per_session: "Lớp tính theo buổi",
};

export const LEVEL_LABELS: Record<TemplateLevel, string> = {
  class: "Đang dùng mẫu riêng của lớp",
  center: "Đang dùng mẫu của trung tâm",
  system: "Đang dùng mẫu mặc định",
};

/** Where the owner links or relinks their Zalo account. */
export const PROFILE_ZALO_PATH = "/profile";

/** Where a class's group is picked: the class page's info tab. */
export function classSettingsPath(classId: string): string {
  return `/classes/${classId}`;
}

/**
 * "Gửi thông báo": every period's send page, one of which shows the running
 * direct-message run. The refusal does not say which period that run is for.
 */
export const DM_RUNS_PATH = "/reports";

const GROUP_LIST_FAILED = "Không tải được danh sách nhóm Zalo. Thử lại sau.";
const ZALO_NOT_LINKED = "Chưa liên kết tài khoản Zalo. Hãy liên kết trong hồ sơ trước.";
const SERVER_UNREACHABLE = "Không kết nối được máy chủ. Kiểm tra mạng rồi thử lại.";

function isRateLimited(error: ApiError): boolean {
  return error.status === 429 || error.code === "TOO_MANY_REQUESTS";
}

/** Fixed Vietnamese copy for a failed load or bind of the group list. */
export function groupErrorMessage(error: unknown): string {
  if (!(error instanceof ApiError)) {
    return GROUP_LIST_FAILED;
  }
  if (isRateLimited(error)) {
    return "Bạn vừa thao tác quá nhiều lần. Đợi một phút rồi thử lại.";
  }
  switch (error.code) {
    case "ZALO_NOT_LINKED":
      return ZALO_NOT_LINKED;
    case "ZALO_LINK_EXPIRED":
      return "Liên kết Zalo đã hết hạn. Hãy quét mã QR lại trong hồ sơ.";
    case "ZALO_GROUP_LIST_TIMEOUT":
      return "Zalo phản hồi chậm. Hãy thử lại sau ít phút.";
    case "ZALO_UNAVAILABLE":
      return "Không liên lạc được với Zalo. Hãy thử lại sau.";
    case "GROUP_NOT_FOUND":
      return "Tài khoản Zalo của bạn không còn trong nhóm này.";
    case "GROUP_E2EE":
      return "Nhóm mã hoá đầu cuối, chưa hỗ trợ gửi thông báo.";
    case "GROUP_BOUND":
      // The server names the other class; its message is already Vietnamese.
      return error.message;
    case NETWORK_ERROR:
      return SERVER_UNREACHABLE;
    default:
      return GROUP_LIST_FAILED;
  }
}

/** True when the fix is relinking Zalo in the profile, not retrying. */
export function needsZaloRelink(error: unknown): boolean {
  return (
    error instanceof ApiError &&
    (error.code === "ZALO_NOT_LINKED" || error.code === "ZALO_LINK_EXPIRED")
  );
}

/** What the send dialog offers after a refusal. */
export type SendFailureKind =
  /** Sending again needs the owner's confirmation (`resend: true`). */
  | "confirm"
  /** Try again in a few seconds. */
  | "retry"
  /** Another send of this notice is running; its outcome lands in the history. */
  | "in_progress"
  /** A direct-message run holds the account. */
  | "dm_run"
  /** Relink Zalo in the profile. */
  | "relink"
  /** Pick the group again in class settings. */
  | "repick"
  /**
   * No answer from the server: the send may still finish there, so the
   * outcome shows up only in the history.
   */
  | "unknown"
  /** Nothing to do from here. */
  | "plain";

export interface SendFailureCopy {
  kind: SendFailureKind;
  message: string;
}

/**
 * The Vietnamese message and next step for a failed send, keyed on its code.
 * `previousAt` is when the last send finished (ALREADY_SENT, OUTCOME_UNKNOWN).
 */
export function sendFailureCopy(code: string, previousAt?: string): SendFailureCopy {
  const when = previousAt ? ` lúc ${formatDateTime(previousAt)}` : "";
  switch (code) {
    case "ALREADY_SENT":
      return {
        kind: "confirm",
        message: `Thông báo này đã được gửi vào nhóm${when}. Gửi lại một lần nữa?`,
      };
    case "OUTCOME_UNKNOWN":
      return {
        kind: "confirm",
        message: `Chưa rõ lần gửi trước${when} đã tới nhóm hay chưa. Hãy mở nhóm Zalo kiểm tra trước; chỉ gửi lại khi chắc chắn tin chưa tới.`,
      };
    case "SEND_IN_PROGRESS":
      return {
        kind: "in_progress",
        message: "Một lượt gửi khác của thông báo này đang chạy. Đợi vài giây rồi xem kết quả.",
      };
    case "ZALO_BUSY_GROUP":
      return {
        kind: "retry",
        message: "Tài khoản Zalo đang gửi một thông báo nhóm khác. Thử lại sau vài giây.",
      };
    case "ZALO_SLOW_TRY_AGAIN":
      return { kind: "retry", message: "Zalo phản hồi chậm. Thử lại sau vài giây." };
    case "ZALO_BUSY_DM_RUN":
      return {
        kind: "dm_run",
        message:
          "Đang có lượt gửi tin riêng cho phụ huynh qua Zalo của bạn. Đợi lượt đó xong rồi gửi thông báo nhóm.",
      };
    case "GROUP_NOT_BOUND":
      return {
        kind: "repick",
        message: "Lớp chưa gắn nhóm Zalo. Hãy chọn nhóm trong thông tin lớp.",
      };
    case "ZALO_NOT_LINKED":
      return { kind: "relink", message: ZALO_NOT_LINKED };
    case "ZALO_LINK_EXPIRED":
      return {
        kind: "relink",
        message: "Liên kết Zalo đã hết hạn. Hãy quét mã QR lại trong hồ sơ rồi gửi lại.",
      };
    case "ZALO_ACCOUNT_CHANGED":
      return {
        kind: "repick",
        message:
          "Tài khoản Zalo đang liên kết không phải tài khoản đã chọn nhóm. Hãy chọn lại nhóm cho lớp.",
      };
    case "GROUP_UNAVAILABLE":
      return {
        kind: "repick",
        message: "Nhóm Zalo không còn, hoặc tài khoản đã rời nhóm. Hãy chọn lại nhóm cho lớp.",
      };
    case "GROUP_E2EE":
      return {
        kind: "repick",
        message: "Nhóm Zalo được mã hoá đầu cuối, chưa hỗ trợ gửi tự động.",
      };
    case "GROUP_LOCKED":
      return {
        kind: "plain",
        message: "Nhóm chỉ cho trưởng nhóm và phó nhóm gửi tin, nên không gửi tự động được.",
      };
    case "MENTION_NOT_ALLOWED":
      return {
        kind: "plain",
        message:
          "Tài khoản của bạn không được gắn @All trong nhóm này. Hãy bỏ @All khỏi mẫu hoặc gửi tay.",
      };
    case "NOTICE_TOO_LONG":
      return {
        kind: "plain",
        message: "Thông báo dài hơn mức Zalo nhận. Hãy rút gọn mẫu, hoặc chia ra gửi tay.",
      };
    case "ZALO_NOT_DELIVERED":
      return {
        kind: "retry",
        message: "Không gửi được thông báo vào nhóm Zalo. Thử lại, hoặc sao chép và gửi tay.",
      };
    case "NOTHING_ISSUED":
      return {
        kind: "plain",
        message: "Đợt này chưa phát hành hoá đơn nào, chưa có gì để thông báo.",
      };
    case "MONTH_NOT_CLOSED":
      return { kind: "plain", message: "Tháng này chưa chốt, chưa thể gửi thông báo học phí." };
    case "PERIOD_MODEL_MISMATCH":
      return {
        kind: "plain",
        message: "Kỳ thu này không khớp cách tính học phí hiện tại của lớp.",
      };
    case "TEMPLATE_INVALID":
      return {
        kind: "plain",
        message:
          "Mẫu tin đang có lỗi nên chưa dựng được thông báo. Hãy sửa mẫu tin của lớp (hoặc của trung tâm) rồi gửi lại.",
      };
    case "TOO_MANY_REQUESTS":
      return { kind: "retry", message: "Bạn vừa gửi quá nhiều lần. Đợi một phút rồi thử lại." };
    case NETWORK_ERROR:
      return {
        kind: "unknown",
        message:
          "Máy chủ chưa trả lời kịp nên chưa biết thông báo đã được gửi hay chưa. Hãy xem lịch sử gửi bên dưới trước khi gửi lại.",
      };
    default:
      return { kind: "plain", message: "Không gửi được thông báo. Thử lại sau." };
  }
}

/**
 * Refusals the manual-record route answers the same way, so neither pasting
 * by hand nor recording it is offered: the notice is not ready to go out, or
 * the class has no group to paste it into.
 */
const MANUAL_REFUSED = new Set([
  "NOT_FOUND",
  "GROUP_NOT_BOUND",
  "NOTHING_ISSUED",
  "MONTH_NOT_CLOSED",
  "PERIOD_MODEL_MISMATCH",
  "TEMPLATE_INVALID",
]);

/**
 * Whether a failed send may be copied and recorded as sent by hand. Never
 * after a send with no answer: the server may still deliver it, and a pasted
 * copy would reach the group twice.
 */
export function offersManualSend(code: string): boolean {
  return code !== NETWORK_ERROR && !MANUAL_REFUSED.has(code);
}

/** Human label of a record's status in the history list. */
export function recordStatusLabel(channel: string, status: string): string {
  if (channel === "zalo_manual") return "Đã gửi tay";
  switch (status) {
    case "sent":
      return "Đã gửi";
    case "failed":
      return "Không gửi được";
    case "unknown":
      return "Chưa rõ kết quả";
    default:
      return "Đang gửi";
  }
}

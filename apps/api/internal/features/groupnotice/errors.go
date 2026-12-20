package groupnotice

import (
	"errors"
	"fmt"
	"net/http"

	"teka/apps/api/internal/shared/apperror"
)

// Stable error codes of the group notice API.
const (
	// CodeTemplateInvalid: the template has problems; details.problems lists
	// every one with its line.
	CodeTemplateInvalid = "TEMPLATE_INVALID"
	// CodeNoticeTooLong: the rendered notice is longer than MaxNoticeUnits;
	// details carries units and max_units.
	CodeNoticeTooLong = "NOTICE_TOO_LONG"
	// CodePeriodModelMismatch: the named period is a cycle for a class
	// billed per session, or a month for a class billed by cycle.
	CodePeriodModelMismatch = "PERIOD_MODEL_MISMATCH"
)

// ErrInvalidTemplate matches a *TemplateError through errors.Is.
var ErrInvalidTemplate = errors.New("group notice template invalid")

// ErrTooLong matches a *TooLongError through errors.Is.
var ErrTooLong = errors.New("group notice too long")

// ErrNoTemplate is the repository's "no template stored at this level".
var ErrNoTemplate = errors.New("group notice template not found")

// TemplateProblems is the error.details payload of CodeTemplateInvalid.
type TemplateProblems struct {
	Problems []Problem `json:"problems"`
}

// TemplateError is a template that cannot be saved or rendered, with every
// problem found. It answers 422 TEMPLATE_INVALID.
type TemplateError struct {
	Problems []Problem
}

func (e *TemplateError) app() *apperror.AppError {
	return apperror.New(CodeTemplateInvalid, http.StatusUnprocessableEntity, "Mẫu thông báo chưa hợp lệ")
}

func (e *TemplateError) Error() string { return e.app().Error() }
func (e *TemplateError) Unwrap() error { return e.app() }

// ErrorDetails is the error.details payload: every problem of the template.
func (e *TemplateError) ErrorDetails() any { return TemplateProblems{Problems: e.Problems} }

// Is makes errors.Is(err, ErrInvalidTemplate) hold.
func (e *TemplateError) Is(target error) bool { return target == ErrInvalidTemplate }

// TooLongDetails is the error.details payload of CodeNoticeTooLong.
type TooLongDetails struct {
	Units    int `json:"units"`
	MaxUnits int `json:"max_units"`
}

// TooLongError is a rendered notice over the limit. It answers 422
// NOTICE_TOO_LONG; the notice is never trimmed to fit.
type TooLongError struct {
	Units int
	Max   int
}

func (e *TooLongError) app() *apperror.AppError {
	return apperror.New(CodeNoticeTooLong, http.StatusUnprocessableEntity,
		fmt.Sprintf("Thông báo dài %d ký tự, Zalo nhận tối đa %d. Hãy rút gọn mẫu.", e.Units, e.Max))
}

func (e *TooLongError) Error() string { return e.app().Error() }
func (e *TooLongError) Unwrap() error { return e.app() }

// ErrorDetails is the error.details payload: the length and the limit.
func (e *TooLongError) ErrorDetails() any { return TooLongDetails{Units: e.Units, MaxUnits: e.Max} }

// Is makes errors.Is(err, ErrTooLong) hold.
func (e *TooLongError) Is(target error) bool { return target == ErrTooLong }

func errPeriodModelMismatch() *apperror.AppError {
	return apperror.New(CodePeriodModelMismatch, http.StatusUnprocessableEntity,
		"Kỳ thu này không khớp cách tính học phí hiện tại của lớp")
}

func errInvalidModel() *apperror.AppError {
	return apperror.Invalid("invalid model", map[string]string{"model": "must be cycle or per_session"})
}

// Stable error codes of sending a notice into the class's Zalo group. The web
// keys its Vietnamese message and its offer (copy, record a manual send,
// confirm a resend, retry) on these.
const (
	// CodeGroupNotBound: the class has no Zalo group.
	CodeGroupNotBound = "GROUP_NOT_BOUND"
	// CodeZaloNotLinked: the owner has no linked Zalo account.
	CodeZaloNotLinked = "ZALO_NOT_LINKED"
	// CodeZaloLinkExpired: the owner's Zalo link must be redone.
	CodeZaloLinkExpired = "ZALO_LINK_EXPIRED"
	// CodeZaloSlow: restoring the owner's Zalo session took too long; the
	// next try finds it warm. Nothing was recorded.
	CodeZaloSlow = "ZALO_SLOW_TRY_AGAIN"
	// CodeNothingIssued: the cycle has no issued invoice for the class.
	CodeNothingIssued = "NOTHING_ISSUED"
	// CodeMonthNotClosed: the month is not closed yet.
	CodeMonthNotClosed = "MONTH_NOT_CLOSED"
	// CodeSendInProgress: another send of this notice is running.
	CodeSendInProgress = "SEND_IN_PROGRESS"
	// CodeAlreadySent: the notice was sent; details.previous_at is when.
	// Sending again needs resend: true.
	CodeAlreadySent = "ALREADY_SENT"
	// CodeOutcomeUnknown: Zalo may or may not have delivered the last send;
	// the owner checks the group, and sending again needs resend: true.
	CodeOutcomeUnknown = "OUTCOME_UNKNOWN"
	// CodeZaloBusyDMRun: a direct-message run is sending through the owner's
	// account.
	CodeZaloBusyDMRun = "ZALO_BUSY_DM_RUN"
	// CodeZaloBusyGroup: another group send is using the owner's account.
	CodeZaloBusyGroup = "ZALO_BUSY_GROUP"
	// CodeZaloAccountChanged: the owner's Zalo account is not the one the
	// group was picked with; the group must be picked again.
	CodeZaloAccountChanged = "ZALO_ACCOUNT_CHANGED"
	// CodeGroupUnavailable: the group is gone, or the account left it.
	CodeGroupUnavailable = "GROUP_UNAVAILABLE"
	// CodeGroupE2EE: the group is end-to-end encrypted.
	CodeGroupE2EE = "GROUP_E2EE"
	// CodeGroupLocked: only the group's owner and deputies may send.
	CodeGroupLocked = "GROUP_LOCKED"
	// CodeMentionNotAllowed: the account may not mention @All in the group.
	CodeMentionNotAllowed = "MENTION_NOT_ALLOWED"
	// CodeZaloNotDelivered: the send failed before reaching Zalo.
	CodeZaloNotDelivered = "ZALO_NOT_DELIVERED"
)

// SendErrorDetails is the error.details payload of a refused or failed send
// once the notice is rendered: the text, so the owner can copy and paste it,
// and whatever else the code needs.
type SendErrorDetails struct {
	RenderedText string `json:"rendered_text"`
	// RecordID is the row the attempt was recorded as, when one was.
	RecordID *string `json:"record_id,omitempty"`
	// PreviousAt is when the last send finished, for ALREADY_SENT and
	// OUTCOME_UNKNOWN.
	PreviousAt *string `json:"previous_at,omitempty"`
	// Units and MaxUnits are the length and the limit, for NOTICE_TOO_LONG.
	Units    *int `json:"units,omitempty"`
	MaxUnits *int `json:"max_units,omitempty"`
}

// SendError is a send refused or failed after the notice was rendered.
type SendError struct {
	App     *apperror.AppError
	Details SendErrorDetails
}

func (e *SendError) Error() string { return e.App.Error() }
func (e *SendError) Unwrap() error { return e.App }

// ErrorDetails is the error.details payload.
func (e *SendError) ErrorDetails() any { return e.Details }

func conflict(code, message string) *apperror.AppError {
	return apperror.New(code, http.StatusConflict, message)
}

func errGroupNotBound() *apperror.AppError {
	return conflict(CodeGroupNotBound, "Lớp chưa gắn nhóm Zalo. Hãy chọn nhóm trong phần thông tin lớp.")
}

func errZaloNotLinked() *apperror.AppError {
	return conflict(CodeZaloNotLinked, "Chưa liên kết tài khoản Zalo. Hãy liên kết trong hồ sơ trước.")
}

func errZaloLinkExpired() *apperror.AppError {
	return conflict(CodeZaloLinkExpired, "Liên kết Zalo đã hết hạn. Hãy quét mã QR lại trong hồ sơ.")
}

func errZaloSlow() *apperror.AppError {
	return apperror.New(CodeZaloSlow, http.StatusServiceUnavailable,
		"Zalo phản hồi chậm. Hãy thử lại sau vài giây.")
}

func errNothingIssued() *apperror.AppError {
	return conflict(CodeNothingIssued, "Đợt này chưa phát hành hoá đơn nào, chưa có gì để thông báo.")
}

func errMonthNotClosed() *apperror.AppError {
	return conflict(CodeMonthNotClosed, "Tháng này chưa chốt, chưa thể gửi thông báo học phí.")
}

func errSendInProgress() *apperror.AppError {
	return conflict(CodeSendInProgress, "Thông báo này đang được gửi. Hãy đợi kết quả.")
}

func errAlreadySent() *apperror.AppError {
	return conflict(CodeAlreadySent, "Thông báo này đã được gửi vào nhóm. Gửi lại?")
}

func errOutcomeUnknown() *apperror.AppError {
	return conflict(CodeOutcomeUnknown,
		"Chưa rõ thông báo đã tới nhóm hay chưa. Hãy kiểm tra nhóm trước khi gửi lại.")
}

func errZaloBusyDMRun() *apperror.AppError {
	return conflict(CodeZaloBusyDMRun, "Đang gửi tin riêng cho phụ huynh, thử lại sau khi xong.")
}

func errZaloBusyGroup() *apperror.AppError {
	return conflict(CodeZaloBusyGroup, "Đang gửi một thông báo nhóm khác, thử lại sau ít giây.")
}

// sendFailure is the response, and the recorded error_code, of a send that
// did not go out.
func sendFailure(code string) *apperror.AppError {
	switch code {
	case CodeZaloAccountChanged:
		return conflict(code, "Tài khoản Zalo đang liên kết không phải tài khoản đã chọn nhóm. Hãy chọn lại nhóm cho lớp.")
	case CodeGroupUnavailable:
		return conflict(code, "Nhóm Zalo không còn, hoặc tài khoản đã rời nhóm. Hãy chọn lại nhóm cho lớp.")
	case CodeGroupE2EE:
		return conflict(code, "Nhóm Zalo được mã hoá đầu cuối, chưa hỗ trợ gửi tự động.")
	case CodeGroupLocked:
		return conflict(code, "Nhóm chỉ cho trưởng nhóm và phó nhóm gửi tin.")
	case CodeMentionNotAllowed:
		return conflict(code, "Tài khoản của bạn không được nhắc @All trong nhóm này. Hãy bỏ @All khỏi mẫu hoặc gửi tay.")
	case CodeZaloLinkExpired:
		return errZaloLinkExpired()
	case CodeZaloNotLinked:
		return errZaloNotLinked()
	default:
		return conflict(CodeZaloNotDelivered, "Không gửi được thông báo vào nhóm Zalo. Hãy thử lại hoặc gửi tay.")
	}
}

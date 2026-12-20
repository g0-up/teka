package classgroups

import (
	"errors"
	"net/http"

	"github.com/google/uuid"

	"teka/apps/api/internal/shared/apperror"
)

// ErrNoBinding is the repository's "the class has no bound group".
var ErrNoBinding = errors.New("class zalo group not found")

// ErrGroupTaken is the repository's report that another class of the center
// already holds the group (UNIQUE (center_id, group_id)).
var ErrGroupTaken = errors.New("zalo group already bound to another class")

// Stable error codes of the binding API.
const (
	// CodeGroupNotFound: the owner's account is not in the group, or left it.
	CodeGroupNotFound = "GROUP_NOT_FOUND"
	// CodeGroupE2EE: the group is end-to-end encrypted, which sending does not
	// support.
	CodeGroupE2EE = "GROUP_E2EE"
	// CodeGroupBound: another class of this center holds the group. details
	// names it; the owner unbinds it there first.
	CodeGroupBound = "GROUP_BOUND"
	// CodeZaloNotLinked: the owner has no linked Zalo account.
	CodeZaloNotLinked = "ZALO_NOT_LINKED"
	// CodeZaloLinkExpired: Zalo no longer accepts the owner's link.
	CodeZaloLinkExpired = "ZALO_LINK_EXPIRED"
	// CodeZaloTimeout: Zalo did not answer in time; nothing changed.
	CodeZaloTimeout = "ZALO_GROUP_LIST_TIMEOUT"
	// CodeZaloUnavailable: Zalo answered with an error this API cannot act on.
	CodeZaloUnavailable = "ZALO_UNAVAILABLE"
)

// BoundClassDetails is the error.details payload of CodeGroupBound.
type BoundClassDetails struct {
	BoundClass BoundClassRef `json:"bound_class"`
}

// boundError is the 409 for a group another class of the center holds,
// carrying that class in error.details.
type boundError struct {
	app     *apperror.AppError
	details BoundClassDetails
}

func (e *boundError) Error() string     { return e.app.Error() }
func (e *boundError) Unwrap() error     { return e.app }
func (e *boundError) ErrorDetails() any { return e.details }

func errGroupBound(classID uuid.UUID, className string) error {
	return &boundError{
		app: apperror.New(CodeGroupBound, http.StatusConflict,
			"Nhóm này đang gắn với lớp "+className+". Hãy bỏ gắn ở lớp đó trước."),
		details: BoundClassDetails{BoundClass: BoundClassRef{ID: classID, Name: className}},
	}
}

func errGroupNotFound() *apperror.AppError {
	return apperror.New(CodeGroupNotFound, http.StatusUnprocessableEntity,
		"Tài khoản Zalo của bạn không còn trong nhóm này")
}

func errGroupE2EE() *apperror.AppError {
	return apperror.New(CodeGroupE2EE, http.StatusUnprocessableEntity,
		"Nhóm mã hoá đầu cuối, chưa hỗ trợ gửi thông báo")
}

func errZaloNotLinked() *apperror.AppError {
	return apperror.New(CodeZaloNotLinked, http.StatusConflict,
		"Chưa liên kết tài khoản Zalo. Hãy liên kết trong hồ sơ trước.")
}

func errZaloLinkExpired() *apperror.AppError {
	return apperror.New(CodeZaloLinkExpired, http.StatusConflict,
		"Liên kết Zalo đã hết hạn. Hãy quét mã QR lại trong hồ sơ.")
}

func errZaloTimeout() *apperror.AppError {
	return apperror.New(CodeZaloTimeout, http.StatusServiceUnavailable,
		"Zalo phản hồi chậm. Hãy thử lại sau ít phút.")
}

func errZaloUnavailable(cause error) *apperror.AppError {
	e := apperror.New(CodeZaloUnavailable, http.StatusBadGateway,
		"Không liên lạc được với Zalo. Hãy thử lại sau.")
	e.Err = cause
	return e
}

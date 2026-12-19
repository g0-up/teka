package schedulelinks

import (
	"errors"

	"teka/apps/api/internal/shared/apperror"
)

// ErrNoLink is the repository's "no such link": the class has none, or the
// token resolves to no class that may still be shown.
var ErrNoLink = errors.New("schedule link not found")

// errLinkGone is the one answer the public read gives for every token that
// does not open a calendar — unknown, malformed, revoked, rotated away,
// archived, deleted or expired — so a caller cannot tell the cases apart.
func errLinkGone() *apperror.AppError { return apperror.NotFound("schedule link") }

func errClassArchived() *apperror.AppError {
	return apperror.Conflict("Lớp đã lưu trữ nên không thể chia sẻ lịch học")
}

func errClassEnded() *apperror.AppError {
	return apperror.Conflict("Lớp đã kết thúc quá 3 ngày nên không thể chia sẻ lịch học")
}

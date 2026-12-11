package tasks

import (
	"context"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"teka/apps/api/internal/database"
	"teka/apps/api/pkg/kanban"
)

// memberChecker implements kanban.MemberChecker against center_members. It
// queries that table directly rather than going through the centers
// package: "is this a live member of this center" is a narrow, self-
// contained read this package owns the calling side of (CreateTask/
// UpdateTask's assignee validation), and centers exposes no port for it.
type memberChecker struct {
	db *gorm.DB
}

// newMemberChecker builds the GORM-backed kanban.MemberChecker.
func newMemberChecker(db *gorm.DB) *memberChecker {
	return &memberChecker{db: db}
}

var _ kanban.MemberChecker = (*memberChecker)(nil)

// IsMember reports whether actor currently holds a live (not left)
// membership stint in tenant on an active account. A placeholder teacher —
// created by a roster import, not yet claimed — holds a live membership but
// cannot sign in to see a task, so it is not assignable.
func (c *memberChecker) IsMember(ctx context.Context, tenant kanban.TenantID, actor kanban.ActorID) (bool, error) {
	var exists bool
	err := database.FromContext(ctx, c.db).
		Raw(`SELECT EXISTS (
			SELECT 1 FROM center_members cm
			JOIN user_accounts ua ON ua.id = cm.teacher_id AND ua.deleted_at IS NULL AND ua.status = 'active'
			WHERE cm.center_id = ? AND cm.teacher_id = ? AND cm.left_at IS NULL)`,
			uuid.UUID(tenant), uuid.UUID(actor)).
		Scan(&exists).Error
	return exists, err
}

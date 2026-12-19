package schedulelinks

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"teka/apps/api/internal/database"
	"teka/apps/api/internal/features/classes"
	"teka/apps/api/internal/shared/authctx"
)

// Repository is the persistence port for class_schedule_links.
type Repository interface {
	// FindByClass returns the class's link within sc's center, or ErrNoLink.
	FindByClass(ctx context.Context, sc authctx.Scope, classID uuid.UUID) (*Link, error)
	// Upsert stores token as the class's only link, replacing the previous
	// one in the same statement, and returns the stored row.
	Upsert(ctx context.Context, sc authctx.Scope, classID uuid.UUID, token string) (*Link, error)
	// Delete removes the class's link; a class with none is not an error.
	Delete(ctx context.Context, sc authctx.Scope, classID uuid.UUID) error
	// FindLiveByToken resolves a token to its class, or ErrNoLink when the
	// token is unknown or its class is deleted or archived. It takes no
	// scope: the token is the caller's whole credential.
	FindLiveByToken(ctx context.Context, token string) (*SharedClass, error)
}

type gormRepository struct {
	db *gorm.DB
}

// NewRepository builds the GORM-backed repository.
func NewRepository(db *gorm.DB) Repository {
	return &gormRepository{db: db}
}

func (r *gormRepository) FindByClass(ctx context.Context, sc authctx.Scope, classID uuid.UUID) (*Link, error) {
	var link Link
	err := database.FromContext(ctx, r.db).
		Raw(`SELECT class_id, center_id, token, created_by, created_at
		       FROM class_schedule_links
		      WHERE class_id = ? AND center_id = ?`, classID, sc.CenterID).
		Take(&link).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrNoLink
	}
	if err != nil {
		return nil, err
	}
	return &link, nil
}

func (r *gormRepository) Upsert(ctx context.Context, sc authctx.Scope, classID uuid.UUID, token string) (*Link, error) {
	var link Link
	// The composite foreign key refuses a class of another center, so the
	// conflict target can only ever be this center's own row.
	err := database.FromContext(ctx, r.db).
		Raw(`INSERT INTO class_schedule_links (class_id, center_id, token, created_by)
		     VALUES (?, ?, ?, ?)
		     ON CONFLICT (class_id) DO UPDATE
		        SET token = EXCLUDED.token, created_by = EXCLUDED.created_by, created_at = now()
		     RETURNING class_id, center_id, token, created_by, created_at`,
			classID, sc.CenterID, token, sc.TeacherID).
		Take(&link).Error
	if err != nil {
		return nil, err
	}
	return &link, nil
}

func (r *gormRepository) Delete(ctx context.Context, sc authctx.Scope, classID uuid.UUID) error {
	return database.FromContext(ctx, r.db).
		Exec(`DELETE FROM class_schedule_links WHERE class_id = ? AND center_id = ?`, classID, sc.CenterID).
		Error
}

func (r *gormRepository) FindLiveByToken(ctx context.Context, token string) (*SharedClass, error) {
	var shared SharedClass
	err := database.FromContext(ctx, r.db).
		Raw(`SELECT c.id AS class_id, c.teacher_id, c.center_id, c.name AS class_name, c.room,
		            c.start_date, c.end_date, ce.name AS center_name
		       FROM class_schedule_links l
		       JOIN classes c ON c.id = l.class_id AND c.center_id = l.center_id
		       JOIN centers ce ON ce.id = c.center_id
		      WHERE l.token = ?
		        AND c.deleted_at IS NULL
		        AND c.status <> ?
		        AND ce.deleted_at IS NULL`, token, classes.StatusArchived).
		Take(&shared).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrNoLink
	}
	if err != nil {
		return nil, err
	}
	return &shared, nil
}

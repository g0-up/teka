package groupnotice

import (
	"context"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"teka/apps/api/internal/database"
	"teka/apps/api/internal/shared/authctx"
	"teka/apps/api/internal/shared/id"
)

// Repository is the persistence port for group_notice_templates. Every
// method is bound to sc's center. classID nil addresses the center's own
// template, otherwise that class's.
type Repository interface {
	// CenterTemplates returns the center's templates by model; a model
	// with none is absent.
	CenterTemplates(ctx context.Context, sc authctx.Scope) (map[Model]Template, error)
	// Find returns the template stored at one level, or ErrNoTemplate.
	Find(ctx context.Context, sc authctx.Scope, classID *uuid.UUID, m Model) (*Template, error)
	// Upsert stores body as the level's template for m and returns the body
	// it replaced ("" when there was none).
	Upsert(ctx context.Context, sc authctx.Scope, classID *uuid.UUID, m Model, body string, actorID uuid.UUID) (before string, err error)
	// Delete removes the level's template for m and returns its body, or
	// ErrNoTemplate when there was none.
	Delete(ctx context.Context, sc authctx.Scope, classID *uuid.UUID, m Model) (before string, err error)
}

type gormRepository struct {
	db *gorm.DB
}

// NewRepository builds the GORM-backed repository.
func NewRepository(db *gorm.DB) Repository {
	return &gormRepository{db: db}
}

const templateColumns = `id, center_id, class_id, model, body, updated_by, updated_at`

// levelPredicate selects one level's rows: the class_id IS NULL form for the
// center level keeps the partial unique index usable.
func levelPredicate(centerID uuid.UUID, classID *uuid.UUID) (string, []any) {
	if classID == nil {
		return `center_id = ? AND class_id IS NULL`, []any{centerID}
	}
	return `center_id = ? AND class_id = ?`, []any{centerID, *classID}
}

func (r *gormRepository) CenterTemplates(ctx context.Context, sc authctx.Scope) (map[Model]Template, error) {
	var rows []Template
	err := database.FromContext(ctx, r.db).
		Raw(`SELECT `+templateColumns+` FROM group_notice_templates WHERE center_id = ? AND class_id IS NULL`,
			sc.CenterID).
		Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	out := make(map[Model]Template, len(rows))
	for _, row := range rows {
		out[row.Model] = row
	}
	return out, nil
}

func (r *gormRepository) Find(ctx context.Context, sc authctx.Scope, classID *uuid.UUID, m Model) (*Template, error) {
	where, args := levelPredicate(sc.CenterID, classID)
	var rows []Template
	err := database.FromContext(ctx, r.db).
		Raw(`SELECT `+templateColumns+` FROM group_notice_templates WHERE `+where+` AND model = ?`,
			append(args, string(m))...).
		Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, ErrNoTemplate
	}
	return &rows[0], nil
}

func (r *gormRepository) Upsert(ctx context.Context, sc authctx.Scope, classID *uuid.UUID, m Model, body string, actorID uuid.UUID) (string, error) {
	where, args := levelPredicate(sc.CenterID, classID)
	conflict := `(center_id, model) WHERE class_id IS NULL`
	if classID != nil {
		conflict = `(class_id, model) WHERE class_id IS NOT NULL`
	}
	var actor *uuid.UUID
	if actorID != uuid.Nil {
		actor = &actorID
	}
	// The composite foreign key refuses a class of another center, so the
	// conflict target can only be this center's own row. The CTE reads the
	// row as it stood before this statement, for the audit trail.
	params := append(args, string(m))
	params = append(params, id.New(), sc.CenterID, classID, string(m), body, actor)
	var rows []struct{ BeforeBody *string }
	err := database.FromContext(ctx, r.db).
		Raw(`WITH old AS (
		         SELECT body FROM group_notice_templates WHERE `+where+` AND model = ?
		     )
		     INSERT INTO group_notice_templates (id, center_id, class_id, model, body, updated_by)
		     VALUES (?, ?, ?, ?, ?, ?)
		     ON CONFLICT `+conflict+` DO UPDATE
		        SET body = EXCLUDED.body, updated_by = EXCLUDED.updated_by, updated_at = now()
		     RETURNING (SELECT body FROM old) AS before_body`, params...).
		Scan(&rows).Error
	if err != nil {
		return "", err
	}
	if len(rows) == 0 || rows[0].BeforeBody == nil {
		return "", nil
	}
	return *rows[0].BeforeBody, nil
}

func (r *gormRepository) Delete(ctx context.Context, sc authctx.Scope, classID *uuid.UUID, m Model) (string, error) {
	where, args := levelPredicate(sc.CenterID, classID)
	var rows []struct{ Body string }
	err := database.FromContext(ctx, r.db).
		Raw(`DELETE FROM group_notice_templates WHERE `+where+` AND model = ? RETURNING body`,
			append(args, string(m))...).
		Scan(&rows).Error
	if err != nil {
		return "", err
	}
	if len(rows) == 0 {
		return "", ErrNoTemplate
	}
	return rows[0].Body, nil
}

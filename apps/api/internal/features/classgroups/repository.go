package classgroups

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"gorm.io/gorm"

	"teka/apps/api/internal/database"
	"teka/apps/api/internal/shared/authctx"
)

// uniqueGroupConstraint is the index that keeps a group on one class per
// center; a write that loses a race to it reports ErrGroupTaken.
const uniqueGroupConstraint = "uq_class_zalo_groups_center_group"

// Repository is the persistence port for class_zalo_groups. Every method is
// bound to sc's center.
type Repository interface {
	// Get returns the class's binding, or ErrNoBinding.
	Get(ctx context.Context, sc authctx.Scope, classID uuid.UUID) (*Binding, error)
	// Upsert stores b as the class's only binding, replacing the previous
	// one in the same statement, and returns the stored row with the group
	// name it replaced ("" when the class had none). ErrGroupTaken when
	// another class of the center holds the group.
	Upsert(ctx context.Context, sc authctx.Scope, b Binding) (stored *Binding, beforeName string, err error)
	// Delete removes the class's binding and returns it, or ErrNoBinding.
	Delete(ctx context.Context, sc authctx.Scope, classID uuid.UUID) (*Binding, error)
	// BoundClasses returns, keyed by group id, the live class of the center
	// each of groupIDs is bound to. Unbound ids are absent, and so are ids
	// held only by a deleted class.
	BoundClasses(ctx context.Context, sc authctx.Scope, groupIDs []string) (map[string]BoundClass, error)
	// ReleaseFromDeletedClasses frees groupID from a deleted class of the
	// center. A deleted class can no longer be opened to unbind it, so its
	// binding must not keep the group from a live class.
	ReleaseFromDeletedClasses(ctx context.Context, sc authctx.Scope, groupID string) error
	// WithinTx runs fn in a transaction carried on the context, joining the
	// ambient one if any: the methods above called with fn's context share it.
	WithinTx(ctx context.Context, fn func(ctx context.Context) error) error
}

type gormRepository struct {
	db *gorm.DB
}

// NewRepository builds the GORM-backed repository.
func NewRepository(db *gorm.DB) Repository {
	return &gormRepository{db: db}
}

const bindingColumns = `class_id, center_id, group_id, group_name, zalo_uid, picked_by, picked_at`

func (r *gormRepository) Get(ctx context.Context, sc authctx.Scope, classID uuid.UUID) (*Binding, error) {
	var b Binding
	err := database.FromContext(ctx, r.db).
		Raw(`SELECT `+bindingColumns+` FROM class_zalo_groups WHERE class_id = ? AND center_id = ?`,
			classID, sc.CenterID).
		Take(&b).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrNoBinding
	}
	if err != nil {
		return nil, err
	}
	return &b, nil
}

func (r *gormRepository) Upsert(ctx context.Context, sc authctx.Scope, b Binding) (*Binding, string, error) {
	var row struct {
		Binding
		BeforeName *string
	}
	// The composite foreign key refuses a class of another center, so the
	// conflict target can only ever be this center's own row. The CTE reads
	// the row as it stood before this statement, for the audit trail.
	err := database.FromContext(ctx, r.db).
		Raw(`WITH old AS (
		         SELECT group_name FROM class_zalo_groups WHERE class_id = ? AND center_id = ?
		     )
		     INSERT INTO class_zalo_groups (class_id, center_id, group_id, group_name, zalo_uid, picked_by)
		     VALUES (?, ?, ?, ?, ?, ?)
		     ON CONFLICT (class_id) DO UPDATE
		        SET group_id = EXCLUDED.group_id, group_name = EXCLUDED.group_name,
		            zalo_uid = EXCLUDED.zalo_uid, picked_by = EXCLUDED.picked_by, picked_at = now()
		     RETURNING `+bindingColumns+`, (SELECT group_name FROM old) AS before_name`,
			b.ClassID, sc.CenterID,
			b.ClassID, sc.CenterID, b.GroupID, b.GroupName, b.ZaloUID, b.PickedBy).
		Take(&row).Error
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.ConstraintName == uniqueGroupConstraint {
			return nil, "", ErrGroupTaken
		}
		return nil, "", err
	}
	before := ""
	if row.BeforeName != nil {
		before = *row.BeforeName
	}
	return &row.Binding, before, nil
}

func (r *gormRepository) Delete(ctx context.Context, sc authctx.Scope, classID uuid.UUID) (*Binding, error) {
	var b Binding
	err := database.FromContext(ctx, r.db).
		Raw(`DELETE FROM class_zalo_groups WHERE class_id = ? AND center_id = ? RETURNING `+bindingColumns,
			classID, sc.CenterID).
		Take(&b).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrNoBinding
	}
	if err != nil {
		return nil, err
	}
	return &b, nil
}

func (r *gormRepository) BoundClasses(ctx context.Context, sc authctx.Scope, groupIDs []string) (map[string]BoundClass, error) {
	out := make(map[string]BoundClass)
	if len(groupIDs) == 0 {
		return out, nil
	}
	var rows []BoundClass
	err := database.FromContext(ctx, r.db).
		Raw(`SELECT g.group_id, g.class_id, c.name AS class_name
		       FROM class_zalo_groups g
		       JOIN classes c ON c.id = g.class_id AND c.center_id = g.center_id
		      WHERE g.center_id = ? AND g.group_id IN ? AND c.deleted_at IS NULL`, sc.CenterID, groupIDs).
		Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		out[row.GroupID] = row
	}
	return out, nil
}

func (r *gormRepository) ReleaseFromDeletedClasses(ctx context.Context, sc authctx.Scope, groupID string) error {
	return database.FromContext(ctx, r.db).
		Exec(`DELETE FROM class_zalo_groups g
		       USING classes c
		      WHERE g.center_id = ? AND g.group_id = ?
		        AND c.id = g.class_id AND c.center_id = g.center_id
		        AND c.deleted_at IS NOT NULL`, sc.CenterID, groupID).
		Error
}

func (r *gormRepository) WithinTx(ctx context.Context, fn func(ctx context.Context) error) error {
	return database.NewTxManager(r.db).WithinTx(ctx, fn)
}

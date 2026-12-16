package billing

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"teka/apps/api/internal/database"
	"teka/apps/api/internal/shared/authctx"
	"teka/apps/api/internal/shared/id"
)

// ErrDuplicateCatalogName is uq_billing_catalog_items_name: a live item of
// the same center and kind already has the name, case aside.
var ErrDuplicateCatalogName = errors.New("billing catalog name already used")

// CatalogRepository persists the center billing catalog. Every method is
// bound to the caller's center and sees live rows only; the catalog is
// center-wide, so nothing narrows by teacher.
type CatalogRepository interface {
	// ListCatalog returns the live items, of one kind when kind is set,
	// ordered by kind then case-insensitive name.
	ListCatalog(ctx context.Context, sc authctx.Scope, kind string) ([]CatalogItem, error)
	// GetCatalog loads one live item; ErrCatalogItemNotFound when missing.
	GetCatalog(ctx context.Context, sc authctx.Scope, itemID uuid.UUID) (*CatalogItem, error)
	// CreateCatalog inserts item under the caller's center;
	// ErrDuplicateCatalogName on a name clash.
	CreateCatalog(ctx context.Context, sc authctx.Scope, item *CatalogItem) error
	// UpdateCatalog writes the name, default amount and updated_at of a
	// live item; ErrCatalogItemNotFound when missing, ErrDuplicateCatalogName
	// on a name clash.
	UpdateCatalog(ctx context.Context, sc authctx.Scope, item *CatalogItem) error
	// DeleteCatalog stamps deleted_at; ErrCatalogItemNotFound when missing.
	DeleteCatalog(ctx context.Context, sc authctx.Scope, itemID uuid.UUID, at time.Time) error
}

type gormCatalogRepository struct {
	db *gorm.DB
}

// NewCatalogRepository returns the GORM-backed CatalogRepository.
func NewCatalogRepository(db *gorm.DB) CatalogRepository {
	return &gormCatalogRepository{db: db}
}

// liveCatalog scopes a query to the caller's center's non-deleted items.
func (r *gormCatalogRepository) liveCatalog(ctx context.Context, sc authctx.Scope) *gorm.DB {
	return database.FromContext(ctx, r.db).
		Model(&CatalogItem{}).
		Where("billing_catalog_items.center_id = ? AND billing_catalog_items.deleted_at IS NULL", sc.CenterID)
}

func (r *gormCatalogRepository) ListCatalog(ctx context.Context, sc authctx.Scope, kind string) ([]CatalogItem, error) {
	q := r.liveCatalog(ctx, sc)
	if kind != "" {
		q = q.Where("billing_catalog_items.kind = ?", kind)
	}
	items := []CatalogItem{}
	err := q.Order("billing_catalog_items.kind, lower(billing_catalog_items.name), billing_catalog_items.id").
		Find(&items).Error
	return items, err
}

func (r *gormCatalogRepository) GetCatalog(ctx context.Context, sc authctx.Scope, itemID uuid.UUID) (*CatalogItem, error) {
	var item CatalogItem
	err := r.liveCatalog(ctx, sc).Take(&item, "billing_catalog_items.id = ?", itemID).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrCatalogItemNotFound
	}
	if err != nil {
		return nil, err
	}
	return &item, nil
}

func (r *gormCatalogRepository) CreateCatalog(ctx context.Context, sc authctx.Scope, item *CatalogItem) error {
	if item.ID == uuid.Nil {
		item.ID = id.New()
	}
	item.CenterID = sc.CenterID
	return catalogDuplicate(database.FromContext(ctx, r.db).Create(item).Error)
}

func (r *gormCatalogRepository) UpdateCatalog(ctx context.Context, sc authctx.Scope, item *CatalogItem) error {
	res := r.liveCatalog(ctx, sc).
		Where("billing_catalog_items.id = ?", item.ID).
		Updates(map[string]any{
			"name":           item.Name,
			"default_amount": item.DefaultAmount,
			"updated_at":     item.UpdatedAt,
		})
	if err := catalogDuplicate(res.Error); err != nil {
		return err
	}
	if res.RowsAffected == 0 {
		return ErrCatalogItemNotFound
	}
	return nil
}

func (r *gormCatalogRepository) DeleteCatalog(ctx context.Context, sc authctx.Scope, itemID uuid.UUID, at time.Time) error {
	res := r.liveCatalog(ctx, sc).
		Where("billing_catalog_items.id = ?", itemID).
		Updates(map[string]any{"deleted_at": at, "updated_at": at})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ErrCatalogItemNotFound
	}
	return nil
}

func catalogDuplicate(err error) error {
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		return ErrDuplicateCatalogName
	}
	return err
}

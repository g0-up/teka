package billing

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"teka/apps/api/internal/shared/apperror"
	"teka/apps/api/internal/shared/authctx"
)

// Catalog kinds — mirror chk_billing_catalog_items_kind.
const (
	// CatalogOtherCharge is a charge other than tuition (books, uniform…),
	// with a default amount the invoice may override.
	CatalogOtherCharge = "other_charge"
	// CatalogRefundReason is a reason the center accepts for a refund; it
	// carries no amount.
	CatalogRefundReason = "refund_reason"
)

// CatalogNameMaxLen bounds a catalog name in characters, matching the
// VARCHAR(100) column.
const CatalogNameMaxLen = 100

// CodeCatalogNameTaken is the 409 code for a name another live item of the
// same kind in the center already uses, case aside.
const CodeCatalogNameTaken = "CATALOG_NAME_TAKEN"

// ErrCatalogItemNotFound covers a missing, soft-deleted, or other-center
// catalog item; the three are indistinguishable to the caller.
var ErrCatalogItemNotFound = errors.New("billing catalog item not found")

// CatalogItem is one row of billing_catalog_items. Rows that later refer to
// an item keep their own copy of its name, so editing or deleting an item
// never rewrites history.
type CatalogItem struct {
	ID            uuid.UUID  `gorm:"type:uuid;primaryKey"`
	CenterID      uuid.UUID  `gorm:"type:uuid;not null"`
	Kind          string     `gorm:"not null"`
	Name          string     `gorm:"not null"`
	DefaultAmount *int64     `gorm:"column:default_amount"`
	CreatedAt     time.Time  `gorm:"not null"`
	UpdatedAt     time.Time  `gorm:"not null"`
	DeletedAt     *time.Time `gorm:"column:deleted_at"`
}

// TableName pins the GORM table name.
func (CatalogItem) TableName() string { return "billing_catalog_items" }

// CatalogService maintains the center's billing catalog: every billing
// reader may list it, only the center owner may change it.
type CatalogService struct {
	repo CatalogRepository
	now  func() time.Time
}

// NewCatalogService builds the catalog service.
func NewCatalogService(repo CatalogRepository) *CatalogService {
	return &CatalogService{repo: repo, now: time.Now}
}

// List returns the live items of the caller's center, one kind when kind is
// set, ordered by kind then name.
func (s *CatalogService) List(ctx context.Context, sc authctx.Scope, kind string) ([]CatalogItem, error) {
	if kind != "" && !validCatalogKind(kind) {
		return nil, errCatalogKind()
	}
	return s.repo.ListCatalog(ctx, sc, kind)
}

// Create adds an item to the caller's center catalog.
func (s *CatalogService) Create(ctx context.Context, sc authctx.Scope, req CreateCatalogItemRequest) (*CatalogItem, error) {
	if !sc.IsOwner {
		return nil, errCatalogOwnerOnly()
	}
	if !validCatalogKind(req.Kind) {
		return nil, errCatalogKind()
	}
	name, amount, err := normalizeCatalogFields(req.Kind, req.Name, req.DefaultAmount)
	if err != nil {
		return nil, err
	}
	now := s.now()
	item := &CatalogItem{Kind: req.Kind, Name: name, DefaultAmount: amount, CreatedAt: now, UpdatedAt: now}
	if err := s.repo.CreateCatalog(ctx, sc, item); err != nil {
		return nil, mapCatalogWriteErr(err)
	}
	return item, nil
}

// Update renames an item and replaces its default amount. The kind never
// changes: an item that should be the other kind is deleted and re-added.
func (s *CatalogService) Update(ctx context.Context, sc authctx.Scope, itemID uuid.UUID, req UpdateCatalogItemRequest) (*CatalogItem, error) {
	if !sc.IsOwner {
		return nil, errCatalogOwnerOnly()
	}
	item, err := s.repo.GetCatalog(ctx, sc, itemID)
	if err != nil {
		return nil, mapCatalogWriteErr(err)
	}
	name, amount, err := normalizeCatalogFields(item.Kind, req.Name, req.DefaultAmount)
	if err != nil {
		return nil, err
	}
	item.Name, item.DefaultAmount, item.UpdatedAt = name, amount, s.now()
	if err := s.repo.UpdateCatalog(ctx, sc, item); err != nil {
		return nil, mapCatalogWriteErr(err)
	}
	return item, nil
}

// Delete soft-deletes an item; its name becomes free for a new item.
func (s *CatalogService) Delete(ctx context.Context, sc authctx.Scope, itemID uuid.UUID) error {
	if !sc.IsOwner {
		return errCatalogOwnerOnly()
	}
	return mapCatalogWriteErr(s.repo.DeleteCatalog(ctx, sc, itemID, s.now()))
}

func validCatalogKind(kind string) bool {
	return kind == CatalogOtherCharge || kind == CatalogRefundReason
}

// normalizeCatalogFields trims the name and folds inner whitespace runs to a
// single space, so two names differing only by spacing collide on the
// case-insensitive unique index, and checks the amount against the kind: an
// other charge needs a positive default amount, a refund reason has none.
func normalizeCatalogFields(kind, rawName string, amount *int64) (string, *int64, error) {
	fields := map[string]string{}
	name := strings.Join(strings.Fields(rawName), " ")
	switch {
	case name == "":
		fields["name"] = "is required"
	case utf8.RuneCountInString(name) > CatalogNameMaxLen:
		fields["name"] = "must be at most 100 characters"
	}
	switch kind {
	case CatalogOtherCharge:
		if amount == nil {
			fields["default_amount"] = "is required for an other charge"
		} else if *amount <= 0 {
			fields["default_amount"] = "must be greater than 0"
		}
	case CatalogRefundReason:
		if amount != nil {
			fields["default_amount"] = "must be empty for a refund reason"
		}
	}
	if len(fields) > 0 {
		return "", nil, apperror.Invalid("validation failed", fields)
	}
	return name, amount, nil
}

func mapCatalogWriteErr(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, ErrCatalogItemNotFound):
		return apperror.NotFound("billing catalog item")
	case errors.Is(err, ErrDuplicateCatalogName):
		return apperror.New(CodeCatalogNameTaken, http.StatusConflict,
			"another item of this list already uses this name")
	default:
		return err
	}
}

func errCatalogKind() *apperror.AppError {
	return apperror.Invalid("validation failed",
		map[string]string{"kind": "must be one of: other_charge, refund_reason"})
}

func errCatalogOwnerOnly() *apperror.AppError {
	return apperror.Forbidden("only the center owner can change the billing catalog")
}

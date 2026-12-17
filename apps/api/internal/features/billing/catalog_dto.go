package billing

import (
	"time"

	"github.com/google/uuid"
)

// CreateCatalogItemRequest adds an item to the center billing catalog.
// Name is trimmed and inner spaces folded; at most 100 characters.
// DefaultAmount (đồng) is required and above 0 for other_charge, and must
// be omitted or null for refund_reason.
type CreateCatalogItemRequest struct {
	Kind          string `json:"kind" enums:"other_charge,refund_reason" example:"other_charge"`
	Name          string `json:"name" example:"Giáo trình"`
	DefaultAmount *int64 `json:"default_amount" example:"150000"`
}

// UpdateCatalogItemRequest replaces an item's name and default amount; the
// kind is fixed at creation. Same rules as CreateCatalogItemRequest.
type UpdateCatalogItemRequest struct {
	Name          string `json:"name" example:"Giáo trình"`
	DefaultAmount *int64 `json:"default_amount" example:"150000"`
}

// CatalogItemResponse is the public billing catalog item shape.
// DefaultAmount is null for a refund reason.
type CatalogItemResponse struct {
	ID            uuid.UUID `json:"id"`
	Kind          string    `json:"kind" enums:"other_charge,refund_reason"`
	Name          string    `json:"name"`
	DefaultAmount *int64    `json:"default_amount"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

// CatalogItemFromModel maps a CatalogItem to its response shape.
func CatalogItemFromModel(it *CatalogItem) CatalogItemResponse {
	return CatalogItemResponse{
		ID:            it.ID,
		Kind:          it.Kind,
		Name:          it.Name,
		DefaultAmount: it.DefaultAmount,
		CreatedAt:     it.CreatedAt,
		UpdatedAt:     it.UpdatedAt,
	}
}

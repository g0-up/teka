//go:build integration

package billing_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"teka/apps/api/internal/features/billing"
	"teka/apps/api/internal/shared/apperror"
	"teka/apps/api/internal/testutil"
)

func catalogAmount(v int64) *int64 { return &v }

// The catalog is one list per center: every member of the center reads the
// same items, another center sees none of them and cannot touch them, names
// clash case-insensitively within a kind only, and a deleted item frees its
// name while its row stays in the table.
func TestCatalogRepositoryCenterScopingAndNames(t *testing.T) {
	t.Parallel()
	db := testutil.StartPostgres(t)
	ctx := context.Background()
	svc := billing.NewCatalogService(billing.NewCatalogRepository(db))

	owner, _ := testutil.Teacher(t, db)
	_, member := testutil.Teacher(t, db)
	ownerScope := testutil.ScopeFor(t, db, owner.ID)
	testutil.JoinCenter(t, db, member.ID, ownerScope.CenterID)
	memberScope := testutil.ScopeFor(t, db, member.ID)
	strangerAccount, _ := testutil.Teacher(t, db)
	stranger := testutil.ScopeFor(t, db, strangerAccount.ID)
	require.True(t, ownerScope.IsOwner)
	require.False(t, memberScope.IsOwner)
	require.True(t, stranger.IsOwner)

	book, err := svc.Create(ctx, ownerScope, billing.CreateCatalogItemRequest{
		Kind: billing.CatalogOtherCharge, Name: "  Giáo   trình ", DefaultAmount: catalogAmount(150000)})
	require.NoError(t, err)
	require.Equal(t, "Giáo trình", book.Name)
	reason, err := svc.Create(ctx, ownerScope, billing.CreateCatalogItemRequest{
		Kind: billing.CatalogRefundReason, Name: "Giáo trình"})
	require.NoError(t, err, "the same name may exist under the other kind")
	_, err = svc.Create(ctx, ownerScope, billing.CreateCatalogItemRequest{
		Kind: billing.CatalogOtherCharge, Name: "GIÁO TRÌNH", DefaultAmount: catalogAmount(1)})
	require.Equal(t, billing.CodeCatalogNameTaken, apperror.From(err).Code)
	_, err = svc.Create(ctx, ownerScope, billing.CreateCatalogItemRequest{
		Kind: billing.CatalogOtherCharge, Name: "Bảo hiểm", DefaultAmount: catalogAmount(200000)})
	require.NoError(t, err)

	all, err := svc.List(ctx, memberScope, "")
	require.NoError(t, err)
	require.Len(t, all, 3, "a member reads the center's catalog")
	require.Equal(t, []string{"Bảo hiểm", "Giáo trình", "Giáo trình"},
		[]string{all[0].Name, all[1].Name, all[2].Name}, "ordered by kind then name")
	reasons, err := svc.List(ctx, memberScope, billing.CatalogRefundReason)
	require.NoError(t, err)
	require.Len(t, reasons, 1)
	require.Nil(t, reasons[0].DefaultAmount)

	foreign, err := svc.List(ctx, stranger, "")
	require.NoError(t, err)
	require.Empty(t, foreign, "another center sees nothing")
	_, err = svc.Update(ctx, stranger, book.ID, billing.UpdateCatalogItemRequest{Name: "x", DefaultAmount: catalogAmount(1)})
	require.Equal(t, apperror.CodeNotFound, apperror.From(err).Code)
	require.Equal(t, apperror.CodeNotFound, apperror.From(svc.Delete(ctx, stranger, book.ID)).Code)

	_, err = svc.Update(ctx, ownerScope, book.ID, billing.UpdateCatalogItemRequest{Name: "bảo HIỂM", DefaultAmount: catalogAmount(1)})
	require.Equal(t, billing.CodeCatalogNameTaken, apperror.From(err).Code, "a rename into a clash is refused")
	updated, err := svc.Update(ctx, ownerScope, book.ID, billing.UpdateCatalogItemRequest{Name: "Sách", DefaultAmount: catalogAmount(90000)})
	require.NoError(t, err)
	require.Equal(t, int64(90000), *updated.DefaultAmount)
	_, err = svc.Update(ctx, ownerScope, reason.ID, billing.UpdateCatalogItemRequest{Name: "Chuyển lớp"})
	require.NoError(t, err)

	require.NoError(t, svc.Delete(ctx, ownerScope, book.ID))
	require.Equal(t, apperror.CodeNotFound, apperror.From(svc.Delete(ctx, ownerScope, book.ID)).Code)
	_, err = svc.Create(ctx, ownerScope, billing.CreateCatalogItemRequest{
		Kind: billing.CatalogOtherCharge, Name: "sách", DefaultAmount: catalogAmount(80000)})
	require.NoError(t, err, "a deleted name is free again")

	var stored struct {
		Name    string
		Deleted bool
	}
	require.NoError(t, db.Raw(
		`SELECT name, deleted_at IS NOT NULL AS deleted FROM billing_catalog_items WHERE id = ?`, book.ID).
		Scan(&stored).Error)
	require.Equal(t, "Sách", stored.Name)
	require.True(t, stored.Deleted, "delete keeps the row, soft-deleted")

	charges, err := svc.List(ctx, ownerScope, billing.CatalogOtherCharge)
	require.NoError(t, err)
	require.Len(t, charges, 2)
}

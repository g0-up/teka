package centers

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"teka/apps/api/internal/shared/authctx"
)

// directoryRepo satisfies Repository by embedding it: only PhoneDirectory is
// implemented, so any other call would panic loudly rather than pass silently.
type directoryRepo struct {
	Repository
	gotCenterID uuid.UUID
	rows        []PhoneDirectoryRow
	err         error
}

func (r *directoryRepo) PhoneDirectory(_ context.Context, centerID uuid.UUID) ([]PhoneDirectoryRow, error) {
	r.gotCenterID = centerID
	return r.rows, r.err
}

func TestTeacherPhonesKeysOnStorageForm(t *testing.T) {
	t.Parallel()
	teacher, placeholder, former := uuid.New(), uuid.New(), uuid.New()
	repo := &directoryRepo{rows: []PhoneDirectoryRow{
		// The stored side is normalised too, not only the caller's lookup key.
		{TeacherID: teacher, Phone: "+84912345678", Kind: PhoneKindActive},
		{TeacherID: placeholder, Phone: "0987654321", Kind: PhoneKindPlaceholder},
		{TeacherID: former, Phone: "+84911111111", Kind: PhoneKindFormer},
	}}
	svc := NewService(repo, nil, nil)
	scope := authctx.Scope{TeacherID: teacher, CenterID: uuid.New(), IsOwner: true}

	dir, err := svc.TeacherPhones(context.Background(), scope)
	require.NoError(t, err)

	require.Equal(t, scope.CenterID, repo.gotCenterID,
		"the directory must be read for the caller's own center, never one from input")
	require.Equal(t, PhoneEntry{teacher, PhoneKindActive}, dir["+84912345678"])
	require.Equal(t, PhoneEntry{placeholder, PhoneKindPlaceholder}, dir["+84987654321"],
		"a locally-spelled stored phone resolves under its E.164 key")
	require.Equal(t, PhoneEntry{former, PhoneKindFormer}, dir["+84911111111"])
	require.Len(t, dir, 3)
}

func TestTeacherPhonesEmptyCenter(t *testing.T) {
	t.Parallel()
	repo := &directoryRepo{rows: nil}
	svc := NewService(repo, nil, nil)

	dir, err := svc.TeacherPhones(context.Background(), authctx.Scope{CenterID: uuid.New()})
	require.NoError(t, err)
	require.Empty(t, dir)
	require.NotNil(t, dir, "an empty center yields an empty map, not nil")
}

func TestTeacherPhonesSharedPhonePrefersTheLiveAccount(t *testing.T) {
	t.Parallel()
	// uq_users_phone should make this unreachable. If it happens, the import
	// must land on the account that can work the classes, whatever the row
	// order, instead of failing with a 500.
	active, former, placeholder := uuid.New(), uuid.New(), uuid.New()
	for _, rows := range [][]PhoneDirectoryRow{
		{{TeacherID: former, Phone: "0912345678", Kind: PhoneKindFormer},
			{TeacherID: active, Phone: "+84912345678", Kind: PhoneKindActive},
			{TeacherID: placeholder, Phone: "+84912345678", Kind: PhoneKindPlaceholder}},
		{{TeacherID: placeholder, Phone: "+84912345678", Kind: PhoneKindPlaceholder},
			{TeacherID: active, Phone: "+84912345678", Kind: PhoneKindActive},
			{TeacherID: former, Phone: "0912345678", Kind: PhoneKindFormer}},
	} {
		svc := NewService(&directoryRepo{rows: rows}, nil, nil)
		dir, err := svc.TeacherPhones(context.Background(), authctx.Scope{CenterID: uuid.New()})
		require.NoError(t, err)
		require.Equal(t, PhoneEntry{active, PhoneKindActive}, dir["+84912345678"])
	}
}

func TestTeacherPhonesPropagatesRepositoryFailure(t *testing.T) {
	t.Parallel()
	repo := &directoryRepo{err: errors.New("boom")}
	svc := NewService(repo, nil, nil)

	_, err := svc.TeacherPhones(context.Background(), authctx.Scope{CenterID: uuid.New()})
	require.Error(t, err)
}

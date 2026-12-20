package classgroups

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"testing"

	"teka/apps/api/internal/features/zalo"
	"teka/apps/api/internal/shared/apperror"
	"teka/apps/api/internal/shared/authctx"
)

func wantStatus(t *testing.T, err error, status int, code string) {
	t.Helper()
	var app *apperror.AppError
	if !errors.As(err, &app) {
		t.Fatalf("err = %v, want an app error %d %s", err, status, code)
	}
	if app.Status != status || (code != "" && app.Code != code) {
		t.Fatalf("err = %d %s, want %d %s", app.Status, app.Code, status, code)
	}
}

func TestOnlyTheOwnerListsBindsAndUnbinds(t *testing.T) {
	svc, d := newTestService()
	ctx := context.Background()
	sc := d.staff()

	_, err := svc.Candidates(ctx, sc, d.classA)
	wantStatus(t, err, http.StatusForbidden, "")
	_, err = svc.Bind(ctx, sc, d.classA, "g-parents-6a")
	wantStatus(t, err, http.StatusForbidden, "")
	wantStatus(t, svc.Unbind(ctx, sc, d.classA), http.StatusForbidden, "")
	if len(d.repo.bindings) != 0 || len(d.bus.changes()) != 0 {
		t.Fatal("a refused call must change nothing")
	}
}

func TestAClassOfAnotherCenterReadsAsNotFound(t *testing.T) {
	svc, d := newTestService()
	_, err := svc.Bind(context.Background(), d.owner(), d.foreignClass, "g-parents-6a")
	wantStatus(t, err, http.StatusNotFound, "")
	_, err = svc.Get(context.Background(), d.owner(), d.foreignClass)
	wantStatus(t, err, http.StatusNotFound, "")
}

func TestBindStoresTheNameAndUIDFromZaloAndPublishesTheChange(t *testing.T) {
	svc, d := newTestService()
	ctx := context.Background()

	got, err := svc.Bind(ctx, d.owner(), d.classA, "g-parents-6a")
	if err != nil {
		t.Fatal(err)
	}
	if *got.GroupID != "g-parents-6a" || *got.GroupName != "Phụ huynh 6A" || *got.State != StateOK {
		t.Fatalf("response = %+v", got)
	}
	stored := d.repo.bindings[d.classA]
	if stored.ZaloUID != "uid-owner" || *stored.PickedBy != d.ownerID {
		t.Fatalf("stored = %+v", stored)
	}

	d.zalo.groups[0].Name = "Phụ huynh 6A (2026)"
	if _, err := svc.Bind(ctx, d.owner(), d.classA, "g-parents-6a"); err != nil {
		t.Fatalf("rebinding the class's own group refreshes it: %v", err)
	}

	changes := d.bus.changes()
	if len(changes) != 2 {
		t.Fatalf("events = %d, want 2", len(changes))
	}
	first, second := changes[0], changes[1]
	if first.Action != ActionBind || first.BeforeName != "" || first.AfterName != "Phụ huynh 6A" ||
		first.ClassID != d.classA || first.CenterID != d.center || first.ActorID != d.ownerID {
		t.Fatalf("first event = %+v", first)
	}
	if second.BeforeName != "Phụ huynh 6A" || second.AfterName != "Phụ huynh 6A (2026)" {
		t.Fatalf("second event = %+v", second)
	}
}

func TestBindRefusesAGroupAnotherClassHolds(t *testing.T) {
	svc, d := newTestService()
	ctx := context.Background()
	if _, err := svc.Bind(ctx, d.owner(), d.classA, "g-parents-6a"); err != nil {
		t.Fatal(err)
	}

	_, err := svc.Bind(ctx, d.owner(), d.classB, "g-parents-6a")
	wantStatus(t, err, http.StatusConflict, CodeGroupBound)
	var bound *boundError
	if !errors.As(err, &bound) || bound.details.BoundClass.ID != d.classA || bound.details.BoundClass.Name != "Toán 6A" {
		t.Fatalf("details = %+v, want class A", err)
	}

	if err := svc.Unbind(ctx, d.owner(), d.classA); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Bind(ctx, d.owner(), d.classB, "g-parents-6a"); err != nil {
		t.Fatalf("after unbinding there the bind succeeds: %v", err)
	}
}

func TestBindLosingTheRaceNamesTheWinner(t *testing.T) {
	svc, d := newTestService()
	d.repo.takenOnUpsert = &Binding{ClassID: d.classB, CenterID: d.center, GroupID: "g-parents-6a", GroupName: "Phụ huynh 6A"}

	_, err := svc.Bind(context.Background(), d.owner(), d.classA, "g-parents-6a")
	wantStatus(t, err, http.StatusConflict, CodeGroupBound)
	var bound *boundError
	if !errors.As(err, &bound) || bound.details.BoundClass.ID != d.classB {
		t.Fatalf("err = %v, want class B named", err)
	}
	if len(d.bus.changes()) != 0 {
		t.Fatal("a lost bind publishes nothing")
	}
}

func TestBindRefusesEncryptedAndAbsentGroups(t *testing.T) {
	svc, d := newTestService()
	ctx := context.Background()

	_, err := svc.Bind(ctx, d.owner(), d.classA, "g-secret")
	wantStatus(t, err, http.StatusUnprocessableEntity, CodeGroupE2EE)
	_, err = svc.Bind(ctx, d.owner(), d.classA, "g-left-long-ago")
	wantStatus(t, err, http.StatusUnprocessableEntity, CodeGroupNotFound)
	if len(d.repo.bindings) != 0 {
		t.Fatal("nothing may be stored")
	}
}

// A deleted class gives its group up only to a bind that passed every check,
// and in the same transaction as the new binding.
func TestBindReleasesADeletedClassOnlyOnceEveryCheckPassed(t *testing.T) {
	svc, d := newTestService()
	ctx := context.Background()

	d.zalo.err = zalo.ErrLinkExpired
	_, err := svc.Bind(ctx, d.owner(), d.classA, "g-parents-6a")
	wantStatus(t, err, http.StatusConflict, CodeZaloLinkExpired)
	d.zalo.err = nil
	_, err = svc.Bind(ctx, d.owner(), d.classA, "g-left-long-ago")
	wantStatus(t, err, http.StatusUnprocessableEntity, CodeGroupNotFound)
	_, err = svc.Bind(ctx, d.owner(), d.classA, "g-secret")
	wantStatus(t, err, http.StatusUnprocessableEntity, CodeGroupE2EE)
	if released, _ := d.repo.releases(); len(released) != 0 {
		t.Fatalf("a failed bind released %v", released)
	}

	if _, err := svc.Bind(ctx, d.owner(), d.classA, "g-parents-6a"); err != nil {
		t.Fatal(err)
	}
	released, inTx := d.repo.releases()
	if len(released) != 1 || released[0] != "g-parents-6a" || !inTx[0] {
		t.Fatalf("released = %v in tx %v, want g-parents-6a once inside the transaction", released, inTx)
	}
}

func TestZaloFailuresMapOntoStableCodes(t *testing.T) {
	cases := []struct {
		err    error
		status int
		code   string
	}{
		{zalo.ErrNotLinked, http.StatusConflict, CodeZaloNotLinked},
		{zalo.ErrLinkExpired, http.StatusConflict, CodeZaloLinkExpired},
		{zalo.ErrGroupListTimeout, http.StatusServiceUnavailable, CodeZaloTimeout},
		{fmt.Errorf("fetch: %w", context.DeadlineExceeded), http.StatusServiceUnavailable, CodeZaloTimeout},
		{errors.New("zalo said no"), http.StatusBadGateway, CodeZaloUnavailable},
	}
	for _, tc := range cases {
		t.Run(tc.code, func(t *testing.T) {
			svc, d := newTestService()
			d.zalo.err = tc.err
			_, err := svc.Candidates(context.Background(), d.owner(), d.classA)
			wantStatus(t, err, tc.status, tc.code)
			_, err = svc.Bind(context.Background(), d.owner(), d.classA, "g-parents-6a")
			wantStatus(t, err, tc.status, tc.code)
		})
	}
}

func TestCandidatesMarkGroupsHeldElsewhereAndEncryptedOnes(t *testing.T) {
	svc, d := newTestService()
	ctx := context.Background()
	if _, err := svc.Bind(ctx, d.owner(), d.classA, "g-parents-6a"); err != nil {
		t.Fatal(err)
	}

	forB, err := svc.Candidates(ctx, d.owner(), d.classB)
	if err != nil {
		t.Fatal(err)
	}
	if len(forB.Groups) != 3 {
		t.Fatalf("groups = %d, want 3", len(forB.Groups))
	}
	byID := map[string]CandidateGroup{}
	for _, g := range forB.Groups {
		byID[g.GroupID] = g
	}
	if b := byID["g-parents-6a"].BoundClass; b == nil || b.ID != d.classA || b.Name != "Toán 6A" {
		t.Fatalf("bound class = %+v, want class A", b)
	}
	if byID["g-parents-7"].BoundClass != nil || byID["g-parents-7"].DisabledReason != nil {
		t.Fatal("a free group is neither bound nor disabled")
	}
	if r := byID["g-secret"].DisabledReason; r == nil || *r != DisabledReasonE2EE {
		t.Fatalf("disabled reason = %v, want e2ee", r)
	}

	forA, err := svc.Candidates(ctx, d.owner(), d.classA)
	if err != nil {
		t.Fatal(err)
	}
	for _, g := range forA.Groups {
		if g.BoundClass != nil {
			t.Fatalf("the class's own group is not bound elsewhere: %+v", g)
		}
	}
}

func TestGetShowsStaffTheNameOnlyAndTheOwnerTheLinkState(t *testing.T) {
	svc, d := newTestService()
	ctx := context.Background()

	empty, err := svc.Get(ctx, d.staff(), d.classA)
	if err != nil {
		t.Fatal(err)
	}
	if empty.GroupName != nil || empty.PickedAt != nil || empty.GroupID != nil || empty.State != nil {
		t.Fatalf("unbound staff view = %+v", empty)
	}

	if _, err := svc.Bind(ctx, d.owner(), d.classA, "g-parents-6a"); err != nil {
		t.Fatal(err)
	}
	staff, err := svc.Get(ctx, d.staff(), d.classA)
	if err != nil {
		t.Fatal(err)
	}
	if staff.GroupName == nil || *staff.GroupName != "Phụ huynh 6A" || staff.PickedAt == nil ||
		staff.GroupID != nil || staff.State != nil {
		t.Fatalf("staff view = %+v", staff)
	}

	cases := []struct {
		stored string
		err    error
		want   string
	}{
		{"uid-owner", nil, StateOK},
		{"", nil, StateOK},
		{"uid-someone-else", nil, StateAccountChanged},
		{"", zalo.ErrNotLinked, StateNotLinked},
	}
	for _, tc := range cases {
		d.zalo.storedID, d.zalo.err = tc.stored, tc.err
		owner, err := svc.Get(ctx, d.owner(), d.classA)
		if err != nil {
			t.Fatal(err)
		}
		if *owner.State != tc.want || *owner.GroupID != "g-parents-6a" {
			t.Fatalf("stored %q err %v: owner view = %+v, want %s", tc.stored, tc.err, owner, tc.want)
		}
	}
}

func TestUnbindWithoutAGroupLeavesNoTrace(t *testing.T) {
	svc, d := newTestService()
	ctx := context.Background()
	if err := svc.Unbind(ctx, d.owner(), d.classA); err != nil {
		t.Fatal(err)
	}
	if len(d.bus.changes()) != 0 {
		t.Fatal("no event for a class with no group")
	}

	if _, err := svc.Bind(ctx, d.owner(), d.classA, "g-parents-6a"); err != nil {
		t.Fatal(err)
	}
	if err := svc.Unbind(ctx, d.owner(), d.classA); err != nil {
		t.Fatal(err)
	}
	changes := d.bus.changes()
	last := changes[len(changes)-1]
	if last.Action != ActionUnbind || last.BeforeName != "Phụ huynh 6A" || last.AfterName != "" {
		t.Fatalf("unbind event = %+v", last)
	}
}

func TestBindingReadsTheStoredBindingInTheCallersCenter(t *testing.T) {
	svc, d := newTestService()
	ctx := context.Background()
	_, err := svc.Binding(ctx, d.owner(), d.classA)
	if !errors.Is(err, ErrNoBinding) {
		t.Fatalf("err = %v, want ErrNoBinding", err)
	}
	if _, err := svc.Bind(ctx, d.owner(), d.classA, "g-parents-6a"); err != nil {
		t.Fatal(err)
	}

	got, err := svc.Binding(ctx, d.owner(), d.classA)
	if err != nil {
		t.Fatal(err)
	}
	if got.GroupID != "g-parents-6a" || got.ZaloUID != "uid-owner" {
		t.Fatalf("binding = %+v", got)
	}
	other := authctx.Scope{TeacherID: d.ownerID, CenterID: d.otherCenter, IsOwner: true}
	if _, err := svc.Binding(ctx, other, d.classA); !errors.Is(err, ErrNoBinding) {
		t.Fatalf("another center's read = %v, want ErrNoBinding", err)
	}
}

package classgroups

import (
	"context"
	"sync"
	"time"

	"github.com/google/uuid"

	"teka/apps/api/internal/features/classes"
	"teka/apps/api/internal/features/zalo"
	"teka/apps/api/internal/shared/authctx"
	"teka/apps/api/internal/shared/events"
)

// fakeClasses scopes classes by center. Get is the owner's write gate;
// readers lists the non-owner staff GetReadable admits.
type fakeClasses struct {
	byID    map[uuid.UUID]*classes.Class
	readers map[uuid.UUID]bool
}

func (f *fakeClasses) Get(_ context.Context, sc authctx.Scope, classID uuid.UUID) (*classes.Class, error) {
	c, ok := f.byID[classID]
	if !ok || c.CenterID != sc.CenterID {
		return nil, classes.ErrNotFound
	}
	copied := *c
	return &copied, nil
}

func (f *fakeClasses) GetReadable(ctx context.Context, sc authctx.Scope, classID uuid.UUID) (*classes.Class, error) {
	if !sc.IsOwner && !f.readers[sc.TeacherID] {
		return nil, classes.ErrNotFound
	}
	return f.Get(ctx, sc, classID)
}

// fakeRepo is an in-memory Repository keyed by class, with the per-center
// uniqueness of the SQL.
type fakeRepo struct {
	mu       sync.Mutex
	bindings map[uuid.UUID]*Binding
	classes  *fakeClasses
	// takenOnUpsert simulates a concurrent bind winning between the
	// pre-check and the insert.
	takenOnUpsert *Binding
	// released lists the group ids ReleaseFromDeletedClasses was called
	// with, and inTx whether each call ran inside WithinTx.
	released []string
	inTx     []bool
}

type fakeTxKey struct{}

func (f *fakeRepo) Get(_ context.Context, sc authctx.Scope, classID uuid.UUID) (*Binding, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	b, ok := f.bindings[classID]
	if !ok || b.CenterID != sc.CenterID {
		return nil, ErrNoBinding
	}
	copied := *b
	return &copied, nil
}

func (f *fakeRepo) Upsert(_ context.Context, sc authctx.Scope, b Binding) (*Binding, string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.takenOnUpsert != nil {
		f.bindings[f.takenOnUpsert.ClassID] = f.takenOnUpsert
		f.takenOnUpsert = nil
	}
	for classID, other := range f.bindings {
		if classID != b.ClassID && other.CenterID == sc.CenterID && other.GroupID == b.GroupID {
			return nil, "", ErrGroupTaken
		}
	}
	before := ""
	if old, ok := f.bindings[b.ClassID]; ok {
		before = old.GroupName
	}
	b.CenterID = sc.CenterID
	b.PickedAt = time.Now()
	f.bindings[b.ClassID] = &b
	copied := b
	return &copied, before, nil
}

func (f *fakeRepo) Delete(_ context.Context, sc authctx.Scope, classID uuid.UUID) (*Binding, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	b, ok := f.bindings[classID]
	if !ok || b.CenterID != sc.CenterID {
		return nil, ErrNoBinding
	}
	delete(f.bindings, classID)
	return b, nil
}

func (f *fakeRepo) BoundClasses(_ context.Context, sc authctx.Scope, groupIDs []string) (map[string]BoundClass, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := map[string]BoundClass{}
	for _, id := range groupIDs {
		for classID, b := range f.bindings {
			if b.CenterID == sc.CenterID && b.GroupID == id {
				out[id] = BoundClass{GroupID: id, ClassID: classID, ClassName: f.classes.byID[classID].Name}
			}
		}
	}
	return out, nil
}

func (f *fakeRepo) ReleaseFromDeletedClasses(ctx context.Context, _ authctx.Scope, groupID string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.released = append(f.released, groupID)
	f.inTx = append(f.inTx, ctx.Value(fakeTxKey{}) != nil)
	return nil
}

func (f *fakeRepo) WithinTx(ctx context.Context, fn func(ctx context.Context) error) error {
	return fn(context.WithValue(ctx, fakeTxKey{}, true))
}

func (f *fakeRepo) releases() ([]string, []bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.released...), append([]bool(nil), f.inTx...)
}

// fakeZalo answers from a fixed group list for one linked uid.
type fakeZalo struct {
	groups   []zalo.GroupSummary
	uid      string
	storedID string
	err      error
}

func (f *fakeZalo) ListGroups(context.Context, uuid.UUID) ([]zalo.GroupSummary, string, error) {
	if f.err != nil {
		return nil, "", f.err
	}
	return f.groups, f.uid, nil
}

func (f *fakeZalo) GroupForBind(_ context.Context, _ uuid.UUID, groupID string) (zalo.GroupSummary, string, error) {
	if f.err != nil {
		return zalo.GroupSummary{}, "", f.err
	}
	for _, g := range f.groups {
		if g.ID == groupID {
			return g, f.uid, nil
		}
	}
	return zalo.GroupSummary{}, "", zalo.ErrGroupNotMember
}

func (f *fakeZalo) StoredUID(context.Context, uuid.UUID) (string, error) {
	if f.err != nil {
		return "", f.err
	}
	return f.storedID, nil
}

type fakeBus struct {
	mu     sync.Mutex
	events []events.Event
}

func (f *fakeBus) Publish(e events.Event) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.events = append(f.events, e)
}

func (f *fakeBus) changes() []ClassZaloGroupChanged {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]ClassZaloGroupChanged, 0, len(f.events))
	for _, e := range f.events {
		if c, ok := e.(ClassZaloGroupChanged); ok {
			out = append(out, c)
		}
	}
	return out
}

// testDeps is one center with an owner, a staff reader and two classes, plus
// a class of another center.
type testDeps struct {
	center, otherCenter uuid.UUID
	ownerID, staffID    uuid.UUID
	classA, classB      uuid.UUID
	foreignClass        uuid.UUID
	repo                *fakeRepo
	zalo                *fakeZalo
	bus                 *fakeBus
}

func (d *testDeps) owner() authctx.Scope {
	return authctx.Scope{TeacherID: d.ownerID, CenterID: d.center, IsOwner: true}
}

func (d *testDeps) staff() authctx.Scope {
	return authctx.Scope{TeacherID: d.staffID, CenterID: d.center}
}

func newTestService() (*Service, *testDeps) {
	d := &testDeps{
		center: uuid.New(), otherCenter: uuid.New(),
		ownerID: uuid.New(), staffID: uuid.New(),
		classA: uuid.New(), classB: uuid.New(), foreignClass: uuid.New(),
	}
	fc := &fakeClasses{
		byID: map[uuid.UUID]*classes.Class{
			d.classA:       {ID: d.classA, CenterID: d.center, Name: "Toán 6A"},
			d.classB:       {ID: d.classB, CenterID: d.center, Name: "Văn 7"},
			d.foreignClass: {ID: d.foreignClass, CenterID: d.otherCenter, Name: "Anh 8"},
		},
		readers: map[uuid.UUID]bool{d.staffID: true},
	}
	d.repo = &fakeRepo{bindings: map[uuid.UUID]*Binding{}, classes: fc}
	d.zalo = &fakeZalo{
		uid: "uid-owner", storedID: "uid-owner",
		groups: []zalo.GroupSummary{
			{ID: "g-parents-6a", Name: "Phụ huynh 6A", MemberCount: 30, Role: zalo.GroupRoleOwner, MayMentionAll: true},
			{ID: "g-parents-7", Name: "Phụ huynh Văn 7", MemberCount: 25, Role: zalo.GroupRoleMember},
			{ID: "g-secret", Name: "Nhóm kín", MemberCount: 3, Role: zalo.GroupRoleMember, E2EE: true},
		},
	}
	d.bus = &fakeBus{}
	return NewService(d.repo, fc, d.zalo, d.bus), d
}

package classgroups

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/google/uuid"

	"teka/apps/api/internal/features/classes"
	"teka/apps/api/internal/features/zalo"
	"teka/apps/api/internal/shared/apperror"
	"teka/apps/api/internal/shared/authctx"
	"teka/apps/api/internal/shared/events"
)

// ClassReader resolves a class through the caller's scope: Get is the write
// gate, GetReadable the class-staff read gate.
type ClassReader interface {
	Get(ctx context.Context, sc authctx.Scope, classID uuid.UUID) (*classes.Class, error)
	GetReadable(ctx context.Context, sc authctx.Scope, classID uuid.UUID) (*classes.Class, error)
}

// GroupSource is the owner's Zalo account as this feature needs it.
type GroupSource interface {
	ListGroups(ctx context.Context, teacherID uuid.UUID) ([]zalo.GroupSummary, string, error)
	GroupForBind(ctx context.Context, teacherID uuid.UUID, groupID string) (zalo.GroupSummary, string, error)
	StoredUID(ctx context.Context, teacherID uuid.UUID) (string, error)
}

// Publisher is the slice of the event bus the service needs.
type Publisher interface {
	Publish(e events.Event)
}

// Service owns the binding rules: only the owner lists, binds and unbinds;
// within a center a group belongs to one class; what is stored about a group
// comes from Zalo, never from the client.
type Service struct {
	repo    Repository
	classes ClassReader
	zalo    GroupSource
	bus     Publisher
	now     func() time.Time
}

// NewService builds the service. bus may be nil, which drops the audit
// events.
func NewService(repo Repository, classReader ClassReader, zaloSource GroupSource, bus Publisher) *Service {
	return &Service{repo: repo, classes: classReader, zalo: zaloSource, bus: bus, now: time.Now}
}

// Get returns the class's bound group to anyone who may read the class. Staff
// see the name and when it was picked; the owner also sees the group id and
// the state of their link against it. Nothing here contacts Zalo.
func (s *Service) Get(ctx context.Context, sc authctx.Scope, classID uuid.UUID) (*GroupResponse, error) {
	if _, err := s.classes.GetReadable(ctx, sc, classID); err != nil {
		return nil, classError(err)
	}
	binding, err := s.repo.Get(ctx, sc, classID)
	if err != nil && !errors.Is(err, ErrNoBinding) {
		return nil, apperror.Internal(err)
	}
	if !sc.IsOwner {
		return staffResponse(binding), nil
	}
	state, err := s.state(ctx, sc.TeacherID, binding)
	if err != nil {
		return nil, err
	}
	return ownerResponse(binding, state), nil
}

// Binding returns the class's stored binding in sc's center, or
// ErrNoBinding. It is the read other features use, such as the group notice
// sender; it gates nothing, so the caller must already have checked the
// class against sc.
func (s *Service) Binding(ctx context.Context, sc authctx.Scope, classID uuid.UUID) (*Binding, error) {
	return s.repo.Get(ctx, sc, classID)
}

// Candidates lists the groups of the owner's Zalo account for the picker,
// marking those another class of the center holds and those that cannot be
// bound. The list is returned and nothing else: not stored, not logged.
func (s *Service) Candidates(ctx context.Context, sc authctx.Scope, classID uuid.UUID) (*CandidatesResponse, error) {
	if err := s.requireOwnedClass(ctx, sc, classID); err != nil {
		return nil, err
	}
	groups, _, err := s.zalo.ListGroups(ctx, sc.TeacherID)
	if err != nil {
		return nil, zaloError(err)
	}
	ids := make([]string, len(groups))
	for i, g := range groups {
		ids[i] = g.ID
	}
	bound, err := s.repo.BoundClasses(ctx, sc, ids)
	if err != nil {
		return nil, apperror.Internal(err)
	}

	out := &CandidatesResponse{Groups: make([]CandidateGroup, len(groups))}
	for i, g := range groups {
		c := CandidateGroup{
			GroupID:       g.ID,
			Name:          g.Name,
			MemberCount:   g.MemberCount,
			Role:          g.Role,
			Community:     g.Community,
			E2EE:          g.E2EE,
			Locked:        g.Locked,
			MayMentionAll: g.MayMentionAll,
		}
		if holder, ok := bound[g.ID]; ok && holder.ClassID != classID {
			c.BoundClass = &BoundClassRef{ID: holder.ClassID, Name: holder.ClassName}
		}
		if g.E2EE {
			reason := DisabledReasonE2EE
			c.DisabledReason = &reason
		}
		out.Groups[i] = c
	}
	return out, nil
}

// Bind binds groupID to the class. The owner's account must be in the group
// right now; its name and the account's uid are read from Zalo. A group
// another class of the center holds is refused: the owner unbinds it there
// first. Binding the class's own group again refreshes its name and uid.
// A deleted class still holding the group gives it up, but only once every
// check has passed, in the same transaction as the new binding: a bind that
// fails changes nothing.
func (s *Service) Bind(ctx context.Context, sc authctx.Scope, classID uuid.UUID, groupID string) (*GroupResponse, error) {
	if err := s.requireOwnedClass(ctx, sc, classID); err != nil {
		return nil, err
	}
	if err := s.refuseIfBoundElsewhere(ctx, sc, classID, groupID); err != nil {
		return nil, err
	}

	group, uid, err := s.zalo.GroupForBind(ctx, sc.TeacherID, groupID)
	if err != nil {
		return nil, zaloError(err)
	}
	if group.E2EE {
		return nil, errGroupE2EE()
	}

	var stored *Binding
	var before string
	err = s.repo.WithinTx(ctx, func(txCtx context.Context) error {
		if releaseErr := s.repo.ReleaseFromDeletedClasses(txCtx, sc, groupID); releaseErr != nil {
			return releaseErr
		}
		var upsertErr error
		stored, before, upsertErr = s.repo.Upsert(txCtx, sc, Binding{
			ClassID:   classID,
			CenterID:  sc.CenterID,
			GroupID:   groupID,
			GroupName: group.Name,
			ZaloUID:   uid,
			PickedBy:  &sc.TeacherID,
		})
		return upsertErr
	})
	if errors.Is(err, ErrGroupTaken) {
		// Another bind of the same group won the race since the check above.
		if err := s.refuseIfBoundElsewhere(ctx, sc, classID, groupID); err != nil {
			return nil, err
		}
		return nil, apperror.New(CodeGroupBound, http.StatusConflict, "Nhóm này đang gắn với một lớp khác")
	}
	if err != nil {
		return nil, apperror.Internal(err)
	}

	s.publish(ClassZaloGroupChanged{
		OccurredAt: s.now(),
		CenterID:   sc.CenterID,
		ClassID:    classID,
		ActorID:    sc.TeacherID,
		Action:     ActionBind,
		BeforeName: before,
		AfterName:  stored.GroupName,
	})
	return ownerResponse(stored, StateOK), nil
}

// Unbind removes the class's group, freeing it for another class. A class
// with no group succeeds without a trace.
func (s *Service) Unbind(ctx context.Context, sc authctx.Scope, classID uuid.UUID) error {
	if err := s.requireOwnedClass(ctx, sc, classID); err != nil {
		return err
	}
	removed, err := s.repo.Delete(ctx, sc, classID)
	if errors.Is(err, ErrNoBinding) {
		return nil
	}
	if err != nil {
		return apperror.Internal(err)
	}
	s.publish(ClassZaloGroupChanged{
		OccurredAt: s.now(),
		CenterID:   sc.CenterID,
		ClassID:    classID,
		ActorID:    sc.TeacherID,
		Action:     ActionUnbind,
		BeforeName: removed.GroupName,
	})
	return nil
}

func (s *Service) refuseIfBoundElsewhere(ctx context.Context, sc authctx.Scope, classID uuid.UUID, groupID string) error {
	bound, err := s.repo.BoundClasses(ctx, sc, []string{groupID})
	if err != nil {
		return apperror.Internal(err)
	}
	if holder, ok := bound[groupID]; ok && holder.ClassID != classID {
		return errGroupBound(holder.ClassID, holder.ClassName)
	}
	return nil
}

// state compares the owner's stored link with the binding without restoring
// a session. A link that never reported a uid cannot be compared and reads as
// ok; the send checks the live uid anyway.
func (s *Service) state(ctx context.Context, ownerID uuid.UUID, binding *Binding) (string, error) {
	uid, err := s.zalo.StoredUID(ctx, ownerID)
	if errors.Is(err, zalo.ErrNotLinked) {
		return StateNotLinked, nil
	}
	if err != nil {
		return "", apperror.Internal(err)
	}
	if binding != nil && uid != "" && uid != binding.ZaloUID {
		return StateAccountChanged, nil
	}
	return StateOK, nil
}

// requireOwnedClass gates the owner operations and checks the class through
// the caller's scope, so a class of another center reads as not found.
func (s *Service) requireOwnedClass(ctx context.Context, sc authctx.Scope, classID uuid.UUID) error {
	if !sc.IsOwner {
		return apperror.Forbidden("chỉ chủ trung tâm được gắn nhóm Zalo cho lớp")
	}
	if _, err := s.classes.Get(ctx, sc, classID); err != nil {
		return classError(err)
	}
	return nil
}

func (s *Service) publish(e events.Event) {
	if s.bus != nil {
		s.bus.Publish(e)
	}
}

func classError(err error) error {
	if errors.Is(err, classes.ErrNotFound) {
		return apperror.NotFound("class")
	}
	return err
}

// zaloError maps the Zalo service's errors onto the API's codes. The causes
// carry no group names or ids, so an unknown one may be kept for the log.
func zaloError(err error) error {
	switch {
	case errors.Is(err, zalo.ErrNotLinked):
		return errZaloNotLinked()
	case errors.Is(err, zalo.ErrLinkExpired):
		return errZaloLinkExpired()
	case errors.Is(err, zalo.ErrGroupNotMember):
		return errGroupNotFound()
	case errors.Is(err, zalo.ErrGroupListTimeout),
		errors.Is(err, context.DeadlineExceeded),
		errors.Is(err, context.Canceled):
		return errZaloTimeout()
	default:
		return errZaloUnavailable(err)
	}
}

func staffResponse(b *Binding) *GroupResponse {
	if b == nil {
		return &GroupResponse{}
	}
	name, picked := b.GroupName, b.PickedAt
	return &GroupResponse{GroupName: &name, PickedAt: &picked}
}

func ownerResponse(b *Binding, state string) *GroupResponse {
	out := staffResponse(b)
	if b != nil {
		id := b.GroupID
		out.GroupID = &id
	}
	out.State = &state
	return out
}

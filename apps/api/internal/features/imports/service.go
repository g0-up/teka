package imports

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"teka/apps/api/internal/database"
	"teka/apps/api/internal/features/centers"
	"teka/apps/api/internal/features/classes"
	"teka/apps/api/internal/features/contacts"
	"teka/apps/api/internal/features/enrollments"
	"teka/apps/api/internal/features/students"
	"teka/apps/api/internal/shared/apperror"
	"teka/apps/api/internal/shared/authctx"
	"teka/apps/api/internal/shared/events"
	"teka/apps/api/internal/shared/logger"
)

// maxReportedErrors caps the error list in a 422. A garbage workbook can
// produce thousands; an operator cannot act on more than a screenful, and the
// omitted count tells them the list was cut.
const maxReportedErrors = 100

// MemberDirectory is the slice of center membership this feature consumes
// (consumer-defined interface; implemented by *centers.Service). Resolving a
// teacher phone through a directory derived from the caller's own scope is
// what keeps the import inside one center — there is deliberately no
// by-id lookup on this interface. ResolveOwnerAnchor names the caller's
// center owner's rows — the anchor every imported contact and student is
// written under regardless of who runs the import — as a proven
// authctx.OwnerAnchor rather than a hand-built Scope. OpenMembership gives a
// placeholder account created by this import its membership of the
// importing center.
type MemberDirectory interface {
	TeacherPhones(ctx context.Context, scope authctx.Scope) (map[string]centers.PhoneEntry, error)
	ResolveOwnerAnchor(ctx context.Context, sc authctx.Scope) (authctx.OwnerAnchor, error)
	OpenMembership(ctx context.Context, teacherID, centerID uuid.UUID) error
}

// PlaceholderAccounts creates the teacher accounts a workbook names but
// nobody has registered yet (consumer-defined; implemented by
// *teachers.Service). RegisteredPhones is asked only about the phones the
// workbook names that the center directory does not know, so a phone held
// elsewhere is refused instead of duplicated; CreatePlaceholder returns
// teachers.ErrDuplicatePhone when the phone was taken in the meantime.
type PlaceholderAccounts interface {
	RegisteredPhones(ctx context.Context, phones []string) (map[string]bool, error)
	CreatePlaceholder(ctx context.Context, centerID uuid.UUID, phone string) (uuid.UUID, error)
}

// The four interfaces below are the slices of the roster features this one
// drives (consumer-defined, implemented by their *Service types). Contact and
// student writes take a proven authctx.OwnerAnchor — the roster anchors on
// the owner regardless of who runs the import — while class and enrollment
// writes take a plain authctx.Anchor resolved from the workbook's own
// teacher column; dedupe reads take the importing caller's real Scope, so
// they widen the same way the center-wide dedupe already does for that
// caller's own HTTP traffic. This feature reaches no table it does not own
// except through the service that owns it.

// ClassWriter creates classes and their weekly slots, and answers whether
// either already exists — all anchored on the workbook row's own teacher.
type ClassWriter interface {
	FindActiveByName(ctx context.Context, a authctx.Anchor, name string) (*classes.Class, bool, error)
	ScheduleExists(ctx context.Context, a authctx.Anchor, classID uuid.UUID, weekday int16, startTime classes.TimeOfDay, effectiveFrom time.Time) (bool, error)
	CreateAnchored(ctx context.Context, a authctx.Anchor, req classes.CreateClassRequest) (*classes.Class, error)
	AddScheduleAnchored(ctx context.Context, a authctx.Anchor, classID uuid.UUID, startDate time.Time, req classes.ScheduleRequest) (*classes.Schedule, error)
}

// ContactWriter creates parent contacts and resolves them by phone. The
// dedupe read is center-wide under the importing caller's own Scope; the
// write anchors on the proven owner. A blank phone creates a contact with no
// phone, and is never looked up.
type ContactWriter interface {
	FindIDByPhone(ctx context.Context, sc authctx.Scope, phone string) (uuid.UUID, bool, error)
	CreateAnchored(ctx context.Context, a authctx.OwnerAnchor, fullName, phone string) (*contacts.Row, error)
}

// StudentWriter creates students and resolves them by contact, name and note,
// or — for a row with no parent phone — by class, names and note. Same split
// as ContactWriter: center-wide dedupe read under the caller's own Scope,
// write anchored on the proven owner.
type StudentWriter interface {
	FindIDByName(ctx context.Context, sc authctx.Scope, contactID uuid.UUID, fullName string, note *string) (uuid.UUID, bool, error)
	FindInClassByNames(ctx context.Context, sc authctx.Scope, classID uuid.UUID, fullName string, note *string, contactName string) ([]students.ClassMatch, error)
	CreateAnchored(ctx context.Context, a authctx.OwnerAnchor, req students.CreateRequest) (*students.Row, error)
}

// EnrollmentWriter creates enrollments and resolves an existing one — open or
// already ended — anchored on the referenced class's own teacher. actor is
// the importing caller, recorded as the event's acting party even though the
// row itself anchors elsewhere.
type EnrollmentWriter interface {
	FindByStudentAndClassAnchored(ctx context.Context, a authctx.Anchor, studentID, classID uuid.UUID) (*enrollments.Enrollment, bool, error)
	CreateAnchored(ctx context.Context, actor authctx.Scope, a authctx.Anchor, req enrollments.CreateRequest) (*enrollments.Row, error)
}

// Service turns an uploaded workbook into roster rows. It owns no tables of
// its own: it resolves the workbook against the caller's center and then
// drives the classes, contacts, students and enrollments services.
type Service struct {
	members      MemberDirectory
	placeholders PlaceholderAccounts
	classes      ClassWriter
	contacts     ContactWriter
	students     StudentWriter
	enrollments  EnrollmentWriter
	locker       Locker
	tx           database.TxManager
	bus          events.Bus
}

// NewService builds the imports service.
func NewService(
	members MemberDirectory,
	placeholders PlaceholderAccounts,
	classSvc ClassWriter,
	contactSvc ContactWriter,
	studentSvc StudentWriter,
	enrollmentSvc EnrollmentWriter,
	locker Locker,
	tx database.TxManager,
	bus events.Bus,
) *Service {
	return &Service{
		members:      members,
		placeholders: placeholders,
		classes:      classSvc,
		contacts:     contactSvc,
		students:     studentSvc,
		enrollments:  enrollmentSvc,
		locker:       locker,
		tx:           tx,
		bus:          bus,
	}
}

// Template returns the blank workbook the operator fills in.
func (s *Service) Template(_ context.Context, scope authctx.Scope) ([]byte, error) {
	if err := requireImportsRun(scope); err != nil {
		return nil, err
	}
	b, err := BuildTemplate()
	if err != nil {
		return nil, apperror.Internal(err)
	}
	return b, nil
}

// Import parses, resolves and cross-checks a workbook. With dryRun the result
// is a report of what would happen and nothing is written; the check runs the
// same resolution as the real pass, so a clean dry run cannot be followed by a
// resolution failure.
//
// Any invalid row rejects the whole file: a partially imported roster is worse
// than none, because the operator cannot tell which half landed.
func (s *Service) Import(ctx context.Context, scope authctx.Scope, file []byte, dryRun bool) (*Report, error) {
	if err := requireImportsRun(scope); err != nil {
		return nil, err
	}

	// Parsing happens after the owner gate so the endpoint is not a workbook
	// parser a member can drive.
	wb, rowErrs, err := ParseWorkbook(file)
	if err != nil {
		var fe *FileError
		if errors.As(err, &fe) {
			return nil, apperror.BadRequest(fe.Message)
		}
		return nil, apperror.Internal(err)
	}

	centerPhones, err := s.members.TeacherPhones(ctx, scope)
	if err != nil {
		return nil, err
	}
	registered, err := s.registeredElsewhere(ctx, wb, centerPhones)
	if err != nil {
		return nil, err
	}

	// Contacts and students are center data anchored on the owner, so the
	// import resolves the owner up front through centers — the single mint
	// point for authctx.OwnerAnchor outside authctx itself — and writes them
	// under that proven anchor: a granted member's run produces exactly the
	// rows the owner's would.
	ownerAnchor, err := s.members.ResolveOwnerAnchor(ctx, scope)
	if err != nil {
		return nil, err
	}

	plan, resolveErrs := resolve(wb, teacherDirectory{
		center:     centerPhones,
		registered: registered,
		ownerID:    ownerAnchor.TeacherID,
	})
	rowErrs = append(rowErrs, resolveErrs...)
	if len(rowErrs) > 0 {
		return nil, rowErrorsErr(rowErrs)
	}

	// A workbook that parses cleanly but carries no class and no student is a
	// whole-file mistake, not a row defect — most often an untouched template
	// or a workbook whose data sits on the wrong sheet. Reject before
	// opening the transaction so neither the check nor the commit takes the
	// center lock for nothing.
	if len(plan.classes) == 0 && len(plan.students) == 0 {
		return nil, emptyFileErr()
	}

	rep := &Report{Placeholders: []string{}}
	var created createdPlaceholders
	err = s.tx.WithinTx(ctx, func(ctx context.Context) error {
		// Three of the five natural keys have no unique index behind them, so
		// their pre-checks are only sound while nothing else writes this
		// center. The lock is taken for the dry run too: a check whose answer
		// could change under a concurrent import is not a check.
		locked, err := s.locker.TryLockCenter(ctx, scope.CenterID)
		if err != nil {
			return err
		}
		if !locked {
			return apperror.Conflict("một lượt import khác của trung tâm đang chạy; thử lại sau")
		}
		if err := s.locker.SetStatementTimeout(ctx); err != nil {
			return err
		}
		applyErrs, made, err := s.apply(ctx, scope, ownerAnchor, plan, dryRun, rep)
		if err != nil {
			return err
		}
		created = made
		if len(applyErrs) > 0 {
			// Roll back rather than commit a partial roster: an operator who
			// cannot tell which half landed is worse off than one who has to
			// fix the file and retry.
			return rowErrorsErr(applyErrs)
		}
		if dryRun {
			// Nothing was written, but the lookups above ran on the same
			// snapshot the commit would use. Roll back to release the lock
			// immediately instead of holding it until the function returns.
			return errDryRunRollback
		}
		return nil
	})
	switch {
	case errors.Is(err, errDryRunRollback):
	case err != nil:
		return nil, err
	}
	rep.Committed = !dryRun
	s.publishPlaceholders(ctx, scope, ownerAnchor.CenterID, created)
	return rep, nil
}

// registeredElsewhere asks which of the workbook's teacher phones that the
// center directory does not know already belong to an account somewhere. The
// question is bounded by the file's own phones, and resolution only ever turns
// the answer into the center-relative "not in your center" message.
func (s *Service) registeredElsewhere(ctx context.Context, wb *ParsedWorkbook, centerPhones map[string]centers.PhoneEntry) (map[string]bool, error) {
	seen := make(map[string]struct{})
	var unknown []string
	add := func(phone string) {
		if phone == "" {
			return
		}
		if _, ok := centerPhones[phone]; ok {
			return
		}
		if _, dup := seen[phone]; dup {
			return
		}
		seen[phone] = struct{}{}
		unknown = append(unknown, phone)
	}
	for _, r := range wb.Classes {
		add(r.TeacherPhone)
	}
	for _, r := range wb.Students {
		add(r.TeacherPhone)
	}
	if len(unknown) == 0 {
		return map[string]bool{}, nil
	}
	return s.placeholders.RegisteredPhones(ctx, unknown)
}

// publishPlaceholders records each placeholder account the committed import
// created. It runs after the commit, so a rolled-back run never claims an
// account that does not exist.
func (s *Service) publishPlaceholders(ctx context.Context, actor authctx.Scope, centerID uuid.UUID, created createdPlaceholders) {
	if s.bus == nil || len(created) == 0 {
		return
	}
	now := time.Now().UTC()
	for _, p := range created {
		s.bus.Publish(PlaceholderCreated{
			OccurredAt:  now,
			CenterID:    centerID,
			ActorID:     actor.TeacherID,
			TeacherID:   p.teacherID,
			PhoneMasked: maskPhone(p.phone),
		})
	}
	logger.FromContext(ctx).Info("roster import created placeholder teachers",
		"center_id", centerID, "count", len(created))
}

// errDryRunRollback unwinds the transaction after a successful dry run. The
// dry run performs every lookup and no write, so there is nothing to keep —
// rolling back releases the center lock at once.
var errDryRunRollback = errors.New("imports: dry run complete")

// requireImportsRun gates every import route: assigning a class to a teacher
// is center administration, so members import only when granted imports.run.
func requireImportsRun(scope authctx.Scope) error {
	if !scope.Has(authctx.PermImportsRun) {
		return apperror.Forbidden("bạn không có quyền import dữ liệu")
	}
	return nil
}

// rowErrorsErr packages row defects as a 422 whose details half carries the
// list. Fields cannot express it: the operator needs sheet, line and column
// per defect, not one message per field name.
func rowErrorsErr(errs []RowError) error {
	payload := ErrorsPayload{Errors: errs}
	if len(errs) > maxReportedErrors {
		payload.Errors = errs[:maxReportedErrors]
		payload.Truncated = len(errs) - maxReportedErrors
	}
	return &RowErrorsError{
		AppError: apperror.Invalid("file có dòng không hợp lệ", nil),
		Payload:  payload,
	}
}

// RowErrorsError carries the row-defect list from the service to the handler,
// which unwraps it into the envelope's details field.
type RowErrorsError struct {
	*apperror.AppError
	Payload ErrorsPayload
}

// Unwrap exposes the embedded AppError to errors.As. Without it the promoted
// AppError.Unwrap would return its nil cause, the chain would end, and
// apperror.From would fall back to a 500 for what is a 422.
func (e *RowErrorsError) Unwrap() error { return e.AppError }

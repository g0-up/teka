package groupnotice

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"gorm.io/gorm"

	"teka/apps/api/internal/database"
	"teka/apps/api/internal/shared/authctx"
)

// Channels of a class_group_notices row.
const (
	ChannelZaloGroup  = "zalo_group"
	ChannelZaloManual = "zalo_manual"
)

// Statuses of a class_group_notices row. Failed is only a send proven not
// delivered; one Zalo may have delivered is unknown.
const (
	StatusSending = "sending"
	StatusSent    = "sent"
	StatusFailed  = "failed"
	StatusUnknown = "unknown"
)

// ErrSendInProgress is the repository's report that the class already has a
// sending row for the notice (uq_class_group_notices_one_sending).
var ErrSendInProgress = errors.New("group notice send already in progress")

// SendRecord is one class_group_notices row: one send of a notice into the
// class's group, or the owner's record of having pasted it by hand.
type SendRecord struct {
	ID              uuid.UUID
	CenterID        uuid.UUID
	ClassID         uuid.UUID
	BillingPeriodID uuid.UUID
	NoticeKey       string
	GroupID         string
	GroupName       string
	ZaloUID         *string
	Channel         string
	Status          string
	TemplateBody    string
	RenderedText    string
	ProviderMsgID   *string
	ErrorCode       *string
	SentBy          *uuid.UUID
	CreatedAt       time.Time
	FinishedAt      *time.Time
	// SenderName is the sender's name, read with the history only.
	SenderName *string `gorm:"-:migration"`
}

// TableName pins the table name.
func (SendRecord) TableName() string { return "class_group_notices" }

// SendState is what the class's rows for one notice say about sending it
// again: whether a send is running, and the finished row of the latest
// attempt. Attempts are ordered by when they started, so a manual record
// answers a send whose outcome a reconcile turned unknown only later.
type SendState struct {
	Sending      bool
	LastFinished *SendRecord
}

// SendRepository is the persistence port for class_group_notices. Every
// scoped method is bound to sc's center.
type SendRepository interface {
	// MarkStale turns the class's sending rows for key created more than
	// olderThan ago into unknown, returning how many changed.
	MarkStale(ctx context.Context, sc authctx.Scope, classID uuid.UUID, key string, olderThan time.Duration) (int64, error)
	// State reads the class's rows for key.
	State(ctx context.Context, sc authctx.Scope, classID uuid.UUID, key string) (SendState, error)
	// Insert stores rec, setting its CreatedAt and, for a finished row,
	// FinishedAt. A second sending row for the class and key is
	// ErrSendInProgress.
	Insert(ctx context.Context, sc authctx.Scope, rec *SendRecord) error
	// Finish moves a sending row to its final status.
	Finish(ctx context.Context, sc authctx.Scope, id uuid.UUID, status string, providerMsgID, errorCode *string) error
	// History lists the class's rows for key, newest first, with the
	// sender's name.
	History(ctx context.Context, sc authctx.Scope, classID uuid.UUID, key string) ([]SendRecord, error)
	// MarkAbandoned turns every sending row into unknown, in every center.
	MarkAbandoned(ctx context.Context) (int64, error)
}

type gormSendRepository struct {
	db *gorm.DB
}

// NewSendRepository builds the GORM-backed send repository.
func NewSendRepository(db *gorm.DB) SendRepository {
	return &gormSendRepository{db: db}
}

const sendColumns = `id, center_id, class_id, billing_period_id, notice_key, group_id, group_name,
	zalo_uid, channel, status, template_body, rendered_text, provider_msg_id, error_code, sent_by,
	created_at, finished_at`

func (r *gormSendRepository) MarkStale(ctx context.Context, sc authctx.Scope, classID uuid.UUID, key string, olderThan time.Duration) (int64, error) {
	res := database.FromContext(ctx, r.db).Exec(
		`UPDATE class_group_notices SET status = ?, finished_at = now()
		 WHERE center_id = ? AND class_id = ? AND notice_key = ? AND status = ?
		   AND created_at < now() - make_interval(secs => ?)`,
		StatusUnknown, sc.CenterID, classID, key, StatusSending, olderThan.Seconds())
	return res.RowsAffected, res.Error
}

func (r *gormSendRepository) State(ctx context.Context, sc authctx.Scope, classID uuid.UUID, key string) (SendState, error) {
	db := database.FromContext(ctx, r.db)
	var sending int64
	if err := db.Raw(
		`SELECT count(*) FROM class_group_notices
		 WHERE center_id = ? AND class_id = ? AND notice_key = ? AND status = ?`,
		sc.CenterID, classID, key, StatusSending).Scan(&sending).Error; err != nil {
		return SendState{}, err
	}
	var rows []SendRecord
	if err := db.Raw(
		`SELECT `+sendColumns+` FROM class_group_notices
		 WHERE center_id = ? AND class_id = ? AND notice_key = ? AND status <> ?
		 ORDER BY created_at DESC, id DESC LIMIT 1`,
		sc.CenterID, classID, key, StatusSending).Scan(&rows).Error; err != nil {
		return SendState{}, err
	}
	state := SendState{Sending: sending > 0}
	if len(rows) > 0 {
		state.LastFinished = &rows[0]
	}
	return state, nil
}

func (r *gormSendRepository) Insert(ctx context.Context, sc authctx.Scope, rec *SendRecord) error {
	rec.CenterID = sc.CenterID
	var stamps struct {
		CreatedAt  time.Time
		FinishedAt *time.Time
	}
	err := database.FromContext(ctx, r.db).Raw(
		`INSERT INTO class_group_notices (`+sendColumns+`)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, now(), CASE WHEN ? = ? THEN NULL ELSE now() END)
		 RETURNING created_at, finished_at`,
		rec.ID, rec.CenterID, rec.ClassID, rec.BillingPeriodID, rec.NoticeKey, rec.GroupID, rec.GroupName,
		rec.ZaloUID, rec.Channel, rec.Status, rec.TemplateBody, rec.RenderedText, rec.ProviderMsgID,
		rec.ErrorCode, rec.SentBy, rec.Status, StatusSending).
		Scan(&stamps).Error
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.ConstraintName == "uq_class_group_notices_one_sending" {
			return ErrSendInProgress
		}
		return err
	}
	rec.CreatedAt = stamps.CreatedAt
	rec.FinishedAt = stamps.FinishedAt
	return nil
}

func (r *gormSendRepository) Finish(ctx context.Context, sc authctx.Scope, id uuid.UUID, status string, providerMsgID, errorCode *string) error {
	finishFrom := func(from string) *gorm.DB {
		return database.FromContext(ctx, r.db).Exec(
			`UPDATE class_group_notices
			 SET status = ?, provider_msg_id = ?, error_code = ?, finished_at = now()
			 WHERE id = ? AND center_id = ? AND status = ?`,
			status, providerMsgID, errorCode, id, sc.CenterID, from)
	}
	res := finishFrom(StatusSending)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected > 0 {
		return nil
	}
	// A lazy reconcile in another request already called it unknown. The
	// outcome known here is better than that guess.
	res = finishFrom(StatusUnknown)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

func (r *gormSendRepository) History(ctx context.Context, sc authctx.Scope, classID uuid.UUID, key string) ([]SendRecord, error) {
	var rows []SendRecord
	err := database.FromContext(ctx, r.db).Raw(
		`SELECT n.id, n.center_id, n.class_id, n.billing_period_id, n.notice_key, n.group_id,
		        n.group_name, n.zalo_uid, n.channel, n.status, n.template_body, n.rendered_text,
		        n.provider_msg_id, n.error_code, n.sent_by, n.created_at, n.finished_at,
		        t.full_name AS sender_name
		 FROM class_group_notices n
		 LEFT JOIN teachers t ON t.id = n.sent_by
		 WHERE n.center_id = ? AND n.class_id = ? AND n.notice_key = ?
		 ORDER BY n.created_at DESC, n.id DESC`,
		sc.CenterID, classID, key).Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	return rows, nil
}

// MarkAbandoned runs at boot, before any request: with a single API
// instance, a row still sending belongs to a process that is gone. It spans
// every center because a crash does; each row keeps its own center.
func (r *gormSendRepository) MarkAbandoned(ctx context.Context) (int64, error) {
	res := database.FromContext(ctx, r.db).Exec(
		`UPDATE class_group_notices SET status = ?, finished_at = now() WHERE status = ?`,
		StatusUnknown, StatusSending)
	return res.RowsAffected, res.Error
}

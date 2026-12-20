package groupnotice

import (
	"time"

	"github.com/google/uuid"
)

// TemplateRequest is the payload that saves a template. A blank or invalid
// body answers 422 TEMPLATE_INVALID with every problem. The binding bound
// sits well above MaxNoticeUnits: a pasted wall of text is refused before it
// is parsed, while an over-long draft still gets its problems listed.
type TemplateRequest struct {
	Body string `json:"body" binding:"max=10000" maxLength:"10000"`
}

// StoredTemplate is a template stored at one level.
type StoredTemplate struct {
	Body      string     `json:"body"`
	UpdatedAt time.Time  `json:"updated_at"`
	UpdatedBy *uuid.UUID `json:"updated_by"`
}

// ModelTemplates is the center level of one model: its stored template
// (null when the system default applies), the default, and the variables.
type ModelTemplates struct {
	Model    Model           `json:"model" enums:"cycle,per_session"`
	Template *StoredTemplate `json:"template"`
	Default  string          `json:"default"`
	Catalog  []Variable      `json:"catalog"`
}

// CenterTemplatesResponse is the center's group notice settings. max_units
// is the length limit in UTF-16 code units, shown as "ký tự".
type CenterTemplatesResponse struct {
	MaxUnits      int            `json:"max_units"`
	MonthlyDueDay *int           `json:"monthly_due_day"`
	Cycle         ModelTemplates `json:"cycle"`
	PerSession    ModelTemplates `json:"per_session"`
}

// ClassTemplateResponse is the template that applies to a class: the one
// for its current billing model, from the class (level class), else the
// center (center), else the system default (system).
type ClassTemplateResponse struct {
	ClassID  uuid.UUID       `json:"class_id"`
	Model    Model           `json:"model" enums:"cycle,per_session"`
	Level    string          `json:"level" enums:"class,center,system"`
	Body     string          `json:"body"`
	Stored   *StoredTemplate `json:"stored"`
	MaxUnits int             `json:"max_units"`
	Catalog  []Variable      `json:"catalog"`
}

// PreviewRequest renders body, or the class's effective template when body
// is absent, against period_id, or the class's latest period when absent.
type PreviewRequest struct {
	Body     *string    `json:"body" binding:"omitempty,max=10000" maxLength:"10000"`
	PeriodID *uuid.UUID `json:"period_id"`
}

// MentionView is an @All mention of the preview text, in UTF-16 code units.
type MentionView struct {
	Pos int `json:"pos"`
	Len int `json:"len"`
}

// PreviewPeriod names the period a preview was rendered for.
type PreviewPeriod struct {
	ID     uuid.UUID `json:"id"`
	Kind   string    `json:"kind" enums:"cycle,month"`
	Label  string    `json:"label"`
	Issued bool      `json:"issued"`
	Closed bool      `json:"closed"`
}

// PreviewResponse is a rendered notice. period is null when the class has
// no period yet: the period variables are then empty and their lines
// dropped. problems lists the template's problems (text is "" when one stops
// the render) and a too_long entry when the text is over max_units.
type PreviewResponse struct {
	Text     string         `json:"text"`
	Units    int            `json:"units"`
	MaxUnits int            `json:"max_units"`
	Mentions []MentionView  `json:"mentions"`
	Dropped  []DroppedLine  `json:"dropped"`
	Problems []Problem      `json:"problems"`
	Model    Model          `json:"model" enums:"cycle,per_session"`
	Level    string         `json:"level,omitempty" enums:"class,center,system"`
	Period   *PreviewPeriod `json:"period"`
}

// SendRequest sends the class's notice for period_id into its Zalo group.
// resend confirms sending again after a send that went out (ALREADY_SENT) or
// may have (OUTCOME_UNKNOWN).
type SendRequest struct {
	PeriodID uuid.UUID `json:"period_id" binding:"required"`
	Resend   bool      `json:"resend"`
}

// ManualSendRequest records that the owner pasted the notice for period_id
// into the group by hand.
type ManualSendRequest struct {
	PeriodID uuid.UUID `json:"period_id" binding:"required"`
}

// NoticeRecord is one send of a class's notice, or the owner's record of a
// manual one. error_code is set for a failed send only. finished_at is null
// while sending.
type NoticeRecord struct {
	ID           uuid.UUID  `json:"id"`
	PeriodID     uuid.UUID  `json:"period_id"`
	NoticeKey    string     `json:"notice_key"`
	Channel      string     `json:"channel" enums:"zalo_group,zalo_manual"`
	Status       string     `json:"status" enums:"sending,sent,failed,unknown"`
	ErrorCode    *string    `json:"error_code"`
	GroupName    string     `json:"group_name"`
	RenderedText string     `json:"rendered_text"`
	SentBy       *uuid.UUID `json:"sent_by"`
	SentByName   *string    `json:"sent_by_name"`
	CreatedAt    time.Time  `json:"created_at"`
	FinishedAt   *time.Time `json:"finished_at"`
}

// NoticeHistory is every send of the class's notice about one period,
// newest first. Two teacher periods of one month share one notice_key, so
// their sends are listed together.
type NoticeHistory struct {
	NoticeKey string         `json:"notice_key"`
	Records   []NoticeRecord `json:"records"`
}

func noticeRecord(r SendRecord) NoticeRecord {
	return NoticeRecord{
		ID:           r.ID,
		PeriodID:     r.BillingPeriodID,
		NoticeKey:    r.NoticeKey,
		Channel:      r.Channel,
		Status:       r.Status,
		ErrorCode:    r.ErrorCode,
		GroupName:    r.GroupName,
		RenderedText: r.RenderedText,
		SentBy:       r.SentBy,
		SentByName:   r.SenderName,
		CreatedAt:    r.CreatedAt,
		FinishedAt:   r.FinishedAt,
	}
}

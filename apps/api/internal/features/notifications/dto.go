package notifications

import (
	"time"

	"github.com/google/uuid"

	"teka/apps/api/internal/shared/authctx"
)

// bulkSendPurposeValues accepts both the singular "statement" spelling and
// the database's own plural "statements" spelling in the request body — see
// normalizePurpose for where the singular form is mapped onto
// PurposeStatements before it reaches the service layer. The database's
// purpose CHECK constraint only ever accepts the plural form
// (docs/schema_design.sql:440-441); "statement" never reaches SQL.
const purposeStatementSingular = "statement"

// normalizePurpose maps a request's purpose spelling onto the Go/DB
// constant. Called only after binding's oneof tag has already rejected any
// value that is not one of the three accepted spellings.
func normalizePurpose(raw string) string {
	if raw == purposeStatementSingular {
		return PurposeStatements
	}
	return raw
}

// BulkSendRequest is the POST .../notifications/bulk body. Purpose accepts
// both "statement" and "statements" for the plural DB value — see
// normalizePurpose. Channel is optional; an empty value falls back to
// cfg.Notifications.DefaultChannel. ClassID switches the send onto the
// class-scoped dimension: class statement copies for one class's active
// enrollments instead of the period's family statements.
type BulkSendRequest struct {
	Purpose string     `json:"purpose" binding:"required,oneof=statement statements reminder"`
	Channel string     `json:"channel" binding:"omitempty,oneof=zalo_manual zalo_zns sms zalo_personal"`
	ClassID *uuid.UUID `json:"class_id"`
	// ContactIDs narrows a class cycle send to these contacts, intersected
	// with the cycle's own targets: ids that are not a target are ignored.
	// Sending one invoice's notice passes its contact here. Refused on any
	// other period.
	ContactIDs []uuid.UUID `json:"contact_ids" binding:"omitempty,max=500"`
}

// BulkSendRow is one contact's queued notification, with everything a
// teacher needs to copy and send it by hand under zalo_manual: the rendered
// text (never persisted — see model.go).
// Phone follows the one phone rule (Scope.PhoneVisible): a class sender
// without contacts.view_all still gets the message but a null phone.
type BulkSendRow struct {
	NotificationID uuid.UUID `json:"notification_id"`
	ContactID      uuid.UUID `json:"contact_id"`
	ContactName    string    `json:"contact_name"`
	Phone          *string   `json:"phone"`
	Channel        string    `json:"channel"`
	Purpose        string    `json:"purpose"`
	Status         string    `json:"status"`
	MessageText    string    `json:"message_text"`
	// URL is deprecated and always "": messages no longer carry a statement
	// link. Kept for one release so a tab still running the previous web
	// build (which requires the field) parses the response instead of
	// failing after the send already went out.
	URL       string `json:"url"`
	Collapsed bool   `json:"collapsed"`
}

// BulkSendResponse is the result of one bulk send call.
type BulkSendResponse struct {
	QueuedCount int `json:"queued_count"`
	// SkippedPaidCount counts families left out because they have nothing
	// left to pay: a reminder target fully paid, or (under either purpose)
	// a family owing only on earlier periods that paid it off while the send
	// was running.
	SkippedPaidCount int `json:"skipped_paid_count"`
	CollapsedCount   int `json:"collapsed_count"`
	// RunID names the background run auto-sending this call's zalo_personal
	// rows; poll GET .../notifications/run for its progress. Null when
	// nothing is being auto-sent — the copy-paste channels, or a personal
	// send whose every contact was unmapped.
	RunID *uuid.UUID `json:"run_id"`
	// PersonalQueuedCount and FallbackManualCount split a zalo_personal
	// send's rows: mapped contacts the run delivers itself vs unmapped
	// contacts left in BulkText for the teacher to copy-paste. Both zero for
	// other channels.
	PersonalQueuedCount int `json:"personal_queued_count"`
	FallbackManualCount int `json:"fallback_manual_count"`
	// BulkText joins every copy-paste row's message, separated by a blank
	// line, so a teacher can copy once when pasting into a broadcast tool
	// instead of copying each contact's message individually. Rows a
	// zalo_personal run delivers itself are excluded.
	BulkText string        `json:"bulk_text"`
	Rows     []BulkSendRow `json:"rows"`
	// OverlapWarning is set when the other statement dimension already sent
	// this period — a family send after a class copy went out, or a class send
	// after a family one. Purely informational: parents may receive both, but
	// nothing is blocked.
	OverlapWarning *string `json:"overlap_warning,omitempty"`
}

// RunSnapshotResponse is the GET .../notifications/run body: the period's
// latest zalo_personal run with its progress derived by counting the run's
// rows. The zero value — Active false, RunID nil — means the period has never
// had a run, which is an ordinary answer here, not a 404.
type RunSnapshotResponse struct {
	Active  bool       `json:"active"`
	RunID   *uuid.UUID `json:"run_id"`
	Status  string     `json:"status,omitempty"`
	Purpose string     `json:"purpose,omitempty"`
	Total   int        `json:"total"`
	Sent    int        `json:"sent"`
	Failed  int        `json:"failed"`
}

// MarkSentRequest is the POST /notifications/mark-sent body.
type MarkSentRequest struct {
	IDs []uuid.UUID `json:"ids" binding:"required,min=1,dive"`
}

// NotificationResponse is one ledger row's wire shape for
// GET .../notifications. There is no message_text field: the text is never
// persisted (see model.go), so a past send's text cannot be replayed here —
// only its delivery bookkeeping can.
type NotificationResponse struct {
	ID          uuid.UUID `json:"id"`
	ContactID   uuid.UUID `json:"contact_id"`
	ContactName string    `json:"contact_name"`
	// Phone is null unless the caller may see the contact's phone (owner or
	// contacts.view_all, which reports oversight implies).
	Phone   *string `json:"phone"`
	Channel string  `json:"channel"`
	Purpose string  `json:"purpose"`
	Status  string  `json:"status"`
	// ErrorMessage is a failed row's teacher-facing reason — the ledger is
	// the only place a teacher can learn why a row was not delivered.
	ErrorMessage *string `json:"error_message,omitempty"`
	// RunID pins the row to the paced run that sent it, letting a client
	// show a run's failures without adopting older runs' rows.
	RunID     *uuid.UUID `json:"run_id,omitempty"`
	SentAt    *time.Time `json:"sent_at"`
	CreatedAt time.Time  `json:"created_at"`
}

// SendPreviewContact is one contact of a pre-send preview bucket.
type SendPreviewContact struct {
	ContactID   uuid.UUID `json:"contact_id"`
	ContactName string    `json:"contact_name"`
}

// SendPreviewResponse is the server-computed pre-send preview: the exact
// zalo_personal buckets a bulk send on the period would produce right now.
// Buckets come from the FULL target set intersected with the caller's live
// Zalo friend list, so the numbers hold past any roster page cap.
type SendPreviewResponse struct {
	// AutoSend: mapped contacts who are friends of the caller's Zalo account
	// — these rows would queue into a paced background run.
	AutoSend []SendPreviewContact `json:"auto_send"`
	// MappedNotFriend: mapped, but the caller's account is not their friend —
	// the DM may not reach them; they still queue as personal rows.
	MappedNotFriend []SendPreviewContact `json:"mapped_not_friend"`
	// Unmapped: no Zalo mapping — these rows would fall back to the manual
	// copy-paste channel.
	Unmapped []SendPreviewContact `json:"unmapped"`
	// MaxRunSize is the server's cap on one run's auto-send count, so the
	// client can warn about an oversized send before submitting it.
	MaxRunSize int `json:"max_run_size"`
	// OverlapWarning mirrors BulkSendResponse.OverlapWarning: the other
	// statement dimension already sent this period, so a send now may reach
	// parents twice. Informational only.
	OverlapWarning *string `json:"overlap_warning,omitempty"`
}

// NoticePreviewResponse is the GET /invoices/{id}/notice-preview body: the
// class cycle notice the invoice's contact would receive now, built from this
// invoice (even while it is a draft) and the contact's other billed invoices
// of the cycle. Nothing is written.
type NoticePreviewResponse struct {
	InvoiceID uuid.UUID `json:"invoice_id"`
	PeriodID  uuid.UUID `json:"period_id"`
	ClassID   uuid.UUID `json:"class_id"`
	ContactID uuid.UUID `json:"contact_id"`
	// InvoiceStatus is the previewed invoice's own status; a draft previews
	// but cannot be sent until it is issued.
	InvoiceStatus string `json:"invoice_status"`
	Purpose       string `json:"purpose"`
	Text          string `json:"text"`
	// CharCount counts characters (not bytes) of Text.
	CharCount int `json:"char_count"`
	// MaxLength is the message limit Text was fitted to.
	MaxLength int `json:"max_length"`
	// Trimmed lists the optional lines dropped to fit, in drop order:
	// "contact", "thanks", "greeting".
	Trimmed []string `json:"trimmed"`
	// TooLong means the text does not fit even without the optional lines;
	// such a notice cannot be sent until a charge name is shortened.
	TooLong bool `json:"too_long"`
	// LongestCharges names the longest charge and discount lines when
	// TooLong is set; empty otherwise.
	LongestCharges []string `json:"longest_charges"`
	// TransferInfoUpdatedAt is when the center's transfer line last changed,
	// so a recent change is visible before sending. Null when never set.
	TransferInfoUpdatedAt *time.Time `json:"transfer_info_updated_at"`
	TotalDue              int64      `json:"total_due"`
	AmountToPay           int64      `json:"amount_to_pay"`
	// DueOn is the earliest due date over the previewed invoices, as
	// YYYY-MM-DD; null when none carries one.
	DueOn *string `json:"due_on"`
}

// fromListRow maps a ledger row onto its wire DTO, masking the phone by the
// one phone rule (Scope.PhoneVisible).
func fromListRow(sc authctx.Scope, r ListRow) NotificationResponse {
	var phone *string
	if sc.PhoneVisible() {
		phone = r.Phone
	}
	return NotificationResponse{
		ID:           r.ID,
		ContactID:    r.ContactID,
		ContactName:  r.ContactName,
		Phone:        phone,
		Channel:      r.Channel,
		Purpose:      r.Purpose,
		Status:       r.Status,
		ErrorMessage: r.ErrorMessage,
		RunID:        r.RunID,
		SentAt:       r.SentAt,
		CreatedAt:    r.CreatedAt,
	}
}

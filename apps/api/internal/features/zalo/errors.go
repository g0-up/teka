package zalo

import "errors"

// ErrNotLinked reports that the teacher has no Zalo account attached. Callers
// that need a session translate this into "scan a QR code first", not a failure.
var ErrNotLinked = errors.New("zalo: teacher has no linked account")

// ErrLinkExpired reports that stored credentials exist but Zalo no longer
// accepts them — the teacher has to scan a new QR code. It is also what an
// undecryptable blob surfaces as: from the teacher's side the two are the same
// situation with the same fix.
var ErrLinkExpired = errors.New("zalo: linked session expired")

// ErrLinkNotFound reports that a link attempt id is unknown to this process:
// it finished long enough ago to be swept, was superseded by a newer attempt,
// belongs to another teacher, or was never issued.
var ErrLinkNotFound = errors.New("zalo: link attempt not found")

// ErrGroupListTimeout reports that listing or checking the teacher's Zalo
// groups did not finish within its budget. Nothing changed; trying again later
// may succeed.
var ErrGroupListTimeout = errors.New("zalo: group listing timed out")

// ErrGroupNotMember reports that the teacher's Zalo account is not in the
// requested group, or has left it.
var ErrGroupNotMember = errors.New("zalo: account is not a member of the group")

// Group send refusals. Each one means nothing was sent.
var (
	// ErrAccountChanged reports that the live Zalo account is not the one the
	// class's group was picked with, so the group must be picked again.
	ErrAccountChanged = errors.New("zalo: linked account differs from the one the group was picked with")
	// ErrGroupUnavailable reports that the group is gone, or the account is no
	// longer in it.
	ErrGroupUnavailable = errors.New("zalo: group is not available to the account")
	// ErrGroupE2EE reports an end-to-end encrypted group, which takes a send
	// endpoint this port does not speak.
	ErrGroupE2EE = errors.New("zalo: group is end-to-end encrypted")
	// ErrGroupLocked reports a group where only the owner and deputies may
	// send, and the account is neither.
	ErrGroupLocked = errors.New("zalo: group only accepts messages from its owner and deputies")
	// ErrMentionNotAllowed reports a notice mentioning @All in a group where
	// the account may not. The notice is never sent as plain text instead.
	ErrMentionNotAllowed = errors.New("zalo: account may not mention @All in the group")
	// ErrNotDelivered reports a send that failed before its request reached
	// Zalo, so Zalo cannot have delivered it.
	ErrNotDelivered = errors.New("zalo: group message was not sent")
)

// ErrOutcomeUnknown reports a group send that failed after its request was
// written, in a way not proven to be a rejection: Zalo may have delivered it.
var ErrOutcomeUnknown = errors.New("zalo: group message outcome unknown")

// groupSendRejections maps the Zalo error codes proven to reject a group send
// (nothing delivered) to the refusal each one means. Only a code observed
// against the live service belongs here: an unproven code stays out, so its
// send is reported as ErrOutcomeUnknown rather than claimed undelivered.
// Adding a proven code is one line. Zalo's not-logged-in code (-3) is handled
// before this table: it expires the link and answers ErrLinkExpired.
var groupSendRejections = map[int]error{}

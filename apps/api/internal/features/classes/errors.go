package classes

import "errors"

var (
	// ErrNotFound covers both a missing class and another teacher's class —
	// the caller cannot tell them apart, by design.
	ErrNotFound = errors.New("class not found")
	// ErrScheduleNotFound is the schedule-level equivalent.
	ErrScheduleNotFound = errors.New("schedule not found")
	// ErrHasOpenEnrollments blocks soft-deleting a class that students are
	// still enrolled in; archiving is the suggested action instead.
	ErrHasOpenEnrollments = errors.New("class has open enrollments")
	// ErrCodeTaken means another live class in the center already carries the
	// requested code; surfaces as 409 CLASS_CODE_TAKEN.
	ErrCodeTaken = errors.New("class code already taken")
	// ErrCourseNotFound means the requested course_id is not a live course
	// of the class's center; surfaces as 422 on the course_id field.
	ErrCourseNotFound = errors.New("course not found")
	// ErrSelfPacedNoSchedule blocks opening a schedule on a self-paced class;
	// surfaces as 422 SELF_PACED_NO_SCHEDULE.
	ErrSelfPacedNoSchedule = errors.New("self-paced class cannot have schedules")
	// ErrTuitionCycleNeedsSchedule refuses cycle tuition on a self-paced
	// class; surfaces as 409 TUITION_CYCLE_NEEDS_SCHEDULE.
	ErrTuitionCycleNeedsSchedule = errors.New("cycle tuition needs a scheduled class")
	// ErrTuitionPriceLocked refuses a PUT /classes/{id} price change on a
	// cycle class, whose price moves only with its tuition setting; surfaces
	// as 409 TUITION_PRICE_LOCKED.
	ErrTuitionPriceLocked = errors.New("cycle class price is set from its tuition setting")
	// ErrTuitionStudyModeLocked refuses moving a cycle class away from the
	// scheduled study mode; surfaces as 409 TUITION_STUDY_MODE_LOCKED.
	ErrTuitionStudyModeLocked = errors.New("cycle class must stay scheduled")
)

// CodeClassCodeTaken is the wire error code for ErrCodeTaken, distinct from
// the generic CONFLICT so a form can attach the message to its code field.
const CodeClassCodeTaken = "CLASS_CODE_TAKEN"

// CodeSelfPacedNoSchedule is the wire error code for ErrSelfPacedNoSchedule.
const CodeSelfPacedNoSchedule = "SELF_PACED_NO_SCHEDULE"

// CodeTuitionCycleNeedsSchedule is the wire error code for
// ErrTuitionCycleNeedsSchedule.
const CodeTuitionCycleNeedsSchedule = "TUITION_CYCLE_NEEDS_SCHEDULE"

// CodeTuitionPriceLocked is the wire error code for ErrTuitionPriceLocked.
const CodeTuitionPriceLocked = "TUITION_PRICE_LOCKED"

// CodeTuitionStudyModeLocked is the wire error code for
// ErrTuitionStudyModeLocked.
const CodeTuitionStudyModeLocked = "TUITION_STUDY_MODE_LOCKED"

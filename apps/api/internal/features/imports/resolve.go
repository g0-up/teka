package imports

import (
	"strconv"
	"time"

	"github.com/google/uuid"

	"teka/apps/api/internal/features/centers"
)

// Resolution-stage row error codes. Each names a cross-reference the operator
// got wrong, as opposed to a badly formatted cell (see errors.go).
const (
	CodeTeacherNotInCenter = "TEACHER_NOT_IN_CENTER"
	CodeTeacherLeftCenter  = "TEACHER_LEFT_CENTER"
	CodeClassNotInFile     = "CLASS_NOT_IN_FILE"
	CodeClassFieldMismatch = "CLASS_FIELD_MISMATCH"
	CodeDuplicateSchedule  = "DUPLICATE_SCHEDULE"
	CodeAmbiguousStudent   = "AMBIGUOUS_STUDENT"
	CodeContactNameConflct = "CONTACT_NAME_CONFLICT"
	CodeEnrollBeforeStart  = "ENROLL_BEFORE_CLASS_START"
)

// teacherRef names a row's teacher before anything is written: either an
// account that already exists, or the phone of a placeholder account the
// commit will create. Exactly one field is set. Keying on the phone lets the
// rows of a not-yet-created teacher group into classes exactly as an existing
// teacher's would, in the dry run and the commit alike.
type teacherRef struct {
	id    uuid.UUID
	phone string
}

// classKey identifies one class within a center: the teacher who runs it plus
// its name. Class names are not unique per center, so the teacher is part of
// the identity, not a detail hanging off it.
type classKey struct {
	teacher teacherRef
	name    string
}

// slot is one weekly timetable entry of a resolved class.
type slot struct {
	line        int
	weekday     int16
	startTime   string
	durationMin int16
}

// resolvedClass is one class's worth of Lop rows, grouped and cross-checked.
// StartDate, UnitPrice and EndDate are class-level: every row of the group had
// to agree on them.
type resolvedClass struct {
	key       classKey
	firstLine int
	startDate time.Time
	unitPrice int64
	endDate   *time.Time
	slots     []slot
}

// resolvedStudent is one HocSinh row with its class reference resolved.
type resolvedStudent struct {
	line         int
	teacher      teacherRef
	class        classKey
	studentName  string
	contactName  string
	contactPhone string
	displayNote  string
	startedOn    time.Time
}

// resolvedPlan is the fully cross-checked import, ready to be written or
// counted. Classes keeps file order so the report and any error messages read
// in the same order as the operator's sheet; placeholders lists, in the same
// order and without repeats, the phones the commit turns into placeholder
// teacher accounts.
type resolvedPlan struct {
	classes      []*resolvedClass
	students     []resolvedStudent
	placeholders []string
}

// teacherDirectory is everything resolution knows about teacher phones.
//
// center is the caller's own center directory: its active members, its
// placeholders and its former members. registered marks the workbook phones
// outside that directory which already belong to some account elsewhere. It
// is asked only about the phones the file names, never browsed, and its
// answer is only ever reported center-relatively. ownerID anchors rows whose
// teacher-phone cell was left blank.
type teacherDirectory struct {
	center     map[string]centers.PhoneEntry
	registered map[string]bool
	ownerID    uuid.UUID
}

// resolve turns coerced rows into a cross-checked plan. Every phone has been
// mapped through the caller's own center directory, every HocSinh row points
// at a class defined in the same file, and every class-level field is
// consistent across the rows that describe it.
func resolve(wb *ParsedWorkbook, dir teacherDirectory) (*resolvedPlan, []RowError) {
	var errs []RowError

	classes, classErrs := resolveClasses(wb.Classes, dir)
	errs = append(errs, classErrs...)

	byKey := make(map[classKey]*resolvedClass, len(classes))
	for _, c := range classes {
		byKey[c.key] = c
	}

	students, studentErrs := resolveStudents(wb.Students, dir, byKey)
	errs = append(errs, studentErrs...)

	return &resolvedPlan{classes: classes, students: students, placeholders: plannedPlaceholders(classes)}, errs
}

// plannedPlaceholders lists the phones of not-yet-existing teachers in file
// order. Only classes count: a student row can only name a teacher whose
// class sheet 1 defines, so every planned teacher has a class here.
func plannedPlaceholders(classes []*resolvedClass) []string {
	var out []string
	seen := make(map[string]struct{})
	for _, c := range classes {
		p := c.key.teacher.phone
		if p == "" {
			continue
		}
		if _, dup := seen[p]; dup {
			continue
		}
		seen[p] = struct{}{}
		out = append(out, p)
	}
	return out
}

// resolveTeacher maps a row's teacher-phone cell to a teacher reference, in
// this order:
//
//  1. a blank cell means the importing center's owner — the workbook may
//     describe a class nobody has been assigned yet, and the owner teaches too;
//  2. an active member or a placeholder of this center is that account;
//  3. a former member of this center must be invited back first: importing
//     classes onto an account that cannot use them would hide them;
//  4. a phone some other account holds is "not in your center";
//  5. any other phone becomes a placeholder account the commit creates.
//
// The fourth message stays center-relative on purpose. Telling the operator
// that the number belongs to some other center would turn this endpoint into
// an account-enumeration oracle, and it is the exact wording a later "better
// error message" change will reach for.
func resolveTeacher(sheet string, line int, column, phone string, dir teacherDirectory) (teacherRef, *RowError) {
	if phone == "" {
		return teacherRef{id: dir.ownerID}, nil
	}
	if e, ok := dir.center[phone]; ok {
		if e.Kind == centers.PhoneKindActive || e.Kind == centers.PhoneKindPlaceholder {
			return teacherRef{id: e.TeacherID}, nil
		}
		re := rowErr(sheet, line, column, CodeTeacherLeftCenter,
			"giáo viên này đã rời trung tâm — mời lại trước khi nhập")
		return teacherRef{}, &re
	}
	if dir.registered[phone] {
		re := rowErr(sheet, line, column, CodeTeacherNotInCenter,
			"số điện thoại này không thuộc trung tâm của bạn")
		return teacherRef{}, &re
	}
	return teacherRef{phone: phone}, nil
}

// resolveClasses groups Lop rows into classes and checks that the rows
// describing one class agree about it.
func resolveClasses(rows []ClassRow, dir teacherDirectory) ([]*resolvedClass, []RowError) {
	var errs []RowError
	var order []*resolvedClass
	byKey := make(map[classKey]*resolvedClass)

	for _, r := range rows {
		teacher, rerr := resolveTeacher(SheetClasses, r.Line,
			classHeaders[colClassTeacherPhone], r.TeacherPhone, dir)
		if rerr != nil {
			errs = append(errs, *rerr)
			continue
		}

		key := classKey{teacher: teacher, name: r.Name}
		cur, seen := byKey[key]
		if !seen {
			cur = &resolvedClass{
				key:       key,
				firstLine: r.Line,
				startDate: r.StartDate,
				unitPrice: r.UnitPrice,
				endDate:   r.EndDate,
			}
			byKey[key] = cur
			order = append(order, cur)
		} else if mismatches := classFieldMismatches(cur, r); len(mismatches) > 0 {
			// The rows of one group describe a single class, so disagreeing
			// about its start date or price means the file states two
			// different truths and neither can be chosen for the operator.
			for _, m := range mismatches {
				errs = append(errs, rowErr(SheetClasses, r.Line, m.column, CodeClassFieldMismatch,
					"lớp %q ở dòng %d ghi %s là %s, dòng này ghi %s",
					r.Name, cur.firstLine, m.column, m.first, m.here))
			}
			continue
		}

		if dup := findSlot(cur.slots, r.Weekday, r.StartTime); dup != nil {
			errs = append(errs, rowErr(SheetClasses, r.Line, classHeaders[colClassWeekday],
				CodeDuplicateSchedule, "lớp %q đã có buổi này ở dòng %d", r.Name, dup.line))
			continue
		}
		cur.slots = append(cur.slots, slot{
			line:        r.Line,
			weekday:     r.Weekday,
			startTime:   r.StartTime,
			durationMin: r.DurationMin,
		})
	}
	return order, errs
}

type fieldMismatch struct {
	column string
	first  string
	here   string
}

// classFieldMismatches compares a later row's class-level fields against the
// first row of its group.
func classFieldMismatches(c *resolvedClass, r ClassRow) []fieldMismatch {
	var out []fieldMismatch
	if !c.startDate.Equal(r.StartDate) {
		out = append(out, fieldMismatch{
			column: classHeaders[colClassStartDate],
			first:  c.startDate.Format(sheetDateLayout),
			here:   r.StartDate.Format(sheetDateLayout),
		})
	}
	if c.unitPrice != r.UnitPrice {
		out = append(out, fieldMismatch{
			column: classHeaders[colClassUnitPrice],
			first:  strconv.FormatInt(c.unitPrice, 10),
			here:   strconv.FormatInt(r.UnitPrice, 10),
		})
	}
	if !sameDate(c.endDate, r.EndDate) {
		out = append(out, fieldMismatch{
			column: classHeaders[colClassEndDate],
			first:  formatDatePtr(c.endDate),
			here:   formatDatePtr(r.EndDate),
		})
	}
	return out
}

func findSlot(slots []slot, weekday int16, startTime string) *slot {
	for i := range slots {
		if slots[i].weekday == weekday && slots[i].startTime == startTime {
			return &slots[i]
		}
	}
	return nil
}

// studentKey is the identity a re-import must recognise: the same child, of
// the same parent, in the same class. The note is what separates twins.
// contactName only separates rows with no phone: rows sharing a phone already
// share a parent name, or failed the name-conflict check before keying.
type studentKey struct {
	class        classKey
	contactPhone string
	contactName  string
	studentName  string
	displayNote  string
}

// resolveStudents maps each HocSinh row onto a class from the same file and
// checks the rows are mutually distinguishable.
func resolveStudents(rows []StudentRow, dir teacherDirectory, classes map[classKey]*resolvedClass) ([]resolvedStudent, []RowError) {
	var errs []RowError
	out := make([]resolvedStudent, 0, len(rows))
	seen := make(map[studentKey]int, len(rows))
	contactNames := make(map[string]nameAt, len(rows))

	for _, r := range rows {
		teacher, rerr := resolveTeacher(SheetStudents, r.Line,
			studentHeaders[colStudentTeacherPhone], r.TeacherPhone, dir)
		if rerr != nil {
			errs = append(errs, *rerr)
			continue
		}

		key := classKey{teacher: teacher, name: r.ClassName}
		class, ok := classes[key]
		if !ok {
			// Deliberately not resolved against classes already in the
			// database: class names are not unique per center, so picking one
			// would be a guess. Sheet 1 is the only source of classes.
			errs = append(errs, rowErr(SheetStudents, r.Line, studentHeaders[colStudentClassName],
				CodeClassNotInFile, "sheet %q không có lớp %q của giáo viên này", SheetClasses, r.ClassName))
			continue
		}

		// One phone is one parent — center-wide, since contacts anchor on the
		// owner and dedupe by phone alone. Two spellings of the name anywhere
		// in the file means it is ambiguous about who owns the number. A row
		// with no phone has no number to own: each such row is its own parent.
		if r.ContactPhone != "" {
			if prev, dup := contactNames[r.ContactPhone]; dup && prev.name != r.ContactName {
				errs = append(errs, rowErr(SheetStudents, r.Line, studentHeaders[colContactName],
					CodeContactNameConflct, "số %s đã ghi tên phụ huynh là %q ở dòng %d",
					r.ContactPhone, prev.name, prev.line))
				continue
			}
			contactNames[r.ContactPhone] = nameAt{name: r.ContactName, line: r.Line}
		}

		sk := studentKey{
			class:        key,
			contactPhone: r.ContactPhone,
			contactName:  r.ContactName,
			studentName:  r.StudentName,
			displayNote:  r.DisplayNote,
		}
		if prevLine, dup := seen[sk]; dup {
			// Indistinguishable from the same child listed twice. Twins need a
			// Ghi chú phân biệt, otherwise a re-import cannot tell one row
			// from two.
			errs = append(errs, rowErr(SheetStudents, r.Line, studentHeaders[colStudentDisplayNote],
				CodeAmbiguousStudent,
				"trùng hoàn toàn với dòng %d; nếu là hai học sinh khác nhau, ghi chú phân biệt cho mỗi em", prevLine))
			continue
		}
		seen[sk] = r.Line

		startedOn := class.startDate
		if r.StartedOn != nil {
			// started_on means "on the roster from", and ActiveOn selects
			// sessions with started_on <= session_date. A date before the
			// class began would silently bill sessions the student never
			// attended, and is almost always a typo — early registration is
			// recorded as the class start date, so no real case is lost.
			if r.StartedOn.Before(class.startDate) {
				errs = append(errs, rowErr(SheetStudents, r.Line, studentHeaders[colStudentStartedOn],
					CodeEnrollBeforeStart, "trước ngày khai giảng %s của lớp %q",
					class.startDate.Format(sheetDateLayout), r.ClassName))
				continue
			}
			startedOn = *r.StartedOn
		}

		out = append(out, resolvedStudent{
			line:         r.Line,
			teacher:      teacher,
			class:        key,
			studentName:  r.StudentName,
			contactName:  r.ContactName,
			contactPhone: r.ContactPhone,
			displayNote:  r.DisplayNote,
			startedOn:    startedOn,
		})
	}
	return out, errs
}

type nameAt struct {
	name string
	line int
}

func sameDate(a, b *time.Time) bool {
	switch {
	case a == nil && b == nil:
		return true
	case a == nil || b == nil:
		return false
	default:
		return a.Equal(*b)
	}
}

func formatDatePtr(t *time.Time) string {
	if t == nil {
		return "trống"
	}
	return t.Format(sheetDateLayout)
}

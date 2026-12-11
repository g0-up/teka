package imports

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"teka/apps/api/internal/features/centers"
)

var (
	namPhone = "+84912345678"
	lanPhone = "+84987654321"
)

func date(t *testing.T, s string) time.Time {
	t.Helper()
	d, err := time.Parse(sheetDateLayout, s)
	require.NoError(t, err)
	return d
}

type fixture struct {
	nam, lan, owner uuid.UUID
	dir             map[string]centers.PhoneEntry
	registered      map[string]bool
}

func newFixture() fixture {
	nam, lan, owner := uuid.New(), uuid.New(), uuid.New()
	return fixture{
		nam: nam, lan: lan, owner: owner,
		dir: map[string]centers.PhoneEntry{
			namPhone: {TeacherID: nam, Kind: centers.PhoneKindActive},
			lanPhone: {TeacherID: lan, Kind: centers.PhoneKindActive},
		},
		registered: map[string]bool{},
	}
}

func (f fixture) resolve(wb *ParsedWorkbook) (*resolvedPlan, []RowError) {
	return resolve(wb, teacherDirectory{center: f.dir, registered: f.registered, ownerID: f.owner})
}

// classRowFor builds a minimal valid class row taught by phone.
func classRowFor(t *testing.T, line int, name, phone string) ClassRow {
	t.Helper()
	return ClassRow{
		Line: line, Name: name, TeacherPhone: phone,
		StartDate: date(t, "1/9/2025"), UnitPrice: 100000, Weekday: 1, StartTime: "18:00", DurationMin: 90,
	}
}

func exampleRoster(t *testing.T) *ParsedWorkbook {
	t.Helper()
	return &ParsedWorkbook{
		Classes: []ClassRow{
			{Line: 3, Name: "Toán 9A", TeacherPhone: namPhone, StartDate: date(t, "1/9/2025"), UnitPrice: 150000, Weekday: 1, StartTime: "18:00", DurationMin: 90},
			{Line: 4, Name: "Toán 9A", TeacherPhone: namPhone, StartDate: date(t, "1/9/2025"), UnitPrice: 150000, Weekday: 4, StartTime: "18:00", DurationMin: 90},
			{Line: 5, Name: "Văn 8", TeacherPhone: lanPhone, StartDate: date(t, "15/9/2025"), UnitPrice: 120000, Weekday: 0, StartTime: "08:30", DurationMin: 120},
		},
		Students: []StudentRow{
			{Line: 3, StudentName: "Phạm Gia An", ContactName: "Phạm Văn Hùng", ContactPhone: "+84901234567", ClassName: "Toán 9A", TeacherPhone: namPhone},
			{Line: 4, StudentName: "Phạm Gia Bảo", ContactName: "Phạm Văn Hùng", ContactPhone: "+84901234567", ClassName: "Văn 8", TeacherPhone: lanPhone},
			{Line: 5, StudentName: "Lê Thu Hà", ContactName: "Lê Thị Mai", ContactPhone: "+84977888999", ClassName: "Toán 9A", TeacherPhone: namPhone, DisplayNote: "Hà nhỏ"},
		},
	}
}

func TestResolveHappyPath(t *testing.T) {
	t.Parallel()
	f := newFixture()
	plan, errs := f.resolve(exampleRoster(t))
	require.Empty(t, errs)

	require.Len(t, plan.classes, 2, "three slot rows collapse into two classes")
	require.Equal(t, f.nam, plan.classes[0].key.teacher.id)
	require.Len(t, plan.classes[0].slots, 2, "Toán 9A runs twice a week")
	require.Len(t, plan.classes[1].slots, 1)

	require.Len(t, plan.students, 3)
	// A blank Ngày nhập học inherits the class start date, never today's.
	require.Equal(t, date(t, "1/9/2025"), plan.students[0].startedOn)
	require.Equal(t, date(t, "15/9/2025"), plan.students[1].startedOn)

	// One parent under two teachers is still ONE contact: contacts anchor on
	// the owner and dedupe by phone alone, center-wide.
	require.Equal(t, 2, distinctContacts(plan.students))
}

// distinctContacts counts the contacts the plan implies, keyed the way the
// apply stage dedupes them: by phone, center-wide.
func distinctContacts(sts []resolvedStudent) int {
	seen := map[string]struct{}{}
	for _, st := range sts {
		seen[st.contactPhone] = struct{}{}
	}
	return len(seen)
}

func TestResolveBlankTeacherPhoneAnchorsOnOwner(t *testing.T) {
	t.Parallel()
	f := newFixture()
	plan, errs := f.resolve(&ParsedWorkbook{
		Classes: []ClassRow{
			{Line: 3, Name: "Lớp mới", TeacherPhone: "", StartDate: date(t, "1/9/2025"), UnitPrice: 100000, Weekday: 1, StartTime: "18:00", DurationMin: 90},
		},
		Students: []StudentRow{
			{Line: 3, StudentName: "An", ContactName: "Hùng", ContactPhone: "+84901234567", ClassName: "Lớp mới", TeacherPhone: ""},
		},
	})
	require.Empty(t, errs)
	require.Equal(t, f.owner, plan.classes[0].key.teacher.id,
		"a class with no teacher belongs to the importing owner, who is a teacher too")
	require.Equal(t, f.owner, plan.students[0].teacher.id)
}

func TestResolveRejectsPhoneOutsideCenter(t *testing.T) {
	t.Parallel()
	f := newFixture()
	outsider := "+84900000001"
	f.registered[outsider] = true
	// The same unknown phone on four lines yields four errors, so the operator
	// fixes one cell and re-uploads once rather than four times.
	wb := &ParsedWorkbook{}
	for i := range 4 {
		wb.Classes = append(wb.Classes, ClassRow{
			Line: 3 + i, Name: "Lớp " + string(rune('A'+i)), TeacherPhone: outsider,
			StartDate: date(t, "1/9/2025"), UnitPrice: 100000, Weekday: 1, StartTime: "18:00", DurationMin: 90,
		})
	}
	_, errs := f.resolve(wb)
	require.Len(t, errs, 4)
	for _, e := range errs {
		require.Equal(t, CodeTeacherNotInCenter, e.Code)
		// The message must stay center-relative. Revealing that the number
		// exists in another center turns this into an enumeration oracle, and
		// it is exactly what a later "clearer error message" change reaches
		// for.
		require.Contains(t, e.Message, "không thuộc trung tâm của bạn")
		require.NotContains(t, e.Message, "trung tâm khác")
	}
}

func TestResolveUnknownPhonePlansOnePlaceholder(t *testing.T) {
	t.Parallel()
	f := newFixture()
	newcomer := "+84900000002"
	plan, errs := f.resolve(&ParsedWorkbook{
		Classes: []ClassRow{
			classRowFor(t, 2, "Lý 7", newcomer),
			classRowFor(t, 3, "Hóa 8", newcomer),
			classRowFor(t, 4, "Toán 9A", namPhone),
		},
		Students: []StudentRow{
			{Line: 2, StudentName: "An", ContactName: "Hùng", ContactPhone: "+84901234567", ClassName: "Lý 7", TeacherPhone: newcomer},
		},
	})
	require.Empty(t, errs)
	require.Equal(t, []string{newcomer}, plan.placeholders,
		"two classes of one unknown teacher plan one account, not two")
	require.Equal(t, teacherRef{phone: newcomer}, plan.classes[0].key.teacher)
	require.Equal(t, plan.classes[0].key, plan.students[0].class,
		"a student row reaches the planned teacher's class by the same key")
	require.Equal(t, teacherRef{id: f.nam}, plan.classes[2].key.teacher)
}

func TestResolveReusesThisCentersPlaceholder(t *testing.T) {
	t.Parallel()
	f := newFixture()
	held, heldID := "+84900000003", uuid.New()
	f.dir[held] = centers.PhoneEntry{TeacherID: heldID, Kind: centers.PhoneKindPlaceholder}
	plan, errs := f.resolve(&ParsedWorkbook{Classes: []ClassRow{classRowFor(t, 2, "Lý 7", held)}})
	require.Empty(t, errs)
	require.Empty(t, plan.placeholders, "a re-import must not plan a second account for the same phone")
	require.Equal(t, teacherRef{id: heldID}, plan.classes[0].key.teacher)
}

func TestResolveRejectsFormerMember(t *testing.T) {
	t.Parallel()
	f := newFixture()
	former := "+84900000004"
	f.dir[former] = centers.PhoneEntry{TeacherID: uuid.New(), Kind: centers.PhoneKindFormer}
	// Registered elsewhere too: leaving this center for another must still
	// read as "left", which is what the operator can act on.
	f.registered[former] = true
	plan, errs := f.resolve(&ParsedWorkbook{Classes: []ClassRow{classRowFor(t, 2, "Lý 7", former)}})
	require.Len(t, errs, 1)
	require.Equal(t, CodeTeacherLeftCenter, errs[0].Code)
	require.Contains(t, errs[0].Message, "đã rời trung tâm")
	require.Empty(t, plan.placeholders)
}

func TestResolveRejectsClassFieldMismatch(t *testing.T) {
	t.Parallel()
	f := newFixture()
	_, errs := f.resolve(&ParsedWorkbook{
		Classes: []ClassRow{
			{Line: 3, Name: "Toán 9A", TeacherPhone: namPhone, StartDate: date(t, "1/9/2025"), UnitPrice: 150000, Weekday: 1, StartTime: "18:00", DurationMin: 90},
			{Line: 4, Name: "Toán 9A", TeacherPhone: namPhone, StartDate: date(t, "1/10/2025"), UnitPrice: 200000, Weekday: 4, StartTime: "18:00", DurationMin: 90},
		},
	})
	require.Len(t, errs, 2, "both the date and the price disagree")
	for _, e := range errs {
		require.Equal(t, CodeClassFieldMismatch, e.Code)
		require.Equal(t, 4, e.Line)
		require.Contains(t, e.Message, "dòng 3", "the message points at the row that set the value")
	}
}

func TestResolveRejectsDuplicateSchedule(t *testing.T) {
	t.Parallel()
	f := newFixture()
	plan, errs := f.resolve(&ParsedWorkbook{
		Classes: []ClassRow{
			{Line: 3, Name: "Toán 9A", TeacherPhone: namPhone, StartDate: date(t, "1/9/2025"), UnitPrice: 150000, Weekday: 1, StartTime: "18:00", DurationMin: 90},
			{Line: 4, Name: "Toán 9A", TeacherPhone: namPhone, StartDate: date(t, "1/9/2025"), UnitPrice: 150000, Weekday: 1, StartTime: "18:00", DurationMin: 120},
		},
	})
	require.Len(t, errs, 1)
	require.Equal(t, CodeDuplicateSchedule, errs[0].Code)
	require.Len(t, plan.classes[0].slots, 1)
}

func TestResolveRejectsClassNotInFile(t *testing.T) {
	t.Parallel()
	f := newFixture()
	_, errs := f.resolve(&ParsedWorkbook{
		Classes: []ClassRow{
			{Line: 3, Name: "Toán 9A", TeacherPhone: namPhone, StartDate: date(t, "1/9/2025"), UnitPrice: 150000, Weekday: 1, StartTime: "18:00", DurationMin: 90},
		},
		Students: []StudentRow{
			// Right class name, wrong teacher: class identity is (teacher, name),
			// because names are not unique inside a center.
			{Line: 3, StudentName: "An", ContactName: "Hùng", ContactPhone: "+84901234567", ClassName: "Toán 9A", TeacherPhone: lanPhone},
		},
	})
	require.Len(t, errs, 1)
	require.Equal(t, CodeClassNotInFile, errs[0].Code)
}

func TestResolveRejectsAmbiguousStudentButAllowsDistinguishedTwins(t *testing.T) {
	t.Parallel()
	f := newFixture()
	base := ClassRow{Line: 3, Name: "Toán 9A", TeacherPhone: namPhone, StartDate: date(t, "1/9/2025"), UnitPrice: 150000, Weekday: 1, StartTime: "18:00", DurationMin: 90}
	twin := func(note string, line int) StudentRow {
		return StudentRow{Line: line, StudentName: "Lê An", ContactName: "Lê Mai", ContactPhone: "+84977888999", ClassName: "Toán 9A", TeacherPhone: namPhone, DisplayNote: note}
	}

	_, errs := f.resolve(&ParsedWorkbook{
		Classes:  []ClassRow{base},
		Students: []StudentRow{twin("", 3), twin("", 4)},
	})
	require.Len(t, errs, 1, "two rows identical in every key column could be one child listed twice")
	require.Equal(t, CodeAmbiguousStudent, errs[0].Code)

	plan, errs := f.resolve(&ParsedWorkbook{
		Classes:  []ClassRow{base},
		Students: []StudentRow{twin("anh", 3), twin("em", 4)},
	})
	require.Empty(t, errs, "distinct notes make real twins importable")
	require.Len(t, plan.students, 2)
}

func TestResolveRejectsContactNameConflict(t *testing.T) {
	t.Parallel()
	f := newFixture()
	_, errs := f.resolve(&ParsedWorkbook{
		Classes: []ClassRow{
			{Line: 3, Name: "Toán 9A", TeacherPhone: namPhone, StartDate: date(t, "1/9/2025"), UnitPrice: 150000, Weekday: 1, StartTime: "18:00", DurationMin: 90},
		},
		Students: []StudentRow{
			{Line: 3, StudentName: "An", ContactName: "Phạm Văn Hùng", ContactPhone: "+84901234567", ClassName: "Toán 9A", TeacherPhone: namPhone},
			{Line: 4, StudentName: "Bảo", ContactName: "Phạm Thị Hoa", ContactPhone: "+84901234567", ClassName: "Toán 9A", TeacherPhone: namPhone},
		},
	})
	require.Len(t, errs, 1)
	require.Equal(t, CodeContactNameConflct, errs[0].Code)
	require.Equal(t, 4, errs[0].Line)
}

func TestResolveSameParentUnderTwoTeachersIsNotAConflict(t *testing.T) {
	t.Parallel()
	f := newFixture()
	_, errs := f.resolve(exampleRoster(t))
	require.Empty(t, errs, "the name check is per teacher, matching uq_contacts_phone")
}

func TestResolveRejectsEnrollmentBeforeClassStart(t *testing.T) {
	t.Parallel()
	f := newFixture()
	early := date(t, "1/8/2025")
	onTime := date(t, "1/10/2025")
	wb := &ParsedWorkbook{
		Classes: []ClassRow{
			{Line: 3, Name: "Toán 9A", TeacherPhone: namPhone, StartDate: date(t, "1/9/2025"), UnitPrice: 150000, Weekday: 1, StartTime: "18:00", DurationMin: 90},
		},
		Students: []StudentRow{
			{Line: 3, StudentName: "An", ContactName: "Hùng", ContactPhone: "+84901234567", ClassName: "Toán 9A", TeacherPhone: namPhone, StartedOn: &early},
			{Line: 4, StudentName: "Bảo", ContactName: "Hoa", ContactPhone: "+84901234568", ClassName: "Toán 9A", TeacherPhone: namPhone, StartedOn: &onTime},
		},
	}
	plan, errs := f.resolve(wb)
	require.Len(t, errs, 1)
	require.Equal(t, CodeEnrollBeforeStart, errs[0].Code)
	require.Equal(t, 3, errs[0].Line)
	require.Len(t, plan.students, 1)
	require.Equal(t, onTime, plan.students[0].startedOn)
}

func TestResolvePhonelessParentsNeverConflictOnName(t *testing.T) {
	t.Parallel()
	f := newFixture()
	row := func(line int, student, parent string) StudentRow {
		return StudentRow{Line: line, StudentName: student, ContactName: parent, ClassName: "Toán 6A", TeacherPhone: namPhone}
	}
	plan, errs := f.resolve(&ParsedWorkbook{
		Classes: []ClassRow{classRowFor(t, 3, "Toán 6A", namPhone)},
		Students: []StudentRow{
			row(3, "Trần Gia Bảo", "Trần Văn Hùng"),
			row(4, "Lê Gia Bảo", "Lê Thị Mai"),
			row(5, "Trần Gia Bảo", "Trần Thị Hoa"),
		},
	})
	require.Empty(t, errs, "with no phone there is no number two names could fight over")
	require.Len(t, plan.students, 3, "the parent name separates two children who share a name")
}

func TestResolveRejectsRepeatedPhonelessRow(t *testing.T) {
	t.Parallel()
	f := newFixture()
	row := StudentRow{StudentName: "Trần Gia Bảo", ContactName: "Trần Văn Hùng", ClassName: "Toán 6A", TeacherPhone: namPhone}
	first, second := row, row
	first.Line, second.Line = 3, 4
	_, errs := f.resolve(&ParsedWorkbook{
		Classes:  []ClassRow{classRowFor(t, 3, "Toán 6A", namPhone)},
		Students: []StudentRow{first, second},
	})
	require.Len(t, errs, 1)
	require.Equal(t, CodeAmbiguousStudent, errs[0].Code)
	require.Equal(t, 4, errs[0].Line)
}

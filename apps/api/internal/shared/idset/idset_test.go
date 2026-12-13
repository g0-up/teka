package idset

import (
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"
)

func TestSame(t *testing.T) {
	a, b, c := uuid.New(), uuid.New(), uuid.New()
	cases := []struct {
		name      string
		want, got []uuid.UUID
		same      bool
	}{
		{"both empty", nil, []uuid.UUID{}, true},
		{"same order", []uuid.UUID{a, b}, []uuid.UUID{a, b}, true},
		{"different order", []uuid.UUID{a, b, c}, []uuid.UUID{c, a, b}, true},
		{"missing one", []uuid.UUID{a, b}, []uuid.UUID{a}, false},
		{"extra one", []uuid.UUID{a}, []uuid.UUID{a, b}, false},
		{"duplicate hides a missing id", []uuid.UUID{a, b}, []uuid.UUID{a, a}, false},
		{"foreign id", []uuid.UUID{a, b}, []uuid.UUID{a, c}, false},
	}
	for _, tc := range cases {
		if got := Same(tc.want, tc.got); got != tc.same {
			t.Errorf("%s: Same = %v, want %v", tc.name, got, tc.same)
		}
	}
}

func TestParseList(t *testing.T) {
	a, b := uuid.New(), uuid.New()
	hundred := make([]string, 100)
	for i := range hundred {
		hundred[i] = uuid.NewString()
	}
	cases := []struct {
		name    string
		raw     string
		max     int
		want    []uuid.UUID
		wantLen int
		err     bool
	}{
		{name: "empty", raw: "", max: 100, want: nil},
		{name: "only blanks", raw: " , ,", max: 100, want: nil},
		{name: "trims and skips blanks", raw: " " + a.String() + " ,, " + b.String(), max: 100, want: []uuid.UUID{a, b}},
		{name: "duplicates collapse", raw: a.String() + "," + b.String() + "," + a.String(), max: 2, want: []uuid.UUID{a, b}},
		{name: "bad uuid", raw: a.String() + ",nope", max: 100, err: true},
		{name: "exactly max", raw: strings.Join(hundred, ","), max: 100, wantLen: 100},
		{name: "over max", raw: strings.Join(hundred, ",") + "," + a.String(), max: 100, err: true},
	}
	for _, tc := range cases {
		got, err := ParseList(tc.raw, tc.max)
		if tc.err {
			if err == nil {
				t.Errorf("%s: expected an error, got %v", tc.name, got)
			}
			continue
		}
		if err != nil {
			t.Errorf("%s: unexpected error %v", tc.name, err)
			continue
		}
		if tc.wantLen > 0 {
			if len(got) != tc.wantLen {
				t.Errorf("%s: len = %d, want %d", tc.name, len(got), tc.wantLen)
			}
			continue
		}
		if len(got) != len(tc.want) {
			t.Errorf("%s: got %v, want %v", tc.name, got, tc.want)
			continue
		}
		for i := range got {
			if got[i] != tc.want[i] {
				t.Errorf("%s: got %v, want %v", tc.name, got, tc.want)
				break
			}
		}
	}
}

func TestParseListTooManyIsErrTooMany(t *testing.T) {
	_, err := ParseList(uuid.NewString()+","+uuid.NewString(), 1)
	if !errors.Is(err, ErrTooMany) {
		t.Fatalf("err = %v, want ErrTooMany", err)
	}
}

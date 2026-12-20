package groupnotice

import (
	"reflect"
	"sort"
	"testing"

	"github.com/stretchr/testify/require"

	"teka/apps/api/internal/features/statements"
)

// A group notice goes to every family of a class at once, so nothing it
// prints may be about one family: no student, contact, invoice amount,
// payment or balance. These lists are closed on purpose. If a test here went
// red after a field was added, decide first whether the field is about the
// class, its period or the center for everyone in the group, and only then
// extend the list.
var (
	valuesFields = []string{
		"ChuyenKhoan", "DotBatDau", "DotDuKienKetThuc", "DotSo", "DotSoBuoi",
		"DotTruocBatDau", "DotTruocKetThuc", "DotTruocSoBuoi", "HanDong",
		"HocPhiDot", "LichHoc", "LinkLichHoc", "MaLop", "TenLop", "Thang", "ThangDot",
	}
	factsFields = []string{
		"ClassCode", "Closed", "CycleNo", "DueOn", "End", "Issued", "Kind", "Month",
		"Previous", "SessionCount", "Start", "Timezone", "Transfer", "UnitPrice",
		"Weekdays", "Year",
	}
	previousCycleFields   = []string{"CycleNo", "First", "Last", "SessionCount"}
	transferAccountFields = []string{"AccountHolder", "AccountNumber", "BankName"}
)

func fieldNames(typ reflect.Type) []string {
	names := make([]string, 0, typ.NumField())
	for i := range typ.NumField() {
		names = append(names, typ.Field(i).Name)
	}
	sort.Strings(names)
	return names
}

func TestNoticeInputsHoldOnlyClassAndCenterFacts(t *testing.T) {
	for _, tc := range []struct {
		typ  reflect.Type
		want []string
	}{
		{reflect.TypeFor[Values](), valuesFields},
		{reflect.TypeFor[statements.GroupNoticeFacts](), factsFields},
		{reflect.TypeFor[statements.PreviousCycle](), previousCycleFields},
		{reflect.TypeFor[statements.TransferAccount](), transferAccountFields},
	} {
		require.Equal(t, tc.want, fieldNames(tc.typ),
			"%s changed: see the comment above valuesFields", tc.typ)
	}
}

// Every catalog key reads exactly one Values field and every field is read
// by exactly one key, so the catalog the owner picks from is the whole of
// what a template can print.
func TestCatalogKeysAndValuesFieldsMatchOneToOne(t *testing.T) {
	var v Values
	rv := reflect.ValueOf(&v).Elem()
	for i := range rv.NumField() {
		rv.Field(i).SetString(rv.Type().Field(i).Name)
	}

	keys := map[string]bool{}
	for _, m := range Models {
		for _, variable := range Catalog(m) {
			keys[variable.Key] = true
		}
	}
	readBy := map[string]string{}
	for key := range keys {
		field := v.lookup(key)
		require.NotEmpty(t, field, "catalog key %q reads no Values field", key)
		other, dup := readBy[field]
		require.False(t, dup, "keys %q and %q both read %s", key, other, field)
		readBy[field] = key
	}
	require.Len(t, readBy, rv.NumField(), "a Values field no catalog key reads")
	require.Empty(t, v.lookup("ten_hoc_sinh"), "an unknown key reads nothing")
}

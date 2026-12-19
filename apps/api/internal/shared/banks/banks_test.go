package banks

import (
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"golang.org/x/text/unicode/norm"
)

func TestListIsWellFormed(t *testing.T) {
	binRe := regexp.MustCompile(`^[0-9]{6}$`)
	all := All()
	require.NotEmpty(t, all)
	seenBIN := map[string]bool{}
	seenShort := map[string]bool{}
	for i, b := range all {
		require.Regexp(t, binRe, b.BIN, "BIN of %q", b.ShortName)
		require.False(t, seenBIN[b.BIN], "duplicate BIN %s", b.BIN)
		seenBIN[b.BIN] = true
		require.NotEmpty(t, strings.TrimSpace(b.ShortName), "short name of %s", b.BIN)
		require.Equal(t, strings.TrimSpace(b.ShortName), b.ShortName)
		key := strings.ToLower(b.ShortName)
		require.False(t, seenShort[key], "duplicate short name %q", b.ShortName)
		seenShort[key] = true
		require.NotEmpty(t, strings.TrimSpace(b.Name), "name of %s", b.BIN)
		// Names reach parents' messages and the web search; mixed Unicode
		// forms would make "Ngân hàng" match only some banks.
		require.True(t, norm.NFC.IsNormalString(b.Name), "name of %s is not NFC", b.BIN)
		require.True(t, norm.NFC.IsNormalString(b.ShortName), "short name of %s is not NFC", b.BIN)
		if i > 0 {
			require.Less(t, strings.ToLower(all[i-1].ShortName), key, "list must be sorted by short name")
		}
	}
}

func TestByBIN(t *testing.T) {
	b, ok := ByBIN("970436")
	require.True(t, ok)
	require.Equal(t, "Vietcombank", b.ShortName)

	_, ok = ByBIN("000000")
	require.False(t, ok)
	_, ok = ByBIN(" 970436")
	require.False(t, ok, "lookups are exact; callers trim")
}

func TestAllReturnsACopy(t *testing.T) {
	first := All()
	first[0].ShortName = "changed"
	require.NotEqual(t, "changed", All()[0].ShortName)
}

//go:build integration

package sessions_test

import (
	"errors"
	"sort"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"teka/apps/api/internal/features/sessions"
	"teka/apps/api/internal/testutil"
)

// referencesNotWork lists the columns, as table.column, that point at a
// session without a row there meaning someone worked on it. Every other
// column that references class_sessions must be checked by untouchedPredicate.
var referencesNotWork = map[string]string{
	// Written only by billing's post-close reconciliation, which runs after
	// attendance on the session was committed and does nothing when the
	// session has no attendance rows. Any session it points at therefore
	// already fails untouchedPredicate through attendance_records.
	"invoice_adjustments.source_session_id": "only written for a session that already has attendance",
}

// sessionReferences lists, as table.column, every base-table column that can
// hold a pointer to a session: the column a foreign key pairs with
// class_sessions.id, or a column named like one even when no foreign key
// backs it. A table can hold several, and each needs its own check.
func sessionReferences(t *testing.T, db *gorm.DB) []string {
	t.Helper()
	var refs []string
	require.NoError(t, db.Raw(`
		SELECT c.conrelid::regclass::text || '.' || a.attname
		FROM pg_constraint c
		CROSS JOIN LATERAL unnest(c.conkey, c.confkey) AS k(col, refcol)
		JOIN pg_attribute a ON a.attrelid = c.conrelid AND a.attnum = k.col
		JOIN pg_attribute r ON r.attrelid = c.confrelid AND r.attnum = k.refcol
		WHERE c.contype = 'f' AND c.confrelid = 'class_sessions'::regclass
		  AND c.conrelid <> 'class_sessions'::regclass
		  AND r.attname = 'id'
		UNION
		SELECT col.table_name || '.' || col.column_name
		FROM information_schema.columns col
		JOIN information_schema.tables tab
		  ON tab.table_schema = col.table_schema AND tab.table_name = col.table_name
		WHERE col.table_schema = current_schema()
		  AND tab.table_type = 'BASE TABLE'
		  AND col.column_name LIKE '%session\_id'
		  AND col.table_name <> 'class_sessions'
	`).Scan(&refs).Error)
	sort.Strings(refs)
	return refs
}

// unclassifiedSessionReferences returns the table.column references neither
// checked by untouchedPredicate nor listed in referencesNotWork.
func unclassifiedSessionReferences(refs []string) []string {
	var missing []string
	for _, ref := range refs {
		if strings.Contains(sessions.UntouchedPredicate, ref+" = class_sessions.id") {
			continue
		}
		if _, ok := referencesNotWork[ref]; ok {
			continue
		}
		missing = append(missing, ref)
	}
	return missing
}

// Reconciliation soft-deletes sessions that pass untouchedPredicate. A table
// that references sessions but is missing from the predicate would have its
// rows hidden under a deleted session, whether or not it declares a foreign
// key — soft deletes never cascade.
func TestUntouchedPredicateCoversEverySessionReference(t *testing.T) {
	t.Parallel()
	db := testutil.StartPostgres(t)

	t.Run("migrated schema", func(t *testing.T) {
		refs := sessionReferences(t, db)
		require.NotEmpty(t, refs)
		for _, missing := range unclassifiedSessionReferences(refs) {
			t.Errorf("column %s references class sessions; check it in untouchedPredicate if a row there means "+
				"someone worked on the session, or add it to referencesNotWork with the reason it does not", missing)
		}
		for ref := range referencesNotWork {
			require.Contains(t, refs, ref, "referencesNotWork lists %s, which no longer references sessions", ref)
		}
	})

	errRollback := errors.New("rollback")
	for name, tc := range map[string]struct{ ddl, want string }{
		"a foreign key under any column name": {`CREATE TABLE session_extras (
			id UUID PRIMARY KEY,
			lesson UUID NOT NULL REFERENCES class_sessions(id))`, "session_extras.lesson"},
		"a session_id column with no foreign key": {`CREATE TABLE session_extras (
			id UUID PRIMARY KEY,
			session_id UUID NOT NULL)`, "session_extras.session_id"},
		"a second session column on a table already checked": {
			`ALTER TABLE student_scores ADD COLUMN makeup_session_id UUID`, "student_scores.makeup_session_id"},
	} {
		t.Run("catches "+name, func(t *testing.T) {
			err := db.Transaction(func(tx *gorm.DB) error {
				require.NoError(t, tx.Exec(tc.ddl).Error)
				require.Equal(t, []string{tc.want}, unclassifiedSessionReferences(sessionReferences(t, tx)))
				return errRollback
			})
			require.ErrorIs(t, err, errRollback)
		})
	}
}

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

// referencesNotWork lists the tables that point at a session without a row
// there meaning someone worked on it. Every other table that references
// class_sessions must be checked by untouchedPredicate.
var referencesNotWork = map[string]string{
	// Written only by billing's post-close reconciliation, which runs after
	// attendance on the session was committed and does nothing when the
	// session has no attendance rows. Any session it points at therefore
	// already fails untouchedPredicate through attendance_records.
	"invoice_adjustments": "only written for a session that already has attendance",
}

// sessionReferencingTables lists every base table that can hold a pointer to
// a session: a foreign key into class_sessions, or a column named like one
// even when no foreign key backs it.
func sessionReferencingTables(t *testing.T, db *gorm.DB) []string {
	t.Helper()
	var tables []string
	require.NoError(t, db.Raw(`
		SELECT c.conrelid::regclass::text
		FROM pg_constraint c
		WHERE c.contype = 'f' AND c.confrelid = 'class_sessions'::regclass
		  AND c.conrelid <> 'class_sessions'::regclass
		UNION
		SELECT col.table_name
		FROM information_schema.columns col
		JOIN information_schema.tables tab
		  ON tab.table_schema = col.table_schema AND tab.table_name = col.table_name
		WHERE col.table_schema = current_schema()
		  AND tab.table_type = 'BASE TABLE'
		  AND col.column_name LIKE '%session_id'
		  AND col.table_name <> 'class_sessions'
	`).Scan(&tables).Error)
	sort.Strings(tables)
	return tables
}

// unclassifiedSessionReferences returns the tables neither checked by
// untouchedPredicate nor listed in referencesNotWork.
func unclassifiedSessionReferences(tables []string) []string {
	var missing []string
	for _, table := range tables {
		if strings.Contains(sessions.UntouchedPredicate, "FROM "+table+" WHERE ") {
			continue
		}
		if _, ok := referencesNotWork[table]; ok {
			continue
		}
		missing = append(missing, table)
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
		tables := sessionReferencingTables(t, db)
		require.NotEmpty(t, tables)
		for _, missing := range unclassifiedSessionReferences(tables) {
			t.Errorf("table %s references class sessions; add it to untouchedPredicate if a row there means someone "+
				"worked on the session, or to referencesNotWork with the reason it does not", missing)
		}
		for table := range referencesNotWork {
			require.Contains(t, tables, table, "referencesNotWork lists %s, which no longer references sessions", table)
		}
	})

	errRollback := errors.New("rollback")
	for name, ddl := range map[string]string{
		"a foreign key under any column name": `CREATE TABLE session_extras (
			id UUID PRIMARY KEY,
			lesson UUID NOT NULL REFERENCES class_sessions(id))`,
		"a session_id column with no foreign key": `CREATE TABLE session_extras (
			id UUID PRIMARY KEY,
			session_id UUID NOT NULL)`,
	} {
		t.Run("catches "+name, func(t *testing.T) {
			err := db.Transaction(func(tx *gorm.DB) error {
				require.NoError(t, tx.Exec(ddl).Error)
				require.Equal(t, []string{"session_extras"}, unclassifiedSessionReferences(sessionReferencingTables(t, tx)))
				return errRollback
			})
			require.ErrorIs(t, err, errRollback)
		})
	}
}

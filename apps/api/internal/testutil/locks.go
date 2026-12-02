package testutil

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// BackendPID returns the server process id behind db, which must be pinned
// to one connection — a transaction from db.Begin, or the one a
// database.FromContext call resolves inside a transaction callback.
func BackendPID(t testing.TB, db *gorm.DB) int {
	t.Helper()
	var pid int
	if err := db.Raw(`SELECT pg_backend_pid()`).Scan(&pid).Error; err != nil {
		t.Fatalf("read backend pid: %v", err)
	}
	return pid
}

// WaitForBlockedBy blocks until some backend waits on a lock held by the
// backend holderPID and returns the statement it is waiting in, failing the
// test after five seconds. Keying on the holder, rather than on any backend
// in a lock wait, keeps parallel tests sharing the server from satisfying
// each other's waits.
func WaitForBlockedBy(t testing.TB, db *gorm.DB, holderPID int) string {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		var queries []string
		if err := db.Raw(`SELECT query FROM pg_stat_activity
			WHERE ? = ANY(pg_blocking_pids(pid))`, holderPID).Scan(&queries).Error; err != nil {
			t.Fatalf("poll lock waiters: %v", err)
		}
		if len(queries) > 0 {
			return queries[0]
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("no backend ever waited on a lock held by backend %d", holderPID)
	return ""
}

// SessionRemover stands in for a timetable reconciliation about to remove
// a session. It takes reconciliation's locks in reconciliation's order — the
// session's class row FOR UPDATE, then the session row FOR UPDATE — on its
// own transaction, and holds them until RemoveAndCommit.
type SessionRemover struct {
	tx        *gorm.DB
	sessionID uuid.UUID
	// PID is the remover's backend, for WaitForBlockedBy.
	PID int
}

// BeginSessionRemoval opens the remover's transaction and takes only its
// first lock, the class row; LockSession takes the second. The transaction
// rolls back at cleanup unless RemoveAndCommit ran.
func BeginSessionRemoval(t testing.TB, db *gorm.DB, sessionID uuid.UUID) *SessionRemover {
	t.Helper()
	tx := db.Begin()
	if tx.Error != nil {
		t.Fatalf("begin remover: %v", tx.Error)
	}
	t.Cleanup(func() { tx.Rollback() })
	if err := tx.Exec(`SELECT id FROM classes
		WHERE id = (SELECT class_id FROM class_sessions WHERE id = ?) FOR UPDATE`, sessionID).Error; err != nil {
		t.Fatalf("lock class: %v", err)
	}
	return &SessionRemover{tx: tx, sessionID: sessionID, PID: BackendPID(t, tx)}
}

// LockSessionForRemoval is BeginSessionRemoval followed by LockSession: the
// remover holds both locks when it returns.
func LockSessionForRemoval(t testing.TB, db *gorm.DB, sessionID uuid.UUID) *SessionRemover {
	t.Helper()
	r := BeginSessionRemoval(t, db, sessionID)
	r.LockSession(t)
	return r
}

// LockSession takes the session row FOR UPDATE. It fails the test if the
// lock cannot be granted, a deadlock included.
func (r *SessionRemover) LockSession(t testing.TB) {
	t.Helper()
	if err := r.tx.Exec(`SELECT id FROM class_sessions WHERE id = ? FOR UPDATE`, r.sessionID).Error; err != nil {
		t.Fatalf("lock session: %v", err)
	}
}

// RemoveAndCommit soft-deletes the session and commits, releasing the locks.
func (r *SessionRemover) RemoveAndCommit(t testing.TB) {
	t.Helper()
	if err := r.tx.Exec(`UPDATE class_sessions SET deleted_at = now() WHERE id = ?`, r.sessionID).Error; err != nil {
		t.Fatalf("remove session: %v", err)
	}
	if err := r.tx.Commit().Error; err != nil {
		t.Fatalf("commit removal: %v", err)
	}
}

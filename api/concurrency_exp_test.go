package main

import (
	"database/sql"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func loadK90Seed(t *testing.T, db *sql.DB) {
	t.Helper()
	if _, err := db.Exec(`DROP SCHEMA public CASCADE; CREATE SCHEMA public;`); err != nil {
		t.Fatalf("reset schema: %v", err)
	}
	for _, rel := range []string{filepath.Join("..", "db", "01_schema.sql"), filepath.Join("..", "db", "seeds", "concurrency_k90.sql")} {
		b, err := os.ReadFile(rel)
		if err != nil {
			t.Fatalf("read %s: %v", rel, err)
		}
		if _, err := db.Exec(string(b)); err != nil {
			t.Fatalf("exec %s: %v", rel, err)
		}
	}
}

// TestLecture18K90ConcurrencyBothDirections deterministically verifies the Lecture 18
// schedule on K90 (remaining = 1 portion) for both T1-commit and T1-rollback outcomes.
func TestLecture18K90ConcurrencyBothDirections(t *testing.T) {
	db := openTestDB(t)
	t.Cleanup(func() { resetDemoDB(t, db) })

	runCase := func(t *testing.T, t1ShouldCommit bool) {
		loadK90Seed(t, db)

		tx1, err := db.Begin()
		if err != nil {
			t.Fatalf("begin tx1: %v", err)
		}
		defer tx1.Rollback()

		// Step 1: T1 locks order O901 and batch K90, reads remaining = 1.
		var status1 string
		if err := tx1.QueryRow(`SELECT status FROM food_order WHERE id = 'O901' FOR UPDATE`).Scan(&status1); err != nil {
			t.Fatalf("tx1 lock O901: %v", err)
		}
		var item1 string
		if err := tx1.QueryRow(`SELECT item_id FROM kitchen_batch WHERE id = 'K90' FOR UPDATE`).Scan(&item1); err != nil {
			t.Fatalf("tx1 lock K90: %v", err)
		}
		var rem1 int
		if err := tx1.QueryRow(`SELECT remaining FROM available_batch WHERE id = 'K90'`).Scan(&rem1); err != nil || rem1 != 1 {
			t.Fatalf("tx1 expected remaining=1, got rem=%d err=%v", rem1, err)
		}

		// Launch T2 concurrently: locks O902, then blocks waiting on K90 FOR UPDATE.
		t2Started := make(chan struct{})
		type t2Result struct {
			remainingSeen int
			committed     bool
			err           error
		}
		t2Done := make(chan t2Result, 1)

		go func() {
			tx2, err := db.Begin()
			if err != nil {
				t2Done <- t2Result{err: err}
				return
			}
			defer tx2.Rollback()

			var status2 string
			if err := tx2.QueryRow(`SELECT status FROM food_order WHERE id = 'O902' FOR UPDATE`).Scan(&status2); err != nil {
				t2Done <- t2Result{err: err}
				return
			}
			close(t2Started)

			// Blocks here until T1 commits or rolls back.
			var item2 string
			if err := tx2.QueryRow(`SELECT item_id FROM kitchen_batch WHERE id = 'K90' FOR UPDATE`).Scan(&item2); err != nil {
				t2Done <- t2Result{err: err}
				return
			}
			// Under READ COMMITTED, this statement sees T1's committed serving (or lack thereof).
			var rem2 int
			if err := tx2.QueryRow(`SELECT remaining FROM available_batch WHERE id = 'K90'`).Scan(&rem2); err != nil {
				t2Done <- t2Result{err: err}
				return
			}
			if rem2 < 1 {
				_ = tx2.Rollback()
				t2Done <- t2Result{remainingSeen: rem2, committed: false}
				return
			}
			var line2 int64
			if err := tx2.QueryRow(`SELECT id FROM order_line WHERE order_id = 'O902'`).Scan(&line2); err != nil {
				t2Done <- t2Result{err: err}
				return
			}
			if _, err := tx2.Exec(`INSERT INTO serving(line_id, batch_id, qty) VALUES ($1, 'K90', 1)`, line2); err != nil {
				t2Done <- t2Result{err: err}
				return
			}
			if _, err := tx2.Exec(`UPDATE food_order SET status = 'delivery' WHERE id = 'O902'`); err != nil {
				t2Done <- t2Result{err: err}
				return
			}
			if err := tx2.Commit(); err != nil {
				t2Done <- t2Result{err: err}
				return
			}
			t2Done <- t2Result{remainingSeen: rem2, committed: true}
		}()

		<-t2Started
		// Give T2 a brief moment to enqueue on K90 row lock.
		time.Sleep(100 * time.Millisecond)

		if t1ShouldCommit {
			var line1 int64
			if err := tx1.QueryRow(`SELECT id FROM order_line WHERE order_id = 'O901'`).Scan(&line1); err != nil {
				t.Fatalf("tx1 line O901: %v", err)
			}
			if _, err := tx1.Exec(`INSERT INTO serving(line_id, batch_id, qty) VALUES ($1, 'K90', 1)`, line1); err != nil {
				t.Fatalf("tx1 insert serving: %v", err)
			}
			if _, err := tx1.Exec(`UPDATE food_order SET status = 'delivery' WHERE id = 'O901'`); err != nil {
				t.Fatalf("tx1 update O901: %v", err)
			}
			if err := tx1.Commit(); err != nil {
				t.Fatalf("tx1 commit: %v", err)
			}
		} else {
			if err := tx1.Rollback(); err != nil {
				t.Fatalf("tx1 rollback: %v", err)
			}
		}

		res := <-t2Done
		if res.err != nil {
			t.Fatalf("tx2 error: %v", res.err)
		}

		var s901, s902 string
		var k90Rem, servingCount int
		_ = db.QueryRow(`SELECT status FROM food_order WHERE id = 'O901'`).Scan(&s901)
		_ = db.QueryRow(`SELECT status FROM food_order WHERE id = 'O902'`).Scan(&s902)
		_ = db.QueryRow(`SELECT remaining FROM available_batch WHERE id = 'K90'`).Scan(&k90Rem)
		_ = db.QueryRow(`SELECT count(*) FROM serving WHERE batch_id = 'K90'`).Scan(&servingCount)

		if t1ShouldCommit {
			if res.remainingSeen != 0 || res.committed {
				t.Fatalf("Case A (T1 commit): expected T2 remainingSeen=0 committed=false, got %+v", res)
			}
			if s901 != "delivery" || s902 != "pending" || k90Rem != 0 || servingCount != 1 {
				t.Fatalf("Case A final state mismatch: O901=%s O902=%s rem=%d servings=%d", s901, s902, k90Rem, servingCount)
			}
		} else {
			if res.remainingSeen != 1 || !res.committed {
				t.Fatalf("Case B (T1 rollback): expected T2 remainingSeen=1 committed=true, got %+v", res)
			}
			if s901 != "pending" || s902 != "delivery" || k90Rem != 0 || servingCount != 1 {
				t.Fatalf("Case B final state mismatch: O901=%s O902=%s rem=%d servings=%d", s901, s902, k90Rem, servingCount)
			}
		}
	}

	t.Run("CaseA_T1Commits_T2SeesZeroAndRollsBack", func(t *testing.T) {
		runCase(t, true)
	})
	t.Run("CaseB_T1RollsBack_T2SeesOneAndCommits", func(t *testing.T) {
		runCase(t, false)
	})
}

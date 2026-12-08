# Lecture 18: Concurrency Control Experiment (`K90` Last 1 Portion)

## 1. Scenario & Invariant

Seed `db/seeds/concurrency_k90.sql` sets up:
- Kitchen batch `K90` (`M11`, `produced = 1`, `remaining = 1`)
- Two awaiting-dispatch orders `O901` and `O902`, each ordering `M11 × 1` and both already assigned courier `D11`.

**Business Invariant**: Total dispatched portions from `K90` across all `serving` rows must never exceed `kitchen_batch.produced` (`1`). Because `O901` and `O902` have distinct `order_line.id` values, the primary key `serving(line_id, batch_id)` **cannot** by itself prevent overselling.

## 2. Lock Protocol

Every dispatch transaction under PostgreSQL's default `READ COMMITTED` isolation level:
1. Locks the target `food_order` row (`FOR UPDATE`).
2. Locks all referenced `kitchen_batch` rows in **ascending `batch_id` order** (`FOR UPDATE`) to prevent deadlocks across multi-batch dispatches.
3. Re-reads `available_batch.remaining` *after* acquiring the batch lock (under `READ COMMITTED`, each statement takes a fresh snapshot and therefore observes rows committed by the prior lock holder).
4. Inserts `serving` and updates `food_order.status = 'delivery'` atomically if `remaining >= qty`, otherwise rolls back.

## 3. Verified Two-Direction Execution (`api/concurrency_exp_test.go`)

Executed via `cd api && go test -v -run TestLecture18K90ConcurrencyBothDirections`:

| Case | Schedule | T2 Observed `remaining` | Final `O901` | Final `O902` | `K90` Remaining / Servings | Result |
|---|---|---|---|---|---|---|
| **Case A (T1 Commits)** | T1 locks `K90` → T2 blocks on `K90` → T1 inserts `serving` & commits → T2 acquires lock | `0` (T2 rolls back) | `delivery` | `pending` | `0` / `1` | **PASS** |
| **Case B (T1 Rolls Back)** | T1 locks `K90` → T2 blocks on `K90` → T1 rolls back → T2 acquires lock | `1` (T2 commits) | `pending` | `delivery` | `0` / `1` | **PASS** |

## 4. Reflection

- For shared kitchen batches, this protocol guarantees serializable-equivalent outcomes (equivalent to either `T1 → T2` or `T2 → T1`) and zero overselling.
- Note that `READ COMMITTED` + explicit `kitchen_batch` row locks enforces this specific cross-row invariant only when **all** write paths that consume batch inventory follow the same locking protocol; `READ COMMITTED` itself does not provide database-wide serializability.

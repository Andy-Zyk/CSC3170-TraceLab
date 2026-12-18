# TraceLab — Campus Food Ordering & Ingredient Lot Traceability

CSC3170 Course Project (**CUHK(SZ) Campus Food Ordering System**). Students register, place/edit single- or multi-dish food orders, and confirm receipt; administrators assign couriers, dispatch meals from specific kitchen batches, trace affected orders by ingredient lot, and manage stores/couriers.

> 中文文档见 [`README_zh.md`](README_zh.md).

## Architecture

The system runs as **three independent processes** with strict client–server separation:

```text
React 19 + Vite (127.0.0.1:5173)  ──/api/*──▶  Go HTTP API (127.0.0.1:8081)  ──SQL──▶  PostgreSQL 17 (127.0.0.1:15432)
```

| Layer | Path | Responsibility |
|---|---|---|
| **Database** | `db/`, `compose.yaml` | Schema, constraints, `available_batch` view, and 3 resettable datasets (`demo`, `example`, `k90`) |
| **Backend API** | `api/` | Auth/RBAC, order & CRUD endpoints, ACID transactions, ordered batch locking, traceability SQL, live SQL logging |
| **Frontend** | `web/` | Student & Admin workspaces, multi-item cart, order details/traceability modals, light/dark theme |
| **Experiments** | `experiments/`, `scripts/` | 100k-row reverse-index `EXPLAIN (ANALYZE, BUFFERS)` report & Lecture 18 `K90` concurrency study |

## Core Design & Graded Features

### Database & Backend Engineering
- **Normalized Schema (`db/01_schema.sql`)**: 10 BCNF/3NF tables (`account`, `store`, `menu_item`, `courier`, `food_order`, `order_line`, `ingredient_lot`, `kitchen_batch`, `batch_input`, `serving`) plus `available_batch` view (`cooked_qty - served_qty`).
- **Integrity & Derived Totals**: Authoritative server-side price lookup and `order_line.unit_cents` snapshots; order totals are always computed as `SUM(qty * unit_cents)`. Protected by composite keys, `CHECK` constraints, and `ON DELETE RESTRICT` on referenced stores/couriers.
- **Security & RBAC (`api/`)**: Only the Go server connects to PostgreSQL. Passwords use `pgcrypto` salted bcrypt hashes; sessions use `HttpOnly` cookies enforcing strict `student` vs. `admin` isolation.
- **ACID Transactions & Concurrency**: `POST /api/orders/{id}/dispatch` runs under `READ COMMITTED`, locks `food_order FOR UPDATE`, then locks `kitchen_batch` rows in ascending `batch_id` order to prevent deadlocks and overselling the last portion.
- **Fan-Out-Free Aggregation**: Order detail and lot-traceability queries aggregate `serving` and `batch_input` in subqueries per `order_line`, preventing total inflation across multi-batch servings.
- **Performance & Concurrency Studies**:
  - **Reverse-Index Benchmark** (`experiments/index_experiment.md`): 100,010-row `EXPLAIN (ANALYZE, BUFFERS)` study achieving **11.9× speedup** (10.28 ms → 0.86 ms, −70% buffer hits) on selective lots (`0.02%`) and analyzing PostgreSQL's cost-based Hash Join fallback on common lots (`40%`).
  - **Concurrency Study** (`experiments/concurrency_experiment.md`): Deterministic two-direction `K90` last-portion contention test (1 succeeds, 1 rejected with HTTP 409, zero negative inventory).

### Feature Matrix (Official Test Set & Extensions)
| Role | Implemented Features |
|---|---|
| **Student** | Login (`F-U1`), self-registration, profile editing; browse menu & place single-dish or same-store multi-dish cart orders (`F-U5*`); edit pending orders (preserving historical `unit_cents`); confirm receipt (`F-U6`); status filters (`F-U2`, `F-U7`); status-guard checks rejecting edits in delivery (`F-U3*`) and premature receipt (`F-U4`) accessible inside **View Order Details**. |
| **Admin** | Login (`F-A1`); filter orders by status (`F-A2`); assign couriers with FK validation (`F-A3` 404 / `F-A4`); multi-batch dispatch (`F-A5`); full order & kitchen-batch lineage modal (`F-A6*`); reverse **Ingredient Lot Traceability** (`L17` / `L18`); Store & Courier CRUD with `RESTRICT` protection. |

## Prerequisites & Third-Party Dependencies

- **Required Tools**: Docker Desktop / Docker Compose v2, Go 1.22+, Node.js 22.12+ (with `npm`).
- **Third-Party Dependencies** (declared in `compose.yaml`, `api/go.mod`, `web/package.json`):
  - **Database**: `postgres:17-alpine` (with built-in `pgcrypto` extension).
  - **Backend**: `github.com/lib/pq` (PostgreSQL driver); HTTP routing and sessions use the Go standard library.
  - **Frontend**: `react`, `react-dom`, `vite`, `typescript`, `@types/react`, `@types/react-dom`.

## Local Deployment & Verification

### 1. Start All Three Processes

1. **Start PostgreSQL** (listens on `127.0.0.1:15432`; automatically loads schema & official Test Set `demo` seed):
   ```sh
   docker compose up -d --wait
   ```
2. **Start the Go API server** (Terminal 1; optionally enable live ANSI-highlighted SQL logs with `TRACELAB_LOG_SQL=1`):
   ```sh
   cd api
   go run .
   ```
   *(PowerShell SQL log: `$env:TRACELAB_LOG_SQL="1"; go run .` · macOS/Linux: `TRACELAB_LOG_SQL=1 go run .`)*
3. **Start the React/Vite frontend** (Terminal 2):
   ```sh
   npm --prefix web ci
   npm --prefix web run dev
   ```
4. Open **<http://127.0.0.1:5173>** in your browser.

> **One-Command Dev Startup**: Windows PowerShell `.\scripts\dev.ps1` · macOS/Linux `make dev`.  
> **Clean Stop**: `docker compose down -v` stops and removes the local database volume.

### 2. Seeded Demo Accounts (Official Test Set)

| Role | Username | Password | Pre-Seeded State |
|---|---|---|---|
| **Student** | `zhen001` | `Zhen12345` | `O501` (`M11 × 1`, `In delivery`, `D11`, `K30`/`L18`), `O502` (`M12 × 1`, `Awaiting dispatch`) |
| **Admin** | `jia001` | `Jia12345` | Open in an incognito window to test Student & Admin simultaneously; `K31`/`K32` (`L17`) ready to dispatch |

### 3. Reset Datasets & Run Automated Tests / Experiments

- **Reset database** (`demo` default, `example` for `S01`/`S02`, or `k90` for concurrency seed):
  - Windows: `.\scripts\reset-db.ps1` (`-Dataset example` / `-Dataset k90`)
  - macOS/Linux: `make reset-demo` / `make reset-example` / `make reset-k90`
  - The Makefile reset targets recreate the local database volume. Save any local demo records you want to keep before switching datasets. For test-only work, use the isolated Go test suites below.
- **Run all 9 Go integration & concurrency test suites** (creates/drops isolated temporary DBs — never modifies live `tracelab` data; covers `F-U1`–`F-A6*`, Example Set `F01–F25` + `F-E1–F-E4`, RBAC, multi-item cart/edit, CRUD, migration, and `K90` concurrency):
  ```sh
  cd api
  go test -v -count=1 ./...
  ```
- **Reproduce 100k-row reverse-index experiment** (`experiments/index_experiment.md`):
  - Windows: `.\scripts\run-index-exp.ps1` · macOS/Linux: `make exp-index`

# TraceLab — Campus Food Ordering & Ingredient Lot Traceability

CSC3170 Course Project (**CUHK(SZ) Food Ordering System**). Students place, edit, and confirm receipt of food orders; administrators assign couriers, dispatch orders from specific kitchen batches, and trace affected orders back to ingredient lots.

## Architecture

The system runs as **separate client, server, and database processes**:

- **Database**: PostgreSQL 17 (`compose.yaml`, initialized automatically from `db/01_schema.sql` and `db/02_seed.sql`).
- **Backend API**: Go 1.22+ HTTP server (`api/`), listening on `127.0.0.1:8081` — the only component that connects to PostgreSQL.
- **Frontend Web Client**: React 19 + TypeScript + Vite (`web/`), listening on `127.0.0.1:5173` and proxying `/api/*` to the Go API server.

## Prerequisites

- Docker Desktop / Docker Compose v2
- Go 1.22+
- Node.js 22.12+ and npm

### Third-Party Dependencies

All third-party dependencies are declared in `compose.yaml`, `api/go.mod` (`api/go.sum`), and `web/package.json` (`web/package-lock.json`):

- **Database**: `postgres:17-alpine` with built-in PostgreSQL extension `pgcrypto` (bcrypt password hashing).
- **Backend (Go)**: `github.com/lib/pq` (PostgreSQL driver); all HTTP routing and session handling use the Go standard library.
- **Frontend (TypeScript/React)**: `react`, `react-dom`, `vite`, `typescript`, `@types/react`, `@types/react-dom` (plus optional Google Fonts `Newsreader`, `Inter`, `JetBrains Mono` with offline system font fallbacks).

## Quick Start

### Option A: Cross-Platform Manual Startup (Recommended for Client–Server Verification)

1. **Start PostgreSQL** (loads schema and official Test Set seed data automatically):
   ```sh
   docker compose up -d --wait
   ```
2. **Start the Go API server** (Terminal 1; optionally set `TRACELAB_LOG_SQL=1` to print parameterized SQL statements for demo inspection):
   ```sh
   cd api
   go run .
   ```
3. **Start the React/Vite client** (Terminal 2):
   ```sh
   npm --prefix web ci
   npm --prefix web run dev
   ```
4. Open <http://127.0.0.1:5173> in your browser.

### Option B: One-Command Dev Scripts

- **Windows (PowerShell)**:
  ```powershell
  .\scripts\dev.ps1
  ```
- **macOS / Linux**:
  ```sh
  make dev
  ```

## Resetting & Switching Datasets

Three independent resettable datasets are included (`demo` official Test Set, `example` Example Set, and `k90` Lecture 18 concurrency seed):

- **Windows (PowerShell)**:
  ```powershell
  .\scripts\reset-db.ps1                   # demo (default)
  .\scripts\reset-db.ps1 -Dataset example  # example set (S01/S02)
  .\scripts\reset-db.ps1 -Dataset k90      # Lecture 18 K90 concurrency seed
  ```
- **macOS / Linux**:
  ```sh
  make reset-demo
  make reset-example
  make reset-k90
  ```

## Upgrading an Existing Prototype Database Volume

If you are upgrading an existing PostgreSQL data volume created by the initial single-item prototype (which had `UNIQUE(order_id)` on `order_line`) and want to keep existing accounts and orders, apply the idempotent migration script:

```powershell
Get-Content db\migrations\001_multi_item_order_line.sql -Raw | docker compose exec -T db psql -v ON_ERROR_STOP=1 -U tracelab -d tracelab
```

## Running Automated Tests & Database Experiments

Both `go test` and `scripts\run-index-exp.ps1` create and clean up **isolated temporary PostgreSQL databases** (`tracelab_test_*` and `tracelab_perf_exp`), so running them **never modifies or wipes** your live `tracelab` application database.

With PostgreSQL running (`docker compose up -d --wait`), run all **9 Go integration & concurrency test suites** (official 13-step Test Set, full Example Set `F01–F25` + `F-E1–F-E4`, RBAC/isolation/validation boundaries, multi-item cart/edit/dispatch & price snapshots, student registration & profile updates, admin store create/rename/view/delete & courier CRUD with `RESTRICT`, prototype-to-multi-item non-destructive migration, HTTP concurrent dispatch, and deterministic Lecture 18 `K90` two-direction concurrency):

```sh
cd api
go test -v -count=1 ./...
```

To print parameterized SQL statements during testing or live demo, set `TRACELAB_LOG_SQL=1`.

To reproduce the **Section 6 Reverse-Index `EXPLAIN (ANALYZE, BUFFERS)` Experiment** on the deterministic 100,010-row multi-item `perf` dataset using the exact multi-item Q2 API SQL:

- **Windows (PowerShell)**: `.\scripts\run-index-exp.ps1`
- **macOS / Linux**: `make exp-index` (runs `scripts/run-index-exp.sh`)

Saved results and analysis reports are located in `experiments/index_experiment.md`, `experiments/concurrency_experiment.md`, and `experiments/raw/`.

## Demo Walkthrough (Official Test Set)

Seeded accounts:
- **Student**: `zhen001` / `Zhen12345` (`Xuesheng Zhen`)
- **Admin**: `jia001` / `Jia12345` (`Laoshi Jia`)

Seeded data:
- Stores & Menu: `S11` (`Campus Noodle Shop`) selling `M11` (`Vegetable Noodles`, CNY 16.00) and `M13` (`Braised Egg`, CNY 4.00); `S12` (`Campus Canteen`) selling `M12` (`Chicken Rice`, CNY 18.00) and `M14` (`Iced Lemon Tea`, CNY 6.00).
- Couriers: `D11` exists; `D99` does not exist.
- Orders: `O501` (`M11` × 1, CNY 16.00, `In delivery`, `D11`, from batch `K30` / lot `L18`); `O502` (`M12` × 1, CNY 18.00, `Awaiting dispatch`, unassigned).
- Kitchen batches: `K31` and `K32` each have 1 portion of `M11` using ingredient lot `L17`.

1. **Student workflow (`F-U1`–`F-U7`)**: Log in as `zhen001`, view `O501` and `O502`, attempt to edit `O501` (`F-U3*`, rejected with HTTP 409) and confirm receipt of `O502` (`F-U4`, rejected with HTTP 409), place an order for `M11` × 2 (`F-U5*`, returns `O503` / `O1`, total CNY 32.00), confirm receipt of `O501` (`F-U6`), and verify updated order statuses (`F-U7`).
2. **Admin workflow (`F-A1`–`F-A6`)**: In an incognito window, log in as `jia001`, filter by `Awaiting dispatch` (`F-A2`), try assigning `D99` to `O1` (`F-A3`, rejected with HTTP 404), assign `D11` (`F-A4`), dispatch `O1` with `K31` × 1 and `K32` × 1 (`F-A5`), and click **View Details** on `O1` (`F-A6*`, calls `GET /api/orders/{id}`).
3. **Lot Traceability**: Query ingredient lot `L17` to see `1 affected order, 2 portions, 2 paths (K31 × 1 / K32 × 1)` with order total remaining `CNY 32.00`. Query `L18` to see `O501`.

## Implemented Scope

- **Multi-item Campus Ordering**: Same-store multi-dish cart and single-click ordering with upfront line & total price previews, multi-line editing on pending orders (retaining historical `unit_cents` snapshots while pricing newly added items at current menu prices), and cross-store rejection.
- **Account & Admin Management**: Student self-registration (`student` role only), profile updates (`PATCH /api/me`), and admin store/courier CRUD with foreign-key `ON DELETE RESTRICT` protection.
- **Deadlock-Free Dispatch & Bidirectional Traceability**: Multi-line dispatch locks all referenced `kitchen_batch` rows in ascending `batch_id` order under `READ COMMITTED`, preventing overselling; lot traceability aggregates portions and paths per order without double-counting totals.
- **UI & Accessibility**: Neutral Light/Dark theme with persistent toggle, focused card actions (with Test Set `F-U3*` / `F-U4` guard checks inside Order Details), and focus-trapped accessible modals.

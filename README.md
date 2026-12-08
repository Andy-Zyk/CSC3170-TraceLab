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

## Resetting the Database

Demo batches `K31` and `K32` each have 1 portion. To reset the database volume back to the clean initial seed state before re-running the demo:

- **Windows (PowerShell)**:
  ```powershell
  .\scripts\reset-db.ps1
  ```
- **Any platform**:
  ```sh
  docker compose down -v
  docker compose up -d --wait
  ```

## Demo Walkthrough (Official Test Set)

Seeded accounts:
- **Student**: `zhen001` / `Zhen12345` (`Xuesheng Zhen`)
- **Admin**: `jia001` / `Jia12345` (`Laoshi Jia`)

Seeded data:
- Stores & Menu: `S11` (`Campus Noodle Shop`) selling `M11` (`Vegetable Noodles`, CNY 16.00); `S12` (`Campus Canteen`) selling `M12` (`Chicken Rice`, CNY 18.00).
- Couriers: `D11` exists; `D99` does not exist.
- Orders: `O501` (`M11` × 1, CNY 16.00, `In delivery`, `D11`, from batch `K30` / lot `L18`); `O502` (`M12` × 1, CNY 18.00, `Awaiting dispatch`, unassigned).
- Kitchen batches: `K31` and `K32` each have 1 portion of `M11` using ingredient lot `L17`.

1. **Student workflow (`F-U1`–`F-U7`)**: Log in as `zhen001`, view `O501` and `O502`, attempt to edit `O501` (`F-U3*`, rejected with HTTP 409) and confirm receipt of `O502` (`F-U4`, rejected with HTTP 409), place an order for `M11` × 2 (`F-U5*`, returns `O503` / `O1`, total CNY 32.00), confirm receipt of `O501` (`F-U6`), and verify updated order statuses (`F-U7`).
2. **Admin workflow (`F-A1`–`F-A6`)**: In an incognito window, log in as `jia001`, filter by `Awaiting dispatch` (`F-A2`), try assigning `D99` to `O1` (`F-A3`, rejected with HTTP 404), assign `D11` (`F-A4`), dispatch `O1` with `K31` × 1 and `K32` × 1 (`F-A5`), and click **View Details** on `O1` (`F-A6*`, calls `GET /api/orders/{id}`).
3. **Lot Traceability**: Query ingredient lot `L17` to see `1 affected order, 2 portions, 2 paths (K31 × 1 / K32 × 1)` with order total remaining `CNY 32.00`. Query `L18` to see `O501`.

## Running Automated Tests

With PostgreSQL running (`docker compose up -d --wait`), run the end-to-end Go integration and concurrency test suite (covers the 13-step official Test Set, lot traceability, RBAC/validation boundaries, price snapshot integrity, and concurrent last-portion dispatch):

```sh
cd api
go test -v -count=1 ./...
```

To print the parameterized SQL statements during the test run, set `TRACELAB_LOG_SQL=1`.

## Project Layout

| Path | Description |
|---|---|
| `db/01_schema.sql` | Relational schema, constraints, reverse traceability indexes, and `available_batch` view |
| `db/02_seed.sql` | Official Test Set seed data and kitchen batch / ingredient lot records |
| `api/main.go`, `api/orders.go` | HTTP routing, cookie sessions, RBAC, order lifecycle, dispatch transaction, and traceability SQL |
| `web/src/main.tsx`, `web/src/api.ts`, `web/src/style.css` | React client UI, API client, and styling |
| `compose.yaml` | PostgreSQL 17 service configuration |
| `scripts/dev.ps1`, `scripts/reset-db.ps1`, `Makefile` | Cross-platform development and reset helpers |
| `Design.md` | Full Chinese design document |

## Current Prototype Scope

Each order currently contains a single dish line (`UNIQUE(order_id)` in `order_line`) with arbitrary positive quantity that can be fulfilled across multiple kitchen batches. Prices are stored as integer cents (`price_cents` / `unit_cents`). Student registration, profile editing, store/courier management CRUD, and large-scale index benchmarks are planned for the next iteration.

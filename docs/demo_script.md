# TraceLab — 5:35 English Demo Video Script

> **Strict limit**: Under **6:00** total, **spoken English** throughout.  
> **Before recording**:
> 1. Run `.\scripts\reset-db.ps1` so the database is in the exact clean `demo` seed state (`O501`, `O502`, `K31`/`K32` each remaining 1).
> 2. Start **3 separate processes** in visible terminals (proves client–server separation):
>    - Terminal 1 (DB): `docker compose ps` (shows `tracelab-db-1` healthy on `127.0.0.1:15432`)
>    - Terminal 2 (Go API with SQL logging): `cd api; $env:TRACELAB_LOG_SQL='1'; go run .`
>    - Terminal 3 (Vite Frontend): `npm --prefix web run dev`
> 3. Open two browser windows side-by-side (or switch cleanly): **Normal window** for Student (`zhen001`) and **Incognito window** for Admin (`jia001`). Enlarge terminal and browser fonts to 125–150% so every SQL line and price is crisp.

---

## Segment 1 · Student Workflow (`F-U1`–`F-U7`) — `0:00 – 2:10`

- **0:00–0:15 · Intro + `F-U1` / `F-U2`**
  - *Action*: Sign in as `zhen001` / `Zhen12345` -> show `My Orders` (`O501` In delivery, `M11` × 1, CNY 16.00, courier `D11`; `O502` Awaiting dispatch, `M12` × 1, CNY 18.00, unassigned).
  - *Say*: "Hi, this is TraceLab, my CUHK(SZ) Campus Food Ordering and Ingredient Lot Traceability system. I'll start by logging in as student `zhen001` (`F-U1`). On `My Orders` (`F-U2`), we see two seeded orders: `O501`, one Vegetable Noodles for CNY 16, currently in delivery with courier `D11`; and `O502`, one Chicken Rice for CNY 18, awaiting dispatch."

- **0:15–0:55 · `F-U3★` (Starred: Edit Dispatched Order `O501`)**
  - *Action*: Click **View Order Details** on `O501` -> click **Test Edit Rejection** -> show red toast HTTP 409 error -> point to Terminal 2 SQL log.
  - *Say*: "For starred case `F-U3`, I open `O501` and attempt to edit `M11` to quantity 2. The backend rejects it with HTTP 409. Looking at the Go server SQL log, the transaction first runs `SELECT status, buyer, store_id, courier_id FROM food_order WHERE id = $1 FOR UPDATE` on `O501`. Because the stored status is `delivery` rather than `pending`, the server aborts and rolls back before touching `order_line`, keeping `O501` at 1 portion and CNY 16."

- **0:55–1:10 · `F-U4` (Confirm Receipt Before Dispatch `O502`)**
  - *Action*: Open `O502` details -> click **Test Early Receipt Rejection** -> show red toast HTTP 409 -> close modal.
  - *Say*: "For `F-U4`, attempting to confirm receipt on `O502` while it is still awaiting dispatch is also rejected with HTTP 409, leaving `O502` unchanged."

- **1:10–1:50 · `F-U5★` (Starred: Place Order `M11` × 2 at `S11`)**
  - *Action*: On `Vegetable Noodles (M11)` at `S11`, set Quantity to `2` (shows `2 × CNY 16.00 = CNY 32.00`) -> click **Order Now (CNY 32.00)** -> note returned ID `O503` (referred to as `O1`) -> point to Terminal 2 SQL logs.
  - *Say*: "For starred case `F-U5`, I order 2 portions of `M11` from store `S11`. The system creates order `O503` — which I will refer to as `O1` — with a total of CNY 32. In the SQL log, this runs inside one transaction: first it reads the authoritative `store_id` and `price_cents` (1600) from `menu_item` so the client cannot forge prices; next it inserts the header into `food_order` returning `O503`; finally it inserts into `order_line` storing `qty = 2` and the historical `unit_cents = 1600` snapshot. Order totals are always derived as `SUM(qty * unit_cents)` rather than stored redundantly."

- **1:50–2:10 · `F-U6` & `F-U7` (Confirm Receipt of `O501` & Verify List)**
  - *Action*: Click **Confirm Receipt** on `O501` -> show `My Orders`: `O501` Completed, `O502` and `O503` Awaiting dispatch.
  - *Say*: "For `F-U6`, I confirm receipt of `O501`. Refreshing `My Orders` (`F-U7`), `O501` is now Completed, while `O502` and our new order `O503` remain Awaiting dispatch."

---

## Segment 2 · Administrator Workflow (`F-A1`–`F-A6`) — `2:10 – 3:50`

- **2:10–2:25 · `F-A1` & `F-A2`**
  - *Action*: Switch to Incognito window -> sign in as `jia001` / `Jia12345` -> click **Awaiting dispatch** filter pill -> shows only `O502` and `O503`.
  - *Say*: "Now in a separate incognito session, I log in as administrator `jia001` (`F-A1`) and filter orders by `Awaiting dispatch` (`F-A2`), showing only `O502` and `O503`."

- **2:25–2:50 · `F-A3` & `F-A4` (Assign `D99` fails, Assign `D11` succeeds)**
  - *Action*: On `O503`, enter `D99` -> click **Assign Courier** -> red toast HTTP 404 (`Courier does not exist`), courier stays `Not assigned`. Then enter `D11` -> click **Assign Courier** -> succeeds, status still `Awaiting dispatch`.
  - *Say*: "For `F-A3`, assigning nonexistent courier `D99` to `O503` is rejected with HTTP 404 via an `EXISTS` check and foreign-key constraint, keeping courier unassigned. For `F-A4`, assigning valid courier `D11` succeeds while keeping the status at Awaiting dispatch."

- **2:50–3:10 · `F-A5` (Dispatch `O503` from `K31` × 1 and `K32` × 1)**
  - *Action*: On `O503`, enter `1` in `Batch K31 (1 remaining)` and `1` in `Batch K32 (1 remaining)` -> click **Dispatch Order** -> `O503` moves to `In delivery`.
  - *Say*: "For `F-A5`, `M11` spans two kitchen batches, `K31` and `K32`, each with 1 portion left. I allocate 1 portion from each and dispatch `O503`, moving it to `In delivery`."

- **3:10–3:50 · `F-A6★` (Starred: View Order Details of `O503`)**
  - *Action*: Filter to `In delivery` (or `All`) -> click **View Order Details** on `O503` -> show `S11`, `M11 × 2 = CNY 32.00`, `D11`, `In delivery`, batches `K31` & `K32` both from `L17` -> point to Terminal 2 `GET /api/orders/O503` SQL.
  - *Say*: "For starred case `F-A6`, opening `O503` calls `GET /api/orders/O503`. Look at the SQL: it inner-joins `food_order` with `store`, left-joins `courier` so unassigned orders still render, and aggregates `order_line` joined with `menu_item` to compute `total_cents = SUM(qty * unit_cents)`. Crucially, `serving` and `batch_input` are aggregated in correlated subqueries per line rather than flat-joined before summing—so even though `O503` came from two batches `K31` and `K32`, its total stays CNY 32, not CNY 64."

---

## Segment 3 · Backend & System Design — `3:50 – 4:45`

- **3:50–4:45 · 3 Processes + Request Lifecycle Trace**
  - *Action*: Briefly show the 3 running terminals (PostgreSQL container, Go API on `8081`, Vite on `5173`) + Browser DevTools Network tab showing `/api/orders/O503/dispatch` -> point to the `DISPATCH` SQL lines in Terminal 2.
  - *Say*: "For backend design, the React/Vite client on port 5173, the Go HTTP server on port 8081, and PostgreSQL 17 on port 15432 run as separate processes; only Go connects to PostgreSQL. Authentication uses `pgcrypto` bcrypt salted hashes and `HttpOnly`, `SameSite=Strict` cookies with role checks on every route. Tracing our `POST /api/orders/O503/dispatch` request: Go authenticates the admin cookie, starts a `READ COMMITTED` transaction, locks `food_order` `FOR UPDATE`, then locks all referenced `kitchen_batch` rows in ascending `batch_id` order (`K31` then `K32`) to prevent deadlocks. After acquiring each lock, it re-reads `available_batch.remaining` so concurrent admins competing for the last portion cannot oversell, inserts into `serving`, updates status to `delivery`, and commits atomically."

---

## Segment 4 · Lot Traceability, Index Experiment & Reflection — `4:45 – 5:40`

- **4:45–5:10 · Bidirectional Traceability (`L17` vs `L18`)**
  - *Action*: Click **Find L17** chip (or switch to `Find Orders by Ingredient Lot` tab and query `L17`) -> shows **1 affected order (`O503`), 2 portions, 2 paths (`K31`, `K32`), Order Total CNY 32.00**. Then query `L18` -> shows **`O501`, 1 portion, 1 path (`K30`), CNY 16.00**.
  - *Say*: "Finally, let's trace ingredient lot `L17`. Even though both `O501` and `O503` ordered Vegetable Noodles `M11`, querying `L17` returns only `O503` — 1 order, 2 portions, 2 paths (`K31` and `K32`) with total CNY 32 — while `O501` traces to the earlier lot `L18`. Filtering only by dish name would have falsely recalled `O501`."

- **5:10–5:40 · Index Experiment & Reflection**
  - *Action*: Briefly display `experiments/index_experiment.md` table on screen.
  - *Say*: "To analyze reverse-lookup performance, I ran a 100,000-order `EXPLAIN (ANALYZE, BUFFERS)` benchmark with composite indexes `batch_input(lot_id, batch_id)` and `serving(batch_id, line_id)`. For a high-selectivity lot (`L_RARE`, 0.02%), execution dropped from 10.28 ms to 0.86 ms — an 11.9× speedup with 70% fewer buffer hits. For a 40% lot (`L_COMMON`), PostgreSQL deliberately ignored the `serving` index and chose Sequential Scan + Hash Join, and our correlated `SubPlan` computing per-order totals accounted for 98% of buffer hits. A clear next improvement for bulk recalls is pre-aggregating `order_line` in a CTE with a Hash Join. Thank you for watching!"

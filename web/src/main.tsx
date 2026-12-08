import { useEffect, useState, type FormEvent } from "react";
import { createRoot } from "react-dom/client";
import {
  api,
  money,
  states,
  type Batch,
  type Dish,
  type Hit,
  type Order,
  type User,
} from "./api";
import "./style.css";

type Run = (work: () => Promise<void>) => void;

function OrderCard({
  order: o,
  admin,
  menu,
  batches,
  action,
  onInspect,
  onTraceLot,
}: {
  order: Order;
  admin: boolean;
  menu: Dish[];
  batches: Batch[];
  action: (path: string, body: unknown, successMsg?: string) => void;
  onInspect: (orderId: string) => void;
  onTraceLot?: (lotId: string) => void;
}) {
  const [lineQtys, setLineQtys] = useState<Record<string, number>>(() =>
    Object.fromEntries(o.lines.map((l) => [l.item, l.qty])),
  );
  const [addItem, setAddItem] = useState("");
  const [courier, setCourier] = useState(o.courier_id ?? "");
  const [allocation, setAllocation] = useState<
    Record<string, Record<string, number>>
  >({});

  useEffect(() => {
    setLineQtys(Object.fromEntries(o.lines.map((l) => [l.item, l.qty])));
  }, [o.lines]);

  useEffect(() => {
    setCourier(o.courier_id ?? "");
  }, [o.courier_id]);

  useEffect(() => {
    setAllocation({});
  }, [o.id, o.status]);

  const send = (op: string, body: unknown = {}, msg?: string) =>
    action("orders/" + o.id + "/" + op, body, msg);

  const storeDishes = menu.filter((d) => d.store_id === o.store_id);
  const addableDishes = storeDishes.filter((d) => !(d.id in lineQtys));
  const totalBatches = o.lines.reduce((acc, l) => acc + l.sources.length, 0);

  return (
    <article>
      <div className="line">
        <code>{o.id}</code>
        <span className={"status " + o.status}>{states[o.status]}</span>
      </div>
      <div className="order-lines">
        {o.lines.map((l) => (
          <div key={l.item} className="line">
            <strong>
              {l.dish} <small>({l.item}) × {l.qty}</small>
            </strong>
            <span>{money(l.line_total_cents)}</span>
          </div>
        ))}
      </div>
      <div className="line">
        <span>
          {o.store_id} · {o.store} · Courier: {o.courier_id ?? "Unassigned"}
        </span>
        <strong>{money(o.total_cents)}</strong>
      </div>
      <div className="controls detail-row">
        <button type="button" onClick={() => onInspect(o.id)}>
          View Details
        </button>
      </div>
      <details>
        <summary>
          Serving Sources · {totalBatches}{" "}
          {totalBatches === 1 ? "batch" : "batches"}
        </summary>
        {totalBatches ? (
          o.lines.map((l) =>
            l.sources.map((s) => (
              <p key={l.item + "-" + s.batch}>
                <code>{l.item}</code> → <code>{s.batch}</code> · {s.qty}{" "}
                {s.qty === 1 ? "portion" : "portions"} · Lots:{" "}
                {s.lots.map((lotId) =>
                  admin && onTraceLot ? (
                    <button
                      key={lotId}
                      type="button"
                      className="link-chip"
                      onClick={() => onTraceLot(lotId)}
                    >
                      {lotId}
                    </button>
                  ) : (
                    <code key={lotId} className="lot-tag">
                      {lotId}
                    </code>
                  ),
                )}
              </p>
            )),
          )
        ) : (
          <p>Not dispatched yet</p>
        )}
      </details>

      {!admin && o.status !== "completed" && (
        <div className="ops">
          {Object.entries(lineQtys).map(([itemId, q]) => {
            const dishName =
              o.lines.find((l) => l.item === itemId)?.dish ??
              storeDishes.find((d) => d.id === itemId)?.name ??
              itemId;
            return (
              <div key={itemId} className="controls">
                <label>
                  {dishName} ({itemId}){" "}
                  <input
                    type="number"
                    min="1"
                    value={q}
                    onChange={(e) =>
                      setLineQtys({ ...lineQtys, [itemId]: +e.target.value })
                    }
                  />
                </label>
                {Object.keys(lineQtys).length > 1 && (
                  <button
                    type="button"
                    className="muted-btn"
                    onClick={() => {
                      const next = { ...lineQtys };
                      delete next[itemId];
                      setLineQtys(next);
                    }}
                  >
                    Remove
                  </button>
                )}
              </div>
            );
          })}
          {o.status === "pending" && addableDishes.length > 0 && (
            <div className="controls">
              <select
                value={addItem}
                onChange={(e) => setAddItem(e.target.value)}
              >
                <option value="">Add dish from {o.store_id}...</option>
                {addableDishes.map((d) => (
                  <option key={d.id} value={d.id}>
                    {d.id} · {d.name} ({money(d.price_cents)})
                  </option>
                ))}
              </select>
              <button
                type="button"
                disabled={!addItem}
                onClick={() => {
                  if (!addItem) return;
                  setLineQtys({ ...lineQtys, [addItem]: 1 });
                  setAddItem("");
                }}
              >
                + Add
              </button>
            </div>
          )}
          <div className="controls">
            <button
              type="button"
              className={o.status === "pending" ? "" : "muted-btn"}
              onClick={() =>
                send(
                  "edit",
                  {
                    items: Object.entries(lineQtys).map(([item, qty]) => ({
                      item,
                      qty,
                    })),
                  },
                  `Order ${o.id} updated`,
                )
              }
            >
              Update Order
            </button>
            <button
              type="button"
              className={o.status === "delivery" ? "primary" : "muted-btn"}
              onClick={() =>
                send("receive", {}, `Order ${o.id} marked as Completed`)
              }
            >
              Confirm Receipt
            </button>
          </div>
        </div>
      )}

      {admin && o.status === "pending" && (
        <div className="ops">
          <div className="controls">
            <label>
              Courier{" "}
              <input
                placeholder="e.g. D11"
                value={courier}
                onChange={(e) => setCourier(e.target.value)}
              />
            </label>
            <button
              type="button"
              onClick={() =>
                send(
                  "assign",
                  { courier },
                  `Assigned courier ${courier.trim()} to ${o.id}`,
                )
              }
            >
              Assign
            </button>
          </div>
          {o.courier_id && (
            <>
              {o.lines.map((l) => {
                const choices = batches.filter((b) => b.item_id === l.item);
                const itemAlloc = allocation[l.item] ?? {};
                return (
                  <div key={l.item} className="dispatch-line">
                    <small>
                      {l.dish} ({l.item}) — need {l.qty}
                    </small>
                    <div className="controls">
                      {choices.length ? (
                        choices.map((b) => (
                          <label key={b.id}>
                            {b.id} (rem {b.remaining})
                            <input
                              type="number"
                              min="0"
                              max={b.remaining}
                              value={itemAlloc[b.id] ?? 0}
                              onChange={(e) =>
                                setAllocation({
                                  ...allocation,
                                  [l.item]: {
                                    ...itemAlloc,
                                    [b.id]: +e.target.value,
                                  },
                                })
                              }
                            />
                          </label>
                        ))
                      ) : (
                        <small>No available batches</small>
                      )}
                    </div>
                  </div>
                );
              })}
              <button
                type="button"
                className="primary"
                onClick={() => {
                  const linesPayload: Record<
                    string,
                    Record<string, number>
                  > = {};
                  for (const l of o.lines) {
                    const itemAlloc = allocation[l.item] ?? {};
                    linesPayload[l.item] = Object.fromEntries(
                      Object.entries(itemAlloc).filter(([, n]) => n > 0),
                    );
                  }
                  send(
                    "dispatch",
                    { lines: linesPayload },
                    `Order ${o.id} dispatched`,
                  );
                }}
              >
                Dispatch Order
              </button>
            </>
          )}
        </div>
      )}
    </article>
  );
}

function Trace({
  lot,
  setLot,
  result,
  onQuery,
  onInspect,
}: {
  lot: string;
  setLot: (v: string) => void;
  result: { lot: string; hits: Hit[] } | null;
  onQuery: (lotId: string) => void;
  onInspect: (orderId: string) => void;
}) {
  function submit(e: FormEvent) {
    e.preventDefault();
    const trimmed = lot.trim();
    if (!trimmed) return;
    onQuery(trimmed);
  }
  return (
    <section>
      <h2>Ingredient Lot Traceability</h2>
      <form className="controls" onSubmit={submit}>
        <label>
          Ingredient Lot{" "}
          <input
            required
            placeholder="e.g. L17"
            value={lot}
            onChange={(e) => setLot(e.target.value)}
          />
        </label>
        <button className="primary">Trace Affected Orders</button>
      </form>
      {result && (
        <div className="trace-box">
          <h3>
            Lot <code>{result.lot}</code> · {result.hits.length} affected{" "}
            {result.hits.length === 1 ? "order" : "orders"}
          </h3>
          {result.hits.length === 0 ? (
            <p>No dispatched orders used this ingredient lot.</p>
          ) : (
            result.hits.map((h) => (
              <div key={h.order_id} className="trace-hit">
                <div className="line">
                  <strong>
                    <code>{h.order_id}</code> · {h.dish} · {h.portions}{" "}
                    {h.portions === 1 ? "portion" : "portions"} (
                    {h.paths.length} {h.paths.length === 1 ? "path" : "paths"})
                  </strong>
                  <span>
                    Order Total: <strong>{money(h.total_cents)}</strong> ·{" "}
                    <span className={"status " + h.status}>
                      {states[h.status]}
                    </span>{" "}
                    <button
                      type="button"
                      className="link-chip"
                      onClick={() => onInspect(h.order_id)}
                    >
                      Details
                    </button>
                  </span>
                </div>
                <p>
                  Paths:{" "}
                  {h.paths
                    .map((p) => `${p.batch} (${p.item}) × ${p.qty}`)
                    .join(" / ")}
                </p>
              </div>
            ))
          )}
        </div>
      )}
    </section>
  );
}

function App() {
  const [user, setUser] = useState<User | null>(null);
  const [login, setLogin] = useState("zhen001"),
    [password, setPassword] = useState("Zhen12345");
  const [menu, setMenu] = useState<Dish[]>([]),
    [orders, setOrders] = useState<Order[]>([]),
    [batches, setBatches] = useState<Batch[]>([]);
  const [cart, setCart] = useState<Record<string, number>>({});
  const [selectedOrder, setSelectedOrder] = useState<Order | null>(null);
  const [traceLot, setTraceLot] = useState("L17");
  const [traceResult, setTraceResult] = useState<{
    lot: string;
    hits: Hit[];
  } | null>(null);
  const [notice, setNotice] = useState(""),
    [isError, setIsError] = useState(false),
    [busy, setBusy] = useState(false),
    [filter, setFilter] = useState("");

  async function refresh(u: User) {
    const [m, o, b] = await Promise.all([
      api<Dish[]>("menu"),
      api<Order[]>("orders"),
      u.role === "admin" ? api<Batch[]>("batches") : Promise.resolve([]),
    ]);
    setMenu(m);
    setOrders(o);
    setBatches(b);
  }

  const run: Run = async (work) => {
    setBusy(true);
    setNotice("");
    setIsError(false);
    try {
      await work();
    } catch (e) {
      setIsError(true);
      setNotice(e instanceof Error ? e.message : "Operation failed");
    } finally {
      setBusy(false);
    }
  };

  useEffect(() => {
    let active = true;
    api<User>("me")
      .then(async (u) => {
        if (active) {
          setUser(u);
          await refresh(u);
        }
      })
      .catch(() => {});
    return () => {
      active = false;
    };
  }, []);

  function action(path: string, body: unknown, successMsg?: string) {
    run(async () => {
      const res = await api<{ id?: string }>(path, body);
      await refresh(user!);
      if (selectedOrder) {
        const updated = await api<Order>("orders/" + selectedOrder.id).catch(
          () => null,
        );
        setSelectedOrder(updated);
      }
      if (user?.role === "admin" && traceResult) {
        const hits = await api<Hit[]>(
          "trace/" + encodeURIComponent(traceResult.lot),
        ).catch(() => null);
        if (hits) setTraceResult({ lot: traceResult.lot, hits });
      }
      setNotice(
        res.id ? "Created order " + res.id : (successMsg ?? "Order updated"),
      );
    });
  }

  function inspectOrder(orderId: string) {
    run(async () => {
      const detail = await api<Order>(
        "orders/" + encodeURIComponent(orderId),
      );
      setSelectedOrder(detail);
    });
  }

  function queryLot(lotId: string) {
    setTraceLot(lotId);
    run(async () => {
      const hits = await api<Hit[]>("trace/" + encodeURIComponent(lotId));
      setTraceResult({ lot: lotId, hits });
    });
  }

  function choose(admin: boolean) {
    setLogin(admin ? "jia001" : "zhen001");
    setPassword(admin ? "Jia12345" : "Zhen12345");
  }

  function addToCart(dish: Dish) {
    const existingIds = Object.keys(cart);
    if (existingIds.length > 0) {
      const firstDish = menu.find((d) => d.id === existingIds[0]);
      if (firstDish && firstDish.store_id !== dish.store_id) {
        setIsError(true);
        setNotice(
          `Cart is scoped to ${firstDish.store_id}; clear cart before ordering from ${dish.store_id}`,
        );
        return;
      }
    }
    setCart({ ...cart, [dish.id]: (cart[dish.id] ?? 0) + 1 });
  }

  const cartEntries = Object.entries(cart)
    .map(([id, qty]) => ({ dish: menu.find((d) => d.id === id)!, qty }))
    .filter((e) => e.dish);
  const cartTotal = cartEntries.reduce(
    (sum, e) => sum + e.dish.price_cents * Math.max(0, e.qty),
    0,
  );

  const admin = user?.role === "admin";

  return (
    <main>
      <header>
        <b>TraceLab</b>
        {user && (
          <span>
            {user.name} (<code>{user.id}</code> · {user.role}){" "}
            <button
              onClick={() =>
                run(async () => {
                  await api("logout", {});
                  setUser(null);
                  setCart({});
                  setSelectedOrder(null);
                  setTraceResult(null);
                  setFilter("");
                })
              }
            >
              Log out
            </button>
          </span>
        )}
      </header>
      <fieldset disabled={busy}>
        {!user ? (
          <section className="login">
            <h1>Campus Food Ordering</h1>
            <p>Select a demo account or enter credentials to sign in.</p>
            <div className="controls">
              <button type="button" onClick={() => choose(false)}>
                Student (zhen001)
              </button>
              <button type="button" onClick={() => choose(true)}>
                Admin (jia001)
              </button>
            </div>
            <form
              onSubmit={(e) => {
                e.preventDefault();
                run(async () => {
                  const u = await api<User>("login", {
                    username: login,
                    password,
                  });
                  await refresh(u);
                  setUser(u);
                });
              }}
            >
              <label>
                Username
                <input
                  autoComplete="username"
                  value={login}
                  onChange={(e) => setLogin(e.target.value)}
                />
              </label>
              <label>
                Password
                <input
                  autoComplete="current-password"
                  type="password"
                  value={password}
                  onChange={(e) => setPassword(e.target.value)}
                />
              </label>
              <button className="primary">Log in</button>
            </form>
          </section>
        ) : (
          <>
            <h1>{admin ? "Admin Fulfillment & Traceability" : "Campus Ordering"}</h1>
            {admin ? (
              <Trace
                lot={traceLot}
                setLot={setTraceLot}
                result={traceResult}
                onQuery={queryLot}
                onInspect={inspectOrder}
              />
            ) : (
              <section>
                <h2>Menu</h2>
                <div className="grid">
                  {menu.map((m) => (
                    <article key={m.id}>
                      <code>
                        {m.store_id} · {m.store} · {m.id}
                      </code>
                      <h3>{m.name}</h3>
                      <div className="line">
                        <strong>{money(m.price_cents)}</strong>
                        <button
                          type="button"
                          className="primary"
                          onClick={() => addToCart(m)}
                        >
                          + Add to Cart
                        </button>
                      </div>
                    </article>
                  ))}
                </div>
                {cartEntries.length > 0 && (
                  <div className="detail-panel">
                    <div className="line">
                      <h3>
                        Cart ({cartEntries[0].dish.store_id} ·{" "}
                        {cartEntries[0].dish.store})
                      </h3>
                      <button type="button" onClick={() => setCart({})}>
                        Clear Cart
                      </button>
                    </div>
                    {cartEntries.map(({ dish, qty }) => (
                      <div key={dish.id} className="line">
                        <span>
                          {dish.name} (<code>{dish.id}</code>) ·{" "}
                          {money(dish.price_cents)} each
                        </span>
                        <span className="controls">
                          <input
                            type="number"
                            min="1"
                            value={qty}
                            onChange={(e) =>
                              setCart({ ...cart, [dish.id]: +e.target.value })
                            }
                          />
                          <strong>{money(dish.price_cents * qty)}</strong>
                          <button
                            type="button"
                            className="muted-btn"
                            onClick={() => {
                              const next = { ...cart };
                              delete next[dish.id];
                              setCart(next);
                            }}
                          >
                            ×
                          </button>
                        </span>
                      </div>
                    ))}
                    <div className="line detail-row">
                      <strong>Total: {money(cartTotal)}</strong>
                      <button
                        type="button"
                        className="primary"
                        onClick={() => {
                          const items = cartEntries.map((e) => ({
                            item: e.dish.id,
                            qty: e.qty,
                          }));
                          run(async () => {
                            const res = await api<{ id?: string }>("orders", {
                              items,
                            });
                            setCart({});
                            await refresh(user!);
                            setNotice(
                              res.id
                                ? "Created order " + res.id
                                : "Order created",
                            );
                          });
                        }}
                      >
                        Place Order
                      </button>
                    </div>
                  </div>
                )}
              </section>
            )}

            {selectedOrder && (
              <section className="detail-panel">
                <div className="line">
                  <h2>
                    Order Details · <code>{selectedOrder.id}</code>
                  </h2>
                  <button
                    type="button"
                    onClick={() => setSelectedOrder(null)}
                  >
                    Close
                  </button>
                </div>
                <div className="detail-grid">
                  <p>
                    <strong>Buyer:</strong> <code>{selectedOrder.buyer}</code>
                  </p>
                  <p>
                    <strong>Store:</strong> {selectedOrder.store_id} ·{" "}
                    {selectedOrder.store}
                  </p>
                  <p>
                    <strong>Total:</strong>{" "}
                    <strong>{money(selectedOrder.total_cents)}</strong>
                  </p>
                  <p>
                    <strong>Status:</strong>{" "}
                    <span className={"status " + selectedOrder.status}>
                      {states[selectedOrder.status]}
                    </span>
                  </p>
                  <p>
                    <strong>Courier:</strong>{" "}
                    {selectedOrder.courier_id
                      ? `${selectedOrder.courier_id} (${selectedOrder.courier_name || "Assigned"})`
                      : "Unassigned"}
                  </p>
                </div>
                <div className="detail-sources">
                  <strong>Order Lines &amp; Serving Batches:</strong>
                  <ul>
                    {selectedOrder.lines.map((l) => (
                      <li key={l.item}>
                        <code>{l.item}</code> {l.dish}: {l.qty} ×{" "}
                        {money(l.unit_cents)} ={" "}
                        <strong>{money(l.line_total_cents)}</strong>
                        {l.sources.length ? (
                          <ul>
                            {l.sources.map((s) => (
                              <li key={s.batch}>
                                Batch <code>{s.batch}</code>: {s.qty}{" "}
                                {s.qty === 1 ? "portion" : "portions"} — Lots:{" "}
                                {s.lots.map((lotId) =>
                                  admin ? (
                                    <button
                                      key={lotId}
                                      type="button"
                                      className="link-chip"
                                      onClick={() => queryLot(lotId)}
                                    >
                                      {lotId}
                                    </button>
                                  ) : (
                                    <code key={lotId} className="lot-tag">
                                      {lotId}
                                    </code>
                                  ),
                                )}
                              </li>
                            ))}
                          </ul>
                        ) : (
                          <span> — Not dispatched yet</span>
                        )}
                      </li>
                    ))}
                  </ul>
                </div>
              </section>
            )}

            <section>
              <div className="line">
                <h2>{admin ? "Orders" : "My Orders"}</h2>
                <select
                  aria-label="Filter orders by status"
                  value={filter}
                  onChange={(e) => setFilter(e.target.value)}
                >
                  <option value="">All statuses</option>
                  {Object.entries(states).map(([s, name]) => (
                    <option key={s} value={s}>
                      {name}
                    </option>
                  ))}
                </select>
              </div>
              <div className="grid">
                {orders
                  .filter((o) => !filter || o.status === filter)
                  .map((o) => (
                    <OrderCard
                      key={o.id}
                      order={o}
                      admin={admin}
                      menu={menu}
                      batches={batches}
                      action={action}
                      onInspect={inspectOrder}
                      onTraceLot={admin ? queryLot : undefined}
                    />
                  ))}
              </div>
              {!orders.some((o) => !filter || o.status === filter) && (
                <p>No orders match the selected filter.</p>
              )}
            </section>
          </>
        )}
      </fieldset>
      {notice && (
        <aside role="status" className={isError ? "error-toast" : ""}>
          {notice}
          <button
            type="button"
            aria-label="Dismiss notification"
            onClick={() => setNotice("")}
          >
            ×
          </button>
        </aside>
      )}
    </main>
  );
}
createRoot(document.getElementById("root")!).render(<App />);

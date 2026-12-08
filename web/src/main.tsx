import {
  useEffect,
  useRef,
  useState,
  type FormEvent,
  type ReactNode,
} from "react";
import { createRoot } from "react-dom/client";
import {
  api,
  money,
  states,
  type Batch,
  type Courier,
  type Dish,
  type Hit,
  type Order,
  type Store,
  type User,
} from "./api";
import "./style.css";

type Run = (work: () => Promise<void>) => void;
type Theme = "light" | "dark";

function ThemeIcon({ dark }: { dark: boolean }) {
  return dark ? (
    <svg
      width="15"
      height="15"
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      strokeWidth="2"
      aria-hidden="true"
    >
      <circle cx="12" cy="12" r="4" />
      <path d="M12 2v2M12 20v2M4.93 4.93l1.41 1.41M17.66 17.66l1.41 1.41M2 12h2M20 12h2M6.34 17.66l-1.41 1.41M19.07 4.93l-1.41 1.41" />
    </svg>
  ) : (
    <svg
      width="15"
      height="15"
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      strokeWidth="2"
      aria-hidden="true"
    >
      <path d="M21 12.79A9 9 0 1 1 11.21 3 7 7 0 0 0 21 12.79z" />
    </svg>
  );
}

const FOCUSABLE_SELECTOR =
  'button:not([disabled]), [href], input:not([disabled]), select:not([disabled]), textarea:not([disabled]), [tabindex]:not([tabindex="-1"])';

function Modal({
  label,
  onClose,
  children,
}: {
  label: string;
  onClose: () => void;
  children: ReactNode;
}) {
  const cardRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    const previouslyFocused = document.activeElement as HTMLElement | null;
    const card = cardRef.current;
    if (card) {
      const first = card.querySelector<HTMLElement>(FOCUSABLE_SELECTOR);
      (first ?? card).focus();
    }

    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === "Escape") {
        e.preventDefault();
        onClose();
        return;
      }
      if (e.key === "Tab" && card) {
        const focusables = Array.from(
          card.querySelectorAll<HTMLElement>(FOCUSABLE_SELECTOR),
        );
        if (focusables.length === 0) {
          e.preventDefault();
          card.focus();
          return;
        }
        const first = focusables[0];
        const last = focusables[focusables.length - 1];
        if (e.shiftKey) {
          if (
            document.activeElement === first ||
            !card.contains(document.activeElement)
          ) {
            e.preventDefault();
            last.focus();
          }
        } else if (
          document.activeElement === last ||
          !card.contains(document.activeElement)
        ) {
          e.preventDefault();
          first.focus();
        }
      }
    };

    window.addEventListener("keydown", onKeyDown);
    return () => {
      window.removeEventListener("keydown", onKeyDown);
      if (previouslyFocused && typeof previouslyFocused.focus === "function") {
        previouslyFocused.focus();
      }
    };
  }, [onClose]);

  return (
    <div
      className="modal-backdrop"
      role="dialog"
      aria-modal="true"
      aria-label={label}
      onClick={(e) => {
        if (e.target === e.currentTarget) onClose();
      }}
    >
      <div ref={cardRef} className="modal-card" tabIndex={-1}>
        {children}
      </div>
    </div>
  );
}

function OrderCard({
  order: o,
  admin,
  menu,
  batches,
  action,
  onInspect,
}: {
  order: Order;
  admin: boolean;
  menu: Dish[];
  batches: Batch[];
  action: (path: string, body: unknown, successMsg?: string) => void;
  onInspect: (orderId: string) => void;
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
    <article className="card">
      {/* Tier 1: Primary information — fixed alignment for dish lines, total price, and status */}
      <div className="card-head">
        <div className="card-head-main">
          <div className="line-items">
            {o.lines.map((l) => (
              <h3 key={l.item} className="card-title">
                {l.dish} × {l.qty}
              </h3>
            ))}
          </div>
          <div className="meta-line" style={{ marginTop: "0.3rem" }}>
            <code>{o.id}</code>
            <span>
              {o.store} ({o.store_id})
            </span>
            <span>·</span>
            <span>
              Courier: {o.courier_id ? o.courier_id : "Not assigned"}
            </span>
          </div>
        </div>
        <div className="card-head-aside">
          <span className="price">{money(o.total_cents)}</span>
          <span className={"status " + o.status}>{states[o.status]}</span>
        </div>
      </div>

      {/* Tier 2: Only the most relevant primary action for current status */}
      {!admin && o.status === "pending" && (
        <div className="action-box">
          <span className="action-box-label">Edit Pending Order</span>
          {Object.entries(lineQtys).map(([itemId, q]) => {
            const dishName =
              o.lines.find((l) => l.item === itemId)?.dish ??
              storeDishes.find((d) => d.id === itemId)?.name ??
              itemId;
            return (
              <div key={itemId} className="row">
                <label className="field-label">
                  <span>
                    {dishName} (<code>{itemId}</code>) · Quantity
                  </span>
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
                    className="subtle"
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
          {addableDishes.length > 0 && (
            <div className="controls">
              <select
                aria-label="Add another dish from this store"
                value={addItem}
                onChange={(e) => setAddItem(e.target.value)}
              >
                <option value="">Add dish from {o.store}...</option>
                {addableDishes.map((d) => (
                  <option key={d.id} value={d.id}>
                    {d.name} ({d.id}) · {money(d.price_cents)}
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
                Add Dish
              </button>
            </div>
          )}
          <div>
            <button
              type="button"
              className="primary"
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
              Save Order Changes
            </button>
          </div>
        </div>
      )}

      {!admin && o.status === "delivery" && (
        <div className="action-box">
          <div className="row">
            <span className="section-hint" style={{ margin: 0 }}>
              Your meal is on the way with courier{" "}
              <code>{o.courier_id}</code>.
            </span>
            <button
              type="button"
              className="primary"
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
        <div className="action-box">
          <span className="action-box-label">Step 1 · Assign Courier</span>
          <div className="controls">
            <input
              aria-label="Courier ID"
              placeholder="Courier ID (e.g. D11)"
              value={courier}
              onChange={(e) => setCourier(e.target.value)}
            />
            <button
              type="button"
              onClick={() =>
                send(
                  "assign",
                  { courier },
                  `Assigned courier ${courier.trim()} to order ${o.id}`,
                )
              }
            >
              Assign Courier
            </button>
          </div>

          {o.courier_id && (
            <>
              <div className="divider" />
              <span className="action-box-label">
                Step 2 · Dispatch from Kitchen Batches
              </span>
              {o.lines.map((l) => {
                const choices = batches.filter((b) => b.item_id === l.item);
                const itemAlloc = allocation[l.item] ?? {};
                return (
                  <div key={l.item}>
                    <div
                      className="meta-line"
                      style={{ marginBottom: "0.35rem" }}
                    >
                      <strong>{l.dish}</strong> (<code>{l.item}</code>) — need{" "}
                      {l.qty} {l.qty === 1 ? "portion" : "portions"}
                    </div>
                    {choices.length ? (
                      <div className="controls">
                        {choices.map((b) => (
                          <label key={b.id} className="field-label">
                            <span>
                              Batch <code>{b.id}</code> ({b.remaining}{" "}
                              remaining)
                            </span>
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
                        ))}
                      </div>
                    ) : (
                      <span className="section-hint">
                        No kitchen batches with remaining portions for this
                        dish.
                      </span>
                    )}
                  </div>
                );
              })}
              <div>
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
                      `Order ${o.id} dispatched for delivery`,
                    );
                  }}
                >
                  Dispatch Order
                </button>
              </div>
            </>
          )}
        </div>
      )}

      {/* Tier 3: Progressive disclosure footer */}
      <div className="row">
        <span className="meta-line">
          {totalBatches
            ? `Served from ${totalBatches} kitchen ${totalBatches === 1 ? "batch" : "batches"}`
            : "Not dispatched yet"}
        </span>
        <button
          type="button"
          className="ghost"
          onClick={() => onInspect(o.id)}
        >
          View Order Details →
        </button>
      </div>
    </article>
  );
}

function TracePanel({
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
    <section className="section">
      <div className="trace-search">
        <div>
          <h2 style={{ margin: 0, fontSize: "1.05rem" }}>
            Find Orders by Ingredient Lot
          </h2>
          <p className="section-hint">
            Enter an ingredient lot code (for example <code>L17</code> or{" "}
            <code>L18</code>) to find every dispatched order that used it, along
            with the exact kitchen batches.
          </p>
        </div>
        <form className="controls" onSubmit={submit}>
          <label className="field-label">
            Ingredient Lot Code
            <input
              required
              placeholder="e.g. L17"
              value={lot}
              onChange={(e) => setLot(e.target.value)}
            />
          </label>
          <button className="primary">Find Affected Orders</button>
        </form>
      </div>

      {result && (
        <div className="trace-summary">
          <div className="trace-summary-head">
            <div>
              <strong>
                Ingredient Lot <code>{result.lot}</code>
              </strong>
              <span className="meta-line" style={{ marginTop: "0.15rem" }}>
                {result.hits.length} affected{" "}
                {result.hits.length === 1 ? "order" : "orders"}
              </span>
            </div>
          </div>

          {result.hits.length === 0 ? (
            <div
              style={{
                padding: "1.5rem 1.25rem",
                color: "var(--text-muted)",
              }}
            >
              No dispatched orders used ingredient lot <code>{result.lot}</code>
              .
            </div>
          ) : (
            result.hits.map((h) => (
              <div key={h.order_id} className="trace-hit">
                <div className="row">
                  <div>
                    <strong>
                      Order <code>{h.order_id}</code> · {h.dish}
                    </strong>
                    <div className="meta-line" style={{ marginTop: "0.2rem" }}>
                      <span>
                        {h.portions} affected{" "}
                        {h.portions === 1 ? "portion" : "portions"}
                      </span>
                      <span>·</span>
                      <span>
                        {h.paths.length} traceability{" "}
                        {h.paths.length === 1 ? "path" : "paths"}
                      </span>
                      <span>·</span>
                      <span>
                        Order Total: <strong>{money(h.total_cents)}</strong>
                      </span>
                    </div>
                  </div>
                  <div className="controls">
                    <span className={"status " + h.status}>
                      {states[h.status]}
                    </span>
                    <button
                      type="button"
                      onClick={() => onInspect(h.order_id)}
                    >
                      View Order Details
                    </button>
                  </div>
                </div>
                <div className="meta-line">
                  Kitchen Batches:{" "}
                  {h.paths.map((p) => (
                    <code key={p.batch + "-" + p.item}>
                      {p.batch} · {p.dish} ({p.qty}{" "}
                      {p.qty === 1 ? "portion" : "portions"})
                    </code>
                  ))}
                </div>
              </div>
            ))
          )}
        </div>
      )}
    </section>
  );
}

function AdminDirectory({
  stores,
  couriers,
  onAddStore,
  onDeleteStore,
  onAddCourier,
  onDeleteCourier,
}: {
  stores: Store[];
  couriers: Courier[];
  onAddStore: (id: string, name: string) => Promise<boolean>;
  onDeleteStore: (id: string) => void;
  onAddCourier: (id: string, name: string) => Promise<boolean>;
  onDeleteCourier: (id: string) => void;
}) {
  const [storeId, setStoreId] = useState(""),
    [storeName, setStoreName] = useState("");
  const [courierId, setCourierId] = useState(""),
    [courierName, setCourierName] = useState("");

  return (
    <section className="section">
      <div className="section-head">
        <div>
          <h2>Manage Stores &amp; Couriers</h2>
          <p className="section-hint">
            Add or remove temporary stores and couriers. Records referenced by
            existing orders or menu items are protected by database constraints.
          </p>
        </div>
      </div>
      <div className="grid">
        <article className="card">
          <h3 className="card-title">Stores ({stores.length})</h3>
          <form
            className="controls"
            onSubmit={async (e) => {
              e.preventDefault();
              if (await onAddStore(storeId.trim(), storeName.trim())) {
                setStoreId("");
                setStoreName("");
              }
            }}
          >
            <input
              required
              aria-label="New store ID"
              placeholder="Store ID (e.g. S99)"
              value={storeId}
              onChange={(e) => setStoreId(e.target.value)}
            />
            <input
              required
              aria-label="New store name"
              placeholder="Store name"
              value={storeName}
              onChange={(e) => setStoreName(e.target.value)}
            />
            <button className="primary">Add Store</button>
          </form>
          <ul className="dir-list">
            {stores.map((s) => (
              <li key={s.id}>
                <span>
                  <code>{s.id}</code> · {s.name}
                </span>
                <button
                  type="button"
                  className="subtle"
                  onClick={() => onDeleteStore(s.id)}
                >
                  Delete
                </button>
              </li>
            ))}
          </ul>
        </article>

        <article className="card">
          <h3 className="card-title">Couriers ({couriers.length})</h3>
          <form
            className="controls"
            onSubmit={async (e) => {
              e.preventDefault();
              if (await onAddCourier(courierId.trim(), courierName.trim())) {
                setCourierId("");
                setCourierName("");
              }
            }}
          >
            <input
              required
              aria-label="New courier ID"
              placeholder="Courier ID (e.g. D90)"
              value={courierId}
              onChange={(e) => setCourierId(e.target.value)}
            />
            <input
              required
              aria-label="New courier name"
              placeholder="Courier name"
              value={courierName}
              onChange={(e) => setCourierName(e.target.value)}
            />
            <button className="primary">Add Courier</button>
          </form>
          <ul className="dir-list">
            {couriers.map((c) => (
              <li key={c.id}>
                <span>
                  <code>{c.id}</code> · {c.name}
                </span>
                <button
                  type="button"
                  className="subtle"
                  onClick={() => onDeleteCourier(c.id)}
                >
                  Delete
                </button>
              </li>
            ))}
          </ul>
        </article>
      </div>
    </section>
  );
}

function OrderDetailModal({
  order,
  admin,
  onClose,
  onTraceLot,
  onTestAction,
}: {
  order: Order;
  admin: boolean;
  onClose: () => void;
  onTraceLot: (lotId: string) => void;
  onTestAction: (path: string, body: unknown, successMsg?: string) => void;
}) {
  return (
    <Modal label={"Order details for " + order.id} onClose={onClose}>
      <div className="row">
        <div>
          <h2 style={{ margin: 0, fontSize: "1.15rem" }}>
            Order Details · <code>{order.id}</code>
          </h2>
          <p className="section-hint">
            Complete billing breakdown and kitchen traceability record
          </p>
        </div>
        <button type="button" onClick={onClose}>
          Close
        </button>
      </div>

      <dl className="detail-kv">
        <div>
          <dt>Status</dt>
          <dd>
            <span className={"status " + order.status}>
              {states[order.status]}
            </span>
          </dd>
        </div>
        <div>
          <dt>Order Total</dt>
          <dd className="price">{money(order.total_cents)}</dd>
        </div>
        <div>
          <dt>Store</dt>
          <dd>
            {order.store} (<code>{order.store_id}</code>)
          </dd>
        </div>
        <div>
          <dt>Assigned Courier</dt>
          <dd>
            {order.courier_id
              ? `${order.courier_name || "Courier"} (${order.courier_id})`
              : "Not assigned yet"}
          </dd>
        </div>
        <div>
          <dt>Student Account</dt>
          <dd>
            <code>{order.buyer}</code>
          </dd>
        </div>
        <div>
          <dt>Order Lines</dt>
          <dd>
            {order.lines.length} {order.lines.length === 1 ? "dish" : "dishes"}
          </dd>
        </div>
      </dl>

      <div>
        <strong style={{ fontSize: "0.9rem" }}>
          Order Items, Kitchen Batches &amp; Ingredient Lots
        </strong>
        <ul className="source-list">
          {order.lines.map((l) => (
            <li key={l.item} className="source-item">
              <div className="row">
                <span>
                  <strong>{l.dish}</strong> (<code>{l.item}</code>)
                </span>
                <span className="price-calc">
                  {l.qty} × {money(l.unit_cents)} ={" "}
                  <strong>{money(l.line_total_cents)}</strong>
                </span>
              </div>
              {l.sources.length ? (
                l.sources.map((s) => (
                  <div key={s.batch} className="row">
                    <span className="meta-line">
                      Kitchen Batch <code>{s.batch}</code> · {s.qty}{" "}
                      {s.qty === 1 ? "portion" : "portions"}
                    </span>
                    <span className="controls">
                      <span className="meta-line">Ingredient Lots:</span>
                      {s.lots.map((lotId) =>
                        admin ? (
                          <button
                            key={lotId}
                            type="button"
                            className="chip"
                            onClick={() => {
                              onClose();
                              onTraceLot(lotId);
                            }}
                          >
                            Find {lotId}
                          </button>
                        ) : (
                          <code key={lotId}>{lotId}</code>
                        ),
                      )}
                    </span>
                  </div>
                ))
              ) : (
                <span className="meta-line">
                  Not dispatched yet — no kitchen batch recorded.
                </span>
              )}
            </li>
          ))}
        </ul>
      </div>

      {/* Secondary status-guard actions for course Test Set (F-U3* and F-U4) without cluttering home cards */}
      {!admin && order.status === "delivery" && order.lines.length > 0 && (
        <div className="action-box">
          <span className="action-box-label">
            Status Guard Check (Test Set F-U3)
          </span>
          <div className="row">
            <span className="section-hint" style={{ margin: 0 }}>
              Orders already in delivery cannot be modified.
            </span>
            <button
              type="button"
              className="subtle"
              onClick={() =>
                onTestAction("orders/" + order.id + "/edit", {
                  items: order.lines.map((l, idx) => ({
                    item: l.item,
                    qty: idx === 0 ? l.qty + 1 : l.qty,
                  })),
                })
              }
            >
              Test Edit Rejection
            </button>
          </div>
        </div>
      )}

      {!admin && order.status === "pending" && (
        <div className="action-box">
          <span className="action-box-label">
            Status Guard Check (Test Set F-U4)
          </span>
          <div className="row">
            <span className="section-hint" style={{ margin: 0 }}>
              Receipt cannot be confirmed before an order is dispatched.
            </span>
            <button
              type="button"
              className="subtle"
              onClick={() =>
                onTestAction("orders/" + order.id + "/receive", {})
              }
            >
              Test Early Receipt Rejection
            </button>
          </div>
        </div>
      )}
    </Modal>
  );
}

function ProfileModal({
  user,
  onClose,
  onSave,
}: {
  user: User;
  onClose: () => void;
  onSave: (displayName: string, phone: string) => void;
}) {
  const [name, setName] = useState(user.name);
  const [phone, setPhone] = useState(user.phone);

  return (
    <Modal label="Account Profile" onClose={onClose}>
      <div className="row">
        <div>
          <h2 style={{ margin: 0, fontSize: "1.15rem" }}>Account Profile</h2>
          <p className="section-hint">
            Signed in as <code>{user.id}</code> ({user.role})
          </p>
        </div>
        <button type="button" onClick={onClose}>
          Close
        </button>
      </div>
      <form
        className="stack-form"
        onSubmit={(e) => {
          e.preventDefault();
          onSave(name, phone);
        }}
      >
        <label className="stack-field">
          Display Name
          <input
            required
            value={name}
            onChange={(e) => setName(e.target.value)}
          />
        </label>
        <label className="stack-field">
          Phone Number
          <input value={phone} onChange={(e) => setPhone(e.target.value)} />
        </label>
        <div className="controls" style={{ justifyContent: "flex-end" }}>
          <button type="button" onClick={onClose}>
            Cancel
          </button>
          <button className="primary">Save Profile</button>
        </div>
      </form>
    </Modal>
  );
}

function App() {
  const [theme, setTheme] = useState<Theme>(() =>
    document.documentElement.dataset.theme === "dark" ? "dark" : "light",
  );
  const [user, setUser] = useState<User | null>(null);
  const [authMode, setAuthMode] = useState<"login" | "register">("login");
  const [login, setLogin] = useState("zhen001"),
    [password, setPassword] = useState("Zhen12345");
  const [regUser, setRegUser] = useState(""),
    [regName, setRegName] = useState(""),
    [regPhone, setRegPhone] = useState(""),
    [regPass, setRegPass] = useState("");
  const [showProfile, setShowProfile] = useState(false);

  const [menu, setMenu] = useState<Dish[]>([]),
    [orders, setOrders] = useState<Order[]>([]),
    [batches, setBatches] = useState<Batch[]>([]),
    [stores, setStores] = useState<Store[]>([]),
    [couriers, setCouriers] = useState<Courier[]>([]);
  const [menuQty, setMenuQty] = useState<Record<string, number>>({});
  const [cart, setCart] = useState<Record<string, number>>({});

  const [adminTab, setAdminTab] = useState<"orders" | "trace" | "directory">(
    "orders",
  );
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

  function toggleTheme() {
    const next: Theme = theme === "dark" ? "light" : "dark";
    setTheme(next);
    document.documentElement.dataset.theme = next;
    localStorage.setItem("tracelab-theme", next);
  }

  async function refresh(u: User) {
    const [m, o, b, s, c] = await Promise.all([
      api<Dish[]>("menu"),
      api<Order[]>("orders"),
      u.role === "admin" ? api<Batch[]>("batches") : Promise.resolve([]),
      u.role === "admin" ? api<Store[]>("stores") : Promise.resolve([]),
      u.role === "admin" ? api<Courier[]>("couriers") : Promise.resolve([]),
    ]);
    setMenu(m);
    setOrders(o);
    setBatches(b);
    setStores(s);
    setCouriers(c);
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
        res.id
          ? "Order " + res.id + " placed successfully"
          : (successMsg ?? "Order updated"),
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
    setAdminTab("trace");
    setTraceLot(lotId);
    run(async () => {
      const hits = await api<Hit[]>("trace/" + encodeURIComponent(lotId));
      setTraceResult({ lot: lotId, hits });
    });
  }

  function addToCart(dish: Dish, qty: number) {
    const count = Math.max(1, Number.isFinite(qty) ? Math.floor(qty) : 1);
    const existingIds = Object.keys(cart);
    if (existingIds.length > 0) {
      const firstDish = menu.find((d) => d.id === existingIds[0]);
      if (firstDish && firstDish.store_id !== dish.store_id) {
        setIsError(true);
        setNotice(
          `Your cart contains items from ${firstDish.store} (${firstDish.store_id}). Clear the cart before ordering from ${dish.store} (${dish.store_id}).`,
        );
        return;
      }
    }
    setIsError(false);
    setCart({ ...cart, [dish.id]: (cart[dish.id] ?? 0) + count });
    setNotice(`Added ${count} × ${dish.name} to cart`);
  }

  const cartEntries = Object.entries(cart)
    .map(([id, qty]) => ({ dish: menu.find((d) => d.id === id)!, qty }))
    .filter((e) => e.dish);
  const cartTotal = cartEntries.reduce(
    (sum, e) => sum + e.dish.price_cents * Math.max(0, e.qty),
    0,
  );

  function chooseDemo(isAdmin: boolean) {
    setLogin(isAdmin ? "jia001" : "zhen001");
    setPassword(isAdmin ? "Jia12345" : "Zhen12345");
  }

  const admin = user?.role === "admin";
  const visibleOrders = orders.filter((o) => !filter || o.status === filter);
  const countByStatus = (s: string) =>
    s === "" ? orders.length : orders.filter((o) => o.status === s).length;

  return (
    <>
      <header className="topbar">
        <div className="topbar-inner">
          <div className="brand">
            <span className="brand-mark">T</span>
            <span className="brand-title">TraceLab</span>
            <span className="brand-sub">
              Campus Food Ordering &amp; Ingredient Traceability
            </span>
          </div>
          <div className="topbar-actions">
            <button
              type="button"
              className="subtle"
              onClick={toggleTheme}
              aria-label="Toggle color theme"
            >
              <ThemeIcon dark={theme === "dark"} />
              <span>{theme === "dark" ? "Light Mode" : "Dark Mode"}</span>
            </button>
            {user && (
              <>
                <span className="user-pill">
                  <span>{user.name}</span>
                  <span className="role-tag">{user.role}</span>
                </span>
                <button
                  type="button"
                  onClick={() => setShowProfile(true)}
                >
                  Profile
                </button>
                <button
                  type="button"
                  onClick={() =>
                    run(async () => {
                      await api("logout", {});
                      setUser(null);
                      setShowProfile(false);
                      setCart({});
                      setSelectedOrder(null);
                      setTraceResult(null);
                      setFilter("");
                      setAdminTab("orders");
                    })
                  }
                >
                  Log out
                </button>
              </>
            )}
          </div>
        </div>
      </header>

      <main className="container">
        <fieldset disabled={busy}>
          {!user ? (
            <div className="login-shell">
              <section className="login-card">
                <div>
                  <h1>
                    {authMode === "login"
                      ? "Sign in to TraceLab"
                      : "Register Student Account"}
                  </h1>
                  <p>
                    {authMode === "login"
                      ? "Select a demo account below or sign in with your credentials."
                      : "Create a new student account to order meals on campus."}
                  </p>
                </div>

                <div className="tabs" role="tablist" aria-label="Authentication mode">
                  <button
                    type="button"
                    role="tab"
                    aria-selected={authMode === "login"}
                    className={
                      "tab-btn" + (authMode === "login" ? " active" : "")
                    }
                    onClick={() => setAuthMode("login")}
                  >
                    Sign In
                  </button>
                  <button
                    type="button"
                    role="tab"
                    aria-selected={authMode === "register"}
                    className={
                      "tab-btn" + (authMode === "register" ? " active" : "")
                    }
                    onClick={() => setAuthMode("register")}
                  >
                    Register Student
                  </button>
                </div>

                {authMode === "login" ? (
                  <>
                    <div className="demo-shortcuts">
                      <button
                        type="button"
                        className="subtle"
                        onClick={() => chooseDemo(false)}
                      >
                        Student Demo (zhen001)
                      </button>
                      <button
                        type="button"
                        className="subtle"
                        onClick={() => chooseDemo(true)}
                      >
                        Admin Demo (jia001)
                      </button>
                    </div>
                    <form
                      className="stack-form"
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
                      <label className="stack-field">
                        Username
                        <input
                          required
                          autoComplete="username"
                          value={login}
                          onChange={(e) => setLogin(e.target.value)}
                        />
                      </label>
                      <label className="stack-field">
                        Password
                        <input
                          required
                          autoComplete="current-password"
                          type="password"
                          value={password}
                          onChange={(e) => setPassword(e.target.value)}
                        />
                      </label>
                      <button className="primary" style={{ width: "100%" }}>
                        Sign In
                      </button>
                    </form>
                  </>
                ) : (
                  <form
                    className="stack-form"
                    onSubmit={(e) => {
                      e.preventDefault();
                      run(async () => {
                        const created = await api<User>("register", {
                          username: regUser,
                          display_name: regName,
                          phone: regPhone,
                          password: regPass,
                        });
                        setLogin(created.id);
                        setPassword(regPass);
                        setRegUser("");
                        setRegName("");
                        setRegPhone("");
                        setRegPass("");
                        setAuthMode("login");
                        setNotice(
                          `Student account ${created.id} created. Click Sign In to continue.`,
                        );
                      });
                    }}
                  >
                    <label className="stack-field">
                      Username
                      <input
                        required
                        placeholder="e.g. stu002"
                        value={regUser}
                        onChange={(e) => setRegUser(e.target.value)}
                      />
                    </label>
                    <label className="stack-field">
                      Display Name
                      <input
                        required
                        placeholder="e.g. Alice Lin"
                        value={regName}
                        onChange={(e) => setRegName(e.target.value)}
                      />
                    </label>
                    <label className="stack-field">
                      Phone Number
                      <input
                        placeholder="e.g. 13800001111"
                        value={regPhone}
                        onChange={(e) => setRegPhone(e.target.value)}
                      />
                    </label>
                    <label className="stack-field">
                      Password (at least 4 characters)
                      <input
                        required
                        minLength={4}
                        type="password"
                        value={regPass}
                        onChange={(e) => setRegPass(e.target.value)}
                      />
                    </label>
                    <button className="primary" style={{ width: "100%" }}>
                      Create Student Account
                    </button>
                  </form>
                )}
              </section>
            </div>
          ) : (
            <>
              <div className="page-header">
                <div>
                  <h1>
                    {admin ? "Admin Workspace" : "Campus Food Ordering"}
                  </h1>
                  <p className="page-desc">
                    {admin
                      ? "Manage incoming orders, find affected orders by ingredient lot, or maintain campus stores and couriers."
                      : "Order one or more dishes from a campus store, edit pending orders, and confirm receipt when delivered."}
                  </p>
                </div>

                {admin && (
                  <div
                    className="tabs"
                    role="tablist"
                    aria-label="Admin workspace sections"
                  >
                    <button
                      type="button"
                      role="tab"
                      aria-selected={adminTab === "orders"}
                      className={
                        "tab-btn" + (adminTab === "orders" ? " active" : "")
                      }
                      onClick={() => setAdminTab("orders")}
                    >
                      Manage Orders ({orders.length})
                    </button>
                    <button
                      type="button"
                      role="tab"
                      aria-selected={adminTab === "trace"}
                      className={
                        "tab-btn" + (adminTab === "trace" ? " active" : "")
                      }
                      onClick={() => setAdminTab("trace")}
                    >
                      Find Orders by Ingredient Lot
                    </button>
                    <button
                      type="button"
                      role="tab"
                      aria-selected={adminTab === "directory"}
                      className={
                        "tab-btn" + (adminTab === "directory" ? " active" : "")
                      }
                      onClick={() => setAdminTab("directory")}
                    >
                      Manage Stores &amp; Couriers
                    </button>
                  </div>
                )}
              </div>

              {admin && adminTab === "trace" ? (
                <TracePanel
                  lot={traceLot}
                  setLot={setTraceLot}
                  result={traceResult}
                  onQuery={queryLot}
                  onInspect={inspectOrder}
                />
              ) : admin && adminTab === "directory" ? (
                <AdminDirectory
                  stores={stores}
                  couriers={couriers}
                  onAddStore={async (id, name) => {
                    let ok = false;
                    await run(async () => {
                      await api("stores", { id, name }, "POST");
                      await refresh(user!);
                      setNotice(`Created store ${id}`);
                      ok = true;
                    });
                    return ok;
                  }}
                  onDeleteStore={(id) =>
                    run(async () => {
                      await api(
                        "stores/" + encodeURIComponent(id),
                        undefined,
                        "DELETE",
                      );
                      await refresh(user!);
                      setNotice(`Deleted store ${id}`);
                    })
                  }
                  onAddCourier={async (id, name) => {
                    let ok = false;
                    await run(async () => {
                      await api("couriers", { id, name }, "POST");
                      await refresh(user!);
                      setNotice(`Created courier ${id}`);
                      ok = true;
                    });
                    return ok;
                  }}
                  onDeleteCourier={(id) =>
                    run(async () => {
                      await api(
                        "couriers/" + encodeURIComponent(id),
                        undefined,
                        "DELETE",
                      );
                      await refresh(user!);
                      setNotice(`Deleted courier ${id}`);
                    })
                  }
                />
              ) : (
                <>
                  {!admin && (
                    <section className="section">
                      <div className="section-head">
                        <div>
                          <h2>Menu</h2>
                          <p className="section-hint">
                            Order a single dish directly or add multiple dishes
                            from the same store into your cart.
                          </p>
                        </div>
                      </div>
                      <div className="grid">
                        {menu.map((m) => {
                          const q = menuQty[m.id] ?? 1;
                          const safeQty = Math.max(
                            0,
                            Number.isFinite(q) ? q : 0,
                          );
                          const lineTotal = safeQty * m.price_cents;
                          return (
                            <article key={m.id} className="card">
                              <div className="card-head">
                                <div className="card-head-main">
                                  <h3 className="card-title">{m.name}</h3>
                                  <div
                                    className="meta-line"
                                    style={{ marginTop: "0.25rem" }}
                                  >
                                    <span>
                                      {m.store} ({m.store_id})
                                    </span>
                                    <span>·</span>
                                    <code>{m.id}</code>
                                  </div>
                                </div>
                                <div className="card-head-aside">
                                  <span className="price">
                                    {money(m.price_cents)}
                                  </span>
                                  <span className="meta-line">per portion</span>
                                </div>
                              </div>

                              <div className="row">
                                <label className="field-label">
                                  Quantity
                                  <input
                                    type="number"
                                    min="1"
                                    value={q}
                                    onChange={(e) =>
                                      setMenuQty({
                                        ...menuQty,
                                        [m.id]: +e.target.value,
                                      })
                                    }
                                  />
                                </label>
                                <span className="price-calc">
                                  {safeQty} × {money(m.price_cents)} ={" "}
                                  <strong>{money(lineTotal)}</strong>
                                </span>
                              </div>

                              <div className="controls">
                                <button
                                  type="button"
                                  className="subtle"
                                  onClick={() => addToCart(m, q)}
                                >
                                  Add to Cart
                                </button>
                                <button
                                  type="button"
                                  className="primary"
                                  onClick={() =>
                                    action("orders", {
                                      items: [{ item: m.id, qty: q }],
                                    })
                                  }
                                >
                                  Order Now ({money(lineTotal)})
                                </button>
                              </div>
                            </article>
                          );
                        })}
                      </div>

                      {cartEntries.length > 0 && (
                        <div className="cart-card">
                          <div className="cart-header">
                            <div>
                              <div className="cart-kicker">
                                Shopping Cart · {cartEntries.length}{" "}
                                {cartEntries.length === 1 ? "dish" : "dishes"}
                              </div>
                              <h3 className="cart-store-title">
                                <span>{cartEntries[0].dish.store}</span>
                                <code>{cartEntries[0].dish.store_id}</code>
                              </h3>
                            </div>
                            <button
                              type="button"
                              onClick={() => setCart({})}
                            >
                              Clear Cart
                            </button>
                          </div>

                          <div className="cart-body">
                            {cartEntries.map(({ dish, qty }) => {
                              const subtotal =
                                Math.max(0, qty) * dish.price_cents;
                              return (
                                <div key={dish.id} className="cart-item">
                                  <div>
                                    <div className="cart-item-title">
                                      <span>{dish.name}</span>
                                      <code>{dish.id}</code>
                                    </div>
                                    <div
                                      className="meta-line"
                                      style={{ marginTop: "0.25rem" }}
                                    >
                                      <span>
                                        {Math.max(0, qty)} ×{" "}
                                        {money(dish.price_cents)}
                                      </span>
                                      <span>=</span>
                                      <strong style={{ color: "var(--text)" }}>
                                        {money(subtotal)}
                                      </strong>
                                    </div>
                                  </div>
                                  <div className="controls">
                                    <label className="field-label">
                                      Quantity
                                      <input
                                        type="number"
                                        min="1"
                                        value={qty}
                                        onChange={(e) =>
                                          setCart({
                                            ...cart,
                                            [dish.id]: +e.target.value,
                                          })
                                        }
                                      />
                                    </label>
                                    <button
                                      type="button"
                                      className="subtle"
                                      onClick={() => {
                                        const next = { ...cart };
                                        delete next[dish.id];
                                        setCart(next);
                                      }}
                                    >
                                      Remove
                                    </button>
                                  </div>
                                </div>
                              );
                            })}
                          </div>

                          <div className="cart-footer">
                            <div className="cart-total-group">
                              <span className="cart-total-label">
                                Order Total
                              </span>
                              <span className="cart-total-amount">
                                {money(cartTotal)}
                              </span>
                            </div>
                            <button
                              type="button"
                              className="primary"
                              onClick={() => {
                                const items = cartEntries.map((e) => ({
                                  item: e.dish.id,
                                  qty: e.qty,
                                }));
                                run(async () => {
                                  const res = await api<{ id?: string }>(
                                    "orders",
                                    { items },
                                  );
                                  setCart({});
                                  await refresh(user!);
                                  setNotice(
                                    res.id
                                      ? "Order " +
                                          res.id +
                                          " placed successfully"
                                      : "Order placed successfully",
                                  );
                                });
                              }}
                            >
                              Place Order ({money(cartTotal)})
                            </button>
                          </div>
                        </div>
                      )}
                    </section>
                  )}

                  <section className="section">
                    <div className="section-head">
                      <div>
                        <h2>{admin ? "Manage Orders" : "My Orders"}</h2>
                        <p className="section-hint">
                          {admin
                            ? "Filter by status to focus on orders awaiting dispatch."
                            : "Click View Order Details to inspect item pricing, kitchen batches, and status rules."}
                        </p>
                      </div>
                      <div
                        className="tabs"
                        role="group"
                        aria-label="Filter orders by status"
                      >
                        {(
                          [
                            ["", "All"],
                            ["pending", states.pending],
                            ["delivery", states.delivery],
                            ["completed", states.completed],
                          ] as const
                        ).map(([value, label]) => (
                          <button
                            key={value}
                            type="button"
                            className={
                              "tab-btn" + (filter === value ? " active" : "")
                            }
                            onClick={() => setFilter(value)}
                          >
                            {label} ({countByStatus(value)})
                          </button>
                        ))}
                      </div>
                    </div>

                    {visibleOrders.length ? (
                      <div className="grid">
                        {visibleOrders.map((o) => (
                          <OrderCard
                            key={o.id}
                            order={o}
                            admin={admin}
                            menu={menu}
                            batches={batches}
                            action={action}
                            onInspect={inspectOrder}
                          />
                        ))}
                      </div>
                    ) : (
                      <div className="empty-state">
                        No orders match the selected status filter.
                      </div>
                    )}
                  </section>
                </>
              )}
            </>
          )}
        </fieldset>
      </main>

      {selectedOrder && (
        <OrderDetailModal
          order={selectedOrder}
          admin={admin}
          onClose={() => setSelectedOrder(null)}
          onTraceLot={queryLot}
          onTestAction={action}
        />
      )}

      {showProfile && user && (
        <ProfileModal
          user={user}
          onClose={() => setShowProfile(false)}
          onSave={(displayName, phone) =>
            run(async () => {
              const updated = await api<User>(
                "me",
                { display_name: displayName, phone },
                "PATCH",
              );
              setUser(updated);
              setShowProfile(false);
              setNotice("Account profile updated");
            })
          }
        />
      )}

      {notice && (
        <aside
          role="status"
          className={"toast" + (isError ? " error" : "")}
        >
          <span>{notice}</span>
          <button
            type="button"
            aria-label="Dismiss notification"
            onClick={() => setNotice("")}
          >
            ×
          </button>
        </aside>
      )}
    </>
  );
}

createRoot(document.getElementById("root")!).render(<App />);

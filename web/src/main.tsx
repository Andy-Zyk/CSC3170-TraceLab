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
  batches,
  action,
}: {
  order: Order;
  admin: boolean;
  batches: Batch[];
  action: (path: string, body: unknown) => void;
}) {
  const [qty, setQty] = useState(o.qty);
  const [courier, setCourier] = useState(o.courier_id ?? "D11");
  const [allocation, setAllocation] = useState<Record<string, number>>({});
  const send = (op: string, body: unknown = {}) =>
    action("orders/" + o.id + "/" + op, body);
  const choices = batches.filter((b) => b.item_id === o.item);
  return (
    <article>
      <div className="line">
        <code>{o.id}</code>
        <span className={"status " + o.status}>{states[o.status]}</span>
      </div>
      <h3>
        {o.dish} <small>× {o.qty}</small>
      </h3>
      <div className="line">
        <span>
          {o.store} · {o.courier_id ?? "未分派"}
        </span>
        <strong>{money(o.total_cents)}</strong>
      </div>
      <details>
        <summary>配餐来源 · {o.sources.length} 个锅次</summary>
        {o.sources.length ? (
          o.sources.map((s) => (
            <p key={s.batch}>
              {s.batch} · {s.qty} 份 · 食材 {s.lots.join("、")}
            </p>
          ))
        ) : (
          <p>尚未配餐</p>
        )}
      </details>
      {!admin && o.status === "pending" && (
        <div className="controls">
          <label>
            份数{" "}
            <input
              type="number"
              min="1"
              value={qty}
              onChange={(e) => setQty(+e.target.value)}
            />
          </label>
          <button onClick={() => send("edit", { qty })}>更新数量</button>
        </div>
      )}
      {!admin && o.status === "delivery" && (
        <button onClick={() => send("receive")}>确认收货</button>
      )}
      {admin && o.status === "pending" && (
        <div className="ops">
          <div className="controls">
            <label>
              配送员{" "}
              <input
                value={courier}
                onChange={(e) => setCourier(e.target.value)}
              />
            </label>
            <button onClick={() => send("assign", { courier })}>分派</button>
          </div>
          {o.courier_id && (
            <>
              <div className="controls">
                {choices.map((b) => (
                  <label key={b.id}>
                    {b.id}（余 {b.remaining}）
                    <input
                      type="number"
                      min="0"
                      max={b.remaining}
                      value={allocation[b.id] ?? 0}
                      onChange={(e) =>
                        setAllocation({
                          ...allocation,
                          [b.id]: +e.target.value,
                        })
                      }
                    />
                  </label>
                ))}
              </div>
              <button
                disabled={!choices.length}
                onClick={() =>
                  send("dispatch", {
                    batches: Object.fromEntries(
                      choices
                        .filter((b) => allocation[b.id] > 0)
                        .map((b) => [b.id, allocation[b.id]]),
                    ),
                  })
                }
              >
                确认配餐并发出
              </button>
            </>
          )}
        </div>
      )}
    </article>
  );
}
function Trace({ run }: { run: Run }) {
  const [lot, setLot] = useState("L17");
  const [result, setResult] = useState<{ lot: string; hits: Hit[] } | null>(
    null,
  );
  function query(e: FormEvent) {
    e.preventDefault();
    run(async () => {
      const id = lot.trim();
      setResult({
        lot: id,
        hits: await api<Hit[]>("trace/" + encodeURIComponent(id)),
      });
    });
  }
  return (
    <section>
      <h2>批次追溯</h2>
      <form className="controls" onSubmit={query}>
        <label>
          食材批次{" "}
          <input
            required
            value={lot}
            onChange={(e) => setLot(e.target.value)}
          />
        </label>
        <button>查询去向</button>
      </form>
      {result && (
        <div>
          <h3>
            {result.lot} · {result.hits.length} 张订单
          </h3>
          {result.hits.map((h) => (
            <p key={h.order_id}>
              <strong>
                {h.order_id} · {h.portions} 份
              </strong>
              <br />
              {h.paths.map((p) => p.batch + " × " + p.qty).join(" / ")}
            </p>
          ))}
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
  const [notice, setNotice] = useState(""),
    [busy, setBusy] = useState(false),
    [filter, setFilter] = useState("");
  const [qty, setQty] = useState(2);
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
    try {
      await work();
    } catch (e) {
      setNotice(e instanceof Error ? e.message : "操作失败");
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
  function action(path: string, body: unknown) {
    run(async () => {
      const res = await api<{ id?: string }>(path, body);
      await refresh(user!);
      setNotice(res.id ? "已创建订单 " + res.id : "订单已更新");
    });
  }
  function choose(admin: boolean) {
    setLogin(admin ? "jia001" : "zhen001");
    setPassword(admin ? "Jia12345" : "Zhen12345");
  }
  const admin = user?.role === "admin";
  return (
    <main>
      <header>
        <b>TraceLab</b>
        {user && (
          <span>
            {user.name}{" "}
            <button
              onClick={() =>
                run(async () => {
                  await api("logout", {});
                  setUser(null);
                  setFilter("");
                })
              }
            >
              退出
            </button>
          </span>
        )}
      </header>
      <fieldset disabled={busy}>
        {!user ? (
          <section className="login">
            <h1>校园配餐台</h1>
            <p>选择演示账户，或输入账号登录。</p>
            <div className="controls">
              <button onClick={() => choose(false)}>学生账户</button>
              <button onClick={() => choose(true)}>管理员账户</button>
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
                账号
                <input
                  autoComplete="username"
                  value={login}
                  onChange={(e) => setLogin(e.target.value)}
                />
              </label>
              <label>
                密码
                <input
                  autoComplete="current-password"
                  type="password"
                  value={password}
                  onChange={(e) => setPassword(e.target.value)}
                />
              </label>
              <button className="primary">登录</button>
            </form>
          </section>
        ) : (
          <>
            <h1>{admin ? "履约工作台" : "校园点餐"}</h1>
            {admin ? (
              <Trace run={run} />
            ) : (
              <section>
                <div className="line">
                  <h2>今日菜单</h2>
                  <label>
                    下单份数{" "}
                    <input
                      type="number"
                      min="1"
                      value={qty}
                      onChange={(e) => setQty(+e.target.value)}
                    />
                  </label>
                </div>
                <div className="grid">
                  {menu.map((m) => (
                    <article key={m.id}>
                      <code>
                        {m.id} · {m.store}
                      </code>
                      <h3>{m.name}</h3>
                      <div className="line">
                        <strong>{money(m.price_cents)}</strong>
                        <button
                          className="primary"
                          onClick={() => action("orders", { item: m.id, qty })}
                        >
                          下单
                        </button>
                      </div>
                    </article>
                  ))}
                </div>
              </section>
            )}
            <section>
              <div className="line">
                <h2>{admin ? "订单履约" : "我的订单"}</h2>
                <select
                  aria-label="订单筛选"
                  value={filter}
                  onChange={(e) => setFilter(e.target.value)}
                >
                  <option value="">全部状态</option>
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
                      batches={batches}
                      action={action}
                    />
                  ))}
              </div>
              {!orders.some((o) => !filter || o.status === filter) && (
                <p>当前没有符合条件的订单。</p>
              )}
            </section>
          </>
        )}
      </fieldset>
      {notice && (
        <aside role="status">
          {notice}
          <button aria-label="关闭消息" onClick={() => setNotice("")}>
            ×
          </button>
        </aside>
      )}
    </main>
  );
}
createRoot(document.getElementById("root")!).render(<App />);

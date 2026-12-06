export type User = { id: string; name: string; role: "student" | "admin" };
export type Dish = {
  id: string;
  name: string;
  store: string;
  price_cents: number;
};
export type Batch = { id: string; item_id: string; remaining: number };
export type Order = {
  id: string;
  dish: string;
  item: string;
  store: string;
  qty: number;
  total_cents: number;
  status: "pending" | "delivery" | "completed";
  courier_id: string | null;
  sources: { batch: string; qty: number; lots: string[] }[];
};
export type Hit = {
  order_id: string;
  portions: number;
  paths: { batch: string; qty: number }[];
};
export async function api<T>(path: string, body?: unknown): Promise<T> {
  const response = await fetch(
    "/api/" + path,
    body === undefined
      ? {}
      : {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify(body),
        },
  );
  const data = await response.json();
  if (!response.ok) throw new Error(data.error);
  return data;
}
export const money = (cents: number) => "¥" + (cents / 100).toFixed(2);
export const states = {
  pending: "待配送",
  delivery: "配送中",
  completed: "已完成",
};

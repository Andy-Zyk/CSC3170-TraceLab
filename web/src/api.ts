export type User = { id: string; name: string; role: "student" | "admin" };
export type Dish = {
  id: string;
  store_id: string;
  name: string;
  store: string;
  price_cents: number;
};
export type Batch = { id: string; item_id: string; remaining: number };
export type OrderLine = {
  line_id: number;
  item: string;
  dish: string;
  qty: number;
  unit_cents: number;
  line_total_cents: number;
  sources: { batch: string; qty: number; lots: string[] }[];
};
export type Order = {
  id: string;
  buyer: string;
  store_id: string;
  store: string;
  total_cents: number;
  status: "pending" | "delivery" | "completed";
  courier_id: string | null;
  courier_name: string | null;
  created_at: string;
  lines: OrderLine[];
};
export type Hit = {
  order_id: string;
  status: "pending" | "delivery" | "completed";
  dish: string;
  total_cents: number;
  portions: number;
  paths: { batch: string; item: string; dish: string; qty: number }[];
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
  let data: unknown;
  try {
    data = await response.json();
  } catch {
    throw new Error(
      response.ok
        ? "Invalid server response"
        : `Request failed (HTTP ${response.status})`,
    );
  }
  if (!response.ok) {
    const msg =
      typeof data === "object" && data !== null && "error" in data
        ? String((data as { error: unknown }).error)
        : `Request failed (HTTP ${response.status})`;
    throw new Error(msg);
  }
  return data as T;
}
export const money = (cents: number) => "CNY " + (cents / 100).toFixed(2);
export const states = {
  pending: "Awaiting dispatch",
  delivery: "In delivery",
  completed: "Completed",
};

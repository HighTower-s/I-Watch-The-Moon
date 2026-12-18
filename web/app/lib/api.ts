// Thin fetch wrapper for the local Go API (contracts/http-api.md).
// Every state-changing call sends X-Moon-Token, read from the <meta name="moon-token"> the server injected.

export class ApiError extends Error {
  constructor(public code: string, public messageTh: string) {
    super(messageTh);
  }
}

function pageToken(): string {
  return document.querySelector<HTMLMetaElement>('meta[name="moon-token"]')?.content ?? "";
}

export async function api<T>(method: "GET" | "POST" | "DELETE", path: string, body?: unknown): Promise<T> {
  const headers: Record<string, string> = {};
  if (method !== "GET") {
    headers["X-Moon-Token"] = pageToken();
    headers["Content-Type"] = "application/json";
  }
  let res: Response;
  try {
    res = await fetch(path, { method, headers, body: body === undefined ? undefined : JSON.stringify(body) });
  } catch {
    throw new ApiError("network", "เชื่อมต่อเซิร์ฟเวอร์ในเครื่องไม่ได้");
  }
  const data = await res.json().catch(() => null);
  if (!res.ok) {
    throw new ApiError(data?.code ?? "unknown", data?.message_th ?? "เกิดข้อผิดพลาดที่ไม่คาดคิด");
  }
  return data as T;
}

export type Balance = { currency: string; available: string; reserved: string; total: string };
export type State = { connected: boolean; kill_switch: boolean; dry_run: boolean; budget_thb: string; spent_thb: string; orders_placed: number; max_orders: number; reconciled_at: string | null };

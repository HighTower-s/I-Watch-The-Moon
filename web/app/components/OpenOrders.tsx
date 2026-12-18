"use client";

import { useCallback, useEffect, useState } from "react";
import { api, ApiError } from "../lib/api";
import { useConnected } from "../lib/useConnected";

type OpenOrder = { id: string; coin: string; side: "buy" | "sell"; price: string; amount: string; filled: string | null; status: string };

const SIDE_TH = { buy: "ซื้อ", sell: "ขาย" };
const CANCEL_TH: Record<string, string> = {
  cancelled: "ยกเลิกคำสั่งแล้ว",
  filled: "คำสั่งจับคู่ครบก่อนยกเลิก",
  simulated: "โหมดจำลอง: ไม่ได้ส่งคำยกเลิกไป Bitkub",
};

export default function OpenOrders() {
  const connected = useConnected();
  const [orders, setOrders] = useState<OpenOrder[]>([]);
  const [busy, setBusy] = useState("");
  const [msg, setMsg] = useState("");
  const [error, setError] = useState("");

  // Loads on connect and on demand only: each load calls Bitkub once per coin and once per open order.
  const load = useCallback(async () => {
    setError("");
    try {
      setOrders((await api<{ orders: OpenOrder[] }>("GET", "/api/orders/open")).orders);
    } catch (e) {
      setError(e instanceof ApiError ? e.messageTh : "เกิดข้อผิดพลาด");
    }
  }, []);

  useEffect(() => {
    if (connected) void load();
    else setOrders([]);
  }, [connected, load]);

  if (!connected) return null;

  async function cancel(o: OpenOrder) {
    setError("");
    setMsg("");
    setBusy(o.id);
    try {
      const r = await api<{ status: string }>("POST", `/api/orders/${encodeURIComponent(o.id)}/cancel`);
      setMsg(`${o.coin} #${o.id}: ${CANCEL_TH[r.status] ?? r.status}`);
      await load();
    } catch (e) {
      setError(e instanceof ApiError ? e.messageTh : "เกิดข้อผิดพลาด");
    } finally {
      setBusy("");
    }
  }

  return (
    <section>
      <h2>คำสั่งที่เปิดอยู่</h2>
      <button type="button" onClick={load} disabled={!!busy}>รีเฟรช</button>
      {orders.length === 0 ? (
        <p>ไม่มีคำสั่งที่เปิดอยู่</p>
      ) : (
        <table>
          <thead>
            <tr>
              <th>เหรียญ</th>
              <th>ฝั่ง</th>
              <th>ราคา (THB)</th>
              <th>จำนวน</th>
              <th>จับคู่แล้ว</th>
              <th></th>
            </tr>
          </thead>
          <tbody>
            {orders.map((o) => {
              const unit = o.side === "buy" ? "THB" : o.coin; // Bitkub gives a buy's amount in THB, a sell's in coin
              return (
                <tr key={o.id}>
                  <td>{o.coin}</td>
                  <td>{SIDE_TH[o.side]}</td>
                  <td>{o.price}</td>
                  <td>{o.amount} {unit}</td>
                  <td>{o.filled === null ? "ไม่ทราบ" : `${o.filled} ${unit}`}</td>
                  <td>
                    <button type="button" onClick={() => cancel(o)} disabled={!!busy}>
                      {busy === o.id ? "กำลังยกเลิก…" : "ยกเลิก"}
                    </button>
                  </td>
                </tr>
              );
            })}
          </tbody>
        </table>
      )}
      <p>แสดงเฉพาะเหรียญที่มีคำสั่งค้างในแอปนี้หรือมียอดคงเหลือ คำสั่งของเหรียญอื่นดูได้จากยอดคงเหลือเท่านั้น</p>
      {msg && <p role="status">{msg}</p>}
      {error && <p role="alert">{error}</p>}
    </section>
  );
}

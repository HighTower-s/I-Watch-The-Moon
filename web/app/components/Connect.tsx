"use client";

import { FormEvent, useCallback, useEffect, useState } from "react";
import { api, ApiError, Balance, State } from "../lib/api";

export default function Connect() {
  const [state, setState] = useState<State | null>(null);
  const [balances, setBalances] = useState<Balance[]>([]);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);

  const [apiKey, setApiKey] = useState("");
  const [apiSecret, setApiSecret] = useState("");
  const [noWithdraw, setNoWithdraw] = useState(false);
  const [budget, setBudget] = useState("");
  const [perOrder, setPerOrder] = useState("");
  const [maxOrders, setMaxOrders] = useState("");
  const [dryRun, setDryRun] = useState(true); // dry run first (Principle XII)

  const refresh = useCallback(async () => {
    try {
      const s = await api<State>("GET", "/api/state");
      setState(s);
      if (s.connected) setBalances((await api<{ balances: Balance[] }>("GET", "/api/balances")).balances);
    } catch (e) {
      setError(e instanceof ApiError ? e.messageTh : "เกิดข้อผิดพลาด");
    }
  }, []);

  useEffect(() => {
    void refresh();
  }, [refresh]);

  async function connect(e: FormEvent) {
    e.preventDefault();
    setError("");
    setBusy(true);
    try {
      const res = await api<{ balances: Balance[] }>("POST", "/api/connect", {
        api_key: apiKey,
        api_secret: apiSecret,
        no_withdraw_confirmed: noWithdraw,
        budget_thb: budget,
        per_order_max_thb: perOrder,
        max_orders: Number(maxOrders),
        dry_run: dryRun,
      });
      setApiKey(""); // the key is never kept in the page after sending (Principle XI)
      setApiSecret("");
      setBalances(res.balances);
      setState(await api<State>("GET", "/api/state"));
    } catch (err) {
      setError(err instanceof ApiError ? err.messageTh : "เกิดข้อผิดพลาด");
    } finally {
      setBusy(false);
    }
  }

  async function disconnect() {
    setError("");
    try {
      await api("POST", "/api/disconnect");
      setBalances([]);
      setState(await api<State>("GET", "/api/state"));
    } catch (err) {
      setError(err instanceof ApiError ? err.messageTh : "เกิดข้อผิดพลาด");
    }
  }

  if (!state) return <p>กำลังโหลด...</p>;

  return (
    <section>
      {error && <p role="alert" style={{ color: "#b00020" }}>{error}</p>}
      {state.connected ? (
        <>
          <p>
            เชื่อมต่อ Bitkub แล้ว {state.dry_run ? "(โหมดทดลอง ไม่ส่งคำสั่งจริง)" : "(โหมดจริง)"} · งบ {state.budget_thb} บาท · ใช้ไป {state.spent_thb} บาท · สูงสุด {state.max_orders} คำสั่ง
          </p>
          <table>
            <thead>
              <tr><th>สกุลเงิน</th><th>ใช้ได้</th><th>ถูกจอง</th><th>รวม</th></tr>
            </thead>
            <tbody>
              {balances.map((b) => (
                <tr key={b.currency}><td>{b.currency}</td><td>{b.available}</td><td>{b.reserved}</td><td>{b.total}</td></tr>
              ))}
            </tbody>
          </table>
          <button onClick={disconnect}>ตัดการเชื่อมต่อ</button>
        </>
      ) : (
        <form onSubmit={connect} autoComplete="off">
          <h2>เชื่อมต่อ Bitkub</h2>
          <p>
            คีย์ไม่ถูกบันทึกลงดิสก์ เก็บในหน่วยความจำของเซิร์ฟเวอร์ในเครื่องจนกว่าจะปิดโปรแกรม
            ควรตั้ง IP whitelist ให้ API key นี้ใช้ได้เฉพาะ IP ของคุณ
          </p>
          <label>API key <input type="password" value={apiKey} onChange={(e) => setApiKey(e.target.value)} autoComplete="off" required /></label><br />
          <label>API secret <input type="password" value={apiSecret} onChange={(e) => setApiSecret(e.target.value)} autoComplete="off" required /></label><br />
          <label>
            <input type="checkbox" checked={noWithdraw} onChange={(e) => setNoWithdraw(e.target.checked)} />
            API key นี้ไม่มีสิทธิ์ถอนเงิน
          </label><br />
          <label>งบประมาณรอบนี้ (บาท) <input inputMode="decimal" value={budget} onChange={(e) => setBudget(e.target.value)} required /></label><br />
          <label>สูงสุดต่อคำสั่ง (บาท) <input inputMode="decimal" value={perOrder} onChange={(e) => setPerOrder(e.target.value)} required /></label><br />
          <label>จำนวนคำสั่งสูงสุด <input inputMode="numeric" value={maxOrders} onChange={(e) => setMaxOrders(e.target.value)} required /></label><br />
          <label>
            <input type="checkbox" checked={dryRun} onChange={(e) => setDryRun(e.target.checked)} />
            โหมดทดลอง (ไม่ส่งคำสั่งจริง)
          </label><br />
          <button type="submit" disabled={busy}>{busy ? "กำลังตรวจสอบ..." : "เชื่อมต่อ"}</button>
        </form>
      )}
    </section>
  );
}

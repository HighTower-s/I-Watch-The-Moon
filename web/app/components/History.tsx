"use client";

import { useCallback, useEffect, useState } from "react";
import { api, ApiError } from "../lib/api";
import { STATUS_TH } from "../lib/status";
import { useConnected } from "../lib/useConnected";

type Risk = { check: string; passed: boolean; detail: string; message_th?: string };
type Attempt = {
  id: string;
  created_at: string;
  coin: string;
  side: "buy" | "sell";
  amount_thb: string;
  amount_coin: string;
  price: string;
  dry_run: boolean;
  bitkub_order_id?: string;
  status: string;
  code?: string;
  message_th?: string;
  risk: Risk[];
};

const PAGE = 50;
// Must match thai.AbandonConfirmation on the server (contracts/http-api.md).
const ABANDON_TH = "ฉันตรวจสอบในแอป Bitkub แล้ว และไม่พบคำสั่งนี้";

const SIDE_TH = { buy: "ซื้อ", sell: "ขาย" };

export default function History() {
  const connected = useConnected();
  const [rows, setRows] = useState<Attempt[]>([]);
  const [more, setMore] = useState(false);
  const [checked, setChecked] = useState<Record<string, boolean>>({});
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  const load = useCallback(async (before?: string) => {
    setError("");
    try {
      const q = `?limit=${PAGE}` + (before ? `&before=${encodeURIComponent(before)}` : "");
      const r = await api<{ attempts: Attempt[] }>("GET", "/api/history" + q);
      setRows((old) => (before ? [...old, ...r.attempts] : r.attempts));
      setMore(r.attempts.length === PAGE);
    } catch (e) {
      setError(e instanceof ApiError ? e.messageTh : "เกิดข้อผิดพลาด");
    }
  }, []);

  useEffect(() => {
    if (connected) void load();
    else setRows([]);
  }, [connected, load]);

  if (!connected) return null;

  async function abandon(a: Attempt) {
    setBusy(true);
    setError("");
    try {
      await api("POST", `/api/attempts/${encodeURIComponent(a.id)}/resolve`, { confirmed: true });
      await load();
    } catch (e) {
      setError(e instanceof ApiError ? e.messageTh : "เกิดข้อผิดพลาด");
    } finally {
      setBusy(false);
    }
  }

  return (
    <section>
      <h2>ประวัติคำสั่ง</h2>
      <button type="button" onClick={() => load()} disabled={busy}>รีเฟรช</button>
      {rows.length === 0 ? (
        <p>ยังไม่มีประวัติ</p>
      ) : (
        <table>
          <thead>
            <tr>
              <th>เวลา</th>
              <th>เหรียญ</th>
              <th>ฝั่ง</th>
              <th>จำนวน</th>
              <th>ราคา (THB)</th>
              <th>เลขคำสั่ง Bitkub</th>
              <th>สถานะ</th>
              <th>เหตุผล</th>
            </tr>
          </thead>
          <tbody>
            {rows.map((a) => (
              <tr key={a.id}>
                <td>{new Date(a.created_at).toLocaleString("th-TH")}</td>
                <td>{a.coin}</td>
                <td>{SIDE_TH[a.side]}</td>
                <td>{a.side === "buy" ? `${a.amount_thb} THB` : `${a.amount_coin} ${a.coin}`}</td>
                <td>{a.price}</td>
                <td>{a.bitkub_order_id ?? "-"}</td>
                <td>
                  {STATUS_TH[a.status] ?? a.status}
                  {a.dry_run && " (โหมดจำลอง)"}
                </td>
                <td>
                  {a.message_th ?? ""}
                  {a.risk.filter((r) => !r.passed).map((r) => (
                    <div key={r.check}>{r.message_th}</div>
                  ))}
                  {a.status === "unknown" && (
                    <div>
                      <label>
                        <input type="checkbox" checked={!!checked[a.id]} onChange={(e) => setChecked({ ...checked, [a.id]: e.target.checked })} />
                        {ABANDON_TH}
                      </label>
                      <button type="button" onClick={() => abandon(a)} disabled={busy || !checked[a.id]}>ปิดรายการนี้</button>
                    </div>
                  )}
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      )}
      {more && (
        <button type="button" onClick={() => load(rows[rows.length - 1]?.created_at)} disabled={busy}>โหลดเพิ่ม</button>
      )}
      {error && <p role="alert">{error}</p>}
    </section>
  );
}

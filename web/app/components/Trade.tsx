"use client";

import { useCallback, useEffect, useState } from "react";
import { api, ApiError, State } from "../lib/api";

type Sym = { coin: string; min_quote_size: string; tradable: boolean };
type Risk = { check: string; passed: boolean; detail: string; message_th?: string };
type Preview = { preview_id: string; price: string; est_coin: string; amount_thb: string; est_fee_thb: string; price_fetched_at: string; risk: Risk[] };
type Placed = { attempt_id: string; status: string; bitkub_order_id?: string; message_th?: string };

const PREVIEW_SECONDS = 30; // matches the server default preview_ttl; the server decides

const STATUS_TH: Record<string, string> = {
  open: "วางคำสั่งแล้ว รอจับคู่",
  filled: "คำสั่งจับคู่ครบแล้ว",
  simulated: "จำลองคำสั่ง (ไม่ได้ส่งไป Bitkub)",
  unknown: "ไม่ทราบผลของคำสั่ง",
  rejected: "ระบบความเสี่ยงปฏิเสธ",
  failed: "Bitkub ปฏิเสธคำสั่ง",
};

export default function Trade() {
  const [connected, setConnected] = useState(false);
  const [symbols, setSymbols] = useState<Sym[]>([]);
  const [coin, setCoin] = useState("");
  const [side, setSide] = useState<"buy" | "sell">("buy");
  const [all, setAll] = useState(false);
  const [amount, setAmount] = useState("");
  const [preview, setPreview] = useState<Preview | null>(null);
  const [previewAt, setPreviewAt] = useState(0);
  const [now, setNow] = useState(() => Date.now());
  const [result, setResult] = useState<Placed | null>(null);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);

  // shortcut: polls /api/state every 3 s to notice connect and disconnect; use shared state if a third panel needs it.
  useEffect(() => {
    let alive = true;
    const tick = async () => {
      try {
        const s = await api<State>("GET", "/api/state");
        if (alive) setConnected(s.connected);
      } catch {
        if (alive) setConnected(false);
      }
      if (alive) setNow(Date.now());
    };
    void tick();
    const t = setInterval(tick, 3000);
    return () => {
      alive = false;
      clearInterval(t);
    };
  }, []);

  const loadSymbols = useCallback(async () => {
    try {
      const r = await api<{ symbols: Sym[] }>("GET", "/api/symbols");
      setSymbols(r.symbols.filter((s) => s.tradable));
    } catch (e) {
      setError(e instanceof ApiError ? e.messageTh : "เกิดข้อผิดพลาด");
    }
  }, []);

  useEffect(() => {
    if (connected) void loadSymbols();
    else {
      setPreview(null);
      setResult(null);
    }
  }, [connected, loadSymbols]);

  useEffect(() => {
    const t = setInterval(() => setNow(Date.now()), 1000);
    return () => clearInterval(t);
  }, []);

  if (!connected) return null;

  const min = symbols.find((s) => s.coin === coin)?.min_quote_size;
  const left = preview ? Math.max(0, PREVIEW_SECONDS - Math.floor((now - previewAt) / 1000)) : 0;
  const failed = preview?.risk.filter((r) => !r.passed) ?? [];
  const sell = side === "sell";
  const reset = () => { setPreview(null); setResult(null); };
  const canConfirm = !!preview && failed.length === 0 && left > 0 && !busy && !result;

  async function doPreview() {
    setError("");
    setResult(null);
    setPreview(null);
    setBusy(true);
    try {
      const body = !sell ? { coin, side, amount_thb: amount } : all ? { coin, side, all: true } : { coin, side, amount_coin: amount };
      setPreview(await api<Preview>("POST", "/api/preview", body));
      setPreviewAt(Date.now());
    } catch (e) {
      setError(e instanceof ApiError ? e.messageTh : "เกิดข้อผิดพลาด");
    } finally {
      setBusy(false);
    }
  }

  async function confirm() {
    if (!preview) return;
    setError("");
    setBusy(true); // disables the button: one click, one order
    try {
      setResult(await api<Placed>("POST", "/api/orders", { preview_id: preview.preview_id }));
    } catch (e) {
      setError(e instanceof ApiError ? e.messageTh : "เกิดข้อผิดพลาด");
      setPreview(null);
    } finally {
      setBusy(false);
    }
  }

  return (
    <section>
      <h2>{sell ? "ขาย (Limit ที่ราคาเสนอซื้อสูงสุด)" : "ซื้อ (Limit ที่ราคาเสนอขายต่ำสุด)"}</h2>
      <fieldset>
        <legend>ประเภทคำสั่ง</legend>
        <label>
          <input type="radio" name="side" checked={!sell} onChange={() => { setSide("buy"); setAll(false); setAmount(""); reset(); }} /> ซื้อ
        </label>
        <label>
          <input type="radio" name="side" checked={sell} onChange={() => { setSide("sell"); setAmount(""); reset(); }} /> ขาย
        </label>
      </fieldset>
      <label>
        เหรียญ
        <select value={coin} onChange={(e) => { setCoin(e.target.value); reset(); }}>
          <option value="">เลือกเหรียญ</option>
          {symbols.map((s) => (
            <option key={s.coin} value={s.coin}>{s.coin}/THB</option>
          ))}
        </select>
      </label>
      {min && <p>มูลค่าขั้นต่ำที่ Bitkub รับ: {min} THB</p>}
      <label>
        {sell ? `จำนวนเหรียญ (${coin || "เหรียญ"})` : "จำนวนเงิน (THB)"}
        <input inputMode="decimal" value={amount} disabled={sell && all} onChange={(e) => { setAmount(e.target.value); reset(); }} />
      </label>
      {sell && (
        <label>
          <input type="checkbox" checked={all} onChange={(e) => { setAll(e.target.checked); reset(); }} /> ขายทั้งหมดที่ใช้ได้
        </label>
      )}
      <button type="button" onClick={doPreview} disabled={busy || !coin || !(amount || (sell && all))}>ดูตัวอย่าง</button>

      {preview && (
        <div>
          <p>ราคาที่จะสั่ง: {preview.price} THB</p>
          {sell ? (
            <>
              <p>จำนวนที่จะขาย: {preview.est_coin} {coin}</p>
              <p>มูลค่าที่ราคานี้: {preview.amount_thb} THB</p>
            </>
          ) : (
            <p>ประมาณการเหรียญที่จะได้: {preview.est_coin} {coin} (ค่าประมาณ)</p>
          )}
          <p>ประมาณการค่าธรรมเนียม: {preview.est_fee_thb} THB (ค่าประมาณ)</p>
          <p>ตัวอย่างหมดอายุใน {left} วินาที</p>
          {failed.length > 0 && (
            <ul role="alert">
              {failed.map((r) => (
                <li key={r.check}>{r.message_th}</li>
              ))}
            </ul>
          )}
          <button type="button" onClick={confirm} disabled={!canConfirm}>{sell ? "ยืนยันขาย" : "ยืนยันสั่งซื้อ"}</button>
        </div>
      )}
      {result && (
        <p role="status">
          {STATUS_TH[result.status] ?? result.status}
          {result.message_th ? ` — ${result.message_th}` : ""}
        </p>
      )}
      {error && <p role="alert">{error}</p>}
    </section>
  );
}

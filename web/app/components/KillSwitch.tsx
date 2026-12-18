"use client";

import { useState } from "react";
import { api, ApiError } from "../lib/api";
import { useAppState } from "../lib/useConnected";

// KillSwitch blocks every new order at once (FR-012). Cancels keep working; turning it off asks first.
export default function KillSwitch() {
  const state = useAppState();
  const [on, setOn] = useState<boolean | null>(null); // the server's answer, until the next poll catches up
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  if (!state?.connected) return null;
  const active = on ?? state.kill_switch;

  async function toggle() {
    if (active && !window.confirm("ยกเลิกการหยุดฉุกเฉิน และเปิดให้ส่งคำสั่งใหม่ได้อีกครั้งใช่ไหม?")) return;
    setBusy(true);
    setError("");
    try {
      const r = await api<{ kill_switch: boolean }>("POST", "/api/kill-switch", { on: !active });
      setOn(r.kill_switch);
      setTimeout(() => setOn(null), 3500);
    } catch (e) {
      setError(e instanceof ApiError ? e.messageTh : "เกิดข้อผิดพลาด");
    } finally {
      setBusy(false);
    }
  }

  return (
    <section>
      <h2>หยุดฉุกเฉิน</h2>
      <p role="status">{active ? "เปิดอยู่: ระงับคำสั่งซื้อขายใหม่ทั้งหมด (ยังยกเลิกคำสั่งได้)" : "ปิดอยู่: ส่งคำสั่งได้ตามปกติ"}</p>
      <button type="button" onClick={toggle} disabled={busy} aria-pressed={active}>
        {active ? "ยกเลิกการหยุดฉุกเฉิน" : "หยุดคำสั่งใหม่ทั้งหมด"}
      </button>
      {error && <p role="alert">{error}</p>}
    </section>
  );
}

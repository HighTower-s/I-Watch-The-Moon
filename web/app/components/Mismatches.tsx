"use client";

import { useCallback, useEffect, useState } from "react";
import { api, ApiError } from "../lib/api";
import { STATUS_TH } from "../lib/status";
import { useAppState } from "../lib/useConnected";

type Mismatch = { id: string; detected_at: string; attempt_id?: string; kind: string; kind_th: string; local_value: string; bitkub_value: string; resolution: string };

// Mismatches shows the last reconciliation with Bitkub and what it had to correct (FR-014).
export default function Mismatches() {
  const state = useAppState();
  const connected = state?.connected ?? false;
  const [rows, setRows] = useState<Mismatch[]>([]);
  const [error, setError] = useState("");

  const load = useCallback(async () => {
    setError("");
    try {
      setRows((await api<{ mismatches: Mismatch[] }>("GET", "/api/mismatches")).mismatches);
    } catch (e) {
      setError(e instanceof ApiError ? e.messageTh : "เกิดข้อผิดพลาด");
    }
  }, []);

  const reconciledAt = state?.reconciled_at ?? null;
  useEffect(() => {
    if (connected) void load();
    else setRows([]);
  }, [connected, reconciledAt, load]); // reload after each reconciliation

  if (!connected) return null;

  return (
    <section>
      <h2>ตรวจสอบกับ Bitkub</h2>
      <p role="status">
        {reconciledAt
          ? `ตรวจสอบล่าสุด: ${new Date(reconciledAt).toLocaleString("th-TH")}`
          : "ยังไม่ได้ตรวจสอบหรือการตรวจสอบล่าสุดล้มเหลว: ระงับคำสั่งซื้อไว้ก่อน (ยังขายและยกเลิกได้)"}
      </p>
      {rows.length === 0 ? (
        <p>ไม่พบข้อมูลที่ไม่ตรงกัน</p>
      ) : (
        <table>
          <thead>
            <tr>
              <th>เวลา</th>
              <th>เรื่อง</th>
              <th>ในแอป</th>
              <th>ใน Bitkub</th>
            </tr>
          </thead>
          <tbody>
            {rows.map((m) => (
              <tr key={m.id}>
                <td>{new Date(m.detected_at).toLocaleString("th-TH")}</td>
                <td>{m.kind_th}</td>
                <td>{STATUS_TH[m.local_value] ?? m.local_value}</td>
                <td>{STATUS_TH[m.bitkub_value] ?? m.bitkub_value}</td>
              </tr>
            ))}
          </tbody>
        </table>
      )}
      {error && <p role="alert">{error}</p>}
    </section>
  );
}

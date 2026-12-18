"use client";

import { useEffect, useState } from "react";
import { api, State } from "./api";

// useConnected polls the local /api/state every 3 s to notice connect and disconnect.
// shortcut: each panel polls on its own (a cheap local call); share one poll if panels multiply.
export function useConnected(): boolean {
  const [connected, setConnected] = useState(false);
  useEffect(() => {
    let alive = true;
    const tick = async () => {
      try {
        const s = await api<State>("GET", "/api/state");
        if (alive) setConnected(s.connected);
      } catch {
        if (alive) setConnected(false);
      }
    };
    void tick();
    const t = setInterval(tick, 3000);
    return () => {
      alive = false;
      clearInterval(t);
    };
  }, []);
  return connected;
}

"use client";

import { useEffect, useState } from "react";
import { api, State } from "./api";

// useAppState polls the local /api/state every 3 s (connect, kill switch, reconciled_at); null until known or
// when the server cannot be reached.
// shortcut: each panel polls on its own (a cheap local call); share one poll if panels multiply.
export function useAppState(): State | null {
  const [state, setState] = useState<State | null>(null);
  useEffect(() => {
    let alive = true;
    const tick = async () => {
      try {
        const s = await api<State>("GET", "/api/state");
        if (alive) setState(s);
      } catch {
        if (alive) setState(null);
      }
    };
    void tick();
    const t = setInterval(tick, 3000);
    return () => {
      alive = false;
      clearInterval(t);
    };
  }, []);
  return state;
}

export function useConnected(): boolean {
  return useAppState()?.connected ?? false;
}

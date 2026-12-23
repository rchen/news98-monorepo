"use client";

import { useCallback, useEffect, useState } from "react";
import { Button } from "@/components/ui/button";
import { api } from "@/lib/api";

type Health = { status: string; version: string };
type State =
  | { kind: "loading" }
  | { kind: "ok"; health: Health }
  | { kind: "error"; message: string };

function fetchHealth(): Promise<State> {
  return api<Health>("/healthz").then(
    (health): State => ({ kind: "ok", health }),
    (e): State => ({ kind: "error", message: e instanceof Error ? e.message : String(e) }),
  );
}

export function HealthStatus() {
  const [state, setState] = useState<State>({ kind: "loading" });

  useEffect(() => {
    let cancelled = false;
    fetchHealth().then((s) => {
      if (!cancelled) setState(s);
    });
    return () => {
      cancelled = true;
    };
  }, []);

  const reload = useCallback(() => {
    setState({ kind: "loading" });
    fetchHealth().then(setState);
  }, []);

  return (
    <div className="flex items-center gap-4 rounded-lg border p-4">
      <div className="flex-1 text-sm">
        {state.kind === "loading" && <span>檢查 API 中…</span>}
        {state.kind === "ok" && (
          <span>
            API 狀態：{state.health.status}（版本 {state.health.version}）
          </span>
        )}
        {state.kind === "error" && (
          <span className="text-destructive">API 錯誤：{state.message}</span>
        )}
      </div>
      <Button variant="outline" onClick={reload}>
        重新檢查
      </Button>
    </div>
  );
}

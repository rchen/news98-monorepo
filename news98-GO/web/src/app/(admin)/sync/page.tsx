"use client";

import { Suspense, useState } from "react";
import { RefreshCwIcon, Trash2Icon } from "lucide-react";
import { DataTable, type Column } from "@/components/data-table";
import { PageHeader } from "@/components/page-header";
import { ErrorState, LoadingState } from "@/components/states";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { useApi } from "@/hooks/use-api";
import { useDelete } from "@/hooks/use-delete";
import { useListQuery } from "@/hooks/use-list-query";
import { api, toQueryString, type Paged } from "@/lib/api";

type Counts = { to_mysql: number; to_postgres: number; conflicts: number; errors: number; skipped: number };

type SyncState = {
  /** "host:port/database"；沒有設定 MySQL 時為空字串。 */
  mysql: string;
  enabled: boolean;
  interval: string;
  imported_at: string;
  last_started_at: string;
  last_finished_at: string;
  last_error: string;
  last_result: (Counts & { duration: string; tables: Record<string, Counts> }) | null;
  rows_tracked: number;
  conflicts: number;
  errors: number;
  tables: { name: string; direction: "both" | "from_mysql" }[];
};

type Conflict = {
  id: number;
  table_name: string;
  row_key: string;
  kind: "conflict" | "error";
  winner: "mysql" | "postgres" | "";
  message: string;
  mysql_row: Record<string, unknown> | null;
  postgres_row: Record<string, unknown> | null;
  count: number;
  created_at: string;
  last_seen_at: string;
};

const SIDE: Record<string, string> = { mysql: "MySQL（Laravel）", postgres: "PostgreSQL（Go）" };
const ALL = "all";

export default function SyncPage() {
  const state = useApi<SyncState>("/sync");
  return (
    <>
      <PageHeader
        title="資料同步"
        description="過渡期 Laravel（MySQL）與 Go 後台（PostgreSQL）的雙向同步狀態、衝突與錯誤紀錄"
      />
      {state.error ? (
        <ErrorState message={state.error} status={state.errorStatus} onRetry={state.reload} />
      ) : !state.data ? (
        <LoadingState />
      ) : (
        <div className="space-y-6">
          <StateCards state={state.data} onReload={state.reload} />
          <Suspense>
            <ConflictsTable tables={state.data.tables.map((t) => t.name)} onChange={state.reload} />
          </Suspense>
        </div>
      )}
    </>
  );
}

function StateCards({ state, onReload }: { state: SyncState; onReload: () => void }) {
  const r = state.last_result;
  const changedTables = r ? Object.entries(r.tables ?? {}).filter(([, c]) => Object.values(c).some((n) => n > 0)) : [];
  return (
    <div className="grid gap-4 lg:grid-cols-2">
      <Card>
        <CardHeader className="flex flex-row items-center justify-between">
          <CardTitle>狀態</CardTitle>
          <Button variant="ghost" size="icon-sm" aria-label="重新整理" onClick={onReload}>
            <RefreshCwIcon />
          </Button>
        </CardHeader>
        <CardContent>
          <dl className="grid grid-cols-[8rem_1fr] gap-x-4 gap-y-2 text-sm">
            <dt className="text-muted-foreground">MySQL</dt>
            <dd>{state.mysql || <span className="text-muted-foreground">未設定（MYSQL_DATABASE）</span>}</dd>
            <dt className="text-muted-foreground">背景同步</dt>
            <dd>
              {state.enabled ? (
                <Badge variant="outline">每 {state.interval}</Badge>
              ) : (
                <span className="text-muted-foreground">後台服務未啟用（SYNC_ENABLED），可能由 sync run 執行</span>
              )}
            </dd>
            <dt className="text-muted-foreground">首次匯入</dt>
            <dd>{state.imported_at || <span className="text-muted-foreground">尚未匯入（news98-admin sync import）</span>}</dd>
            <dt className="text-muted-foreground">上次同步</dt>
            <dd>
              {state.last_finished_at || "—"}
              {r && <span className="text-muted-foreground">（{r.duration}）</span>}
            </dd>
            <dt className="text-muted-foreground">追蹤的列數</dt>
            <dd className="tabular-nums">{state.rows_tracked.toLocaleString()}</dd>
            {state.last_error && (
              <>
                <dt className="text-destructive">上次錯誤</dt>
                <dd className="text-destructive break-all">{state.last_error}</dd>
              </>
            )}
          </dl>
        </CardContent>
      </Card>
      <Card>
        <CardHeader>
          <CardTitle>上次同步的結果</CardTitle>
        </CardHeader>
        <CardContent className="text-sm">
          {!r ? (
            <p className="text-muted-foreground">還沒有同步過</p>
          ) : changedTables.length === 0 ? (
            <p className="text-muted-foreground">沒有變動</p>
          ) : (
            <table className="w-full tabular-nums">
              <thead className="text-muted-foreground text-left">
                <tr>
                  <th className="font-normal">表</th>
                  <th className="font-normal">→ MySQL</th>
                  <th className="font-normal">→ PostgreSQL</th>
                  <th className="font-normal">衝突</th>
                  <th className="font-normal">錯誤</th>
                  <th className="font-normal">延後</th>
                </tr>
              </thead>
              <tbody>
                {changedTables.map(([name, c]) => (
                  <tr key={name}>
                    <td className="font-mono text-xs">{name}</td>
                    <td>{c.to_mysql}</td>
                    <td>{c.to_postgres}</td>
                    <td>{c.conflicts}</td>
                    <td className={c.errors > 0 ? "text-destructive" : undefined}>{c.errors}</td>
                    <td>{c.skipped}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          )}
          <p className="text-muted-foreground mt-3 text-xs">
            只從 MySQL 同步：{state.tables.filter((t) => t.direction === "from_mysql").map((t) => t.name).join("、")}
          </p>
        </CardContent>
      </Card>
    </div>
  );
}

function ConflictsTable({ tables, onChange }: { tables: string[]; onChange: () => void }) {
  const list = useListQuery(
    (q, f) => api<Paged<Conflict>>(`/sync/conflicts${toQueryString({ ...q, ...f })}`),
    { sort: "id", order: "desc" },
    ["kind", "table"],
  );
  const [selected, setSelected] = useState<(string | number)[]>([]);
  const [expanded, setExpanded] = useState<number[]>([]);
  const remove = useDelete("/sync/conflicts", () => {
    setSelected([]);
    list.reload();
    onChange();
  });
  const setFilter = (key: string, value: string) => list.setQuery({ filters: { [key]: value === ALL ? undefined : value } });

  const kindItems = [
    { value: ALL, label: "全部類型" },
    { value: "conflict", label: "衝突" },
    { value: "error", label: "錯誤" },
  ];
  const tableItems = [{ value: ALL, label: "全部的表" }, ...tables.map((t) => ({ value: t, label: t }))];

  const columns: Column<Conflict>[] = [
    { key: "id", header: "ID", sortKey: "id", className: "w-20", cell: (x) => x.id },
    {
      key: "kind",
      header: "類型",
      cell: (x) =>
        x.kind === "error" ? <Badge variant="destructive">錯誤</Badge> : <Badge variant="outline">衝突</Badge>,
    },
    { key: "table", header: "表", cell: (x) => <code className="text-xs">{x.table_name}</code> },
    { key: "row_key", header: "鍵", className: "max-w-48", cell: (x) => <code className="text-xs break-all">{x.row_key}</code> },
    {
      key: "message",
      header: "說明",
      className: "max-w-[32rem]",
      cell: (x) => {
        const open = expanded.includes(x.id);
        const hasRows = x.mysql_row || x.postgres_row;
        return (
          <div className="space-y-2">
            <p className="break-all">
              {x.message}
              {x.kind === "conflict" && x.winner && <span className="text-muted-foreground">；採用 {SIDE[x.winner]}</span>}
              {x.kind === "error" && x.count > 1 && <span className="text-muted-foreground">（{x.count} 次）</span>}
            </p>
            {hasRows && (
              <button
                type="button"
                className="text-muted-foreground text-xs hover:underline"
                aria-expanded={open}
                onClick={() => setExpanded(open ? expanded.filter((id) => id !== x.id) : [...expanded, x.id])}
              >
                {open ? "收合內容" : "比較兩邊的內容"}
              </button>
            )}
            {open && <RowDiff mysql={x.mysql_row} postgres={x.postgres_row} />}
          </div>
        );
      },
    },
    {
      key: "last_seen_at",
      header: "時間",
      sortKey: "last_seen_at",
      className: "whitespace-nowrap",
      cell: (x) => x.last_seen_at,
    },
    {
      key: "actions",
      header: <span className="sr-only">操作</span>,
      className: "w-12 text-right",
      cell: (x) => (
        <Button variant="ghost" size="icon-sm" aria-label={`刪除紀錄 ${x.id}`} onClick={() => remove([x.id], `#${x.id}`)}>
          <Trash2Icon />
        </Button>
      ),
    },
  ];

  return (
    <div className="space-y-3">
      <div className="flex flex-wrap items-center gap-2">
        <h2 className="mr-2 font-semibold">衝突與錯誤</h2>
        <Select items={kindItems} value={list.filters.kind ?? ALL} onValueChange={(v) => setFilter("kind", v ?? ALL)}>
          <SelectTrigger className="w-32" aria-label="類型">
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            {kindItems.map((k) => (
              <SelectItem key={k.value} value={k.value}>
                {k.label}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
        <Select items={tableItems} value={list.filters.table ?? ALL} onValueChange={(v) => setFilter("table", v ?? ALL)}>
          <SelectTrigger className="w-52" aria-label="表">
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            {tableItems.map((t) => (
              <SelectItem key={t.value} value={t.value}>
                {t.label}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
        {selected.length > 0 && (
          <Button variant="destructive" size="sm" onClick={() => remove(selected)}>
            <Trash2Icon />
            刪除選取的 {selected.length} 筆
          </Button>
        )}
      </div>
      <DataTable
        columns={columns}
        rowKey={(x) => x.id}
        {...list}
        onQueryChange={list.setQuery}
        onRetry={list.reload}
        emptyLabel="沒有衝突或錯誤"
        selected={selected}
        onSelectedChange={setSelected}
      />
      <p className="text-muted-foreground text-xs">
        衝突已自動處理（updated_at 較新的一邊為準；一邊刪除、一邊修改時保留修改），紀錄只供查核。錯誤會在每一輪重試，刪除紀錄不影響資料。
      </p>
    </div>
  );
}

/** 兩邊的內容並排，標示不同的欄位。 */
function RowDiff({ mysql, postgres }: { mysql: Record<string, unknown> | null; postgres: Record<string, unknown> | null }) {
  const keys = [...new Set([...Object.keys(mysql ?? {}), ...Object.keys(postgres ?? {})])];
  const show = (row: Record<string, unknown> | null, k: string) =>
    row === null ? "（不存在）" : row[k] === null || row[k] === undefined ? "NULL" : String(row[k]);
  return (
    <table className="w-full table-fixed text-xs">
      <thead className="text-muted-foreground text-left">
        <tr>
          <th className="w-28 font-normal">欄位</th>
          <th className="font-normal">{SIDE.mysql}</th>
          <th className="font-normal">{SIDE.postgres}</th>
        </tr>
      </thead>
      <tbody className="font-mono">
        {keys.map((k) => {
          const a = show(mysql, k);
          const b = show(postgres, k);
          return (
            <tr key={k} className={a !== b ? "bg-amber-500/10" : undefined}>
              <td className="align-top">{k}</td>
              <td className="align-top break-all">{a}</td>
              <td className="align-top break-all">{b}</td>
            </tr>
          );
        })}
      </tbody>
    </table>
  );
}

"use client";

import { Suspense, useState } from "react";
import { Trash2Icon } from "lucide-react";
import { DataTable, type Column } from "@/components/data-table";
import { PageHeader } from "@/components/page-header";
import { SearchBox } from "@/components/search-box";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { useApi } from "@/hooks/use-api";
import { useDelete } from "@/hooks/use-delete";
import { useListQuery } from "@/hooks/use-list-query";
import { api, toQueryString, type Paged } from "@/lib/api";
import { cn } from "@/lib/utils";

type LogUser = { id: number; username: string; name: string };

/** admin_operation_log 的一列。user 為 null 代表帳號已刪除。 */
type OperationLog = {
  id: number;
  user_id: number;
  user: LogUser | null;
  method: string;
  path: string;
  ip: string;
  input: string;
  created_at: string;
};

// laravel-admin 操作紀錄頁的方法顏色。
const METHOD_COLORS: Record<string, string> = {
  GET: "border-green-600/40 text-green-700 dark:text-green-400",
  POST: "border-amber-600/40 text-amber-700 dark:text-amber-400",
  PUT: "border-blue-600/40 text-blue-700 dark:text-blue-400",
  DELETE: "border-red-600/40 text-red-700 dark:text-red-400",
};

const ALL = "all";

export default function LogsPage() {
  return (
    <>
      <PageHeader title="操作紀錄" description="後台的每個請求（檢視操作紀錄本身不記錄），密碼等欄位已遮蔽" />
      <Suspense>
        <LogsTable />
      </Suspense>
    </>
  );
}

function LogsTable() {
  const list = useListQuery(
    (q, f) => api<Paged<OperationLog>>(`/auth/logs${toQueryString({ ...q, ...f })}`),
    { sort: "id", order: "desc" },
    ["user_id", "method", "path", "ip"],
  );
  const options = useApi<{ users: LogUser[]; methods: string[] }>("/auth/logs/users");
  const [selected, setSelected] = useState<(string | number)[]>([]);
  const [expanded, setExpanded] = useState<number[]>([]);
  const remove = useDelete("/auth/logs", () => {
    setSelected([]);
    list.reload();
  });

  const userItems = [
    { value: ALL, label: "全部使用者" },
    ...(options.data?.users ?? []).map((u) => ({ value: String(u.id), label: `${u.name}（${u.username}）` })),
  ];
  const methodItems = [{ value: ALL, label: "全部方法" }, ...(options.data?.methods ?? []).map((m) => ({ value: m, label: m }))];
  const setFilter = (key: string, value: string) => list.setQuery({ filters: { [key]: value === ALL ? undefined : value } });

  const columns: Column<OperationLog>[] = [
    { key: "id", header: "ID", sortKey: "id", className: "w-24", cell: (x) => x.id },
    {
      key: "user",
      header: "使用者",
      cell: (x) =>
        x.user ? (
          <button
            type="button"
            className="hover:underline"
            title="只看這個使用者"
            onClick={() => setFilter("user_id", String(x.user_id))}
          >
            {x.user.name}
          </button>
        ) : (
          <span className="text-muted-foreground">已刪除（#{x.user_id}）</span>
        ),
    },
    {
      key: "method",
      header: "方法",
      cell: (x) => (
        <Badge variant="outline" className={cn(METHOD_COLORS[x.method])}>
          {x.method}
        </Badge>
      ),
    },
    { key: "path", header: "路徑", cell: (x) => <code className="text-xs break-all">{x.path}</code> },
    { key: "ip", header: "IP", cell: (x) => <span className="tabular-nums">{x.ip}</span> },
    {
      key: "input",
      header: "輸入",
      className: "max-w-80",
      cell: (x) => {
        if (x.input === "[]" || x.input === "{}" || x.input === "") return <span className="text-muted-foreground">—</span>;
        const open = expanded.includes(x.id);
        return (
          <button
            type="button"
            aria-expanded={open}
            title={open ? "收合" : "展開"}
            className={cn("block max-w-80 text-left font-mono text-xs", open ? "break-all whitespace-pre-wrap" : "truncate")}
            onClick={() => setExpanded(open ? expanded.filter((id) => id !== x.id) : [...expanded, x.id])}
          >
            {open ? pretty(x.input) : x.input}
          </button>
        );
      },
    },
    { key: "created_at", header: "時間", sortKey: "created_at", className: "whitespace-nowrap", cell: (x) => x.created_at },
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

  const filtered = Object.keys(list.filters).length > 0;
  return (
    <div className="space-y-3">
      <div className="flex flex-wrap items-center gap-2">
        <Select items={userItems} value={list.filters.user_id ?? ALL} onValueChange={(v) => setFilter("user_id", v ?? ALL)}>
          <SelectTrigger className="w-48" aria-label="使用者">
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            {userItems.map((u) => (
              <SelectItem key={u.value} value={u.value}>
                {u.label}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
        <Select items={methodItems} value={list.filters.method ?? ALL} onValueChange={(v) => setFilter("method", v ?? ALL)}>
          <SelectTrigger className="w-32" aria-label="方法">
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            {methodItems.map((m) => (
              <SelectItem key={m.value} value={m.value}>
                {m.label}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
        <SearchBox value={list.filters.path ?? ""} placeholder="路徑（部分符合）" onSearch={(v) => setFilter("path", v || ALL)} />
        <SearchBox value={list.filters.ip ?? ""} placeholder="IP" onSearch={(v) => setFilter("ip", v || ALL)} />
        {filtered && (
          <Button
            variant="ghost"
            size="sm"
            onClick={() => list.setQuery({ filters: { user_id: undefined, method: undefined, path: undefined, ip: undefined } })}
          >
            清除篩選
          </Button>
        )}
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
        selected={selected}
        onSelectedChange={setSelected}
      />
    </div>
  );
}

/** 展開時把 JSON 排版；不是 JSON 就原樣顯示。 */
function pretty(input: string): string {
  try {
    return JSON.stringify(JSON.parse(input), null, 2);
  } catch {
    return input;
  }
}

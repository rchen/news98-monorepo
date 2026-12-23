"use client";

import { ArrowDownIcon, ArrowUpIcon, ArrowUpDownIcon, ChevronLeftIcon, ChevronRightIcon } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { EmptyState, ErrorState, LoadingState } from "@/components/states";
import type { ListQuery, Paged } from "@/lib/api";
import { cn } from "@/lib/utils";

export type Column<T> = {
  /** 欄位識別，React key 用。 */
  key: string;
  header: React.ReactNode;
  /** 可排序時填 API 的 sort 參數值。 */
  sortKey?: string;
  className?: string;
  cell: (row: T) => React.ReactNode;
};

const PER_PAGE_OPTIONS = [10, 20, 30, 50, 100];

/**
 * 資料表格：欄位排序、分頁、每頁筆數、載入 / 錯誤 / 空白狀態。
 * 通常搭配 useListQuery：
 *
 *   const list = useListQuery((q) => api<Paged<Ad>>(`/ads${toQueryString(q)}`));
 *   <DataTable columns={columns} rowKey={(r) => r.id} {...list} onQueryChange={list.setQuery} onRetry={list.reload} />
 */
export function DataTable<T>({
  columns,
  rowKey,
  data,
  query,
  onQueryChange,
  loading,
  error,
  errorStatus,
  onRetry,
  emptyLabel,
}: {
  columns: Column<T>[];
  rowKey: (row: T) => string | number;
  data?: Paged<T>;
  query: ListQuery;
  onQueryChange: (next: Partial<ListQuery>) => void;
  loading?: boolean;
  error?: string;
  /** error 的 HTTP 狀態碼，403 時顯示「沒有權限」。 */
  errorStatus?: number;
  onRetry?: () => void;
  emptyLabel?: string;
}) {
  const toggleSort = (sortKey: string) => {
    if (query.sort !== sortKey) onQueryChange({ sort: sortKey, order: "asc" });
    else onQueryChange({ sort: sortKey, order: query.order === "asc" ? "desc" : "asc" });
  };

  const total = data?.total ?? 0;
  const lastPage = Math.max(1, Math.ceil(total / query.per_page));

  let body: React.ReactNode;
  if (error) {
    body = <ErrorState message={error} status={errorStatus} onRetry={onRetry} />;
  } else if (!data) {
    body = <LoadingState />;
  } else if (data.data.length === 0) {
    body = <EmptyState label={emptyLabel} />;
  }

  return (
    <div className="space-y-3">
      <div className={cn("rounded-lg border", loading && data && "opacity-60 transition-opacity")}>
        <Table>
          <TableHeader>
            <TableRow>
              {columns.map((col) => (
                <TableHead key={col.key} className={col.className}>
                  {col.sortKey ? (
                    <button
                      type="button"
                      className="hover:text-foreground inline-flex items-center gap-1"
                      onClick={() => toggleSort(col.sortKey!)}
                    >
                      {col.header}
                      {query.sort === col.sortKey ? (
                        query.order === "asc" ? (
                          <ArrowUpIcon className="size-3.5" />
                        ) : (
                          <ArrowDownIcon className="size-3.5" />
                        )
                      ) : (
                        <ArrowUpDownIcon className="text-muted-foreground/60 size-3.5" />
                      )}
                    </button>
                  ) : (
                    col.header
                  )}
                </TableHead>
              ))}
            </TableRow>
          </TableHeader>
          <TableBody>
            {body ? (
              <TableRow>
                <TableCell colSpan={columns.length}>{body}</TableCell>
              </TableRow>
            ) : (
              data!.data.map((row) => (
                <TableRow key={rowKey(row)}>
                  {columns.map((col) => (
                    <TableCell key={col.key} className={col.className}>
                      {col.cell(row)}
                    </TableCell>
                  ))}
                </TableRow>
              ))
            )}
          </TableBody>
        </Table>
      </div>

      <div className="text-muted-foreground flex flex-wrap items-center justify-between gap-3 text-sm">
        <span>共 {total} 筆</span>
        <div className="flex items-center gap-2">
          <span>每頁</span>
          <Select
            items={PER_PAGE_OPTIONS.map((n) => ({ label: String(n), value: String(n) }))}
            value={String(query.per_page)}
            onValueChange={(v) => v && onQueryChange({ per_page: Number(v) })}
          >
            <SelectTrigger size="sm" className="w-20">
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              {PER_PAGE_OPTIONS.map((n) => (
                <SelectItem key={n} value={String(n)}>
                  {n}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
          <Button
            variant="outline"
            size="icon-sm"
            aria-label="上一頁"
            disabled={query.page <= 1}
            onClick={() => onQueryChange({ page: query.page - 1 })}
          >
            <ChevronLeftIcon />
          </Button>
          <span className="tabular-nums">
            {Math.min(query.page, lastPage)} / {lastPage}
          </span>
          <Button
            variant="outline"
            size="icon-sm"
            aria-label="下一頁"
            disabled={query.page >= lastPage}
            onClick={() => onQueryChange({ page: query.page + 1 })}
          >
            <ChevronRightIcon />
          </Button>
        </div>
      </div>
    </div>
  );
}

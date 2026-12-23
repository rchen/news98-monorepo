"use client";

import { Suspense, useState } from "react";
import Link from "next/link";
import { useSearchParams } from "next/navigation";
import { ExternalLinkIcon, PencilIcon, PlusIcon, Trash2Icon } from "lucide-react";
import { DataTable, type Column } from "@/components/data-table";
import { PageHeader } from "@/components/page-header";
import { SearchBox } from "@/components/search-box";
import { ErrorState, LoadingState } from "@/components/states";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { useDelete } from "@/hooks/use-delete";
import { useListQuery } from "@/hooks/use-list-query";
import { api, toQueryString, type Paged } from "@/lib/api";
import { AD_STATUS_LABELS, AD_TYPES, parseAdType, type Ad, type AdStatus, type AdType } from "./types";

// 廣告列表（規格 §7.2.2）：類型由網址 ?type= 決定（側邊選單的三個項目）。刪除為軟刪除。
export default function AdsPage() {
  return (
    <Suspense fallback={<LoadingState />}>
      <Ads />
    </Suspense>
  );
}

function Ads() {
  const type = parseAdType(useSearchParams().get("type"));
  if (!type) {
    return (
      <>
        <PageHeader title="廣告" />
        <ErrorState message="沒有這個廣告類型" />
      </>
    );
  }
  const info = AD_TYPES.find((t) => t.value === type)!;
  return (
    <>
      <PageHeader
        title={info.label}
        description={info.description}
        actions={
          <Button nativeButton={false} render={<Link href={`/ads/new/?type=${type}`} />}>
            <PlusIcon />
            新增
          </Button>
        }
      />
      {/* 換類型時重設勾選與狀態 */}
      <AdsTable key={type} type={type} />
    </>
  );
}

const ALL = "all";

const STATUS_VARIANT: Record<Exclude<AdStatus, "">, "default" | "secondary" | "outline"> = {
  active: "default",
  upcoming: "secondary",
  ended: "outline",
};

/** "YYYY-MM-DD HH:00:00" → "YYYY-MM-DD HH 時"（laravel-admin 顯示到小時）。 */
const hour = (s: string) => `${s.slice(0, 13)} 時`;

function AdsTable({ type }: { type: AdType }) {
  const timed = type !== "program";
  const list = useListQuery(
    (q, f) => api<Paged<Ad>>(`/ads${toQueryString({ ...q, ...f, type })}`),
    timed ? { sort: "start_datetime", order: "desc" } : { sort: "id", order: "desc" },
    ["q", "status"],
  );
  const [selected, setSelected] = useState<(string | number)[]>([]);
  const remove = useDelete("/ads", () => {
    setSelected([]);
    list.reload();
  });

  const deleteNote = (ads: Ad[]) => {
    const programs = ads.reduce((n, a) => n + a.program_count, 0);
    return programs > 0
      ? `有 ${programs} 個節目使用這些廣告，刪除後這些節目會解除綁定。App 下次同步後不再顯示。`
      : "App 下次同步後不再顯示。";
  };

  const columns: Column<Ad>[] = [
    { key: "id", header: "ID", sortKey: "id", className: "w-20", cell: (x) => x.id },
    {
      key: "image",
      header: "圖片",
      cell: (x) =>
        x.image_url ? (
          // eslint-disable-next-line @next/next/no-img-element
          <img src={x.image_url} alt="" className="bg-muted h-12 max-w-24 rounded border object-contain" loading="lazy" />
        ) : null,
    },
    { key: "title", header: "名稱", cell: (x) => x.title || <span className="text-muted-foreground">—</span> },
    {
      key: "link",
      header: "連結",
      className: "w-16",
      cell: (x) =>
        x.link ? (
          <Button
            variant="ghost"
            size="icon-sm"
            aria-label={`開啟連結 ${x.link}`}
            title={x.link}
            nativeButton={false}
            render={<a href={x.link} target="_blank" rel="noreferrer" />}
          >
            <ExternalLinkIcon />
          </Button>
        ) : null,
    },
    ...(timed
      ? ([
          { key: "start", header: "開始時間", sortKey: "start_datetime", className: "whitespace-nowrap", cell: (x) => hour(x.start_datetime) },
          { key: "end", header: "結束時間", sortKey: "end_datetime", className: "whitespace-nowrap", cell: (x) => hour(x.end_datetime) },
          {
            key: "status",
            header: "狀態",
            cell: (x) =>
              x.status ? <Badge variant={STATUS_VARIANT[x.status]}>{AD_STATUS_LABELS[x.status]}</Badge> : null,
          },
        ] satisfies Column<Ad>[])
      : ([
          {
            key: "programs",
            header: "使用的節目",
            cell: (x) => (x.program_count > 0 ? `${x.program_count} 個` : <span className="text-muted-foreground">—</span>),
          },
        ] satisfies Column<Ad>[])),
    { key: "updated_at", header: "更新時間", sortKey: "updated_at", className: "whitespace-nowrap", cell: (x) => x.updated_at },
    {
      key: "actions",
      header: <span className="sr-only">操作</span>,
      className: "w-24 text-right",
      cell: (x) => (
        <div className="flex justify-end gap-1">
          <Button
            variant="ghost"
            size="icon-sm"
            aria-label={`編輯 ${x.title}`}
            nativeButton={false}
            render={<Link href={`/ads/edit/?id=${x.id}`} />}
          >
            <PencilIcon />
          </Button>
          <Button variant="ghost" size="icon-sm" aria-label={`刪除 ${x.title}`} onClick={() => remove([x.id], x.title, deleteNote([x]))}>
            <Trash2Icon />
          </Button>
        </div>
      ),
    },
  ];

  const statusItems = [
    { value: ALL, label: "全部狀態" },
    ...Object.entries(AD_STATUS_LABELS).map(([value, label]) => ({ value, label })),
  ];
  const rows = list.data?.data ?? [];

  return (
    <div className="space-y-3">
      <div className="flex flex-wrap items-center gap-2">
        {timed && (
          <Select
            items={statusItems}
            value={list.filters.status ?? ALL}
            onValueChange={(v) => list.setQuery({ filters: { status: !v || v === ALL ? undefined : v } })}
          >
            <SelectTrigger className="w-32" aria-label="狀態">
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              {statusItems.map((s) => (
                <SelectItem key={s.value} value={s.value}>
                  {s.label}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
        )}
        <SearchBox value={list.filters.q ?? ""} placeholder="搜尋名稱或連結" onSearch={(q) => list.setQuery({ filters: { q } })} />
        {selected.length > 0 && (
          <Button
            variant="destructive"
            size="sm"
            onClick={() => remove(selected, undefined, deleteNote(rows.filter((a) => selected.includes(a.id))))}
          >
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
      {timed && <p className="text-muted-foreground text-xs">時間為台灣時間。</p>}
    </div>
  );
}

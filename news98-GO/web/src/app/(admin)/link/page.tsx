"use client";

import { Suspense, useState } from "react";
import Link from "next/link";
import { PencilIcon, PlusIcon, Trash2Icon } from "lucide-react";
import { DataTable, type Column } from "@/components/data-table";
import { PageHeader } from "@/components/page-header";
import { SearchBox } from "@/components/search-box";
import { Button } from "@/components/ui/button";
import { useDelete } from "@/hooks/use-delete";
import { useListQuery } from "@/hooks/use-list-query";
import { api, toQueryString, type Paged } from "@/lib/api";
import type { SiteLink } from "./types";

// 站台連結（規格 §7.6）：App 的「連結」頁。刪除為硬刪除，圖片一併刪除。
export default function LinksPage() {
  return (
    <>
      <PageHeader
        title="站台連結"
        description="App 連結頁顯示的項目"
        actions={
          <Button nativeButton={false} render={<Link href="/link/new/" />}>
            <PlusIcon />
            新增
          </Button>
        }
      />
      <Suspense>
        <LinksTable />
      </Suspense>
    </>
  );
}

function LinksTable() {
  const list = useListQuery(
    (q, f) => api<Paged<SiteLink>>(`/link${toQueryString({ ...q, ...f })}`),
    { sort: "order", order: "asc" },
    ["q"],
  );
  const [selected, setSelected] = useState<(string | number)[]>([]);
  const remove = useDelete("/link", () => {
    setSelected([]);
    list.reload();
  });
  const label = (x: SiteLink) => x.title.replace(/\s+/g, " ");

  const columns: Column<SiteLink>[] = [
    { key: "id", header: "ID", sortKey: "id", className: "w-24", cell: (x) => x.id },
    { key: "title", header: "名稱", cell: (x) => <span className="whitespace-pre-line">{x.title}</span> },
    {
      key: "image",
      header: "圖片",
      cell: (x) =>
        x.image_url ? (
          // eslint-disable-next-line @next/next/no-img-element
          <img src={x.image_url} alt="" className="bg-muted size-12 rounded border object-contain" loading="lazy" />
        ) : null,
    },
    {
      key: "link",
      header: "連結",
      cell: (x) =>
        x.link ? (
          <a href={x.link} target="_blank" rel="noreferrer" className="break-all underline-offset-4 hover:underline">
            {x.link}
          </a>
        ) : (
          <span className="text-muted-foreground">—</span>
        ),
    },
    { key: "order", header: "排序", sortKey: "order", className: "w-24", cell: (x) => x.order },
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
            aria-label={`編輯 ${label(x)}`}
            nativeButton={false}
            render={<Link href={`/link/edit/?id=${x.id}`} />}
          >
            <PencilIcon />
          </Button>
          <Button
            variant="ghost"
            size="icon-sm"
            aria-label={`刪除 ${label(x)}`}
            onClick={() => remove([x.id], label(x), "圖片檔也會一起刪除，無法復原。")}
          >
            <Trash2Icon />
          </Button>
        </div>
      ),
    },
  ];

  return (
    <div className="space-y-3">
      <div className="flex flex-wrap items-center gap-2">
        <SearchBox value={list.filters.q ?? ""} placeholder="搜尋名稱或連結" onSearch={(q) => list.setQuery({ filters: { q } })} />
        {selected.length > 0 && (
          <Button variant="destructive" size="sm" onClick={() => remove(selected, undefined, "圖片檔也會一起刪除，無法復原。")}>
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

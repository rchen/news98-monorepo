"use client";

import { Suspense, useState } from "react";
import Link from "next/link";
import { PencilIcon, PlusIcon, Trash2Icon } from "lucide-react";
import { DataTable, type Column } from "@/components/data-table";
import { PageHeader } from "@/components/page-header";
import { SearchBox } from "@/components/search-box";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { useDelete } from "@/hooks/use-delete";
import { useListQuery } from "@/hooks/use-list-query";
import { api, toQueryString, type Paged } from "@/lib/api";
import { ADMINISTRATOR, type Role } from "./types";

export default function RolesPage() {
  return (
    <>
      <PageHeader
        title="角色"
        description="角色擁有的權限，會套用到所屬的管理員；Administrator 角色擁有全部權限"
        actions={
          <Button nativeButton={false} render={<Link href="/auth/roles/new/" />}>
            <PlusIcon />
            新增
          </Button>
        }
      />
      <Suspense>
        <RolesTable />
      </Suspense>
    </>
  );
}

function RolesTable() {
  const list = useListQuery(
    (q, f) => api<Paged<Role>>(`/auth/roles${toQueryString({ ...q, ...f })}`),
    { sort: "id", order: "asc" },
    ["q"],
  );
  const [selected, setSelected] = useState<(string | number)[]>([]);
  const remove = useDelete("/auth/roles", () => {
    setSelected([]);
    list.reload();
  });

  const columns: Column<Role>[] = [
    { key: "id", header: "ID", sortKey: "id", className: "w-20", cell: (x) => x.id },
    { key: "slug", header: "Slug", sortKey: "slug", cell: (x) => <code className="text-xs">{x.slug}</code> },
    { key: "name", header: "名稱", sortKey: "name", cell: (x) => x.name },
    {
      key: "permissions",
      header: "權限",
      cell: (x) =>
        x.slug === ADMINISTRATOR ? (
          <span className="text-muted-foreground text-xs">全部權限</span>
        ) : (
          <div className="flex flex-wrap gap-1">
            {x.permissions.map((p) => (
              <Badge key={p.id} variant="secondary">
                {p.name}
              </Badge>
            ))}
          </div>
        ),
    },
    { key: "created_at", header: "建立時間", sortKey: "created_at", cell: (x) => x.created_at },
    { key: "updated_at", header: "更新時間", sortKey: "updated_at", cell: (x) => x.updated_at },
    {
      key: "actions",
      header: <span className="sr-only">操作</span>,
      className: "w-24 text-right",
      cell: (x) => (
        <div className="flex justify-end gap-1">
          <Button
            variant="ghost"
            size="icon-sm"
            aria-label={`編輯 ${x.name}`}
            nativeButton={false}
            render={<Link href={`/auth/roles/edit/?id=${x.id}`} />}
          >
            <PencilIcon />
          </Button>
          <Button
            variant="ghost"
            size="icon-sm"
            aria-label={`刪除 ${x.name}`}
            disabled={x.slug === ADMINISTRATOR}
            onClick={() => remove([x.id], x.name)}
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
        <SearchBox
          value={list.filters.q ?? ""}
          placeholder="搜尋 slug 或名稱"
          onSearch={(q) => list.setQuery({ filters: { q } })}
        />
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

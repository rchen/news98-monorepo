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
import type { AdminUser } from "./types";

export default function UsersPage() {
  return (
    <>
      <PageHeader
        title="管理員"
        description="後台帳號、角色與個別權限"
        actions={
          <Button nativeButton={false} render={<Link href="/auth/users/new/" />}>
            <PlusIcon />
            新增
          </Button>
        }
      />
      <Suspense>
        <UsersTable />
      </Suspense>
    </>
  );
}

function UsersTable() {
  const list = useListQuery(
    (q, f) => api<Paged<AdminUser>>(`/auth/users${toQueryString({ ...q, ...f })}`),
    { sort: "id", order: "asc" },
    ["q"],
  );
  const [selected, setSelected] = useState<(string | number)[]>([]);
  const remove = useDelete("/auth/users", () => {
    setSelected([]);
    list.reload();
  });

  const columns: Column<AdminUser>[] = [
    { key: "id", header: "ID", sortKey: "id", className: "w-20", cell: (u) => u.id },
    { key: "username", header: "帳號", sortKey: "username", cell: (u) => u.username },
    { key: "name", header: "名稱", sortKey: "name", cell: (u) => u.name },
    {
      key: "roles",
      header: "角色",
      cell: (u) => (
        <div className="flex flex-wrap gap-1">
          {u.roles.map((r) => (
            <Badge key={r.id} variant="secondary">
              {r.name}
            </Badge>
          ))}
        </div>
      ),
    },
    { key: "created_at", header: "建立時間", sortKey: "created_at", cell: (u) => u.created_at },
    { key: "updated_at", header: "更新時間", sortKey: "updated_at", cell: (u) => u.updated_at },
    {
      key: "actions",
      header: <span className="sr-only">操作</span>,
      className: "w-24 text-right",
      cell: (u) => (
        <div className="flex justify-end gap-1">
          <Button
            variant="ghost"
            size="icon-sm"
            aria-label={`編輯 ${u.username}`}
            nativeButton={false}
            render={<Link href={`/auth/users/edit/?id=${u.id}`} />}
          >
            <PencilIcon />
          </Button>
          <Button variant="ghost" size="icon-sm" aria-label={`刪除 ${u.username}`} onClick={() => remove([u.id], u.username)}>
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
          placeholder="搜尋帳號或名稱"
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
        rowKey={(u) => u.id}
        {...list}
        onQueryChange={list.setQuery}
        onRetry={list.reload}
        selected={selected}
        onSelectedChange={setSelected}
      />
    </div>
  );
}

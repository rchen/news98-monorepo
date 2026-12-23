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
import { PermissionRoutes } from "./routes";
import type { Permission } from "./types";

export default function PermissionsPage() {
  return (
    <>
      <PageHeader
        title="權限"
        description="每個權限是一組可以使用的 HTTP 方法與後台路徑，再指派給角色或管理員"
        actions={
          <Button nativeButton={false} render={<Link href="/auth/permissions/new/" />}>
            <PlusIcon />
            新增
          </Button>
        }
      />
      <Suspense>
        <PermissionsTable />
      </Suspense>
    </>
  );
}

function PermissionsTable() {
  const list = useListQuery(
    (q, f) => api<Paged<Permission>>(`/auth/permissions${toQueryString({ ...q, ...f })}`),
    { sort: "id", order: "asc" },
    ["q"],
  );
  const [selected, setSelected] = useState<(string | number)[]>([]);
  const remove = useDelete("/auth/permissions", () => {
    setSelected([]);
    list.reload();
  });

  const columns: Column<Permission>[] = [
    { key: "id", header: "ID", sortKey: "id", className: "w-20", cell: (x) => x.id },
    { key: "slug", header: "Slug", sortKey: "slug", cell: (x) => <code className="text-xs">{x.slug}</code> },
    { key: "name", header: "名稱", sortKey: "name", cell: (x) => x.name },
    { key: "routes", header: "路由", cell: (x) => <PermissionRoutes p={x} /> },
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
            render={<Link href={`/auth/permissions/edit/?id=${x.id}`} />}
          >
            <PencilIcon />
          </Button>
          <Button variant="ghost" size="icon-sm" aria-label={`刪除 ${x.name}`} onClick={() => remove([x.id], x.name)}>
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
          placeholder="搜尋 slug、名稱或路徑"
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

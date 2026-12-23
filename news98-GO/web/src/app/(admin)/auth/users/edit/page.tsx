"use client";

import { Suspense } from "react";
import { useSearchParams } from "next/navigation";
import { PageHeader } from "@/components/page-header";
import { ErrorState, LoadingState } from "@/components/states";
import { useApi } from "@/hooks/use-api";
import type { AdminUserDetail, UserOptions } from "../types";
import { UserForm } from "../user-form";

export default function EditUserPage() {
  return (
    <>
      <PageHeader title="編輯管理員" />
      <Suspense fallback={<LoadingState />}>
        <EditUser />
      </Suspense>
    </>
  );
}

function EditUser() {
  const id = useSearchParams().get("id");
  const { data, error, errorStatus, reload } = useApi<{ data: AdminUserDetail; options: UserOptions }>(
    id ? `/auth/users/${encodeURIComponent(id)}/edit` : null,
  );
  if (!id) return <ErrorState message="網址缺少 id" />;
  if (error) return <ErrorState message={error} status={errorStatus} onRetry={reload} />;
  if (!data) return <LoadingState />;
  // key：切換到另一筆時重設表單狀態。
  return <UserForm key={data.data.id} user={data.data} options={data.options} />;
}

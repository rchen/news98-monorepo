"use client";

import { Suspense } from "react";
import { useSearchParams } from "next/navigation";
import { PageHeader } from "@/components/page-header";
import { ErrorState, LoadingState } from "@/components/states";
import { useApi } from "@/hooks/use-api";
import { RoleForm } from "../role-form";
import type { RoleDetail, RoleOptions } from "../types";

export default function EditRolePage() {
  return (
    <>
      <PageHeader title="編輯角色" />
      <Suspense fallback={<LoadingState />}>
        <EditRole />
      </Suspense>
    </>
  );
}

function EditRole() {
  const id = useSearchParams().get("id");
  const { data, error, errorStatus, reload } = useApi<{ data: RoleDetail; options: RoleOptions }>(
    id ? `/auth/roles/${encodeURIComponent(id)}/edit` : null,
  );
  if (!id) return <ErrorState message="網址缺少 id" />;
  if (error) return <ErrorState message={error} status={errorStatus} onRetry={reload} />;
  if (!data) return <LoadingState />;
  return <RoleForm key={data.data.id} role={data.data} options={data.options} />;
}

"use client";

import { Suspense } from "react";
import { useSearchParams } from "next/navigation";
import { PageHeader } from "@/components/page-header";
import { ErrorState, LoadingState } from "@/components/states";
import { useApi } from "@/hooks/use-api";
import { PermissionForm } from "../permission-form";
import type { Permission } from "../types";

export default function EditPermissionPage() {
  return (
    <>
      <PageHeader title="編輯權限" />
      <Suspense fallback={<LoadingState />}>
        <EditPermission />
      </Suspense>
    </>
  );
}

function EditPermission() {
  const id = useSearchParams().get("id");
  const { data, error, errorStatus, reload } = useApi<{ data: Permission }>(
    id ? `/auth/permissions/${encodeURIComponent(id)}` : null,
  );
  if (!id) return <ErrorState message="網址缺少 id" />;
  if (error) return <ErrorState message={error} status={errorStatus} onRetry={reload} />;
  if (!data) return <LoadingState />;
  return <PermissionForm key={data.data.id} permission={data.data} />;
}

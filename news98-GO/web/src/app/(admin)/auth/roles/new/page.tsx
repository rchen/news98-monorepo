"use client";

import { PageHeader } from "@/components/page-header";
import { ErrorState, LoadingState } from "@/components/states";
import { useApi } from "@/hooks/use-api";
import { RoleForm } from "../role-form";
import type { RoleOptions } from "../types";

export default function NewRolePage() {
  const { data, error, errorStatus, reload } = useApi<{ options: RoleOptions }>("/auth/roles/create");
  return (
    <>
      <PageHeader title="新增角色" />
      {error ? (
        <ErrorState message={error} status={errorStatus} onRetry={reload} />
      ) : !data ? (
        <LoadingState />
      ) : (
        <RoleForm options={data.options} />
      )}
    </>
  );
}

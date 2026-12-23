"use client";

import { PageHeader } from "@/components/page-header";
import { ErrorState, LoadingState } from "@/components/states";
import { useApi } from "@/hooks/use-api";
import type { UserOptions } from "../types";
import { UserForm } from "../user-form";

export default function NewUserPage() {
  const { data, error, errorStatus, reload } = useApi<{ options: UserOptions }>("/auth/users/create");
  return (
    <>
      <PageHeader title="新增管理員" />
      {error ? (
        <ErrorState message={error} status={errorStatus} onRetry={reload} />
      ) : !data ? (
        <LoadingState />
      ) : (
        <UserForm options={data.options} />
      )}
    </>
  );
}

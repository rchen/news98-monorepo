"use client";

import { PageHeader } from "@/components/page-header";
import { ErrorState, LoadingState } from "@/components/states";
import { useApi } from "@/hooks/use-api";
import { LinkForm } from "../link-form";

export default function NewLinkPage() {
  const { data, error, errorStatus, reload } = useApi<{ defaults: { order: number } }>("/link/create");
  return (
    <>
      <PageHeader title="新增連結" />
      {error ? (
        <ErrorState message={error} status={errorStatus} onRetry={reload} />
      ) : !data ? (
        <LoadingState />
      ) : (
        <LinkForm defaultOrder={data.defaults.order} />
      )}
    </>
  );
}

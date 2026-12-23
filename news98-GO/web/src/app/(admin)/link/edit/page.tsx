"use client";

import { Suspense } from "react";
import { useSearchParams } from "next/navigation";
import { PageHeader } from "@/components/page-header";
import { ErrorState, LoadingState } from "@/components/states";
import { useApi } from "@/hooks/use-api";
import { LinkForm } from "../link-form";
import type { SiteLink } from "../types";

export default function EditLinkPage() {
  return (
    <>
      <PageHeader title="編輯連結" />
      <Suspense fallback={<LoadingState />}>
        <EditLink />
      </Suspense>
    </>
  );
}

function EditLink() {
  const id = useSearchParams().get("id");
  const { data, error, errorStatus, reload } = useApi<{ data: SiteLink }>(id ? `/link/${encodeURIComponent(id)}` : null);
  if (!id) return <ErrorState message="網址缺少 id" />;
  if (error) return <ErrorState message={error} status={errorStatus} onRetry={reload} />;
  if (!data) return <LoadingState />;
  return <LinkForm key={data.data.id} link={data.data} />;
}

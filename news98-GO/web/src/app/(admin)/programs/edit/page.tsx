"use client";

import { Suspense } from "react";
import { useSearchParams } from "next/navigation";
import { PageHeader } from "@/components/page-header";
import { ErrorState, LoadingState } from "@/components/states";
import { useApi } from "@/hooks/use-api";
import { ProgramForm } from "../program-form";
import type { AdOption, Program } from "../types";

export default function EditProgramPage() {
  return (
    <>
      <PageHeader title="編輯節目" />
      <Suspense fallback={<LoadingState />}>
        <EditProgram />
      </Suspense>
    </>
  );
}

function EditProgram() {
  const id = useSearchParams().get("id");
  const { data, error, errorStatus, reload } = useApi<{ data: Program; ads: AdOption[] }>(
    id ? `/programs/${encodeURIComponent(id)}/edit` : null,
  );
  if (!id) return <ErrorState message="網址缺少 id" />;
  if (error) return <ErrorState message={error} status={errorStatus} onRetry={reload} />;
  if (!data) return <LoadingState />;
  return <ProgramForm key={data.data.id} program={data.data} ads={data.ads} />;
}

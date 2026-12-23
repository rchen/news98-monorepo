"use client";

import { Suspense } from "react";
import { useSearchParams } from "next/navigation";
import { PageHeader } from "@/components/page-header";
import { ErrorState, LoadingState } from "@/components/states";
import { useApi } from "@/hooks/use-api";
import { AdForm } from "../ad-form";
import { adTypeLabel, type Ad } from "../types";

export default function EditAdPage() {
  return (
    <Suspense fallback={<LoadingState />}>
      <EditAd />
    </Suspense>
  );
}

function EditAd() {
  const id = useSearchParams().get("id");
  const { data, error, errorStatus, reload } = useApi<{ data: Ad }>(id ? `/ads/${encodeURIComponent(id)}` : null);
  const ad = data?.data;
  return (
    <>
      <PageHeader title={ad ? `編輯${adTypeLabel(ad.type)}` : "編輯廣告"} />
      {!id ? (
        <ErrorState message="網址缺少 id" />
      ) : error ? (
        <ErrorState message={error} status={errorStatus} onRetry={reload} />
      ) : !ad ? (
        <LoadingState />
      ) : (
        <AdForm key={ad.id} ad={ad} type={ad.type} />
      )}
    </>
  );
}

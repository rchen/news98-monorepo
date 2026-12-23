"use client";

import { Suspense } from "react";
import { useSearchParams } from "next/navigation";
import { PageHeader } from "@/components/page-header";
import { ErrorState, LoadingState } from "@/components/states";
import { AdForm } from "../ad-form";
import { adTypeLabel, parseAdType } from "../types";

export default function NewAdPage() {
  return (
    <Suspense fallback={<LoadingState />}>
      <NewAd />
    </Suspense>
  );
}

function NewAd() {
  const type = parseAdType(useSearchParams().get("type"));
  if (!type) {
    return (
      <>
        <PageHeader title="新增廣告" />
        <ErrorState message="沒有這個廣告類型" />
      </>
    );
  }
  return (
    <>
      <PageHeader title={`新增${adTypeLabel(type)}`} />
      <AdForm type={type} />
    </>
  );
}

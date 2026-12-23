"use client";

import { Suspense } from "react";
import { useSearchParams } from "next/navigation";
import { PageHeader } from "@/components/page-header";
import { ErrorState, LoadingState } from "@/components/states";
import { useApi } from "@/hooks/use-api";
import { ProgramForm } from "../program-form";
import type { AdOption } from "../types";

type Options = { ads: AdOption[]; defaults: { start_date: string; start_time: string; end_time: string } };

export default function NewProgramPage() {
  return (
    <>
      <PageHeader title="新增節目" />
      <Suspense fallback={<LoadingState />}>
        <NewProgram />
      </Suspense>
    </>
  );
}

/** ?date=YYYY-MM-DD&time=HH:mm（從週曆的空格點進來）預填日期與開始時間，結束時間為一小時後。 */
function NewProgram() {
  const params = useSearchParams();
  const date = params.get("date") ?? "";
  const time = params.get("time") ?? "";
  const { data, error, errorStatus, reload } = useApi<Options>(`/programs/create?date=${encodeURIComponent(date)}`);
  if (error) return <ErrorState message={error} status={errorStatus} onRetry={reload} />;
  if (!data) return <LoadingState />;
  const defaults = { ...data.defaults };
  const m = /^(\d{2}):(\d{2})$/.exec(time);
  if (m && Number(m[1]) < 24 && Number(m[2]) < 60) {
    defaults.start_time = time;
    defaults.end_time = `${String((Number(m[1]) + 1) % 24).padStart(2, "0")}:${m[2]}`;
  }
  return <ProgramForm defaults={defaults} ads={data.ads} />;
}

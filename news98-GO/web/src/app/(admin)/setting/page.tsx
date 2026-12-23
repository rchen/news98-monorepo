"use client";

import { PageHeader } from "@/components/page-header";
import { ErrorState, LoadingState } from "@/components/states";
import { useApi } from "@/hooks/use-api";
import { SettingForm, type SettingData } from "./setting-form";

// 設定（規格 §7.7）：App 讀取的音源網址與版號。
export default function SettingPage() {
  const { data, error, errorStatus, reload } = useApi<SettingData>("/setting");
  return (
    <>
      <PageHeader title="設定" description="App 讀取的音源網址與最新版號（GET /api/setting）" />
      {error ? (
        <ErrorState message={error} status={errorStatus} onRetry={reload} />
      ) : !data ? (
        <LoadingState />
      ) : (
        <SettingForm initial={data} />
      )}
    </>
  );
}

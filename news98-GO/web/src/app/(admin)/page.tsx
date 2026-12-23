"use client";

import { Markdown } from "@/components/markdown";
import { PageHeader } from "@/components/page-header";
import { ErrorState, LoadingState } from "@/components/states";
import { Card, CardContent } from "@/components/ui/card";
import { useApi } from "@/hooks/use-api";

// 首頁（規格 §7.1）：顯示 News98.md（Go 端 internal/home/News98.md）。
export default function Home() {
  const { data, error, errorStatus, reload } = useApi<{ title: string; markdown: string }>("/");
  return (
    <>
      <PageHeader title="首頁" />
      {error ? (
        <ErrorState message={error} status={errorStatus} onRetry={reload} />
      ) : !data ? (
        <LoadingState />
      ) : (
        <Card className="max-w-3xl">
          <CardContent>
            <Markdown source={data.markdown} />
          </CardContent>
        </Card>
      )}
    </>
  );
}

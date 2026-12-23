"use client";

import { Suspense } from "react";
import { useRouter, useSearchParams } from "next/navigation";
import { PageHeader } from "@/components/page-header";
import { ErrorState, LoadingState } from "@/components/states";
import { Card, CardContent } from "@/components/ui/card";
import { useApi } from "@/hooks/use-api";
import { useAuth } from "@/lib/auth";
import { MenuForm } from "../menu-form";
import type { MenuNode, MenuOptions } from "../types";

export default function EditMenuPage() {
  return (
    <>
      <PageHeader title="編輯選單" />
      <Suspense fallback={<LoadingState />}>
        <EditMenu />
      </Suspense>
    </>
  );
}

function EditMenu() {
  const router = useRouter();
  const { reload: reloadMe } = useAuth();
  const id = useSearchParams().get("id");
  const { data, error, errorStatus, reload } = useApi<{ data: MenuNode; options: MenuOptions }>(
    id ? `/auth/menu/${encodeURIComponent(id)}/edit` : null,
  );
  if (!id) return <ErrorState message="網址缺少 id" />;
  if (error) return <ErrorState message={error} status={errorStatus} onRetry={reload} />;
  if (!data) return <LoadingState />;
  return (
    <Card className="max-w-2xl">
      <CardContent>
        <MenuForm
          key={data.data.id}
          item={data.data}
          options={data.options}
          onSaved={() => {
            void reloadMe();
            router.push("/auth/menu/");
          }}
        />
      </CardContent>
    </Card>
  );
}

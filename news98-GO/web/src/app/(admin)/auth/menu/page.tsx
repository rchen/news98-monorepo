"use client";

import { useState } from "react";
import { toast } from "sonner";
import { PageHeader } from "@/components/page-header";
import { ErrorState, LoadingState } from "@/components/states";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { useApi } from "@/hooks/use-api";
import { useDelete } from "@/hooks/use-delete";
import { api, errorMessage } from "@/lib/api";
import { useAuth } from "@/lib/auth";
import { MenuForm } from "./menu-form";
import { MenuTree } from "./menu-tree";
import { toOrder } from "./tree";
import type { MenuNode, MenuOptions } from "./types";

export default function MenuPage() {
  const { data, error, errorStatus, reload } = useApi<MenuOptions>("/auth/menu");
  const { reload: reloadMe } = useAuth();
  // 拖曳後尚未儲存的樹。base 是它根據的伺服器資料：重新載入拿到新資料後，草稿自動失效，
  // 儲存排序後畫面直接換成新資料，不會先閃回舊的順序。
  const [draft, setDraft] = useState<{ base: MenuOptions; tree: MenuNode[] } | null>(null);
  const [saving, setSaving] = useState(false);
  const dirty = draft !== null && draft.base === data;

  // 選單變更後重新載入樹，並更新側邊選單。
  const refresh = () => {
    reload();
    void reloadMe();
  };
  const remove = useDelete("/auth/menu", refresh);

  const saveOrder = async () => {
    if (!dirty) return;
    setSaving(true);
    try {
      await api("/auth/menu", { method: "PUT", body: JSON.stringify({ order: toOrder(draft.tree) }) });
      toast.success("已儲存排序");
      refresh();
    } catch (e) {
      toast.error(errorMessage(e));
    } finally {
      setSaving(false);
    }
  };

  return (
    <>
      <PageHeader title="選單" description="側邊選單的項目、順序與可見的角色" />
      {error ? (
        <ErrorState message={error} status={errorStatus} onRetry={reload} />
      ) : !data ? (
        <LoadingState />
      ) : (
        <div className="grid items-start gap-6 lg:grid-cols-[3fr_2fr]">
          <Card>
            <CardHeader>
              <CardTitle>選單項目</CardTitle>
              <CardDescription>拖曳調整順序：放在項目上緣或下緣為前後，放在中間為移到底下。</CardDescription>
            </CardHeader>
            <CardContent className="space-y-4">
              <MenuTree
                tree={dirty ? draft.tree : data.tree}
                roles={data.roles}
                onChange={(tree) => setDraft({ base: data, tree })}
                onDelete={(n) =>
                  remove([n.id], n.title, n.children.length > 0 ? "底下的項目也會一起刪除，無法復原。" : undefined)
                }
              />
              {dirty && (
                <div className="flex items-center gap-2 border-t pt-4">
                  <span className="text-muted-foreground mr-auto text-sm">排序已變更，尚未儲存</span>
                  <Button variant="outline" onClick={() => setDraft(null)} disabled={saving}>
                    復原
                  </Button>
                  <Button onClick={saveOrder} disabled={saving}>
                    {saving ? "儲存中…" : "儲存排序"}
                  </Button>
                </div>
              )}
            </CardContent>
          </Card>
          <Card>
            <CardHeader>
              <CardTitle>新增</CardTitle>
            </CardHeader>
            <CardContent>
              <MenuForm options={data} onSaved={refresh} />
            </CardContent>
          </Card>
        </div>
      )}
    </>
  );
}

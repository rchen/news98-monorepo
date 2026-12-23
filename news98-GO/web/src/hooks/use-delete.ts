"use client";

import { useCallback } from "react";
import { toast } from "sonner";
import { useConfirm } from "@/components/confirm-dialog";
import { api, errorMessage } from "@/lib/api";

/**
 * 刪除資料：確認 → DELETE {basePath}/{ids 以逗號分隔}（laravel-admin 的批次刪除格式）→ toast。
 * 成功時呼叫 onDone 並回傳 true。
 *
 *   const remove = useDelete("/auth/users", list.reload);
 *   await remove([row.id], row.username);
 */
export function useDelete(basePath: string, onDone?: () => void) {
  const confirm = useConfirm();
  return useCallback(
    async (ids: (string | number)[], label?: string): Promise<boolean> => {
      if (ids.length === 0) return false;
      const title =
        ids.length > 1 ? `確定刪除選取的 ${ids.length} 筆資料？` : `確定刪除${label ? `「${label}」` : "這筆資料"}？`;
      const ok = await confirm({ title, description: "刪除後無法復原。", confirmLabel: "刪除", destructive: true });
      if (!ok) return false;
      try {
        await api(`${basePath}/${ids.join(",")}`, { method: "DELETE" });
        toast.success("已刪除");
        onDone?.();
        return true;
      } catch (e) {
        toast.error(errorMessage(e));
        return false;
      }
    },
    [basePath, confirm, onDone],
  );
}

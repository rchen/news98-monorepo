import Link from "next/link";
import { Loader2Icon, InboxIcon, ShieldXIcon, TriangleAlertIcon } from "lucide-react";
import { Button } from "@/components/ui/button";
import { cn } from "@/lib/utils";

/** 載入中。 */
export function LoadingState({ label = "載入中…", className }: { label?: string; className?: string }) {
  return (
    <div className={cn("text-muted-foreground flex items-center justify-center gap-2 py-12 text-sm", className)}>
      <Loader2Icon className="size-4 animate-spin" />
      {label}
    </div>
  );
}

/** 錯誤，可重試。status 是 403 時改顯示 ForbiddenState。 */
export function ErrorState({
  message,
  status,
  onRetry,
  className,
}: {
  message: string;
  /** API 回應的 HTTP 狀態碼（ApiError.status）。 */
  status?: number;
  onRetry?: () => void;
  className?: string;
}) {
  if (status === 403) return <ForbiddenState className={className} />;
  return (
    <div className={cn("flex flex-col items-center justify-center gap-3 py-12 text-sm", className)}>
      <div className="text-destructive flex items-center gap-2">
        <TriangleAlertIcon className="size-4" />
        {message}
      </div>
      {onRetry && (
        <Button variant="outline" size="sm" onClick={onRetry}>
          重試
        </Button>
      )}
    </div>
  );
}

/** 沒有權限（API 回 403）。角色的權限由管理員在「權限」與「角色」頁設定。 */
export function ForbiddenState({ className }: { className?: string }) {
  return (
    <div className={cn("flex flex-col items-center justify-center gap-3 py-16 text-center text-sm", className)}>
      <ShieldXIcon className="text-muted-foreground size-10" />
      <div className="text-base font-medium">沒有權限</div>
      <p className="text-muted-foreground">你的角色沒有使用這個功能的權限，需要的話請聯絡管理員。</p>
      <Button variant="outline" size="sm" nativeButton={false} render={<Link href="/" />}>
        回首頁
      </Button>
    </div>
  );
}

/** 沒有資料。 */
export function EmptyState({ label = "沒有資料", className }: { label?: string; className?: string }) {
  return (
    <div className={cn("text-muted-foreground flex flex-col items-center justify-center gap-2 py-12 text-sm", className)}>
      <InboxIcon className="size-6" />
      {label}
    </div>
  );
}

import { Loader2Icon, InboxIcon, TriangleAlertIcon } from "lucide-react";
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

/** 錯誤，可重試。 */
export function ErrorState({
  message,
  onRetry,
  className,
}: {
  message: string;
  onRetry?: () => void;
  className?: string;
}) {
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

/** 沒有資料。 */
export function EmptyState({ label = "沒有資料", className }: { label?: string; className?: string }) {
  return (
    <div className={cn("text-muted-foreground flex flex-col items-center justify-center gap-2 py-12 text-sm", className)}>
      <InboxIcon className="size-6" />
      {label}
    </div>
  );
}

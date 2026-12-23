import { Label } from "@/components/ui/label";
import { cn } from "@/lib/utils";

/**
 * 表單欄位：標籤、輸入元件、說明、錯誤訊息。
 * error 通常來自 API 422 的 fields（ApiError.fields[name]）。
 */
export function FormField({
  label,
  htmlFor,
  required,
  description,
  error,
  className,
  children,
}: {
  label: string;
  htmlFor?: string;
  required?: boolean;
  description?: string;
  error?: string;
  className?: string;
  children: React.ReactNode;
}) {
  return (
    <div className={cn("grid gap-2", className)} data-invalid={error ? true : undefined}>
      <Label htmlFor={htmlFor}>
        {label}
        {required && <span className="text-destructive">*</span>}
      </Label>
      {children}
      {description && !error && <p className="text-muted-foreground text-xs">{description}</p>}
      {error && (
        <p className="text-destructive text-xs" role="alert">
          {error}
        </p>
      )}
    </div>
  );
}

/** 表單底部的按鈕列。 */
export function FormActions({ children }: { children: React.ReactNode }) {
  return <div className="flex items-center gap-2 pt-2">{children}</div>;
}

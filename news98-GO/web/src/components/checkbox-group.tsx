"use client";

import { Checkbox } from "@/components/ui/checkbox";
import { Label } from "@/components/ui/label";
import { cn } from "@/lib/utils";

export type CheckboxOption = { id: number; name: string; slug?: string };

/**
 * 多選（角色、權限等）：勾選框清單。value 是選取的 id。
 * 對應 laravel-admin 表單的 multipleSelect。
 */
export function CheckboxGroup({
  id,
  options,
  value,
  onChange,
  invalid,
  className,
}: {
  id?: string;
  options: CheckboxOption[];
  value: number[];
  onChange: (value: number[]) => void;
  invalid?: boolean;
  className?: string;
}) {
  if (options.length === 0) {
    return <p className="text-muted-foreground text-sm">沒有選項</p>;
  }
  return (
    <div
      id={id}
      role="group"
      className={cn(
        "grid grid-cols-[repeat(auto-fill,minmax(13rem,1fr))] gap-x-4 gap-y-2 rounded-lg border p-3",
        invalid && "border-destructive",
        className,
      )}
    >
      {options.map((o) => (
        <Label key={o.id} className="font-normal">
          <Checkbox
            checked={value.includes(o.id)}
            onCheckedChange={(v) => onChange(v === true ? [...value, o.id] : value.filter((x) => x !== o.id))}
          />
          <span>{o.name}</span>
          {o.slug && o.slug !== o.name && <span className="text-muted-foreground text-xs">{o.slug}</span>}
        </Label>
      ))}
    </div>
  );
}

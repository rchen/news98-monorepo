"use client";

import { useEffect, useId, useMemo, useRef, useState } from "react";
import { ImageIcon, RotateCcwIcon, Trash2Icon, UploadIcon } from "lucide-react";
import { Button } from "@/components/ui/button";
import { cn } from "@/lib/utils";

/** 圖片欄位的值：新選的檔案，或要移除目前的圖片。 */
export type ImageValue = { file: File | null; remove: boolean };
export const emptyImage: ImageValue = { file: null, remove: false };

const ACCEPT = ["image/jpeg", "image/png", "image/gif", "image/webp"];
const MAX_SIZE = 5 * 1024 * 1024;

/**
 * 圖片上傳（規格 §10）：顯示目前的圖片或新選的預覽，可更換、取消更換；removable 時可移除。
 * 實際上傳在表單送出時以 multipart/form-data 一起送（見 appendImage）。
 */
export function ImageUpload({
  id,
  current,
  value,
  onChange,
  removable = false,
  invalid,
  className,
}: {
  id?: string;
  /** 目前圖片的網址（API 的 image_url）；沒有圖片時為空字串。 */
  current: string;
  value: ImageValue;
  onChange: (value: ImageValue) => void;
  removable?: boolean;
  invalid?: boolean;
  className?: string;
}) {
  const inputId = useId();
  const input = useRef<HTMLInputElement>(null);
  const [problem, setProblem] = useState("");
  const preview = useMemo(() => (value.file ? URL.createObjectURL(value.file) : ""), [value.file]);
  useEffect(() => () => void (preview && URL.revokeObjectURL(preview)), [preview]);

  const shown = preview || (value.remove ? "" : current);
  const pick = (file: File | undefined) => {
    if (!file) return;
    if (!ACCEPT.includes(file.type)) return setProblem("只接受 JPG、PNG、GIF、WebP 圖片");
    if (file.size > MAX_SIZE) return setProblem("圖片不能超過 5 MB");
    setProblem("");
    onChange({ file, remove: false });
  };

  return (
    <div id={id} className={cn("flex flex-wrap items-start gap-4", className)}>
      <div
        className={cn(
          "bg-muted/40 flex size-32 shrink-0 items-center justify-center overflow-hidden rounded-lg border",
          invalid && "border-destructive",
        )}
      >
        {shown ? (
          // 預覽來自本機或 /storage/images，不經過 next/image（靜態匯出不支援最佳化）。
          // eslint-disable-next-line @next/next/no-img-element
          <img src={shown} alt="" className="size-full object-contain" />
        ) : (
          <ImageIcon className="text-muted-foreground size-8" aria-hidden />
        )}
      </div>
      <div className="flex flex-col items-start gap-2">
        <input
          ref={input}
          id={inputId}
          type="file"
          accept={ACCEPT.join(",")}
          className="sr-only"
          onChange={(e) => {
            pick(e.target.files?.[0]);
            e.target.value = ""; // 同一個檔案可以再選一次
          }}
        />
        <Button type="button" variant="outline" size="sm" onClick={() => input.current?.click()}>
          <UploadIcon />
          {shown ? "更換圖片" : "選擇圖片"}
        </Button>
        {value.file && (
          <Button type="button" variant="ghost" size="sm" onClick={() => onChange(emptyImage)}>
            <RotateCcwIcon />
            取消更換
          </Button>
        )}
        {removable && current && !value.file && !value.remove && (
          <Button type="button" variant="ghost" size="sm" onClick={() => onChange({ file: null, remove: true })}>
            <Trash2Icon />
            移除圖片
          </Button>
        )}
        {value.remove && (
          <Button type="button" variant="ghost" size="sm" onClick={() => onChange(emptyImage)}>
            <RotateCcwIcon />
            復原圖片
          </Button>
        )}
        <p className="text-muted-foreground text-xs">
          {value.file ? `${value.file.name}（${Math.ceil(value.file.size / 1024)} KB）` : "JPG、PNG、GIF、WebP，最大 5 MB"}
        </p>
        {problem && (
          <p className="text-destructive text-xs" role="alert">
            {problem}
          </p>
        )}
      </div>
    </div>
  );
}

/** 把圖片欄位加進 FormData：有新檔案時送 {name}，要移除時送 {name}_remove=1。 */
export function appendImage(form: FormData, name: string, value: ImageValue) {
  if (value.file) form.append(name, value.file);
  else if (value.remove) form.append(`${name}_remove`, "1");
}

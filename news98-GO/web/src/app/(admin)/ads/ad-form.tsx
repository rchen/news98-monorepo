"use client";

import { useState } from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { toast } from "sonner";
import { FormActions, FormField } from "@/components/form-field";
import { appendImage, emptyImage, ImageUpload, type ImageValue } from "@/components/image-upload";
import { Button } from "@/components/ui/button";
import { Card, CardContent } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { useFieldErrors } from "@/hooks/use-field-errors";
import { api, ApiError, errorMessage } from "@/lib/api";
import { adTypeLabel, type Ad, type AdType } from "./types";

/** 日期與整點，對應 API 的 "YYYY-MM-DD HH"。 */
type DateHour = { date: string; hour: string };

const HOURS = Array.from({ length: 24 }, (_, i) => {
  const v = String(i).padStart(2, "0");
  return { value: v, label: `${v} 時` };
});

/** "YYYY-MM-DD HH:MM:SS" → DateHour；空字串為空白。 */
function splitDateHour(s: string | undefined): DateHour {
  return s ? { date: s.slice(0, 10), hour: s.slice(11, 13) } : { date: "", hour: "00" };
}

function DateHourInput({
  id,
  label,
  value,
  onChange,
  invalid,
}: {
  id: string;
  label: string;
  value: DateHour;
  onChange: (v: DateHour) => void;
  invalid?: boolean;
}) {
  return (
    <div className="flex gap-2">
      <Input
        id={id}
        type="date"
        className="w-44"
        value={value.date}
        onChange={(e) => onChange({ ...value, date: e.target.value })}
        aria-invalid={invalid}
      />
      <Select items={HOURS} value={value.hour} onValueChange={(v) => onChange({ ...value, hour: v ?? "00" })}>
        <SelectTrigger className="w-24" aria-label={`${label}（時）`} aria-invalid={invalid}>
          <SelectValue />
        </SelectTrigger>
        <SelectContent>
          {HOURS.map((h) => (
            <SelectItem key={h.value} value={h.value}>
              {h.label}
            </SelectItem>
          ))}
        </SelectContent>
      </Select>
    </div>
  );
}

/**
 * 新增與編輯廣告（規格 §7.2.3）。ad 為 undefined 時是新增，type 是新增的類型（編輯時以 ad.type 為準，不能修改）。
 * 節目廣告沒有起訖時間（伺服器固定存 1970-01-01）。
 */
export function AdForm({ ad, type }: { ad?: Ad; type: AdType }) {
  const router = useRouter();
  const kind = ad?.type ?? type;
  const timed = kind !== "program";
  const [title, setTitle] = useState(ad?.title ?? "");
  const [url, setUrl] = useState(ad?.link ?? "");
  const [start, setStart] = useState<DateHour>(splitDateHour(ad?.start_datetime));
  const [end, setEnd] = useState<DateHour>(splitDateHour(ad?.end_datetime));
  const [image, setImage] = useState<ImageValue>(emptyImage);
  const { errors, setErrors, clear } = useFieldErrors();
  const [saving, setSaving] = useState(false);
  const back = `/ads/?type=${kind}`;

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    setSaving(true);
    setErrors({});
    const form = new FormData();
    form.append("type", kind);
    form.append("title", title);
    form.append("link", url);
    if (timed) {
      form.append("start_datetime", start.date ? `${start.date} ${start.hour}` : "");
      form.append("end_datetime", end.date ? `${end.date} ${end.hour}` : "");
    }
    appendImage(form, "image", image);
    try {
      await api(ad ? `/ads/${ad.id}` : "/ads", { method: ad ? "PUT" : "POST", body: form });
      toast.success(ad ? "已儲存" : "已新增");
      router.push(back);
    } catch (err) {
      if (err instanceof ApiError && err.status === 422) setErrors(err.fields);
      toast.error(errorMessage(err));
      setSaving(false);
    }
  };

  return (
    <form onSubmit={submit} className="max-w-2xl space-y-6" noValidate>
      <Card>
        <CardContent className="space-y-4">
          <FormField label="類型">
            <p className="text-sm">{adTypeLabel(kind)}</p>
          </FormField>
          <FormField label="名稱" htmlFor="title" required error={errors.title} description="只在後台顯示，用來辨識廣告">
            <Input
              id="title"
              value={title}
              maxLength={255}
              onChange={(e) => {
                setTitle(e.target.value);
                clear("title");
              }}
              aria-invalid={!!errors.title}
            />
          </FormField>
          <FormField label="圖片" required error={errors.image}>
            <ImageUpload
              current={ad?.image_url ?? ""}
              value={image}
              onChange={(v) => {
                setImage(v);
                clear("image");
              }}
              invalid={!!errors.image}
            />
          </FormField>
          <FormField label="連結" htmlFor="link" error={errors.link} description="點擊廣告時開啟的網址，可留空">
            <Input
              id="link"
              value={url}
              maxLength={255}
              placeholder="https://"
              onChange={(e) => {
                setUrl(e.target.value);
                clear("link");
              }}
              aria-invalid={!!errors.link}
            />
          </FormField>
          {timed && (
            <>
              <FormField label="開始時間" htmlFor="start" required error={errors.start_datetime} description="台灣時間">
                <DateHourInput
                  id="start"
                  label="開始時間"
                  value={start}
                  onChange={(v) => {
                    setStart(v);
                    clear("start_datetime");
                  }}
                  invalid={!!errors.start_datetime}
                />
              </FormField>
              <FormField label="結束時間" htmlFor="end" required error={errors.end_datetime} description="台灣時間，到這個整點為止">
                <DateHourInput
                  id="end"
                  label="結束時間"
                  value={end}
                  onChange={(v) => {
                    setEnd(v);
                    clear("end_datetime");
                  }}
                  invalid={!!errors.end_datetime}
                />
              </FormField>
            </>
          )}
        </CardContent>
      </Card>
      <FormActions>
        <Button type="submit" disabled={saving}>
          {saving ? "儲存中…" : "儲存"}
        </Button>
        <Button variant="outline" nativeButton={false} render={<Link href={back} />}>
          取消
        </Button>
      </FormActions>
    </form>
  );
}

"use client";

import { useState } from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { toast } from "sonner";
import { Trash2Icon } from "lucide-react";
import { FormActions, FormField } from "@/components/form-field";
import { appendImage, emptyImage, ImageUpload, type ImageValue } from "@/components/image-upload";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { Textarea } from "@/components/ui/textarea";
import { useDelete } from "@/hooks/use-delete";
import { useFieldErrors } from "@/hooks/use-field-errors";
import { api, ApiError, errorMessage } from "@/lib/api";
import { weekHref, type AdOption, type Program } from "./types";

type Defaults = { start_date: string; start_time: string; end_time: string };

const NO_AD = "none";

const LINKS = [
  { key: "live_link", label: "直播網址" },
  { key: "spotify_link", label: "Spotify" },
  { key: "podcast_link", label: "Podcast 網址" },
  { key: "kkbox_link", label: "KKBOX 網址" },
] as const;
type LinkKey = (typeof LINKS)[number]["key"];

/** 時長說明：跨午夜時結束時間算在隔天（規格 §7.3.3）。 */
function durationNote(start: string, end: string): string | undefined {
  const toMin = (s: string) => {
    const m = /^(\d{2}):(\d{2})$/.exec(s);
    return m ? Number(m[1]) * 60 + Number(m[2]) : null;
  };
  const a = toMin(start);
  const b = toMin(end);
  if (a === null || b === null || a === b) return undefined;
  const minutes = b > a ? b - a : b + 1440 - a;
  const text = `${Math.floor(minutes / 60) ? `${Math.floor(minutes / 60)} 小時` : ""}${minutes % 60 ? ` ${minutes % 60} 分` : ""}`.trim();
  return b < a ? `共 ${text}，結束於隔天` : `共 ${text}`;
}

/** 新增與編輯節目（規格 §7.3.2）。program 為 undefined 時是新增。 */
export function ProgramForm({ program, defaults, ads }: { program?: Program; defaults?: Defaults; ads: AdOption[] }) {
  const router = useRouter();
  const [title, setTitle] = useState(program?.title ?? "");
  const [emcee, setEmcee] = useState(program?.emcee ?? "");
  const [date, setDate] = useState(program?.start_date ?? defaults?.start_date ?? "");
  const [startTime, setStartTime] = useState(program?.start_time ?? defaults?.start_time ?? "00:00");
  const [endTime, setEndTime] = useState(program?.end_time ?? defaults?.end_time ?? "01:00");
  const [links, setLinks] = useState<Record<LinkKey, string>>({
    live_link: program?.live_link ?? "",
    spotify_link: program?.spotify_link ?? "",
    podcast_link: program?.podcast_link ?? "",
    kkbox_link: program?.kkbox_link ?? "",
  });
  const [rundown, setRundown] = useState(program?.rundown ?? "");
  const [adID, setAdID] = useState(program?.ad_id ? String(program.ad_id) : NO_AD);
  const [image, setImage] = useState<ImageValue>(emptyImage);
  const { errors, setErrors, clear } = useFieldErrors();
  const [saving, setSaving] = useState(false);
  const back = weekHref(program?.start_date ?? date);
  const remove = useDelete("/programs", () => router.push(back));

  const adItems = [
    { value: NO_AD, label: "不使用廣告" },
    ...ads.map((a) => ({ value: String(a.id), label: a.deleted ? `${a.title}（已刪除）` : a.title })),
  ];

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    setSaving(true);
    setErrors({});
    const form = new FormData();
    form.append("title", title);
    form.append("emcee", emcee);
    form.append("start_date", date);
    form.append("start_time", startTime);
    form.append("end_time", endTime);
    for (const l of LINKS) form.append(l.key, links[l.key]);
    form.append("rundown", rundown);
    form.append("ad_id", adID === NO_AD ? "" : adID);
    appendImage(form, "image", image);
    try {
      const r = await api<{ data: Program }>(program ? `/programs/${program.id}` : "/programs", {
        method: program ? "PUT" : "POST",
        body: form,
      });
      toast.success(program ? "已儲存" : "已新增");
      router.push(weekHref(r.data.start_date));
    } catch (err) {
      if (err instanceof ApiError && err.status === 422) setErrors(err.fields);
      toast.error(errorMessage(err));
      setSaving(false);
    }
  };

  const text = (id: "title" | "emcee", label: string, value: string, set: (v: string) => void, required = false) => (
    <FormField label={label} htmlFor={id} required={required} error={errors[id]}>
      <Input
        id={id}
        value={value}
        maxLength={255}
        onChange={(e) => {
          set(e.target.value);
          clear(id);
        }}
        aria-invalid={!!errors[id]}
      />
    </FormField>
  );

  return (
    <form onSubmit={submit} className="max-w-2xl space-y-6" noValidate>
      <Card>
        <CardHeader>
          <CardTitle>節目</CardTitle>
        </CardHeader>
        <CardContent className="space-y-4">
          {text("title", "名稱", title, setTitle, true)}
          {text("emcee", "主持人", emcee, setEmcee)}
          <FormField label="日期" htmlFor="start_date" required error={errors.start_date} description="台灣時間">
            <Input
              id="start_date"
              type="date"
              className="w-44"
              value={date}
              onChange={(e) => {
                setDate(e.target.value);
                clear("start_date");
              }}
              aria-invalid={!!errors.start_date}
            />
          </FormField>
          <div className="grid gap-4 sm:grid-cols-2">
            <FormField label="開始時間" htmlFor="start_time" required error={errors.start_time}>
              <Input
                id="start_time"
                type="time"
                className="w-32"
                value={startTime}
                onChange={(e) => {
                  setStartTime(e.target.value);
                  clear("start_time");
                  clear("end_time");
                }}
                aria-invalid={!!errors.start_time}
              />
            </FormField>
            <FormField
              label="結束時間"
              htmlFor="end_time"
              required
              error={errors.end_time}
              description={durationNote(startTime, endTime)}
            >
              <Input
                id="end_time"
                type="time"
                className="w-32"
                value={endTime}
                onChange={(e) => {
                  setEndTime(e.target.value);
                  clear("end_time");
                }}
                aria-invalid={!!errors.end_time}
              />
            </FormField>
          </div>
          <FormField label="圖片" error={errors.image} description="沒有圖片時 App 顯示預設圖">
            <ImageUpload
              current={program?.image_url ?? ""}
              value={image}
              onChange={(v) => {
                setImage(v);
                clear("image");
              }}
              removable
              invalid={!!errors.image}
            />
          </FormField>
          <FormField label="Rundown" htmlFor="rundown" error={errors.rundown}>
            <Textarea id="rundown" rows={6} value={rundown} onChange={(e) => setRundown(e.target.value)} />
          </FormField>
          <FormField label="廣告設定" htmlFor="ad_id" error={errors.ad_id} description="節目廣告（在「廣告 › 節目廣告」管理）">
            <Select
              items={adItems}
              value={adID}
              onValueChange={(v) => {
                setAdID(v ?? NO_AD);
                clear("ad_id");
              }}
            >
              <SelectTrigger id="ad_id" className="w-64" aria-invalid={!!errors.ad_id}>
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                {adItems.map((a) => (
                  <SelectItem key={a.value} value={a.value}>
                    {a.label}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
          </FormField>
        </CardContent>
      </Card>

      <Card>
        <CardHeader>
          <CardTitle>收聽連結</CardTitle>
        </CardHeader>
        <CardContent className="space-y-4">
          {LINKS.map((l) => (
            <FormField key={l.key} label={l.label} htmlFor={l.key} error={errors[l.key]}>
              <Input
                id={l.key}
                value={links[l.key]}
                maxLength={255}
                placeholder="https://"
                onChange={(e) => {
                  setLinks({ ...links, [l.key]: e.target.value });
                  clear(l.key);
                }}
                aria-invalid={!!errors[l.key]}
              />
            </FormField>
          ))}
        </CardContent>
      </Card>

      <FormActions>
        <Button type="submit" disabled={saving}>
          {saving ? "儲存中…" : "儲存"}
        </Button>
        <Button variant="outline" nativeButton={false} render={<Link href={back} />}>
          取消
        </Button>
        {program && (
          <Button
            type="button"
            variant="ghost"
            className="text-destructive ml-auto"
            onClick={() => remove([program.id], program.title, "App 下次同步後不再顯示這個節目。")}
          >
            <Trash2Icon />
            刪除
          </Button>
        )}
      </FormActions>
    </form>
  );
}

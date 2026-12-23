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
import { Textarea } from "@/components/ui/textarea";
import { useFieldErrors } from "@/hooks/use-field-errors";
import { api, ApiError, errorMessage } from "@/lib/api";
import type { SiteLink } from "./types";

/** 新增與編輯連結（規格 §7.6.2）。link 為 undefined 時是新增，defaultOrder 是預設排序。 */
export function LinkForm({ link, defaultOrder }: { link?: SiteLink; defaultOrder?: number }) {
  const router = useRouter();
  const [title, setTitle] = useState(link?.title ?? "");
  const [url, setUrl] = useState(link?.link ?? "");
  const [order, setOrder] = useState(String(link?.order ?? defaultOrder ?? 0));
  const [image, setImage] = useState<ImageValue>(emptyImage);
  const { errors, setErrors, clear } = useFieldErrors();
  const [saving, setSaving] = useState(false);

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    setSaving(true);
    setErrors({});
    const form = new FormData();
    form.append("title", title);
    form.append("link", url);
    form.append("order", order);
    appendImage(form, "image", image);
    try {
      await api(link ? `/link/${link.id}` : "/link", { method: link ? "PUT" : "POST", body: form });
      toast.success(link ? "已儲存" : "已新增");
      router.push("/link/");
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
          <FormField label="圖片" required error={errors.image}>
            <ImageUpload
              current={link?.image_url ?? ""}
              value={image}
              onChange={(v) => {
                setImage(v);
                clear("image");
              }}
              invalid={!!errors.image}
            />
          </FormField>
          <FormField label="名稱" htmlFor="title" required error={errors.title} description="可以換行，App 會照樣顯示">
            <Textarea
              id="title"
              rows={2}
              value={title}
              maxLength={255}
              onChange={(e) => {
                setTitle(e.target.value);
                clear("title");
              }}
              aria-invalid={!!errors.title}
            />
          </FormField>
          <FormField label="連結" htmlFor="link" error={errors.link}>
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
          <FormField label="排序" htmlFor="order" required error={errors.order} description="數字小的排在前面">
            <Input
              id="order"
              type="number"
              inputMode="numeric"
              className="w-32"
              value={order}
              onChange={(e) => {
                setOrder(e.target.value);
                clear("order");
              }}
              aria-invalid={!!errors.order}
            />
          </FormField>
        </CardContent>
      </Card>
      <FormActions>
        <Button type="submit" disabled={saving}>
          {saving ? "儲存中…" : "儲存"}
        </Button>
        <Button variant="outline" nativeButton={false} render={<Link href="/link/" />}>
          取消
        </Button>
      </FormActions>
    </form>
  );
}

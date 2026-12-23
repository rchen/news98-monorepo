"use client";

import { useState } from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { toast } from "sonner";
import { FormActions, FormField } from "@/components/form-field";
import { Button } from "@/components/ui/button";
import { Card, CardContent } from "@/components/ui/card";
import { Checkbox } from "@/components/ui/checkbox";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Textarea } from "@/components/ui/textarea";
import { useFieldErrors } from "@/hooks/use-field-errors";
import { api, ApiError, errorMessage } from "@/lib/api";
import { HTTP_METHODS, type Permission } from "./types";

/** 新增與編輯權限共用的表單（規格 §7.8）。permission 為 undefined 時是新增。 */
export function PermissionForm({ permission }: { permission?: Permission }) {
  const router = useRouter();
  const [slug, setSlug] = useState(permission?.slug ?? "");
  const [name, setName] = useState(permission?.name ?? "");
  const [methods, setMethods] = useState<string[]>(permission?.http_method ?? []);
  const [paths, setPaths] = useState((permission?.http_path ?? []).join("\n"));
  const { errors, setErrors, clear } = useFieldErrors();
  const [saving, setSaving] = useState(false);

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    setSaving(true);
    setErrors({});
    try {
      await api(permission ? `/auth/permissions/${permission.id}` : "/auth/permissions", {
        method: permission ? "PUT" : "POST",
        body: JSON.stringify({ slug, name, http_method: methods, http_path: paths.split("\n") }),
      });
      toast.success(permission ? "已儲存" : "已新增");
      router.push("/auth/permissions/");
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
          <FormField label="Slug" htmlFor="slug" required error={errors.slug} description="英文代號，例如 ads">
            <Input
              id="slug"
              value={slug}
              maxLength={50}
              onChange={(e) => {
                setSlug(e.target.value);
                clear("slug");
              }}
              aria-invalid={!!errors.slug}
            />
          </FormField>
          <FormField label="名稱" htmlFor="name" required error={errors.name}>
            <Input
              id="name"
              value={name}
              maxLength={50}
              onChange={(e) => {
                setName(e.target.value);
                clear("name");
              }}
              aria-invalid={!!errors.name}
            />
          </FormField>
          <FormField label="HTTP 方法" error={errors.http_method} description="都不勾選代表所有方法">
            <div className="flex flex-wrap gap-x-4 gap-y-2 rounded-lg border p-3">
              {HTTP_METHODS.map((m) => (
                <Label key={m} className="font-normal">
                  <Checkbox
                    checked={methods.includes(m)}
                    onCheckedChange={(v) => {
                      setMethods(v === true ? [...methods, m] : methods.filter((x) => x !== m));
                      clear("http_method");
                    }}
                  />
                  {m}
                </Label>
              ))}
            </div>
          </FormField>
          <FormField
            label="HTTP 路徑"
            htmlFor="http_path"
            required
            error={errors.http_path}
            description="每行一個後台路徑（不含 /admin），* 代表任意字元，例如 /ads*；全部路徑請填 *。也可以寫成 GET,PUT:/setting 只允許該行指定的方法。"
          >
            <Textarea
              id="http_path"
              rows={6}
              className="font-mono text-sm"
              value={paths}
              onChange={(e) => {
                setPaths(e.target.value);
                clear("http_path");
              }}
              aria-invalid={!!errors.http_path}
            />
          </FormField>
        </CardContent>
      </Card>
      <FormActions>
        <Button type="submit" disabled={saving}>
          {saving ? "儲存中…" : "儲存"}
        </Button>
        <Button variant="outline" nativeButton={false} render={<Link href="/auth/permissions/" />}>
          取消
        </Button>
      </FormActions>
    </form>
  );
}

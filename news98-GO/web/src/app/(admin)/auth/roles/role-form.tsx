"use client";

import { useState } from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { toast } from "sonner";
import { CheckboxGroup } from "@/components/checkbox-group";
import { FormActions, FormField } from "@/components/form-field";
import { Button } from "@/components/ui/button";
import { Card, CardContent } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { useFieldErrors } from "@/hooks/use-field-errors";
import { api, ApiError, errorMessage } from "@/lib/api";
import { useAuth } from "@/lib/auth";
import { ADMINISTRATOR, type RoleDetail, type RoleOptions } from "./types";

/** 新增與編輯角色共用的表單（規格 §7.8）。role 為 undefined 時是新增。 */
export function RoleForm({ role, options }: { role?: RoleDetail; options: RoleOptions }) {
  const router = useRouter();
  const { reload: reloadMe } = useAuth();
  const [slug, setSlug] = useState(role?.slug ?? "");
  const [name, setName] = useState(role?.name ?? "");
  const [permissions, setPermissions] = useState<number[]>(role?.permissions ?? []);
  const { errors, setErrors, clear } = useFieldErrors();
  const [saving, setSaving] = useState(false);
  const isAdministrator = role?.slug === ADMINISTRATOR;

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    setSaving(true);
    setErrors({});
    try {
      await api(role ? `/auth/roles/${role.id}` : "/auth/roles", {
        method: role ? "PUT" : "POST",
        body: JSON.stringify({ slug, name, permissions }),
      });
      toast.success(role ? "已儲存" : "已新增");
      // 角色名稱會顯示在頂部列的使用者選單。
      if (role) await reloadMe();
      router.push("/auth/roles/");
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
          <FormField
            label="Slug"
            htmlFor="slug"
            required
            error={errors.slug}
            description={isAdministrator ? "Administrator 角色的 slug 不能修改" : "英文代號，例如 editor"}
          >
            <Input
              id="slug"
              value={slug}
              maxLength={50}
              disabled={isAdministrator}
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
          <FormField
            label="權限"
            error={errors.permissions}
            description={isAdministrator ? "Administrator 角色不論勾選哪些權限，都擁有全部權限" : undefined}
          >
            <CheckboxGroup
              options={options.permissions}
              value={permissions}
              onChange={(v) => {
                setPermissions(v);
                clear("permissions");
              }}
              invalid={!!errors.permissions}
            />
          </FormField>
        </CardContent>
      </Card>
      <FormActions>
        <Button type="submit" disabled={saving}>
          {saving ? "儲存中…" : "儲存"}
        </Button>
        <Button variant="outline" nativeButton={false} render={<Link href="/auth/roles/" />}>
          取消
        </Button>
      </FormActions>
    </form>
  );
}

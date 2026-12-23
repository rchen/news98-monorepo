"use client";

import { useState } from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { toast } from "sonner";
import { CheckboxGroup } from "@/components/checkbox-group";
import { FormActions, FormField } from "@/components/form-field";
import { Button } from "@/components/ui/button";
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { api, ApiError, errorMessage } from "@/lib/api";
import { useAuth } from "@/lib/auth";
import { useFieldErrors } from "@/hooks/use-field-errors";
import type { AdminUserDetail, UserOptions } from "./types";

/** 新增與編輯管理員共用的表單（規格 §7.8）。user 為 undefined 時是新增。 */
export function UserForm({
  user,
  options,
}: {
  user?: AdminUserDetail;
  options: UserOptions;
}) {
  const router = useRouter();
  const { me, reload: reloadMe } = useAuth();
  const [username, setUsername] = useState(user?.username ?? "");
  const [name, setName] = useState(user?.name ?? "");
  const [password, setPassword] = useState("");
  const [confirmation, setConfirmation] = useState("");
  const [roles, setRoles] = useState<number[]>(user?.roles ?? []);
  const [permissions, setPermissions] = useState<number[]>(
    user?.permissions ?? [],
  );
  const { errors, setErrors, clear } = useFieldErrors();
  const [saving, setSaving] = useState(false);

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    setSaving(true);
    setErrors({});
    try {
      await api(user ? `/auth/users/${user.id}` : "/auth/users", {
        method: user ? "PUT" : "POST",
        body: JSON.stringify({
          username,
          name,
          password,
          password_confirmation: confirmation,
          roles,
          permissions,
        }),
      });
      toast.success(user ? "已儲存" : "已新增");
      // 改到自己的帳號時，頂部列的名稱與選單要跟著更新。
      if (user?.id === me.user.id) await reloadMe();
      router.push("/auth/users/");
    } catch (err) {
      if (err instanceof ApiError && err.status === 422) setErrors(err.fields);
      toast.error(errorMessage(err));
      setSaving(false);
    }
  };

  return (
    <form onSubmit={submit} className="max-w-2xl space-y-6" noValidate>
      <Card>
        <CardHeader>
          <CardTitle>帳號</CardTitle>
        </CardHeader>
        <CardContent className="space-y-4">
          <FormField
            label="帳號"
            htmlFor="username"
            required
            error={errors.username}
            description="登入用，不分大小寫"
          >
            <Input
              id="username"
              value={username}
              maxLength={190}
              autoComplete="off"
              onChange={(e) => {
                setUsername(e.target.value);
                clear("username");
              }}
              aria-invalid={!!errors.username}
            />
          </FormField>
          <FormField label="名稱" htmlFor="name" required error={errors.name}>
            <Input
              id="name"
              value={name}
              maxLength={255}
              onChange={(e) => {
                setName(e.target.value);
                clear("name");
              }}
              aria-invalid={!!errors.name}
            />
          </FormField>
          <FormField
            label="密碼"
            htmlFor="password"
            required={!user}
            error={errors.password}
            description={
              user
                ? "不改密碼時留白；改密碼後，這個帳號在其他裝置的登入會被登出"
                : "8 到 72 個字元"
            }
          >
            <Input
              id="password"
              type="password"
              autoComplete="new-password"
              value={password}
              onChange={(e) => {
                setPassword(e.target.value);
                clear("password");
              }}
              aria-invalid={!!errors.password}
            />
          </FormField>
          <FormField
            label="確認密碼"
            htmlFor="password_confirmation"
            required={!user}
            error={errors.password_confirmation}
          >
            <Input
              id="password_confirmation"
              type="password"
              autoComplete="new-password"
              value={confirmation}
              onChange={(e) => {
                setConfirmation(e.target.value);
                clear("password_confirmation");
              }}
              aria-invalid={!!errors.password_confirmation}
            />
          </FormField>
        </CardContent>
      </Card>

      <Card>
        <CardHeader>
          <CardTitle>權限</CardTitle>
          <CardDescription>
            可用的功能 = 所屬角色的權限，加上這裡個別指派的權限。
          </CardDescription>
        </CardHeader>
        <CardContent className="space-y-4">
          <FormField label="角色" error={errors.roles}>
            <CheckboxGroup
              options={options.roles}
              value={roles}
              onChange={(v) => {
                setRoles(v);
                clear("roles");
              }}
              invalid={!!errors.roles}
            />
          </FormField>
          <FormField label="個別權限" error={errors.permissions}>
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
        <Button
          variant="outline"
          nativeButton={false}
          render={<Link href="/auth/users/" />}
        >
          取消
        </Button>
      </FormActions>
    </form>
  );
}

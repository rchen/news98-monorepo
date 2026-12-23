"use client";

import { useState } from "react";
import { toast } from "sonner";
import { FormActions, FormField } from "@/components/form-field";
import { appendImage, emptyImage, ImageUpload, type ImageValue } from "@/components/image-upload";
import { PageHeader } from "@/components/page-header";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { api, ApiError, errorMessage } from "@/lib/api";
import { useAuth, type User } from "@/lib/auth";

// 個人設定（規格 §3.1）：修改名稱、頭像與密碼。帳號不能改。
export default function SettingPage() {
  const { me, reload } = useAuth();
  const [name, setName] = useState(me.user.name);
  const [currentPassword, setCurrentPassword] = useState("");
  const [password, setPassword] = useState("");
  const [confirmation, setConfirmation] = useState("");
  const [avatar, setAvatar] = useState<ImageValue>(emptyImage);
  const [errors, setErrors] = useState<Record<string, string>>({});
  const [saving, setSaving] = useState(false);

  const changingPassword = currentPassword !== "" || password !== "" || confirmation !== "";

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    setSaving(true);
    setErrors({});
    try {
      const form = new FormData();
      form.append("name", name);
      form.append("current_password", currentPassword);
      form.append("password", password);
      form.append("password_confirmation", confirmation);
      appendImage(form, "avatar", avatar);
      await api<{ user: User }>("/auth/setting", { method: "PUT", body: form });
      setAvatar(emptyImage);
      setCurrentPassword("");
      setPassword("");
      setConfirmation("");
      toast.success(changingPassword ? "已儲存，密碼已變更，其他裝置的登入已登出" : "已儲存");
      await reload();
    } catch (err) {
      if (err instanceof ApiError && err.status === 422) setErrors(err.fields);
      toast.error(errorMessage(err));
    } finally {
      setSaving(false);
    }
  };

  return (
    <>
      <PageHeader title="個人設定" />
      <form onSubmit={submit} className="max-w-xl space-y-6" noValidate>
        <Card>
          <CardHeader>
            <CardTitle>基本資料</CardTitle>
          </CardHeader>
          <CardContent className="space-y-4">
            <FormField label="帳號" htmlFor="username">
              <Input id="username" value={me.user.username} disabled />
            </FormField>
            <FormField label="名稱" htmlFor="name" required error={errors.name}>
              <Input
                id="name"
                value={name}
                maxLength={255}
                onChange={(e) => setName(e.target.value)}
                aria-invalid={!!errors.name}
              />
            </FormField>
            <FormField label="頭像" htmlFor="avatar" description="顯示在右上角" error={errors.avatar}>
              <ImageUpload
                id="avatar"
                current={me.user.avatar}
                value={avatar}
                onChange={setAvatar}
                removable
                invalid={!!errors.avatar}
              />
            </FormField>
          </CardContent>
        </Card>

        <Card>
          <CardHeader>
            <CardTitle>變更密碼</CardTitle>
            <CardDescription>不改密碼時留白。變更後，其他裝置的登入會被登出。</CardDescription>
          </CardHeader>
          <CardContent className="space-y-4">
            <FormField label="目前的密碼" htmlFor="current_password" error={errors.current_password}>
              <Input
                id="current_password"
                type="password"
                autoComplete="current-password"
                value={currentPassword}
                onChange={(e) => setCurrentPassword(e.target.value)}
                aria-invalid={!!errors.current_password}
              />
            </FormField>
            <FormField label="新密碼" htmlFor="password" description="8 到 72 個字元" error={errors.password}>
              <Input
                id="password"
                type="password"
                autoComplete="new-password"
                value={password}
                onChange={(e) => setPassword(e.target.value)}
                aria-invalid={!!errors.password}
              />
            </FormField>
            <FormField label="確認新密碼" htmlFor="password_confirmation" error={errors.password_confirmation}>
              <Input
                id="password_confirmation"
                type="password"
                autoComplete="new-password"
                value={confirmation}
                onChange={(e) => setConfirmation(e.target.value)}
                aria-invalid={!!errors.password_confirmation}
              />
            </FormField>
          </CardContent>
        </Card>

        <FormActions>
          <Button type="submit" disabled={saving}>
            {saving ? "儲存中…" : "儲存"}
          </Button>
        </FormActions>
      </form>
    </>
  );
}

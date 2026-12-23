"use client";

import { useState } from "react";
import { useRouter, useSearchParams } from "next/navigation";
import { Loader2Icon } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Checkbox } from "@/components/ui/checkbox";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { FormField } from "@/components/form-field";
import { api, ApiError, errorMessage, safeNextPath } from "@/lib/api";

export function LoginForm() {
  const router = useRouter();
  const searchParams = useSearchParams();
  const [username, setUsername] = useState("");
  const [password, setPassword] = useState("");
  const [remember, setRemember] = useState(false);
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [fields, setFields] = useState<Record<string, string>>({});

  async function onSubmit(e: React.FormEvent) {
    e.preventDefault();
    setSubmitting(true);
    setError(null);
    setFields({});
    try {
      await api("/auth/login", {
        method: "POST",
        body: JSON.stringify({ username, password, remember }),
      });
      router.replace(safeNextPath(searchParams.get("next")));
    } catch (err) {
      if (err instanceof ApiError && err.status === 422) setFields(err.fields);
      else setError(errorMessage(err));
      setSubmitting(false);
    }
  }

  return (
    <Card className="w-full max-w-sm">
      <CardHeader>
        <CardTitle className="text-xl">News98 CRM</CardTitle>
        <CardDescription>九八新聞台後台，請登入</CardDescription>
      </CardHeader>
      <CardContent>
        <form onSubmit={onSubmit} className="grid gap-4" noValidate>
          <FormField label="帳號" htmlFor="username" error={fields.username}>
            <Input
              id="username"
              autoComplete="username"
              autoFocus
              value={username}
              onChange={(e) => setUsername(e.target.value)}
              aria-invalid={!!fields.username}
            />
          </FormField>
          <FormField label="密碼" htmlFor="password" error={fields.password}>
            <Input
              id="password"
              type="password"
              autoComplete="current-password"
              value={password}
              onChange={(e) => setPassword(e.target.value)}
              aria-invalid={!!fields.password}
            />
          </FormField>
          <Label className="flex items-center gap-2 font-normal">
            <Checkbox checked={remember} onCheckedChange={(v) => setRemember(v === true)} />
            記住我（30 天）
          </Label>
          {error && (
            <p className="text-destructive text-sm" role="alert">
              {error}
            </p>
          )}
          <Button type="submit" disabled={submitting} className="w-full">
            {submitting && <Loader2Icon className="animate-spin" />}
            登入
          </Button>
        </form>
      </CardContent>
    </Card>
  );
}

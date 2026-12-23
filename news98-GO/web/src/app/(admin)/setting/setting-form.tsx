"use client";

import { useState } from "react";
import { toast } from "sonner";
import { FormActions, FormField } from "@/components/form-field";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { useFieldErrors } from "@/hooks/use-field-errors";
import { api, ApiError, errorMessage } from "@/lib/api";

export type SettingField = { key: string; title: string; label: string; placeholder: string };
export type SettingData = { fields: SettingField[]; data: Record<string, string> };

export function SettingForm({ initial }: { initial: SettingData }) {
  const [values, setValues] = useState(initial.data);
  const { errors, setErrors, clear } = useFieldErrors();
  const [saving, setSaving] = useState(false);

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    setSaving(true);
    setErrors({});
    try {
      const saved = await api<SettingData>("/setting", { method: "POST", body: JSON.stringify(values) });
      setValues(saved.data);
      toast.success("已儲存設定");
    } catch (err) {
      if (err instanceof ApiError && err.status === 422) setErrors(err.fields);
      toast.error(errorMessage(err));
    } finally {
      setSaving(false);
    }
  };

  return (
    <form onSubmit={submit} className="max-w-2xl space-y-6" noValidate>
      {initial.fields.map((f) => (
        <Card key={f.key}>
          <CardHeader>
            <CardTitle>{f.title}</CardTitle>
          </CardHeader>
          <CardContent>
            <FormField label={f.label} htmlFor={f.key} required error={errors[f.key]}>
              <Input
                id={f.key}
                value={values[f.key] ?? ""}
                placeholder={f.placeholder}
                maxLength={255}
                onChange={(e) => {
                  setValues({ ...values, [f.key]: e.target.value });
                  clear(f.key);
                }}
                aria-invalid={!!errors[f.key]}
              />
            </FormField>
          </CardContent>
        </Card>
      ))}
      <FormActions>
        <Button type="submit" disabled={saving}>
          {saving ? "儲存中…" : "儲存設定"}
        </Button>
      </FormActions>
    </form>
  );
}

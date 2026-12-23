"use client";

import { useMemo, useState } from "react";
import Link from "next/link";
import { toast } from "sonner";
import { CheckboxGroup } from "@/components/checkbox-group";
import { FormActions, FormField } from "@/components/form-field";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { useFieldErrors } from "@/hooks/use-field-errors";
import { api, ApiError, errorMessage } from "@/lib/api";
import { MenuIcon } from "@/components/menu-icon";
import { MENU_ICONS } from "@/lib/nav";
import { cn } from "@/lib/utils";
import { flatten, isWithin } from "./tree";
import type { MenuNode, MenuOptions } from "./types";

const ROOT = "0";

/**
 * 新增與編輯選單項目（規格 §3.4、§7.8）。item 為 undefined 時是新增。
 * onSaved 在儲存成功後呼叫（新增時表單會清空，方便連續新增）。
 */
export function MenuForm({
  item,
  options,
  onSaved,
}: {
  item?: MenuNode;
  options: MenuOptions;
  onSaved: () => void;
}) {
  const [parent, setParent] = useState(String(item?.parent_id ?? 0));
  const [title, setTitle] = useState(item?.title ?? "");
  const [icon, setIcon] = useState(item?.icon ?? "fa-bars");
  const [uri, setUri] = useState(item?.uri ?? "");
  const [roles, setRoles] = useState<number[]>(item?.roles ?? []);
  const { errors, setErrors, clear } = useFieldErrors();
  const [saving, setSaving] = useState(false);

  // 上層選項：最上層 + 所有項目（編輯時排除自己與自己底下的項目）。
  const parents = useMemo(() => {
    const list = flatten(options.tree).filter(([n]) => !item || !isWithin(options.tree, item.id, n.id));
    return [
      { value: ROOT, label: "（最上層）" },
      ...list.map(([n, depth]) => ({ value: String(n.id), label: `${"　".repeat(depth)}${n.title}` })),
    ];
  }, [options.tree, item]);

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    setSaving(true);
    setErrors({});
    try {
      await api(item ? `/auth/menu/${item.id}` : "/auth/menu", {
        method: item ? "PUT" : "POST",
        body: JSON.stringify({ parent_id: Number(parent), title, icon, uri, roles }),
      });
      toast.success(item ? "已儲存" : "已新增");
      if (!item) {
        setTitle("");
        setUri("");
        setRoles([]);
      }
      onSaved();
    } catch (err) {
      if (err instanceof ApiError && err.status === 422) setErrors(err.fields);
      toast.error(errorMessage(err));
    } finally {
      setSaving(false);
    }
  };

  return (
    <form onSubmit={submit} className="space-y-4" noValidate>
      <FormField label="上層" error={errors.parent_id}>
        <Select
          items={parents}
          value={parent}
          onValueChange={(v) => {
            if (v) setParent(v);
            clear("parent_id");
          }}
        >
          <SelectTrigger className="w-full" aria-invalid={!!errors.parent_id}>
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            {parents.map((p) => (
              <SelectItem key={p.value} value={p.value}>
                {p.label}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
      </FormField>
      <FormField label="標題" htmlFor="title" required error={errors.title}>
        <Input
          id="title"
          value={title}
          maxLength={50}
          onChange={(e) => {
            setTitle(e.target.value);
            clear("title");
          }}
          aria-invalid={!!errors.title}
        />
      </FormField>
      <FormField
        label="圖示"
        htmlFor="icon"
        required
        error={errors.icon}
        description="Font Awesome 4 名稱（與 laravel-admin 共用）；沒有對應的會顯示為圓點"
      >
        <div className="flex items-center gap-2">
          <span className="flex size-9 shrink-0 items-center justify-center rounded-md border">
            <MenuIcon name={icon} className="size-4" />
          </span>
          <Input
            id="icon"
            value={icon}
            maxLength={50}
            onChange={(e) => {
              setIcon(e.target.value);
              clear("icon");
            }}
            aria-invalid={!!errors.icon}
          />
        </div>
        <div className="flex flex-wrap gap-1" role="group" aria-label="常用圖示">
          {MENU_ICONS.map(({ name, icon: I }) => (
            <Button
              key={name}
              type="button"
              variant="outline"
              size="icon-sm"
              title={name}
              aria-label={name}
              aria-pressed={icon === name}
              className={cn(icon === name && "border-primary bg-primary/10")}
              onClick={() => {
                setIcon(name);
                clear("icon");
              }}
            >
              <I />
            </Button>
          ))}
        </div>
      </FormField>
      <FormField
        label="URI"
        htmlFor="uri"
        error={errors.uri}
        description="相對於 /admin 的路徑，例如 ads?type=boot；外部網址以 http 開頭；群組留白"
      >
        <Input
          id="uri"
          value={uri}
          maxLength={255}
          onChange={(e) => {
            setUri(e.target.value);
            clear("uri");
          }}
          aria-invalid={!!errors.uri}
        />
      </FormField>
      <FormField label="角色" error={errors.roles} description="不勾選代表所有人都看得到；勾選後只有這些角色看得到">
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
      <FormActions>
        <Button type="submit" disabled={saving}>
          {saving ? "儲存中…" : item ? "儲存" : "新增"}
        </Button>
        {item && (
          <Button variant="outline" nativeButton={false} render={<Link href="/auth/menu/" />}>
            取消
          </Button>
        )}
      </FormActions>
    </form>
  );
}

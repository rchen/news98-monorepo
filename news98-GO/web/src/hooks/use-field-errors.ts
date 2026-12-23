"use client";

import { useCallback, useState } from "react";

/**
 * 表單的欄位錯誤（API 422 的 fields）。修改某個欄位時清除它的錯誤。
 *
 *   const { errors, setErrors, clear } = useFieldErrors();
 *   <Input onChange={(e) => { setName(e.target.value); clear("name"); }} />
 */
export function useFieldErrors() {
  const [errors, setErrors] = useState<Record<string, string>>({});
  const clear = useCallback(
    (field: string) =>
      setErrors((prev) => {
        if (!(field in prev)) return prev;
        const next = { ...prev };
        delete next[field];
        return next;
      }),
    [],
  );
  return { errors, setErrors, clear };
}

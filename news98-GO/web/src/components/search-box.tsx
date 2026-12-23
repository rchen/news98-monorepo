"use client";

import { useState } from "react";
import { SearchIcon } from "lucide-react";
import { Input } from "@/components/ui/input";

/** 列表的關鍵字搜尋：按 Enter 或離開欄位時送出。 */
export function SearchBox({
  value,
  onSearch,
  placeholder = "搜尋",
}: {
  value: string;
  onSearch: (value: string) => void;
  placeholder?: string;
}) {
  const [text, setText] = useState(value);
  const [synced, setSynced] = useState(value);
  // 網址上的值改變（例如上一頁）時同步輸入框。
  if (value !== synced) {
    setSynced(value);
    setText(value);
  }
  const submit = () => {
    if (text.trim() !== value) onSearch(text.trim());
  };
  return (
    <form
      role="search"
      className="relative w-full max-w-xs"
      onSubmit={(e) => {
        e.preventDefault();
        submit();
      }}
    >
      <SearchIcon className="text-muted-foreground pointer-events-none absolute top-1/2 left-2.5 size-4 -translate-y-1/2" />
      <Input
        type="search"
        value={text}
        placeholder={placeholder}
        aria-label={placeholder}
        className="pl-8"
        onChange={(e) => setText(e.target.value)}
        onBlur={submit}
      />
    </form>
  );
}

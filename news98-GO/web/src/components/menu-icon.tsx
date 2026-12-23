import { createElement } from "react";
import type { LucideProps } from "lucide-react";
import { menuIcon } from "@/lib/nav";

/** 依 admin_menu.icon（Font Awesome 4 名稱）顯示對應的 lucide 圖示。 */
export function MenuIcon({ name, ...props }: { name: string } & LucideProps) {
  return createElement(menuIcon(name), props);
}

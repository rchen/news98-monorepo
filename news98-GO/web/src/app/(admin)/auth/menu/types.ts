import type { CheckboxOption } from "@/components/checkbox-group";

/** admin_menu 的節點（GET /auth/menu 的 tree）。uri 相對於 /admin；群組為空字串。 */
export type MenuNode = {
  id: number;
  parent_id: number;
  order: number;
  title: string;
  icon: string;
  uri: string;
  roles: number[];
  children: MenuNode[];
};

export type MenuOptions = { roles: CheckboxOption[]; tree: MenuNode[] };

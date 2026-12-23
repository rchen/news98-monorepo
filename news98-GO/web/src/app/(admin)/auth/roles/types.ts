import type { CheckboxOption } from "@/components/checkbox-group";

/** GET /auth/roles 列表的一列。 */
export type Role = {
  id: number;
  slug: string;
  name: string;
  permissions: { id: number; name: string; slug: string }[];
  created_at: string;
  updated_at: string;
};

/** GET /auth/roles/{id}/edit 的 data。 */
export type RoleDetail = Omit<Role, "permissions"> & { permissions: number[] };

export type RoleOptions = { permissions: CheckboxOption[] };

/** 擁有全部權限的角色 slug；不能刪除、slug 不能修改。 */
export const ADMINISTRATOR = "administrator";

import type { CheckboxOption } from "@/components/checkbox-group";

export type RoleLabel = { id: number; name: string; slug: string };

/** GET /auth/users 列表的一列。 */
export type AdminUser = {
  id: number;
  username: string;
  name: string;
  avatar: string;
  roles: RoleLabel[];
  created_at: string;
  updated_at: string;
};

/** GET /auth/users/{id}/edit 的 data。 */
export type AdminUserDetail = Omit<AdminUser, "roles"> & { roles: number[]; permissions: number[] };

export type UserOptions = { roles: CheckboxOption[]; permissions: CheckboxOption[] };

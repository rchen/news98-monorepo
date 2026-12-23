/** GET /auth/permissions 的一列。http_method 為空陣列代表所有方法。 */
export type Permission = {
  id: number;
  slug: string;
  name: string;
  http_method: string[];
  http_path: string[];
  created_at: string;
  updated_at: string;
};

/** laravel-admin 的 Permission::$httpMethods。 */
export const HTTP_METHODS = ["GET", "POST", "PUT", "DELETE", "PATCH", "OPTIONS", "HEAD"];

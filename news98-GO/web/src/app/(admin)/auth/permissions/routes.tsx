import { Badge } from "@/components/ui/badge";
import type { Permission } from "./types";

/** 權限的路由：方法（空白 = 全部）+ 每行一個路徑。 */
export function PermissionRoutes({ p }: { p: Pick<Permission, "http_method" | "http_path"> }) {
  return (
    <div className="space-y-1">
      <div className="flex flex-wrap gap-1">
        {p.http_method.length === 0 ? (
          <Badge variant="outline">ANY</Badge>
        ) : (
          p.http_method.map((m) => (
            <Badge key={m} variant="outline">
              {m}
            </Badge>
          ))
        )}
      </div>
      {p.http_path.map((path) => (
        <code key={path} className="block text-xs">
          {path}
        </code>
      ))}
    </div>
  );
}

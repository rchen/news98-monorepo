// Package rbac 是後台的角色權限與選單（規格 §3.2、§3.4、§14.3），規則與 laravel-admin v1.8 相同，
// 讓 Laravel 與 Go 後台在過渡期共用 admin_* 資料表時，權限判斷結果一致。
//
// API 路徑對應：Go 的 API 路徑 = laravel-admin 的後台路徑加上 /api，例如
// laravel-admin 的 /admin/ads/3 對應 Go 的 /admin/api/ads/3。比對權限時把 /admin/api 換回 /admin，
// 既有的 admin_permissions.http_path（例如 "/ads*"）不需要修改。
package rbac

import (
	"regexp"
	"strings"
)

// AdminPrefix 是 laravel-admin 的路由前綴（config('admin.route.prefix')）。
const AdminPrefix = "admin"

// APIPrefix 是 Go API 的路徑前綴。
const APIPrefix = "/admin/api"

// LaravelPath 把 Go API 的請求路徑轉成 laravel-admin 比對用的路徑（不含開頭的 /）：
//
//	/admin/api/ads/3  → admin/ads/3
//	/admin/api/       → admin
func LaravelPath(apiPath string) string {
	rest := strings.Trim(strings.TrimPrefix(apiPath, APIPrefix), "/")
	if rest == "" {
		return AdminPrefix
	}
	return AdminPrefix + "/" + rest
}

// Permission 是 admin_permissions 的一列（只需要比對用的欄位）。
type Permission struct {
	Slug       string
	HTTPMethod string // 逗號分隔，空字串代表所有方法
	HTTPPath   string // 換行分隔
}

// Allows 判斷權限是否允許這個請求。method 為大寫 HTTP 方法；path 為 LaravelPath 的結果。
// 對應 Encore\Admin\Auth\Database\Permission::shouldPassThrough。
func (p Permission) Allows(method, path string) bool {
	if p.HTTPMethod == "" && p.HTTPPath == "" {
		return true
	}
	methods := splitMethods(p.HTTPMethod)
	for _, line := range strings.Split(strings.ReplaceAll(p.HTTPPath, "\r\n", "\n"), "\n") {
		line = strings.TrimSpace(line)
		lineMethods := methods
		// "GET,POST:/path" 的寫法：該行自己指定方法。
		if m, rest, ok := strings.Cut(line, ":"); ok {
			lineMethods, line = splitMethods(m), rest
		}
		pattern := strings.Trim(AdminPrefix+line, "/")
		if !wildcardMatch(pattern, path) {
			continue
		}
		if len(lineMethods) == 0 || contains(lineMethods, method) {
			return true
		}
	}
	return false
}

func splitMethods(s string) []string {
	var out []string
	for _, m := range strings.Split(s, ",") {
		m = strings.ToUpper(strings.TrimSpace(m))
		// laravel-admin 的權限表單可以選 ANY，代表所有方法。
		if m == "ANY" {
			return nil
		}
		if m != "" {
			out = append(out, m)
		}
	}
	return out
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

// wildcardMatch 對應 Laravel 的 Str::is：* 代表任意字元（包含 /），區分大小寫，整串比對。
func wildcardMatch(pattern, value string) bool {
	if pattern == value {
		return true
	}
	if !strings.Contains(pattern, "*") {
		return false
	}
	re := "^" + strings.ReplaceAll(regexp.QuoteMeta(pattern), `\*`, ".*") + `\z`
	ok, err := regexp.MatchString(re, value)
	return err == nil && ok
}

package rbac

import "testing"

func TestLaravelPath(t *testing.T) {
	for in, want := range map[string]string{
		"/admin/api":            "admin",
		"/admin/api/":           "admin",
		"/admin/api/ads":        "admin/ads",
		"/admin/api/ads/3/":     "admin/ads/3",
		"/admin/api/auth/users": "admin/auth/users",
	} {
		if got := LaravelPath(in); got != want {
			t.Errorf("LaravelPath(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestPermissionAllows(t *testing.T) {
	// dev/seed.sql 與 laravel-admin AdminTablesSeeder 的權限
	all := Permission{HTTPMethod: "", HTTPPath: "*"}
	dashboard := Permission{HTTPMethod: "GET", HTTPPath: "/"}
	setting := Permission{HTTPMethod: "GET,PUT", HTTPPath: "/auth/setting"}
	management := Permission{HTTPPath: "/auth/roles\r\n/auth/permissions\r\n/auth/menu\r\n/auth/logs"}
	content := Permission{HTTPPath: "/ads*\r\n/programs*"}
	perLine := Permission{HTTPPath: "GET:/link*\nPOST,PUT:/setting"}
	empty := Permission{}

	cases := []struct {
		name   string
		p      Permission
		method string
		path   string
		want   bool
	}{
		{"all: anything", all, "DELETE", "admin/ads/3", true},
		{"all: root", all, "GET", "admin", true},
		{"empty permission allows everything", empty, "POST", "admin/anything", true},

		{"dashboard: GET /", dashboard, "GET", "admin", true},
		{"dashboard: not subpaths", dashboard, "GET", "admin/ads", false},
		{"dashboard: not POST", dashboard, "POST", "admin", false},

		{"setting: GET", setting, "GET", "admin/auth/setting", true},
		{"setting: PUT", setting, "PUT", "admin/auth/setting", true},
		{"setting: POST denied", setting, "POST", "admin/auth/setting", false},

		{"management: CRLF lines", management, "GET", "admin/auth/menu", true},
		{"management: exact path only", management, "GET", "admin/auth/roles/1", false},

		{"content: wildcard crosses /", content, "DELETE", "admin/ads/3", true},
		{"content: prefix without slash", content, "GET", "admin/ads", true},
		{"content: other module", content, "GET", "admin/link", false},
		{"content: case sensitive", content, "GET", "admin/ADS", false},

		{"per-line method: GET link", perLine, "GET", "admin/link/1", true},
		{"per-line method: DELETE link", perLine, "DELETE", "admin/link/1", false},
		{"per-line method: PUT setting", perLine, "PUT", "admin/setting", true},

		{"regex chars are literal", Permission{HTTPPath: "/a.b"}, "GET", "admin/axb", false},
		{"ANY method", Permission{HTTPMethod: "ANY", HTTPPath: "/x"}, "PATCH", "admin/x", true},
	}
	for _, c := range cases {
		if got := c.p.Allows(c.method, c.path); got != c.want {
			t.Errorf("%s: Allows(%s %s) = %v, want %v", c.name, c.method, c.path, got, c.want)
		}
	}
}

func TestAccessAdministratorBypass(t *testing.T) {
	a := Access{Roles: []Role{{Slug: AdministratorSlug}}}
	if !a.Allows("DELETE", "/admin/api/auth/users/1") {
		t.Error("administrator should pass everything")
	}
	if (Access{}).Allows("GET", "/admin/api/ads") {
		t.Error("no permissions should deny")
	}
}

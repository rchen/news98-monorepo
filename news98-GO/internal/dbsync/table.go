// Package dbsync 是過渡期 MySQL（news98-laravel）↔ PostgreSQL（Go 後台）的雙向同步（architecture.md D18、D22）。
//
// 做法是三方比對：go_sync_rows 記錄每一列上次同步完成時的雜湊，每次同步讀取兩邊所有列並計算雜湊，
// 和上次的狀態比較，就能知道是哪一邊新增、修改或刪除（硬刪除也能偵測）：
//
//	MySQL == PostgreSQL           已一致（補記 go_sync_rows）
//	MySQL == 上次                 PostgreSQL 改了 → 寫到 MySQL
//	PostgreSQL == 上次            MySQL 改了 → 寫到 PostgreSQL
//	兩邊都和上次不同              衝突：updated_at 較新者為準（相同或沒有時以 MySQL 為準；
//	                              一邊刪除、一邊修改時保留修改），記錄在 go_sync_conflicts
//
// 寫入時在目標端以 SELECT … FOR UPDATE 重新讀取並確認雜湊沒變，避免蓋掉比對之後才發生的修改；
// 有變就略過，下一輪再處理。
package dbsync

// Kind 是欄位在兩邊共通的值型別。
type Kind int

const (
	Int   Kind = iota // 整數（MySQL int / tinyint / bigint ↔ PostgreSQL integer / smallint / bigint）
	Bool              // MySQL tinyint(1) ↔ PostgreSQL boolean
	Str               // varchar / char / text
	Time              // MySQL datetime / timestamp ↔ PostgreSQL timestamp（無時區，值不轉換）
	Clock             // MySQL time ↔ PostgreSQL time，以 "15:04:05" 字串處理
)

// Column 是同步的欄位。
type Column struct {
	Name string
	Kind Kind
}

// Direction 是表的同步方向。
type Direction int

const (
	// Both：後台資料，雙向同步。
	Both Direction = iota
	// FromMySQL：Go 後台不管理的舊版節目表，只從 MySQL 寫到 PostgreSQL（PostgreSQL 的修改會被蓋掉）。
	// App 產生的資料（apns_devices、programables、online_users）在 Go 接手 /api 後也會寫進 PostgreSQL，
	// 回退到 Laravel 時不能遺失，所以是雙向（D24）。
	FromMySQL
)

// Table 是同步的表。
type Table struct {
	Name    string
	Columns []Column
	// PK 是主鍵欄位（Columns 中的一個）；空字串表示沒有主鍵，以全部欄位組合當作鍵，雜湊值是相同列的筆數。
	PK        string
	Direction Direction
}

func (t Table) pkIndex() int {
	for i, c := range t.Columns {
		if c.Name == t.PK {
			return i
		}
	}
	return -1
}

func (t Table) colIndex(name string) int {
	for i, c := range t.Columns {
		if c.Name == name {
			return i
		}
	}
	return -1
}

func cols(spec ...any) []Column {
	out := make([]Column, 0, len(spec)/2)
	for i := 0; i < len(spec); i += 2 {
		out = append(out, Column{Name: spec[i].(string), Kind: spec[i+1].(Kind)})
	}
	return out
}

func timestamps() []any { return []any{"created_at", Time, "updated_at", Time} }

func with(spec []any, more ...[]any) []any {
	for _, m := range more {
		spec = append(spec, m...)
	}
	return spec
}

// Tables 是同步的表，依外鍵順序排列（新增 / 修改依此順序，刪除反過來）。
// 欄位與 internal/migrate/sql/20261223_00_baseline.sql、internal/mysqltest/schema.sql 相同。
// Go 自己的表（go_*）不同步。
var Tables = []Table{
	{Name: "admin_users", PK: "id", Columns: cols(with([]any{
		"id", Int, "username", Str, "password", Str, "name", Str, "avatar", Str, "remember_token", Str}, timestamps())...)},
	{Name: "admin_roles", PK: "id", Columns: cols(with([]any{"id", Int, "name", Str, "slug", Str}, timestamps())...)},
	{Name: "admin_permissions", PK: "id", Columns: cols(with([]any{
		"id", Int, "name", Str, "slug", Str, "http_method", Str, "http_path", Str}, timestamps())...)},
	{Name: "admin_menu", PK: "id", Columns: cols(with([]any{
		"id", Int, "parent_id", Int, "order", Int, "title", Str, "icon", Str, "uri", Str, "permission", Str}, timestamps())...)},
	{Name: "admin_role_users", Columns: cols(with([]any{"role_id", Int, "user_id", Int}, timestamps())...)},
	{Name: "admin_role_permissions", Columns: cols(with([]any{"role_id", Int, "permission_id", Int}, timestamps())...)},
	{Name: "admin_user_permissions", Columns: cols(with([]any{"user_id", Int, "permission_id", Int}, timestamps())...)},
	{Name: "admin_role_menu", Columns: cols(with([]any{"role_id", Int, "menu_id", Int}, timestamps())...)},
	{Name: "admin_operation_log", PK: "id", Columns: cols(with([]any{
		"id", Int, "user_id", Int, "path", Str, "method", Str, "ip", Str, "input", Str}, timestamps())...)},
	{Name: "ads", PK: "id", Columns: cols(with([]any{
		"id", Int, "image", Str, "link", Str, "title", Str, "type", Int, "is_delete", Bool,
		"start_datetime", Time, "end_datetime", Time}, timestamps())...)},
	{Name: "programlist_weekdays", PK: "id", Direction: FromMySQL, Columns: cols(with([]any{
		"id", Int, "weekday", Int, "start_time", Clock, "end_time", Clock, "is_delete", Bool}, timestamps())...)},
	{Name: "programlists", PK: "id", Direction: FromMySQL, Columns: cols(with([]any{
		"id", Int, "weekday_id", Int, "title", Str, "emcee", Str, "live_link", Str, "image", Str, "rundown", Str}, timestamps())...)},
	{Name: "programs", PK: "id", Columns: cols(with([]any{
		"id", Int, "pwdt_id", Str, "start_dt", Time, "end_dt", Time, "during", Int, "title", Str, "emcee", Str,
		"live_link", Str, "kkbox_link", Str, "himalaya_link", Str, "podcast_link", Str, "soundcloud_link", Str,
		"spotify_link", Str, "image", Str, "rundown", Str, "ad_id", Int, "is_delete", Bool}, timestamps())...)},
	{Name: "links", PK: "id", Columns: cols(with([]any{
		"id", Int, "title", Str, "image", Str, "link", Str, "order", Int}, timestamps())...)},
	{Name: "settings", PK: "id", Columns: cols(with([]any{"id", Int, "key", Str, "value", Str, "type", Str}, timestamps())...)},
	{Name: "online_users", PK: "device_id", Columns: cols(with([]any{
		"device_id", Str, "is_online", Bool}, timestamps())...)},
	{Name: "apns_devices", PK: "id", Columns: cols(
		"id", Int, "active", Bool, "device_id", Str, "registration_id", Str, "created_at", Time)},
	{Name: "programables", Columns: cols(
		"program_id", Int, "programable_id", Int, "programable_type", Str)},
}

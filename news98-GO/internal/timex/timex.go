// Package timex 處理台灣時間與 UTC 的轉換（規格 §9）。
//
// 規則：DB 一律存 UTC；後台輸入與顯示都是台灣時間（Asia/Taipei，UTC+8，無夏令時間）；
// 「一週」是台灣時間週日 00:00 起算的 7 天。
package timex

import (
	"database/sql"
	"fmt"
	"time"
	_ "time/tzdata" // 內建時區資料，執行環境沒有 tzdata 也能載入 Asia/Taipei
)

// Taipei 是台灣時區。
var Taipei = mustLoad("Asia/Taipei")

const (
	DateLayout     = "2006-01-02"
	TimeLayout     = "15:04"
	DateTimeLayout = "2006-01-02 15:04:05"
)

func mustLoad(name string) *time.Location {
	loc, err := time.LoadLocation(name)
	if err != nil {
		panic(fmt.Sprintf("timex: load %s: %v", name, err))
	}
	return loc
}

// InTaipei 把時間轉成台灣時間。
func InTaipei(t time.Time) time.Time { return t.In(Taipei) }

// WeekStart 回傳 t 所在週（台灣時間）的週日 00:00，時區為台灣時間。
func WeekStart(t time.Time) time.Time {
	local := t.In(Taipei)
	day := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, Taipei)
	return day.AddDate(0, 0, -int(day.Weekday()))
}

// Week 回傳 t 所在週的範圍 [start, end)，皆為 UTC，可直接用於查詢 start_dt。
func Week(t time.Time) (start, end time.Time) {
	s := WeekStart(t)
	return s.UTC(), s.AddDate(0, 0, 7).UTC()
}

// ParseDate 把台灣時間的日期字串（YYYY-MM-DD）解析成當天 00:00（台灣時間）。
func ParseDate(date string) (time.Time, error) {
	t, err := time.ParseInLocation(DateLayout, date, Taipei)
	if err != nil {
		return time.Time{}, fmt.Errorf("日期格式應為 YYYY-MM-DD：%q", date)
	}
	return t, nil
}

// ParseClock 解析 HH:mm，回傳從 00:00 起算的分鐘數。
func ParseClock(clock string) (int, error) {
	t, err := time.Parse(TimeLayout, clock)
	if err != nil {
		return 0, fmt.Errorf("時間格式應為 HH:mm：%q", clock)
	}
	return t.Hour()*60 + t.Minute(), nil
}

// Combine 把台灣時間的日期（YYYY-MM-DD）與時間（HH:mm）組成時間點，回傳 UTC，秒數為 0。
func Combine(date, clock string) (time.Time, error) {
	day, err := ParseDate(date)
	if err != nil {
		return time.Time{}, err
	}
	minutes, err := ParseClock(clock)
	if err != nil {
		return time.Time{}, err
	}
	return day.Add(time.Duration(minutes) * time.Minute).UTC(), nil
}

// FormatDate、FormatClock 把時間以台灣時間格式化。
func FormatDate(t time.Time) string  { return t.In(Taipei).Format(DateLayout) }
func FormatClock(t time.Time) string { return t.In(Taipei).Format(TimeLayout) }

// FormatDateTime 以台灣時間格式化為 "2006-01-02 15:04:05"（laravel-admin 列表顯示的格式）。
func FormatDateTime(t time.Time) string { return t.In(Taipei).Format(DateTimeLayout) }

// FormatNullDateTime 同 FormatDateTime；NULL（Laravel 舊資料可能沒有時間）回傳空字串。
func FormatNullDateTime(t sql.NullTime) string {
	if !t.Valid {
		return ""
	}
	return FormatDateTime(t.Time)
}

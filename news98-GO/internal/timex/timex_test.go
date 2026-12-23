package timex

import (
	"testing"
	"time"
)

func utc(s string) time.Time {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		panic(err)
	}
	return t
}

func TestWeek(t *testing.T) {
	cases := []struct {
		name      string
		at        time.Time
		wantStart string
	}{
		// 2026-12-23 是週三。台灣時間週日 2026-12-20 00:00 = UTC 2026-12-19 16:00。
		{"weekday", utc("2026-12-23T04:00:00Z"), "2026-12-19T16:00:00Z"},
		// 台灣時間週六 23:59（UTC 15:59）仍屬於同一週。
		{"saturday night", utc("2026-12-26T15:59:00Z"), "2026-12-19T16:00:00Z"},
		// 台灣時間週日 00:30（UTC 仍是週六 16:30）屬於新的一週。
		{"sunday just after midnight", utc("2026-12-26T16:30:00Z"), "2026-12-26T16:00:00Z"},
		// 跨年。
		{"new year", utc("2027-01-01T00:00:00Z"), "2026-12-26T16:00:00Z"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			start, end := Week(c.at)
			if got := start.Format(time.RFC3339); got != c.wantStart {
				t.Errorf("start = %s, want %s", got, c.wantStart)
			}
			if end.Sub(start) != 7*24*time.Hour {
				t.Errorf("end - start = %s", end.Sub(start))
			}
			if start.Location() != time.UTC {
				t.Errorf("start should be UTC, got %s", start.Location())
			}
		})
	}
}

func TestWeekStartIsSundayInTaipei(t *testing.T) {
	s := WeekStart(utc("2026-12-23T04:00:00Z"))
	if s.Weekday() != time.Sunday || s.Hour() != 0 || s.Location() != Taipei {
		t.Errorf("WeekStart = %s (%s)", s, s.Weekday())
	}
}

func TestCombine(t *testing.T) {
	got, err := Combine("2026-12-21", "07:30")
	if err != nil {
		t.Fatal(err)
	}
	if want := utc("2026-12-20T23:30:00Z"); !got.Equal(want) {
		t.Errorf("Combine = %s, want %s", got, want)
	}
	if FormatDate(got) != "2026-12-21" || FormatClock(got) != "07:30" {
		t.Errorf("round trip = %s %s", FormatDate(got), FormatClock(got))
	}
}

func TestParseErrors(t *testing.T) {
	if _, err := Combine("2026/12/21", "07:30"); err == nil {
		t.Error("expected date error")
	}
	if _, err := Combine("2026-12-21", "25:00"); err == nil {
		t.Error("expected clock error")
	}
	if m, err := ParseClock("23:59"); err != nil || m != 23*60+59 {
		t.Errorf("ParseClock = %d, %v", m, err)
	}
}

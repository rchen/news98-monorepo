package auth

import (
	"testing"
	"time"
)

func TestLimiter(t *testing.T) {
	now := time.Date(2026, 12, 23, 0, 0, 0, 0, time.UTC)
	l := NewLimiter(3, 15*time.Minute)
	l.now = func() time.Time { return now }

	for i := 0; i < 3; i++ {
		if blocked, _ := l.Blocked("k"); blocked {
			t.Fatalf("blocked after %d failures", i)
		}
		l.Fail("k")
	}
	blocked, wait := l.Blocked("k")
	if !blocked || wait != 15*time.Minute {
		t.Errorf("blocked=%v wait=%s", blocked, wait)
	}
	if b, _ := l.Blocked("other"); b {
		t.Error("other keys should not be blocked")
	}

	now = now.Add(15 * time.Minute)
	if b, _ := l.Blocked("k"); b {
		t.Error("should unblock after the window")
	}

	l.Fail("k")
	l.Reset("k")
	if _, ok := l.entries["k"]; ok {
		t.Error("Reset should clear the entry")
	}
}

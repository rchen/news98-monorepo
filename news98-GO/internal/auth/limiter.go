package auth

import (
	"sync"
	"time"
)

// Limiter 限制登入失敗次數（記憶體內，服務重啟後歸零）。
// 同一個 key 在 window 內失敗 max 次後，直到最早那次失敗滿 window 前都拒絕。
type Limiter struct {
	max    int
	window time.Duration
	now    func() time.Time

	mu      sync.Mutex
	entries map[string]*limitEntry
}

type limitEntry struct {
	count int
	first time.Time
}

func NewLimiter(max int, window time.Duration) *Limiter {
	return &Limiter{max: max, window: window, now: time.Now, entries: map[string]*limitEntry{}}
}

// Blocked 回傳 key 是否已被鎖定，以及還要等多久。
func (l *Limiter) Blocked(key string) (bool, time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	e := l.entry(key)
	if e == nil || e.count < l.max {
		return false, 0
	}
	return true, e.first.Add(l.window).Sub(l.now())
}

// Fail 記錄一次失敗。
func (l *Limiter) Fail(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(l.entries) > 10000 {
		l.sweep()
	}
	e := l.entry(key)
	if e == nil {
		e = &limitEntry{first: l.now()}
		l.entries[key] = e
	}
	e.count++
}

// Reset 清除 key 的紀錄（登入成功時）。
func (l *Limiter) Reset(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.entries, key)
}

// entry 回傳仍在 window 內的紀錄；過期的會刪除。呼叫前需持有鎖。
func (l *Limiter) entry(key string) *limitEntry {
	e, ok := l.entries[key]
	if !ok {
		return nil
	}
	if l.now().Sub(e.first) >= l.window {
		delete(l.entries, key)
		return nil
	}
	return e
}

func (l *Limiter) sweep() {
	for k, e := range l.entries {
		if l.now().Sub(e.first) >= l.window {
			delete(l.entries, k)
		}
	}
}

package auth

import (
	"sync"
	"time"
)

type limitEntry struct {
	count int
	reset time.Time
}

type limiter struct {
	mu      sync.Mutex
	window  time.Duration
	entries map[string]*limitEntry
}

func newLimiter(window time.Duration) *limiter {
	return &limiter{window: window, entries: make(map[string]*limitEntry)}
}

func (l *limiter) allow(key string, limit int) (bool, time.Duration) {
	now := time.Now()
	l.mu.Lock()
	defer l.mu.Unlock()

	entry := l.entries[key]
	if entry == nil || now.After(entry.reset) {
		entry = &limitEntry{reset: now.Add(l.window)}
		l.entries[key] = entry
		if len(l.entries) > 10000 {
			l.cleanup(now)
		}
	}
	entry.count++
	if entry.count > limit {
		return false, time.Until(entry.reset)
	}
	return true, 0
}

func (l *limiter) cleanup(now time.Time) {
	for key, entry := range l.entries {
		if now.After(entry.reset) {
			delete(l.entries, key)
		}
	}
}

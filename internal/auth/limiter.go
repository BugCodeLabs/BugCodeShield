package auth

import (
	"net"
	"net/http"
	"sync"
	"time"
)

// attemptLimiter is a fixed-window counter held in memory. The API runs as a
// single instance, so it does not need shared storage.
type attemptLimiter struct {
	mu      sync.Mutex
	max     int
	window  time.Duration
	now     func() time.Time
	entries map[string]attemptWindow
}

type attemptWindow struct {
	count int
	reset time.Time
}

const limiterPruneSize = 10_000

func newAttemptLimiter(max int, window time.Duration) *attemptLimiter {
	return &attemptLimiter{max: max, window: window, now: time.Now, entries: map[string]attemptWindow{}}
}

// take counts an attempt and reports whether it may proceed. It counts before
// the password check so parallel guesses cannot slip through together.
func (l *attemptLimiter) take(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	if len(l.entries) >= limiterPruneSize {
		for k, e := range l.entries {
			if !now.Before(e.reset) {
				delete(l.entries, k)
			}
		}
	}
	e := l.entries[key]
	if !now.Before(e.reset) {
		e = attemptWindow{reset: now.Add(l.window)}
	}
	if e.count >= l.max {
		return false
	}
	e.count++
	l.entries[key] = e
	return true
}

func (l *attemptLimiter) clear(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.entries, key)
}

func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

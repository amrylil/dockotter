package auth

import (
	"sync"
	"time"
)

type ipRateLimiter struct {
	mu          sync.Mutex
	limit       int
	window      time.Duration
	entries     map[string][]time.Time
	lastCleanup time.Time
}

func newIPRateLimiter(limit int, window time.Duration) *ipRateLimiter {
	return &ipRateLimiter{
		limit:       limit,
		window:      window,
		entries:     make(map[string][]time.Time),
		lastCleanup: time.Now(),
	}
}

func (l *ipRateLimiter) Allow(ip string) (bool, time.Duration) {
	now := time.Now()
	cutoff := now.Add(-l.window)

	l.mu.Lock()
	defer l.mu.Unlock()

	if now.Sub(l.lastCleanup) > l.window {
		for k, times := range l.entries {
			kept := filterAfter(times, cutoff)
			if len(kept) == 0 {
				delete(l.entries, k)
			} else {
				l.entries[k] = kept
			}
		}
		l.lastCleanup = now
	}

	recent := filterAfter(l.entries[ip], cutoff)
	if len(recent) >= l.limit {
		l.entries[ip] = recent
		retryAfter := l.window - now.Sub(recent[0])
		if retryAfter < time.Second {
			retryAfter = time.Second
		}
		return false, retryAfter
	}

	recent = append(recent, now)
	l.entries[ip] = recent
	return true, 0
}

func filterAfter(times []time.Time, cutoff time.Time) []time.Time {
	if len(times) == 0 {
		return nil
	}
	idx := 0
	for idx < len(times) && !times[idx].After(cutoff) {
		idx++
	}
	if idx == len(times) {
		return nil
	}
	kept := make([]time.Time, len(times)-idx)
	copy(kept, times[idx:])
	return kept
}

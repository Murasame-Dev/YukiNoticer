package middleware

import (
	"sync"
	"time"
)

type RateLimiter struct {
	mu      sync.Mutex
	records map[string][]time.Time
	lastGC  time.Time
}

func NewRateLimiter() *RateLimiter {
	return &RateLimiter{
		records: make(map[string][]time.Time),
		lastGC:  time.Now(),
	}
}

func (rl *RateLimiter) Allow(key string, maxHits int, window time.Duration) bool {
	if maxHits <= 0 || window <= 0 {
		return true
	}
	now := time.Now()
	cutoff := now.Add(-window)

	rl.mu.Lock()
	defer rl.mu.Unlock()

	if now.Sub(rl.lastGC) > 5*time.Minute {
		for k, list := range rl.records {
			var alive []time.Time
			for _, ts := range list {
				if now.Sub(ts) < 2*time.Hour {
					alive = append(alive, ts)
				}
			}
			if len(alive) == 0 {
				delete(rl.records, k)
			} else {
				rl.records[k] = alive
			}
		}
		rl.lastGC = now
	}

	hits := rl.records[key]
	kept := hits[:0]
	for _, ts := range hits {
		if ts.After(cutoff) {
			kept = append(kept, ts)
		}
	}
	if len(kept) >= maxHits {
		rl.records[key] = kept
		return false
	}
	kept = append(kept, now)
	rl.records[key] = kept
	return true
}

package security

import (
	"regexp"
	"sync"
	"time"
)

type rlEntry struct {
	count     int
	expiresAt time.Time
}

// RateLimiter provides thread-safe TTL rate limiting matching GAS CacheService behavior.
type RateLimiter struct {
	mu      sync.Mutex
	entries map[string]*rlEntry
}

var reAlphaNum = regexp.MustCompile(`[^a-zA-Z0-9]`)

func NewRateLimiter() *RateLimiter {
	rl := &RateLimiter{
		entries: make(map[string]*rlEntry),
	}
	go rl.cleanupLoop()
	return rl
}

func (rl *RateLimiter) cleanupLoop() {
	ticker := time.NewTicker(5 * time.Minute)
	defer ticker.Stop()
	for range ticker.C {
		now := time.Now()
		rl.mu.Lock()
		for k, v := range rl.entries {
			if now.After(v.expiresAt) {
				delete(rl.entries, k)
			}
		}
		rl.mu.Unlock()
	}
}

func cleanID(identifier string) string {
	if identifier == "" {
		return "anon"
	}
	c := reAlphaNum.ReplaceAllString(identifier, "")
	if c == "" {
		return "anon"
	}
	return c
}

// Allow checks whether the action is below maxAttempts, and if so increments the counter.
func (rl *RateLimiter) Allow(action, identifier string, maxAttempts int, window time.Duration) bool {
	key := "RL_" + action + "_" + cleanID(identifier)
	now := time.Now()

	rl.mu.Lock()
	defer rl.mu.Unlock()

	e, ok := rl.entries[key]
	if !ok || now.After(e.expiresAt) {
		rl.entries[key] = &rlEntry{count: 1, expiresAt: now.Add(window)}
		return true
	}
	if e.count >= maxAttempts {
		return false
	}
	e.count++
	e.expiresAt = now.Add(window)
	return true
}

// Count returns the current count for a key without incrementing.
func (rl *RateLimiter) Count(prefix, identifier string) int {
	key := prefix + "_" + cleanID(identifier)
	now := time.Now()

	rl.mu.Lock()
	defer rl.mu.Unlock()

	e, ok := rl.entries[key]
	if !ok || now.After(e.expiresAt) {
		return 0
	}
	return e.count
}

// Increment increments a key with a sliding TTL window.
func (rl *RateLimiter) Increment(prefix, identifier string, window time.Duration) int {
	key := prefix + "_" + cleanID(identifier)
	now := time.Now()

	rl.mu.Lock()
	defer rl.mu.Unlock()

	e, ok := rl.entries[key]
	if !ok || now.After(e.expiresAt) {
		rl.entries[key] = &rlEntry{count: 1, expiresAt: now.Add(window)}
		return 1
	}
	e.count++
	e.expiresAt = now.Add(window)
	return e.count
}

// Reset removes a key from the rate limiter.
func (rl *RateLimiter) Reset(prefix, identifier string) {
	key := prefix + "_" + cleanID(identifier)
	rl.mu.Lock()
	delete(rl.entries, key)
	rl.mu.Unlock()
}

package security

import (
	"context"
	"regexp"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

type rlEntry struct {
	count     int
	expiresAt time.Time
}

// RateLimiter provides thread-safe TTL rate limiting.
// When initialized with a PostgreSQL pool (NewRateLimiterWithPool), counters persist in api_rate_limits across restarts.
type RateLimiter struct {
	mu      sync.Mutex
	entries map[string]*rlEntry
	pool    *pgxpool.Pool
}

var reAlphaNum = regexp.MustCompile(`[^a-zA-Z0-9]`)

func NewRateLimiter() *RateLimiter {
	rl := &RateLimiter{
		entries: make(map[string]*rlEntry),
	}
	go rl.cleanupLoop()
	return rl
}

func NewRateLimiterWithPool(pool *pgxpool.Pool) *RateLimiter {
	rl := &RateLimiter{
		entries: make(map[string]*rlEntry),
		pool:    pool,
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
		if rl.pool != nil {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			_, _ = rl.pool.Exec(ctx, `DELETE FROM api_rate_limits WHERE expires_at < NOW()`)
			cancel()
		}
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

	if rl.pool != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		var attempts int
		var expiresAt time.Time
		err := rl.pool.QueryRow(ctx, `SELECT attempts, expires_at FROM api_rate_limits WHERE rl_key = $1`, key).Scan(&attempts, &expiresAt)
		if err == nil && now.Before(expiresAt) {
			if attempts >= maxAttempts {
				return false
			}
			_, _ = rl.pool.Exec(ctx, `UPDATE api_rate_limits SET attempts = attempts + 1, expires_at = $1 WHERE rl_key = $2`, now.Add(window), key)
			return true
		}
		_, err = rl.pool.Exec(ctx, `
			INSERT INTO api_rate_limits (rl_key, attempts, expires_at)
			VALUES ($1, 1, $2)
			ON CONFLICT (rl_key) DO UPDATE SET attempts = 1, expires_at = EXCLUDED.expires_at
		`, key, now.Add(window))
		if err == nil {
			return true
		}
	}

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

	if rl.pool != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		var attempts int
		var expiresAt time.Time
		if err := rl.pool.QueryRow(ctx, `SELECT attempts, expires_at FROM api_rate_limits WHERE rl_key = $1`, key).Scan(&attempts, &expiresAt); err == nil {
			if now.Before(expiresAt) {
				return attempts
			}
			return 0
		}
	}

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

	if rl.pool != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		var newCount int
		err := rl.pool.QueryRow(ctx, `
			INSERT INTO api_rate_limits (rl_key, attempts, expires_at)
			VALUES ($1, 1, $2)
			ON CONFLICT (rl_key) DO UPDATE SET
				attempts = CASE WHEN api_rate_limits.expires_at < NOW() THEN 1 ELSE api_rate_limits.attempts + 1 END,
				expires_at = EXCLUDED.expires_at
			RETURNING attempts
		`, key, now.Add(window)).Scan(&newCount)
		if err == nil {
			return newCount
		}
	}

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
	if rl.pool != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		_, _ = rl.pool.Exec(ctx, `DELETE FROM api_rate_limits WHERE rl_key = $1`, key)
		cancel()
	}
	rl.mu.Lock()
	delete(rl.entries, key)
	rl.mu.Unlock()
}

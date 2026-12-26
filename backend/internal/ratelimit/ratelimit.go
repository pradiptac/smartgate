// Package ratelimit counts attempts in fixed windows.
package ratelimit

import (
	"context"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/pradiptac/smartgate/backend/internal/apperr"
	"github.com/pradiptac/smartgate/backend/internal/metrics"
)

// Rule allows Limit attempts per Window for each distinct key.
type Rule struct {
	Name   string
	Limit  int64
	Window time.Duration
}

// Limiter counts in Redis, so that all API instances share the count. If Redis fails it
// counts in memory: sign-in keeps working and limits stay in force on each instance.
type Limiter struct {
	redis *redis.Client
	local *memory
	log   *slog.Logger
	// retryAt is when to try Redis again after a failure, in Unix nanoseconds. Without
	// it every request would wait for a connection attempt while Redis is down.
	retryAt atomic.Int64
}

const pause = 5 * time.Second

// New returns a Limiter. A nil client counts in memory only.
func New(client *redis.Client, log *slog.Logger) *Limiter {
	return &Limiter{redis: client, local: &memory{counts: map[string]count{}}, log: log}
}

// The expiry is set together with the first increment, so a key can never live forever.
var increment = redis.NewScript(`
local n = redis.call('INCR', KEYS[1])
if n == 1 then redis.call('PEXPIRE', KEYS[1], ARGV[1]) end
return n`)

// Check counts an attempt and returns RateLimited when there have been too many.
func (l *Limiter) Check(ctx context.Context, rule Rule, key string) error {
	key = "gatepass:limit:" + rule.Name + ":" + key
	now := time.Now()
	if l.redis != nil && now.UnixNano() >= l.retryAt.Load() {
		n, err := increment.Run(ctx, l.redis, []string{key}, rule.Window.Milliseconds()).Int64()
		if err == nil {
			return verdict(n, rule)
		}
		l.log.WarnContext(ctx, "rate limiter fell back to memory", "error", err)
		metrics.RateLimiterFailed()
		l.retryAt.Store(now.Add(pause).UnixNano())
	}
	return verdict(l.local.increment(key, rule.Window, now), rule)
}

func verdict(n int64, rule Rule) error {
	if n > rule.Limit {
		metrics.RateLimited(rule.Name)
		return apperr.RateLimited
	}
	return nil
}

type count struct {
	n   int64
	end time.Time
}

type memory struct {
	mu     sync.Mutex
	counts map[string]count
}

func (m *memory) increment(key string, window time.Duration, now time.Time) int64 {
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.counts) > 10_000 {
		for k, c := range m.counts {
			if now.After(c.end) {
				delete(m.counts, k)
			}
		}
	}
	c := m.counts[key]
	if now.After(c.end) {
		c = count{end: now.Add(window)}
	}
	c.n++
	m.counts[key] = c
	return c.n
}

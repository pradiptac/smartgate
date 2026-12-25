package ratelimit

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"

	"github.com/pradiptac/smartgate/backend/internal/apperr"
)

func check(t *testing.T, l *Limiter) {
	t.Helper()
	ctx := context.Background()
	rule := Rule{Name: uuid.NewString(), Limit: 3, Window: 200 * time.Millisecond}
	for i := range 3 {
		if err := l.Check(ctx, rule, "a"); err != nil {
			t.Fatalf("attempt %d: %v", i+1, err)
		}
	}
	if err := l.Check(ctx, rule, "a"); !errors.Is(err, apperr.RateLimited) {
		t.Fatalf("fourth attempt: %v", err)
	}
	if err := l.Check(ctx, rule, "b"); err != nil {
		t.Fatalf("another key: %v", err)
	}
	time.Sleep(250 * time.Millisecond)
	if err := l.Check(ctx, rule, "a"); err != nil {
		t.Fatalf("after the window: %v", err)
	}
}

func TestMemory(t *testing.T) { check(t, New(nil, slog.New(slog.DiscardHandler))) }

func TestRedis(t *testing.T) {
	if testing.Short() {
		t.Skip("needs Redis")
	}
	address := os.Getenv("GATEPASS_TEST_REDIS_ADDRESS")
	if address == "" {
		address = "localhost:6379"
	}
	client := redis.NewClient(&redis.Options{Addr: address})
	defer client.Close() //nolint:errcheck // Test code.
	if err := client.Ping(context.Background()).Err(); err != nil {
		t.Fatalf("tests need Redis (see backend/README.md): %v", err)
	}
	check(t, New(client, slog.New(slog.DiscardHandler)))
}

func TestLimitsStayInForceWithoutRedis(t *testing.T) {
	client := redis.NewClient(&redis.Options{Addr: "localhost:1", MaxRetries: -1, DialerRetries: 1})
	defer client.Close() //nolint:errcheck // Test code.
	check(t, New(client, slog.New(slog.DiscardHandler)))
}

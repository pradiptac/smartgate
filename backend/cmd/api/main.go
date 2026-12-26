// Command api serves the REST API.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/pradiptac/smartgate/backend/internal/auth"
	"github.com/pradiptac/smartgate/backend/internal/config"
	"github.com/pradiptac/smartgate/backend/internal/database"
	"github.com/pradiptac/smartgate/backend/internal/metrics"
	"github.com/pradiptac/smartgate/backend/internal/oidc"
	"github.com/pradiptac/smartgate/backend/internal/secrets"
	"github.com/pradiptac/smartgate/backend/internal/server"
	"github.com/pradiptac/smartgate/backend/internal/storage"
)

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	slog.SetDefault(log)
	if err := run(log); err != nil {
		log.Error("api stopped", "error", err)
		os.Exit(1)
	}
}

func run(log *slog.Logger) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	cfg, err := config.Load(config.API)
	if err != nil {
		return err
	}
	box, err := secrets.NewBox(cfg.EncryptionKeys, cfg.LookupKey)
	if err != nil {
		return err
	}
	tokens, err := auth.NewTokens(cfg.JWTKeys)
	if err != nil {
		return err
	}
	redisOptions, err := redis.ParseURL(cfg.RedisURL)
	if err != nil {
		return errors.New("GATEPASS_REDIS_URL is not valid")
	}
	redisOptions.DialTimeout, redisOptions.ReadTimeout = time.Second, 500*time.Millisecond
	redisOptions.DialerRetries, redisOptions.MaxRetries = 1, -1
	redisClient := redis.NewClient(redisOptions)
	defer redisClient.Close() //nolint:errcheck // The process is ending.
	db, err := database.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer db.Close()
	metrics.Registry.MustRegister(metrics.Pool{Stat: db.Stat})
	metrics.Serve(ctx, cfg.MetricsAddress, log)

	srv := &http.Server{
		Addr: cfg.ListenAddress,
		Handler: server.New(server.Dependencies{
			DB: db, Redis: redisClient, Box: box, Tokens: tokens, Store: storage.Open(cfg.Storage), Log: log, Now: time.Now,
			Companies: oidc.NewClient(cfg.MicrosoftLoginURL, time.Now), AdminWebURL: cfg.AdminWebURL, ReceptionWebURL: cfg.ReceptionWebURL,
			PhoneRegion: cfg.PhoneRegion, VisitorWebURL: cfg.VisitorWebURL, SecureCookies: cfg.SecureCookies,
			TrustedProxies: cfg.TrustedProxies, AllowedOrigins: cfg.AllowedOrigins, MinimumApps: cfg.MinimumApps,
		}),
		ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second,
		WriteTimeout: 30 * time.Second, IdleTimeout: 2 * time.Minute,
	}
	failed := make(chan error, 1)
	go func() { failed <- srv.ListenAndServe() }()
	log.Info("api listening", "address", cfg.ListenAddress, "environment", cfg.Environment)

	select {
	case err := <-failed:
		return fmt.Errorf("listen: %w", err)
	case <-ctx.Done():
	}
	shutdown, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	return srv.Shutdown(shutdown)
}

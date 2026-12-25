// Command worker sends notifications from the outbox.
package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/pradiptac/smartgate/backend/internal/config"
	"github.com/pradiptac/smartgate/backend/internal/database"
	"github.com/pradiptac/smartgate/backend/internal/notification"
	"github.com/pradiptac/smartgate/backend/internal/outbox"
	"github.com/pradiptac/smartgate/backend/internal/secrets"
)

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	slog.SetDefault(log)
	if err := run(log); err != nil {
		log.Error("worker stopped", "error", err)
		os.Exit(1)
	}
}

func run(log *slog.Logger) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	cfg, err := config.Load(config.Worker)
	if err != nil {
		return err
	}
	box, err := secrets.NewBox(cfg.EncryptionKeys, cfg.LookupKey)
	if err != nil {
		return err
	}
	db, err := database.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer db.Close()

	email := &notification.SMTP{
		Address: cfg.SMTPAddress, Username: cfg.SMTPUsername, Password: cfg.SMTPPassword, From: cfg.SMTPFrom,
		AllowPlaintext: cfg.Environment == config.Development,
	}
	service := &notification.Service{DB: db, Email: email, AdminWebURL: cfg.AdminWebURL}
	if cfg.SMSProvider == "mailbox" {
		service.SMS = &notification.MailboxSMS{SMTP: email}
	} else {
		log.Warn("no SMS provider is configured; text messages will not be sent")
	}
	worker := &outbox.Worker{DB: db, Box: box, Handlers: service.Handlers(), Log: log, Now: time.Now}
	log.Info("worker started", "environment", cfg.Environment)
	worker.Run(ctx)
	return nil
}

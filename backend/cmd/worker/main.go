// Command worker does the work in the outbox: it sends messages, and checks and deletes files.
package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/pradiptac/smartgate/backend/internal/config"
	"github.com/pradiptac/smartgate/backend/internal/database"
	"github.com/pradiptac/smartgate/backend/internal/document"
	"github.com/pradiptac/smartgate/backend/internal/malware"
	"github.com/pradiptac/smartgate/backend/internal/notification"
	"github.com/pradiptac/smartgate/backend/internal/outbox"
	"github.com/pradiptac/smartgate/backend/internal/secrets"
	"github.com/pradiptac/smartgate/backend/internal/storage"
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
	files := &document.Worker{DB: db, Box: box, Store: storage.Open(cfg.Storage), Log: log, Now: time.Now}
	if cfg.ClamAVAddress != "" {
		files.Scanner = &malware.ClamAV{Address: cfg.ClamAVAddress}
	} else {
		files.Scanner = malware.Development{}
		log.Warn("no malware scanner is configured; only the EICAR test file will be found")
	}
	// Two loops, so that a sign-in code never waits for a scan.
	var loops sync.WaitGroup
	for _, worker := range []*outbox.Worker{
		{DB: db, Box: box, Handlers: service.Handlers(), Log: log, Now: time.Now},
		{DB: db, Box: box, Handlers: files.Handlers(), Log: log, Now: time.Now, Timeout: document.HandlerTimeout},
	} {
		loops.Go(func() { worker.Run(ctx) })
	}
	log.Info("worker started", "environment", cfg.Environment)
	loops.Wait()
	return nil
}

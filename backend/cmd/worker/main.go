// Command worker does the work in the outbox: it sends messages, closes visits
// whose time has passed, checks and deletes files, prepares copies of all records and
// deletes the details of visitors whose retention period is over.
package main

import (
	"context"
	"log/slog"
	"maps"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/pradiptac/smartgate/backend/internal/booking"
	"github.com/pradiptac/smartgate/backend/internal/config"
	"github.com/pradiptac/smartgate/backend/internal/database"
	"github.com/pradiptac/smartgate/backend/internal/dataexport"
	"github.com/pradiptac/smartgate/backend/internal/document"
	"github.com/pradiptac/smartgate/backend/internal/malware"
	"github.com/pradiptac/smartgate/backend/internal/metrics"
	"github.com/pradiptac/smartgate/backend/internal/notification"
	"github.com/pradiptac/smartgate/backend/internal/outbox"
	"github.com/pradiptac/smartgate/backend/internal/pass"
	"github.com/pradiptac/smartgate/backend/internal/privacy"
	"github.com/pradiptac/smartgate/backend/internal/secrets"
	"github.com/pradiptac/smartgate/backend/internal/storage"
	"github.com/pradiptac/smartgate/backend/internal/visitor"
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
	metrics.Registry.MustRegister(metrics.Pool{Stat: db.Stat}, metrics.Queue{DB: db, Now: time.Now})
	metrics.Serve(ctx, cfg.MetricsAddress, log)

	email := &notification.SMTP{
		Address: cfg.SMTPAddress, Username: cfg.SMTPUsername, Password: cfg.SMTPPassword, From: cfg.SMTPFrom,
		AllowPlaintext: cfg.Environment == config.Development,
	}
	service := &notification.Service{
		DB: db, Email: email, AdminWebURL: cfg.AdminWebURL, VisitorWebURL: cfg.VisitorWebURL,
		Box: box, Visitors: &visitor.Service{DB: db, Box: box, Region: cfg.PhoneRegion, Now: time.Now}, Now: time.Now,
	}
	if cfg.SMSProvider == "mailbox" {
		service.SMS = &notification.MailboxSMS{SMTP: email}
	} else {
		log.Warn("no SMS provider is configured; text messages will not be sent")
	}
	if cfg.PushProvider == "expo" {
		service.Phones = &notification.ExpoPush{URL: notification.ExpoPushURL, AccessToken: cfg.ExpoToken, Client: &http.Client{Timeout: 15 * time.Second}}
	} else {
		log.Warn("no push provider is configured; phones will not be alerted")
	}
	files := &document.Worker{DB: db, Box: box, Store: storage.Open(cfg.Storage), Log: log, Now: time.Now}
	if cfg.ClamAVAddress != "" {
		files.Scanner = &malware.ClamAV{Address: cfg.ClamAVAddress}
	} else {
		files.Scanner = malware.Development{}
		log.Warn("no malware scanner is configured; only the EICAR test file will be found")
	}
	copies := &dataexport.Worker{DB: db, Box: box, Store: files.Store, Log: log, Now: time.Now}
	handlers := service.Handlers()
	maps.Copy(handlers, (&booking.Worker{DB: db, Box: box, Passes: &pass.Service{DB: db, Box: box, Now: time.Now}, Now: time.Now}).Handlers())
	// Separate loops, so that a sign-in code never waits for a scan and an alarm for nothing.
	// Several people hear of an emergency at once, even if a mail server is slow.
	alarm := &outbox.Worker{DB: db, Box: box, Handlers: service.AlarmHandlers(), Log: log, Now: time.Now}
	var loops sync.WaitGroup
	for _, worker := range []*outbox.Worker{
		{DB: db, Box: box, Handlers: handlers, Log: log, Now: time.Now},
		{DB: db, Box: box, Handlers: files.Handlers(), Log: log, Now: time.Now, Timeout: document.HandlerTimeout},
		{DB: db, Box: box, Handlers: copies.Handlers(), Log: log, Now: time.Now, Timeout: dataexport.HandlerTimeout},
		alarm, alarm, alarm, alarm,
	} {
		loops.Go(func() { worker.Run(ctx) })
	}
	old := &privacy.Sweeper{DB: db, Box: box, Log: log, Now: time.Now}
	loops.Go(func() { old.Run(ctx) })
	log.Info("worker started", "environment", cfg.Environment)
	loops.Wait()
	return nil
}

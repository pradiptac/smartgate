// Command migrate applies the database migrations. It is the only program that connects
// as the owner of the tables.
package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"

	_ "github.com/jackc/pgx/v5/stdlib" // Registers the driver.
	"github.com/pressly/goose/v3"
	"github.com/pressly/goose/v3/lock"

	"github.com/pradiptac/smartgate/backend/migrations"
)

func main() {
	if err := run(context.Background(), os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "migrate:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string) error {
	if len(args) != 1 || args[0] != "up" && args[0] != "down" && args[0] != "status" {
		return errors.New("usage: migrate up|down|status")
	}
	url := os.Getenv("GATEPASS_OWNER_DATABASE_URL")
	if url == "" {
		return errors.New("GATEPASS_OWNER_DATABASE_URL is not set")
	}
	db, err := sql.Open("pgx", url)
	if err != nil {
		return errors.New("GATEPASS_OWNER_DATABASE_URL is not valid")
	}
	defer db.Close() //nolint:errcheck // The process is ending.
	// Two deployments that start together must not migrate at the same time.
	locker, err := lock.NewPostgresSessionLocker()
	if err != nil {
		return err
	}
	provider, err := goose.NewProvider(goose.DialectPostgres, db, migrations.FS, goose.WithSessionLocker(locker))
	if err != nil {
		return err
	}
	var results []*goose.MigrationResult
	switch args[0] {
	case "up":
		results, err = provider.Up(ctx)
	case "down":
		var result *goose.MigrationResult
		result, err = provider.Down(ctx)
		results = append(results, result)
	case "status":
		statuses, err := provider.Status(ctx)
		for _, s := range statuses {
			fmt.Println(s.State, s.Source.Path)
		}
		return err
	}
	for _, result := range results {
		if result != nil {
			fmt.Println(result)
		}
	}
	return err
}

package migrations_test

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/pradiptac/smartgate/backend/internal/testkit"
	"github.com/pradiptac/smartgate/backend/migrations"
)

func TestMigrationsCanBeReversedAndReapplied(t *testing.T) {
	t.Parallel()
	d := testkit.NewDatabase(t)
	conn := stdlib.OpenDBFromPool(d.Owner)
	defer conn.Close() //nolint:errcheck // Test code.
	provider, err := goose.NewProvider(goose.DialectPostgres, conn, migrations.FS)
	testkit.Must(t, err)
	ctx := context.Background()
	_, err = provider.DownTo(ctx, 0)
	testkit.Must(t, err)
	var left int
	testkit.Must(t, d.Owner.QueryRow(ctx, "SELECT count(*) FROM pg_tables WHERE schemaname = 'public' AND tablename <> 'goose_db_version'").Scan(&left))
	if left != 0 {
		t.Errorf("%d tables remain after reversing everything", left)
	}
	_, err = provider.Up(ctx)
	testkit.Must(t, err)
}

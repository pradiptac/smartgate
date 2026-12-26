package database_test

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/pradiptac/smartgate/backend/internal/testkit"
)

//go:embed testdata/seed_tenant.sql
var seedSQL string

func seed(t *testing.T, owner *pgxpool.Pool, slugs ...string) []uuid.UUID {
	t.Helper()
	ctx := context.Background()
	_, err := owner.Exec(ctx, seedSQL)
	testkit.Must(t, err)
	ids := make([]uuid.UUID, len(slugs))
	for i, slug := range slugs {
		testkit.Must(t, owner.QueryRow(ctx, "SELECT seed_tenant($1)", slug).Scan(&ids[i]))
	}
	return ids
}

func tenantTables(t *testing.T, owner *pgxpool.Pool) []string {
	t.Helper()
	rows, err := owner.Query(context.Background(), `
		SELECT c.relname FROM pg_class c
		JOIN pg_attribute a ON a.attrelid = c.oid AND a.attname = 'tenant_id' AND NOT a.attisdropped
		WHERE c.relnamespace = 'public'::regnamespace AND c.relkind IN ('r', 'p') ORDER BY 1`)
	testkit.Must(t, err)
	tables, err := pgx.CollectRows(rows, pgx.RowTo[string])
	testkit.Must(t, err)
	if len(tables) < 60 {
		t.Fatalf("found only %d tenant tables", len(tables))
	}
	return tables
}

func code(err error) string {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.Code
	}
	return ""
}

const (
	insufficientPrivilege = "42501" // Also what a row-level security violation reports.
	uniqueViolation       = "23505"
	foreignKeyViolation   = "23503"
	checkViolation        = "23514"
	restrictViolation     = "23001"
)

// as runs statements in a transaction that is always rolled back.
func as(t *testing.T, pool *pgxpool.Pool, tenant uuid.UUID, fn func(pgx.Tx)) {
	t.Helper()
	ctx := context.Background()
	tx, err := pool.Begin(ctx)
	testkit.Must(t, err)
	defer tx.Rollback(ctx) //nolint:errcheck // Always rolled back.
	if tenant != uuid.Nil {
		_, err = tx.Exec(ctx, "SELECT set_config('app.tenant_id', $1, true)", tenant.String())
		testkit.Must(t, err)
	}
	fn(tx)
}

// try runs a statement in a savepoint, so that an error does not end the transaction.
func try(tx pgx.Tx, sql string, args ...any) (affected int64, err error) {
	ctx := context.Background()
	err = pgx.BeginFunc(ctx, tx, func(inner pgx.Tx) error {
		tag, err := inner.Exec(ctx, sql, args...)
		affected = tag.RowsAffected()
		return err
	})
	return affected, err
}

func TestTenantCannotReachAnotherTenantInAnyTable(t *testing.T) {
	t.Parallel()
	d := testkit.NewDatabase(t)
	ids := seed(t, d.Owner, "tenant-a", "tenant-b")
	a, b := ids[0], ids[1]
	ctx := context.Background()

	for name, pool := range map[string]*pgxpool.Pool{"api": d.AppPool, "worker": d.WorkPool} {
		for _, table := range tenantTables(t, d.Owner) {
			// The worker may see every outbox event. TestWorkerCrossesTenantsOnlyInOutbox covers it.
			if name == "worker" && table == "outbox_events" {
				continue
			}
			// The worker does not reach the secrets of company sign-in at all.
			if name == "worker" && table == "company_sign_in" {
				var reachable bool
				testkit.Must(t, d.Owner.QueryRow(ctx, "SELECT has_table_privilege('gatepass_worker', $1, 'SELECT, INSERT, UPDATE, DELETE')", table).Scan(&reachable))
				if reachable {
					t.Errorf("the worker has rights on %s", table)
				}
				continue
			}
			var ofA, ofB int
			testkit.Must(t, d.Owner.QueryRow(ctx, fmt.Sprintf(
				"SELECT count(*) FILTER (WHERE tenant_id = $1), count(*) FILTER (WHERE tenant_id = $2) FROM %s", table), a, b).Scan(&ofA, &ofB))
			if ofA == 0 || ofB == 0 {
				t.Errorf("%s has no rows to test with; add it to testdata/seed_tenant.sql", table)
				continue
			}

			as(t, pool, a, func(tx pgx.Tx) {
				var visible, foreign int
				testkit.Must(t, tx.QueryRow(ctx, fmt.Sprintf("SELECT count(*), count(*) FILTER (WHERE tenant_id <> $1) FROM %s", table), a).Scan(&visible, &foreign))
				if visible != ofA || foreign != 0 {
					t.Errorf("%s reads %s: sees %d rows, %d of them foreign; want %d and 0", name, table, visible, foreign, ofA)
				}
				if n, err := try(tx, fmt.Sprintf("UPDATE %s SET tenant_id = tenant_id WHERE tenant_id = $1", table), b); n != 0 || err != nil && code(err) != insufficientPrivilege {
					t.Errorf("%s updates %s of another tenant: %d rows, %v", name, table, n, err)
				}
				if n, err := try(tx, fmt.Sprintf("DELETE FROM %s WHERE tenant_id = $1", table), b); n != 0 || err != nil && code(err) != insufficientPrivilege {
					t.Errorf("%s deletes from %s of another tenant: %d rows, %v", name, table, n, err)
				}
				// Moving an own row to another tenant must fail too. Tables without the
				// UPDATE privilege report the same code.
				if _, err := try(tx, fmt.Sprintf("UPDATE %s SET tenant_id = $1 WHERE tenant_id = $2", table), b, a); code(err) != insufficientPrivilege {
					t.Errorf("%s moves a row of %s to another tenant: %v", name, table, err)
				}
				if _, err := try(tx, fmt.Sprintf("INSERT INTO %s (tenant_id) VALUES ($1)", table), b); code(err) != insufficientPrivilege {
					// NOT NULL is checked after row-level security, so 42501 comes first.
					t.Errorf("%s inserts into %s for another tenant: %v", name, table, err)
				}
			})

			as(t, pool, uuid.Nil, func(tx pgx.Tx) {
				var visible int
				testkit.Must(t, tx.QueryRow(ctx, "SELECT count(*) FROM "+table).Scan(&visible))
				if visible != 0 {
					t.Errorf("%s sees %d rows of %s without a tenant", name, visible, table)
				}
			})
		}
	}

	as(t, d.AppPool, a, func(tx pgx.Tx) {
		var slugs string
		testkit.Must(t, tx.QueryRow(ctx, "SELECT string_agg(slug, ',') FROM tenants").Scan(&slugs))
		if slugs != "tenant-a" {
			t.Errorf("tenants visible to tenant-a: %s", slugs)
		}
	})
}

func TestTenantSettingDoesNotOutliveItsTransaction(t *testing.T) {
	t.Parallel()
	d := testkit.NewDatabase(t)
	a := seed(t, d.Owner, "tenant-a")[0]
	ctx := context.Background()
	conn, err := d.AppPool.Acquire(ctx)
	testkit.Must(t, err)
	defer conn.Release()
	var n int
	testkit.Must(t, pgx.BeginFunc(ctx, conn, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT set_config('app.tenant_id', $1, true)", a.String()); err != nil {
			return err
		}
		return tx.QueryRow(ctx, "SELECT count(*) FROM visitors").Scan(&n)
	}))
	if n != 1 {
		t.Fatalf("saw %d visitors inside the transaction, want 1", n)
	}
	testkit.Must(t, conn.QueryRow(ctx, "SELECT count(*) FROM visitors").Scan(&n))
	if n != 0 {
		t.Fatalf("saw %d visitors on the same connection afterwards, want 0", n)
	}
}

func TestEveryTenantTableIsProtected(t *testing.T) {
	t.Parallel()
	d := testkit.NewDatabase(t)
	ctx := context.Background()
	for _, table := range tenantTables(t, d.Owner) {
		var enabled, notNull bool
		var policies int
		testkit.Must(t, d.Owner.QueryRow(ctx, `
			SELECT c.relrowsecurity, a.attnotnull,
			       (SELECT count(*) FROM pg_policies p WHERE p.tablename = c.relname AND p.policyname = 'tenant_isolation' AND p.cmd = 'ALL')
			FROM pg_class c JOIN pg_attribute a ON a.attrelid = c.oid AND a.attname = 'tenant_id'
			WHERE c.oid = $1::regclass`, table).Scan(&enabled, &notNull, &policies))
		if !enabled || !notNull || policies != 1 {
			t.Errorf("%s: RLS %v, tenant_id NOT NULL %v, tenant_isolation policies %d", table, enabled, notNull, policies)
		}
	}

	// A reference between tenant tables must include the tenant. Otherwise a row could
	// point at another tenant's row, because foreign keys ignore row-level security.
	rows, err := d.Owner.Query(ctx, `
		SELECT c.conrelid::regclass || '.' || c.conname FROM pg_constraint c
		JOIN pg_attribute target ON target.attrelid = c.confrelid AND target.attname = 'tenant_id'
		JOIN pg_attribute source ON source.attrelid = c.conrelid AND source.attname = 'tenant_id'
		WHERE c.contype = 'f' AND NOT source.attnum = ANY (c.conkey)`)
	testkit.Must(t, err)
	loose, err := pgx.CollectRows(rows, pgx.RowTo[string])
	testkit.Must(t, err)
	if len(loose) > 0 {
		t.Errorf("foreign keys without tenant_id: %s", strings.Join(loose, ", "))
	}
}

func TestRowCannotReferToAnotherTenant(t *testing.T) {
	t.Parallel()
	d := testkit.NewDatabase(t)
	ids := seed(t, d.Owner, "tenant-a", "tenant-b")
	// Even the owner, who bypasses row-level security, is stopped.
	_, err := d.Owner.Exec(context.Background(), `
		INSERT INTO buildings (tenant_id, location_id, name)
		SELECT $1, id, 'Stolen' FROM locations WHERE tenant_id = $2`, ids[0], ids[1])
	if code(err) != foreignKeyViolation {
		t.Fatalf("got %v, want a foreign key violation", err)
	}
}

func TestWorkerCrossesTenantsOnlyInOutbox(t *testing.T) {
	t.Parallel()
	d := testkit.NewDatabase(t)
	seed(t, d.Owner, "tenant-a", "tenant-b")
	as(t, d.WorkPool, uuid.Nil, func(tx pgx.Tx) {
		var n int
		testkit.Must(t, tx.QueryRow(context.Background(), "SELECT count(DISTINCT tenant_id) FROM outbox_events").Scan(&n))
		if n != 2 {
			t.Errorf("worker sees the outbox of %d tenants, want 2", n)
		}
	})
}

func TestPlatformRoleCannotReadVisitorData(t *testing.T) {
	t.Parallel()
	d := testkit.NewDatabase(t)
	ctx := context.Background()
	for _, table := range []string{
		"visitors", "visitor_contacts", "visitor_documents", "visitor_photos", "visitor_bookings",
		"visitor_passes", "gate_events", "visit_sessions", "audit_logs",
	} {
		var allowed bool
		testkit.Must(t, d.Owner.QueryRow(ctx, "SELECT has_table_privilege('gatepass_platform', $1, 'SELECT')", table).Scan(&allowed))
		if allowed {
			t.Errorf("platform role can read %s", table)
		}
	}
	for _, role := range []string{"gatepass_app", "gatepass_worker"} {
		for _, table := range []string{"platform_users", "platform_audit_logs", "resellers"} {
			var allowed bool
			testkit.Must(t, d.Owner.QueryRow(ctx, "SELECT has_table_privilege($1, $2, 'SELECT')", role, table).Scan(&allowed))
			if allowed {
				t.Errorf("%s can read %s", role, table)
			}
		}
	}
}

func TestHistoryIsAppendOnlyEvenForTheOwner(t *testing.T) {
	t.Parallel()
	d := testkit.NewDatabase(t)
	seed(t, d.Owner, "tenant-a")
	for _, table := range []string{"audit_logs", "gate_events"} {
		for _, sql := range []string{"DELETE FROM " + table, "UPDATE " + table + " SET metadata = '{}'"} {
			if table == "audit_logs" {
				sql = strings.Replace(sql, "metadata = '{}'", "action = 'forged'", 1)
			}
			if _, err := d.Owner.Exec(context.Background(), sql); code(err) != restrictViolation {
				t.Errorf("%s: got %v, want a rejection", sql, err)
			}
		}
	}
}

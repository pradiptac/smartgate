// Package database opens connection pools and runs tenant-scoped transactions.
package database

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/pradiptac/smartgate/backend/internal/database/db"
)

// DB runs work inside transactions. It has no method that runs a query without one, so
// a caller cannot forget to choose a tenant.
type DB struct {
	pool *pgxpool.Pool
}

// Open connects, and refuses a login that PostgreSQL would exempt from row-level
// security. A wrong connection string must not silently switch tenant isolation off.
func Open(ctx context.Context, url string) (*DB, error) {
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		// The error text can contain the password.
		return nil, errors.New("database URL is not valid")
	}
	cfg.ConnConfig.RuntimeParams["application_name"] = "gatepass"
	cfg.ConnConfig.RuntimeParams["timezone"] = "UTC"
	cfg.ConnConfig.RuntimeParams["statement_timeout"] = "15000"
	cfg.ConnConfig.RuntimeParams["idle_in_transaction_session_timeout"] = "30000"
	cfg.MaxConnLifetime = 30 * time.Minute

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("create pool: %w", err)
	}
	if err := refuseExemptRole(ctx, pool); err != nil {
		pool.Close()
		return nil, err
	}
	return &DB{pool: pool}, nil
}

func refuseExemptRole(ctx context.Context, pool *pgxpool.Pool) error {
	var exempt bool
	err := pool.QueryRow(ctx, `
		SELECT r.rolsuper OR r.rolbypassrls OR EXISTS (
			SELECT 1 FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
			WHERE n.nspname = 'public' AND c.relrowsecurity AND pg_has_role(c.relowner, 'USAGE'))
		FROM pg_roles r WHERE r.rolname = current_user`).Scan(&exempt)
	if err != nil {
		return fmt.Errorf("check database role: %w", err)
	}
	if exempt {
		return errors.New("this database login bypasses row-level security; use a login that is a member of a gatepass_ role")
	}
	return nil
}

// Close releases every connection.
func (d *DB) Close() { d.pool.Close() }

// Stat describes the open connections.
func (d *DB) Stat() *pgxpool.Stat { return d.pool.Stat() }

// Ping reports whether the database answers.
func (d *DB) Ping(ctx context.Context) error { return d.pool.Ping(ctx) }

// InTenant runs fn in a transaction that sees only one tenant. The setting is local to
// the transaction, so it cannot leak to the next user of the connection.
func (d *DB) InTenant(ctx context.Context, tenantID uuid.UUID, fn func(*db.Queries) error) error {
	if tenantID == uuid.Nil {
		return errors.New("no tenant given")
	}
	return pgx.BeginFunc(ctx, d.pool, func(tx pgx.Tx) error {
		if err := setTenant(ctx, tx, tenantID); err != nil {
			return err
		}
		return fn(db.New(tx))
	})
}

// AcrossTenants runs fn without a tenant. Row-level security then hides every tenant
// row, except those that a policy opens to the worker or platform role by name.
func (d *DB) AcrossTenants(ctx context.Context, fn func(*db.Queries) error) error {
	return pgx.BeginFunc(ctx, d.pool, func(tx pgx.Tx) error { return fn(db.New(tx)) })
}

// CreateTenant runs create, then rest inside the tenant it returned, in one transaction.
// Only the platform role can use it.
func (d *DB) CreateTenant(ctx context.Context, create func(*db.Queries) (uuid.UUID, error), rest func(*db.Queries, uuid.UUID) error) error {
	return pgx.BeginFunc(ctx, d.pool, func(tx pgx.Tx) error {
		queries := db.New(tx)
		id, err := create(queries)
		if err != nil {
			return err
		}
		if err := setTenant(ctx, tx, id); err != nil {
			return err
		}
		return rest(queries, id)
	})
}

func setTenant(ctx context.Context, tx pgx.Tx, id uuid.UUID) error {
	if _, err := tx.Exec(ctx, "SELECT set_config('app.tenant_id', $1, true)", id.String()); err != nil {
		return fmt.Errorf("set tenant: %w", err)
	}
	return nil
}

// Tenant is the little that may be known before anyone has signed in.
type Tenant struct {
	ID       uuid.UUID
	Name     string
	Status   string
	Timezone string
}

// ResolveTenant finds a tenant by slug. The second result is false if there is none.
func (d *DB) ResolveTenant(ctx context.Context, slug string) (Tenant, bool, error) {
	var t Tenant
	err := d.pool.QueryRow(ctx, "SELECT id, name, status, timezone FROM app.resolve_tenant($1)", slug).
		Scan(&t.ID, &t.Name, &t.Status, &t.Timezone)
	if errors.Is(err, pgx.ErrNoRows) {
		return Tenant{}, false, nil
	}
	if err != nil {
		return Tenant{}, false, fmt.Errorf("resolve tenant: %w", err)
	}
	return t, true, nil
}

// IsNotFound reports whether a query that expects one row found none.
func IsNotFound(err error) bool { return errors.Is(err, pgx.ErrNoRows) }

// IsCheckViolation reports whether a write broke the named rule, which can be a check
// constraint or a rule that a trigger enforces.
func IsCheckViolation(err error, constraint string) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23514" && pgErr.ConstraintName == constraint
}

// IsUniqueViolation reports whether a write broke the named unique constraint or index.
func IsUniqueViolation(err error, constraint string) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == constraint
}

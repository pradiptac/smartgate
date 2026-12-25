// Command provision sets up tenants and the bucket for files.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/user"
	"strings"

	"github.com/google/uuid"

	"github.com/pradiptac/smartgate/backend/internal/apperr"
	"github.com/pradiptac/smartgate/backend/internal/config"
	"github.com/pradiptac/smartgate/backend/internal/database"
	"github.com/pradiptac/smartgate/backend/internal/database/db"
	"github.com/pradiptac/smartgate/backend/internal/rbac"
	"github.com/pradiptac/smartgate/backend/internal/secrets"
	"github.com/pradiptac/smartgate/backend/internal/storage"
	"github.com/pradiptac/smartgate/backend/internal/tenant"
)

func main() {
	if err := run(context.Background(), os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "provision:", err)
		if known := new(apperr.Error); errors.As(err, &known) {
			fmt.Fprintln(os.Stderr, known.Message)
			for field, problem := range known.Fields {
				fmt.Fprintf(os.Stderr, "  %s: %s\n", field, problem)
			}
		}
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string) error {
	if len(args) == 0 || args[0] != "tenant" && args[0] != "demo" && args[0] != "storage" {
		return errors.New("usage: provision tenant [flags] | provision demo | provision storage")
	}
	if args[0] == "storage" {
		return prepareStorage(ctx)
	}
	cfg, err := config.Load(config.Provision)
	if err != nil {
		return err
	}
	box, err := secrets.NewBox(cfg.EncryptionKeys, cfg.LookupKey)
	if err != nil {
		return err
	}
	d, err := database.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer d.Close()

	actor := "unknown"
	if u, err := user.Current(); err == nil {
		actor = u.Username
	}
	if args[0] == "demo" {
		if cfg.Environment != config.Development {
			return errors.New("the demo tenant has known passwords and exists only in development")
		}
		return demo(ctx, d, box, actor)
	}

	flags := flag.NewFlagSet("tenant", flag.ContinueOnError)
	in := tenant.NewTenant{Actor: actor}
	flags.StringVar(&in.Slug, "slug", "", "organization ID used to sign in")
	flags.StringVar(&in.Name, "name", "", "organization name")
	flags.StringVar(&in.Timezone, "timezone", "Asia/Kolkata", "IANA time zone")
	flags.StringVar(&in.Mode, "mode", "saas", "saas or dedicated")
	flags.StringVar(&in.AdminName, "admin-name", "", "administrator's name")
	flags.StringVar(&in.AdminEmail, "admin-email", "", "administrator's email address")
	if err := flags.Parse(args[1:]); err != nil {
		return err
	}
	result, err := tenant.Provision(ctx, d, box, in, nil)
	if err != nil {
		return err
	}
	fmt.Printf("Created tenant %s (%s). An invitation will be sent to the administrator.\n", in.Slug, result.TenantID)
	return nil
}

func prepareStorage(ctx context.Context) error {
	cfg, err := config.Load(config.Storage)
	if err != nil {
		return err
	}
	if err := storage.Open(cfg.Storage).Prepare(ctx, cfg.UploadOrigins); err != nil {
		return err
	}
	fmt.Printf("The bucket %q is ready. Browsers may upload from: %s\n", cfg.Storage.Bucket, strings.Join(cfg.UploadOrigins, ", "))
	return nil
}

const demoPassword = "gatepass-demo-1"

// demo creates a tenant to develop against, with one person per role.
func demo(ctx context.Context, d *database.DB, box *secrets.Box, actor string) error {
	hash := secrets.HashPassword(demoPassword)
	people := []struct{ role, name, email string }{
		{rbac.RoleEmployee, "Asha Menon", "asha@demo.example"},
		{rbac.RoleHRAdmin, "Tara Joshi", "hr@demo.example"},
		{rbac.RoleReception, "Ravi Iyer", "reception@demo.example"},
		{rbac.RoleSecurity, "Imran Shaikh", "security@demo.example"},
		{rbac.RoleSecuritySupervisor, "Leela Das", "supervisor@demo.example"},
	}
	_, err := tenant.Provision(ctx, d, box, tenant.NewTenant{
		Slug: "demo", Name: "Demo Works", Timezone: "Asia/Kolkata", Mode: "saas",
		AdminName: "Demo Administrator", AdminEmail: "admin@demo.example", Actor: actor,
	}, func(q *db.Queries, p tenant.Provisioned) error {
		for _, person := range people {
			employeeID, err := q.InsertEmployee(ctx, db.InsertEmployeeParams{
				TenantID: p.TenantID, CompanyID: p.CompanyID, FullName: person.name, WorkEmail: &person.email, AcceptsVisitors: true,
			})
			if err != nil {
				return err
			}
			// Visitors find people by the location where they work.
			if err := q.InsertEmployeeLocations(ctx, db.InsertEmployeeLocationsParams{
				TenantID: p.TenantID, EmployeeID: employeeID, LocationIds: []uuid.UUID{p.LocationID},
			}); err != nil {
				return err
			}
			if err := addUser(ctx, q, p, person.name, person.email, hash, employeeID, person.role); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	fmt.Printf("Created the tenant \"demo\". Password for every account below: %s\n", demoPassword)
	for _, person := range people {
		fmt.Printf("  %-26s %s\n", person.email, person.role)
	}
	fmt.Println("The administrator, admin@demo.example, gets an invitation in the development mailbox.")
	return nil
}

func addUser(ctx context.Context, q *db.Queries, p tenant.Provisioned, name, email, hash string, employeeID uuid.UUID, role string) error {
	id, err := q.InsertUser(ctx, db.InsertUserParams{
		TenantID: p.TenantID, DisplayName: name, Status: "active", PasswordHash: &hash, EmployeeID: &employeeID,
	})
	if err != nil {
		return err
	}
	if err := q.InsertUserIdentity(ctx, db.InsertUserIdentityParams{TenantID: p.TenantID, UserID: id, IdentityType: "email", Value: email}); err != nil {
		return err
	}
	_, err = q.InsertUserRole(ctx, db.InsertUserRoleParams{TenantID: p.TenantID, UserID: id, RoleID: p.Roles[role], ScopeMode: "tenant"})
	return err
}

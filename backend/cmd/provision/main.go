// Command provision sets up tenants, plans, subscriptions and the bucket for files.
package main

import (
	"bytes"
	"context"
	_ "embed"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/user"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/pradiptac/smartgate/backend/internal/apperr"
	"github.com/pradiptac/smartgate/backend/internal/config"
	"github.com/pradiptac/smartgate/backend/internal/database"
	"github.com/pradiptac/smartgate/backend/internal/database/db"
	"github.com/pradiptac/smartgate/backend/internal/entitlement"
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
	commands := []string{"tenant", "plans", "subscription", "usage", "storage", "demo"}
	if len(args) == 0 || !slices.Contains(commands, args[0]) {
		return errors.New("usage: provision tenant [flags] | plans FILE | subscription [flags] | usage | storage | demo")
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

	switch args[0] {
	case "plans":
		return plans(ctx, d, actor, args[1:])
	case "subscription":
		return subscribe(ctx, d, actor, args[1:])
	case "usage":
		return entitlement.WriteUsage(ctx, d, os.Stdout, time.Now())
	}

	flags := flag.NewFlagSet("tenant", flag.ContinueOnError)
	in := tenant.NewTenant{Actor: actor}
	flags.StringVar(&in.Slug, "slug", "", "organization ID used to sign in")
	flags.StringVar(&in.Name, "name", "", "organization name")
	flags.StringVar(&in.Timezone, "timezone", "Asia/Kolkata", "IANA time zone")
	flags.StringVar(&in.Mode, "mode", "saas", "saas or dedicated")
	flags.StringVar(&in.AdminName, "admin-name", "", "administrator's name")
	flags.StringVar(&in.AdminEmail, "admin-email", "", "administrator's email address")
	plan := flags.String("plan", "", "plan of the subscription; needed for saas")
	trialDays := flags.Int("trial-days", 30, "days until the trial ends")
	ifMissing := flags.Bool("if-missing", false, "do nothing if the organization ID exists")
	if err := flags.Parse(args[1:]); err != nil {
		return err
	}
	// Without a subscription there are no limits, which must not happen by mistake.
	if in.Mode != "dedicated" && *plan == "" {
		return errors.New("choose a plan with -plan, or -mode dedicated for a customer with their own installation")
	}
	result, err := tenant.Provision(ctx, d, box, in, func(q *db.Queries, p tenant.Provisioned) error {
		if *plan == "" {
			return nil
		}
		return entitlement.Start(ctx, q, p.TenantID, entitlement.Change{
			Actor: actor, Plan: *plan, Status: "trialing", Until: time.Now().AddDate(0, 0, *trialDays), GraceDays: defaultGrace,
		}, time.Now())
	})
	if known := new(apperr.Error); *ifMissing && errors.As(err, &known) && known.Code == "SLUG_TAKEN" {
		fmt.Printf("The tenant %s exists. Nothing was changed.\n", in.Slug)
		return nil
	}
	if err != nil {
		return err
	}
	fmt.Printf("Created tenant %s (%s). An invitation will be sent to the administrator.\n", in.Slug, result.TenantID)
	return nil
}

const defaultGrace = 14

func plans(ctx context.Context, d *database.DB, actor string, args []string) error {
	if len(args) != 1 {
		return errors.New("usage: provision plans FILE, or - to read what is sent to it")
	}
	file := os.Stdin
	if args[0] != "-" {
		var err error
		if file, err = os.Open(args[0]); err != nil { //nolint:gosec // Operators name their own file.
			return err
		}
		defer file.Close() //nolint:errcheck // Only read from.
	}
	definitions, err := entitlement.ReadPlans(file)
	if err != nil {
		return err
	}
	if err := entitlement.SavePlans(ctx, d, actor, definitions); err != nil {
		return err
	}
	fmt.Printf("Saved %d plans.\n", len(definitions))
	return nil
}

func subscribe(ctx context.Context, d *database.DB, actor string, args []string) error {
	c := entitlement.Change{Actor: actor}
	flags := flag.NewFlagSet("subscription", flag.ContinueOnError)
	flags.StringVar(&c.Slug, "slug", "", "organization ID")
	flags.StringVar(&c.Plan, "plan", "", "code of the plan; empty keeps the one they have")
	flags.StringVar(&c.Status, "status", "active", "trialing, active, past_due, suspended or cancelled")
	flags.IntVar(&c.GraceDays, "grace-days", defaultGrace, "days after the end in which nothing changes")
	flags.Func("until", "last paid moment, as a day such as 2027-12-31; empty keeps the one they have", func(text string) (err error) {
		if c.Until, err = time.Parse(time.DateOnly, text); err == nil {
			c.Until = c.Until.AddDate(0, 0, 1) // The day itself is paid.
		}
		return err
	})
	flags.Func("set", "exception for this customer, such as max_gates=12 or max_employees=unlimited; can be repeated", func(text string) error {
		c.Exceptions = append(c.Exceptions, text)
		return nil
	})
	if err := flags.Parse(args); err != nil {
		return err
	}
	if err := entitlement.Subscribe(ctx, d, c, time.Now()); err != nil {
		return err
	}
	fmt.Printf("Saved the subscription of %s.\n", c.Slug)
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

// examplePlans have sample limits and no prices. Copy the file to define the real ones.
//
//go:embed plans.example.json
var examplePlans []byte

const demoPassword = "gatepass-demo-1"

// demo creates a tenant to develop against, with one person per role.
func demo(ctx context.Context, d *database.DB, box *secrets.Box, actor string) error {
	hash := secrets.HashPassword(demoPassword)
	definitions, err := entitlement.ReadPlans(bytes.NewReader(examplePlans))
	if err != nil {
		return err
	}
	if err := entitlement.SavePlans(ctx, d, actor, definitions); err != nil {
		return err
	}
	people := []struct{ role, name, email string }{
		{rbac.RoleEmployee, "Asha Menon", "asha@demo.example"},
		{rbac.RoleHRAdmin, "Tara Joshi", "hr@demo.example"},
		{rbac.RoleReception, "Ravi Iyer", "reception@demo.example"},
		{rbac.RoleSecurity, "Imran Shaikh", "security@demo.example"},
		{rbac.RoleSecuritySupervisor, "Leela Das", "supervisor@demo.example"},
	}
	_, err = tenant.Provision(ctx, d, box, tenant.NewTenant{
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
		return entitlement.Start(ctx, q, p.TenantID, entitlement.Change{
			Actor: actor, Plan: "business", Status: "active", Until: time.Now().AddDate(1, 0, 0), GraceDays: defaultGrace,
		}, time.Now())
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

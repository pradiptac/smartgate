package tenant_test

import (
	"context"
	"errors"
	"testing"

	"github.com/pradiptac/smartgate/backend/internal/apperr"
	"github.com/pradiptac/smartgate/backend/internal/database/db"
	"github.com/pradiptac/smartgate/backend/internal/rbac"
	"github.com/pradiptac/smartgate/backend/internal/tenant"
	"github.com/pradiptac/smartgate/backend/internal/testkit"
)

func valid() tenant.NewTenant {
	return tenant.NewTenant{Slug: "acme", Name: "Acme", Timezone: "Asia/Kolkata", Mode: "saas", AdminName: "Boss", AdminEmail: "Boss@Acme.example", Actor: "test"}
}

func TestProvision(t *testing.T) {
	t.Parallel()
	d, box := testkit.NewDatabase(t), testkit.Box(t)
	ctx := context.Background()
	result, err := tenant.Provision(ctx, d.Platform, box, valid(), nil)
	testkit.Must(t, err)
	if len(result.Roles) != len(rbac.SystemRoles) {
		t.Errorf("%d roles", len(result.Roles))
	}
	var email, status string
	var audited int
	testkit.Must(t, d.Owner.QueryRow(ctx, "SELECT i.value, u.status FROM users u JOIN user_identities i ON i.user_id = u.id").Scan(&email, &status))
	testkit.Must(t, d.Owner.QueryRow(ctx, "SELECT count(*) FROM platform_audit_logs WHERE action = 'tenant.created' AND actor = 'test'").Scan(&audited))
	if email != "boss@acme.example" || status != "invited" || audited != 1 {
		t.Errorf("administrator %s is %s, %d audit entries", email, status, audited)
	}

	_, err = tenant.Provision(ctx, d.Platform, box, valid(), nil)
	if known := new(apperr.Error); !errors.As(err, &known) || known.Code != "SLUG_TAKEN" {
		t.Errorf("same slug again: %v", err)
	}
}

func TestProvisionIsAllOrNothing(t *testing.T) {
	t.Parallel()
	d := testkit.NewDatabase(t)
	failure := errors.New("late failure")
	_, err := tenant.Provision(context.Background(), d.Platform, testkit.Box(t), valid(), func(*db.Queries, tenant.Provisioned) error { return failure })
	if !errors.Is(err, failure) {
		t.Fatalf("got %v", err)
	}
	var left int
	testkit.Must(t, d.Owner.QueryRow(context.Background(), "SELECT (SELECT count(*) FROM tenants) + (SELECT count(*) FROM outbox_events)").Scan(&left))
	if left != 0 {
		t.Errorf("%d rows left behind", left)
	}
}

func TestProvisionValidatesInput(t *testing.T) {
	t.Parallel()
	d := testkit.NewDatabase(t)
	for field, change := range map[string]func(*tenant.NewTenant){
		"slug":        func(n *tenant.NewTenant) { n.Slug = "Acme Ltd" },
		"name":        func(n *tenant.NewTenant) { n.Name = " " },
		"timezone":    func(n *tenant.NewTenant) { n.Timezone = "Mars/Base" },
		"admin_name":  func(n *tenant.NewTenant) { n.AdminName = "" },
		"admin_email": func(n *tenant.NewTenant) { n.AdminEmail = "boss" },
		"actor":       func(n *tenant.NewTenant) { n.Actor = "" },
	} {
		in := valid()
		change(&in)
		_, err := tenant.Provision(context.Background(), d.Platform, testkit.Box(t), in, nil)
		if known := new(apperr.Error); !errors.As(err, &known) || known.Fields[field] == "" {
			t.Errorf("%s: got %v", field, err)
		}
	}
}

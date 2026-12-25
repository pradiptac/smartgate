package rbac

import (
	"testing"

	"github.com/google/uuid"
)

func TestScopes(t *testing.T) {
	company, location, other, gate := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	atGate := Resource{CompanyID: company, LocationID: location, GateID: gate}
	atLocation := Resource{CompanyID: company, LocationID: location}
	scope := func(kind ScopeType, id uuid.UUID, within Resource) Grants {
		return Grants{{Permissions: []Permission{GateScan}, Scopes: []Scope{{Type: kind, ID: id, within: within}}}}
	}
	tenantWide := Grants{{TenantWide: true, Permissions: []Permission{GateScan}}}
	companyWide := scope(CompanyScope, company, Resource{CompanyID: company})
	locationWide := scope(LocationScope, location, atLocation)
	oneGate := scope(GateScope, gate, atGate)

	for name, test := range map[string]struct {
		grants Grants
		at     Resource
		want   bool
	}{
		"tenant-wide at a gate":            {tenantWide, atGate, true},
		"tenant-wide for the tenant":       {tenantWide, Resource{}, true},
		"company at its gate":              {companyWide, atGate, true},
		"location at its gate":             {locationWide, atGate, true},
		"location at another location":     {locationWide, Resource{CompanyID: company, LocationID: other}, false},
		"gate at itself":                   {oneGate, atGate, true},
		"gate at another gate":             {oneGate, Resource{CompanyID: company, LocationID: location, GateID: other}, false},
		"gate for its whole location":      {oneGate, atLocation, false},
		"restricted for the tenant":        {locationWide, Resource{}, false},
		"restricted without any scope":     {Grants{{Permissions: []Permission{GateScan}}}, atGate, false},
		"scope without an ID and resource": {scope(GateScope, uuid.Nil, Resource{}), Resource{}, false},
	} {
		if got := test.grants.Can(GateScan, test.at); got != test.want {
			t.Errorf("%s: got %v", name, got)
		}
	}
	if tenantWide.Can(GateManage, atGate) {
		t.Error("a permission that was not granted is allowed")
	}

	for name, test := range map[string]struct {
		actor, target Grants
		want          bool
	}{
		"tenant over gate":   {tenantWide, oneGate, true},
		"location over gate": {locationWide, oneGate, true},
		"gate over location": {oneGate, locationWide, false},
		"company over all":   {companyWide, tenantWide, false},
		"anyone over nobody": {nil, Grants{}, true},
		"other permission":   {tenantWide, Grants{{TenantWide: true, Permissions: []Permission{RoleManage}}}, false},
	} {
		if got := test.actor.Covers(test.target); got != test.want {
			t.Errorf("%s: got %v", name, got)
		}
	}
}

func TestSystemRolesFollowTheMatrix(t *testing.T) {
	has := func(role string, p Permission) bool {
		for _, r := range SystemRoles {
			if r.Key == role {
				return Grants{{TenantWide: true, Permissions: r.Permissions}}.Can(p, Resource{})
			}
		}
		t.Fatalf("no role %s", role)
		return false
	}
	for _, denied := range []struct {
		role string
		p    Permission
	}{
		{RoleSecurity, VisitorDocumentRead}, {RoleSecuritySupervisor, VisitorDocumentRead}, {RoleSecurity, DeviceManage},
		{RoleHRAdmin, VisitorDocumentRead}, {RoleHRAdmin, UserManage}, {RoleReception, BookingApproveOverride},
		{RoleReception, RoleManage}, {RoleEmployee, BookingRead}, {RoleEmployee, BookingApproveOverride},
		{RoleAuditor, VisitorDocumentRead}, {RoleAuditor, ReportExport},
	} {
		if has(denied.role, denied.p) {
			t.Errorf("%s must not have %s", denied.role, denied.p)
		}
	}
	for _, r := range SystemRoles {
		if r.Key != RoleAuditor {
			continue
		}
		for _, p := range r.Permissions {
			if len(p) < 5 || p[len(p)-5:] != ".read" {
				t.Errorf("the auditor can do more than read: %s", p)
			}
		}
	}
}

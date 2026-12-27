package server_test

import (
	"context"
	"net/http"
	"testing"

	"github.com/google/uuid"

	"github.com/pradiptac/smartgate/backend/internal/database/db"
	"github.com/pradiptac/smartgate/backend/internal/rbac"
	"github.com/pradiptac/smartgate/backend/internal/testkit"
)

func parseID(t *testing.T, text string) uuid.UUID {
	t.Helper()
	id, err := uuid.Parse(text)
	testkit.Must(t, err)
	return id
}

type assignment map[string]any

func tenantWide(role uuid.UUID) assignment { return assignment{"role_id": role, "tenant_wide": true} }

func scoped(role uuid.UUID, kind string, id uuid.UUID) assignment {
	return assignment{"role_id": role, "tenant_wide": false, "scopes": []map[string]any{{"type": kind, "id": id}}}
}

func setRoles(t *testing.T, e *testkit.Env, as testkit.Option, user uuid.UUID, roles ...assignment) *testkit.Response {
	t.Helper()
	if roles == nil {
		roles = []assignment{}
	}
	return e.Do(t, http.MethodPut, "/admin/users/"+user.String()+"/roles", map[string]any{"roles": roles}, as)
}

func TestPermissionCatalogueMatchesDatabase(t *testing.T) {
	t.Parallel()
	d := testkit.NewDatabase(t)
	rows, err := db.New(d.Owner).ListPermissions(context.Background())
	testkit.Must(t, err)
	inDatabase := map[rbac.Permission]bool{}
	for _, row := range rows {
		inDatabase[rbac.Permission(row.Key)] = true
	}
	for _, p := range rbac.All {
		if !inDatabase[p] {
			t.Errorf("%s is missing from the migrations", p)
		}
		delete(inDatabase, p)
	}
	for p := range inDatabase {
		t.Errorf("%s is missing from rbac.All", p)
	}
}

func TestEndpointsRequireTheirPermission(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	acme := e.NewTenant(t, "acme")
	asha, other := acme.NewUser(t, "asha", rbac.RoleEmployee), acme.NewUser(t, "other", "")
	as, id := testkit.Bearer(asha.Login(t).AccessToken), uuid.NewString()
	role := map[string]any{"name": "x", "permissions": []string{"gate.scan"}}
	for _, request := range []struct {
		method, path string
		body         any
	}{
		{http.MethodGet, "/admin/permissions", nil},
		{http.MethodGet, "/admin/roles", nil},
		{http.MethodPost, "/admin/roles", role},
		{http.MethodPut, "/admin/roles/" + id, role},
		{http.MethodDelete, "/admin/roles/" + id, nil},
		{http.MethodGet, "/admin/users", nil},
		{http.MethodGet, "/admin/users/" + id, nil},
		{http.MethodGet, "/admin/companies", nil},
		{http.MethodGet, "/admin/locations", nil},
		{http.MethodGet, "/admin/buildings", nil},
		{http.MethodGet, "/admin/floors", nil},
		{http.MethodGet, "/admin/departments", nil},
		{http.MethodPost, "/admin/companies", object{"name": "x"}},
		{http.MethodPost, "/admin/departments", object{"name": "x", "company_id": acme.CompanyID}},
		{http.MethodPut, "/admin/companies/" + acme.CompanyID.String(), object{"name": "x"}},
		{http.MethodGet, "/admin/employees", nil},
		{http.MethodPost, "/admin/employees", object{"company_id": acme.CompanyID, "full_name": "x", "accepts_visitors": true}},
		{http.MethodPost, "/admin/employees/import", testkit.CSV("full_name\nx")},
		{http.MethodPut, "/admin/employees/" + other.EmployeeID.String(), object{"company_id": acme.CompanyID, "full_name": "x", "accepts_visitors": true}},
		{http.MethodPut, "/admin/employees/" + other.EmployeeID.String() + "/status", object{"status": "inactive"}},
		{http.MethodPost, "/admin/employees/" + other.EmployeeID.String() + "/invite", nil},
		{http.MethodPut, "/admin/users/" + id + "/roles", map[string]any{"roles": []any{}}},
		{http.MethodGet, "/gate/gates", nil},
		{http.MethodPost, "/gate/scan/validate", object{"gate_id": acme.GateID, "direction": "entry", "qr_token": "x"}},
		{http.MethodGet, "/gate/current-inside", nil},
		{http.MethodGet, "/gate/emergency-register", nil},
		{http.MethodGet, "/gate/events", nil},
		{http.MethodGet, "/reception/dashboard", nil},
		{http.MethodGet, "/reception/dashboard/comparison", nil},
		{http.MethodGet, "/admin/restrictions", nil},
		{http.MethodPost, "/admin/restrictions", object{"visitor_id": id, "type": "blocked", "reason": "x"}},
		{http.MethodPost, "/admin/restrictions/" + id + "/lift", nil},
		{http.MethodPost, "/admin/users/" + id + "/suspend", nil},
		{http.MethodPost, "/admin/users/" + id + "/reactivate", nil},
		{http.MethodPost, "/admin/users/" + id + "/sign-out", nil},
		{http.MethodPost, "/admin/users/" + id + "/mfa/reset", nil},
		{http.MethodPost, "/admin/users/" + id + "/company-account/forget", nil},
		{http.MethodGet, "/admin/company-sign-in", nil},
		{http.MethodPut, "/admin/company-sign-in", microsoft("x")},
		{http.MethodDelete, "/admin/company-sign-in", nil},
		{http.MethodGet, "/admin/audit-logs", nil},
		{http.MethodGet, "/reception/visitors", nil},
		{http.MethodPost, "/reception/visitors", object{"full_name": "x"}},
		{http.MethodPost, "/reception/visitors/matches", object{"full_name": "x"}},
		{http.MethodGet, "/reception/visitors/" + id, nil},
		{http.MethodPut, "/reception/visitors/" + id, object{"full_name": "x"}},
		{http.MethodPut, "/reception/visitors/" + id + "/photo", testkit.JPEG("x")},
		{http.MethodPost, "/reception/visitors/" + id + "/contacts/email/verify", object{"verification_token": "x"}},
		{http.MethodGet, "/reception/visitors/" + id + "/documents", nil},
		{http.MethodPost, "/reception/visitors/" + id + "/documents", object{"document_type": "passport", "mime_type": "image/png", "file_size_bytes": 1}},
		{http.MethodGet, "/reception/documents/pending", nil},
		{http.MethodPost, "/reception/documents/" + id + "/complete", nil},
		{http.MethodPost, "/reception/documents/" + id + "/open", nil},
		{http.MethodPost, "/reception/documents/" + id + "/verify", nil},
		{http.MethodPost, "/reception/documents/" + id + "/reject", object{"reason": "x"}},
		{http.MethodGet, "/reception/visitor-policy", nil},
		{http.MethodPut, "/admin/visitor-policy", object{"contact_required": true, "document_retention_days": 1, "visitor_retention_days": 1}},
		{http.MethodGet, "/reception/bookings", nil},
		{http.MethodGet, "/reception/bookings/" + id, nil},
		{http.MethodPost, "/reception/bookings/" + id + "/approve", object{"request_id": id, "comment": "x"}},
		{http.MethodPost, "/reception/bookings/" + id + "/reject", object{"request_id": id, "comment": "x"}},
		{http.MethodPost, "/reception/bookings/" + id + "/cancel", object{"reason": "x"}},
		{http.MethodPost, "/reception/bookings/" + id + "/reschedule", object{"scheduled_start": "2030-01-01T10:00:00Z", "scheduled_end": "2030-01-01T11:00:00Z"}},
		{http.MethodGet, "/admin/booking-policy", nil},
		{http.MethodPut, "/admin/booking-policy", object{"booking_enabled": true, "approval_expiry_hours": 1, "privacy_notice": nil}},
		{http.MethodGet, "/reception/passes", nil},
		{http.MethodGet, "/reception/bookings/" + id + "/passes", nil},
		{http.MethodPost, "/reception/bookings/" + id + "/passes", object{"booking_visitor_id": id}},
		{http.MethodPost, "/reception/passes/" + id + "/revoke", object{"reason": "x"}},
		{http.MethodPost, "/reception/passes/" + id + "/print", object{"document": "card"}},
		{http.MethodGet, "/admin/pass-policy", nil},
		{http.MethodPut, "/admin/pass-policy", object{"early_entry_minutes": 0, "grace_minutes": 0, "late_minutes": 0}},
		{http.MethodGet, "/admin/pass-templates", nil},
		{http.MethodPost, "/admin/pass-templates", design("x", nil)},
		{http.MethodPost, "/admin/pass-templates/preview", layout(nil)},
		{http.MethodPut, "/admin/pass-templates/" + id, design("x", nil)},
		{http.MethodDelete, "/admin/pass-templates/" + id, nil},
		{http.MethodGet, "/admin/messages", nil},
		{http.MethodPost, "/admin/messages/" + id + "/retry", nil},
		{http.MethodGet, "/admin/message-wordings", nil},
		{http.MethodPut, "/admin/message-wordings/visitor.approved/email", object{"subject": "x", "text": "x"}},
		{http.MethodDelete, "/admin/message-wordings/visitor.approved/email", nil},
		{http.MethodGet, "/gate/emergency-alerts", nil},
		{http.MethodGet, "/gate/devices", nil},
		{http.MethodPost, "/gate/devices/register", map[string]any{"name": "x", "platform": "ios", "location_id": acme.LocationID}},
	} {
		e.Do(t, request.method, request.path, request.body).Want(401, "UNAUTHENTICATED")
		e.Do(t, request.method, request.path, request.body, as).Want(403, "FORBIDDEN")
	}
}

func TestRoleLifecycle(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	acme := e.NewTenant(t, "acme")
	admin := acme.NewUser(t, "boss", rbac.RoleTenantAdmin).SignIn(t)
	asha := acme.NewUser(t, "asha", rbac.RoleEmployee)

	var created struct{ ID uuid.UUID }
	e.Do(t, http.MethodPost, "/admin/roles", map[string]any{"name": "Night desk", "permissions": []string{"gate.scan", "gate.scan"}}, admin).Want(201, "").Decode(&created)
	e.Do(t, http.MethodPost, "/admin/roles", map[string]any{"name": "Bad", "permissions": []string{"root"}}, admin).Want(422, "INVALID_REQUEST")
	path := "/admin/roles/" + created.ID.String()

	session := asha.Login(t)
	setRoles(t, e, admin, asha.ID, tenantWide(created.ID)).Want(204, "")
	me(t, e, testkit.Bearer(session.AccessToken)).Want(401, "UNAUTHENTICATED")
	as := testkit.Bearer(asha.Login(t).AccessToken)

	// A change to the role itself applies to people who are signed in.
	e.Do(t, http.MethodPut, path, map[string]any{"name": "Night desk", "permissions": []string{"audit.read"}}, admin).Want(204, "")
	e.Do(t, http.MethodGet, "/admin/audit-logs", nil, as).Want(200, "")

	e.Do(t, http.MethodDelete, path, nil, admin).Want(409, "ROLE_IN_USE")
	setRoles(t, e, admin, asha.ID).Want(204, "")
	e.Do(t, http.MethodDelete, path, nil, admin).Want(204, "")
	e.Do(t, http.MethodDelete, path, nil, admin).Want(404, "NOT_FOUND")

	system := "/admin/roles/" + acme.Roles[rbac.RoleEmployee].String()
	e.Do(t, http.MethodPut, system, map[string]any{"name": "x", "permissions": []string{"gate.scan"}}, admin).Want(409, "SYSTEM_ROLE")
	e.Do(t, http.MethodDelete, system, nil, admin).Want(409, "SYSTEM_ROLE")
}

func TestRoleThatStartsToRequireMFAStopsCurrentSessions(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	acme := e.NewTenant(t, "acme")
	admin := acme.NewUser(t, "boss", rbac.RoleTenantAdmin).SignIn(t)
	asha := acme.NewUser(t, "asha", "")
	role := acme.NewRole(t, "auditor2", rbac.AuditRead)
	acme.Assign(t, asha, role)
	as := testkit.Bearer(asha.Login(t).AccessToken)
	e.Do(t, http.MethodGet, "/admin/audit-logs", nil, as).Want(200, "")
	e.Do(t, http.MethodPut, "/admin/roles/"+role.String(), map[string]any{"name": "a", "requires_mfa": true, "permissions": []string{"audit.read"}}, admin).Want(204, "")
	e.Do(t, http.MethodGet, "/admin/audit-logs", nil, as).Want(403, "MFA_REQUIRED")
}

func TestPrivilegesCannotBeEscalated(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	acme := e.NewTenant(t, "acme")
	manager := acme.NewUser(t, "manager", "")
	acme.Assign(t, manager, acme.NewRole(t, "manager", rbac.RoleManage, rbac.RoleRead, rbac.UserManage, rbac.GateScan))
	boss, asha := acme.NewUser(t, "boss", rbac.RoleTenantAdmin), acme.NewUser(t, "asha", "")
	powerful := acme.NewRole(t, "powerful", rbac.AuditRead)
	as := testkit.Bearer(manager.Login(t).AccessToken)

	// Creating, taking over or assigning a role with more than the manager holds.
	e.Do(t, http.MethodPost, "/admin/roles", map[string]any{"name": "x", "permissions": []string{"audit.read"}}, as).Want(403, "EXCEEDS_OWN_PERMISSIONS")
	e.Do(t, http.MethodPut, "/admin/roles/"+powerful.String(), map[string]any{"name": "x", "permissions": []string{"gate.scan"}}, as).Want(403, "EXCEEDS_OWN_PERMISSIONS")
	e.Do(t, http.MethodDelete, "/admin/roles/"+powerful.String(), nil, as).Want(403, "EXCEEDS_OWN_PERMISSIONS")
	setRoles(t, e, as, asha.ID, tenantWide(powerful)).Want(403, "EXCEEDS_OWN_PERMISSIONS")
	setRoles(t, e, as, asha.ID, scoped(powerful, "gate", acme.GateID)).Want(403, "EXCEEDS_OWN_PERMISSIONS")
	setRoles(t, e, as, manager.ID, tenantWide(acme.Roles[rbac.RoleTenantAdmin])).Want(409, "OWN_ACCOUNT")

	// Acting against somebody more powerful.
	for _, action := range []string{"suspend", "sign-out", "mfa/reset"} {
		e.Do(t, http.MethodPost, "/admin/users/"+boss.ID.String()+"/"+action, nil, as).Want(403, "EXCEEDS_OWN_PERMISSIONS")
		e.Do(t, http.MethodPost, "/admin/users/"+manager.ID.String()+"/"+action, nil, as).Want(409, "OWN_ACCOUNT")
	}
	setRoles(t, e, as, boss.ID).Want(403, "EXCEEDS_OWN_PERMISSIONS")

	// What the manager does hold can be passed on.
	e.Do(t, http.MethodPost, "/admin/roles", map[string]any{"name": "x", "permissions": []string{"gate.scan"}}, as).Want(201, "")
	setRoles(t, e, as, asha.ID, assignment{"role_id": powerful, "tenant_wide": false, "scopes": []any{}}).Want(422, "INVALID_REQUEST")
}

func TestSuspension(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	acme := e.NewTenant(t, "acme")
	admin := acme.NewUser(t, "boss", rbac.RoleTenantAdmin).SignIn(t)
	asha := acme.NewUser(t, "asha", rbac.RoleEmployee)
	session := asha.Login(t)
	path := "/admin/users/" + asha.ID.String()
	e.Do(t, http.MethodPost, path+"/suspend", nil, admin).Want(204, "")
	e.Do(t, http.MethodPost, path+"/suspend", nil, admin).Want(409, "INVALID_STATE")
	refresh(t, e, session.RefreshToken).Want(401, "UNAUTHENTICATED")
	e.Do(t, http.MethodPost, "/auth/login", loginBody("acme", asha.Email, testkit.Password)).Want(401, "INVALID_CREDENTIALS")
	e.Do(t, http.MethodPost, path+"/reactivate", nil, admin).Want(204, "")
	// The old session stays dead.
	me(t, e, testkit.Bearer(session.AccessToken)).Want(401, "UNAUTHENTICATED")
	asha.Login(t)
}

func TestLostSecondFactorCanBeReset(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	acme := e.NewTenant(t, "acme")
	admin, other := acme.NewUser(t, "boss", rbac.RoleTenantAdmin).SignIn(t), acme.NewUser(t, "other", rbac.RoleTenantAdmin)
	other.SignIn(t)
	e.Do(t, http.MethodPost, "/admin/users/"+other.ID.String()+"/mfa/reset", nil, admin).Want(204, "")
	if next := other.Login(t).Next; next != "mfa_enroll" {
		t.Fatalf("next %q", next)
	}
}

// An administrator with every permission tries to reach another tenant by ID.
func TestAnotherTenantLooksLikeNothing(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	acme, globex := e.NewTenant(t, "acme"), e.NewTenant(t, "globex")
	admin := acme.NewUser(t, "boss", rbac.RoleTenantAdmin).SignIn(t)
	asha := acme.NewUser(t, "asha", rbac.RoleEmployee)
	victim, victimRole := globex.NewUser(t, "victim", rbac.RoleEmployee), globex.NewRole(t, "custom", rbac.GateScan)

	for _, action := range []string{"suspend", "reactivate", "sign-out", "mfa/reset"} {
		e.Do(t, http.MethodPost, "/admin/users/"+victim.ID.String()+"/"+action, nil, admin).Want(404, "NOT_FOUND")
	}
	setRoles(t, e, admin, victim.ID).Want(404, "NOT_FOUND")
	e.Do(t, http.MethodPut, "/admin/roles/"+victimRole.String(), map[string]any{"name": "x", "permissions": []string{"gate.scan"}}, admin).Want(404, "NOT_FOUND")
	e.Do(t, http.MethodDelete, "/admin/roles/"+victimRole.String(), nil, admin).Want(404, "NOT_FOUND")
	setRoles(t, e, admin, asha.ID, tenantWide(victimRole)).Want(422, "INVALID_REQUEST")
	setRoles(t, e, admin, asha.ID, scoped(acme.Roles[rbac.RoleSecurity], "gate", globex.GateID)).Want(422, "INVALID_REQUEST")
	setRoles(t, e, admin, asha.ID, scoped(acme.Roles[rbac.RoleSecurity], "location", globex.LocationID)).Want(422, "INVALID_REQUEST")
	e.Do(t, http.MethodPost, "/gate/devices/register", map[string]any{"name": "x", "platform": "ios", "location_id": globex.LocationID}, admin).Want(422, "INVALID_REQUEST")

	var users struct {
		Items []struct {
			ID uuid.UUID `json:"id"`
		}
	}
	e.Do(t, http.MethodGet, "/admin/users", nil, admin).Want(200, "").Decode(&users)
	for _, user := range users.Items {
		if user.ID == victim.ID {
			t.Error("a user of another tenant is listed")
		}
	}
	victim.Login(t)
}

func TestAuditLogRecordsWhoDidWhat(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	acme := e.NewTenant(t, "acme")
	boss := acme.NewUser(t, "boss", rbac.RoleTenantAdmin)
	admin := boss.SignIn(t)
	asha := acme.NewUser(t, "asha", rbac.RoleEmployee)
	setRoles(t, e, admin, asha.ID, scoped(acme.Roles[rbac.RoleSecurity], "gate", acme.GateID)).Want(204, "")

	var page struct {
		Items []struct {
			ActorUserID *uuid.UUID `json:"actor_user_id"`
			ResourceID  *uuid.UUID `json:"resource_id"`
			RequestID   string     `json:"request_id"`
			After       []struct {
				Role   string
				Scopes []struct{ ID uuid.UUID }
			}
		}
	}
	e.Do(t, http.MethodGet, "/admin/audit-logs?action=user.roles_changed", nil, admin).Want(200, "").Decode(&page)
	if len(page.Items) != 1 {
		t.Fatalf("%d entries", len(page.Items))
	}
	entry := page.Items[0]
	if *entry.ActorUserID != boss.ID || *entry.ResourceID != asha.ID || entry.RequestID == "" ||
		entry.After[0].Role != rbac.RoleSecurity || entry.After[0].Scopes[0].ID != acme.GateID {
		t.Errorf("unexpected entry: %+v", entry)
	}
}

func TestListsArePaged(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	acme := e.NewTenant(t, "acme")
	admin := acme.NewUser(t, "boss", rbac.RoleTenantAdmin).SignIn(t)
	_, err := e.Owner.Exec(context.Background(), `
		INSERT INTO users (tenant_id, display_name) SELECT $1, 'Same name' FROM generate_series(1, 120)`, acme.TenantID)
	testkit.Must(t, err)
	_, err = e.Owner.Exec(context.Background(), `
		INSERT INTO audit_logs (tenant_id, actor_type, action, resource_type, created_at)
		SELECT $1, 'system', 'bulk', 'test', now() FROM generate_series(1, 120)`, acme.TenantID)
	testkit.Must(t, err)
	for path, want := range map[string]int{"/admin/users?search=same": 120, "/admin/audit-logs?action=bulk": 120} {
		seen, cursor := map[string]bool{}, ""
		for range 4 {
			var page struct {
				Items      []struct{ ID string }
				NextCursor *string `json:"next_cursor"`
			}
			e.Do(t, http.MethodGet, path+cursor, nil, admin).Want(200, "").Decode(&page)
			for _, item := range page.Items {
				if seen[item.ID] {
					t.Fatalf("%s: item repeated", path)
				}
				seen[item.ID] = true
			}
			if page.NextCursor == nil {
				break
			}
			cursor = "&cursor=" + *page.NextCursor
		}
		if len(seen) != want {
			t.Errorf("%s: %d items over all pages, want %d", path, len(seen), want)
		}
		e.Do(t, http.MethodGet, path+"&cursor=rubbish", nil, admin).Want(422, "INVALID_REQUEST")
	}
}

type registered struct {
	ID          uuid.UUID `json:"id"`
	DeviceToken string    `json:"device_token"`
}

func registerDevice(t *testing.T, e *testkit.Env, as testkit.Option, location uuid.UUID) registered {
	t.Helper()
	var device registered
	e.Do(t, http.MethodPost, "/gate/devices/register", map[string]any{"name": "Gate phone", "platform": "android", "location_id": location}, as).Want(201, "").Decode(&device)
	return device
}

func TestDeviceLifecycle(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	acme := e.NewTenant(t, "acme")
	guard := acme.NewUser(t, "guard", rbac.RoleSecurity, rbac.Scope{Type: rbac.GateScope, ID: acme.GateID})
	supervisor := testkit.Bearer(acme.NewUser(t, "lead", rbac.RoleSecuritySupervisor, rbac.Scope{Type: rbac.LocationScope, ID: acme.LocationID}).Login(t).AccessToken)
	guardSession := testkit.Bearer(guard.Login(t).AccessToken)

	device := registerDevice(t, e, guardSession, acme.LocationID)
	path := "/gate/devices/" + device.ID.String()
	gates := map[string]any{"gate_ids": []uuid.UUID{acme.GateID}}
	e.Do(t, http.MethodPost, path+"/approve", gates, guardSession).Want(403, "FORBIDDEN")
	e.Do(t, http.MethodPost, path+"/approve", map[string]any{"gate_ids": []uuid.UUID{uuid.New()}}, supervisor).Want(422, "INVALID_REQUEST")
	e.Do(t, http.MethodPost, path+"/approve", gates, supervisor).Want(204, "")

	status := func(as testkit.Option) string {
		var profile struct{ Device *struct{ Status string } }
		me(t, e, as).Want(200, "").Decode(&profile)
		if profile.Device == nil {
			return "none"
		}
		return profile.Device.Status
	}
	if got := status(guardSession); got != "active" {
		t.Errorf("device is %s", got)
	}

	login := loginBody("acme", guard.Email, testkit.Password)
	login["device_token"] = device.DeviceToken
	var next testkit.Session
	e.Do(t, http.MethodPost, "/auth/login", login).Want(200, "").Decode(&next)
	if got := status(testkit.Bearer(next.AccessToken)); got != "active" {
		t.Errorf("after signing in again the device is %s", got)
	}

	e.Do(t, http.MethodPost, path+"/revoke", nil, supervisor).Want(204, "")
	e.Do(t, http.MethodPost, path+"/revoke", nil, supervisor).Want(409, "INVALID_STATE")
	e.Do(t, http.MethodPost, path+"/approve", gates, supervisor).Want(409, "INVALID_STATE")
	me(t, e, guardSession).Want(401, "UNAUTHENTICATED")
	refresh(t, e, next.RefreshToken).Want(401, "UNAUTHENTICATED")
	e.Do(t, http.MethodPost, "/auth/login", login).Want(200, "").Decode(&next)
	if got := status(testkit.Bearer(next.AccessToken)); got != "none" {
		t.Errorf("a revoked device is accepted as %s", got)
	}
}

func TestSupervisorIsLimitedToOwnLocation(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	acme := e.NewTenant(t, "acme")
	owner := db.New(e.Owner)
	branch, err := owner.InsertLocation(context.Background(), db.InsertLocationParams{TenantID: acme.TenantID, CompanyID: acme.CompanyID, Name: "Branch", Timezone: "UTC"})
	testkit.Must(t, err)
	atBranch := rbac.Scope{Type: rbac.LocationScope, ID: branch}
	lead := testkit.Bearer(acme.NewUser(t, "lead", rbac.RoleSecuritySupervisor, atBranch).Login(t).AccessToken)
	guard := testkit.Bearer(acme.NewUser(t, "guard", rbac.RoleSecurity).Login(t).AccessToken)
	device := registerDevice(t, e, guard, acme.LocationID)

	e.Do(t, http.MethodPost, "/gate/devices/"+device.ID.String()+"/revoke", nil, lead).Want(403, "FORBIDDEN")
	e.Do(t, http.MethodPost, "/gate/devices/register", map[string]any{"name": "x", "platform": "ios", "location_id": acme.LocationID}, lead).Want(403, "FORBIDDEN")
	var list struct{ Items []struct{ ID uuid.UUID } }
	e.Do(t, http.MethodGet, "/gate/devices", nil, lead).Want(200, "").Decode(&list)
	if len(list.Items) != 0 {
		t.Errorf("sees %d devices of another location", len(list.Items))
	}

	// Work that covers the whole tenant is not open to somebody limited to one place.
	limited := acme.NewUser(t, "limited", "")
	acme.Assign(t, limited, acme.NewRole(t, "limited", rbac.AuditRead), atBranch)
	e.Do(t, http.MethodGet, "/admin/audit-logs", nil, testkit.Bearer(limited.Login(t).AccessToken)).Want(403, "FORBIDDEN")
}

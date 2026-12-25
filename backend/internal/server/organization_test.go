package server_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/pradiptac/smartgate/backend/internal/rbac"
	"github.com/pradiptac/smartgate/backend/internal/testkit"
)

// object is a JSON body.
type object map[string]any

// with returns a copy with some fields changed.
func (o object) with(changes object) object {
	merged := object{}
	for _, part := range []object{o, changes} {
		for name, value := range part {
			merged[name] = value
		}
	}
	return merged
}

func add(t *testing.T, e *testkit.Env, as testkit.Option, path string, body any) uuid.UUID {
	t.Helper()
	var created struct{ ID uuid.UUID }
	e.Do(t, http.MethodPost, path, body, as).Want(201, "").Decode(&created)
	return created.ID
}

func names(t *testing.T, e *testkit.Env, as testkit.Option, path string) string {
	t.Helper()
	var page struct {
		Items []struct {
			Name     string
			FullName string `json:"full_name"`
		}
	}
	e.Do(t, http.MethodGet, path, nil, as).Want(200, "").Decode(&page)
	all := []string{}
	for _, item := range page.Items {
		all = append(all, item.Name+item.FullName)
	}
	return strings.Join(all, ", ")
}

func expect(t *testing.T, what, got, want string) {
	t.Helper()
	if got != want {
		t.Errorf("%s: got %q, want %q", what, got, want)
	}
}

func TestOrganizationStructure(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	acme := e.NewTenant(t, "acme")
	as := acme.NewUser(t, "boss", rbac.RoleTenantAdmin).SignIn(t)

	company := add(t, e, as, "/admin/companies", object{"name": " Acme Labs ", "legal_name": "Acme Labs Private Limited"})
	e.Do(t, http.MethodPost, "/admin/companies", object{"name": "ACME LABS"}, as).Want(422, "INVALID_REQUEST")
	plant := object{"company_id": company, "name": "Plant", "code": "PL1", "timezone": "Asia/Kolkata", "address": object{"city": "Pune", "line2": " "}}
	location := add(t, e, as, "/admin/locations", plant)
	building := add(t, e, as, "/admin/buildings", object{"location_id": location, "name": "Block A"})
	floor := add(t, e, as, "/admin/floors", object{"building_id": building, "name": "Second floor", "level": 2})
	department := add(t, e, as, "/admin/departments", object{"company_id": company, "name": "Research", "code": "RND"})
	expect(t, "companies", names(t, e, as, "/admin/companies"), "Acme Labs, Tenant acme")

	for name, test := range map[string]struct {
		path string
		body object
	}{
		"blank name":           {"/admin/companies", object{"name": "  "}},
		"hidden characters":    {"/admin/companies", object{"name": "Acme\nLabs"}},
		"starts inactive":      {"/admin/companies", object{"name": "New", "status": "inactive"}},
		"unknown company":      {"/admin/locations", plant.with(object{"name": "Other", "code": nil, "company_id": uuid.New()})},
		"unknown time zone":    {"/admin/locations", plant.with(object{"name": "Other", "code": nil, "timezone": "Local"})},
		"code already in use":  {"/admin/locations", plant.with(object{"name": "Other", "code": "pl1"})},
		"level is impossible":  {"/admin/floors", object{"building_id": building, "name": "Attic", "level": 900}},
		"department name used": {"/admin/departments", object{"company_id": company, "name": "research"}},
	} {
		t.Run(name, func(t *testing.T) {
			e.Do(t, http.MethodPost, test.path, test.body, as).Want(422, "INVALID_REQUEST")
		})
	}

	// From the inside out, nothing closes before what it holds.
	put := func(path string, id uuid.UUID, body object) *testkit.Response {
		return e.Do(t, http.MethodPut, path+"/"+id.String(), body, as)
	}
	closed := object{"status": "inactive"}
	companyBody := object{"name": "Acme Labs"}
	buildingBody := object{"location_id": location, "name": "Block A"}
	floorBody := object{"building_id": building, "name": "Second floor", "level": 2}
	departmentBody := object{"company_id": company, "name": "Research"}
	put("/admin/companies", company, companyBody.with(closed)).Want(409, "IN_USE")
	put("/admin/locations", location, plant.with(closed)).Want(409, "IN_USE")
	put("/admin/buildings", building, buildingBody.with(closed)).Want(409, "IN_USE")
	put("/admin/floors", floor, floorBody.with(closed)).Want(204, "")
	put("/admin/buildings", building, buildingBody.with(closed)).Want(204, "")
	put("/admin/floors", floor, floorBody).Want(422, "INVALID_REQUEST")
	put("/admin/locations", location, plant.with(closed)).Want(204, "")
	put("/admin/departments", department, departmentBody.with(closed)).Want(204, "")
	put("/admin/companies", company, companyBody.with(closed)).Want(204, "")
	e.Do(t, http.MethodPost, "/admin/departments", object{"company_id": company, "name": "Sales"}, as).Want(422, "INVALID_REQUEST")
	put("/admin/companies", company, companyBody).Want(204, "")

	put("/admin/departments", department, departmentBody.with(object{"company_id": acme.CompanyID})).Want(422, "INVALID_REQUEST")
	put("/admin/departments", uuid.New(), departmentBody).Want(404, "NOT_FOUND")

	var log struct{ Items []struct{ Action string } }
	e.Do(t, http.MethodGet, "/admin/audit-logs?action=location.deactivated", nil, as).Want(200, "").Decode(&log)
	if len(log.Items) != 1 {
		t.Errorf("%d audit entries for the closed location, want 1", len(log.Items))
	}

	// Visitors see open locations and nothing else about the organization.
	e.Do(t, http.MethodGet, "/public/nobody/locations", nil).Want(404, "TENANT_NOT_FOUND")
	expect(t, "public locations", names(t, e, func(*http.Request) {}, "/public/acme/locations"), "Main office")
}

func TestGatesAndVisitTypes(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	acme, other := e.NewTenant(t, "acme"), e.NewTenant(t, "other")
	as := acme.NewUser(t, "boss", rbac.RoleTenantAdmin).SignIn(t)
	guard := acme.NewUser(t, "guard", rbac.RoleSecuritySupervisor).SignIn(t)

	side := object{"location_id": acme.LocationID, "name": "Side gate", "gate_type": "exit"}
	e.Do(t, http.MethodPost, "/admin/gates", side, guard).Want(403, "FORBIDDEN")
	e.Do(t, http.MethodPost, "/admin/gates", side.with(object{"gate_type": "window"}), as).Want(422, "INVALID_REQUEST")
	e.Do(t, http.MethodPost, "/admin/gates", side.with(object{"location_id": other.LocationID}), as).Want(422, "INVALID_REQUEST")
	gate := add(t, e, as, "/admin/gates", side)
	e.Do(t, http.MethodPost, "/admin/gates", side.with(object{"name": "SIDE GATE"}), as).Want(422, "INVALID_REQUEST")
	path := "/admin/gates/" + gate.String()
	e.Do(t, http.MethodPut, "/admin/gates/"+other.GateID.String(), side, as).Want(404, "NOT_FOUND")
	stations := func() string { return names(t, e, guard, "/gate/gates") }
	expect(t, "stations", stations(), "Main gate, Side gate")
	e.Do(t, http.MethodPut, path, side.with(object{"name": "Goods gate", "status": "inactive"}), as).Want(204, "")
	expect(t, "stations without the closed gate", stations(), "Main gate")
	expect(t, "all gates", names(t, e, as, "/admin/gates"), "Goods gate, Main gate")

	// Somebody who manages one location adds gates there and nowhere else.
	yard := add(t, e, as, "/admin/locations", object{"company_id": acme.CompanyID, "name": "Yard", "timezone": "UTC"})
	keeper := acme.NewUser(t, "keeper", rbac.RoleTenantAdmin, rbac.Scope{Type: rbac.LocationScope, ID: yard}).SignIn(t)
	e.Do(t, http.MethodPost, "/admin/gates", side, keeper).Want(403, "FORBIDDEN")
	add(t, e, keeper, "/admin/gates", side.with(object{"location_id": yard}))
	expect(t, "gates of the yard", names(t, e, keeper, "/admin/gates"), "Side gate")

	delivery := object{"name": "Delivery", "requires_document": false}
	e.Do(t, http.MethodPost, "/admin/visitor-categories", delivery, keeper).Want(403, "FORBIDDEN")
	e.Do(t, http.MethodPost, "/admin/visitor-categories", delivery, guard).Want(403, "FORBIDDEN")
	kind := add(t, e, as, "/admin/visitor-categories", delivery)
	e.Do(t, http.MethodPost, "/admin/visitor-categories", delivery.with(object{"name": "delivery"}), as).Want(422, "INVALID_REQUEST")
	public := func() string { return names(t, e, func(*http.Request) {}, "/public/acme/categories") }
	expect(t, "public types", public(), "Delivery")
	e.Do(t, http.MethodPut, "/admin/visitor-categories/"+kind.String(), delivery.with(object{"status": "inactive"}), as).Want(204, "")
	expect(t, "public types afterwards", public(), "")
	expect(t, "all types", names(t, e, keeper, "/admin/visitor-categories"), "Delivery")
	expect(t, "types of another tenant", names(t, e, other.NewUser(t, "boss", rbac.RoleTenantAdmin).SignIn(t), "/admin/visitor-categories"), "")

	// The log is searched by what was changed, by whom and when.
	count := func(query string) int {
		var log struct{ Items []struct{ Action string } }
		e.Do(t, http.MethodGet, "/admin/audit-logs?"+query, nil, as).Want(200, "").Decode(&log)
		return len(log.Items)
	}
	for query, want := range map[string]int{
		"resource_id=" + gate.String():                              2,
		"resource_type=visitor_category":                            2,
		"resource_id=" + uuid.NewString():                           0,
		"resource_id=" + gate.String() + "&action=gate.deactivated": 1,
		"resource_id=" + gate.String() + "&to=2020-01-01T00:00:00Z": 0,
	} {
		if got := count(query); got != want {
			t.Errorf("%s: %d entries, want %d", query, got, want)
		}
	}
	e.Do(t, http.MethodGet, "/admin/audit-logs?from=yesterday", nil, as).Want(422, "INVALID_REQUEST")
}

func TestOrganizationAccessFollowsScope(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	acme, other := e.NewTenant(t, "acme"), e.NewTenant(t, "other")
	admin := acme.NewUser(t, "boss", rbac.RoleTenantAdmin).SignIn(t)
	labs := add(t, e, admin, "/admin/companies", object{"name": "Labs"})
	lab := add(t, e, admin, "/admin/locations", object{"company_id": labs, "name": "Lab", "timezone": "UTC"})
	yard := add(t, e, admin, "/admin/locations", object{"company_id": labs, "name": "Yard", "timezone": "UTC"})
	add(t, e, admin, "/admin/buildings", object{"location_id": lab, "name": "Lab block"})
	add(t, e, admin, "/admin/buildings", object{"location_id": yard, "name": "Shed"})

	// A receptionist of one location sees it and its company.
	desk := acme.NewUser(t, "desk", rbac.RoleReception, rbac.Scope{Type: rbac.LocationScope, ID: lab}).SignIn(t)
	expect(t, "companies", names(t, e, desk, "/admin/companies"), "Labs")
	expect(t, "locations", names(t, e, desk, "/admin/locations"), "Lab")
	expect(t, "buildings", names(t, e, desk, "/admin/buildings"), "Lab block")
	e.Do(t, http.MethodPost, "/admin/buildings", object{"location_id": lab, "name": "Annex"}, desk).Want(403, "FORBIDDEN")

	// A manager of one company works inside it, and cannot add another.
	manager := acme.NewUser(t, "manager", "")
	acme.Assign(t, manager, acme.NewRole(t, "manager", rbac.OrganizationRead, rbac.OrganizationManage), rbac.Scope{Type: rbac.CompanyScope, ID: labs})
	as := manager.SignIn(t)
	add(t, e, as, "/admin/departments", object{"company_id": labs, "name": "Research"})
	e.Do(t, http.MethodPost, "/admin/departments", object{"company_id": acme.CompanyID, "name": "Research"}, as).Want(403, "FORBIDDEN")
	e.Do(t, http.MethodPost, "/admin/companies", object{"name": "Mine"}, as).Want(403, "FORBIDDEN")
	e.Do(t, http.MethodPut, "/admin/locations/"+acme.LocationID.String(), object{"company_id": acme.CompanyID, "name": "x", "timezone": "UTC"}, as).Want(403, "FORBIDDEN")

	// Another tenant's units do not exist.
	stranger := other.NewUser(t, "boss", rbac.RoleTenantAdmin).SignIn(t)
	expect(t, "other tenant", names(t, e, stranger, "/admin/companies"), "Tenant other")
	e.Do(t, http.MethodPut, "/admin/companies/"+labs.String(), object{"name": "Stolen"}, stranger).Want(404, "NOT_FOUND")
	e.Do(t, http.MethodPost, "/admin/departments", object{"company_id": labs, "name": "Spies"}, stranger).Want(422, "INVALID_REQUEST")
}

package server_test

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/pradiptac/smartgate/backend/internal/entitlement"
	"github.com/pradiptac/smartgate/backend/internal/rbac"
	"github.com/pradiptac/smartgate/backend/internal/testkit"
)

// subscribe gives acme a plan in which nothing is limited, except what the test names.
func (l *lobby) subscribe(t *testing.T, change entitlement.Change) {
	t.Helper()
	ctx := context.Background()
	testkit.Must(t, entitlement.SavePlans(ctx, l.Platform, "test", []entitlement.Definition{{
		Code: "test", Name: "Test plan", MonthlyPrice: "10", Currency: "INR", Entitlements: json.RawMessage(`{
			"max_employees": null, "max_locations": null, "max_gates": null, "max_operators": null, "monthly_visitors": null, "storage_gb": null,
			"advanced_reports": true, "custom_branding": true, "api_access": false, "hardware_integrations": false, "dedicated_deployment": false}`),
	}}))
	change.Actor, change.Slug, change.Plan = "test", "acme", "test"
	if change.Status == "" {
		change.Status = "active"
	}
	if change.Until.IsZero() {
		change.Until = l.Clock.Now().AddDate(1, 0, 0)
	}
	testkit.Must(t, entitlement.Subscribe(ctx, l.Platform, change, l.Clock.Now()))
}

func (l *lobby) subscription(t *testing.T) (o entitlement.Overview) {
	t.Helper()
	l.Do(t, http.MethodGet, "/admin/subscription", nil, l.boss).Want(200, "").Decode(&o)
	return o
}

func used(o entitlement.Overview, key entitlement.Key) entitlement.Limit {
	for _, l := range o.Limits {
		if l.Key == key {
			return l
		}
	}
	return entitlement.Limit{}
}

func (l *lobby) hire(t *testing.T, name string) *testkit.Response {
	t.Helper()
	return l.Do(t, http.MethodPost, "/admin/employees", object{
		"company_id": l.acme.CompanyID, "department_id": nil, "location_ids": []uuid.UUID{l.acme.LocationID}, "employee_code": nil,
		"full_name": name, "designation": nil, "work_email": name + "@acme.example", "work_mobile": nil, "accepts_visitors": true,
	}, l.boss)
}

func TestWithoutASubscriptionNothingIsLimited(t *testing.T) {
	t.Parallel()
	l := newLobby(t)
	o := l.subscription(t)
	if o.State != entitlement.Unlimited || o.Plan != nil || used(o, entitlement.Employees).Included != nil || !o.Features[0].Included {
		t.Errorf("%+v", o)
	}
	l.Do(t, http.MethodGet, "/admin/subscription", nil, l.front).Want(403, "FORBIDDEN")
}

func TestPlanLimitsPeopleAndPlaces(t *testing.T) {
	t.Parallel()
	c := newCheckpoint(t)
	now := used(c.subscription(t), entitlement.Employees).Used
	c.subscribe(t, entitlement.Change{Exceptions: []string{"max_employees=" + strconv.FormatInt(now+1, 10), "max_locations=1", "max_gates=2", "max_operators=4"}})

	// Two at once cannot both take the last place.
	answers := make([]int, 2)
	var both sync.WaitGroup
	for i, name := range []string{"anil", "binu"} {
		both.Go(func() { answers[i] = c.hire(t, name).Status })
	}
	both.Wait()
	if answers[0]+answers[1] != 201+409 {
		t.Errorf("two at once: %v", answers)
	}
	c.hire(t, "chitra").Want(409, "PLAN_LIMIT_REACHED")

	// Whoever leaves makes room, and cannot come back when it is taken.
	path := "/admin/employees/" + c.host.EmployeeID.String() + "/status"
	c.Do(t, http.MethodPut, path, object{"status": "inactive"}, c.boss).Want(204, "")
	c.hire(t, "chitra").Want(201, "")
	c.Do(t, http.MethodPut, path, object{"status": "active"}, c.boss).Want(409, "PLAN_LIMIT_REACHED")

	location := object{"name": "Annex", "company_id": c.acme.CompanyID, "timezone": "Asia/Kolkata", "code": nil, "address": nil}
	c.Do(t, http.MethodPost, "/admin/locations", location, c.boss).Want(409, "PLAN_LIMIT_REACHED")
	gate := func(name string) *testkit.Response {
		return c.Do(t, http.MethodPost, "/admin/gates", object{"name": name, "location_id": c.acme.LocationID, "gate_type": "both"}, c.boss)
	}
	var made struct{ ID uuid.UUID }
	gate("Back gate").Want(201, "").Decode(&made)
	gate("Side gate").Want(409, "PLAN_LIMIT_REACHED")
	change := object{"name": "Yard", "location_id": c.acme.LocationID, "gate_type": "both", "status": "inactive"}
	c.Do(t, http.MethodPut, "/admin/gates/"+made.ID.String(), change, c.boss).Want(204, "")
	gate("Side gate").Want(201, "")
	c.Do(t, http.MethodPut, "/admin/gates/"+made.ID.String(), change.with(object{"status": "active"}), c.boss).Want(409, "PLAN_LIMIT_REACHED")

	// The administrator, reception, the guard and the supervisor are the four.
	helper := c.acme.NewUser(t, "helper", rbac.RoleEmployee)
	role := c.acme.NewRole(t, "desk_help", rbac.VisitorCreate)
	roles := func(id uuid.UUID) *testkit.Response {
		return c.Do(t, http.MethodPut, "/admin/users/"+helper.ID.String()+"/roles", object{"roles": []object{{"role_id": id, "tenant_wide": true, "scopes": []object{}}}}, c.boss)
	}
	roles(role).Want(409, "PLAN_LIMIT_REACHED")
	reader := c.acme.NewRole(t, "reader", rbac.VisitorRead)
	roles(reader).Want(204, "")
	c.Do(t, http.MethodPut, "/admin/roles/"+reader.String(), object{"name": "Reader", "description": "", "requires_mfa": false, "permissions": []string{"gate.scan"}}, c.boss).Want(409, "PLAN_LIMIT_REACHED")

	// A smaller plan takes nothing away, and what there is can still be changed.
	c.subscribe(t, entitlement.Change{Exceptions: []string{"max_gates=1"}})
	c.Do(t, http.MethodPut, "/admin/gates/"+c.acme.GateID.String(), change.with(object{"name": "Front gate", "status": "active"}), c.boss).Want(204, "")
	if g := used(c.subscription(t), entitlement.Gates); g.Used != 2 || *g.Included != 1 || !g.Firm {
		t.Errorf("gates: %+v", g)
	}
}

func TestSubscriptionEnds(t *testing.T) {
	t.Parallel()
	c := newCheckpoint(t)
	// The first visit is within the paid time, and the second in the days of grace.
	c.subscribe(t, entitlement.Change{Until: c.Clock.Now().Add(100 * time.Hour), GraceDays: 3})
	_, token := c.expected(t)
	c.through(t, "entry", token).Want(200, "")
	_, second := c.expected(t)
	online := c.online(t, "late@example.com")
	state := func(want entitlement.State) {
		t.Helper()
		if o := c.subscription(t); o.State != want {
			t.Errorf("state %s, want %s", o.State, want)
		}
	}
	state(entitlement.Grace)
	_, err := c.Owner.Exec(context.Background(), `UPDATE subscriptions SET status = 'suspended'`)
	testkit.Must(t, err)
	state(entitlement.Ended)

	// Nothing new begins.
	c.submit(t, online).Want(403, "BOOKING_DISABLED")
	var config struct {
		Enabled bool `json:"booking_enabled"`
	}
	c.Do(t, http.MethodGet, "/public/acme/config", nil).Want(200, "").Decode(&config)
	if config.Enabled {
		t.Error("the booking page seems open")
	}
	c.hire(t, "dinesh").Want(403, "SUBSCRIPTION_ENDED")
	c.Do(t, http.MethodPost, "/admin/gates", object{"name": "New", "location_id": c.acme.LocationID, "gate_type": "both"}, c.boss).Want(403, "SUBSCRIPTION_ENDED")
	c.Do(t, http.MethodPost, "/employee/invitations", object{
		"location_id": c.acme.LocationID, "purpose": "Tea", "scheduled_start": c.Clock.Now().Add(time.Hour), "scheduled_end": c.Clock.Now().Add(2 * time.Hour),
		"visitor": object{"full_name": "Noor", "email": "noor@example.com"},
	}, c.asHost).Want(403, "SUBSCRIPTION_ENDED")

	// What was arranged goes on, everybody gets out, and every record stays.
	c.through(t, "entry", second).Want(200, "")
	c.through(t, "exit", token).Want(200, "")
	c.Do(t, http.MethodGet, "/gate/emergency-register?location_id="+c.acme.LocationID.String(), nil, c.lead).Want(200, "")
	expectCount(t, "register", len(c.report(t, c.boss, "visits"+c.days(5, 0)).Rows), 2)
	c.Do(t, http.MethodPost, "/admin/data-exports", nil, c.boss).Want(202, "")

	c.subscribe(t, entitlement.Change{})
	state(entitlement.Active)
	c.hire(t, "dinesh").Want(201, "")
}

func TestPlanWithoutExtras(t *testing.T) {
	t.Parallel()
	c := newCheckpoint(t)
	c.subscribe(t, entitlement.Change{Exceptions: []string{"advanced_reports=false", "custom_branding=false"}})
	today := c.days(0, 0)
	c.Do(t, http.MethodGet, "/admin/reports/by_gate"+today, nil, c.boss).Want(403, "NOT_IN_PLAN")
	c.export(t, c.boss, "by_employee"+today, "csv").Want(403, "NOT_IN_PLAN")
	c.report(t, c.boss, "visits"+today)
	var list struct{ Items []struct{ Key string } }
	c.Do(t, http.MethodGet, "/admin/reports", nil, c.boss).Want(200, "").Decode(&list)
	for _, item := range list.Items {
		if strings.HasPrefix(item.Key, "by_") {
			t.Errorf("%s is offered", item.Key)
		}
	}
	var designs struct{ Standard json.RawMessage }
	c.Do(t, http.MethodGet, "/admin/pass-templates", nil, c.boss).Want(200, "").Decode(&designs)
	c.Do(t, http.MethodPost, "/admin/pass-templates", object{"name": "Ours", "is_default": true, "layout": designs.Standard}, c.boss).Want(403, "NOT_IN_PLAN")
}

func TestVisitorsAreCountedAndNeverStopped(t *testing.T) {
	t.Parallel()
	c := newCheckpoint(t)
	c.subscribe(t, entitlement.Change{Exceptions: []string{"monthly_visitors=0", "storage_gb=0"}})
	_, token := c.expected(t)
	c.through(t, "entry", token).Want(200, "")
	c.through(t, "entry", token).Want(409, "PASS_ALREADY_USED")
	c.online(t, "more@example.com") // With a document.
	o := c.subscription(t)
	if v := used(o, entitlement.MonthlyVisitors); v.Used != 1 || *v.Included != 0 || v.Firm {
		t.Errorf("visitors: %+v", v)
	}
	if s := used(o, entitlement.StorageGB); s.Used == 0 || s.Firm {
		t.Errorf("storage: %+v", s)
	}
	var out bytes.Buffer
	c.Clock.Advance(31 * 24 * time.Hour)
	testkit.Must(t, entitlement.WriteUsage(context.Background(), c.Platform, &out, c.Clock.Now()))
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 2 || !strings.HasPrefix(lines[1], "acme\tTest plan\tactive\t") || !strings.HasSuffix(lines[1], "/0\t1") {
		t.Errorf("usage: %s", out.String())
	}
}

func TestDataExport(t *testing.T) {
	t.Parallel()
	c := newCheckpoint(t)
	_, err := c.Owner.Exec(context.Background(), `UPDATE employees SET full_name = '=ravi()' WHERE id = $1`, c.host.EmployeeID)
	testkit.Must(t, err)
	_, token := c.expected(t)
	c.through(t, "entry", token).Want(200, "")
	c.submit(t, c.online(t, "meera@example.com")).Want(201, "")
	_, err = c.Owner.Exec(context.Background(), `INSERT INTO consent_records (tenant_id, visitor_id, booking_id, purpose, notice_version, given_at)
		SELECT tenant_id, visitor_id, id, 'visit', '1', now() FROM visitor_bookings`)
	testkit.Must(t, err)
	other := c.NewTenant(t, "globex")
	stranger := c.Lasting(t, other.NewUser(t, "stranger", rbac.RoleTenantAdmin).SignIn(t))
	second := c.Lasting(t, c.acme.NewUser(t, "second", rbac.RoleTenantAdmin).SignIn(t))
	auditor := c.Lasting(t, c.acme.NewUser(t, "auditor", rbac.RoleAuditor).SignIn(t))

	c.Do(t, http.MethodPost, "/admin/data-exports", nil, auditor).Want(403, "FORBIDDEN")
	c.Do(t, http.MethodGet, "/admin/data-exports", nil, c.front).Want(403, "FORBIDDEN")
	var made struct{ ID uuid.UUID }
	c.Do(t, http.MethodPost, "/admin/data-exports", nil, c.boss).Want(202, "").Decode(&made)
	link := "/admin/data-exports/" + made.ID.String() + "/link"
	c.Do(t, http.MethodPost, link, nil, c.boss).Want(409, "EXPORT_NOT_READY")
	c.Do(t, http.MethodPost, "/admin/data-exports", nil, second).Want(409, "EXPORT_PENDING")
	expect(t, "the other administrator", titles(c.notices(t, second)), "A copy of all records was requested")
	c.work(t)
	expect(t, "whoever asked", titles(c.notices(t, c.boss)), "The copy of all records is ready")

	c.Do(t, http.MethodPost, link, nil, stranger).Want(404, "NOT_FOUND")
	var found struct{ URL string }
	c.Do(t, http.MethodPost, link, nil, c.boss).Want(200, "").Decode(&found)
	response, err := http.Get(found.URL) //nolint:noctx // A test.
	testkit.Must(t, err)
	defer response.Body.Close() //nolint:errcheck // A test.
	file, err := io.ReadAll(response.Body)
	testkit.Must(t, err)
	if d := response.Header.Get("Content-Disposition"); !strings.HasPrefix(d, "attachment; filename=gatepass-acme-") {
		t.Errorf("disposition %q", d)
	}
	archive, err := zip.NewReader(bytes.NewReader(file), int64(len(file)))
	testkit.Must(t, err)
	content := map[string][][]string{}
	for _, entry := range archive.File {
		body, err := entry.Open()
		testkit.Must(t, err)
		data, err := io.ReadAll(body)
		testkit.Must(t, err)
		if strings.HasSuffix(entry.Name, ".csv") {
			content[entry.Name], err = csv.NewReader(bytes.NewReader(bytes.TrimPrefix(data, []byte("\ufeff")))).ReadAll()
			testkit.Must(t, err)
		}
		for _, secret := range []string{"hash", "ciphertext", "object_key", "globex", "stranger", token} {
			if bytes.Contains(data, []byte(secret)) {
				t.Errorf("%s contains %q", entry.Name, secret)
			}
		}
	}
	cell := func(name string, row int, column string) string {
		t.Helper()
		rows := content[name+".csv"]
		if len(rows) <= row {
			t.Fatalf("%s has %d rows", name, len(rows))
		}
		for i, title := range rows[0] {
			if title == column {
				return rows[row][i]
			}
		}
		t.Fatalf("%s has no column %s: %v", name, column, rows[0])
		return ""
	}
	expect(t, "visitor", cell("visitors", 1, "full_name"), "Meera Nair")
	contacts := ""
	for _, row := range content["visitor_contacts.csv"] {
		contacts += strings.Join(row, " ") + "\n"
	}
	if !strings.Contains(contacts, " meera@example.com ") {
		t.Errorf("contacts %s", contacts)
	}
	if visited := cell("visits", 1, "booking_id"); visited != cell("bookings", 1, "id") && visited != cell("bookings", 2, "id") {
		t.Errorf("the visit belongs to no booking: %s", visited)
	}
	expect(t, "document", cell("documents", 1, "document_type"), "passport")
	for _, name := range []string{"companies", "locations", "gates", "employees", "accounts", "consents", "passes", "gate_events", "audit_log"} {
		cell(name, 1, "id")
	}
	names := ""
	for _, row := range content["employees.csv"] {
		names += row[4] + ";"
	}
	if !strings.Contains(names, "'=ravi();") {
		t.Errorf("a formula can run: %s", names)
	}

	// Copies are deleted after three days, and links do not outlive them.
	c.Clock.Advance(73 * time.Hour)
	c.Do(t, http.MethodPost, link, nil, c.boss).Want(409, "EXPORT_NOT_READY")
	c.work(t)
	var list struct {
		Items []struct {
			Status      string `json:"status"`
			RequestedBy string `json:"requested_by"`
		}
	}
	c.Do(t, http.MethodGet, "/admin/data-exports", nil, c.boss).Want(200, "").Decode(&list)
	if len(list.Items) != 1 || list.Items[0].Status != "deleted" || list.Items[0].RequestedBy != "boss" {
		t.Errorf("list %+v", list)
	}
	var log string
	testkit.Must(t, c.Owner.QueryRow(context.Background(), `SELECT string_agg(action, ',' ORDER BY action) FROM audit_logs WHERE resource_type = 'data_export'`).Scan(&log))
	expect(t, "audit log", log, "data_export.downloaded,data_export.requested")
}

func TestDataExportsAreRare(t *testing.T) {
	t.Parallel()
	l := newLobby(t)
	for range 3 {
		l.Do(t, http.MethodPost, "/admin/data-exports", nil, l.boss).Want(202, "")
		l.work(t)
	}
	l.Do(t, http.MethodPost, "/admin/data-exports", nil, l.boss).Want(429, "RATE_LIMITED")
}

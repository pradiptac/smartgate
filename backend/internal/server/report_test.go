package server_test

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/pradiptac/smartgate/backend/internal/rbac"
	"github.com/pradiptac/smartgate/backend/internal/testkit"
)

type reportView struct {
	Columns []struct {
		Key string `json:"key"`
	} `json:"columns"`
	Rows  [][]string `json:"rows"`
	Total int        `json:"total"`
}

// days is the filter for the days around now at the location.
func (l *lobby) days(before, after int) string {
	zone := time.FixedZone("IST", 5*3600+1800)
	now := l.Clock.Now().In(zone)
	return "?from=" + now.AddDate(0, 0, -before).Format(time.DateOnly) + "&to=" + now.AddDate(0, 0, after).Format(time.DateOnly)
}

func (l *lobby) report(t *testing.T, as testkit.Option, path string) (v reportView) {
	t.Helper()
	l.Do(t, http.MethodGet, "/admin/reports/"+path, nil, as).Want(200, "").Decode(&v)
	for _, row := range v.Rows {
		if len(row) != len(v.Columns) {
			t.Fatalf("%s has %d columns and a row of %d", path, len(v.Columns), len(row))
		}
	}
	return v
}

// column lists what stands in some columns, row by row.
func (v reportView) column(keys ...string) string {
	rows := []string{}
	for _, row := range v.Rows {
		cells := []string{}
		for i, c := range v.Columns {
			if slices.Contains(keys, c.Key) {
				cells = append(cells, row[i])
			}
		}
		rows = append(rows, strings.Join(cells, "|"))
	}
	return strings.Join(rows, "; ")
}

func expectCount(t *testing.T, what string, got, want int) {
	t.Helper()
	if got != want {
		t.Errorf("%s: %d, want %d", what, got, want)
	}
}

func (l *lobby) export(t *testing.T, as testkit.Option, path, format string) *testkit.Response {
	t.Helper()
	name, query, _ := strings.Cut(path, "?")
	return l.Do(t, http.MethodPost, "/admin/reports/"+name+"/export?"+query, object{"format": format}, as)
}

func TestReportsFollowAVisit(t *testing.T) {
	t.Parallel()
	c := newCheckpoint(t)
	missedVisit := c.arranged(t) // Nobody ever answers this one, and it is cancelled.
	c.Do(t, http.MethodPost, "/reception/bookings/"+missedVisit.id.String()+"/cancel", object{"reason": "Not needed"}, c.front).Want(204, "")
	_, token := c.expected(t)
	today := c.days(0, 0)
	at := c.Clock.Now().In(time.FixedZone("IST", 5*3600+1800)).Format("2006-01-02T15:04")

	expect(t, "before", c.report(t, c.front, "visits"+today).column("visitor"), "")
	c.through(t, "entry", token).Want(200, "")
	c.through(t, "entry", token).Want(409, "PASS_ALREADY_USED")
	expect(t, "register", c.report(t, c.front, "visits"+today).column("visitor", "host", "came", "status"), "Meera Nair|ravi|"+at+"|Inside")
	expect(t, "inside", c.report(t, c.front, "inside").column("visitor"), "Meera Nair")
	expect(t, "late", c.report(t, c.front, "late"+today).column("visitor"), "")

	// An hour is planned, and an hour more is allowed.
	c.Clock.Advance(2*time.Hour + 5*time.Minute)
	expect(t, "late", c.report(t, c.front, "late"+c.days(1, 0)).column("late", "went"), "|65")
	c.through(t, "exit", token).Want(200, "")
	c.Clock.Advance(time.Hour)
	expect(t, "late after leaving", c.report(t, c.front, "late"+c.days(1, 0)).column("late"), "65")
	expect(t, "inside after leaving", c.report(t, c.front, "inside").column("visitor"), "")
	expect(t, "register after leaving", c.report(t, c.front, "visits"+c.days(1, 0)).column("status"), "Left")
	expect(t, "without a booking", c.report(t, c.front, "walk_ins"+c.days(1, 0)).column("visitor"), "")

	days := c.days(1, 0)
	expect(t, "missed", c.report(t, c.front, "missed"+days).column("visitor", "status"), "Meera Nair|Cancelled")
	expect(t, "by employee", c.report(t, c.front, "by_employee"+days).column("name", "planned", "came", "cancelled", "open"), "ravi|2|1|1|0")
	expect(t, "by location", c.report(t, c.front, "by_location"+days).column("planned", "came"), "2|1")
	expect(t, "by department", c.report(t, c.front, "by_department"+days).column("planned", "came"), "2|1")
	expect(t, "by gate", c.report(t, c.lead, "by_gate"+days).column("entries", "exits", "exceptions", "refusals"), "1|1|0|1")
	expect(t, "events", c.report(t, c.lead, "gate_events"+days).column("what"), "Came in; Refused; Went out")
	expect(t, "refusals", c.report(t, c.lead, "refusals"+days).column("reason"), "This pass has already been used to come in. Each pass works for one entry.")
	expect(t, "exceptions", c.report(t, c.lead, "exceptions"+days).column("what"), "")
	// The database writes the time into the log, and it does not know the clock of the test.
	day := time.Now().UTC().Format(time.DateOnly)
	if log := c.report(t, c.boss, "audit?from="+day+"&to="+day).column("who", "action"); !strings.Contains(log, "front|booking.cancelled") {
		t.Errorf("audit log: %s", log)
	}

	// A day is a day at the location, whatever the clock of the server says.
	c.Clock.Advance(48 * time.Hour)
	expect(t, "two days later", c.report(t, c.front, "visits"+c.days(1, 0)).column("visitor"), "")
	expect(t, "somebody else's", c.report(t, c.front, "visits"+c.days(5, 0)+"&employee_id="+uuid.NewString()).column("visitor"), "")
	expect(t, "ravi's", c.report(t, c.front, "visits"+c.days(5, 0)+"&employee_id="+c.host.EmployeeID.String()).column("visitor"), "Meera Nair")
}

func TestDocumentsToCheck(t *testing.T) {
	t.Parallel()
	c := newCheckpoint(t)
	k := c.arranged(t)
	expect(t, "not approved", c.report(t, c.front, "documents").column("visitor"), "")
	c.approve(t, k.id)
	expect(t, "waiting", c.report(t, c.front, "documents").column("visitor", "status"), "Meera Nair|Not checked yet")
	c.identity(t, "verified")
	expect(t, "checked", c.report(t, c.front, "documents").column("visitor"), "")
}

func TestReportsShowWhatARoleCovers(t *testing.T) {
	t.Parallel()
	c := newCheckpoint(t)
	_, token := c.expected(t)
	c.through(t, "entry", token).Want(200, "")
	var company, elsewhere, department uuid.UUID
	testkit.Must(t, c.Owner.QueryRow(context.Background(), `SELECT company_id FROM locations WHERE id = $1`, c.acme.LocationID).Scan(&company))
	testkit.Must(t, c.Owner.QueryRow(context.Background(), `INSERT INTO locations (tenant_id, company_id, name, timezone) VALUES ($1, $2, 'Annex', 'Asia/Kolkata') RETURNING id`, c.acme.TenantID, company).Scan(&elsewhere))
	testkit.Must(t, c.Owner.QueryRow(context.Background(), `INSERT INTO departments (tenant_id, company_id, name) VALUES ($1, $2, 'Sales') RETURNING id`, c.acme.TenantID, company).Scan(&department))
	as := func(name, role string, scopes ...rbac.Scope) testkit.Option {
		return c.Lasting(t, c.acme.NewUser(t, name, role, scopes...).SignIn(t))
	}
	annex := as("annex", rbac.RoleReception, rbac.Scope{Type: rbac.LocationScope, ID: elsewhere})
	sales := as("sales", rbac.RoleHRAdmin, rbac.Scope{Type: rbac.DepartmentScope, ID: department})
	gate := as("gate", rbac.RoleSecuritySupervisor, rbac.Scope{Type: rbac.GateScope, ID: c.acme.GateID})
	auditor := as("auditor", rbac.RoleAuditor)
	other := c.Lasting(t, c.NewTenant(t, "other").NewUser(t, "boss", rbac.RoleTenantAdmin).SignIn(t))
	today := c.days(0, 0)
	for _, path := range []string{"visits" + today, "inside", "by_location" + today, "by_gate" + today, "gate_events" + today} {
		for name, who := range map[string]testkit.Option{"another location": annex, "another department": sales, "another organization": other} {
			if v := c.report(t, who, path); v.Total != 0 || len(v.Rows) != 0 {
				t.Errorf("%s sees %s: %v", name, path, v.Rows)
			}
		}
	}
	for _, path := range []string{"visits" + today, "by_gate" + today} {
		expectCount(t, "the gate sees "+path, len(c.report(t, gate, path).Rows), 1)
		expectCount(t, "the auditor sees "+path, len(c.report(t, auditor, path).Rows), 1)
	}
	_, err := c.Owner.Exec(context.Background(), `UPDATE employees SET department_id = $1 WHERE id = $2`, department, c.host.EmployeeID)
	testkit.Must(t, err)
	expect(t, "the department", c.report(t, sales, "visits"+today).column("visitor", "department"), "Meera Nair|Sales")

	// Nobody else reads reports, and the log needs more than that.
	c.Do(t, http.MethodGet, "/admin/reports", nil, c.guard).Want(403, "FORBIDDEN")
	c.Do(t, http.MethodGet, "/admin/reports/inside", nil, c.asHost).Want(403, "FORBIDDEN")
	c.Do(t, http.MethodGet, "/admin/reports/audit"+today, nil, c.front).Want(403, "FORBIDDEN")
	c.report(t, auditor, "audit"+today)
	list := func(who testkit.Option) string {
		return string(c.Do(t, http.MethodGet, "/admin/reports", nil, who).Want(200, "").Body)
	}
	if strings.Contains(list(c.front), `"audit"`) || !strings.Contains(list(auditor), `"audit"`) {
		t.Error("the list offers the audit log to the wrong people")
	}
}

func TestReportFilters(t *testing.T) {
	t.Parallel()
	l := newLobby(t)
	for _, bad := range []string{
		"visits", "visits?from=2027-01-01", "visits?from=2027-01-02&to=2027-01-01", "visits?from=2027-01-01&to=2027-04-03",
		"inside?from=2027-01-01", "by_location?from=2027-01-01&to=2027-01-02&employee_id=" + uuid.NewString(),
	} {
		l.Do(t, http.MethodGet, "/admin/reports/"+bad, nil, l.boss).Want(422, "INVALID_REQUEST")
	}
	l.report(t, l.boss, "visits?from=2027-01-01&to=2027-04-02") // 92 days.
	l.Do(t, http.MethodGet, "/admin/reports/inside?offset=100", nil, l.boss).Want(200, "")
}

func TestExports(t *testing.T) {
	t.Parallel()
	c := newCheckpoint(t)
	_, token := c.expected(t)
	c.through(t, "entry", token).Want(200, "")
	today := c.days(0, 0)
	for format, start := range map[string]string{"csv": "\ufeffVisitor,", "xlsx": "PK", "pdf": "%PDF-"} {
		file := c.export(t, c.boss, "visits"+today, format).Want(200, "")
		if !strings.HasPrefix(string(file.Body), start) {
			t.Errorf("%s starts with %q", format, file.Body[:min(20, len(file.Body))])
		}
		if name := file.Header.Get("Content-Disposition"); !strings.HasPrefix(name, `attachment; filename="visits-20`) || !strings.HasSuffix(name, "."+format+`"`) {
			t.Errorf("name: %s", name)
		}
		expect(t, "cache", file.Header.Get("Cache-Control"), "no-store")
	}
	if body := string(c.export(t, c.boss, "visits"+today+"&location_id="+c.acme.LocationID.String(), "csv").Want(200, "").Body); !strings.Contains(body, "Meera Nair") || strings.Contains(body, "98765") {
		t.Errorf("CSV: %s", body)
	}
	expectCount(t, "recorded", c.scalar(t, `SELECT count(*) FROM audit_logs WHERE action = 'report.exported' AND actor_user_id IS NOT NULL AND after_data ->> 'report' = 'visits' AND (after_data ->> 'rows')::int = 1 AND after_data ? 'from'`), 4)
	expectCount(t, "with the filter", c.scalar(t, `SELECT count(*) FROM audit_logs WHERE action = 'report.exported' AND after_data ->> 'location_id' = $1`, c.acme.LocationID.String()), 1)

	// Reading a report does not allow taking it out.
	auditor := c.Lasting(t, c.acme.NewUser(t, "auditor", rbac.RoleAuditor).SignIn(t))
	for _, who := range []testkit.Option{c.front, c.lead, auditor} {
		c.export(t, who, "visits"+today, "csv").Want(403, "FORBIDDEN")
	}

	// A file holds a limited number of rows. The refusal is no export.
	_, err := c.Owner.Exec(context.Background(), `INSERT INTO gate_events (tenant_id, event_type, direction, decision_code, gate_id, operator_user_id, occurred_at)
		SELECT $1, 'denied', 'entry', 'PASS_UNKNOWN', $2, $3, $4 FROM generate_series(1, 1001)`, c.acme.TenantID, c.acme.GateID, c.host.ID, c.Clock.Now())
	testkit.Must(t, err)
	c.export(t, c.boss, "refusals"+today, "pdf").Want(409, "REPORT_TOO_LARGE")
	expectCount(t, "lines", strings.Count(string(c.export(t, c.boss, "refusals"+today, "csv").Want(200, "").Body), "\r\n"), 1002)
	expectCount(t, "page", len(c.report(t, c.boss, "refusals"+today).Rows), 100)
	expectCount(t, "last page", len(c.report(t, c.boss, "refusals"+today+"&offset=1000").Rows), 1)
	expectCount(t, "recorded", c.scalar(t, `SELECT count(*) FROM audit_logs WHERE action = 'report.exported'`), 5)

	// Nor can somebody take out one file after the other.
	for range 14 {
		c.export(t, c.boss, "inside", "csv").Want(200, "")
	}
	c.export(t, c.boss, "inside", "csv").Want(429, "RATE_LIMITED")
}

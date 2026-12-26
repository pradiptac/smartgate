// Package report answers questions about a period: who came, who did not, and what
// happened at the gates. A report is a table. The same table goes to the screen and into files.
package report

import (
	"context"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/pradiptac/smartgate/backend/internal/database/db"
	"github.com/pradiptac/smartgate/backend/internal/gate"
	"github.com/pradiptac/smartgate/backend/internal/rbac"
)

// Kind is what a column holds.
type Kind string

// The kinds. A moment is a date and time as the clocks at the location show them.
const (
	Text   Kind = "text"
	Moment Kind = "moment"
	Number Kind = "number"
)

const momentFormat = "2006-01-02T15:04"

// Column describes a column. Width is its share of a printed page.
type Column struct {
	Key   string  `json:"key"`
	Label string  `json:"label"`
	Kind  Kind    `json:"kind"`
	Width float64 `json:"-"`
}

// Filter narrows a report. Each report supports some of these.
type Filter struct {
	From, To                                                time.Time
	LocationID, DepartmentID, EmployeeID, VisitorID, GateID *uuid.UUID
}

// Names of filters, as the API spells them.
const (
	byLocation   = "location_id"
	byDepartment = "department_id"
	byEmployee   = "employee_id"
	byVisitor    = "visitor_id"
	byGate       = "gate_id"
)

// question is what a query needs besides the filter.
type question struct {
	Filter
	tenant      uuid.UUID
	reach       rbac.Reach
	now         time.Time
	limit, skip int32
}

func (q question) from() pgtype.Date { return pgtype.Date{Time: q.From, Valid: true} }
func (q question) to() pgtype.Date   { return pgtype.Date{Time: q.To, Valid: true} }

type definition struct {
	Key         string   `json:"key"`
	Title       string   `json:"title"`
	Description string   `json:"description"`
	Dated       bool     `json:"dated"`
	Filters     []string `json:"filters"`
	columns     []Column
	// alsoNeeds is a permission for the whole organization, on top of the one for reports.
	alsoNeeds rbac.Permission
	// summary reports are part of larger plans. The records themselves are for everybody.
	summary bool
	rows    func(context.Context, *db.Queries, question) (rows [][]string, total int64, err error)
}

// table collects rows. Every row of a query carries the number of all rows.
type table struct {
	rows  [][]string
	total int64
}

func (t *table) add(total int64, cells ...string) {
	t.rows, t.total = append(t.rows, cells), total
}

func text(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

func moment(at pgtype.Timestamp) string {
	if !at.Valid {
		return ""
	}
	return at.Time.Format(momentFormat)
}

func number[N int32 | int64](n N) string { return strconv.FormatInt(int64(n), 10) }

var sources = map[string]string{"online": "Booked online", "invitation": "Invited", "reception": "Booked at the desk", "walk_in": "Without a booking"}

var visitStatus = map[string]string{"inside": "Inside", "checked_out": "Left", "exception_closed": "Left without a scan"}

var bookingStatus = map[string]string{"rejected": "Declined", "cancelled": "Cancelled", "expired": "Expired without an answer", "no_show": "Did not come"}

var reviews = map[string]string{"pending": "Not checked yet", "rejected": "Document rejected"}

var events = map[string]string{"entry": "Came in", "exit": "Went out"}

var (
	person = []Column{
		{"visitor", "Visitor", Text, 5}, {"organization", "From", Text, 4}, {"host", "Person to meet", Text, 4},
	}
	onVisits = []string{byLocation, byDepartment, byEmployee, byGate, byVisitor}
)

func columns(first []Column, more ...Column) []Column {
	return append(append([]Column{}, first...), more...)
}

// visits lists people who came in. The flags of the query choose which.
func visits(choose func(*db.ReportVisitsParams)) func(context.Context, *db.Queries, question) ([][]string, int64, error) {
	return func(ctx context.Context, q *db.Queries, w question) ([][]string, int64, error) {
		params := db.ReportVisitsParams{
			TenantID: w.tenant, Now: w.now, FromDay: w.from(), ToDay: w.to(), LocationID: w.LocationID, DepartmentID: w.DepartmentID,
			EmployeeID: w.EmployeeID, VisitorID: w.VisitorID, GateID: w.GateID, Everywhere: w.reach.Everywhere, InLocations: w.reach.Locations,
			InCompanies: w.reach.Companies, InDepartments: w.reach.Departments, InGates: w.reach.Gates, PageSize: w.limit, Skip: w.skip,
		}
		choose(&params)
		rows, err := q.ReportVisits(ctx, params)
		var t table
		for _, r := range rows {
			cells := []string{r.FullName, text(r.Organization), r.Host, text(r.Department), r.Location, r.Purpose}
			switch {
			case params.OnlyInside:
				cells = append(cells, r.PassNumber, moment(r.Came), r.CameBy, moment(r.Until))
			case params.OnlyLate:
				cells = append(cells, moment(r.Came), moment(r.Until), moment(r.Went), number(r.LateMinutes))
			default:
				cells = append(cells, sources[r.Source], r.PassNumber, moment(r.Came), r.CameBy, moment(r.Went), text(r.WentBy), visitStatus[r.Status], text(r.ClosedReason))
			}
			t.add(r.Total, cells...)
		}
		return t.rows, t.total, err
	}
}

var (
	atVisit = columns(person, Column{"department", "Department", Text, 3}, Column{"location", "Location", Text, 3}, Column{"purpose", "Purpose", Text, 4})
	came    = columns(atVisit, Column{"source", "Origin", Text, 3}, Column{"pass", "Pass", Text, 3.6}, Column{"came", "Came in", Moment, 3}, Column{"came_by", "Gate in", Text, 3},
		Column{"went", "Went out", Moment, 3}, Column{"went_by", "Gate out", Text, 3}, Column{"status", "Status", Text, 3}, Column{"reason", "Reason", Text, 4})
)

func missed(ctx context.Context, q *db.Queries, w question) ([][]string, int64, error) {
	rows, err := q.ReportMissed(ctx, db.ReportMissedParams{
		TenantID: w.tenant, FromDay: w.from(), ToDay: w.to(), LocationID: w.LocationID, DepartmentID: w.DepartmentID, EmployeeID: w.EmployeeID,
		VisitorID: w.VisitorID, Everywhere: w.reach.Everywhere, InLocations: w.reach.Locations, InCompanies: w.reach.Companies,
		InDepartments: w.reach.Departments, PageSize: w.limit, Skip: w.skip,
	})
	var t table
	for _, r := range rows {
		t.add(r.Total, r.FullName, text(r.Organization), r.Host, text(r.Department), r.Location, r.Purpose, moment(r.Planned), bookingStatus[r.Status])
	}
	return t.rows, t.total, err
}

func documents(ctx context.Context, q *db.Queries, w question) ([][]string, int64, error) {
	rows, err := q.ReportDocuments(ctx, db.ReportDocumentsParams{
		TenantID: w.tenant, Now: w.now, LocationID: w.LocationID, DepartmentID: w.DepartmentID, EmployeeID: w.EmployeeID, Everywhere: w.reach.Everywhere,
		InLocations: w.reach.Locations, InCompanies: w.reach.Companies, InDepartments: w.reach.Departments, PageSize: w.limit, Skip: w.skip,
	})
	var t table
	for _, r := range rows {
		t.add(r.Total, r.FullName, text(r.Organization), r.Host, r.Location, moment(r.Planned), reviews[r.Review])
	}
	return t.rows, t.total, err
}

// totals counts people by the unit of the visit.
func totals(unit string) func(context.Context, *db.Queries, question) ([][]string, int64, error) {
	return func(ctx context.Context, q *db.Queries, w question) ([][]string, int64, error) {
		rows, err := q.ReportTotals(ctx, db.ReportTotalsParams{
			TenantID: w.tenant, GroupBy: unit, FromDay: w.from(), ToDay: w.to(), LocationID: w.LocationID, DepartmentID: w.DepartmentID,
			Everywhere: w.reach.Everywhere, InLocations: w.reach.Locations, InCompanies: w.reach.Companies, InDepartments: w.reach.Departments,
			PageSize: w.limit, Skip: w.skip,
		})
		var t table
		for _, r := range rows {
			t.add(r.Total, r.Name, r.PartOf, number(r.Planned), number(r.Came), number(r.Missed), number(r.Cancelled), number(r.Declined), number(r.Open))
		}
		return t.rows, t.total, err
	}
}

func counted(unit, partOf string) []Column {
	return []Column{
		{"name", unit, Text, 6}, {"part_of", partOf, Text, 5}, {"planned", "People", Number, 2}, {"came", "Came", Number, 2}, {"missed", "Did not come", Number, 3},
		{"cancelled", "Cancelled", Number, 2}, {"declined", "Declined or expired", Number, 4}, {"open", "Still to come", Number, 3},
	}
}

func gateEvents(kind string) func(context.Context, *db.Queries, question) ([][]string, int64, error) {
	return func(ctx context.Context, q *db.Queries, w question) ([][]string, int64, error) {
		rows, err := q.ReportGateEvents(ctx, db.ReportGateEventsParams{
			TenantID: w.tenant, FromDay: w.from(), ToDay: w.to(), EventType: kind, LocationID: w.LocationID, GateID: w.GateID, Everywhere: w.reach.Everywhere,
			InGates: w.reach.Gates, InLocations: w.reach.Locations, InCompanies: w.reach.Companies, PageSize: w.limit, Skip: w.skip,
		})
		var t table
		for _, r := range rows {
			what, why := events[r.Direction], text(r.Reason)
			switch r.EventType {
			case "manual_exception":
				what += " without a scan"
			case "denied":
				what, why = "Refused", gate.Explain(r.DecisionCode)
			}
			t.add(r.Total, moment(r.At), what, text(r.FullName), text(r.PassNumber), r.Gate, r.Location, r.Operator, text(r.Device), why)
		}
		return t.rows, t.total, err
	}
}

func gateTotals(ctx context.Context, q *db.Queries, w question) ([][]string, int64, error) {
	rows, err := q.ReportGateTotals(ctx, db.ReportGateTotalsParams{
		TenantID: w.tenant, FromDay: w.from(), ToDay: w.to(), LocationID: w.LocationID, Everywhere: w.reach.Everywhere, InGates: w.reach.Gates,
		InLocations: w.reach.Locations, InCompanies: w.reach.Companies, PageSize: w.limit, Skip: w.skip,
	})
	var t table
	for _, r := range rows {
		t.add(r.Total, r.Gate, r.Location, number(r.Entries), number(r.Exits), number(r.Exceptions), number(r.Refusals))
	}
	return t.rows, t.total, err
}

func auditLog(ctx context.Context, q *db.Queries, w question) ([][]string, int64, error) {
	rows, err := q.ReportAudit(ctx, db.ReportAuditParams{TenantID: w.tenant, FromDay: w.from(), ToDay: w.to(), PageSize: w.limit, Skip: w.skip})
	var t table
	for _, r := range rows {
		who, id := text(r.Actor), ""
		if who == "" {
			who = map[string]string{"visitor": "Visitor", "system": "GatePass"}[r.ActorType]
		}
		if r.ResourceID != nil {
			id = r.ResourceID.String()
		}
		t.add(r.Total, moment(r.At), who, r.Action, strings.ReplaceAll(r.ResourceType, "_", " "), id, r.IpAddress)
	}
	return t.rows, t.total, err
}

var atGate = []Column{
	{"at", "Time", Moment, 3}, {"what", "What happened", Text, 4}, {"visitor", "Visitor", Text, 4}, {"pass", "Pass", Text, 3.6}, {"gate", "Gate", Text, 3},
	{"location", "Location", Text, 3}, {"operator", "Recorded by", Text, 3}, {"device", "Device", Text, 3}, {"reason", "Reason", Text, 6},
}

var definitions = []definition{
	{Key: "visits", Title: "Visitor register", Description: "Everybody who came in, with the time, the gate and the person to meet.",
		Dated: true, Filters: onVisits, columns: came, rows: visits(func(*db.ReportVisitsParams) {})},
	{Key: "inside", Title: "Inside now", Description: "Everybody who came in and has not left.",
		Filters: onVisits, columns: columns(atVisit, Column{"pass", "Pass", Text, 3.6}, Column{"came", "Came in", Moment, 3}, Column{"came_by", "Gate in", Text, 3}, Column{"until", "Planned end", Moment, 3}),
		rows: visits(func(p *db.ReportVisitsParams) { p.OnlyInside = true })},
	{Key: "walk_ins", Title: "Visitors without a booking", Description: "People who came to the desk without a booking and went in.",
		Dated: true, Filters: onVisits, columns: came, rows: visits(func(p *db.ReportVisitsParams) { p.OnlyWalkIn = true })},
	{Key: "late", Title: "Left late", Description: "People who stayed longer than your settings allow, or are still inside after that.",
		Dated: true, Filters: onVisits, columns: columns(atVisit, Column{"came", "Came in", Moment, 3}, Column{"until", "Planned end", Moment, 3}, Column{"went", "Went out", Moment, 3}, Column{"late", "Minutes late", Number, 2}),
		rows: visits(func(p *db.ReportVisitsParams) { p.OnlyLate = true })},
	{Key: "missed", Title: "Visits that did not happen", Description: "Declined, cancelled and expired visits, and people who did not come.",
		Dated: true, Filters: []string{byLocation, byDepartment, byEmployee, byVisitor}, rows: missed,
		columns: columns(atVisit, Column{"planned", "Planned", Moment, 3}, Column{"status", "Outcome", Text, 4})},
	{Key: "documents", Title: "Documents to check", Description: "People on approved visits whose identity is not verified.",
		Filters: []string{byLocation, byDepartment, byEmployee}, rows: documents,
		columns: columns(person, Column{"location", "Location", Text, 3}, Column{"planned", "Planned", Moment, 3}, Column{"status", "Identity", Text, 3})},
	{Key: "by_employee", summary: true, Title: "Visits by person to meet", Description: "How many people each employee expected, and how many came.",
		Dated: true, Filters: []string{byLocation, byDepartment}, columns: counted("Employee", "Department"), rows: totals("employee")},
	{Key: "by_department", summary: true, Title: "Visits by department", Description: "How many people each department expected, and how many came.",
		Dated: true, Filters: []string{byLocation}, columns: counted("Department", "Company"), rows: totals("department")},
	{Key: "by_location", summary: true, Title: "Visits by location", Description: "How many people each location expected, and how many came.",
		Dated: true, Filters: []string{byDepartment}, columns: counted("Location", "Company"), rows: totals("location")},
	{Key: "by_gate", summary: true, Title: "Traffic by gate", Description: "Entries, exits, exceptions and refusals at each gate.",
		Dated: true, Filters: []string{byLocation}, rows: gateTotals, columns: []Column{
			{"gate", "Gate", Text, 5}, {"location", "Location", Text, 5}, {"entries", "Came in", Number, 2}, {"exits", "Went out", Number, 2},
			{"exceptions", "Without a scan", Number, 3}, {"refusals", "Refused", Number, 2},
		}},
	{Key: "gate_events", Title: "Everything at the gates", Description: "Each entry, exit, exception and refusal.",
		Dated: true, Filters: []string{byLocation, byGate}, columns: atGate, rows: gateEvents("")},
	{Key: "exceptions", Title: "Without a scan", Description: "Entries and exits that a supervisor recorded by hand, with the reason.",
		Dated: true, Filters: []string{byLocation, byGate}, columns: atGate, rows: gateEvents("manual_exception")},
	{Key: "refusals", Title: "Refused at the gate", Description: "Everybody a gate refused, and why.",
		Dated: true, Filters: []string{byLocation, byGate}, columns: atGate, rows: gateEvents("denied")},
	{Key: "audit", Title: "Audit log", Description: "Every change, sign-in and download. Times are UTC.",
		Dated: true, Filters: []string{}, alsoNeeds: rbac.AuditRead, rows: auditLog, columns: []Column{
			{"at", "Time (UTC)", Moment, 3}, {"who", "Who", Text, 4}, {"action", "Action", Text, 5}, {"about", "About", Text, 3}, {"id", "ID", Text, 6}, {"address", "From address", Text, 3},
		}},
}

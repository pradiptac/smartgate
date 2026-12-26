package report

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/pradiptac/smartgate/backend/internal/apperr"
	"github.com/pradiptac/smartgate/backend/internal/audit"
	"github.com/pradiptac/smartgate/backend/internal/database"
	"github.com/pradiptac/smartgate/backend/internal/database/db"
	"github.com/pradiptac/smartgate/backend/internal/entitlement"
	"github.com/pradiptac/smartgate/backend/internal/httpx"
	"github.com/pradiptac/smartgate/backend/internal/ratelimit"
	"github.com/pradiptac/smartgate/backend/internal/rbac"
)

// Limits against taking out more than somebody needs.
const (
	pageSize = 100
	maxDays  = 92
	maxRows  = 10_000
	// maxDrawn is lower, because every letter in a PDF is drawn.
	maxDrawn = 1_000
)

var exports = ratelimit.Rule{Name: "report-export", Limit: 20, Window: time.Hour}

// Service holds what the endpoints need.
type Service struct {
	DB      *database.DB
	Limiter *ratelimit.Limiter
	Now     func() time.Time
}

// Routes serves staff.
func (s *Service) Routes(r chi.Router) {
	r.Method(http.MethodGet, "/admin/reports", httpx.Handler(s.list))
	r.Method(http.MethodGet, "/admin/reports/{report}", httpx.Handler(s.show))
	r.Method(http.MethodPost, "/admin/reports/{report}/export", httpx.Handler(s.export))
}

func (d definition) allowed(p *rbac.Principal) bool {
	return p.Grants.CanSomewhere(rbac.ReportRead) && (d.alsoNeeds == "" || p.Grants.Can(rbac.ReportRead, rbac.Resource{}) && p.Grants.Can(d.alsoNeeds, rbac.Resource{}))
}

func (s *Service) list(w http.ResponseWriter, r *http.Request) error {
	p := rbac.FromContext(r.Context())
	if !p.Grants.CanSomewhere(rbac.ReportRead) {
		return apperr.Forbidden
	}
	out := struct {
		Items   []definition `json:"items"`
		MaxDays int          `json:"max_days"`
	}{[]definition{}, maxDays}
	var plan entitlement.Plan
	if err := s.DB.InTenant(r.Context(), p.TenantID, func(q *db.Queries) (err error) {
		plan, err = entitlement.Load(r.Context(), q, p.TenantID, s.Now())
		return err
	}); err != nil {
		return err
	}
	for _, d := range definitions {
		if d.allowed(p) && (!d.summary || plan.Includes(entitlement.AdvancedReports)) {
			out.Items = append(out.Items, d)
		}
	}
	httpx.WriteJSON(w, http.StatusOK, out)
	return nil
}

// included stops a report that the plan of the organization does not have.
func (s *Service) included(ctx context.Context, q *db.Queries, p *rbac.Principal, d definition) error {
	if !d.summary {
		return nil
	}
	return entitlement.Need(ctx, q, p.TenantID, s.Now(), entitlement.AdvancedReports)
}

// find returns the report of a request with its filter.
func find(r *http.Request) (d definition, f Filter, err error) {
	at := slices.IndexFunc(definitions, func(d definition) bool { return d.Key == chi.URLParam(r, "report") })
	if at < 0 {
		return d, f, apperr.NotFound
	}
	d = definitions[at]
	if !d.allowed(rbac.FromContext(r.Context())) {
		return d, f, apperr.Forbidden
	}
	f, err = d.read(r.URL.Query())
	return d, f, err
}

func (d definition) read(query url.Values) (Filter, error) {
	var f Filter
	problems := apperr.Problems{}
	for name, into := range map[string]**uuid.UUID{
		byLocation: &f.LocationID, byDepartment: &f.DepartmentID, byEmployee: &f.EmployeeID, byVisitor: &f.VisitorID, byGate: &f.GateID,
	} {
		if text := query.Get(name); text != "" {
			id, err := uuid.Parse(text)
			problems.Check(err == nil, name, "This is not a valid ID.")
			// A filter that is silently left out would make a report say something else.
			problems.Check(slices.Contains(d.Filters, name), name, "This report has no such filter.")
			*into = &id
		}
	}
	for name, into := range map[string]*time.Time{"from": &f.From, "to": &f.To} {
		text := query.Get(name)
		if !d.Dated {
			problems.Check(text == "", name, "This report has no such filter.")
			continue
		}
		day, err := time.Parse(time.DateOnly, text)
		problems.Check(err == nil, name, "Choose a day.")
		*into = day
	}
	if len(problems) == 0 && d.Dated {
		problems.Check(!f.To.Before(f.From), "to", "Choose a day that is not before the first.")
		problems.Check(f.To.Sub(f.From) < maxDays*24*time.Hour, "to", fmt.Sprintf("A report covers up to %d days.", maxDays))
	}
	return f, problems.Err()
}

type view struct {
	Title       string     `json:"title"`
	Columns     []Column   `json:"columns"`
	Rows        [][]string `json:"rows"`
	Total       int64      `json:"total"`
	GeneratedAt time.Time  `json:"generated_at"`
}

func (s *Service) show(w http.ResponseWriter, r *http.Request) error {
	d, f, err := find(r)
	if err != nil {
		return err
	}
	skip := 0
	if text := r.URL.Query().Get("offset"); text != "" {
		if skip, err = strconv.Atoi(text); err != nil || skip < 0 || skip > maxRows {
			return apperr.Problems{"offset": "Use a number from 0 to 10000."}.Err()
		}
	}
	p := rbac.FromContext(r.Context())
	out := view{Title: d.Title, Columns: d.columns, Rows: [][]string{}, GeneratedAt: s.Now()}
	if err := s.DB.InTenant(r.Context(), p.TenantID, func(q *db.Queries) error {
		if err := s.included(r.Context(), q, p, d); err != nil {
			return err
		}
		rows, total, err := d.rows(r.Context(), q, question{f, p.TenantID, p.Grants.Reach(rbac.ReportRead), out.GeneratedAt, pageSize, int32(skip)}) //nolint:gosec // Checked above.
		out.Rows, out.Total = append(out.Rows, rows...), total
		return err
	}); err != nil {
		return fmt.Errorf("report %s: %w", d.Key, err)
	}
	httpx.WriteJSON(w, http.StatusOK, out)
	return nil
}

var formats = map[string]string{
	"csv": "text/csv; charset=utf-8", "xlsx": "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", "pdf": "application/pdf",
}

// export answers with a file. It is made for this answer and kept nowhere, so there is no link
// to it that somebody could find later. The audit log says who took out what.
func (s *Service) export(w http.ResponseWriter, r *http.Request) error {
	p := rbac.FromContext(r.Context())
	if !p.Grants.CanSomewhere(rbac.ReportExport) {
		return apperr.Forbidden
	}
	d, f, err := find(r)
	if err != nil {
		return err
	}
	if d.alsoNeeds != "" && !p.Grants.Can(rbac.ReportExport, rbac.Resource{}) {
		return apperr.Forbidden
	}
	var in struct {
		Format string `json:"format"`
	}
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	mime, known := formats[in.Format]
	if !known {
		return apperr.Problems{"format": "Choose CSV, Excel or PDF."}.Err()
	}
	if err := s.Limiter.Check(r.Context(), exports, p.UserID.String()); err != nil {
		return err
	}
	out, err := s.collect(r.Context(), p, d, f, in.Format)
	if err != nil {
		return err
	}
	var file []byte
	switch in.Format {
	case "csv":
		file, err = out.csv()
	case "xlsx":
		file, err = out.xlsx()
	default:
		file = out.pdf()
	}
	if err != nil {
		return fmt.Errorf("write report file: %w", err)
	}
	name := d.Key
	if d.Dated {
		name += "-" + f.From.Format(time.DateOnly) + "-to-" + f.To.Format(time.DateOnly)
	} else {
		name += "-" + s.Now().UTC().Format("2006-01-02-1504")
	}
	w.Header().Set("Content-Type", mime)
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s.%s"`, name, in.Format))
	w.Header().Set("Content-Length", strconv.Itoa(len(file)))
	_, err = w.Write(file) //nolint:gosec // Its content type is not HTML, and browsers are told not to guess.
	return err
}

// collect reads all rows and records the export in one transaction. Only what is recorded
// leaves the system.
func (s *Service) collect(ctx context.Context, p *rbac.Principal, d definition, f Filter, format string) (out sheet, err error) {
	limit := map[bool]int32{true: maxDrawn, false: maxRows}[format == "pdf"]
	now := s.Now()
	out = sheet{title: d.Title, columns: d.columns}
	err = s.DB.InTenant(ctx, p.TenantID, func(q *db.Queries) error {
		if err := s.included(ctx, q, p, d); err != nil {
			return err
		}
		// Somebody who can read more than they may take out gets only the latter.
		rows, total, err := d.rows(ctx, q, question{f, p.TenantID, p.Grants.Reach(rbac.ReportExport), now, limit, 0})
		if err != nil {
			return fmt.Errorf("report %s: %w", d.Key, err)
		}
		if total > int64(limit) {
			return apperr.Conflict("REPORT_TOO_LARGE", fmt.Sprintf("This report has %d rows, and a file of this kind holds up to %d. Choose fewer days or a filter.", total, limit))
		}
		who, err := q.GetUserLabel(ctx, db.GetUserLabelParams{TenantID: p.TenantID, ID: p.UserID})
		if err != nil {
			return fmt.Errorf("read who exports: %w", err)
		}
		out.rows = rows
		record := map[string]any{"report": d.Key, "format": format, "rows": len(rows)}
		if d.Dated {
			record["from"], record["to"] = f.From.Format(time.DateOnly), f.To.Format(time.DateOnly)
			out.about = append(out.about, fmt.Sprintf("%s to %s", f.From.Format("2 January 2006"), f.To.Format("2 January 2006")))
		}
		for name, id := range map[string]*uuid.UUID{byLocation: f.LocationID, byDepartment: f.DepartmentID, byEmployee: f.EmployeeID, byVisitor: f.VisitorID, byGate: f.GateID} {
			if id != nil {
				record[name] = id
			}
		}
		if len(record) > 3+map[bool]int{true: 2, false: 0}[d.Dated] {
			out.about = append(out.about, "Filtered. Not everything in this period is listed.")
		}
		out.about = append(out.about, fmt.Sprintf("%d rows for %s, taken out by %s on %s UTC. It holds personal data: keep it safe, and delete it when it is no longer needed.",
			len(rows), who.TenantName, who.DisplayName, now.UTC().Format("2 January 2006, 15:04")))
		return audit.Record(ctx, q, audit.Event{TenantID: p.TenantID, UserID: p.UserID, Action: "report.exported", ResourceType: "report", After: record})
	})
	return out, err
}

package employee

import (
	"bytes"
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/pradiptac/smartgate/backend/internal/apperr"
	"github.com/pradiptac/smartgate/backend/internal/audit"
	"github.com/pradiptac/smartgate/backend/internal/contact"
	"github.com/pradiptac/smartgate/backend/internal/database/db"
	"github.com/pradiptac/smartgate/backend/internal/entitlement"
	"github.com/pradiptac/smartgate/backend/internal/rbac"
)

const (
	maxImportBytes = 1 << 20
	maxImportRows  = 1000
)

// columns of an import. Units are given by name or code; several locations are separated
// by semicolons, the main one first.
var columns = []string{
	"employee_code", "full_name", "designation", "work_email", "work_mobile", "company", "department", "locations", "accepts_visitors",
}

// importProblem is one thing to correct. Row is the line in the file, as a spreadsheet
// numbers it.
type importProblem struct {
	Row     int    `json:"row"`
	Column  string `json:"column"`
	Message string `json:"message"`
}

type importReport struct {
	Rows     int             `json:"rows"`
	Saved    bool            `json:"saved"`
	Problems []importProblem `json:"problems"`
}

type importRow struct {
	line    int
	values  map[string]string
	details details
}

// load adds the people in a CSV file: all of them, or none when anything is wrong. With
// check it saves nothing and only reports.
func (s *Service) load(ctx context.Context, p *rbac.Principal, file []byte, check, invite bool) (importReport, error) {
	rows, err := parse(file)
	if err != nil {
		return importReport{}, err
	}
	report := importReport{Rows: len(rows), Problems: []importProblem{}}
	err = s.DB.InTenant(ctx, p.TenantID, func(q *db.Queries) error {
		u, err := loadUnits(ctx, q, p.TenantID)
		if err != nil {
			return err
		}
		for i := range rows {
			row := &rows[i]
			problems := apperr.Problems{}
			row.details = u.resolve(problems, row.values)
			row.details.validate(problems, s.Region)
			problems.Check(!invite || row.details.WorkEmail != nil || row.details.WorkMobile != nil, "work_email", "Add an email address or a mobile number to invite this person.")
			if len(problems) == 0 && !covers(p, rbac.EmployeeCreate, row.details) {
				problems["full_name"] = "You may not add people to this company, department or location."
			}
			report.add(row.line, problems)
		}
		if err := findRepeated(ctx, q, p.TenantID, rows, invite, &report); err != nil {
			return err
		}
		slices.SortStableFunc(report.Problems, func(a, b importProblem) int { return a.Row - b.Row })
		if len(report.Problems) > 0 {
			return nil
		}
		if check {
			return entitlement.Room(ctx, q, p.TenantID, s.Now(), entitlement.Employees, len(rows))
		}
		if err := entitlement.Within(ctx, q, p.TenantID, s.Now(), func() error {
			for _, row := range rows {
				id, err := s.insert(ctx, q, p, row.details)
				if err != nil {
					return err
				}
				if !invite {
					continue
				}
				if err := s.invite(ctx, q, p, db.ListEmployeesRow{
					ID: id, FullName: row.details.FullName, Status: active, WorkEmail: row.details.WorkEmail, WorkMobile: row.details.WorkMobile,
				}); err != nil {
					return err
				}
			}
			return nil
		}, entitlement.Employees); err != nil {
			return err
		}
		report.Saved = true
		return audit.Record(ctx, q, audit.Event{
			TenantID: p.TenantID, UserID: p.UserID, Action: "employee.imported", ResourceType: "employee",
			After: map[string]any{"employees": len(rows), "invited": invite},
		})
	})
	return report, err
}

func (r *importReport) add(line int, problems apperr.Problems) {
	names := map[string]string{"company_id": "company", "department_id": "department", "location_ids": "locations"}
	for _, field := range []string{"employee_code", "full_name", "designation", "work_email", "work_mobile", "company_id", "department_id", "location_ids", "accepts_visitors"} {
		if message, ok := problems[field]; ok {
			column := field
			if name, ok := names[field]; ok {
				column = name
			}
			r.Problems = append(r.Problems, importProblem{Row: line, Column: column, Message: message})
		}
	}
}

// parse reads the file into rows of values by column name.
func parse(file []byte) ([]importRow, error) {
	invalid := func(message string) error { return apperr.Problems{"file": message}.Err() }
	file = bytes.TrimPrefix(file, []byte("\ufeff"))
	if !utf8.Valid(file) {
		return nil, invalid("Save the file as “CSV UTF-8” and choose it again.")
	}
	reader := csv.NewReader(bytes.NewReader(file))
	header, err := reader.Read()
	if err != nil {
		return nil, invalid("The file is empty or is not a CSV file.")
	}
	for i, name := range header {
		header[i] = strings.ReplaceAll(strings.ToLower(strings.TrimSpace(name)), " ", "_")
		if !slices.Contains(columns, header[i]) {
			return nil, invalid(fmt.Sprintf("The column %q is not known. Use: %s.", name, strings.Join(columns, ", ")))
		}
		if slices.Contains(header[:i], header[i]) {
			return nil, invalid(fmt.Sprintf("The column %q appears twice.", name))
		}
	}
	if !slices.Contains(header, "full_name") {
		return nil, invalid("The first line must name the columns, and full_name must be one of them.")
	}
	rows := []importRow{}
	for {
		record, err := reader.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		var broken *csv.ParseError
		if errors.As(err, &broken) {
			return nil, invalid("Line " + strconv.Itoa(broken.StartLine) + " cannot be read. Check its commas and quotation marks.")
		}
		if err != nil {
			return nil, fmt.Errorf("read import: %w", err)
		}
		if !slices.ContainsFunc(record, func(value string) bool { return strings.TrimSpace(value) != "" }) {
			continue
		}
		if len(rows) == maxImportRows {
			return nil, invalid(fmt.Sprintf("Import up to %d people at a time.", maxImportRows))
		}
		line, _ := reader.FieldPos(0)
		row := importRow{line: line, values: map[string]string{}}
		for i, value := range record {
			row.values[header[i]] = strings.TrimSpace(value)
		}
		rows = append(rows, row)
	}
	if len(rows) == 0 {
		return nil, invalid("The file has no people in it.")
	}
	return rows, nil
}

// resolve turns the names in a row into the details of an employee.
func (u units) resolve(problems apperr.Problems, values map[string]string) details {
	optional := func(column string) *string {
		if value := values[column]; value != "" {
			return &value
		}
		return nil
	}
	d := details{
		EmployeeCode: optional("employee_code"), FullName: values["full_name"], Designation: optional("designation"),
		WorkEmail: optional("work_email"), WorkMobile: optional("work_mobile"),
	}

	var companies []uuid.UUID
	for id, row := range u.companies {
		if row.Status == active && (values["company"] == "" || strings.EqualFold(row.Name, values["company"])) {
			companies = append(companies, id)
		}
	}
	switch {
	case len(companies) == 1:
		d.CompanyID = companies[0]
	case values["company"] == "":
		problems["company_id"] = "Name the company."
	default:
		problems["company_id"] = "There is no active company with this name."
	}

	if name := values["department"]; name != "" && len(companies) == 1 {
		for id, row := range u.departments {
			if row.Status == active && row.CompanyID == d.CompanyID && matches(name, row.Name, row.Code) {
				problems.Check(d.DepartmentID == nil, "department_id", "Several departments match. Use a name and code that differ.")
				d.DepartmentID = &id
			}
		}
		problems.Check(d.DepartmentID != nil, "department_id", "This company has no active department with this name or code.")
	}

	for name := range strings.SplitSeq(values["locations"], ";") {
		if name = strings.TrimSpace(name); name == "" {
			continue
		}
		found := 0
		for id, row := range u.locations {
			if row.Status == active && matches(name, row.Name, row.Code) {
				d.LocationIDs = append(d.LocationIDs, id)
				found++
			}
		}
		problems.Check(found > 0, "location_ids", fmt.Sprintf("There is no active location with the name or code %q.", name))
		problems.Check(found < 2, "location_ids", fmt.Sprintf("Several locations are called %q. Use the code instead.", name))
	}

	accepts := true
	switch strings.ToLower(values["accepts_visitors"]) {
	case "", "yes", "true", "1":
	case "no", "false", "0":
		accepts = false
	default:
		problems["accepts_visitors"] = "Enter yes or no."
	}
	d.AcceptsVisitors = &accepts
	return d
}

func matches(text, name string, code *string) bool {
	return strings.EqualFold(text, name) || code != nil && strings.EqualFold(text, *code)
}

// findRepeated reports codes and addresses that are taken, or appear twice in the file.
func findRepeated(ctx context.Context, q *db.Queries, tenantID uuid.UUID, rows []importRow, invite bool, report *importReport) error {
	type codeKey struct {
		company uuid.UUID
		code    string
	}
	codes, emails, signIns := map[codeKey]string{}, map[string]string{}, map[string]string{}
	allCodes, allEmails, allContacts := []string{}, []string{}, []string{}
	for _, row := range rows {
		if d := row.details; d.EmployeeCode != nil {
			allCodes = append(allCodes, strings.ToLower(*d.EmployeeCode))
		}
		if d := row.details; d.WorkEmail != nil {
			allEmails = append(allEmails, *d.WorkEmail)
		}
		if _, value := signInContact(row.details.WorkEmail, row.details.WorkMobile); value != nil {
			allContacts = append(allContacts, *value)
		}
	}
	existing, err := q.FindExistingEmployees(ctx, db.FindExistingEmployeesParams{TenantID: tenantID, Codes: allCodes, Emails: allEmails})
	if err != nil {
		return fmt.Errorf("find existing employees: %w", err)
	}
	for _, e := range existing {
		codes[codeKey{e.CompanyID, e.EmployeeCode}] = codeTaken
		emails[e.WorkEmail] = emailTaken
	}
	if invite {
		identities, err := q.FindTakenIdentities(ctx, db.FindTakenIdentitiesParams{TenantID: tenantID, Contacts: allContacts})
		if err != nil {
			return fmt.Errorf("find identities: %w", err)
		}
		for _, identity := range identities {
			signIns[identity.Value] = identityTaken
		}
	}

	for _, row := range rows {
		problems := apperr.Problems{}
		sameAs := "Line " + strconv.Itoa(row.line) + " has the same "
		if d := row.details; d.EmployeeCode != nil {
			key := codeKey{d.CompanyID, strings.ToLower(*d.EmployeeCode)}
			if message, found := codes[key]; found {
				problems["employee_code"] = message
			} else {
				codes[key] = sameAs + "code."
			}
		}
		if email := row.details.WorkEmail; email != nil && *email != "" {
			if message, found := emails[*email]; found {
				problems["work_email"] = message
			} else {
				emails[*email] = sameAs + "email address."
			}
		}
		if kind, value := signInContact(row.details.WorkEmail, row.details.WorkMobile); invite && value != nil && *value != "" {
			if message, found := signIns[*value]; found {
				problems.Check(false, "work_"+string(kind), message)
			} else {
				signIns[*value] = sameAs + "contact, and both would sign in with it."
			}
		}
		report.add(row.line, problems)
	}
	return nil
}

// signInContact is where an invitation goes, and what the person then signs in with.
func signInContact(email, mobile *string) (contact.Type, *string) {
	if email != nil {
		return contact.Email, email
	}
	return contact.Mobile, mobile
}

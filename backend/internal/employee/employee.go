// Package employee manages the people of an organization: their details, workplaces,
// accounts and import from a spreadsheet.
package employee

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/pradiptac/smartgate/backend/internal/apperr"
	"github.com/pradiptac/smartgate/backend/internal/audit"
	"github.com/pradiptac/smartgate/backend/internal/booking"
	"github.com/pradiptac/smartgate/backend/internal/contact"
	"github.com/pradiptac/smartgate/backend/internal/database"
	"github.com/pradiptac/smartgate/backend/internal/database/db"
	"github.com/pradiptac/smartgate/backend/internal/entitlement"
	"github.com/pradiptac/smartgate/backend/internal/ratelimit"
	"github.com/pradiptac/smartgate/backend/internal/rbac"
	"github.com/pradiptac/smartgate/backend/internal/secrets"
	"github.com/pradiptac/smartgate/backend/internal/tenant"
)

// The states of an employee. Only an active one can sign in, host visitors or approve.
const (
	active    = "active"
	inactive  = "inactive"
	suspended = "suspended"
)

// Service manages employees.
type Service struct {
	DB      *database.DB
	Box     *secrets.Box
	Limiter *ratelimit.Limiter
	Tenants *tenant.Service
	// Region is the country of mobile numbers without a country code.
	Region string
	Now    func() time.Time
}

// details is what an administrator enters about an employee.
type details struct {
	CompanyID    uuid.UUID  `json:"company_id"`
	DepartmentID *uuid.UUID `json:"department_id"`
	// LocationIDs are the workplaces. The first is the main one.
	LocationIDs     []uuid.UUID `json:"location_ids"`
	EmployeeCode    *string     `json:"employee_code"`
	FullName        string      `json:"full_name"`
	Designation     *string     `json:"designation"`
	WorkEmail       *string     `json:"work_email"`
	WorkMobile      *string     `json:"work_mobile"`
	AcceptsVisitors *bool       `json:"accepts_visitors"`
}

// validate normalizes the values and records what is wrong with them.
func (d *details) validate(problems apperr.Problems, region string) {
	d.FullName = problems.Text("full_name", d.FullName, 120)
	d.EmployeeCode = problems.OptionalText("employee_code", d.EmployeeCode, 40)
	d.Designation = problems.OptionalText("designation", d.Designation, 120)
	if d.WorkEmail = problems.OptionalText("work_email", d.WorkEmail, 254); d.WorkEmail != nil {
		value, ok := contact.Normalize(contact.Email, *d.WorkEmail, region)
		problems.Check(ok, "work_email", "Enter a valid email address.")
		d.WorkEmail = &value
	}
	if d.WorkMobile = problems.OptionalText("work_mobile", d.WorkMobile, 30); d.WorkMobile != nil {
		value, ok := contact.Normalize(contact.Mobile, *d.WorkMobile, region)
		problems.Check(ok, "work_mobile", "Enter a valid mobile number.")
		d.WorkMobile = &value
	}
	problems.Check(d.AcceptsVisitors != nil, "accepts_visitors", "Say whether visitors can ask to meet this person.")
	problems.Check(len(d.LocationIDs) <= 50, "location_ids", "Choose up to 50 locations.")
	if d.LocationIDs == nil {
		d.LocationIDs = []uuid.UUID{}
	}
	seen := map[uuid.UUID]bool{}
	d.LocationIDs = slices.DeleteFunc(d.LocationIDs, func(id uuid.UUID) bool {
		repeated := seen[id]
		seen[id] = true
		return repeated
	})
}

// units is the structure that employees are placed in.
type units struct {
	companies   map[uuid.UUID]db.ListCompaniesRow
	departments map[uuid.UUID]db.ListDepartmentsRow
	locations   map[uuid.UUID]db.ListLocationsRow
}

// loadUnits also keeps the structure from changing until the transaction ends.
func loadUnits(ctx context.Context, q *db.Queries, tenantID uuid.UUID) (units, error) {
	u := units{map[uuid.UUID]db.ListCompaniesRow{}, map[uuid.UUID]db.ListDepartmentsRow{}, map[uuid.UUID]db.ListLocationsRow{}}
	if err := q.ShareOrganization(ctx, tenantID); err != nil {
		return u, fmt.Errorf("share organization: %w", err)
	}
	companies, err := q.ListCompanies(ctx, db.ListCompaniesParams{TenantID: tenantID})
	if err != nil {
		return u, fmt.Errorf("list companies: %w", err)
	}
	for _, row := range companies {
		u.companies[row.ID] = row
	}
	departments, err := q.ListDepartments(ctx, db.ListDepartmentsParams{TenantID: tenantID})
	if err != nil {
		return u, fmt.Errorf("list departments: %w", err)
	}
	for _, row := range departments {
		u.departments[row.ID] = row
	}
	locations, err := q.ListLocations(ctx, db.ListLocationsParams{TenantID: tenantID})
	if err != nil {
		return u, fmt.Errorf("list locations: %w", err)
	}
	for _, row := range locations {
		u.locations[row.ID] = row
	}
	return u, nil
}

// check records a problem unless every unit exists, is active and fits the others.
func (u units) check(problems apperr.Problems, d details) {
	problems.Check(u.companies[d.CompanyID].Status == active, "company_id", "Choose an active company.")
	if d.DepartmentID != nil {
		department := u.departments[*d.DepartmentID]
		problems.Check(department.Status == active && department.CompanyID == d.CompanyID, "department_id", "Choose an active department of the same company.")
	}
	for _, id := range d.LocationIDs {
		problems.Check(u.locations[id].Status == active, "location_ids", "Choose active locations.")
	}
}

// covers reports whether the actor holds a permission for an employee with these details.
// Someone who is limited to locations needs all of the employee's locations, so that they
// cannot change a person who also works elsewhere.
func covers(p *rbac.Principal, permission rbac.Permission, d details) bool {
	at := rbac.Resource{CompanyID: d.CompanyID}
	if d.DepartmentID != nil {
		at.DepartmentID = *d.DepartmentID
	}
	if p.Grants.Can(permission, at) {
		return true
	}
	return len(d.LocationIDs) > 0 && !slices.ContainsFunc(d.LocationIDs, func(id uuid.UUID) bool {
		return !p.Grants.Can(permission, rbac.Resource{LocationID: id})
	})
}

func detailsOf(row db.ListEmployeesRow) details {
	return details{
		CompanyID: row.CompanyID, DepartmentID: row.DepartmentID, LocationIDs: row.LocationIds, EmployeeCode: row.EmployeeCode,
		FullName: row.FullName, Designation: row.Designation, WorkEmail: row.WorkEmail, WorkMobile: row.WorkMobile,
		AcceptsVisitors: &row.AcceptsVisitors,
	}
}

// find reads one employee, whoever asks.
func find(ctx context.Context, q *db.Queries, tenantID, id uuid.UUID) (db.ListEmployeesRow, error) {
	rows, err := q.ListEmployees(ctx, db.ListEmployeesParams{TenantID: tenantID, ID: &id, AllEmployees: true, PageSize: 1})
	if err != nil {
		return db.ListEmployeesRow{}, fmt.Errorf("find employee: %w", err)
	}
	if len(rows) == 0 {
		return db.ListEmployeesRow{}, apperr.NotFound
	}
	return rows[0], nil
}

// lock reads an employee that the actor may change, and keeps others from changing them.
func lock(ctx context.Context, q *db.Queries, p *rbac.Principal, permission rbac.Permission, id uuid.UUID) (db.ListEmployeesRow, error) {
	if _, err := q.LockEmployee(ctx, db.LockEmployeeParams{TenantID: p.TenantID, ID: id}); database.IsNotFound(err) {
		return db.ListEmployeesRow{}, apperr.NotFound
	} else if err != nil {
		return db.ListEmployeesRow{}, fmt.Errorf("lock employee: %w", err)
	}
	row, err := find(ctx, q, p.TenantID, id)
	if err != nil {
		return row, err
	}
	if !covers(p, permission, detailsOf(row)) {
		return row, apperr.Forbidden
	}
	return row, nil
}

func (s *Service) create(ctx context.Context, p *rbac.Principal, d details, invite bool) (id uuid.UUID, err error) {
	problems := apperr.Problems{}
	d.validate(problems, s.Region)
	if err := problems.Err(); err != nil {
		return uuid.Nil, err
	}
	if !covers(p, rbac.EmployeeCreate, d) {
		return uuid.Nil, apperr.Forbidden
	}
	err = s.DB.InTenant(ctx, p.TenantID, func(q *db.Queries) error {
		u, err := loadUnits(ctx, q, p.TenantID)
		if err != nil {
			return err
		}
		u.check(problems, d)
		if err := problems.Err(); err != nil {
			return err
		}
		if err := entitlement.Within(ctx, q, p.TenantID, s.Now(), func() error {
			id, err = s.insert(ctx, q, p, d)
			return err
		}, entitlement.Employees); err != nil {
			return err
		}
		if !invite {
			return nil
		}
		row, err := find(ctx, q, p.TenantID, id)
		if err != nil {
			return err
		}
		return s.invite(ctx, q, p, row)
	})
	return id, err
}

// insert stores an employee whose details have been checked.
func (s *Service) insert(ctx context.Context, q *db.Queries, p *rbac.Principal, d details) (uuid.UUID, error) {
	id, err := q.InsertEmployee(ctx, db.InsertEmployeeParams{
		TenantID: p.TenantID, CompanyID: d.CompanyID, DepartmentID: d.DepartmentID, EmployeeCode: d.EmployeeCode, FullName: d.FullName,
		Designation: d.Designation, WorkEmail: d.WorkEmail, WorkMobile: d.WorkMobile, AcceptsVisitors: *d.AcceptsVisitors,
	})
	if err != nil {
		return id, taken(err)
	}
	if err := q.InsertEmployeeLocations(ctx, db.InsertEmployeeLocationsParams{TenantID: p.TenantID, EmployeeID: id, LocationIds: d.LocationIDs}); err != nil {
		return id, fmt.Errorf("insert locations: %w", err)
	}
	return id, record(ctx, q, p, "employee.created", id, nil, d)
}

// taken explains a code or address that is already in use.
func taken(err error) error {
	switch {
	case database.IsUniqueViolation(err, "employees_code_idx"):
		return apperr.Problems{"employee_code": codeTaken}.Err()
	case database.IsUniqueViolation(err, "employees_email_idx"):
		return apperr.Problems{"work_email": emailTaken}.Err()
	}
	return fmt.Errorf("save employee: %w", err)
}

const (
	codeTaken  = "Another employee of this company has this code."
	emailTaken = "Another employee has this email address."
)

func (s *Service) update(ctx context.Context, p *rbac.Principal, id uuid.UUID, d details) error {
	problems := apperr.Problems{}
	d.validate(problems, s.Region)
	if err := problems.Err(); err != nil {
		return err
	}
	return s.DB.InTenant(ctx, p.TenantID, func(q *db.Queries) error {
		// The same order as setStatus, so that the two cannot wait for each other.
		u, err := loadUnits(ctx, q, p.TenantID)
		if err != nil {
			return err
		}
		row, err := lock(ctx, q, p, rbac.EmployeeUpdate, id)
		if err != nil {
			return err
		}
		// Nobody can move a person to where they have no say.
		if !covers(p, rbac.EmployeeUpdate, d) {
			return apperr.Forbidden
		}
		if row.Status != inactive {
			u.check(problems, d)
		} else {
			// People who left keep their place, even when it has closed.
			u.checkExists(problems, d)
		}
		if err := problems.Err(); err != nil {
			return err
		}
		if err := q.UpdateEmployee(ctx, db.UpdateEmployeeParams{
			TenantID: p.TenantID, ID: id, CompanyID: d.CompanyID, DepartmentID: d.DepartmentID, EmployeeCode: d.EmployeeCode, FullName: d.FullName,
			Designation: d.Designation, WorkEmail: d.WorkEmail, WorkMobile: d.WorkMobile, AcceptsVisitors: *d.AcceptsVisitors,
		}); err != nil {
			return taken(err)
		}
		if !slices.Equal(d.LocationIDs, row.LocationIds) {
			if err := q.DeleteEmployeeLocations(ctx, db.DeleteEmployeeLocationsParams{TenantID: p.TenantID, EmployeeID: id}); err != nil {
				return fmt.Errorf("delete locations: %w", err)
			}
			if err := q.InsertEmployeeLocations(ctx, db.InsertEmployeeLocationsParams{TenantID: p.TenantID, EmployeeID: id, LocationIds: d.LocationIDs}); err != nil {
				return fmt.Errorf("insert locations: %w", err)
			}
		}
		if err := s.updateAccount(ctx, q, p, row, d); err != nil {
			return err
		}
		return record(ctx, q, p, "employee.updated", id, detailsOf(row), d)
	})
}

// checkExists records a problem unless every unit exists and fits the others.
func (u units) checkExists(problems apperr.Problems, d details) {
	_, ok := u.companies[d.CompanyID]
	problems.Check(ok, "company_id", "Choose a company.")
	if d.DepartmentID != nil {
		problems.Check(u.departments[*d.DepartmentID].CompanyID == d.CompanyID, "department_id", "Choose a department of the same company.")
	}
	for _, id := range d.LocationIDs {
		_, ok := u.locations[id]
		problems.Check(ok, "location_ids", "Choose locations from the list.")
	}
}

// setStatus lets someone work here, or stops them. Whoever is not active is signed out at
// once and can neither sign in, host visitors nor approve them.
func (s *Service) setStatus(ctx context.Context, p *rbac.Principal, id uuid.UUID, status string) error {
	if !slices.Contains([]string{active, inactive, suspended}, status) {
		return apperr.Problems{"status": "Unknown status."}.Err()
	}
	if p.EmployeeID != nil && *p.EmployeeID == id {
		return errSelf
	}
	return s.DB.InTenant(ctx, p.TenantID, func(q *db.Queries) error {
		u, err := loadUnits(ctx, q, p.TenantID)
		if err != nil {
			return err
		}
		row, err := lock(ctx, q, p, rbac.EmployeeSuspend, id)
		if err != nil {
			return err
		}
		if row.Status == status {
			return nil
		}
		if err := mayManageAccount(ctx, q, p, row.UserID); err != nil {
			return err
		}
		if row.Status == inactive {
			// Their place can have closed since they left.
			problems := apperr.Problems{}
			u.check(problems, detailsOf(row))
			if err := problems.Err(); err != nil {
				return err
			}
		}
		if err := entitlement.Within(ctx, q, p.TenantID, s.Now(), func() error {
			if err := q.SetEmployeeStatus(ctx, db.SetEmployeeStatusParams{TenantID: p.TenantID, ID: id, Status: status}); err != nil {
				return fmt.Errorf("set status: %w", err)
			}
			return nil
		}, entitlement.Employees, entitlement.Operators); err != nil {
			return err
		}
		if status != active && row.UserID != nil {
			if err := s.endAccess(ctx, q, p.TenantID, *row.UserID, "employee_"+status); err != nil {
				return err
			}
		}
		if status != active {
			if err := booking.Reroute(ctx, q, p.TenantID, id); err != nil {
				return err
			}
		}
		action := map[string]string{active: "employee.activated", inactive: "employee.deactivated", suspended: "employee.suspended"}[status]
		return record(ctx, q, p, action, id, map[string]string{"status": row.Status}, map[string]string{"status": status})
	})
}

func record(ctx context.Context, q *db.Queries, p *rbac.Principal, action string, id uuid.UUID, before, after any) error {
	return audit.Record(ctx, q, audit.Event{
		TenantID: p.TenantID, UserID: p.UserID, Action: action, ResourceType: "employee", ResourceID: id, Before: before, After: after,
	})
}

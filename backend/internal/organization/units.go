package organization

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/pradiptac/smartgate/backend/internal/apperr"
	"github.com/pradiptac/smartgate/backend/internal/database/db"
	"github.com/pradiptac/smartgate/backend/internal/rbac"
)

const (
	nameLimit = 120
	codeLimit = 32
)

// base holds what every unit has.
type base struct {
	Name   string `json:"name"`
	Status string `json:"status"`
}

func (b *base) status() *string { return &b.Status }

type company struct {
	base
	LegalName *string `json:"legal_name"`
}

var companies = &kind{
	name: "company", path: "/admin/companies",
	empty: func() fields { return &company{} },
	list: func(ctx context.Context, q *db.Queries, tenantID uuid.UUID, id *uuid.UUID) ([]unit, error) {
		rows, err := q.ListCompanies(ctx, db.ListCompaniesParams{TenantID: tenantID, ID: id})
		units := make([]unit, len(rows))
		for i, row := range rows {
			units[i] = unit{
				id: row.ID, fields: &company{base: base{row.Name, row.Status}, LegalName: row.LegalName},
				at: rbac.Resource{CompanyID: row.ID},
			}
		}
		return units, err
	},
	inUse: func(ctx context.Context, q *db.Queries, tenantID, id uuid.UUID) (bool, error) {
		return q.CompanyInUse(ctx, db.CompanyInUseParams{TenantID: tenantID, ID: id})
	},
	inUseMessage: "This company still has active locations, departments or employees. Deactivate or move them first.",
}

func (c *company) parent() uuid.UUID { return uuid.Nil }

func (c *company) validate(problems apperr.Problems) {
	c.Name = problems.Text("name", c.Name, nameLimit)
	c.LegalName = problems.OptionalText("legal_name", c.LegalName, 200)
}

func (c *company) insert(ctx context.Context, q *db.Queries, tenantID uuid.UUID) (uuid.UUID, error) {
	return q.InsertCompany(ctx, db.InsertCompanyParams{TenantID: tenantID, Name: c.Name, LegalName: c.LegalName})
}

func (c *company) update(ctx context.Context, q *db.Queries, tenantID, id uuid.UUID) error {
	return q.UpdateCompany(ctx, db.UpdateCompanyParams{TenantID: tenantID, ID: id, Name: c.Name, LegalName: c.LegalName, Status: c.Status})
}

type address struct {
	Line1      *string `json:"line1"`
	Line2      *string `json:"line2"`
	City       *string `json:"city"`
	State      *string `json:"state"`
	PostalCode *string `json:"postal_code"`
}

func decodeAddress(stored json.RawMessage) (*address, error) {
	if stored == nil {
		return nil, nil
	}
	a := &address{}
	if err := json.Unmarshal(stored, a); err != nil {
		return nil, fmt.Errorf("decode address: %w", err)
	}
	return a, nil
}

type location struct {
	base
	CompanyID uuid.UUID `json:"company_id"`
	Code      *string   `json:"code"`
	Timezone  string    `json:"timezone"`
	Address   *address  `json:"address"`
}

var locations = &kind{
	name: "location", path: "/admin/locations", parent: companies, parentField: "company_id",
	empty: func() fields { return &location{} },
	list: func(ctx context.Context, q *db.Queries, tenantID uuid.UUID, id *uuid.UUID) ([]unit, error) {
		rows, err := q.ListLocations(ctx, db.ListLocationsParams{TenantID: tenantID, ID: id})
		units := make([]unit, len(rows))
		for i, row := range rows {
			at, err := decodeAddress(row.Address)
			if err != nil {
				return nil, err
			}
			units[i] = unit{
				id: row.ID, at: rbac.Resource{CompanyID: row.CompanyID, LocationID: row.ID},
				fields: &location{base: base{row.Name, row.Status}, CompanyID: row.CompanyID, Code: row.Code, Timezone: row.Timezone, Address: at},
			}
		}
		return units, err
	},
	inUse: func(ctx context.Context, q *db.Queries, tenantID, id uuid.UUID) (bool, error) {
		return q.LocationInUse(ctx, db.LocationInUseParams{TenantID: tenantID, ID: id})
	},
	inUseMessage: "This location still has active buildings, employees or visits to come. Deactivate, move or cancel them first.",
}

func (l *location) parent() uuid.UUID { return l.CompanyID }

func (l *location) validate(problems apperr.Problems) {
	l.Name = problems.Text("name", l.Name, nameLimit)
	l.Code = problems.OptionalText("code", l.Code, codeLimit)
	// Go reads "Local" as the server's own zone.
	_, err := time.LoadLocation(l.Timezone)
	problems.Check(err == nil && l.Timezone != "" && l.Timezone != "Local", "timezone", "Choose a time zone, such as Asia/Kolkata.")
	if a := l.Address; a != nil {
		for _, line := range []**string{&a.Line1, &a.Line2, &a.City, &a.State, &a.PostalCode} {
			*line = problems.OptionalText("address", *line, 200)
		}
		if *a == (address{}) {
			l.Address = nil
		}
	}
}

func (l *location) encodeAddress() (json.RawMessage, error) {
	if l.Address == nil {
		return nil, nil
	}
	return json.Marshal(l.Address)
}

func (l *location) insert(ctx context.Context, q *db.Queries, tenantID uuid.UUID) (uuid.UUID, error) {
	at, err := l.encodeAddress()
	if err != nil {
		return uuid.Nil, err
	}
	return q.InsertLocation(ctx, db.InsertLocationParams{
		TenantID: tenantID, CompanyID: l.CompanyID, Name: l.Name, Code: l.Code, Timezone: l.Timezone, Address: at,
	})
}

func (l *location) update(ctx context.Context, q *db.Queries, tenantID, id uuid.UUID) error {
	at, err := l.encodeAddress()
	if err != nil {
		return err
	}
	return q.UpdateLocation(ctx, db.UpdateLocationParams{
		TenantID: tenantID, ID: id, Name: l.Name, Code: l.Code, Timezone: l.Timezone, Address: at, Status: l.Status,
	})
}

type building struct {
	base
	LocationID uuid.UUID `json:"location_id"`
}

var buildings = &kind{
	name: "building", path: "/admin/buildings", parent: locations, parentField: "location_id",
	empty: func() fields { return &building{} },
	list: func(ctx context.Context, q *db.Queries, tenantID uuid.UUID, id *uuid.UUID) ([]unit, error) {
		rows, err := q.ListBuildings(ctx, db.ListBuildingsParams{TenantID: tenantID, ID: id})
		units := make([]unit, len(rows))
		for i, row := range rows {
			units[i] = unit{
				id: row.ID, fields: &building{base: base{row.Name, row.Status}, LocationID: row.LocationID},
				at: rbac.Resource{CompanyID: row.CompanyID, LocationID: row.LocationID},
			}
		}
		return units, err
	},
	inUse: func(ctx context.Context, q *db.Queries, tenantID, id uuid.UUID) (bool, error) {
		return q.BuildingInUse(ctx, db.BuildingInUseParams{TenantID: tenantID, ID: id})
	},
	inUseMessage: "This building still has active floors. Deactivate them first.",
}

func (b *building) parent() uuid.UUID { return b.LocationID }

func (b *building) validate(problems apperr.Problems) {
	b.Name = problems.Text("name", b.Name, nameLimit)
}

func (b *building) insert(ctx context.Context, q *db.Queries, tenantID uuid.UUID) (uuid.UUID, error) {
	return q.InsertBuilding(ctx, db.InsertBuildingParams{TenantID: tenantID, LocationID: b.LocationID, Name: b.Name})
}

func (b *building) update(ctx context.Context, q *db.Queries, tenantID, id uuid.UUID) error {
	return q.UpdateBuilding(ctx, db.UpdateBuildingParams{TenantID: tenantID, ID: id, Name: b.Name, Status: b.Status})
}

type floor struct {
	base
	BuildingID uuid.UUID `json:"building_id"`
	Level      int32     `json:"level"`
}

var floors = &kind{
	name: "floor", path: "/admin/floors", parent: buildings, parentField: "building_id",
	empty: func() fields { return &floor{} },
	list: func(ctx context.Context, q *db.Queries, tenantID uuid.UUID, id *uuid.UUID) ([]unit, error) {
		rows, err := q.ListFloors(ctx, db.ListFloorsParams{TenantID: tenantID, ID: id})
		units := make([]unit, len(rows))
		for i, row := range rows {
			units[i] = unit{
				id: row.ID, fields: &floor{base: base{row.Name, row.Status}, BuildingID: row.BuildingID, Level: row.Level},
				at: rbac.Resource{CompanyID: row.CompanyID, LocationID: row.LocationID},
			}
		}
		return units, err
	},
	inUse: func(context.Context, *db.Queries, uuid.UUID, uuid.UUID) (bool, error) { return false, nil },
}

func (f *floor) parent() uuid.UUID { return f.BuildingID }

func (f *floor) validate(problems apperr.Problems) {
	f.Name = problems.Text("name", f.Name, nameLimit)
	problems.Check(f.Level >= -20 && f.Level <= 200, "level", "Enter a level from -20 to 200. The ground floor is 0.")
}

func (f *floor) insert(ctx context.Context, q *db.Queries, tenantID uuid.UUID) (uuid.UUID, error) {
	return q.InsertFloor(ctx, db.InsertFloorParams{TenantID: tenantID, BuildingID: f.BuildingID, Name: f.Name, Level: f.Level})
}

func (f *floor) update(ctx context.Context, q *db.Queries, tenantID, id uuid.UUID) error {
	return q.UpdateFloor(ctx, db.UpdateFloorParams{TenantID: tenantID, ID: id, Name: f.Name, Level: f.Level, Status: f.Status})
}

type department struct {
	base
	CompanyID uuid.UUID `json:"company_id"`
	Code      *string   `json:"code"`
}

var departments = &kind{
	name: "department", path: "/admin/departments", parent: companies, parentField: "company_id",
	empty: func() fields { return &department{} },
	list: func(ctx context.Context, q *db.Queries, tenantID uuid.UUID, id *uuid.UUID) ([]unit, error) {
		rows, err := q.ListDepartments(ctx, db.ListDepartmentsParams{TenantID: tenantID, ID: id})
		units := make([]unit, len(rows))
		for i, row := range rows {
			units[i] = unit{
				id: row.ID, fields: &department{base: base{row.Name, row.Status}, CompanyID: row.CompanyID, Code: row.Code},
				at: rbac.Resource{CompanyID: row.CompanyID, DepartmentID: row.ID},
			}
		}
		return units, err
	},
	inUse: func(ctx context.Context, q *db.Queries, tenantID, id uuid.UUID) (bool, error) {
		return q.DepartmentInUse(ctx, db.DepartmentInUseParams{TenantID: tenantID, ID: id})
	},
	inUseMessage: "This department still has employees. Deactivate or move them first.",
}

func (d *department) parent() uuid.UUID { return d.CompanyID }

func (d *department) validate(problems apperr.Problems) {
	d.Name = problems.Text("name", d.Name, nameLimit)
	d.Code = problems.OptionalText("code", d.Code, codeLimit)
}

func (d *department) insert(ctx context.Context, q *db.Queries, tenantID uuid.UUID) (uuid.UUID, error) {
	return q.InsertDepartment(ctx, db.InsertDepartmentParams{TenantID: tenantID, CompanyID: d.CompanyID, Name: d.Name, Code: d.Code})
}

func (d *department) update(ctx context.Context, q *db.Queries, tenantID, id uuid.UUID) error {
	return q.UpdateDepartment(ctx, db.UpdateDepartmentParams{TenantID: tenantID, ID: id, Name: d.Name, Code: d.Code, Status: d.Status})
}

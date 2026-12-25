// Package device registers the phones, tablets and browsers that staff scan with.
package device

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/pradiptac/smartgate/backend/internal/apperr"
	"github.com/pradiptac/smartgate/backend/internal/audit"
	"github.com/pradiptac/smartgate/backend/internal/database"
	"github.com/pradiptac/smartgate/backend/internal/database/db"
	"github.com/pradiptac/smartgate/backend/internal/httpx"
	"github.com/pradiptac/smartgate/backend/internal/rbac"
	"github.com/pradiptac/smartgate/backend/internal/secrets"
)

var errState = apperr.Conflict("INVALID_STATE", "The device is not in a state that allows this.")

// Service manages devices.
type Service struct {
	DB  *database.DB
	Now func() time.Time
}

type registration struct {
	Name       string    `json:"name"`
	Platform   string    `json:"platform"`
	LocationID uuid.UUID `json:"location_id"`
}

// register asks for approval of the device in use. The device keeps the returned
// credential and presents it at each sign-in.
func (s *Service) register(ctx context.Context, p *rbac.Principal, in registration) (id uuid.UUID, credential string, err error) {
	in.Name = strings.TrimSpace(in.Name)
	problems := apperr.Problems{}
	problems.Check(in.Name != "" && utf8.RuneCountInString(in.Name) <= 80, "name", "Enter a name of up to 80 characters.")
	problems.Check(slices.Contains([]string{"ios", "android", "web"}, in.Platform), "platform", "Unknown platform.")
	if err := problems.Err(); err != nil {
		return uuid.Nil, "", err
	}
	credential, hash := secrets.NewToken()
	err = s.DB.InTenant(ctx, p.TenantID, func(q *db.Queries) error {
		location, err := q.GetLocationResource(ctx, db.GetLocationResourceParams{TenantID: p.TenantID, ID: in.LocationID})
		if database.IsNotFound(err) {
			return apperr.Problems{"location_id": "The location was not found."}.Err()
		}
		if err != nil {
			return fmt.Errorf("find location: %w", err)
		}
		if !s.worksAt(p, location) {
			return apperr.Forbidden
		}
		if id, err = q.InsertDevice(ctx, db.InsertDeviceParams{
			TenantID: p.TenantID, LocationID: in.LocationID, Name: in.Name, Platform: in.Platform,
			CredentialHash: hash, RegisteredBy: p.UserID,
		}); err != nil {
			return fmt.Errorf("insert device: %w", err)
		}
		if err := q.BindSessionDevice(ctx, db.BindSessionDeviceParams{TenantID: p.TenantID, ID: p.SessionID, DeviceID: id}); err != nil {
			return fmt.Errorf("bind session: %w", err)
		}
		return s.record(ctx, q, p, "device.registered", id, in)
	})
	return id, credential, err
}

// worksAt also accepts someone who is limited to a single gate of the location.
// Registering grants nothing, since a supervisor still has to approve.
func (s *Service) worksAt(p *rbac.Principal, location db.GetLocationResourceRow) bool {
	at := rbac.Resource{CompanyID: location.CompanyID, LocationID: location.LocationID}
	if p.Grants.Can(rbac.DeviceRegister, at) {
		return true
	}
	return slices.ContainsFunc(p.Grants, func(g rbac.Grant) bool {
		return slices.Contains(g.Permissions, rbac.DeviceRegister) && slices.ContainsFunc(g.Scopes, func(scope rbac.Scope) bool {
			return scope.Resource().LocationID == location.LocationID
		})
	})
}

func (s *Service) lock(ctx context.Context, q *db.Queries, p *rbac.Principal, id uuid.UUID) (db.LockDeviceRow, error) {
	row, err := q.LockDevice(ctx, db.LockDeviceParams{TenantID: p.TenantID, ID: id})
	if database.IsNotFound(err) {
		return row, apperr.NotFound
	}
	if err != nil {
		return row, fmt.Errorf("lock device: %w", err)
	}
	return row, p.Require(rbac.DeviceManage, rbac.Resource{CompanyID: row.CompanyID, LocationID: row.LocationID})
}

// approve lets a device scan at the given gates. On an active device it changes them.
func (s *Service) approve(ctx context.Context, p *rbac.Principal, id uuid.UUID, gateIDs []uuid.UUID) error {
	if len(gateIDs) == 0 || len(gateIDs) > 100 {
		return apperr.Problems{"gate_ids": "Choose at least one gate."}.Err()
	}
	slices.SortFunc(gateIDs, func(a, b uuid.UUID) int { return strings.Compare(a.String(), b.String()) })
	gateIDs = slices.Compact(gateIDs)
	return s.DB.InTenant(ctx, p.TenantID, func(q *db.Queries) error {
		device, err := s.lock(ctx, q, p, id)
		if err != nil {
			return err
		}
		if device.Status == "revoked" {
			return errState
		}
		for _, gateID := range gateIDs {
			gate, err := q.GetGateResource(ctx, db.GetGateResourceParams{TenantID: p.TenantID, ID: gateID})
			if err != nil && !database.IsNotFound(err) {
				return fmt.Errorf("find gate: %w", err)
			}
			if err != nil || !gate.IsActive || gate.LocationID != device.LocationID {
				return apperr.Problems{"gate_ids": "Choose active gates at the device's own location."}.Err()
			}
		}
		if device.Status == "pending" {
			if err := q.ApproveDevice(ctx, db.ApproveDeviceParams{TenantID: p.TenantID, ID: id, Actor: p.UserID, Now: s.Now()}); err != nil {
				return fmt.Errorf("approve device: %w", err)
			}
		}
		if err := q.DeleteDeviceGates(ctx, db.DeleteDeviceGatesParams{TenantID: p.TenantID, DeviceID: id}); err != nil {
			return fmt.Errorf("delete gates: %w", err)
		}
		for _, gateID := range gateIDs {
			if err := q.InsertDeviceGate(ctx, db.InsertDeviceGateParams{TenantID: p.TenantID, DeviceID: id, GateID: gateID, AssignedBy: p.UserID}); err != nil {
				return fmt.Errorf("insert gate: %w", err)
			}
		}
		return s.record(ctx, q, p, "device.approved", id, map[string]any{"gate_ids": gateIDs})
	})
}

// revoke ends the device's sessions at once.
func (s *Service) revoke(ctx context.Context, p *rbac.Principal, id uuid.UUID) error {
	return s.DB.InTenant(ctx, p.TenantID, func(q *db.Queries) error {
		device, err := s.lock(ctx, q, p, id)
		if err != nil {
			return err
		}
		if device.Status == "revoked" {
			return errState
		}
		if err := q.RevokeDevice(ctx, db.RevokeDeviceParams{TenantID: p.TenantID, ID: id, Actor: p.UserID, Now: s.Now()}); err != nil {
			return fmt.Errorf("revoke device: %w", err)
		}
		if err := q.DeleteDeviceGates(ctx, db.DeleteDeviceGatesParams{TenantID: p.TenantID, DeviceID: id}); err != nil {
			return fmt.Errorf("delete gates: %w", err)
		}
		if _, err := q.RevokeDeviceSessions(ctx, db.RevokeDeviceSessionsParams{TenantID: p.TenantID, DeviceID: id, Now: s.Now()}); err != nil {
			return fmt.Errorf("revoke sessions: %w", err)
		}
		return s.record(ctx, q, p, "device.revoked", id, nil)
	})
}

func (s *Service) record(ctx context.Context, q *db.Queries, p *rbac.Principal, action string, id uuid.UUID, after any) error {
	return audit.Record(ctx, q, audit.Event{
		TenantID: p.TenantID, UserID: p.UserID, Action: action, ResourceType: "device", ResourceID: id, After: after,
	})
}

// Routes serves device management.
func (s *Service) Routes(r chi.Router) {
	r.Method(http.MethodGet, "/gate/devices", httpx.Handler(s.list))
	r.Method(http.MethodPost, "/gate/devices/register", httpx.Handler(s.handleRegister))
	r.Method(http.MethodPost, "/gate/devices/{id}/approve", httpx.Handler(s.handleApprove))
	r.Method(http.MethodPost, "/gate/devices/{id}/revoke", httpx.Handler(s.handleRevoke))
}

type view struct {
	ID           uuid.UUID   `json:"id"`
	Name         string      `json:"name"`
	Platform     string      `json:"platform"`
	Status       string      `json:"status"`
	LocationID   uuid.UUID   `json:"location_id"`
	LocationName string      `json:"location_name"`
	GateIDs      []uuid.UUID `json:"gate_ids"`
	RegisteredBy string      `json:"registered_by"`
	CreatedAt    time.Time   `json:"created_at"`
}

func (s *Service) list(w http.ResponseWriter, r *http.Request) error {
	p := rbac.FromContext(r.Context())
	if !p.Grants.CanSomewhere(rbac.DeviceManage) {
		return apperr.Forbidden
	}
	page := httpx.Page[view]{Items: []view{}}
	err := s.DB.InTenant(r.Context(), p.TenantID, func(q *db.Queries) error {
		rows, err := q.ListDevices(r.Context(), p.TenantID)
		for _, row := range rows {
			if !p.Grants.Can(rbac.DeviceManage, rbac.Resource{CompanyID: row.CompanyID, LocationID: row.LocationID}) {
				continue
			}
			page.Items = append(page.Items, view{
				ID: row.ID, Name: row.Name, Platform: row.Platform, Status: row.Status, LocationID: row.LocationID,
				LocationName: row.LocationName, GateIDs: row.GateIds, RegisteredBy: row.RegisteredBy, CreatedAt: row.CreatedAt,
			})
		}
		return err
	})
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, page)
	return nil
}

func (s *Service) handleRegister(w http.ResponseWriter, r *http.Request) error {
	var in registration
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	id, credential, err := s.register(r.Context(), rbac.FromContext(r.Context()), in)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusCreated, map[string]any{"id": id, "status": "pending", "device_token": credential})
	return nil
}

func (s *Service) handleApprove(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	var in struct {
		GateIDs []uuid.UUID `json:"gate_ids"`
	}
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	if err := s.approve(r.Context(), rbac.FromContext(r.Context()), id, in.GateIDs); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (s *Service) handleRevoke(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	if err := s.revoke(r.Context(), rbac.FromContext(r.Context()), id); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

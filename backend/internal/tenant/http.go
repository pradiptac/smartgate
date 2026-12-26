// Package tenant serves the public booking page's settings and the audit log.
package tenant

import (
	"context"
	"fmt"
	"net/http"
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

const auditPageSize = 50

var publicIP = ratelimit.Rule{Name: "public-ip", Limit: 300, Window: 5 * time.Minute}

// Service reads tenant-level data.
type Service struct {
	DB      *database.DB
	Limiter *ratelimit.Limiter
	Now     func() time.Time
}

// takesBookings is false after a subscription has ended. Visitors learn no more than that.
func (s *Service) takesBookings(ctx context.Context, q *db.Queries, tenantID uuid.UUID, config db.GetPublicTenantConfigRow) (bool, error) {
	if !config.PublicBookingEnabled {
		return false, nil
	}
	plan, err := entitlement.Load(ctx, q, tenantID, s.Now())
	return plan.State != entitlement.Ended, err
}

// PublicRoutes serves visitors.
func (s *Service) PublicRoutes(r chi.Router) {
	r.Method(http.MethodGet, "/public/{tenantSlug}/config", httpx.Handler(s.config))
}

// Routes serves staff.
func (s *Service) Routes(r chi.Router) {
	r.Method(http.MethodGet, "/admin/audit-logs", httpx.Handler(s.auditLogs))
}

type configView struct {
	Name                 string  `json:"name"`
	Slug                 string  `json:"slug"`
	Timezone             string  `json:"timezone"`
	BrandColor           *string `json:"brand_color"`
	PrivacyNotice        *string `json:"privacy_notice"`
	PrivacyNoticeVersion int32   `json:"privacy_notice_version"`
	BookingEnabled       bool    `json:"booking_enabled"`
}

// Public finds the tenant named in the path of a request without sign-in, and limits how
// often one address may ask.
func (s *Service) Public(r *http.Request) (database.Tenant, error) {
	if err := s.Limiter.Check(r.Context(), publicIP, audit.RequestFrom(r.Context()).IP.String()); err != nil {
		return database.Tenant{}, err
	}
	tenant, found, err := s.DB.ResolveTenant(r.Context(), chi.URLParam(r, "tenantSlug"))
	if err != nil {
		return database.Tenant{}, err
	}
	if !found || tenant.Status != "active" {
		return database.Tenant{}, apperr.New(http.StatusNotFound, "TENANT_NOT_FOUND", "This organization was not found.")
	}
	return tenant, nil
}

// Bookable is Public for a tenant that takes bookings online.
func (s *Service) Bookable(r *http.Request) (database.Tenant, error) {
	tenant, err := s.Public(r)
	if err != nil {
		return database.Tenant{}, err
	}
	err = s.DB.InTenant(r.Context(), tenant.ID, func(q *db.Queries) error {
		config, err := q.GetPublicTenantConfig(r.Context(), tenant.ID)
		if err != nil {
			return fmt.Errorf("read config: %w", err)
		}
		open, err := s.takesBookings(r.Context(), q, tenant.ID, config)
		if err != nil {
			return err
		}
		if !open {
			return apperr.New(http.StatusForbidden, "BOOKING_DISABLED", "This organization does not take bookings online. Ask at reception.")
		}
		return nil
	})
	return tenant, err
}

func (s *Service) config(w http.ResponseWriter, r *http.Request) error {
	tenant, err := s.Public(r)
	if err != nil {
		return err
	}
	var row db.GetPublicTenantConfigRow
	var open bool
	if err := s.DB.InTenant(r.Context(), tenant.ID, func(q *db.Queries) (err error) {
		if row, err = q.GetPublicTenantConfig(r.Context(), tenant.ID); err != nil {
			return err
		}
		open, err = s.takesBookings(r.Context(), q, tenant.ID, row)
		return err
	}); err != nil {
		return fmt.Errorf("read config: %w", err)
	}
	httpx.WriteJSON(w, http.StatusOK, configView{
		Name: row.Name, Slug: row.Slug, Timezone: row.Timezone, BrandColor: row.BrandColor, PrivacyNotice: row.PrivacyNotice,
		PrivacyNoticeVersion: row.PrivacyNoticeVersion, BookingEnabled: open,
	})
	return nil
}

func (s *Service) auditLogs(w http.ResponseWriter, r *http.Request) error {
	p := rbac.FromContext(r.Context())
	if err := p.Require(rbac.AuditRead, rbac.Resource{}); err != nil {
		return err
	}
	query := r.URL.Query()
	params := db.ListAuditLogsParams{TenantID: p.TenantID, PageSize: auditPageSize + 1}
	var err error
	if params.BeforeTime, params.BeforeID, err = httpx.DecodeTimeCursor(query.Get("cursor")); err != nil {
		return err
	}
	for name, into := range map[string]**string{"action": &params.Action, "resource_type": &params.ResourceType} {
		if text := query.Get(name); text != "" {
			*into = &text
		}
	}
	problems := apperr.Problems{}
	for name, into := range map[string]**uuid.UUID{"actor_user_id": &params.ActorUserID, "resource_id": &params.ResourceID} {
		if text := query.Get(name); text != "" {
			id, err := uuid.Parse(text)
			problems.Check(err == nil, name, "This is not a valid ID.")
			*into = &id
		}
	}
	for name, into := range map[string]**time.Time{"from": &params.FromTime, "to": &params.ToTime} {
		if text := query.Get(name); text != "" {
			at, err := time.Parse(time.RFC3339, text)
			problems.Check(err == nil, name, "This is not a valid time.")
			*into = &at
		}
	}
	if err := problems.Err(); err != nil {
		return err
	}
	page := httpx.Page[audit.Entry]{Items: []audit.Entry{}}
	err = s.DB.InTenant(r.Context(), p.TenantID, func(q *db.Queries) error {
		rows, err := q.ListAuditLogs(r.Context(), params)
		if err != nil {
			return fmt.Errorf("list audit logs: %w", err)
		}
		if len(rows) > auditPageSize {
			rows = rows[:auditPageSize]
			last := rows[auditPageSize-1]
			page.NextCursor = httpx.EncodeCursor(last.CreatedAt.Format(time.RFC3339Nano), last.ID.String())
		}
		for _, row := range rows {
			page.Items = append(page.Items, audit.Entry{
				ID: row.ID, ActorType: row.ActorType, ActorUserID: row.ActorUserID, ActorName: row.ActorName, Action: row.Action,
				ResourceType: row.ResourceType, ResourceID: row.ResourceID, RequestID: row.RequestID, IPAddress: row.IpAddress,
				Before: row.BeforeData, After: row.AfterData, CreatedAt: row.CreatedAt,
			})
		}
		return nil
	})
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, page)
	return nil
}

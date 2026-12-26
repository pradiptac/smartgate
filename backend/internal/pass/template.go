package pass

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"time"

	"github.com/google/uuid"

	"github.com/pradiptac/smartgate/backend/internal/apperr"
	"github.com/pradiptac/smartgate/backend/internal/audit"
	"github.com/pradiptac/smartgate/backend/internal/database"
	"github.com/pradiptac/smartgate/backend/internal/database/db"
	"github.com/pradiptac/smartgate/backend/internal/entitlement"
	"github.com/pradiptac/smartgate/backend/internal/rbac"
)

const maxTemplates = 20

// Template is a design as staff see and send it.
type Template struct {
	Name string `json:"name"`
	// IsDefault makes new passes use this design. Without a default they use the standard one.
	IsDefault bool   `json:"is_default"`
	Layout    Layout `json:"layout"`
}

func (t *Template) check() error {
	problems := apperr.Problems{}
	t.Name = problems.Text("name", t.Name, 60)
	inner := apperr.Problems{}
	t.Layout.check(inner)
	for field, message := range inner {
		problems["layout."+field] = message
	}
	return problems.Err()
}

// saveTemplate creates a design, or writes the next version of one. Passes keep the version
// that they were issued with.
func (s *Service) saveTemplate(ctx context.Context, p *rbac.Principal, id uuid.UUID, in Template) (uuid.UUID, error) {
	if err := p.Require(rbac.PassTemplateManage, rbac.Resource{}); err != nil {
		return id, err
	}
	if err := in.check(); err != nil {
		return id, err
	}
	layout, err := json.Marshal(in.Layout)
	if err != nil {
		return id, fmt.Errorf("encode layout: %w", err)
	}
	action := "updated"
	err = s.DB.InTenant(ctx, p.TenantID, func(q *db.Queries) error {
		if err := entitlement.Need(ctx, q, p.TenantID, s.Now(), entitlement.CustomBranding); err != nil {
			return err
		}
		all, err := q.LockPassTemplates(ctx, p.TenantID)
		if err != nil {
			return fmt.Errorf("lock templates: %w", err)
		}
		if id == uuid.Nil {
			active := 0
			for _, t := range all {
				if t.IsActive {
					active++
				}
			}
			if active >= maxTemplates {
				return apperr.Conflict("TOO_MANY_TEMPLATES", fmt.Sprintf("There can be at most %d designs. Delete one first.", maxTemplates))
			}
			action = "created"
			if id, err = q.InsertPassTemplate(ctx, db.InsertPassTemplateParams{TenantID: p.TenantID, Name: in.Name}); err != nil {
				return nameTaken(err)
			}
		} else if !has(all, id) {
			return apperr.NotFound
		}
		changed := true
		current, err := q.ListPassTemplates(ctx, db.ListPassTemplatesParams{TenantID: p.TenantID, ID: &id})
		if err != nil {
			return fmt.Errorf("read templates: %w", err)
		}
		for _, t := range current {
			if t.ID == id {
				old, err := readLayout(t.Layout)
				if err != nil {
					return err
				}
				before, err := json.Marshal(old)
				if err != nil {
					return fmt.Errorf("encode layout: %w", err)
				}
				changed = !bytes.Equal(before, layout)
			}
		}
		if changed {
			if _, err := q.InsertPassTemplateVersion(ctx, db.InsertPassTemplateVersionParams{
				TenantID: p.TenantID, TemplateID: id, Layout: layout, CreatedBy: &p.UserID, Now: s.Now(),
			}); err != nil {
				return fmt.Errorf("insert template version: %w", err)
			}
		}
		if in.IsDefault {
			if err := q.ClearDefaultPassTemplate(ctx, db.ClearDefaultPassTemplateParams{TenantID: p.TenantID, Except: id}); err != nil {
				return fmt.Errorf("clear default: %w", err)
			}
		}
		if err := q.UpdatePassTemplate(ctx, db.UpdatePassTemplateParams{TenantID: p.TenantID, ID: id, Name: in.Name, IsDefault: in.IsDefault, IsActive: true}); err != nil {
			return nameTaken(err)
		}
		return s.auditTemplate(ctx, q, p, id, action, map[string]any{"name": in.Name, "is_default": in.IsDefault, "layout_changed": changed})
	})
	return id, err
}

// deleteTemplate hides a design. Passes that use it can still be printed.
func (s *Service) deleteTemplate(ctx context.Context, p *rbac.Principal, id uuid.UUID) error {
	if err := p.Require(rbac.PassTemplateManage, rbac.Resource{}); err != nil {
		return err
	}
	return s.DB.InTenant(ctx, p.TenantID, func(q *db.Queries) error {
		all, err := q.LockPassTemplates(ctx, p.TenantID)
		if err != nil {
			return fmt.Errorf("lock templates: %w", err)
		}
		if !has(all, id) {
			return apperr.NotFound
		}
		// The name becomes free for another design.
		if err := q.UpdatePassTemplate(ctx, db.UpdatePassTemplateParams{TenantID: p.TenantID, ID: id, Name: "deleted " + id.String()}); err != nil {
			return fmt.Errorf("delete template: %w", err)
		}
		return s.auditTemplate(ctx, q, p, id, "deleted", nil)
	})
}

func has(all []db.LockPassTemplatesRow, id uuid.UUID) bool {
	for _, t := range all {
		if t.ID == id {
			return t.IsActive
		}
	}
	return false
}

func nameTaken(err error) error {
	if database.IsUniqueViolation(err, "pass_templates_name_idx") {
		return apperr.Problems{"name": "Another design has this name."}.Err()
	}
	return fmt.Errorf("write template: %w", err)
}

func (s *Service) auditTemplate(ctx context.Context, q *db.Queries, p *rbac.Principal, id uuid.UUID, action string, after map[string]any) error {
	return audit.Record(ctx, q, audit.Event{
		TenantID: p.TenantID, UserID: p.UserID, Action: "pass_template." + action, ResourceType: "pass_template", ResourceID: id, After: after,
	})
}

// example is an invented visitor, to look at a design with.
func (s *Service) example(tenantName, brandColor string) (Facts, error) {
	silhouette := image.NewGray(image.Rect(0, 0, 80, 100))
	for x := range 80 {
		for y := range 100 {
			shade := uint8(0xe6)
			head, body := (x-40)*(x-40)+(y-40)*(y-40) < 17*17, (x-40)*(x-40)*4+(y-104)*(y-104)*3 < 66*66
			if head || body {
				shade = 0xa8
			}
			silhouette.SetGray(x, y, color.Gray{Y: shade})
		}
	}
	var photo bytes.Buffer
	if err := jpeg.Encode(&photo, silhouette, nil); err != nil {
		return Facts{}, fmt.Errorf("draw example photo: %w", err)
	}
	start := s.Now().Truncate(time.Hour).Add(time.Hour)
	return Facts{
		Tenant: tenantName, BrandColor: brandColor, Number: "EXAM-PLE2", Link: URL(s.VisitorWebURL, "example"), Name: "Asha Kulkarni", Organization: "Example Tools",
		Host: "Ravi Menon", Department: "Production", Category: "Guest", Location: "Main office", Timezone: "UTC",
		Start: start, End: start.Add(time.Hour), ValidUntil: start.Add(time.Hour), Photo: photo.Bytes(),
	}, nil
}

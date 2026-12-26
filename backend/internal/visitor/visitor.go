// Package visitor keeps the people who visit: their names, contacts and photographs.
package visitor

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/pradiptac/smartgate/backend/internal/apperr"
	"github.com/pradiptac/smartgate/backend/internal/audit"
	"github.com/pradiptac/smartgate/backend/internal/contact"
	"github.com/pradiptac/smartgate/backend/internal/database"
	"github.com/pradiptac/smartgate/backend/internal/database/db"
	"github.com/pradiptac/smartgate/backend/internal/pass"
	"github.com/pradiptac/smartgate/backend/internal/rbac"
	"github.com/pradiptac/smartgate/backend/internal/secrets"
	"github.com/pradiptac/smartgate/backend/internal/storage"
)

const (
	pageSize  = 50
	matchSize = 5
	// photoLink is how long a photograph can be loaded after the page asked for it.
	photoLink = 5 * time.Minute
)

// Service manages visitors.
type Service struct {
	DB       *database.DB
	Box      *secrets.Box
	Store    *storage.Store
	Contacts *contact.Service
	Passes   *pass.Service
	Region   string
	Now      func() time.Time
}

// Details is what somebody enters about a visitor.
type Details struct {
	FullName     string  `json:"full_name"`
	Organization *string `json:"organization"`
	Mobile       *string `json:"mobile"`
	Email        *string `json:"email"`
}

// known is a contact as it is stored.
type known struct {
	id       uuid.UUID
	kind     contact.Type
	value    string
	hash     []byte
	verified *time.Time
	primary  bool
}

// clean checks the details and returns the contacts in their canonical form.
func (s *Service) clean(p apperr.Problems, tenantID uuid.UUID, in *Details) []known {
	in.FullName = p.Text("full_name", in.FullName, 120)
	in.Organization = p.OptionalText("organization", in.Organization, 120)
	contacts := []known{}
	for _, field := range []struct {
		kind    contact.Type
		value   *string
		message string
	}{
		{contact.Mobile, in.Mobile, "Enter a valid mobile number, with the country code if it is not a local one."},
		{contact.Email, in.Email, "Enter a valid email address."},
	} {
		if field.value == nil || strings.TrimSpace(*field.value) == "" {
			continue
		}
		normalized, ok := contact.Normalize(field.kind, *field.value, s.Region)
		p.Check(ok, string(field.kind), field.message)
		contacts = append(contacts, known{
			id: uuid.New(), kind: field.kind, value: normalized, hash: s.Contacts.Lookup(tenantID, field.kind, normalized), primary: len(contacts) == 0,
		})
	}
	return contacts
}

func requireContact(ctx context.Context, q *db.Queries, tenantID uuid.UUID, contacts []known) error {
	policy, err := q.GetVisitorPolicy(ctx, tenantID)
	if err != nil {
		return fmt.Errorf("read policy: %w", err)
	}
	if policy.ReceptionContactRequired && len(contacts) == 0 {
		return apperr.Problems{"mobile": "Enter a mobile number or an email address."}.Err()
	}
	return nil
}

// place finds a location and checks that the person may work with visitors there. Only
// somebody who works for the whole organization may leave the location out.
func place(ctx context.Context, q *db.Queries, p *rbac.Principal, permission rbac.Permission, locationID *uuid.UUID) error {
	if locationID == nil {
		if p.Grants.Can(permission, rbac.Resource{}) {
			return nil
		}
		return apperr.Problems{"location_id": "Choose the location where you register this visitor."}.Err()
	}
	unknown := apperr.Problems{"location_id": "Choose one of your locations."}.Err()
	row, err := q.GetLocationResource(ctx, db.GetLocationResourceParams{TenantID: p.TenantID, ID: *locationID})
	if database.IsNotFound(err) {
		return unknown
	}
	if err != nil {
		return fmt.Errorf("find location: %w", err)
	}
	if !p.Grants.Can(permission, rbac.Resource{CompanyID: row.CompanyID, LocationID: row.LocationID}) {
		return unknown
	}
	return nil
}

func (s *Service) create(ctx context.Context, p *rbac.Principal, in Details, locationID *uuid.UUID) (uuid.UUID, error) {
	if !p.Grants.CanSomewhere(rbac.VisitorCreate) {
		return uuid.Nil, apperr.Forbidden
	}
	problems := apperr.Problems{}
	contacts := s.clean(problems, p.TenantID, &in)
	if err := problems.Err(); err != nil {
		return uuid.Nil, err
	}
	var id uuid.UUID
	err := s.DB.InTenant(ctx, p.TenantID, func(q *db.Queries) error {
		if err := place(ctx, q, p, rbac.VisitorCreate, locationID); err != nil {
			return err
		}
		if err := requireContact(ctx, q, p.TenantID, contacts); err != nil {
			return err
		}
		organizationID, err := organization(ctx, q, p.TenantID, in.Organization)
		if err != nil {
			return err
		}
		if id, err = q.InsertVisitor(ctx, db.InsertVisitorParams{
			TenantID: p.TenantID, OrganizationID: organizationID, LocationID: locationID, FullName: in.FullName, Now: s.Now(),
		}); err != nil {
			return fmt.Errorf("insert visitor: %w", err)
		}
		for _, c := range contacts {
			if err := s.addContact(ctx, q, p.TenantID, id, c); err != nil {
				return err
			}
		}
		return audit.Record(ctx, q, event(p, id, "visitor.created", nil))
	})
	return id, err
}

// event leaves names and contacts out: the audit log can never be corrected or erased.
func event(p *rbac.Principal, id uuid.UUID, action string, after any) audit.Event {
	return audit.Event{TenantID: p.TenantID, UserID: p.UserID, Action: action, ResourceType: "visitor", ResourceID: id, After: after}
}

func organization(ctx context.Context, q *db.Queries, tenantID uuid.UUID, name *string) (*uuid.UUID, error) {
	if name == nil {
		return nil, nil
	}
	id, err := q.UpsertVisitorOrganization(ctx, db.UpsertVisitorOrganizationParams{TenantID: tenantID, Name: *name})
	if err != nil {
		return nil, fmt.Errorf("save visitor's organization: %w", err)
	}
	return &id, nil
}

func (s *Service) addContact(ctx context.Context, q *db.Queries, tenantID, visitorID uuid.UUID, c known) error {
	if err := q.InsertVisitorContact(ctx, db.InsertVisitorContactParams{
		ID: c.id, TenantID: tenantID, VisitorID: visitorID, ContactType: string(c.kind), LookupHmac: c.hash, IsPrimary: c.primary,
		EncryptedValue: s.Box.Seal([]byte(c.value), tenantID, contactContext(c.id)),
	}); err != nil {
		return fmt.Errorf("insert contact: %w", err)
	}
	return nil
}

func contactContext(id uuid.UUID) string { return "visitor_contact:" + id.String() }

// OpenContact decrypts one stored contact.
func OpenContact(box *secrets.Box, tenantID, id uuid.UUID, encrypted []byte) (string, error) {
	value, err := box.Open(encrypted, tenantID, contactContext(id))
	if err != nil {
		return "", fmt.Errorf("contact %s: %w", id, err)
	}
	return string(value), nil
}

// contactsOf decrypts the contacts of some visitors.
func (s *Service) contactsOf(ctx context.Context, q *db.Queries, tenantID uuid.UUID, ids ...uuid.UUID) (map[uuid.UUID][]known, error) {
	rows, err := q.ListVisitorContacts(ctx, db.ListVisitorContactsParams{TenantID: tenantID, VisitorIds: ids})
	if err != nil {
		return nil, fmt.Errorf("list contacts: %w", err)
	}
	all := map[uuid.UUID][]known{}
	for _, row := range rows {
		value, err := OpenContact(s.Box, tenantID, row.ID, row.EncryptedValue)
		if err != nil {
			return nil, err
		}
		all[row.VisitorID] = append(all[row.VisitorID], known{
			id: row.ID, kind: contact.Type(row.ContactType), value: value, hash: row.LookupHmac, verified: row.VerifiedAt, primary: row.IsPrimary,
		})
	}
	return all, nil
}

// find returns a visitor whom the person may reach with a permission. Everyone else gets
// the same answer as for a visitor who does not exist.
func (s *Service) find(ctx context.Context, q *db.Queries, p *rbac.Principal, permission rbac.Permission, id uuid.UUID) (db.ListVisitorsRow, error) {
	reach := p.Grants.Reach(permission)
	rows, err := q.ListVisitors(ctx, db.ListVisitorsParams{
		TenantID: p.TenantID, ID: &id, Now: s.Now(), PageSize: 1, Everywhere: reach.Everywhere, InLocations: reach.Locations, InCompanies: reach.Companies,
	})
	if err != nil {
		return db.ListVisitorsRow{}, fmt.Errorf("find visitor: %w", err)
	}
	if len(rows) == 0 {
		return db.ListVisitorsRow{}, apperr.NotFound
	}
	return rows[0], nil
}

// lock is find for a change. Changes to one visitor happen one after another.
func (s *Service) lock(ctx context.Context, q *db.Queries, p *rbac.Principal, id uuid.UUID) (db.ListVisitorsRow, error) {
	if !p.Grants.CanSomewhere(rbac.VisitorUpdate) {
		return db.ListVisitorsRow{}, apperr.Forbidden
	}
	if _, err := q.LockVisitor(ctx, db.LockVisitorParams{TenantID: p.TenantID, ID: id}); err != nil && !database.IsNotFound(err) {
		return db.ListVisitorsRow{}, fmt.Errorf("lock visitor: %w", err)
	}
	return s.find(ctx, q, p, rbac.VisitorUpdate, id)
}

func (s *Service) update(ctx context.Context, p *rbac.Principal, id uuid.UUID, in Details) error {
	if !p.Grants.CanSomewhere(rbac.VisitorUpdate) {
		return apperr.Forbidden
	}
	problems := apperr.Problems{}
	wanted := s.clean(problems, p.TenantID, &in)
	if err := problems.Err(); err != nil {
		return err
	}
	return s.DB.InTenant(ctx, p.TenantID, func(q *db.Queries) error {
		before, err := s.lock(ctx, q, p, id)
		if err != nil {
			return err
		}
		if err := requireContact(ctx, q, p.TenantID, wanted); err != nil {
			return err
		}
		organizationID, err := organization(ctx, q, p.TenantID, in.Organization)
		if err != nil {
			return err
		}
		if err := q.UpdateVisitor(ctx, db.UpdateVisitorParams{TenantID: p.TenantID, ID: id, FullName: in.FullName, OrganizationID: organizationID}); err != nil {
			return fmt.Errorf("update visitor: %w", err)
		}
		changed := []string{}
		if before.FullName != in.FullName {
			changed = append(changed, "full_name")
		}
		if !equal(before.Organization, in.Organization) {
			changed = append(changed, "organization")
		}
		contacts, err := s.replaceContacts(ctx, q, p.TenantID, id, wanted)
		if err != nil {
			return err
		}
		if changed = append(changed, contacts...); len(changed) == 0 {
			return nil
		}
		return audit.Record(ctx, q, event(p, id, "visitor.updated", map[string]any{"changed": changed}))
	})
}

func equal(a, b *string) bool { return a == nil && b == nil || a != nil && b != nil && *a == *b }

// replaceContacts keeps the contacts that stay the same, because they may be verified.
func (s *Service) replaceContacts(ctx context.Context, q *db.Queries, tenantID, visitorID uuid.UUID, wanted []known) (changed []string, err error) {
	all, err := s.contactsOf(ctx, q, tenantID, visitorID)
	if err != nil {
		return nil, err
	}
	current := all[visitorID]
	same := func(a, b known) bool { return a.kind == b.kind && a.value == b.value }
	for _, c := range current {
		i := slices.IndexFunc(wanted, func(w known) bool { return same(c, w) })
		if i < 0 {
			changed = append(changed, string(c.kind))
			if err := q.DeleteVisitorContact(ctx, db.DeleteVisitorContactParams{TenantID: tenantID, ID: c.id}); err != nil {
				return nil, fmt.Errorf("delete contact: %w", err)
			}
		} else if c.primary && !wanted[i].primary {
			// Makes room for the new primary contact: there can only be one at a time.
			if err := q.SetPrimaryContact(ctx, db.SetPrimaryContactParams{TenantID: tenantID, ID: c.id}); err != nil {
				return nil, fmt.Errorf("change primary contact: %w", err)
			}
		}
	}
	for _, w := range wanted {
		i := slices.IndexFunc(current, func(c known) bool { return same(c, w) })
		if i < 0 {
			if !slices.Contains(changed, string(w.kind)) {
				changed = append(changed, string(w.kind))
			}
			if err := s.addContact(ctx, q, tenantID, visitorID, w); err != nil {
				return nil, err
			}
		} else if w.primary && !current[i].primary {
			if err := q.SetPrimaryContact(ctx, db.SetPrimaryContactParams{TenantID: tenantID, ID: current[i].id, IsPrimary: true}); err != nil {
				return nil, fmt.Errorf("change primary contact: %w", err)
			}
		}
	}
	return changed, nil
}

// verify records that the visitor proved to control a contact, with a token from the same
// check that visitors do online.
func (s *Service) verify(ctx context.Context, p *rbac.Principal, id uuid.UUID, kind contact.Type, token string) error {
	return s.DB.InTenant(ctx, p.TenantID, func(q *db.Queries) error {
		if _, err := s.lock(ctx, q, p, id); err != nil {
			return err
		}
		all, err := s.contactsOf(ctx, q, p.TenantID, id)
		if err != nil {
			return err
		}
		i := slices.IndexFunc(all[id], func(c known) bool { return c.kind == kind })
		if i < 0 {
			return apperr.NotFound
		}
		c := all[id][i]
		if err := s.Contacts.Use(ctx, q, p.TenantID, c.kind, c.value, token); err != nil {
			return err
		}
		if err := q.VerifyVisitorContact(ctx, db.VerifyVisitorContactParams{TenantID: p.TenantID, ID: c.id, Now: s.Now()}); err != nil {
			return fmt.Errorf("verify contact: %w", err)
		}
		return audit.Record(ctx, q, event(p, id, "visitor.contact_verified", map[string]any{"contact_type": kind}))
	})
}

type policy struct {
	ReceptionContactRequired bool  `json:"contact_required"`
	DocumentRetentionDays    int32 `json:"document_retention_days"`
	VisitorRetentionDays     int32 `json:"visitor_retention_days"`
}

const maxRetentionDays = 3650

// setPolicy changes the rules for visitors. New retention periods apply to what is added
// afterwards.
func (s *Service) setPolicy(ctx context.Context, p *rbac.Principal, in policy) error {
	if err := p.Require(rbac.SettingsManage, rbac.Resource{}); err != nil {
		return err
	}
	problems := apperr.Problems{}
	for field, days := range map[string]int32{"document_retention_days": in.DocumentRetentionDays, "visitor_retention_days": in.VisitorRetentionDays} {
		problems.Check(days >= 1 && days <= maxRetentionDays, field, fmt.Sprintf("Enter a number of days from 1 to %d.", maxRetentionDays))
	}
	if err := problems.Err(); err != nil {
		return err
	}
	return s.DB.InTenant(ctx, p.TenantID, func(q *db.Queries) error {
		row, err := q.LockVisitorPolicy(ctx, p.TenantID)
		if err != nil {
			return fmt.Errorf("lock policy: %w", err)
		}
		before := policy(row)
		if before == in {
			return nil
		}
		if err := q.UpdateVisitorPolicy(ctx, db.UpdateVisitorPolicyParams{
			TenantID: p.TenantID, ReceptionContactRequired: in.ReceptionContactRequired,
			DocumentRetentionDays: in.DocumentRetentionDays, VisitorRetentionDays: in.VisitorRetentionDays,
		}); err != nil {
			return fmt.Errorf("update policy: %w", err)
		}
		return audit.Record(ctx, q, audit.Event{
			TenantID: p.TenantID, UserID: p.UserID, Action: "settings.visitor_policy_updated", ResourceType: "tenant", ResourceID: p.TenantID, Before: before, After: in,
		})
	})
}

var errPhoto = apperr.New(http.StatusUnprocessableEntity, "INVALID_PHOTO", "Send a JPEG photo of at most 2048 by 2048 pixels.")

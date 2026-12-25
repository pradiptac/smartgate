package visitor

import (
	"context"
	"fmt"
	"slices"

	"github.com/google/uuid"

	"github.com/pradiptac/smartgate/backend/internal/apperr"
	"github.com/pradiptac/smartgate/backend/internal/audit"
	"github.com/pradiptac/smartgate/backend/internal/contact"
	"github.com/pradiptac/smartgate/backend/internal/database"
	"github.com/pradiptac/smartgate/backend/internal/database/db"
	"github.com/pradiptac/smartgate/backend/internal/rbac"
)

// Candidate is somebody named in a booking, with details that have been checked.
type Candidate struct {
	details  Details
	contacts []known
}

// Reachable reports whether there is a number or an address.
func (c Candidate) Reachable() bool { return len(c.contacts) > 0 }

// Candidate checks the details of somebody named in a booking.
func (s *Service) Candidate(p apperr.Problems, tenantID uuid.UUID, in Details) Candidate {
	contacts := s.clean(p, tenantID, &in)
	return Candidate{details: in, contacts: contacts}
}

// Admission says how a candidate comes into the register.
type Admission struct {
	TenantID   uuid.UUID
	LocationID uuid.UUID
	// UserID is who named the candidate. Empty means that the visitor did.
	UserID uuid.UUID
	// Verified means that the visitor has just proved to control every contact given.
	Verified bool
}

// Admit returns the visitor's record in the caller's transaction, and makes one if needed.
// Somebody with the same contact and the same name is taken to be the same person. A name
// alone never decides, and the caller must not reveal whether a record existed.
func (s *Service) Admit(ctx context.Context, q *db.Queries, a Admission, c Candidate) (uuid.UUID, error) {
	id, found, err := s.returning(ctx, q, a, c)
	if err != nil {
		return uuid.Nil, err
	}
	organizationID, err := organization(ctx, q, a.TenantID, c.details.Organization)
	if err != nil {
		return uuid.Nil, err
	}
	if !found {
		if id, err = q.InsertVisitor(ctx, db.InsertVisitorParams{
			TenantID: a.TenantID, OrganizationID: organizationID, LocationID: &a.LocationID, FullName: c.details.FullName, Now: s.Now(),
		}); err != nil {
			return uuid.Nil, fmt.Errorf("insert visitor: %w", err)
		}
		for _, k := range c.contacts {
			if err := s.addContact(ctx, q, a.TenantID, id, k); err != nil {
				return uuid.Nil, err
			}
		}
		if err := audit.Record(ctx, q, audit.Event{
			TenantID: a.TenantID, UserID: a.UserID, Visitor: a.UserID == uuid.Nil, Action: "visitor.created", ResourceType: "visitor", ResourceID: id,
		}); err != nil {
			return uuid.Nil, err
		}
	} else if a.Verified && organizationID != nil {
		// Only the visitors themselves can say that they now work elsewhere.
		if err := q.UpdateVisitor(ctx, db.UpdateVisitorParams{TenantID: a.TenantID, ID: id, FullName: c.details.FullName, OrganizationID: organizationID}); err != nil {
			return uuid.Nil, fmt.Errorf("update visitor: %w", err)
		}
	}
	if !a.Verified {
		return id, nil
	}
	all, err := s.contactsOf(ctx, q, a.TenantID, id)
	if err != nil {
		return uuid.Nil, err
	}
	for _, k := range all[id] {
		if k.verified == nil && slices.ContainsFunc(c.contacts, func(w known) bool { return w.kind == k.kind && w.value == k.value }) {
			if err := q.VerifyVisitorContact(ctx, db.VerifyVisitorContactParams{TenantID: a.TenantID, ID: k.id, Now: s.Now()}); err != nil {
				return uuid.Nil, fmt.Errorf("verify contact: %w", err)
			}
		}
	}
	return id, nil
}

func (s *Service) returning(ctx context.Context, q *db.Queries, a Admission, c Candidate) (uuid.UUID, bool, error) {
	for _, k := range c.contacts {
		id, err := q.FindReturningVisitor(ctx, db.FindReturningVisitorParams{
			TenantID: a.TenantID, FullName: c.details.FullName, ContactType: string(k.kind), LookupHmac: k.hash,
		})
		if err == nil {
			return id, true, nil
		}
		if !database.IsNotFound(err) {
			return uuid.Nil, false, fmt.Errorf("find returning visitor: %w", err)
		}
	}
	return uuid.Nil, false, nil
}

// Reach returns the main contact of a visitor, for a message. There may be none.
func (s *Service) Reach(ctx context.Context, q *db.Queries, tenantID, id uuid.UUID) (kind contact.Type, value string, ok bool, err error) {
	all, err := s.contactsOf(ctx, q, tenantID, id)
	if err != nil || len(all[id]) == 0 {
		return "", "", false, err
	}
	return all[id][0].kind, all[id][0].value, true, nil
}

// Find checks that somebody may reach a visitor with a permission.
func (s *Service) Find(ctx context.Context, q *db.Queries, p *rbac.Principal, permission rbac.Permission, id uuid.UUID) error {
	_, err := s.find(ctx, q, p, permission, id)
	return err
}

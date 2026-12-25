// Package pass issues the passes that open a gate, and withdraws them. A pass belongs to one
// person on one approved booking, and lets them in once. See ADR-0009.
package pass

import (
	"context"
	"crypto/rand"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/pradiptac/smartgate/backend/internal/apperr"
	"github.com/pradiptac/smartgate/backend/internal/audit"
	"github.com/pradiptac/smartgate/backend/internal/database"
	"github.com/pradiptac/smartgate/backend/internal/database/db"
	"github.com/pradiptac/smartgate/backend/internal/outbox"
	"github.com/pradiptac/smartgate/backend/internal/ratelimit"
	"github.com/pradiptac/smartgate/backend/internal/rbac"
	"github.com/pradiptac/smartgate/backend/internal/secrets"
	"github.com/pradiptac/smartgate/backend/internal/storage"
)

// Why a pass was withdrawn.
const (
	CauseStaff     = "staff"
	CauseReplaced  = "replaced"
	CauseMoved     = "moved"
	CauseCancelled = "cancelled"
)

// EventTellVisitor tells the visitor about a new pass, or about one that was withdrawn.
const EventTellVisitor = "pass.tell_visitor"

// Message is the payload of EventTellVisitor. The pass itself says whether it is still good.
type Message struct {
	PassID uuid.UUID `json:"pass_id"`
}

var (
	errNotApproved = apperr.Conflict("BOOKING_NOT_APPROVED", "Only an approved visit has passes.")
	errOver        = apperr.Conflict("BOOKING_CLOSED", "This visit is over, so it needs no pass any more.")
	errCameIn      = apperr.Conflict("VISIT_STARTED", "This person has already come in. Each person can enter once for a visit.")
	errNotActive   = apperr.Conflict("PASS_NOT_ACTIVE", "This pass is no longer valid.")
	errRestricted  = apperr.Conflict("VISITOR_RESTRICTED", "This person is on the restriction list, so they cannot get a pass.")
	errIdentity    = apperr.Conflict("IDENTITY_REQUIRED", "Check the identity document of this person before you print the card.")
)

const maxReason = 300

// Service manages passes.
type Service struct {
	DB            *database.DB
	Box           *secrets.Box
	Limiter       *ratelimit.Limiter
	Store         *storage.Store
	VisitorWebURL string
	Now           func() time.Time
}

// By is who causes a change to a pass. The zero value is the system.
type By struct {
	UserID  uuid.UUID
	Visitor bool
}

func (b By) user() *uuid.UUID {
	if b.UserID == uuid.Nil {
		return nil
	}
	return &b.UserID
}

// Token returns the secret in the QR code of a pass. It comes from the random ID of the pass
// and a key that the database does not have: the database keeps a hash only, and the API can
// still show the code again when the visitor opens their pass. See ADR-0009.
func Token(box *secrets.Box, tenantID, id uuid.UUID) (token string, hash []byte) {
	return box.DerivedTenantToken(tenantID, "visitor-pass", id)
}

// URL is what the QR code says: the page that shows the pass. The token is in the fragment,
// which browsers never send to a server.
func URL(visitorWebURL, token string) string {
	return strings.TrimSuffix(visitorWebURL, "/") + "/p#" + token
}

// newNumber returns a number to read out over the phone. It has no letters that look like
// digits, says nothing about how many visitors there are, and opens nothing.
func newNumber() string {
	const alphabet = "23456789ABCDEFGHJKMNPQRSTUVWXYZ"
	var out strings.Builder
	random := make([]byte, 1)
	for out.Len() < 9 {
		if out.Len() == 4 {
			out.WriteByte('-')
		}
		// rand.Read never fails. A byte that does not divide evenly is drawn again.
		if _, _ = rand.Read(random); int(random[0]) < 256-256%len(alphabet) {
			out.WriteByte(alphabet[int(random[0])%len(alphabet)])
		}
	}
	return out.String()
}

func (s *Service) history(ctx context.Context, q *db.Queries, tenantID, id uuid.UUID, action string, by By, replaces *uuid.UUID, reason *string) error {
	if err := q.InsertPassHistory(ctx, db.InsertPassHistoryParams{
		TenantID: tenantID, PassID: id, Action: action, ReplacesPassID: replaces, ActorUserID: by.user(), Reason: reason, Now: s.Now(),
	}); err != nil {
		return fmt.Errorf("write pass history: %w", err)
	}
	return nil
}

// record writes the audit entry. It has no names and no remarks: the audit log can never be
// corrected. The history of the pass has the remarks.
func record(ctx context.Context, q *db.Queries, tenantID, id uuid.UUID, action string, by By, after map[string]any) error {
	return audit.Record(ctx, q, audit.Event{
		TenantID: tenantID, UserID: by.UserID, Visitor: by.Visitor, Action: "pass." + action, ResourceType: "pass", ResourceID: id, After: after,
	})
}

func (s *Service) issue(ctx context.Context, q *db.Queries, tenantID, bookingID, personID uuid.UUID, by By, replaces *uuid.UUID, reason *string) (uuid.UUID, error) {
	id := uuid.New()
	_, hash := Token(s.Box, tenantID, id)
	issued, err := q.InsertPass(ctx, db.InsertPassParams{
		ID: id, TenantID: tenantID, BookingID: bookingID, BookingVisitorID: personID, PassNumber: newNumber(), TokenHash: hash, Now: s.Now(),
	})
	if err != nil {
		return id, fmt.Errorf("insert pass: %w", err)
	}
	action := "issued"
	after := map[string]any{"booking_id": bookingID, "valid_from": issued.ValidFrom, "valid_until": issued.ValidUntil}
	if replaces != nil {
		action, after["replaces_pass_id"] = "reissued", replaces
	}
	if err := s.history(ctx, q, tenantID, id, action, by, replaces, reason); err != nil {
		return id, err
	}
	return id, record(ctx, q, tenantID, id, action, by, after)
}

// IssueAll gives a pass to everybody on an approved booking who has none. The caller has
// locked the booking.
func (s *Service) IssueAll(ctx context.Context, q *db.Queries, tenantID, bookingID uuid.UUID, by By) error {
	people, err := q.ListPeopleWithoutPass(ctx, db.ListPeopleWithoutPassParams{TenantID: tenantID, BookingID: bookingID, Now: s.Now()})
	if err != nil {
		return fmt.Errorf("list people: %w", err)
	}
	for _, personID := range people {
		if _, err := s.issue(ctx, q, tenantID, bookingID, personID, by, nil, nil); err != nil {
			return err
		}
	}
	return nil
}

// RevokeAll withdraws the passes of a booking before it changes. The database refuses the
// change otherwise.
func (s *Service) RevokeAll(ctx context.Context, q *db.Queries, tenantID, bookingID uuid.UUID, cause string, by By) error {
	return s.revoke(ctx, q, db.RevokePassesParams{TenantID: tenantID, BookingID: bookingID, Cause: cause}, by)
}

func (s *Service) revoke(ctx context.Context, q *db.Queries, which db.RevokePassesParams, by By) error {
	which.Now, which.RevokedBy = s.Now(), by.user()
	ids, err := q.RevokePasses(ctx, which)
	if err != nil {
		return fmt.Errorf("revoke passes: %w", err)
	}
	for _, id := range ids {
		if err := s.history(ctx, q, which.TenantID, id, "revoked", by, nil, which.Reason); err != nil {
			return err
		}
		if err := record(ctx, q, which.TenantID, id, "revoked", by, map[string]any{"cause": which.Cause}); err != nil {
			return err
		}
	}
	return nil
}

// ExpireAll ends the passes that nobody used. The caller has locked the booking.
func (s *Service) ExpireAll(ctx context.Context, q *db.Queries, tenantID, bookingID uuid.UUID) error {
	ids, err := q.ExpirePasses(ctx, db.ExpirePassesParams{TenantID: tenantID, BookingID: bookingID})
	if err != nil {
		return fmt.Errorf("expire passes: %w", err)
	}
	for _, id := range ids {
		if err := s.history(ctx, q, tenantID, id, "expired", By{}, nil, nil); err != nil {
			return err
		}
	}
	return nil
}

// lock finds a booking that a member of staff may act on, and keeps it from changing.
func lock(ctx context.Context, q *db.Queries, p *rbac.Principal, permission rbac.Permission, bookingID uuid.UUID) (db.LockBookingRow, error) {
	b, err := q.LockBooking(ctx, db.LockBookingParams{TenantID: p.TenantID, ID: bookingID})
	if database.IsNotFound(err) {
		return b, apperr.NotFound
	}
	if err != nil {
		return b, fmt.Errorf("lock booking: %w", err)
	}
	if !p.Grants.Can(permission, rbac.Resource{CompanyID: b.CompanyID, LocationID: b.LocationID}) {
		return b, apperr.NotFound
	}
	return b, nil
}

// give issues a pass to one person, in place of the one they have. The old code stops
// working at the same moment. Without an earlier pass no reason is needed.
func (s *Service) give(ctx context.Context, p *rbac.Principal, bookingID, personID uuid.UUID, reason *string) (id uuid.UUID, err error) {
	if !p.Grants.CanSomewhere(rbac.PassIssue) {
		return id, apperr.Forbidden
	}
	problems := apperr.Problems{}
	reason = problems.OptionalText("reason", reason, maxReason)
	if err := problems.Err(); err != nil {
		return id, err
	}
	err = s.DB.InTenant(ctx, p.TenantID, func(q *db.Queries) error {
		b, err := lock(ctx, q, p, rbac.PassIssue, bookingID)
		if err != nil {
			return err
		}
		people, err := q.ListPeoplePasses(ctx, db.ListPeoplePassesParams{TenantID: p.TenantID, BookingID: bookingID})
		if err != nil {
			return fmt.Errorf("list people: %w", err)
		}
		var person *db.ListPeoplePassesRow
		for i := range people {
			if people[i].ID == personID {
				person = &people[i]
			}
		}
		switch {
		case person == nil:
			return apperr.NotFound
		case b.Status != "approved":
			return errNotApproved
		case person.CheckedInAt != nil:
			return errCameIn
		case !s.Now().Before(b.ScheduledEnd):
			return errOver
		case person.PassID != nil && reason == nil:
			return apperr.Problems{"reason": "Say why a new pass is needed."}.Err()
		}
		if restriction, err := q.VisitorRestriction(ctx, db.VisitorRestrictionParams{TenantID: p.TenantID, VisitorID: person.VisitorID, Now: s.Now()}); err != nil {
			return fmt.Errorf("look for a restriction: %w", err)
		} else if restriction == "blocked" {
			return errRestricted
		}
		by := By{UserID: p.UserID}
		which := db.RevokePassesParams{TenantID: p.TenantID, BookingID: bookingID, BookingVisitorID: &personID, Cause: CauseReplaced, Reason: reason}
		if err := s.revoke(ctx, q, which, by); err != nil {
			return err
		}
		if id, err = s.issue(ctx, q, p.TenantID, bookingID, personID, by, person.PassID, reason); err != nil {
			return err
		}
		return s.tell(ctx, q, p.TenantID, id, b.ScheduledEnd)
	})
	return id, err
}

// withdraw revokes one pass. The visit stays approved, so that a new pass can be issued.
func (s *Service) withdraw(ctx context.Context, p *rbac.Principal, id uuid.UUID, reason string) error {
	if !p.Grants.CanSomewhere(rbac.PassRevoke) {
		return apperr.Forbidden
	}
	problems := apperr.Problems{}
	reason = problems.Text("reason", reason, maxReason)
	if err := problems.Err(); err != nil {
		return err
	}
	return s.DB.InTenant(ctx, p.TenantID, func(q *db.Queries) error {
		at, err := q.FindPassBooking(ctx, db.FindPassBookingParams{TenantID: p.TenantID, ID: id})
		if database.IsNotFound(err) {
			return apperr.NotFound
		}
		if err != nil {
			return fmt.Errorf("find pass: %w", err)
		}
		if _, err := lock(ctx, q, p, rbac.PassRevoke, at.BookingID); err != nil {
			return err
		}
		done, err := s.Withdraw(ctx, q, p.TenantID, id, reason, p.UserID)
		if err == nil && !done {
			return errNotActive
		}
		return err
	})
}

// Withdraw revokes a pass for a reason that only staff see, and tells the visitor. It
// reports false if the pass did not work any more.
func (s *Service) Withdraw(ctx context.Context, q *db.Queries, tenantID, id uuid.UUID, reason string, userID uuid.UUID) (bool, error) {
	at, err := q.FindPassBooking(ctx, db.FindPassBookingParams{TenantID: tenantID, ID: id})
	if err != nil {
		return false, fmt.Errorf("find pass: %w", err)
	}
	b, err := q.LockBooking(ctx, db.LockBookingParams{TenantID: tenantID, ID: at.BookingID})
	if err != nil {
		return false, fmt.Errorf("lock booking: %w", err)
	}
	now, err := s.Get(ctx, q, tenantID, id)
	if err != nil || now.Status != "active" {
		return false, err
	}
	which := db.RevokePassesParams{TenantID: tenantID, BookingID: b.ID, BookingVisitorID: &at.BookingVisitorID, Cause: CauseStaff, Reason: &reason}
	if err := s.revoke(ctx, q, which, By{UserID: userID}); err != nil {
		return false, err
	}
	return true, s.tell(ctx, q, tenantID, id, b.ScheduledEnd)
}

func (s *Service) tell(ctx context.Context, q *db.Queries, tenantID, id uuid.UUID, until time.Time) error {
	return outbox.Add(ctx, q, s.Box, outbox.Event{TenantID: tenantID, Type: EventTellVisitor, Payload: Message{PassID: id}, ExpiresAt: until})
}

// Record is a pass with everything that is shown or checked together with it.
type Record = db.ReadPassesRow

func (s *Service) read(ctx context.Context, q *db.Queries, which db.ReadPassesParams) (Record, error) {
	rows, err := q.ReadPasses(ctx, which)
	if err != nil {
		return Record{}, fmt.Errorf("read pass: %w", err)
	}
	if len(rows) != 1 {
		return Record{}, apperr.NotFound
	}
	return rows[0], nil
}

// Find returns the pass that a scanned or opened token belongs to. A token of another
// tenant is not found.
func (s *Service) Find(ctx context.Context, q *db.Queries, tenantID uuid.UUID, token string) (Record, error) {
	return s.read(ctx, q, db.ReadPassesParams{TenantID: tenantID, TokenHash: secrets.HashToken(token)})
}

// State is what a pass is good for at a moment.
type State string

// States of a pass. Only Ready opens a gate, and a gate checks more than this: the place, the
// operator, and who is not allowed in.
const (
	Ready            State = "ready"
	TooEarly         State = "too_early"
	IdentityRequired State = "identity_required"
	IdentityRejected State = "identity_rejected"
	// Used is a pass whose holder is inside. They need it once more, to leave.
	Used    State = "used"
	Left    State = "left"
	Expired State = "expired"
	Revoked State = "revoked"
	// Closed is a pass whose booking no longer stands, or whose tenant is suspended.
	Closed State = "closed"
)

// Check works out the state of a pass. The strictest reason comes first.
func Check(r Record, now time.Time) State {
	switch {
	case r.Status == "revoked":
		return Revoked
	case r.TenantStatus != "active":
		return Closed
	case r.Status == "consumed" && r.LeftAt != nil:
		return Left
	case r.Status == "consumed":
		return Used
	case r.Status == "expired" || !now.Before(r.ValidUntil):
		return Expired
	case r.BookingStatus != "approved":
		return Closed
	case r.IdentityReviewStatus == "rejected":
		return IdentityRejected
	case r.IdentityReviewStatus == "pending":
		return IdentityRequired
	case now.Before(r.ValidFrom):
		return TooEarly
	default:
		return Ready
	}
}

// shows reports whether the holder may still see whose pass it is, and its code. After entry
// they need the code again to leave.
func (s State) shows() bool { return s != Expired && s != Revoked && s != Closed && s != Left }

// Lookup returns the pass with a number, as staff read it from a phone or a card.
func (s *Service) Lookup(ctx context.Context, q *db.Queries, tenantID uuid.UUID, number string) (Record, error) {
	number = strings.ToUpper(strings.TrimSpace(number))
	return s.read(ctx, q, db.ReadPassesParams{TenantID: tenantID, PassNumber: &number})
}

// Get returns a pass by its ID.
func (s *Service) Get(ctx context.Context, q *db.Queries, tenantID, id uuid.UUID) (Record, error) {
	return s.read(ctx, q, db.ReadPassesParams{TenantID: tenantID, ID: &id})
}

// Use spends a pass on its one entry. It reports false if somebody else was faster, or if the
// pass is no longer good. The caller opens the visit in the same transaction.
func (s *Service) Use(ctx context.Context, q *db.Queries, tenantID, id uuid.UUID) (bool, error) {
	n, err := q.ConsumePass(ctx, db.ConsumePassParams{TenantID: tenantID, ID: id, Now: s.Now()})
	if err != nil {
		return false, fmt.Errorf("use pass: %w", err)
	}
	return n == 1, nil
}

// Link is the pass of one person, for a message or a page.
type Link struct {
	PassID uuid.UUID
	Name   string
	Number string
	Token  string
}

// Links returns the active passes of a booking.
func Links(ctx context.Context, q *db.Queries, box *secrets.Box, tenantID, bookingID uuid.UUID) ([]Link, error) {
	rows, err := q.ReadPasses(ctx, db.ReadPassesParams{TenantID: tenantID, BookingID: &bookingID})
	if err != nil {
		return nil, fmt.Errorf("read passes: %w", err)
	}
	links := make([]Link, len(rows))
	for i, r := range rows {
		token, _ := Token(box, tenantID, r.ID)
		links[i] = Link{PassID: r.ID, Name: r.FullName, Number: r.PassNumber, Token: token}
	}
	return links, nil
}

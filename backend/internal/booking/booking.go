// Package booking takes a visit from the request to the decision: who comes, whom they
// meet and when. An approval issues the passes. See ADR-0008 and ADR-0009.
package booking

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/pradiptac/smartgate/backend/internal/apperr"
	"github.com/pradiptac/smartgate/backend/internal/audit"
	"github.com/pradiptac/smartgate/backend/internal/contact"
	"github.com/pradiptac/smartgate/backend/internal/database"
	"github.com/pradiptac/smartgate/backend/internal/database/db"
	"github.com/pradiptac/smartgate/backend/internal/document"
	"github.com/pradiptac/smartgate/backend/internal/entitlement"
	"github.com/pradiptac/smartgate/backend/internal/outbox"
	"github.com/pradiptac/smartgate/backend/internal/pass"
	"github.com/pradiptac/smartgate/backend/internal/ratelimit"
	"github.com/pradiptac/smartgate/backend/internal/rbac"
	"github.com/pradiptac/smartgate/backend/internal/secrets"
	"github.com/pradiptac/smartgate/backend/internal/tenant"
	"github.com/pradiptac/smartgate/backend/internal/visitor"
)

// Statuses of a booking. The database lists the allowed changes (migration 00006).
const (
	Pending   = "pending_approval"
	Approved  = "approved"
	Rejected  = "rejected"
	Cancelled = "cancelled"
	Expired   = "expired"
	NoShow    = "no_show"
	Completed = "completed"
)

// Where a booking comes from.
const (
	online     = "online"
	invitation = "invitation"
	reception  = "reception"
	walkIn     = "walk_in"
)

const (
	maxAhead      = 90 * 24 * time.Hour
	maxLength     = 7 * 24 * time.Hour
	maxCompanions = 10
	maxDocuments  = 5
	maxComment    = 300
	// lateness allows for clocks that differ and forms that take a while.
	lateness = 10 * time.Minute
)

var (
	errNotWaiting = apperr.Conflict("BOOKING_CLOSED", "This visit was cancelled or has expired, so it cannot be changed any more.")
	errChanged    = apperr.Conflict("BOOKING_CHANGED", "This visit has changed since you opened it. Look at it again before you answer.")
	errAnswered   = apperr.Conflict("ALREADY_ANSWERED", "Somebody has already answered this request.")
	errExpired    = apperr.Conflict("BOOKING_EXPIRED", "The time to answer this request has run out. Ask the visitor to book again.")
	errInactive   = apperr.Conflict("HOST_INACTIVE", "The person to meet is no longer active, so they cannot answer.")
	errRestricted = apperr.Conflict("VISITOR_RESTRICTED", "Somebody on this visit is on the restriction list, so the visit is not possible.")
	// errOnline is what the visitor hears. Why is for the organization to say.
	errOnline  = apperr.New(http.StatusForbidden, "BOOKING_NOT_POSSIBLE", "This visit cannot be booked online. Please call the organization.")
	errStarted = apperr.Conflict("VISIT_STARTED", "The visitor has already arrived, so the visit cannot be changed.")
)

// Service manages bookings.
type Service struct {
	DB        *database.DB
	Box       *secrets.Box
	Limiter   *ratelimit.Limiter
	Tenants   *tenant.Service
	Contacts  *contact.Service
	Visitors  *visitor.Service
	Documents *document.Service
	Passes    *pass.Service
	Now       func() time.Time
}

// LinkToken returns the token that lets a visitor follow one booking.
func LinkToken(box *secrets.Box, tenantID, id uuid.UUID) (token string, hash []byte) {
	return box.DerivedTenantToken(tenantID, "booking-link", id)
}

// actor is who changes a booking.
type actor struct {
	kind string
	// userID is empty for a visitor and for the system.
	userID uuid.UUID
}

const (
	byVisitor = "visitor"
	byHost    = "host"
	byStaff   = "staff"
	bySystem  = "system"
)

func (a actor) user() *uuid.UUID {
	if a.userID == uuid.Nil {
		return nil
	}
	return &a.userID
}

// holder is the same person as far as passes are concerned.
func (a actor) holder() pass.By { return pass.By{UserID: a.userID, Visitor: a.kind == byVisitor} }

// record leaves names and comments out: the audit log can never be corrected or erased.
func (a actor) record(ctx context.Context, q *db.Queries, tenantID, id uuid.UUID, action string, before, after map[string]any) error {
	return audit.Record(ctx, q, audit.Event{
		TenantID: tenantID, UserID: a.userID, Visitor: a.kind == byVisitor, Action: "booking." + action,
		ResourceType: "booking", ResourceID: id, Before: before, After: after,
	})
}

// visit is what every kind of booking has to say.
type visit struct {
	LocationID uuid.UUID  `json:"location_id"`
	Purpose    string     `json:"purpose"`
	Start      time.Time  `json:"scheduled_start"`
	End        time.Time  `json:"scheduled_end"`
	CategoryID *uuid.UUID `json:"category_id"`
	Companions []struct {
		FullName string `json:"full_name"`
	} `json:"companions"`
}

func (s *Service) checkTimes(p apperr.Problems, start, end time.Time) {
	now := s.Now()
	p.Check(start.After(now.Add(-lateness)), "scheduled_start", "Choose a time that is still ahead.")
	p.Check(start.Before(now.Add(maxAhead)), "scheduled_start", "Choose a day within the next 90 days.")
	p.Check(end.After(start) && end.After(now), "scheduled_end", "Choose a time after the start of the visit.")
	p.Check(end.Sub(start) <= maxLength, "scheduled_end", "A visit can last 7 days at most.")
}

// check returns the companions, whose names are all that is known of them.
func (s *Service) check(p apperr.Problems, tenantID uuid.UUID, v *visit) []visitor.Candidate {
	v.Purpose = p.Text("purpose", v.Purpose, 200)
	s.checkTimes(p, v.Start, v.End)
	p.Check(len(v.Companions) <= maxCompanions, "companions", fmt.Sprintf("Bring at most %d people.", maxCompanions))
	companions := []visitor.Candidate{}
	for _, c := range v.Companions[:min(len(v.Companions), maxCompanions)] {
		inner := apperr.Problems{}
		companions = append(companions, s.Visitors.Candidate(inner, tenantID, visitor.Details{FullName: c.FullName}))
		p.Check(len(inner) == 0, "companions", "Enter the name of everyone who comes along.")
	}
	return companions
}

// request is a booking about to be written.
type request struct {
	visit
	id         uuid.UUID
	source     string
	by         actor
	hostID     uuid.UUID
	visitorID  uuid.UUID
	companions []visitor.Candidate
	documents  func(q *db.Queries, personID uuid.UUID) error
}

// place checks where the visit is, and what kind of visit. It says whether an identity
// document is needed.
func (s *Service) place(ctx context.Context, q *db.Queries, tenantID uuid.UUID, v visit) (at db.GetActiveLocationRow, needsDocument bool, err error) {
	at, err = q.GetActiveLocation(ctx, db.GetActiveLocationParams{TenantID: tenantID, ID: v.LocationID})
	if database.IsNotFound(err) {
		return at, false, apperr.Problems{"location_id": "Choose a location."}.Err()
	}
	if err != nil {
		return at, false, fmt.Errorf("find location: %w", err)
	}
	if v.CategoryID == nil {
		return at, true, nil
	}
	categories, err := q.ListActiveCategories(ctx, tenantID)
	if err != nil {
		return at, false, fmt.Errorf("list categories: %w", err)
	}
	for _, c := range categories {
		if c.ID == *v.CategoryID {
			return at, c.RequiresDocument, nil
		}
	}
	return at, false, apperr.Problems{"category_id": "Choose a type of visit."}.Err()
}

func host(ctx context.Context, q *db.Queries, tenantID uuid.UUID, v visit, id uuid.UUID, public bool) error {
	_, err := q.GetHost(ctx, db.GetHostParams{TenantID: tenantID, ID: id, Public: public, LocationID: v.LocationID})
	if database.IsNotFound(err) {
		return apperr.Problems{"meeting_employee_id": "Choose the person to meet from the list."}.Err()
	}
	if err != nil {
		return fmt.Errorf("find host: %w", err)
	}
	return nil
}

// submit writes a booking and asks the meeting person. It returns the open approval.
func (s *Service) submit(ctx context.Context, q *db.Queries, tenantID uuid.UUID, r request, needsDocument bool) (uuid.UUID, error) {
	now := s.Now()
	if err := entitlement.Open(ctx, q, tenantID, now); err != nil {
		return uuid.Nil, err
	}
	_, hash := LinkToken(s.Box, tenantID, r.id)
	if err := q.InsertBooking(ctx, db.InsertBookingParams{
		ID: r.id, TenantID: tenantID, VisitorID: r.visitorID, EmployeeID: r.hostID, LocationID: r.LocationID, CategoryID: r.CategoryID,
		Source: r.source, Purpose: r.Purpose, ScheduledStart: r.Start, ScheduledEnd: r.End, PublicTokenHash: hash, CreatedBy: r.by.user(), Now: now,
	}); err != nil {
		return uuid.Nil, fmt.Errorf("insert booking: %w", err)
	}
	people := []uuid.UUID{r.visitorID}
	for _, c := range r.companions {
		id, err := s.Visitors.Admit(ctx, q, visitor.Admission{TenantID: tenantID, LocationID: r.LocationID, UserID: r.by.userID}, c)
		if err != nil {
			return uuid.Nil, err
		}
		people = append(people, id)
	}
	identity := "not_required"
	if needsDocument {
		identity = "pending"
	}
	for i, visitorID := range people {
		personID := uuid.New()
		if err := q.InsertBookingVisitor(ctx, db.InsertBookingVisitorParams{
			ID: personID, TenantID: tenantID, BookingID: r.id, VisitorID: visitorID, IsPrimary: i == 0, IdentityReviewStatus: identity, Now: now,
		}); err != nil {
			return uuid.Nil, fmt.Errorf("insert booking visitor: %w", err)
		}
		if i == 0 && r.documents != nil {
			if err := r.documents(q, personID); err != nil {
				return uuid.Nil, err
			}
		}
	}
	if err := s.allowed(ctx, q, tenantID, r.id); err != nil {
		if r.by.kind == byVisitor {
			return uuid.Nil, errOnline
		}
		return uuid.Nil, err
	}
	if err := s.keep(ctx, q, tenantID, r.id, r.End); err != nil {
		return uuid.Nil, err
	}
	if err := s.history(ctx, q, tenantID, r.id, nil, Pending, r.by, nil); err != nil {
		return uuid.Nil, err
	}
	approvalID, err := s.ask(ctx, q, tenantID, r.id, r.hostID, r.End)
	if err != nil {
		return uuid.Nil, err
	}
	return approvalID, r.by.record(ctx, q, tenantID, r.id, "created", nil, map[string]any{
		"source": r.source, "employee_id": r.hostID, "location_id": r.LocationID, "scheduled_start": r.Start, "scheduled_end": r.End, "people": len(people),
	})
}

// allowed checks everybody on a booking against the restriction list. Companions are known
// by name only, so the list finds them only if reception has recorded a contact.
func (s *Service) allowed(ctx context.Context, q *db.Queries, tenantID, id uuid.UUID) error {
	blocked, err := q.HasBlockedVisitor(ctx, db.HasBlockedVisitorParams{TenantID: tenantID, BookingID: id, Now: s.Now()})
	if err != nil {
		return fmt.Errorf("look for restrictions: %w", err)
	}
	if blocked {
		return errRestricted
	}
	return nil
}

// keep makes sure that no record of a visit is deleted before the visit.
func (s *Service) keep(ctx context.Context, q *db.Queries, tenantID, id uuid.UUID, end time.Time) error {
	if err := q.KeepDocumentsUntilVisit(ctx, db.KeepDocumentsUntilVisitParams{TenantID: tenantID, BookingID: &id}); err != nil {
		return fmt.Errorf("extend document retention: %w", err)
	}
	if err := q.ExtendVisitorRetention(ctx, db.ExtendVisitorRetentionParams{TenantID: tenantID, BookingID: id, VisitEnd: end}); err != nil {
		return fmt.Errorf("extend visitor retention: %w", err)
	}
	return nil
}

func (s *Service) history(ctx context.Context, q *db.Queries, tenantID, id uuid.UUID, from *string, to string, by actor, reason *string) error {
	return addHistory(ctx, q, tenantID, id, from, to, by, reason, s.Now())
}

func addHistory(ctx context.Context, q *db.Queries, tenantID, id uuid.UUID, from *string, to string, by actor, reason *string, now time.Time) error {
	if err := q.InsertBookingHistory(ctx, db.InsertBookingHistoryParams{
		TenantID: tenantID, BookingID: id, FromStatus: from, ToStatus: to, ChangedBy: by.user(), Reason: reason, Now: now,
	}); err != nil {
		return fmt.Errorf("write history: %w", err)
	}
	return nil
}

// ask opens a request to the meeting person, with a deadline, and tells them.
func (s *Service) ask(ctx context.Context, q *db.Queries, tenantID, id, hostID uuid.UUID, end time.Time) (uuid.UUID, error) {
	policy, err := q.GetBookingPolicy(ctx, tenantID)
	if err != nil {
		return uuid.Nil, fmt.Errorf("read policy: %w", err)
	}
	now := s.Now()
	deadline := now.Add(time.Duration(policy.ApprovalExpiryMinutes) * time.Minute)
	if end.Before(deadline) {
		deadline = end
	}
	approvalID := uuid.New()
	if err := q.InsertApproval(ctx, db.InsertApprovalParams{
		ID: approvalID, TenantID: tenantID, BookingID: id, ApproverEmployeeID: hostID, ExpiresAt: deadline, Now: now,
	}); err != nil {
		return uuid.Nil, fmt.Errorf("insert approval: %w", err)
	}
	for _, e := range []outbox.Event{
		hostEvent(tenantID, HostMessage{BookingID: id, About: AboutRequest, ApprovalID: approvalID}, time.Time{}, deadline),
		hostEvent(tenantID, HostMessage{BookingID: id, About: AboutWaiting, ApprovalID: approvalID}, now.Add(deadline.Sub(now)/2), deadline),
		{TenantID: tenantID, Type: EventExpire, Payload: expiry{ApprovalID: approvalID}, NotBefore: deadline, MaxAttempts: jobAttempts},
	} {
		if err := outbox.Add(ctx, q, s.Box, e); err != nil {
			return uuid.Nil, err
		}
	}
	return approvalID, nil
}

// lock finds a booking and keeps it from changing until the transaction ends.
func lock(ctx context.Context, q *db.Queries, tenantID, id uuid.UUID) (db.LockBookingRow, error) {
	b, err := q.LockBooking(ctx, db.LockBookingParams{TenantID: tenantID, ID: id})
	if database.IsNotFound(err) {
		return b, apperr.NotFound
	}
	if err != nil {
		return b, fmt.Errorf("lock booking: %w", err)
	}
	return b, nil
}

// changeable reports why a visit can no longer be cancelled or moved.
func (s *Service) changeable(ctx context.Context, q *db.Queries, b db.LockBookingRow) error {
	if b.Status != Pending && b.Status != Approved || !s.Now().Before(b.ScheduledEnd) {
		return errNotWaiting
	}
	started, err := q.HasVisitSession(ctx, db.HasVisitSessionParams{TenantID: b.TenantID, BookingID: b.ID})
	if err != nil {
		return fmt.Errorf("look for a visit: %w", err)
	}
	if started {
		return errStarted
	}
	return nil
}

func hosts(p *rbac.Principal, b db.LockBookingRow) bool {
	return p.EmployeeID != nil && *p.EmployeeID == b.EmployeeID
}

func resource(b db.LockBookingRow) rbac.Resource {
	return rbac.Resource{CompanyID: b.CompanyID, LocationID: b.LocationID}
}

// comment tidies an optional remark, or a reason if it is required.
func comment(text *string, field string, required bool) (*string, error) {
	problems := apperr.Problems{}
	tidy := problems.OptionalText(field, text, maxComment)
	problems.Check(tidy != nil || !required, field, "Say why.")
	return tidy, problems.Err()
}

type policyView struct {
	BookingEnabled      bool    `json:"booking_enabled"`
	ApprovalExpiryHours int32   `json:"approval_expiry_hours"`
	PrivacyNotice       *string `json:"privacy_notice"`
}

const maxNotice = 5000

// setPolicy changes the rules for bookings. A changed privacy notice becomes a new version,
// so that it stays clear what a visitor accepted.
func (s *Service) setPolicy(ctx context.Context, p *rbac.Principal, in policyView) error {
	if err := p.Require(rbac.SettingsManage, rbac.Resource{}); err != nil {
		return err
	}
	problems := apperr.Problems{}
	problems.Check(in.ApprovalExpiryHours >= 1 && in.ApprovalExpiryHours <= 30*24, "approval_expiry_hours", "Enter a number of hours from 1 to 720.")
	if in.PrivacyNotice != nil {
		text := strings.TrimSpace(strings.ReplaceAll(*in.PrivacyNotice, "\r\n", "\n"))
		problems.Check(len([]rune(text)) <= maxNotice, "privacy_notice", fmt.Sprintf("Use up to %d characters.", maxNotice))
		problems.Check(!strings.Contains(text, "\x00"), "privacy_notice", "Remove hidden characters.")
		if in.PrivacyNotice = &text; text == "" {
			in.PrivacyNotice = nil
		}
	}
	if err := problems.Err(); err != nil {
		return err
	}
	return s.DB.InTenant(ctx, p.TenantID, func(q *db.Queries) error {
		old, err := q.LockBookingPolicy(ctx, p.TenantID)
		if err != nil {
			return fmt.Errorf("lock policy: %w", err)
		}
		version := old.PrivacyNoticeVersion
		if (old.PrivacyNotice == nil) != (in.PrivacyNotice == nil) || in.PrivacyNotice != nil && *in.PrivacyNotice != *old.PrivacyNotice {
			version++
		}
		if err := q.UpdateBookingPolicy(ctx, db.UpdateBookingPolicyParams{
			TenantID: p.TenantID, PublicBookingEnabled: in.BookingEnabled, ApprovalExpiryMinutes: in.ApprovalExpiryHours * 60,
			PrivacyNotice: in.PrivacyNotice, PrivacyNoticeVersion: version,
		}); err != nil {
			return fmt.Errorf("update policy: %w", err)
		}
		return audit.Record(ctx, q, audit.Event{
			TenantID: p.TenantID, UserID: p.UserID, Action: "settings.booking_policy_updated", ResourceType: "tenant", ResourceID: p.TenantID,
			Before: map[string]any{"booking_enabled": old.PublicBookingEnabled, "approval_expiry_minutes": old.ApprovalExpiryMinutes, "privacy_notice_version": old.PrivacyNoticeVersion},
			After:  map[string]any{"booking_enabled": in.BookingEnabled, "approval_expiry_minutes": in.ApprovalExpiryHours * 60, "privacy_notice_version": version},
		})
	})
}

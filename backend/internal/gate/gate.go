// Package gate decides who may come in and go out. A scan only shows what the pass is good
// for. Somebody at the gate then looks at the person and confirms, and that is what opens
// or ends a visit. See ADR-0010.
package gate

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/pradiptac/smartgate/backend/internal/apperr"
	"github.com/pradiptac/smartgate/backend/internal/audit"
	"github.com/pradiptac/smartgate/backend/internal/booking"
	"github.com/pradiptac/smartgate/backend/internal/database"
	"github.com/pradiptac/smartgate/backend/internal/database/db"
	"github.com/pradiptac/smartgate/backend/internal/metrics"
	"github.com/pradiptac/smartgate/backend/internal/pass"
	"github.com/pradiptac/smartgate/backend/internal/ratelimit"
	"github.com/pradiptac/smartgate/backend/internal/rbac"
	"github.com/pradiptac/smartgate/backend/internal/storage"
	"github.com/pradiptac/smartgate/backend/internal/visitor"
)

// Directions through a gate.
const (
	entry = "entry"
	exit  = "exit"
)

// Code is the outcome of a check. Clients rely on these, and the gate events keep them.
type Code string

// Outcomes. All but the first two refuse the person.
const (
	Valid             Code = "PASS_VALID"
	AlreadyDone       Code = "ALREADY_RECORDED"
	Unknown           Code = "PASS_UNKNOWN"
	Revoked           Code = "PASS_REVOKED"
	Expired           Code = "PASS_EXPIRED"
	TooEarly          Code = "PASS_TOO_EARLY"
	AlreadyUsed       Code = "PASS_ALREADY_USED"
	BookingClosed     Code = "BOOKING_CLOSED"
	IdentityRequired  Code = "IDENTITY_REQUIRED"
	IdentityRejected  Code = "IDENTITY_REJECTED"
	WrongLocation     Code = "WRONG_LOCATION"
	VisitorRestricted Code = "VISITOR_RESTRICTED"
	NotInside         Code = "NOT_INSIDE"
	AlreadyOut        Code = "ALREADY_CHECKED_OUT"
)

// messages tell the person at the gate what to do next.
var messages = map[Code]string{
	Unknown:           "This is not a pass of your organization. Send the person to reception.",
	Revoked:           "This pass was withdrawn. Ask for the newest one, or send the person to reception.",
	Expired:           "The time of this visit is over. Send the person to reception.",
	TooEarly:          "This pass does not work yet.",
	AlreadyUsed:       "This pass has already been used to come in. Each pass works for one entry.",
	BookingClosed:     "This visit was cancelled or is over.",
	IdentityRequired:  "Reception has to check the identity document first.",
	IdentityRejected:  "The identity document was not accepted. Send the person to reception.",
	WrongLocation:     "This pass is for another location.",
	VisitorRestricted: "This person is not allowed in. Call your supervisor.",
	NotInside:         "This person has not been recorded as coming in.",
	AlreadyOut:        "This person has already been recorded as leaving.",
}

// Explain says in words why a gate refused somebody. It is empty for an entry or exit.
func Explain(code string) string { return messages[Code(code)] }

var ofState = map[pass.State]Code{
	pass.Ready: Valid, pass.TooEarly: TooEarly, pass.IdentityRequired: IdentityRequired, pass.IdentityRejected: IdentityRejected,
	pass.Used: AlreadyUsed, pass.Left: AlreadyUsed, pass.Expired: Expired, pass.Revoked: Revoked, pass.Closed: BookingClosed,
}

var (
	errClosed      = apperr.Conflict("GATE_CLOSED", "This gate is not in use.")
	errDirection   = apperr.Conflict("GATE_DIRECTION", "This gate does not work in that direction.")
	errDevice      = apperr.New(http.StatusForbidden, "DEVICE_NOT_REGISTERED", "This device is not registered for scanning.")
	errPending     = apperr.New(http.StatusForbidden, "DEVICE_PENDING", "This device is waiting for approval.")
	errDeviceGate  = apperr.New(http.StatusForbidden, "DEVICE_NOT_AT_GATE", "This device may not scan at this gate.")
	errKeyMissing  = apperr.New(http.StatusBadRequest, "MALFORMED_REQUEST", "Send an Idempotency-Key of 8 to 200 characters.")
	errKeyReused   = apperr.New(http.StatusUnprocessableEntity, "IDEMPOTENCY_KEY_REUSED", "This key was used for another request.")
	scansPerPerson = ratelimit.Rule{Name: "gate-scan", Limit: 300, Window: 5 * time.Minute}
)

const (
	maxReason = 300
	// photoLink is how long the photograph can be loaded after a scan.
	photoLink = 5 * time.Minute
)

// Service runs the gates.
type Service struct {
	DB      *database.DB
	Limiter *ratelimit.Limiter
	Store   *storage.Store
	Passes  *pass.Service
	Now     func() time.Time
}

// station is a gate with whoever works at it.
type station struct {
	db.GetStationRow
	who *rbac.Principal
}

// at opens a gate for somebody. A scan needs a device that was approved for this gate, and
// the database is asked each time, so that a revoked device stops at once.
func (s *Service) at(ctx context.Context, q *db.Queries, p *rbac.Principal, permission rbac.Permission, gateID uuid.UUID, direction string, needsDevice bool) (station, error) {
	g, err := q.GetStation(ctx, db.GetStationParams{TenantID: p.TenantID, ID: gateID, DeviceID: p.DeviceID})
	if database.IsNotFound(err) {
		return station{}, apperr.NotFound
	}
	if err != nil {
		return station{}, fmt.Errorf("find gate: %w", err)
	}
	if err := p.Require(permission, rbac.Resource{CompanyID: g.CompanyID, LocationID: g.LocationID, GateID: g.ID}); err != nil {
		return station{}, err
	}
	switch {
	case needsDevice && (p.DeviceID == nil || p.DeviceStatus == "revoked"):
		return station{}, errDevice
	case needsDevice && p.DeviceStatus == "pending":
		return station{}, errPending
	case needsDevice && !g.DeviceAllowed:
		return station{}, errDeviceGate
	case !g.IsOpen && needsDevice:
		return station{}, errClosed
	case g.GateType != "both" && g.GateType != direction && needsDevice:
		return station{}, errDirection
	}
	return station{GetStationRow: g, who: p}, nil
}

// judge decides about a pass at a gate. The booking has to be locked if the answer is to be
// acted on.
func (s *Service) judge(ctx context.Context, q *db.Queries, g station, direction string, r pass.Record) (Code, error) {
	if r.LocationID != g.LocationID {
		return WrongLocation, nil
	}
	if direction == exit {
		switch {
		case r.VisitID == nil:
			return NotInside, nil
		case r.LeftAt != nil:
			return AlreadyOut, nil
		}
		return Valid, nil
	}
	state := pass.Check(r, s.Now())
	if state == pass.Used || state == pass.Left {
		return AlreadyUsed, nil
	}
	restriction, err := q.VisitorRestriction(ctx, db.VisitorRestrictionParams{TenantID: g.who.TenantID, VisitorID: r.VisitorID, Now: s.Now()})
	if err != nil {
		return "", fmt.Errorf("look for a restriction: %w", err)
	}
	if restriction == visitor.Blocked {
		return VisitorRestricted, nil
	}
	return ofState[state], nil
}

// scan is what a client sends about a pass.
type scan struct {
	GateID    uuid.UUID `json:"gate_id"`
	Direction string    `json:"direction"`
	// Token is what the scanner read: the token, or the whole address in the code.
	Token string `json:"qr_token"`
	// Number stands in for a code that cannot be scanned, for those who may do that.
	Number string `json:"pass_number"`
}

func (in *scan) check() error {
	problems := apperr.Problems{}
	problems.Check(in.Direction == entry || in.Direction == exit, "direction", "Choose entry or exit.")
	if _, token, found := strings.Cut(in.Token, "#"); found {
		in.Token = token
	}
	in.Token, in.Number = strings.TrimSpace(in.Token), strings.TrimSpace(in.Number)
	problems.Check((in.Token == "") != (in.Number == ""), "qr_token", "Send the code or the number of a pass.")
	return problems.Err()
}

// find looks a pass up. An unknown one is not an error: it is a scan that is refused.
func (s *Service) find(ctx context.Context, q *db.Queries, tenantID uuid.UUID, in scan) (r pass.Record, known bool, err error) {
	if in.Token != "" {
		r, err = s.Passes.Find(ctx, q, tenantID, in.Token)
	} else {
		r, err = s.Passes.Lookup(ctx, q, tenantID, in.Number)
	}
	if errors.Is(err, apperr.NotFound) {
		return r, false, nil
	}
	return r, err == nil, err
}

// refuse records that somebody was not let through.
func (s *Service) refuse(ctx context.Context, q *db.Queries, g station, direction string, r pass.Record, code Code) error {
	event := db.InsertGateEventParams{
		TenantID: g.who.TenantID, EventType: "denied", Direction: direction, DecisionCode: string(code), GateID: g.ID, OperatorUserID: g.who.UserID,
		DeviceID: g.who.DeviceID, Now: s.Now(),
	}
	if r.ID != uuid.Nil {
		event.BookingID, event.PassID, event.VisitSessionID = &r.BookingID, &r.ID, r.VisitID
	}
	if _, err := q.InsertGateEvent(ctx, event); err != nil {
		return fmt.Errorf("record refusal: %w", err)
	}
	return nil
}

// validate shows what a pass is good for. It changes nothing but the record of scans.
func (s *Service) validate(ctx context.Context, p *rbac.Principal, in scan) (*preview, error) {
	if err := in.check(); err != nil {
		return nil, err
	}
	if err := s.Limiter.Check(ctx, scansPerPerson, p.UserID.String()); err != nil {
		return nil, err
	}
	permission := rbac.GateScan
	if in.Number != "" {
		permission = byHand[in.Direction]
	}
	var out *preview
	err := s.DB.InTenant(ctx, p.TenantID, func(q *db.Queries) error {
		g, err := s.at(ctx, q, p, permission, in.GateID, in.Direction, true)
		if err != nil {
			return err
		}
		r, known, err := s.find(ctx, q, p.TenantID, in)
		if err != nil {
			return err
		}
		code := Unknown
		if known {
			if code, err = s.judge(ctx, q, g, in.Direction, r); err != nil {
				return err
			}
		}
		if code != Valid {
			err = s.refuse(ctx, q, g, in.Direction, r, code)
		} else {
			err = audit.Record(ctx, q, audit.Event{
				TenantID: p.TenantID, UserID: p.UserID, Action: "gate.pass_shown", ResourceType: "pass", ResourceID: r.ID,
				After: map[string]any{"gate_id": g.ID, "direction": in.Direction, "device_id": p.DeviceID},
			})
		}
		if err != nil {
			return err
		}
		out, err = s.show(ctx, q, p.TenantID, r, code)
		return err
	})
	if err == nil {
		metrics.GateDecision("scan", string(out.Code))
	}
	return out, err
}

// byHand is who may let people through without a scan.
var byHand = map[string]rbac.Permission{entry: rbac.GateExceptionAuthorize, exit: rbac.VisitorManualCheckout}

// passage is somebody going through a gate, or trying to.
type passage struct {
	scan
	key string
	// reason is set when there was no scan.
	reason *string
	// visitID names somebody inside who left without being recorded.
	visitID uuid.UUID
}

// result is the outcome. A refusal is a result too, so that its record is kept.
type result struct {
	Code      Code
	VisitID   uuid.UUID
	FullName  string
	Direction string
	At        time.Time
}

func (s *Service) authorize(ctx context.Context, p *rbac.Principal, permission rbac.Permission, in passage) (*result, error) {
	if len(in.key) < 8 || len(in.key) > 200 {
		return nil, errKeyMissing
	}
	if in.visitID == uuid.Nil {
		if err := in.check(); err != nil {
			return nil, err
		}
	}
	if err := s.Limiter.Check(ctx, scansPerPerson, p.UserID.String()); err != nil {
		return nil, err
	}
	var out *result
	err := s.DB.InTenant(ctx, p.TenantID, func(q *db.Queries) error {
		// Somebody who left without a scan did not use a device either.
		g, err := s.at(ctx, q, p, permission, in.GateID, in.Direction, in.visitID == uuid.Nil)
		if err != nil {
			return err
		}
		out, err = s.pass(ctx, q, g, in)
		return err
	})
	if err != nil {
		return nil, err
	}
	step := in.Direction
	if in.reason != nil {
		step = "exception"
	}
	metrics.GateDecision(step, string(out.Code))
	if message, refused := messages[out.Code]; refused {
		return nil, apperr.Conflict(string(out.Code), message)
	}
	return out, nil
}

func (s *Service) pass(ctx context.Context, q *db.Queries, g station, in passage) (*result, error) {
	var r pass.Record
	known := true
	var err error
	if in.visitID != uuid.Nil {
		id, err := q.FindVisitPass(ctx, db.FindVisitPassParams{TenantID: g.who.TenantID, ID: in.visitID})
		if database.IsNotFound(err) {
			return nil, apperr.NotFound
		}
		if err != nil {
			return nil, fmt.Errorf("find visit: %w", err)
		}
		if r, err = s.Passes.Get(ctx, q, g.who.TenantID, id); err != nil {
			return nil, err
		}
		if r.LocationID != g.LocationID {
			return nil, apperr.NotFound
		}
	} else if r, known, err = s.find(ctx, q, g.who.TenantID, in.scan); err != nil {
		return nil, err
	}
	if !known {
		return &result{Code: Unknown}, s.refuse(ctx, q, g, in.Direction, r, Unknown)
	}

	// Everything about one booking happens one after another. What was read before the lock
	// may be out of date.
	b, err := q.LockBooking(ctx, db.LockBookingParams{TenantID: g.who.TenantID, ID: r.BookingID})
	if err != nil {
		return nil, fmt.Errorf("lock booking: %w", err)
	}
	if r, err = s.Passes.Get(ctx, q, g.who.TenantID, r.ID); err != nil {
		return nil, err
	}
	if done, err := s.repeated(ctx, q, g, in, r); done != nil || err != nil {
		return done, err
	}
	code, err := s.judge(ctx, q, g, in.Direction, r)
	if err != nil {
		return nil, err
	}
	if code != Valid {
		return &result{Code: code}, s.refuse(ctx, q, g, in.Direction, r, code)
	}

	now := s.Now()
	out := &result{Code: Valid, FullName: r.FullName, Direction: in.Direction, At: now}
	event := db.InsertGateEventParams{
		TenantID: g.who.TenantID, EventType: in.Direction, Direction: in.Direction, DecisionCode: string(Valid), BookingID: &r.BookingID, PassID: &r.ID,
		GateID: g.ID, OperatorUserID: g.who.UserID, DeviceID: g.who.DeviceID, IdempotencyKey: &in.key, Reason: in.reason, Now: now,
	}
	if in.reason != nil {
		event.EventType = "manual_exception"
	}
	action := "checked_in"
	if in.Direction == entry {
		used, err := s.Passes.Use(ctx, q, g.who.TenantID, r.ID)
		if err != nil {
			return nil, err
		}
		if !used {
			return &result{Code: AlreadyUsed}, s.refuse(ctx, q, g, in.Direction, r, AlreadyUsed)
		}
		if out.VisitID, err = q.InsertVisit(ctx, db.InsertVisitParams{
			TenantID: g.who.TenantID, BookingID: r.BookingID, BookingVisitorID: r.BookingVisitorID, PassID: r.ID, LocationID: r.LocationID, GateID: g.ID, Now: now,
		}); err != nil {
			return nil, fmt.Errorf("open visit: %w", err)
		}
		if err := q.CountVisitor(ctx, db.CountVisitorParams{TenantID: g.who.TenantID, At: now}); err != nil {
			return nil, fmt.Errorf("count visitor: %w", err)
		}
		if err := booking.ExpectDeparture(ctx, q, g.who.TenantID, out.VisitID, b.ScheduledEnd); err != nil {
			return nil, err
		}
	} else {
		out.VisitID, action = *r.VisitID, "checked_out"
		status := "checked_out"
		if in.reason != nil {
			status = "exception_closed"
		}
		n, err := q.EndVisit(ctx, db.EndVisitParams{TenantID: g.who.TenantID, ID: out.VisitID, Status: status, GateID: g.ID, Reason: in.reason, Now: now})
		if err != nil {
			return nil, fmt.Errorf("end visit: %w", err)
		}
		if n != 1 {
			return &result{Code: AlreadyOut}, s.refuse(ctx, q, g, in.Direction, r, AlreadyOut)
		}
	}
	event.VisitSessionID = &out.VisitID
	eventID, err := q.InsertGateEvent(ctx, event)
	if database.IsUniqueViolation(err, "gate_event_idempotency_idx") {
		return nil, errKeyReused // Another booking took the key at the same moment.
	}
	if err != nil {
		return nil, fmt.Errorf("record passage: %w", err)
	}
	if err := audit.Record(ctx, q, audit.Event{
		TenantID: g.who.TenantID, UserID: g.who.UserID, Action: "visit." + action, ResourceType: "visit", ResourceID: out.VisitID,
		After: map[string]any{"booking_id": r.BookingID, "gate_id": g.ID, "device_id": g.who.DeviceID, "gate_event_id": eventID, "without_scan": in.reason != nil},
	}); err != nil {
		return nil, err
	}
	about := booking.AboutArrived
	if in.Direction == exit {
		about = booking.AboutLeft
		if err := booking.Complete(ctx, q, b, g.who.UserID, now); err != nil {
			return nil, err
		}
	}
	return out, booking.TellPassage(ctx, q, g.who.TenantID, r.BookingID, r.BookingVisitorID, about, now)
}

// repeated finds the first request with the same key, whose answer may have got lost. The
// booking is locked, so a request that runs at the same moment has finished.
func (s *Service) repeated(ctx context.Context, q *db.Queries, g station, in passage, r pass.Record) (*result, error) {
	first, err := q.FindGateEvent(ctx, db.FindGateEventParams{TenantID: g.who.TenantID, IdempotencyKey: in.key})
	if database.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("find earlier request: %w", err)
	}
	if first.PassID == nil || *first.PassID != r.ID || first.Direction != in.Direction || first.GateID != g.ID || first.OperatorUserID != g.who.UserID {
		return nil, errKeyReused
	}
	return &result{Code: AlreadyDone, VisitID: *first.VisitSessionID, FullName: r.FullName, Direction: in.Direction, At: first.OccurredAt}, nil
}

// exception lets somebody through without a scan. It stands in for the scan and for nothing
// else: whoever would be refused with a code is refused without one.
func (s *Service) exception(ctx context.Context, p *rbac.Principal, in passage, reason string) (*result, error) {
	problems := apperr.Problems{}
	reason = problems.Text("reason", reason, maxReason)
	problems.Check(in.Direction == entry || in.Direction == exit, "direction", "Choose entry or exit.")
	problems.Check((in.Number != "") != (in.visitID != uuid.Nil), "pass_number", "Name the pass or the visit.")
	problems.Check(in.visitID == uuid.Nil || in.Direction == exit, "visit_id", "Only an exit can name a visit.")
	if err := problems.Err(); err != nil {
		return nil, err
	}
	in.reason = &reason
	return s.authorize(ctx, p, byHand[in.Direction], in)
}

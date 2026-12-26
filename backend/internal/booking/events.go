package booking

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/pradiptac/smartgate/backend/internal/database"
	"github.com/pradiptac/smartgate/backend/internal/database/db"
	"github.com/pradiptac/smartgate/backend/internal/outbox"
	"github.com/pradiptac/smartgate/backend/internal/pass"
	"github.com/pradiptac/smartgate/backend/internal/secrets"
)

// Events for the worker.
const (
	// EventTellHost sends a message to the meeting person, or to whoever answers for them.
	EventTellHost = "booking.tell_host"
	// EventTellVisitor sends a message to the visitor.
	EventTellVisitor = "booking.tell_visitor"
	// EventExpire closes a request that nobody answered.
	EventExpire = "booking.expire"
	// EventClose ends the unused passes after a visit, and the visit if nobody came.
	EventClose = "booking.close"
	// EventLate says that a visitor who should have left is still inside.
	EventLate = "visit.late"
)

// What a message is about.
const (
	AboutRequest   = "request"
	AboutWaiting   = "waiting"
	AboutCancelled = "cancelled"
	AboutReceived  = "received"
	AboutInvited   = "invited"
	AboutApproved  = "approved"
	AboutMoved     = "moved"
	AboutRejected  = "rejected"
	AboutExpired   = "expired"
	AboutReminder  = "reminder"
	AboutArrived   = "arrived"
	AboutLeft      = "left"
)

const (
	// jobAttempts keeps trying for about half a day.
	jobAttempts = 40
	// closeAfter leaves time for somebody who is late.
	closeAfter = time.Hour
)

// HostMessage is the payload of EventTellHost. It names nobody: the worker reads who and
// what when it sends, so that a message never says something that has changed meanwhile.
type HostMessage struct {
	BookingID  uuid.UUID `json:"booking_id"`
	About      string    `json:"about"`
	ApprovalID uuid.UUID `json:"approval_id,omitzero"`
	// UserID is set when somebody has to answer in place of the meeting person.
	UserID uuid.UUID `json:"user_id,omitzero"`
	// PersonID is who arrived or left, as a person of the booking.
	PersonID uuid.UUID `json:"person_id,omitzero"`
}

// VisitorMessage is the payload of EventTellVisitor.
type VisitorMessage struct {
	BookingID uuid.UUID `json:"booking_id"`
	About     string    `json:"about"`
	// Start is set on a reminder, which is dropped if the visit has moved.
	Start time.Time `json:"start,omitzero"`
}

type expiry struct {
	ApprovalID uuid.UUID `json:"approval_id"`
}

type closing struct {
	BookingID uuid.UUID `json:"booking_id"`
	End       time.Time `json:"end"`
}

func hostEvent(tenantID uuid.UUID, m HostMessage, notBefore, expires time.Time) outbox.Event {
	return outbox.Event{TenantID: tenantID, Type: EventTellHost, Payload: m, NotBefore: notBefore, ExpiresAt: expires}
}

// TellPassage lets the meeting person know that somebody came in or left.
func TellPassage(ctx context.Context, q *db.Queries, tenantID, bookingID, personID uuid.UUID, about string, now time.Time) error {
	m := HostMessage{BookingID: bookingID, About: about, PersonID: personID}
	return outbox.Add(ctx, q, nil, hostEvent(tenantID, m, time.Time{}, now.Add(time.Hour)))
}

// Late is the payload of EventLate.
type Late struct {
	VisitID uuid.UUID `json:"visit_id"`
}

// ExpectDeparture plans a look at a visit some time after it should have ended. Whether
// somebody has to be told is decided then, by the rule that counts at that moment.
func ExpectDeparture(ctx context.Context, q *db.Queries, tenantID, visitID uuid.UUID, end time.Time) error {
	minutes, err := q.GetDepartureRule(ctx, tenantID)
	if err != nil {
		return fmt.Errorf("read rule for late visitors: %w", err)
	}
	return LookAgain(ctx, q, tenantID, visitID, end.Add(time.Duration(minutes)*time.Minute))
}

// LookAgain plans the look for a certain time.
func LookAgain(ctx context.Context, q *db.Queries, tenantID, visitID uuid.UUID, at time.Time) error {
	return outbox.Add(ctx, q, nil, outbox.Event{
		TenantID: tenantID, Type: EventLate, Payload: Late{VisitID: visitID}, NotBefore: at, ExpiresAt: at.Add(12 * time.Hour),
	})
}

func tellVisitor(ctx context.Context, q *db.Queries, box *secrets.Box, tenantID, id uuid.UUID, about string) error {
	return outbox.Add(ctx, q, box, outbox.Event{TenantID: tenantID, Type: EventTellVisitor, Payload: VisitorMessage{BookingID: id, About: about}})
}

// planVisit arranges what happens around an approved visit: a reminder a day before, or two
// hours before if it is sooner, and an end to the passes that nobody used.
func (s *Service) planVisit(ctx context.Context, q *db.Queries, tenantID, id uuid.UUID, start, end time.Time) error {
	for _, ahead := range []time.Duration{24 * time.Hour, 2 * time.Hour} {
		at := start.Add(-ahead)
		if at.Before(s.Now().Add(time.Hour)) {
			continue // They have only just heard that the visit is approved.
		}
		if err := outbox.Add(ctx, q, s.Box, outbox.Event{
			TenantID: tenantID, Type: EventTellVisitor, Payload: VisitorMessage{BookingID: id, About: AboutReminder, Start: start}, NotBefore: at, ExpiresAt: start,
		}); err != nil {
			return err
		}
		break
	}
	policy, err := q.GetPassPolicy(ctx, tenantID)
	if err != nil {
		return fmt.Errorf("read pass policy: %w", err)
	}
	// Not while a pass can still open a gate.
	after := max(closeAfter, time.Duration(policy.PassGraceMinutes)*time.Minute)
	return outbox.Add(ctx, q, s.Box, outbox.Event{
		TenantID: tenantID, Type: EventClose, Payload: closing{BookingID: id, End: end}, NotBefore: end.Add(after), MaxAttempts: jobAttempts,
	})
}

// Reroute sends the open requests of a meeting person who can no longer answer to whoever
// does so in their place. Call it after a change to their status or roles.
func Reroute(ctx context.Context, q *db.Queries, tenantID, employeeID uuid.UUID) error {
	open, err := q.ListUnanswerable(ctx, db.ListUnanswerableParams{TenantID: tenantID, EmployeeID: employeeID})
	if err != nil {
		return fmt.Errorf("list open requests: %w", err)
	}
	for _, o := range open {
		m := HostMessage{BookingID: o.BookingID, About: AboutRequest, ApprovalID: o.ApprovalID}
		if err := outbox.Add(ctx, q, nil, hostEvent(tenantID, m, time.Time{}, o.ExpiresAt)); err != nil {
			return err
		}
	}
	return nil
}

// Worker closes requests and visits whose time has passed.
type Worker struct {
	DB     *database.DB
	Box    *secrets.Box
	Passes *pass.Service
	Now    func() time.Time
}

// Handlers returns what the worker can do.
func (w *Worker) Handlers() map[string]outbox.Handler {
	return map[string]outbox.Handler{EventExpire: w.expire, EventClose: w.close}
}

func (w *Worker) expire(ctx context.Context, d outbox.Delivery) error {
	var in expiry
	if err := json.Unmarshal(d.Payload, &in); err != nil {
		return outbox.Permanent(fmt.Errorf("decode payload: %w", err))
	}
	return w.DB.InTenant(ctx, d.TenantID, func(q *db.Queries) error {
		a, err := q.GetApproval(ctx, db.GetApprovalParams{TenantID: d.TenantID, ID: in.ApprovalID})
		if err != nil {
			return fmt.Errorf("find approval: %w", err)
		}
		b, err := lock(ctx, q, d.TenantID, a.BookingID)
		if err != nil {
			return err
		}
		// It may have been answered or replaced while this waited for the lock.
		if a, err = q.GetApproval(ctx, db.GetApprovalParams{TenantID: d.TenantID, ID: in.ApprovalID}); err != nil {
			return fmt.Errorf("read approval: %w", err)
		}
		if a.Decision != "pending" || b.Status != Pending {
			return nil
		}
		if err := closeRequest(ctx, q, b, "withdrawn", nil, w.Now()); err != nil {
			return err
		}
		if err := w.end(ctx, q, b, Expired, "expired"); err != nil {
			return err
		}
		return tellVisitor(ctx, q, w.Box, d.TenantID, b.ID, AboutExpired)
	})
}

func (w *Worker) close(ctx context.Context, d outbox.Delivery) error {
	var in closing
	if err := json.Unmarshal(d.Payload, &in); err != nil {
		return outbox.Permanent(fmt.Errorf("decode payload: %w", err))
	}
	return w.DB.InTenant(ctx, d.TenantID, func(q *db.Queries) error {
		b, err := lock(ctx, q, d.TenantID, in.BookingID)
		if err != nil {
			return err
		}
		if b.Status != Approved || !b.ScheduledEnd.Equal(in.End) {
			return nil // Cancelled, or moved: then another event does this later.
		}
		if err := w.Passes.ExpireAll(ctx, q, d.TenantID, b.ID); err != nil {
			return err
		}
		came, err := q.HasVisitSession(ctx, db.HasVisitSessionParams{TenantID: d.TenantID, BookingID: b.ID})
		if err != nil {
			return fmt.Errorf("look for a visit: %w", err)
		}
		if came {
			return Complete(ctx, q, b, uuid.Nil, w.Now())
		}
		return w.end(ctx, q, b, NoShow, "no_show")
	})
}

// Complete ends a booking if everybody who came has left and nobody can still come.
// Otherwise it does nothing. The caller has locked the booking.
func Complete(ctx context.Context, q *db.Queries, b db.LockBookingRow, userID uuid.UUID, now time.Time) error {
	progress, err := q.BookingProgress(ctx, db.BookingProgressParams{TenantID: b.TenantID, BookingID: b.ID})
	if err != nil {
		return fmt.Errorf("count visits: %w", err)
	}
	if b.Status != Approved || progress.Came == 0 || progress.Inside > 0 || progress.Awaited > 0 {
		return nil
	}
	by := actor{kind: bySystem, userID: userID}
	return finish(ctx, q, b, Completed, "completed", by, now)
}

func (w *Worker) end(ctx context.Context, q *db.Queries, b db.LockBookingRow, status, action string) error {
	return finish(ctx, q, b, status, action, actor{kind: bySystem}, w.Now())
}

func finish(ctx context.Context, q *db.Queries, b db.LockBookingRow, status, action string, by actor, now time.Time) error {
	if err := q.SetBookingStatus(ctx, db.SetBookingStatusParams{TenantID: b.TenantID, ID: b.ID, Status: status}); err != nil {
		return fmt.Errorf("set status: %w", err)
	}
	if err := addHistory(ctx, q, b.TenantID, b.ID, &b.Status, status, by, nil, now); err != nil {
		return err
	}
	return by.record(ctx, q, b.TenantID, b.ID, action, map[string]any{"status": b.Status}, map[string]any{"status": status})
}

// closeRequest withdraws the open question to the meeting person, and ends a request for
// another time that belongs to it.
func closeRequest(ctx context.Context, q *db.Queries, b db.LockBookingRow, reschedule string, by *uuid.UUID, now time.Time) error {
	if err := q.SupersedeApproval(ctx, db.SupersedeApprovalParams{TenantID: b.TenantID, BookingID: b.ID}); err != nil {
		return fmt.Errorf("supersede approval: %w", err)
	}
	if err := q.CloseReschedule(ctx, db.CloseRescheduleParams{TenantID: b.TenantID, BookingID: b.ID, Status: reschedule, DecidedBy: by, Now: now}); err != nil {
		return fmt.Errorf("close reschedule: %w", err)
	}
	return nil
}

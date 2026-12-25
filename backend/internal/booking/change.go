package booking

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/pradiptac/smartgate/backend/internal/apperr"
	"github.com/pradiptac/smartgate/backend/internal/database"
	"github.com/pradiptac/smartgate/backend/internal/database/db"
	"github.com/pradiptac/smartgate/backend/internal/outbox"
	"github.com/pradiptac/smartgate/backend/internal/pass"
	"github.com/pradiptac/smartgate/backend/internal/rbac"
)

// answer is a decision about one request. ApprovalID names the request that the person saw:
// if the visitor has moved the visit since, there is another one.
type answer struct {
	ApprovalID uuid.UUID `json:"request_id"`
	Comment    *string   `json:"comment"`
	decision   string
	override   bool
}

// decide records what the meeting person decided. Somebody else can only decide openly, as
// an override with a reason. The database checks both again.
func (s *Service) decide(ctx context.Context, p *rbac.Principal, id uuid.UUID, in answer) error {
	permission := map[string]rbac.Permission{Approved: rbac.BookingApproveOwn, Rejected: rbac.BookingRejectOwn}[in.decision]
	if in.override {
		permission = rbac.BookingApproveOverride
	}
	if !p.Grants.CanSomewhere(permission) {
		return apperr.Forbidden
	}
	remark, err := comment(in.Comment, "comment", in.override || in.decision == Rejected)
	if err != nil {
		return err
	}
	return s.DB.InTenant(ctx, p.TenantID, func(q *db.Queries) error {
		b, err := lock(ctx, q, p.TenantID, id)
		if err != nil {
			return err
		}
		if in.override && !p.Grants.Can(permission, resource(b)) || !in.override && !hosts(p, b) {
			return apperr.NotFound
		}
		a, err := q.GetApproval(ctx, db.GetApprovalParams{TenantID: p.TenantID, ID: in.ApprovalID})
		if database.IsNotFound(err) || err == nil && a.BookingID != id {
			return errChanged
		}
		if err != nil {
			return fmt.Errorf("find approval: %w", err)
		}
		if a.Decision == in.decision && a.DecidedBy != nil && *a.DecidedBy == p.UserID {
			return nil // The same answer, sent twice.
		}
		if a.Decision == Approved || a.Decision == Rejected {
			return errAnswered
		}
		if b.Status != Pending {
			return errNotWaiting
		}
		if a.Decision != "pending" {
			return errChanged
		}
		if !s.Now().Before(a.ExpiresAt) {
			return errExpired
		}
		by := actor{kind: byHost, userID: p.UserID}
		if in.override {
			by.kind = byStaff
		}
		return s.conclude(ctx, q, b, a.ID, by, in, remark)
	})
}

// conclude writes a decision and everything that follows from it.
func (s *Service) conclude(ctx context.Context, q *db.Queries, b db.LockBookingRow, approvalID uuid.UUID, by actor, in answer, remark *string) error {
	if in.decision == Approved {
		if err := s.allowed(ctx, q, b.TenantID, b.ID); err != nil {
			return err
		}
	}
	now := s.Now()
	n, err := q.DecideApproval(ctx, db.DecideApprovalParams{
		TenantID: b.TenantID, ID: approvalID, Decision: in.decision, DecidedBy: by.userID, Now: now, Comment: remark, IsOverride: in.override,
	})
	if database.IsCheckViolation(err, "approver_is_active") {
		return errInactive
	}
	if err != nil {
		return fmt.Errorf("record decision: %w", err)
	}
	if n != 1 {
		return errAnswered
	}
	if err := q.SetBookingStatus(ctx, db.SetBookingStatusParams{TenantID: b.TenantID, ID: b.ID, Status: in.decision, DecidedAt: &now}); err != nil {
		return fmt.Errorf("set status: %w", err)
	}
	reschedule := map[string]string{Approved: "accepted", Rejected: "declined"}[in.decision]
	if err := q.CloseReschedule(ctx, db.CloseRescheduleParams{TenantID: b.TenantID, BookingID: b.ID, Status: reschedule, DecidedBy: by.user(), Now: now}); err != nil {
		return fmt.Errorf("close reschedule: %w", err)
	}
	if err := s.history(ctx, q, b.TenantID, b.ID, &b.Status, in.decision, by, remark); err != nil {
		return err
	}
	after := map[string]any{"status": in.decision, "override": in.override}
	if in.override {
		after["reason"] = remark // The one remark that has to stay provable.
	}
	if err := by.record(ctx, q, b.TenantID, b.ID, in.decision, map[string]any{"status": b.Status}, after); err != nil {
		return err
	}
	if in.decision == Rejected {
		return tellVisitor(ctx, q, s.Box, b.TenantID, b.ID, AboutRejected)
	}
	if err := s.Passes.IssueAll(ctx, q, b.TenantID, b.ID, by.holder()); err != nil {
		return err
	}
	about := AboutApproved
	if b.Source == invitation {
		about = AboutInvited
	}
	if err := tellVisitor(ctx, q, s.Box, b.TenantID, b.ID, about); err != nil {
		return err
	}
	return s.planVisit(ctx, q, b.TenantID, b.ID, b.ScheduledStart, b.ScheduledEnd)
}

// cancel calls a visit off. Whoever did not cancel hears about it.
func (s *Service) cancel(ctx context.Context, q *db.Queries, b db.LockBookingRow, by actor, reason *string) error {
	if b.Status == Cancelled {
		return nil
	}
	if err := s.changeable(ctx, q, b); err != nil {
		return err
	}
	if err := closeRequest(ctx, q, b, "withdrawn", by.user(), s.Now()); err != nil {
		return err
	}
	if err := s.Passes.RevokeAll(ctx, q, b.TenantID, b.ID, pass.CauseCancelled, by.holder()); err != nil {
		return err
	}
	if err := q.SetBookingStatus(ctx, db.SetBookingStatusParams{TenantID: b.TenantID, ID: b.ID, Status: Cancelled}); err != nil {
		return fmt.Errorf("set status: %w", err)
	}
	if err := s.history(ctx, q, b.TenantID, b.ID, &b.Status, Cancelled, by, reason); err != nil {
		return err
	}
	if err := by.record(ctx, q, b.TenantID, b.ID, "cancelled", map[string]any{"status": b.Status}, map[string]any{"status": Cancelled}); err != nil {
		return err
	}
	if by.kind != byVisitor {
		if err := tellVisitor(ctx, q, s.Box, b.TenantID, b.ID, AboutCancelled); err != nil {
			return err
		}
	}
	if by.kind != byHost {
		return outbox.Add(ctx, q, s.Box, hostEvent(b.TenantID, HostMessage{BookingID: b.ID, About: AboutCancelled}, time.Time{}, b.ScheduledEnd))
	}
	return nil
}

// move is another time for a visit.
type move struct {
	Start  time.Time `json:"scheduled_start"`
	End    time.Time `json:"scheduled_end"`
	Reason *string   `json:"reason"`
}

func (s *Service) checkMove(in *move) error {
	problems := apperr.Problems{}
	s.checkTimes(problems, in.Start, in.End)
	in.Reason = problems.OptionalText("reason", in.Reason, maxComment)
	return problems.Err()
}

// reschedule moves a visit. The meeting person decides by moving it. Anybody else asks them
// again, also when the visit was approved: they agreed to the old time only.
func (s *Service) reschedule(ctx context.Context, q *db.Queries, b db.LockBookingRow, by actor, in move) error {
	if err := s.changeable(ctx, q, b); err != nil {
		return err
	}
	if in.Start.Equal(b.ScheduledStart) && in.End.Equal(b.ScheduledEnd) {
		return nil
	}
	if by.kind == byHost {
		if err := s.allowed(ctx, q, b.TenantID, b.ID); err != nil {
			return err
		}
	}
	now := s.Now()
	if err := closeRequest(ctx, q, b, "withdrawn", by.user(), now); err != nil {
		return err
	}
	// The old codes stop working even if the new time is approved at once.
	if err := s.Passes.RevokeAll(ctx, q, b.TenantID, b.ID, pass.CauseMoved, by.holder()); err != nil {
		return err
	}
	if err := q.MoveBooking(ctx, db.MoveBookingParams{TenantID: b.TenantID, ID: b.ID, ScheduledStart: in.Start, ScheduledEnd: in.End}); err != nil {
		return fmt.Errorf("move booking: %w", err)
	}
	log := db.InsertRescheduleParams{
		TenantID: b.TenantID, BookingID: b.ID, RequestedBy: "staff", RequestedByUserID: by.user(), PreviousStart: b.ScheduledStart, PreviousEnd: b.ScheduledEnd,
		ProposedStart: in.Start, ProposedEnd: in.End, Reason: in.Reason, Status: "pending", Now: now,
	}
	status, change := Pending, db.SetBookingStatusParams{TenantID: b.TenantID, ID: b.ID, Status: Pending}
	switch by.kind {
	case byVisitor:
		log.RequestedBy = "visitor"
	case byHost:
		log.Status, log.DecidedBy, log.DecidedAt = "accepted", by.user(), &now
		status, change.Status, change.DecidedAt = Approved, Approved, &now
		err := q.InsertDecidedApproval(ctx, db.InsertDecidedApprovalParams{
			TenantID: b.TenantID, BookingID: b.ID, ApproverEmployeeID: b.EmployeeID, DecidedBy: by.userID, Comment: in.Reason, Now: now,
		})
		if database.IsCheckViolation(err, "approver_is_active") {
			return errInactive
		}
		if err != nil {
			return fmt.Errorf("record decision: %w", err)
		}
	}
	if err := q.InsertReschedule(ctx, log); err != nil {
		return fmt.Errorf("insert reschedule: %w", err)
	}
	if err := q.SetBookingStatus(ctx, change); err != nil {
		return fmt.Errorf("set status: %w", err)
	}
	if err := s.keep(ctx, q, b.TenantID, b.ID, in.End); err != nil {
		return err
	}
	if err := s.history(ctx, q, b.TenantID, b.ID, &b.Status, status, by, in.Reason); err != nil {
		return err
	}
	if err := by.record(ctx, q, b.TenantID, b.ID, "rescheduled",
		map[string]any{"status": b.Status, "scheduled_start": b.ScheduledStart, "scheduled_end": b.ScheduledEnd},
		map[string]any{"status": status, "scheduled_start": in.Start, "scheduled_end": in.End}); err != nil {
		return err
	}
	if by.kind == byHost {
		if err := s.Passes.IssueAll(ctx, q, b.TenantID, b.ID, by.holder()); err != nil {
			return err
		}
		if err := tellVisitor(ctx, q, s.Box, b.TenantID, b.ID, AboutMoved); err != nil {
			return err
		}
		return s.planVisit(ctx, q, b.TenantID, b.ID, in.Start, in.End)
	}
	if by.kind == byStaff {
		if err := tellVisitor(ctx, q, s.Box, b.TenantID, b.ID, AboutReceived); err != nil {
			return err
		}
	}
	_, err := s.ask(ctx, q, b.TenantID, b.ID, b.EmployeeID, in.End)
	return err
}

package notification

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/google/uuid"

	"github.com/pradiptac/smartgate/backend/internal/booking"
	"github.com/pradiptac/smartgate/backend/internal/contact"
	"github.com/pradiptac/smartgate/backend/internal/database/db"
	"github.com/pradiptac/smartgate/backend/internal/emergency"
	"github.com/pradiptac/smartgate/backend/internal/localtime"
	"github.com/pradiptac/smartgate/backend/internal/outbox"
	"github.com/pradiptac/smartgate/backend/internal/rbac"
)

// kindLate is the inbox entry about somebody who has not left.
const kindLate = "late"

// tellLate looks whether a visitor is still inside after the time to leave. The meeting
// person hears of it, and so does everybody at the location who can record the exit.
func (s *Service) tellLate(ctx context.Context, d outbox.Delivery) error {
	var in booking.Late
	if err := json.Unmarshal(d.Payload, &in); err != nil {
		return outbox.Permanent(fmt.Errorf("payload: %w", err))
	}
	var m Message
	var to recipient
	var channel string
	err := s.DB.InTenant(ctx, d.TenantID, func(q *db.Queries) error {
		visit, err := q.GetLateVisit(ctx, db.GetLateVisitParams{TenantID: d.TenantID, ID: in.VisitID})
		if err != nil {
			return fmt.Errorf("find visit: %w", err)
		}
		if visit.Status != "inside" {
			return nil
		}
		if s.Now().Before(visit.LateFrom) {
			// The organization has given its visitors more time since they came in.
			return booking.LookAgain(ctx, q, d.TenantID, in.VisitID, visit.LateFrom)
		}
		b, err := q.GetMessageBooking(ctx, db.GetMessageBookingParams{TenantID: d.TenantID, ID: visit.BookingID})
		if err != nil {
			return fmt.Errorf("find booking: %w", err)
		}
		name, err := q.GetPersonOfVisit(ctx, db.GetPersonOfVisitParams{TenantID: d.TenantID, ID: visit.BookingVisitorID})
		if err != nil {
			return fmt.Errorf("find visitor: %w", err)
		}
		readers, err := q.ListUsersWho(ctx, db.ListUsersWhoParams{TenantID: d.TenantID, Permission: string(rbac.VisitorManualCheckout), LocationID: visit.LocationID})
		if err != nil {
			return fmt.Errorf("list who records exits: %w", err)
		}
		if b.HostUserID != nil {
			readers = append(readers, *b.HostUserID) // Somebody listed twice gets one entry.
		}
		v := about(b).with("person", name)
		for _, id := range readers {
			if err := s.inbox(ctx, q, d, notice{id, kindLate, usual(keyLate).with(v).Subject, when(b) + ", " + b.LocationName, aBooking, b.ID}); err != nil {
				return err
			}
		}
		if b.HostStatus != "active" {
			return nil
		}
		if to, err = s.unlessOnPhone(ctx, q, d.TenantID, b); err != nil {
			return err
		}
		channel = s.channel(to.kind)
		text, err := wording(ctx, q, d.TenantID, keyLate, channel)
		if err != nil {
			return err
		}
		text = text.with(v)
		m = Message{To: to.to, Subject: text.Subject, Body: fmt.Sprintf("%s\n\n%s\n%s\n%s", text.Text, when(b), b.LocationName, b.Purpose)}
		return nil
	})
	if err != nil || to.to == "" {
		return err
	}
	return s.send(ctx, d, channel, m)
}

// tellAlert takes an emergency message to one person in one way.
func (s *Service) tellAlert(ctx context.Context, d outbox.Delivery) error {
	var in emergency.Tell
	if err := json.Unmarshal(d.Payload, &in); err != nil {
		return outbox.Permanent(fmt.Errorf("payload: %w", err))
	}
	var m Message
	var to recipient
	err := s.DB.InTenant(ctx, d.TenantID, func(q *db.Queries) error {
		a, err := q.GetAlert(ctx, db.GetAlertParams{TenantID: d.TenantID, ID: in.AlertID})
		if err != nil {
			return fmt.Errorf("find alert: %w", err)
		}
		title := "Emergency at " + a.LocationName
		if a.Kind == emergency.AllClear {
			title = "All clear at " + a.LocationName
		}
		m = Message{Subject: title, Body: fmt.Sprintf("%s: %s\n\n%s, %s", title, a.Message, a.TenantName, localtime.Moment(a.CreatedAt, a.Timezone))}
		switch in.By {
		case emergency.ByApp:
			return s.inbox(ctx, q, d, notice{in.UserID, a.Kind, title, a.Message, anAlert, in.AlertID})
		case emergency.ByAccount:
			to, err = account(ctx, q, d.TenantID, in.UserID)
		case emergency.ByContact:
			to.kind, to.to, _, err = s.Visitors.Reach(ctx, q, d.TenantID, in.VisitorID)
		case emergency.ByEmail, emergency.BySMS:
			to, err = s.atWork(ctx, q, d.TenantID, in.EmployeeID, in.By)
		default:
			err = outbox.Permanent(errors.New("unknown way to reach somebody"))
		}
		return err
	})
	if err != nil || to.to == "" {
		return err
	}
	m.To = to.to
	return s.send(ctx, d, codeChannel(to.kind), m)
}

// atWork finds the address of an employee. Without a provider for text messages, one is
// still tried for somebody who has no other address, so that the log shows who was not told.
func (s *Service) atWork(ctx context.Context, q *db.Queries, tenantID, id uuid.UUID, by string) (recipient, error) {
	c, err := q.GetWorkContact(ctx, db.GetWorkContactParams{TenantID: tenantID, ID: id})
	switch {
	case err != nil:
		return recipient{}, fmt.Errorf("find employee: %w", err)
	case by == emergency.ByEmail && c.WorkEmail != nil:
		return recipient{contact.Email, *c.WorkEmail}, nil
	case by == emergency.BySMS && c.WorkMobile != nil && (s.SMS != nil || c.WorkEmail == nil):
		return recipient{contact.Mobile, *c.WorkMobile}, nil
	}
	return recipient{}, nil
}

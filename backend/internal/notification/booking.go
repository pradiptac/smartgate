package notification

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/pradiptac/smartgate/backend/internal/booking"
	"github.com/pradiptac/smartgate/backend/internal/contact"
	"github.com/pradiptac/smartgate/backend/internal/database/db"
	"github.com/pradiptac/smartgate/backend/internal/document"
	"github.com/pradiptac/smartgate/backend/internal/localtime"
	"github.com/pradiptac/smartgate/backend/internal/outbox"
	"github.com/pradiptac/smartgate/backend/internal/pass"
)

// recipient is one address or number.
type recipient struct {
	kind contact.Type
	to   string
}

// tellHost writes to the meeting person. If they cannot answer a request, it passes the
// request on to everybody who can answer for them.
func (s *Service) tellHost(ctx context.Context, d outbox.Delivery) error {
	var in booking.HostMessage
	if err := json.Unmarshal(d.Payload, &in); err != nil {
		return outbox.Permanent(fmt.Errorf("payload: %w", err))
	}
	var b db.GetMessageBookingRow
	var to recipient
	err := s.DB.InTenant(ctx, d.TenantID, func(q *db.Queries) (err error) {
		if b, err = q.GetMessageBooking(ctx, db.GetMessageBookingParams{TenantID: d.TenantID, ID: in.BookingID}); err != nil {
			return fmt.Errorf("find booking: %w", err)
		}
		if in.About == booking.AboutCancelled {
			if b.HostStatus == "active" {
				to = host(b)
			}
			return nil
		}
		if b.Status != booking.Pending || b.ApprovalID == nil || *b.ApprovalID != in.ApprovalID {
			return nil // Answered or moved meanwhile.
		}
		if in.UserID != uuid.Nil {
			to, err = account(ctx, q, d.TenantID, in.UserID)
			return err
		}
		if b.HostAnswers {
			to = host(b)
			return nil
		}
		return s.passOn(ctx, q, d.TenantID, b, in)
	})
	if err != nil || to.to == "" {
		return err
	}
	return s.send(ctx, d, to.kind, s.hostMessage(b, in, to.to))
}

// passOn asks everybody with the configured role who may answer at this location. If there
// is nobody, it asks everybody else who may.
func (s *Service) passOn(ctx context.Context, q *db.Queries, tenantID uuid.UUID, b db.GetMessageBookingRow, in booking.HostMessage) error {
	approvers, err := q.ListFallbackApprovers(ctx, db.ListFallbackApproversParams{TenantID: tenantID, LocationID: b.LocationID})
	if err != nil {
		return fmt.Errorf("list fallback approvers: %w", err)
	}
	told := map[uuid.UUID]bool{}
	for _, a := range approvers {
		if told[a.ID] || !a.Preferred && approvers[0].Preferred {
			continue
		}
		told[a.ID] = true
		in.UserID = a.ID
		if err := outbox.Add(ctx, q, s.Box, outbox.Event{TenantID: tenantID, Type: booking.EventTellHost, Payload: in, ExpiresAt: *b.ApprovalExpiresAt}); err != nil {
			return err
		}
	}
	return nil
}

func host(b db.GetMessageBookingRow) recipient {
	if b.WorkEmail != nil {
		return recipient{contact.Email, *b.WorkEmail}
	}
	if b.WorkMobile != nil {
		return recipient{contact.Mobile, *b.WorkMobile}
	}
	return recipient{}
}

func account(ctx context.Context, q *db.Queries, tenantID, userID uuid.UUID) (recipient, error) {
	identities, err := q.ListUserIdentities(ctx, db.ListUserIdentitiesParams{TenantID: tenantID, UserID: userID})
	if err != nil {
		return recipient{}, fmt.Errorf("find account: %w", err)
	}
	if len(identities) == 0 {
		return recipient{}, nil
	}
	return recipient{contact.Type(identities[0].IdentityType), identities[0].Value}, nil
}

func (s *Service) hostMessage(b db.GetMessageBookingRow, in booking.HostMessage, to string) Message {
	who := b.VisitorName
	if b.Organization != nil {
		who += " of " + *b.Organization
	}
	if b.People > 1 {
		who += fmt.Sprintf(" and %d more", b.People-1)
	}
	facts := fmt.Sprintf("%s\n%s\n%s", when(b), b.LocationName, b.Purpose)
	if in.About == booking.AboutCancelled {
		return Message{To: to, Subject: "Visit cancelled: " + b.VisitorName, Body: fmt.Sprintf("The visit of %s was cancelled.\n\n%s", who, facts)}
	}
	subject, first := "Visit request from "+b.VisitorName, who+" would like to visit you."
	if in.UserID != uuid.Nil {
		first = fmt.Sprintf("%s would like to visit %s, who cannot answer at the moment. Please answer for them.", who, b.HostName)
	}
	if in.About == booking.AboutWaiting {
		subject = "Still waiting for an answer: " + b.VisitorName
	}
	return Message{To: to, Subject: subject, Body: fmt.Sprintf("%s\n\n%s\n\nAnswer by %s:\n%s", first, facts, localtime.Moment(*b.ApprovalExpiresAt, b.Timezone),
		strings.TrimSuffix(s.AdminWebURL, "/")+"/hosting")}
}

func (s *Service) tellVisitor(ctx context.Context, d outbox.Delivery) error {
	var in booking.VisitorMessage
	if err := json.Unmarshal(d.Payload, &in); err != nil {
		return outbox.Permanent(fmt.Errorf("payload: %w", err))
	}
	// An approved visit comes with its passes.
	withPasses := func([]pass.Link) []pass.Link { return nil }
	switch in.About {
	case booking.AboutApproved, booking.AboutInvited, booking.AboutMoved, booking.AboutReminder:
		withPasses = func(all []pass.Link) []pass.Link { return all }
	}
	return s.toVisitor(ctx, d, in.BookingID, withPasses, func(b db.GetMessageBookingRow) (subject, first string) {
		if !current(in, b) {
			return "", ""
		}
		switch in.About {
		case booking.AboutReceived:
			return "Visit requested at " + b.TenantName, fmt.Sprintf("Your request to visit %s was sent. We will tell you when they answer.", b.HostName)
		case booking.AboutInvited:
			return "You are invited to " + b.TenantName, fmt.Sprintf("%s invites you to visit. Open the link to see what to bring.", b.HostName)
		case booking.AboutApproved:
			return "Visit approved at " + b.TenantName, withRemark(fmt.Sprintf("Your visit to %s is approved.", b.HostName), b.DecisionComment)
		case booking.AboutMoved:
			return "New time for your visit to " + b.TenantName, withRemark(b.HostName+" has moved your visit. If the new time does not suit you, change it with the link.", b.LastReason)
		case booking.AboutRejected:
			return "Visit declined at " + b.TenantName, withRemark(fmt.Sprintf("Your visit to %s was declined.", b.HostName), b.DecisionComment)
		case booking.AboutCancelled:
			return "Visit cancelled at " + b.TenantName, withRemark(fmt.Sprintf("Your visit to %s was cancelled.", b.HostName), b.LastReason)
		case booking.AboutExpired:
			return "No answer from " + b.TenantName, fmt.Sprintf("%s did not answer in time, so your request has expired. You can book another time.", b.HostName)
		case booking.AboutReminder:
			return "Your visit to " + b.TenantName, fmt.Sprintf("A reminder of your visit to %s.", b.HostName)
		}
		return "", ""
	})
}

// current reports whether a message still says the truth.
func current(in booking.VisitorMessage, b db.GetMessageBookingRow) bool {
	switch in.About {
	case booking.AboutReceived:
		return b.Status == booking.Pending
	case booking.AboutReminder:
		return b.Status == booking.Approved && b.ScheduledStart.Equal(in.Start)
	case booking.AboutInvited, booking.AboutApproved, booking.AboutMoved:
		return b.Status == booking.Approved
	default:
		return b.Status == in.About
	}
}

func (s *Service) identityRejected(ctx context.Context, d outbox.Delivery) error {
	var in document.IdentityRejected
	if err := json.Unmarshal(d.Payload, &in); err != nil {
		return outbox.Permanent(fmt.Errorf("payload: %w", err))
	}
	none := func([]pass.Link) []pass.Link { return nil }
	return s.toVisitor(ctx, d, in.BookingID, none, func(b db.GetMessageBookingRow) (subject, first string) {
		if b.Status != booking.Pending && b.Status != booking.Approved {
			return "", ""
		}
		return "Your document for " + b.TenantName, "Reception could not accept your identity document. Open the link to see why and to send another."
	})
}

// tellPass writes about one pass that reception replaced or withdrew.
func (s *Service) tellPass(ctx context.Context, d outbox.Delivery) error {
	var in pass.Message
	if err := json.Unmarshal(d.Payload, &in); err != nil {
		return outbox.Permanent(fmt.Errorf("payload: %w", err))
	}
	var p pass.Record
	err := s.DB.InTenant(ctx, d.TenantID, func(q *db.Queries) error {
		rows, err := q.ReadPasses(ctx, db.ReadPassesParams{TenantID: d.TenantID, ID: &in.PassID})
		if err == nil && len(rows) != 1 {
			err = errors.New("the pass does not exist")
		}
		if err != nil {
			return fmt.Errorf("read pass: %w", err)
		}
		p = rows[0]
		return nil
	})
	if err != nil {
		return err
	}
	only := func(all []pass.Link) []pass.Link {
		return slices.DeleteFunc(all, func(l pass.Link) bool { return l.PassID != p.ID })
	}
	return s.toVisitor(ctx, d, p.BookingID, only, func(b db.GetMessageBookingRow) (subject, first string) {
		switch {
		case p.Status == "active":
			return "New pass for " + b.TenantName, fmt.Sprintf("Here is a new pass for %s. An earlier one no longer works.", p.FullName)
		case p.RevokeCause != nil && *p.RevokeCause == pass.CauseStaff:
			return "Pass withdrawn at " + b.TenantName, fmt.Sprintf("The pass of %s was withdrawn and no longer works. Ask %s or the reception desk.", p.FullName, b.HostName)
		}
		return "", "" // Replaced or cancelled meanwhile. Another message says so.
	})
}

// toVisitor writes to whoever made the booking. The message has the link to the visit, and
// links to the passes that choose picks.
func (s *Service) toVisitor(ctx context.Context, d outbox.Delivery, id uuid.UUID, choose func([]pass.Link) []pass.Link,
	write func(db.GetMessageBookingRow) (subject, first string),
) error {
	var b db.GetMessageBookingRow
	var to recipient
	var passes []pass.Link
	err := s.DB.InTenant(ctx, d.TenantID, func(q *db.Queries) (err error) {
		if b, err = q.GetMessageBooking(ctx, db.GetMessageBookingParams{TenantID: d.TenantID, ID: id}); err != nil {
			return fmt.Errorf("find booking: %w", err)
		}
		if passes, err = pass.Links(ctx, q, s.Box, d.TenantID, id); err != nil {
			return err
		}
		to.kind, to.to, _, err = s.Visitors.Reach(ctx, q, d.TenantID, b.VisitorID)
		return err
	})
	if err != nil || to.to == "" {
		return err
	}
	subject, first := write(b)
	if subject == "" {
		return nil
	}
	var links strings.Builder
	passes = choose(passes)
	for _, p := range passes {
		label := "Your pass"
		if len(passes) > 1 || b.People > 1 {
			label = "Pass for " + p.Name
		}
		fmt.Fprintf(&links, "%s: %s\n", label, pass.URL(s.VisitorWebURL, p.Token))
	}
	if len(passes) > 0 {
		links.WriteString("\nSee or change the visit: ")
	}
	token, _ := booking.LinkToken(s.Box, d.TenantID, b.ID)
	links.WriteString(BookingURL(s.VisitorWebURL, b.TenantSlug, token))
	body := fmt.Sprintf("%s\n\n%s\n%s, %s\n\n%s", first, when(b), b.TenantName, b.LocationName, links.String())
	if err := s.send(ctx, d, to.kind, Message{To: to.to, Subject: subject, Body: body}); err != nil || len(passes) == 0 {
		return err
	}
	// The message is out. If this fails, another attempt would only send it again.
	if err := s.DB.InTenant(ctx, d.TenantID, func(q *db.Queries) error {
		for _, p := range passes {
			if err := q.InsertPassHistory(ctx, db.InsertPassHistoryParams{TenantID: d.TenantID, PassID: p.PassID, Action: "link_sent", Now: time.Now()}); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		slog.ErrorContext(ctx, "could not record that a pass was sent", "event", d.ID, "error", err)
	}
	return nil
}

// BookingURL is the page on which a visitor follows a booking. The token is in the fragment,
// which browsers never send to a server.
func BookingURL(visitorWebURL, tenantSlug, token string) string {
	return strings.TrimSuffix(visitorWebURL, "/") + "/" + url.PathEscape(tenantSlug) + "/booking#" + url.PathEscape(token)
}

func withRemark(text string, remark *string) string {
	if remark == nil {
		return text
	}
	return text + "\n\n" + *remark
}

func when(b db.GetMessageBookingRow) string {
	return localtime.Span(b.ScheduledStart, b.ScheduledEnd, b.Timezone)
}

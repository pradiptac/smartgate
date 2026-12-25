package booking

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/pradiptac/smartgate/backend/internal/apperr"
	"github.com/pradiptac/smartgate/backend/internal/contact"
	"github.com/pradiptac/smartgate/backend/internal/database/db"
	"github.com/pradiptac/smartgate/backend/internal/httpx"
	"github.com/pradiptac/smartgate/backend/internal/rbac"
	"github.com/pradiptac/smartgate/backend/internal/visitor"
)

const pageSize = 50

// Routes serves staff.
func (s *Service) Routes(r chi.Router) {
	r.Method(http.MethodGet, "/employee/bookings", httpx.Handler(s.ownBookings))
	r.Method(http.MethodGet, "/employee/bookings/pending", httpx.Handler(s.ownPending))
	r.Method(http.MethodGet, "/employee/visitors/upcoming", httpx.Handler(s.ownUpcoming))
	r.Method(http.MethodGet, "/employee/bookings/{id}", httpx.Handler(s.ownBooking))
	r.Method(http.MethodPost, "/employee/bookings/{id}/approve", s.answerHandler(Approved, false))
	r.Method(http.MethodPost, "/employee/bookings/{id}/reject", s.answerHandler(Rejected, false))
	r.Method(http.MethodPost, "/employee/bookings/{id}/cancel", httpx.Handler(s.ownCancel))
	r.Method(http.MethodPost, "/employee/bookings/{id}/reschedule", httpx.Handler(s.ownReschedule))
	r.Method(http.MethodPost, "/employee/invitations", httpx.Handler(s.invite))
	r.Method(http.MethodGet, "/reception/bookings", httpx.Handler(s.search))
	r.Method(http.MethodGet, "/reception/bookings/{id}", httpx.Handler(s.get))
	r.Method(http.MethodPost, "/reception/bookings/{id}/approve", s.answerHandler(Approved, true))
	r.Method(http.MethodPost, "/reception/bookings/{id}/reject", s.answerHandler(Rejected, true))
	r.Method(http.MethodPost, "/reception/bookings/{id}/cancel", httpx.Handler(s.staffCancel))
	r.Method(http.MethodPost, "/reception/bookings/{id}/reschedule", httpx.Handler(s.staffReschedule))
	r.Method(http.MethodPost, "/reception/walk-ins", httpx.Handler(s.walkIn))
	r.Method(http.MethodGet, "/reception/visit-categories", httpx.Handler(s.categories))
	r.Method(http.MethodGet, "/admin/booking-policy", httpx.Handler(s.getPolicy))
	r.Method(http.MethodPut, "/admin/booking-policy", httpx.Handler(s.handlePolicy))
}

type placeView struct {
	ID       uuid.UUID `json:"id"`
	Name     string    `json:"name"`
	Timezone string    `json:"timezone"`
}

type hostView struct {
	ID         uuid.UUID `json:"id"`
	FullName   string    `json:"full_name"`
	Department *string   `json:"department"`
}

type personView struct {
	VisitorID uuid.UUID `json:"visitor_id"`
	FullName  string    `json:"full_name"`
	IsPrimary bool      `json:"is_primary"`
	Identity  string    `json:"identity_status"`
	// InAt and OutAt say when this person came and left.
	InAt  *time.Time `json:"checked_in_at"`
	OutAt *time.Time `json:"checked_out_at"`
}

type movedView struct {
	Start  time.Time `json:"from_start"`
	End    time.Time `json:"from_end"`
	By     string    `json:"by"`
	Reason *string   `json:"reason"`
}

type requestView struct {
	ID        uuid.UUID  `json:"id"`
	ExpiresAt time.Time  `json:"expires_at"`
	Moved     *movedView `json:"moved"`
}

type decisionView struct {
	Decision   string    `json:"decision"`
	Comment    *string   `json:"comment"`
	DecidedBy  string    `json:"decided_by"`
	IsOverride bool      `json:"is_override"`
	DecidedAt  time.Time `json:"decided_at"`
}

type view struct {
	ID           uuid.UUID    `json:"id"`
	Status       string       `json:"status"`
	Source       string       `json:"source"`
	Purpose      string       `json:"purpose"`
	Category     *string      `json:"category"`
	Start        time.Time    `json:"scheduled_start"`
	End          time.Time    `json:"scheduled_end"`
	Location     placeView    `json:"location"`
	Host         hostView     `json:"meeting_person"`
	Organization *string      `json:"organization"`
	People       []personView `json:"people"`
	// Request is the open question to the meeting person.
	Request *requestView `json:"request"`
	// NeedsFallback means that the meeting person cannot answer it.
	NeedsFallback bool          `json:"needs_fallback"`
	Decision      *decisionView `json:"decision"`
	CreatedAt     time.Time     `json:"created_at"`
}

type historyView struct {
	From   *string   `json:"from_status"`
	To     string    `json:"to_status"`
	By     *string   `json:"changed_by"`
	Reason *string   `json:"reason"`
	At     time.Time `json:"created_at"`
}

type detailView struct {
	view
	History []historyView `json:"history"`
}

func views(ctx context.Context, q *db.Queries, tenantID uuid.UUID, rows []db.ListBookingsRow) ([]view, error) {
	ids := make([]uuid.UUID, len(rows))
	for i, row := range rows {
		ids[i] = row.ID
	}
	people, err := q.ListBookingPeople(ctx, db.ListBookingPeopleParams{TenantID: tenantID, BookingIds: ids})
	if err != nil {
		return nil, fmt.Errorf("list people: %w", err)
	}
	of := map[uuid.UUID][]personView{}
	for _, p := range people {
		of[p.BookingID] = append(of[p.BookingID], personView{VisitorID: p.VisitorID, FullName: p.FullName, IsPrimary: p.IsPrimary, Identity: p.IdentityReviewStatus, InAt: p.CheckedInAt, OutAt: p.CheckedOutAt})
	}
	out := make([]view, len(rows))
	for i, row := range rows {
		v := view{
			ID: row.ID, Status: row.Status, Source: row.Source, Purpose: row.Purpose, Category: row.CategoryName, Start: row.ScheduledStart, End: row.ScheduledEnd,
			Location: placeView{ID: row.LocationID, Name: row.LocationName, Timezone: row.Timezone}, Organization: row.Organization,
			Host: hostView{ID: row.EmployeeID, FullName: row.HostName, Department: row.HostDepartment}, People: of[row.ID],
			NeedsFallback: row.NeedsFallback, CreatedAt: row.CreatedAt,
		}
		if row.ApprovalID != nil {
			v.Request = &requestView{ID: *row.ApprovalID, ExpiresAt: *row.ApprovalExpiresAt}
			if row.MovedBy != nil {
				v.Request.Moved = &movedView{Start: *row.MovedFromStart, End: *row.MovedFromEnd, By: *row.MovedBy, Reason: row.MovedReason}
			}
		}
		if row.LastDecision != "" {
			v.Decision = &decisionView{Decision: row.LastDecision, Comment: row.LastComment, DecidedBy: *row.LastDecidedBy, IsOverride: row.LastOverride, DecidedAt: *row.LastDecidedAt}
		}
		out[i] = v
	}
	return out, nil
}

// writePage answers with one page of the bookings that match.
func (s *Service) writePage(w http.ResponseWriter, r *http.Request, tenantID uuid.UUID, params db.ListBookingsParams) error {
	params.TenantID, params.PageSize = tenantID, pageSize+1
	var err error
	if params.AfterTime, params.AfterID, err = httpx.DecodeTimeCursor(r.URL.Query().Get("cursor")); err != nil {
		return err
	}
	page := httpx.Page[view]{}
	err = s.DB.InTenant(r.Context(), tenantID, func(q *db.Queries) error {
		rows, err := q.ListBookings(r.Context(), params)
		if err != nil {
			return fmt.Errorf("list bookings: %w", err)
		}
		if len(rows) > pageSize {
			rows = rows[:pageSize]
			last := rows[pageSize-1]
			page.NextCursor = httpx.EncodeCursor(last.ScheduledStart.Format(time.RFC3339Nano), last.ID.String())
		}
		page.Items, err = views(r.Context(), q, tenantID, rows)
		return err
	})
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, page)
	return nil
}

func (s *Service) writeOne(w http.ResponseWriter, r *http.Request, tenantID uuid.UUID, params db.ListBookingsParams) error {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	params.TenantID, params.ID, params.PageSize = tenantID, &id, 1
	out := detailView{History: []historyView{}}
	err = s.DB.InTenant(r.Context(), tenantID, func(q *db.Queries) error {
		rows, err := q.ListBookings(r.Context(), params)
		if err != nil {
			return fmt.Errorf("find booking: %w", err)
		}
		if len(rows) == 0 {
			return apperr.NotFound
		}
		found, err := views(r.Context(), q, tenantID, rows)
		if err != nil {
			return err
		}
		out.view = found[0]
		history, err := q.ListBookingHistory(r.Context(), db.ListBookingHistoryParams{TenantID: tenantID, BookingID: id})
		if err != nil {
			return fmt.Errorf("list history: %w", err)
		}
		for _, h := range history {
			out.History = append(out.History, historyView{From: h.FromStatus, To: h.ToStatus, By: h.ChangedByName, Reason: h.Reason, At: h.CreatedAt})
		}
		return nil
	})
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, out)
	return nil
}

// own limits a list to the visitors of the signed-in employee.
func own(r *http.Request) (*rbac.Principal, db.ListBookingsParams, error) {
	p := rbac.FromContext(r.Context())
	if !p.Grants.CanSomewhere(rbac.BookingReadOwn) {
		return nil, db.ListBookingsParams{}, apperr.Forbidden
	}
	// An account without an employee has no visitors, and the zero ID finds none.
	id := uuid.Nil
	if p.EmployeeID != nil {
		id = *p.EmployeeID
	}
	return p, db.ListBookingsParams{EmployeeID: &id, Everywhere: true}, nil
}

func (s *Service) ownBookings(w http.ResponseWriter, r *http.Request) error {
	p, params, err := own(r)
	if err != nil {
		return err
	}
	params.NewestFirst = true
	return s.writePage(w, r, p.TenantID, params)
}

func (s *Service) ownPending(w http.ResponseWriter, r *http.Request) error {
	p, params, err := own(r)
	if err != nil {
		return err
	}
	now, status := s.Now(), Pending
	params.Status, params.EndsAfter = &status, &now
	return s.writePage(w, r, p.TenantID, params)
}

func (s *Service) ownUpcoming(w http.ResponseWriter, r *http.Request) error {
	p, params, err := own(r)
	if err != nil {
		return err
	}
	now, status := s.Now(), Approved
	params.Status, params.EndsAfter = &status, &now
	return s.writePage(w, r, p.TenantID, params)
}

func (s *Service) ownBooking(w http.ResponseWriter, r *http.Request) error {
	p, params, err := own(r)
	if err != nil {
		return err
	}
	return s.writeOne(w, r, p.TenantID, params)
}

func (s *Service) answerHandler(decision string, override bool) httpx.Handler {
	return func(w http.ResponseWriter, r *http.Request) error {
		id, err := httpx.PathID(r, "id")
		if err != nil {
			return err
		}
		in := answer{}
		if err := httpx.DecodeJSON(w, r, &in); err != nil {
			return err
		}
		in.decision, in.override = decision, override
		if err := s.decide(r.Context(), rbac.FromContext(r.Context()), id, in); err != nil {
			return err
		}
		w.WriteHeader(http.StatusNoContent)
		return nil
	}
}

// change locks a booking that somebody may change, and changes it.
func (s *Service) change(w http.ResponseWriter, r *http.Request, may func(*rbac.Principal, db.LockBookingRow) bool, work func(*db.Queries, db.LockBookingRow) error) error {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	p := rbac.FromContext(r.Context())
	err = s.DB.InTenant(r.Context(), p.TenantID, func(q *db.Queries) error {
		b, err := lock(r.Context(), q, p.TenantID, id)
		if err != nil {
			return err
		}
		if !may(p, b) {
			return apperr.NotFound
		}
		return work(q, b)
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (s *Service) handleCancel(w http.ResponseWriter, r *http.Request, kind string, permission rbac.Permission, may func(*rbac.Principal, db.LockBookingRow) bool) error {
	p := rbac.FromContext(r.Context())
	if !p.Grants.CanSomewhere(permission) {
		return apperr.Forbidden
	}
	var in struct {
		Reason *string `json:"reason"`
	}
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	reason, err := comment(in.Reason, "reason", true)
	if err != nil {
		return err
	}
	return s.change(w, r, may, func(q *db.Queries, b db.LockBookingRow) error {
		return s.cancel(r.Context(), q, b, actor{kind: kind, userID: p.UserID}, reason)
	})
}

func (s *Service) handleReschedule(w http.ResponseWriter, r *http.Request, kind string, permission rbac.Permission, may func(*rbac.Principal, db.LockBookingRow) bool) error {
	p := rbac.FromContext(r.Context())
	if !p.Grants.CanSomewhere(permission) {
		return apperr.Forbidden
	}
	var in move
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	if err := s.checkMove(&in); err != nil {
		return err
	}
	return s.change(w, r, may, func(q *db.Queries, b db.LockBookingRow) error {
		return s.reschedule(r.Context(), q, b, actor{kind: kind, userID: p.UserID}, in)
	})
}

func (s *Service) ownCancel(w http.ResponseWriter, r *http.Request) error {
	return s.handleCancel(w, r, byHost, rbac.BookingRejectOwn, hosts)
}

func (s *Service) ownReschedule(w http.ResponseWriter, r *http.Request) error {
	return s.handleReschedule(w, r, byHost, rbac.BookingApproveOwn, hosts)
}

func at(permission rbac.Permission) func(*rbac.Principal, db.LockBookingRow) bool {
	return func(p *rbac.Principal, b db.LockBookingRow) bool { return p.Grants.Can(permission, resource(b)) }
}

func (s *Service) staffCancel(w http.ResponseWriter, r *http.Request) error {
	return s.handleCancel(w, r, byStaff, rbac.BookingCancel, at(rbac.BookingCancel))
}

func (s *Service) staffReschedule(w http.ResponseWriter, r *http.Request) error {
	return s.handleReschedule(w, r, byStaff, rbac.BookingUpdate, at(rbac.BookingUpdate))
}

// invite books a visitor with the person who invites them. Nobody has to answer: inviting
// somebody is agreeing to meet them.
func (s *Service) invite(w http.ResponseWriter, r *http.Request) error {
	p := rbac.FromContext(r.Context())
	if !p.Grants.CanSomewhere(rbac.BookingCreate) || !p.Grants.CanSomewhere(rbac.BookingApproveOwn) || p.EmployeeID == nil {
		return apperr.Forbidden
	}
	var in struct {
		visit
		Visitor visitor.Details `json:"visitor"`
	}
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	problems := apperr.Problems{}
	companions := s.check(problems, p.TenantID, &in.visit)
	candidate := s.Visitors.Candidate(problems, p.TenantID, in.Visitor)
	problems.Check(candidate.Reachable() || problems["mobile"] != "" || problems["email"] != "", "mobile", "Enter a mobile number or an email address, so that the invitation can be sent.")
	if err := problems.Err(); err != nil {
		return err
	}
	var id uuid.UUID
	err := s.DB.InTenant(r.Context(), p.TenantID, func(q *db.Queries) (err error) {
		var done bool
		if id, done, err = s.once(r.Context(), q, r, p.TenantID, p.UserID.String(), "booking.invite", in); err != nil || done {
			return err
		}
		location, needsDocument, err := s.place(r.Context(), q, p.TenantID, in.visit)
		if err != nil {
			return err
		}
		visitorID, err := s.Visitors.Admit(r.Context(), q, visitor.Admission{TenantID: p.TenantID, LocationID: location.ID, UserID: p.UserID}, candidate)
		if err != nil {
			return err
		}
		by := actor{kind: byHost, userID: p.UserID}
		approvalID, err := s.submit(r.Context(), q, p.TenantID, request{
			visit: in.visit, id: id, source: invitation, by: by, hostID: *p.EmployeeID, visitorID: visitorID, companions: companions,
		}, needsDocument)
		if err != nil {
			return err
		}
		b, err := lock(r.Context(), q, p.TenantID, id)
		if err != nil {
			return err
		}
		return s.conclude(r.Context(), q, b, approvalID, by, answer{decision: Approved}, nil)
	})
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusCreated, map[string]uuid.UUID{"id": id})
	return nil
}

// walkIn books somebody whom reception has registered: for now, or for a time that they
// asked for by phone. It still needs an answer from the meeting person.
func (s *Service) walkIn(w http.ResponseWriter, r *http.Request) error {
	p := rbac.FromContext(r.Context())
	// Employees may create bookings too, but only for their own visitors.
	if !p.Grants.CanSomewhere(rbac.BookingCreate) || !p.Grants.CanSomewhere(rbac.VisitorCreate) {
		return apperr.Forbidden
	}
	var in struct {
		visit
		// Start hides the one in visit: without it, the visitor is here now.
		Start     *time.Time `json:"scheduled_start"`
		VisitorID uuid.UUID  `json:"visitor_id"`
		HostID    uuid.UUID  `json:"meeting_employee_id"`
	}
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	source := reception
	if in.visit.Start = s.Now().Truncate(time.Second); in.Start != nil {
		in.visit.Start = *in.Start
	} else {
		source = walkIn
	}
	problems := apperr.Problems{}
	companions := s.check(problems, p.TenantID, &in.visit)
	if err := problems.Err(); err != nil {
		return err
	}
	var id uuid.UUID
	err := s.DB.InTenant(r.Context(), p.TenantID, func(q *db.Queries) (err error) {
		location, needsDocument, err := s.place(r.Context(), q, p.TenantID, in.visit)
		if err != nil {
			return err
		}
		here := rbac.Resource{CompanyID: location.CompanyID, LocationID: location.ID}
		if !p.Grants.Can(rbac.BookingCreate, here) || !p.Grants.Can(rbac.VisitorCreate, here) {
			return apperr.Problems{"location_id": "Choose one of your locations."}.Err()
		}
		if err := s.Visitors.Find(r.Context(), q, p, rbac.VisitorRead, in.VisitorID); err != nil {
			return err
		}
		if err := host(r.Context(), q, p.TenantID, in.visit, in.HostID, false); err != nil {
			return err
		}
		var done bool
		in.visit.Start = in.visit.Start.UTC()
		repeat := in
		if in.Start == nil {
			repeat.visit.Start = time.Time{} // A repeated request comes a little later.
		}
		if id, done, err = s.once(r.Context(), q, r, p.TenantID, p.UserID.String(), "booking.walk_in", []any{repeat.visit, repeat.VisitorID, repeat.HostID}); err != nil || done {
			return err
		}
		if _, err = s.submit(r.Context(), q, p.TenantID, request{
			visit: in.visit, id: id, source: source, by: actor{kind: byStaff, userID: p.UserID}, hostID: in.HostID, visitorID: in.VisitorID, companions: companions,
			documents: func(q *db.Queries, personID uuid.UUID) error {
				return q.AttachKnownDocuments(r.Context(), db.AttachKnownDocumentsParams{TenantID: p.TenantID, BookingVisitorID: personID, VisitorID: in.VisitorID, Now: s.Now()})
			},
		}, needsDocument); err != nil || source == walkIn {
			return err
		}
		return tellVisitor(r.Context(), q, s.Box, p.TenantID, id, AboutReceived)
	})
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusCreated, map[string]uuid.UUID{"id": id})
	return nil
}

func reach(r *http.Request) (*rbac.Principal, db.ListBookingsParams, error) {
	p := rbac.FromContext(r.Context())
	if !p.Grants.CanSomewhere(rbac.BookingRead) {
		return nil, db.ListBookingsParams{}, apperr.Forbidden
	}
	where := p.Grants.Reach(rbac.BookingRead)
	return p, db.ListBookingsParams{Everywhere: where.Everywhere, InLocations: where.Locations, InCompanies: where.Companies}, nil
}

func (s *Service) search(w http.ResponseWriter, r *http.Request) error {
	p, params, err := reach(r)
	if err != nil {
		return err
	}
	query, problems := r.URL.Query(), apperr.Problems{}
	for name, into := range map[string]**time.Time{"from": &params.EndsAfter, "to": &params.StartsBefore} {
		if text := query.Get(name); text != "" {
			t, err := time.Parse(time.RFC3339, text)
			problems.Check(err == nil, name, "This is not a valid time.")
			*into = &t
		}
	}
	for name, into := range map[string]**uuid.UUID{"location_id": &params.LocationID, "visitor_id": &params.VisitorID} {
		if text := query.Get(name); text != "" {
			id, err := uuid.Parse(text)
			problems.Check(err == nil, name, "This is not a valid ID.")
			*into = &id
		}
	}
	if status := query.Get("status"); status != "" {
		problems.Check(slices.Contains([]string{Pending, Approved, Rejected, Cancelled, Expired, NoShow, Completed}, status), "status", "Unknown status.")
		params.Status = &status
	}
	if err := problems.Err(); err != nil {
		return err
	}
	params.OnlyFallback = query.Get("needs_fallback") == "true"
	params.NewestFirst = query.Get("order") == "newest"
	// A whole number or address finds its owner's visits. A name, part of one, or the number
	// of a pass is searched for as text.
	params.Search = strings.Join(strings.Fields(query.Get("search")), " ")
	if kind, value, ok := contact.Guess(params.Search, s.Visitors.Region); ok {
		params.Search, params.ContactHmac = "", s.Contacts.Lookup(p.TenantID, kind, value)
	}
	return s.writePage(w, r, p.TenantID, params)
}

func (s *Service) get(w http.ResponseWriter, r *http.Request) error {
	p, params, err := reach(r)
	if err != nil {
		return err
	}
	return s.writeOne(w, r, p.TenantID, params)
}

func (s *Service) categories(w http.ResponseWriter, r *http.Request) error {
	p := rbac.FromContext(r.Context())
	if !p.Grants.CanSomewhere(rbac.BookingCreate) {
		return apperr.Forbidden
	}
	return s.writeCategories(w, r, p.TenantID)
}

func (s *Service) getPolicy(w http.ResponseWriter, r *http.Request) error {
	p := rbac.FromContext(r.Context())
	if err := p.Require(rbac.SettingsManage, rbac.Resource{}); err != nil {
		return err
	}
	var out policyView
	err := s.DB.InTenant(r.Context(), p.TenantID, func(q *db.Queries) error {
		row, err := q.GetBookingPolicy(r.Context(), p.TenantID)
		out = policyView{BookingEnabled: row.PublicBookingEnabled, ApprovalExpiryHours: max(1, row.ApprovalExpiryMinutes/60), PrivacyNotice: row.PrivacyNotice}
		return err
	})
	if err != nil {
		return fmt.Errorf("read policy: %w", err)
	}
	httpx.WriteJSON(w, http.StatusOK, out)
	return nil
}

func (s *Service) handlePolicy(w http.ResponseWriter, r *http.Request) error {
	var in policyView
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	if err := s.setPolicy(r.Context(), rbac.FromContext(r.Context()), in); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

package booking

import (
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/pradiptac/smartgate/backend/internal/apperr"
	"github.com/pradiptac/smartgate/backend/internal/audit"
	"github.com/pradiptac/smartgate/backend/internal/contact"
	"github.com/pradiptac/smartgate/backend/internal/database"
	"github.com/pradiptac/smartgate/backend/internal/database/db"
	"github.com/pradiptac/smartgate/backend/internal/document"
	"github.com/pradiptac/smartgate/backend/internal/httpx"
	"github.com/pradiptac/smartgate/backend/internal/pass"
	"github.com/pradiptac/smartgate/backend/internal/ratelimit"
	"github.com/pradiptac/smartgate/backend/internal/secrets"
	"github.com/pradiptac/smartgate/backend/internal/visitor"
)

var (
	submitIP = ratelimit.Rule{Name: "booking-submit-ip", Limit: 30, Window: time.Hour}
	linkIP   = ratelimit.Rule{Name: "booking-link-ip", Limit: 300, Window: 5 * time.Minute}
	changeIP = ratelimit.Rule{Name: "booking-change-ip", Limit: 60, Window: time.Hour}
)

// PublicRoutes serves visitors. Whoever holds the link to a booking may follow and change it.
func (s *Service) PublicRoutes(r chi.Router) {
	r.Method(http.MethodPost, "/public/{tenantSlug}/bookings", httpx.Handler(s.publicSubmit))
	r.Method(http.MethodGet, "/public/{tenantSlug}/categories", httpx.Handler(s.publicCategories))
	r.Method(http.MethodGet, "/public/bookings/{publicToken}", httpx.Handler(s.publicGet))
	r.Method(http.MethodPost, "/public/bookings/{publicToken}/cancel", httpx.Handler(s.publicCancel))
	r.Method(http.MethodPost, "/public/bookings/{publicToken}/reschedule", httpx.Handler(s.publicReschedule))
	r.Method(http.MethodPost, "/public/bookings/{publicToken}/documents", httpx.Handler(s.publicUpload))
	r.Method(http.MethodPost, "/public/bookings/{publicToken}/documents/{id}/complete", httpx.Handler(s.publicUploaded))
}

type categoryView struct {
	ID               uuid.UUID `json:"id"`
	Name             string    `json:"name"`
	RequiresDocument bool      `json:"requires_document"`
}

func (s *Service) publicCategories(w http.ResponseWriter, r *http.Request) error {
	t, err := s.Tenants.Bookable(r)
	if err != nil {
		return err
	}
	return s.writeCategories(w, r, t.ID)
}

func (s *Service) writeCategories(w http.ResponseWriter, r *http.Request, tenantID uuid.UUID) error {
	items := []categoryView{}
	err := s.DB.InTenant(r.Context(), tenantID, func(q *db.Queries) error {
		rows, err := q.ListActiveCategories(r.Context(), tenantID)
		for _, row := range rows {
			items = append(items, categoryView(row))
		}
		return err
	})
	if err != nil {
		return fmt.Errorf("list categories: %w", err)
	}
	httpx.WriteJSON(w, http.StatusOK, map[string][]categoryView{"items": items})
	return nil
}

type publicRequest struct {
	visit
	HostID  uuid.UUID `json:"meeting_employee_id"`
	Visitor struct {
		FullName     string  `json:"full_name"`
		Organization *string `json:"organization_name"`
		Contact      struct {
			Type  contact.Type `json:"type"`
			Value string       `json:"value"`
			Token string       `json:"verification_token"`
		} `json:"contact"`
	} `json:"visitor"`
	DocumentIDs   []uuid.UUID `json:"document_ids"`
	NoticeVersion *int32      `json:"privacy_notice_version"`
}

type submitted struct {
	Token string `json:"public_token"`
}

func (s *Service) publicSubmit(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	if err := s.Limiter.Check(ctx, submitIP, audit.RequestFrom(ctx).IP.String()); err != nil {
		return err
	}
	t, err := s.Tenants.Bookable(r)
	if err != nil {
		return err
	}
	var in publicRequest
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	problems := apperr.Problems{}
	companions := s.check(problems, t.ID, &in.visit)
	who := visitor.Details{FullName: in.Visitor.FullName, Organization: in.Visitor.Organization}
	proof := in.Visitor.Contact
	switch proof.Type {
	case contact.Mobile:
		who.Mobile = &proof.Value
	case contact.Email:
		who.Email = &proof.Value
	default:
		return contact.ErrUnverified
	}
	candidate := s.Visitors.Candidate(problems, t.ID, who)
	problems.Check(len(in.DocumentIDs) <= maxDocuments, "document_ids", fmt.Sprintf("Send at most %d documents.", maxDocuments))
	if err := problems.Err(); err != nil {
		return err
	}
	if !candidate.Reachable() {
		return contact.ErrUnverified
	}
	var id uuid.UUID
	err = s.DB.InTenant(ctx, t.ID, func(q *db.Queries) error {
		var done bool
		// The body holds the verification token, so nobody else can repeat the request.
		if id, done, err = s.once(ctx, q, r, t.ID, "visitor", "booking.submit", in); err != nil || done {
			return err
		}
		challengeID, err := s.Contacts.Identify(ctx, q, t.ID, proof.Token)
		if err != nil {
			return err
		}
		if err := s.Contacts.Use(ctx, q, t.ID, proof.Type, proof.Value, proof.Token); err != nil {
			return err
		}
		at, needsDocument, err := s.place(ctx, q, t.ID, in.visit)
		if err != nil {
			return err
		}
		if err := host(ctx, q, t.ID, in.visit, in.HostID, true); err != nil {
			return err
		}
		if needsDocument && len(in.DocumentIDs) == 0 {
			return apperr.Problems{"document_ids": "Add an identity document."}.Err()
		}
		version, err := acceptedNotice(r, q, t.ID, in.NoticeVersion)
		if err != nil {
			return err
		}
		visitorID, err := s.Visitors.Admit(ctx, q, visitor.Admission{TenantID: t.ID, LocationID: at.ID, Verified: true}, candidate)
		if err != nil {
			return err
		}
		if _, err := s.submit(ctx, q, t.ID, request{
			visit: in.visit, id: id, source: online, by: actor{kind: byVisitor}, hostID: in.HostID, visitorID: visitorID, companions: companions,
			documents: func(q *db.Queries, personID uuid.UUID) error {
				return s.claim(r, q, t.ID, visitorID, personID, challengeID, in.DocumentIDs)
			},
		}, needsDocument); err != nil {
			return err
		}
		if err := s.consent(r, q, t.ID, visitorID, id, version); err != nil {
			return err
		}
		return tellVisitor(ctx, q, s.Box, t.ID, id, AboutReceived)
	})
	if err != nil {
		return err
	}
	token, _ := LinkToken(s.Box, t.ID, id)
	httpx.WriteJSON(w, http.StatusCreated, submitted{token})
	return nil
}

// claim takes the files that the verified contact sent into the visitor's record.
func (s *Service) claim(r *http.Request, q *db.Queries, tenantID, visitorID, personID, challengeID uuid.UUID, ids []uuid.UUID) error {
	if len(ids) == 0 {
		return nil
	}
	claimed, err := q.ClaimUploads(r.Context(), db.ClaimUploadsParams{TenantID: tenantID, VisitorID: visitorID, ContactChallengeID: challengeID, Ids: ids})
	if err != nil {
		return fmt.Errorf("claim uploads: %w", err)
	}
	if len(claimed) != len(ids) {
		return apperr.Problems{"document_ids": "Your document did not arrive or was refused. Choose the file again."}.Err()
	}
	if err := q.AttachDocuments(r.Context(), db.AttachDocumentsParams{TenantID: tenantID, BookingVisitorID: personID, Ids: ids, Now: s.Now()}); err != nil {
		return fmt.Errorf("attach documents: %w", err)
	}
	return nil
}

// acceptedNotice checks that the visitor accepted the notice that is in force. Without a
// notice there is nothing to accept, and it returns nil.
func acceptedNotice(r *http.Request, q *db.Queries, tenantID uuid.UUID, accepted *int32) (*int32, error) {
	policy, err := q.GetBookingPolicy(r.Context(), tenantID)
	if err != nil {
		return nil, fmt.Errorf("read policy: %w", err)
	}
	if policy.PrivacyNotice == nil {
		return nil, nil
	}
	if accepted == nil || *accepted != policy.PrivacyNoticeVersion {
		return nil, apperr.Problems{"privacy_notice_version": "Read and accept the privacy notice."}.Err()
	}
	return accepted, nil
}

func (s *Service) consent(r *http.Request, q *db.Queries, tenantID, visitorID, id uuid.UUID, version *int32) error {
	if version == nil {
		return nil
	}
	if err := q.InsertConsent(r.Context(), db.InsertConsentParams{
		TenantID: tenantID, VisitorID: visitorID, BookingID: &id, NoticeVersion: *version, IpAddress: audit.RequestFrom(r.Context()).Address(), Now: s.Now(),
	}); err != nil {
		return fmt.Errorf("record consent: %w", err)
	}
	return nil
}

// followed finds the booking behind a link. The token only says where to look; its hash has
// to match.
func (s *Service) followed(r *http.Request, rules ...ratelimit.Rule) (tenantID uuid.UUID, hash []byte, err error) {
	for _, rule := range append(rules, linkIP) {
		if err := s.Limiter.Check(r.Context(), rule, audit.RequestFrom(r.Context()).IP.String()); err != nil {
			return uuid.Nil, nil, err
		}
	}
	token := chi.URLParam(r, "publicToken")
	tenantID, ok := secrets.TokenTenant(token)
	if !ok {
		return uuid.Nil, nil, apperr.NotFound
	}
	return tenantID, secrets.HashToken(token), nil
}

func byHash(r *http.Request, q *db.Queries, tenantID uuid.UUID, hash []byte) (db.GetPublicBookingRow, error) {
	b, err := q.GetPublicBooking(r.Context(), db.GetPublicBookingParams{TenantID: tenantID, PublicTokenHash: hash})
	if database.IsNotFound(err) || err == nil && b.TenantStatus != "active" {
		return b, apperr.NotFound
	}
	if err != nil {
		return b, fmt.Errorf("find booking: %w", err)
	}
	return b, nil
}

type identityView struct {
	State  string  `json:"state"`
	Reason *string `json:"reason"`
}

type noticeView struct {
	Text    string `json:"text"`
	Version int32  `json:"version"`
}

type linkView struct {
	Token    string `json:"token"`
	FullName string `json:"full_name"`
	Number   string `json:"number"`
}

type publicView struct {
	Status string `json:"status"`
	Tenant struct {
		Name       string  `json:"name"`
		Slug       string  `json:"slug"`
		BrandColor *string `json:"brand_color"`
	} `json:"tenant"`
	Location struct {
		Name     string          `json:"name"`
		Address  json.RawMessage `json:"address"`
		Timezone string          `json:"timezone"`
	} `json:"location"`
	Host struct {
		FullName    string  `json:"full_name"`
		Designation *string `json:"designation"`
	} `json:"meeting_person"`
	Purpose    string     `json:"purpose"`
	Start      time.Time  `json:"scheduled_start"`
	End        time.Time  `json:"scheduled_end"`
	People     int64      `json:"people"`
	AnswerBy   *time.Time `json:"answer_by"`
	Comment    *string    `json:"comment"`
	Changeable bool       `json:"changeable"`
	// Passes are those that work. Whoever has this link may open and hand on all of them.
	Passes   []linkView   `json:"passes"`
	Identity identityView `json:"identity"`
	// Notice is what the visitor still has to accept before sending a document.
	Notice *noticeView `json:"privacy_notice"`
}

func (s *Service) publicGet(w http.ResponseWriter, r *http.Request) error {
	tenantID, hash, err := s.followed(r)
	if err != nil {
		return err
	}
	var v publicView
	err = s.DB.InTenant(r.Context(), tenantID, func(q *db.Queries) error {
		b, err := byHash(r, q, tenantID, hash)
		if err != nil {
			return err
		}
		v = publicView{
			Status: b.Status, Purpose: b.Purpose, Start: b.ScheduledStart, End: b.ScheduledEnd, People: b.People, AnswerBy: b.ApprovalExpiresAt,
			Changeable: open(b.Status, b.ScheduledEnd, s.Now()), Passes: []linkView{},
		}
		v.Tenant.Name, v.Tenant.Slug, v.Tenant.BrandColor = b.TenantName, b.TenantSlug, b.BrandColor
		v.Location.Name, v.Location.Address, v.Location.Timezone = b.LocationName, b.Address, b.Timezone
		v.Host.FullName, v.Host.Designation = b.HostName, b.HostDesignation
		switch b.Status {
		case Approved, Rejected:
			v.Comment = b.DecisionComment
		case Cancelled:
			v.Comment = b.LastReason
		}
		if v.Identity, err = identityOf(r, q, tenantID, b); err != nil {
			return err
		}
		links, err := pass.Links(r.Context(), q, s.Box, tenantID, b.ID)
		if err != nil {
			return err
		}
		for _, l := range links {
			v.Passes = append(v.Passes, linkView{Token: l.Token, FullName: l.Name, Number: l.Number})
		}
		v.Notice, err = openNotice(r, q, tenantID, b)
		return err
	})
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, v)
	return nil
}

func open(status string, end, now time.Time) bool {
	return (status == Pending || status == Approved) && now.Before(end)
}

func openNotice(r *http.Request, q *db.Queries, tenantID uuid.UUID, b db.GetPublicBookingRow) (*noticeView, error) {
	if b.PrivacyNotice == nil {
		return nil, nil
	}
	accepted, err := q.HasConsent(r.Context(), db.HasConsentParams{TenantID: tenantID, BookingID: b.ID, NoticeVersion: b.PrivacyNoticeVersion})
	if err != nil {
		return nil, fmt.Errorf("find consent: %w", err)
	}
	if accepted {
		return nil, nil
	}
	return &noticeView{Text: *b.PrivacyNotice, Version: b.PrivacyNoticeVersion}, nil
}

// identityOf tells the visitor where the check of their identity document stands.
func identityOf(r *http.Request, q *db.Queries, tenantID uuid.UUID, b db.GetPublicBookingRow) (identityView, error) {
	if b.IdentityReviewStatus == "not_required" || b.IdentityReviewStatus == "verified" {
		return identityView{State: b.IdentityReviewStatus}, nil
	}
	documents, err := q.ListPersonDocuments(r.Context(), db.ListPersonDocumentsParams{TenantID: tenantID, BookingVisitorID: b.PersonID})
	if err != nil {
		return identityView{}, fmt.Errorf("list documents: %w", err)
	}
	if b.IdentityReviewStatus == Rejected {
		for _, d := range documents {
			if d.ReviewStatus == Rejected {
				return identityView{State: Rejected, Reason: d.Reason}, nil
			}
		}
		return identityView{State: Rejected}, nil
	}
	if len(documents) == 0 {
		return identityView{State: "missing"}, nil
	}
	switch newest := documents[0]; {
	case newest.ScanStatus == "infected" || newest.ScanStatus == "failed":
		return identityView{State: "refused"}, nil
	case newest.DeletedAt != nil:
		return identityView{State: "missing"}, nil
	case newest.ScanStatus == "clean":
		return identityView{State: "waiting"}, nil
	default:
		return identityView{State: "checking"}, nil
	}
}

func (s *Service) publicCancel(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Reason *string `json:"reason"`
	}
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	reason, err := comment(in.Reason, "reason", false)
	if err != nil {
		return err
	}
	return s.publicChange(w, r, func(q *db.Queries, b db.LockBookingRow) error {
		return s.cancel(r.Context(), q, b, actor{kind: byVisitor}, reason)
	})
}

func (s *Service) publicReschedule(w http.ResponseWriter, r *http.Request) error {
	var in move
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	if err := s.checkMove(&in); err != nil {
		return err
	}
	return s.publicChange(w, r, func(q *db.Queries, b db.LockBookingRow) error {
		return s.reschedule(r.Context(), q, b, actor{kind: byVisitor}, in)
	})
}

func (s *Service) publicChange(w http.ResponseWriter, r *http.Request, change func(*db.Queries, db.LockBookingRow) error) error {
	tenantID, hash, err := s.followed(r, changeIP)
	if err != nil {
		return err
	}
	err = s.DB.InTenant(r.Context(), tenantID, func(q *db.Queries) error {
		found, err := byHash(r, q, tenantID, hash)
		if err != nil {
			return err
		}
		b, err := lock(r.Context(), q, tenantID, found.ID)
		if err != nil {
			return err
		}
		return change(q, b)
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (s *Service) publicUpload(w http.ResponseWriter, r *http.Request) error {
	tenantID, hash, err := s.followed(r, changeIP)
	if err != nil {
		return err
	}
	var in struct {
		document.File
		NoticeVersion *int32 `json:"privacy_notice_version"`
	}
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	if err := in.Check(); err != nil {
		return err
	}
	var out document.Started
	err = s.DB.InTenant(r.Context(), tenantID, func(q *db.Queries) error {
		b, err := byHash(r, q, tenantID, hash)
		if err != nil {
			return err
		}
		if !open(b.Status, b.ScheduledEnd, s.Now()) {
			return errNotWaiting
		}
		notice, err := openNotice(r, q, tenantID, b)
		if err != nil {
			return err
		}
		if notice != nil {
			version, err := acceptedNotice(r, q, tenantID, in.NoticeVersion)
			if err != nil {
				return err
			}
			if err := s.consent(r, q, tenantID, b.VisitorID, b.ID, version); err != nil {
				return err
			}
		}
		out, err = s.Documents.StartByVisitor(r.Context(), q, tenantID, b.VisitorID, in.File)
		return err
	})
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusCreated, out)
	return nil
}

func (s *Service) publicUploaded(w http.ResponseWriter, r *http.Request) error {
	tenantID, hash, err := s.followed(r)
	if err != nil {
		return err
	}
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	var visitorID uuid.UUID
	err = s.DB.InTenant(r.Context(), tenantID, func(q *db.Queries) error {
		b, err := byHash(r, q, tenantID, hash)
		visitorID = b.VisitorID
		return err
	})
	if err != nil {
		return err
	}
	status, err := s.Documents.CompleteByVisitor(r.Context(), tenantID, visitorID, id)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]string{"scan_status": status})
	return nil
}

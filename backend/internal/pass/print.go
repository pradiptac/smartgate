package pass

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/google/uuid"

	"github.com/pradiptac/smartgate/backend/internal/apperr"
	"github.com/pradiptac/smartgate/backend/internal/database"
	"github.com/pradiptac/smartgate/backend/internal/database/db"
	"github.com/pradiptac/smartgate/backend/internal/rbac"
)

func (s *Service) facts(tenantID uuid.UUID, r Record) (Facts, error) {
	token, _ := Token(s.Box, tenantID, r.ID)
	f := Facts{
		Tenant: r.TenantName, BrandColor: value(r.BrandColor), Number: r.PassNumber, Link: URL(s.VisitorWebURL, token), Name: r.FullName,
		Organization: value(r.Organization), Host: r.HostName, Department: value(r.Department), Category: value(r.Category),
		Location: r.LocationName, Timezone: r.Timezone, Start: r.ScheduledStart, End: r.ScheduledEnd, ValidUntil: r.ValidUntil,
		NeedsIdentity: r.IdentityReviewStatus == "pending" || r.IdentityReviewStatus == "rejected",
	}
	if len(r.Address) > 0 {
		var a struct {
			Line1      *string `json:"line1"`
			Line2      *string `json:"line2"`
			City       *string `json:"city"`
			PostalCode *string `json:"postal_code"`
		}
		if err := json.Unmarshal(r.Address, &a); err != nil {
			return f, fmt.Errorf("decode address: %w", err)
		}
		town := strings.TrimSpace(value(a.City) + " " + value(a.PostalCode))
		for _, line := range []string{value(a.Line1), value(a.Line2), town} {
			if line != "" {
				f.Address = append(f.Address, line)
			}
		}
	}
	return f, nil
}

// sheet is the pass as a PDF file.
func (s *Service) sheet(tenantID uuid.UUID, r Record) ([]byte, error) {
	f, err := s.facts(tenantID, r)
	if err != nil {
		return nil, err
	}
	layout, err := readLayout(r.Layout)
	if err != nil {
		return nil, err
	}
	page, err := Sheet(f, layout)
	if err != nil {
		return nil, err
	}
	return page.PDF("Visitor pass " + r.PassNumber), nil
}

// card is the visitor card as a PDF file, with the photo if the design has one.
func (s *Service) card(ctx context.Context, tenantID uuid.UUID, r Record) ([]byte, error) {
	f, err := s.facts(tenantID, r)
	if err != nil {
		return nil, err
	}
	layout, err := readLayout(r.Layout)
	if err != nil {
		return nil, err
	}
	if layout.ShowPhoto && r.PhotoKey != nil {
		file, err := s.Store.Get(ctx, *r.PhotoKey)
		if err != nil {
			return nil, err
		}
		defer file.Close() //nolint:errcheck // It was only read.
		var photo bytes.Buffer
		if _, err := io.Copy(&photo, file); err != nil {
			return nil, fmt.Errorf("read photo: %w", err)
		}
		f.Photo = photo.Bytes()
	}
	page, err := Card(f, layout)
	if err != nil {
		return nil, err
	}
	return page.PDF("Visitor card " + r.PassNumber), nil
}

// What reception can print.
const (
	printCard = "card"
	printPass = "pass"
)

// print draws a file for reception and records who asked for it.
func (s *Service) print(ctx context.Context, p *rbac.Principal, id uuid.UUID, what string) (file []byte, number string, err error) {
	if !p.Grants.CanSomewhere(rbac.PassIssue) {
		return nil, "", apperr.Forbidden
	}
	if what != printCard && what != printPass {
		return nil, "", apperr.Problems{"document": "Choose what to print."}.Err()
	}
	var r Record
	err = s.DB.InTenant(ctx, p.TenantID, func(q *db.Queries) error {
		at, err := q.FindPassBooking(ctx, db.FindPassBookingParams{TenantID: p.TenantID, ID: id})
		if database.IsNotFound(err) {
			return apperr.NotFound
		}
		if err != nil {
			return fmt.Errorf("find pass: %w", err)
		}
		if _, err := lock(ctx, q, p, rbac.PassIssue, at.BookingID); err != nil {
			return err
		}
		if r, err = s.read(ctx, q, db.ReadPassesParams{TenantID: p.TenantID, ID: &id}); err != nil {
			return err
		}
		state := Check(r, s.Now())
		if !state.shows() {
			return errNotActive
		}
		if what == printCard && (state == IdentityRequired || state == IdentityRejected) {
			return errIdentity
		}
		by := By{UserID: p.UserID}
		if err := s.history(ctx, q, p.TenantID, id, "printed", by, nil, nil); err != nil {
			return err
		}
		return record(ctx, q, p.TenantID, id, "printed", by, map[string]any{"document": what})
	})
	if err != nil {
		return nil, "", err
	}
	if what == printCard {
		file, err = s.card(ctx, p.TenantID, r)
	} else {
		file, err = s.sheet(p.TenantID, r)
	}
	return file, r.PassNumber, err
}

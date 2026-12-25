// Package audit appends to the audit log.
package audit

import (
	"context"
	"encoding/json"
	"fmt"
	"net/netip"

	"github.com/google/uuid"

	"github.com/pradiptac/smartgate/backend/internal/database/db"
)

// Request identifies the HTTP request behind an action.
type Request struct {
	ID        string
	IP        netip.Addr
	UserAgent string
}

type requestKey struct{}

// WithRequest stores request details in a context, where Record finds them.
func WithRequest(ctx context.Context, r Request) context.Context {
	return context.WithValue(ctx, requestKey{}, r)
}

// RequestFrom returns the request details, or zero values outside a request.
func RequestFrom(ctx context.Context) Request {
	r, _ := ctx.Value(requestKey{}).(Request)
	return r
}

// Address returns the client address, or nil when it is unknown.
func (r Request) Address() *netip.Addr {
	if !r.IP.IsValid() {
		return nil
	}
	return &r.IP
}

// Event is one entry. Before and After must not hold passwords, codes, tokens or the
// contents of documents.
type Event struct {
	TenantID uuid.UUID
	// UserID is who acted. Leave it empty for visitors and the system.
	UserID       uuid.UUID
	Visitor      bool
	Action       string
	ResourceType string
	ResourceID   uuid.UUID
	Before       any
	After        any
}

// Record writes an entry in the caller's transaction, so an action and its audit entry
// are committed together or not at all.
func Record(ctx context.Context, q *db.Queries, e Event) error {
	request := RequestFrom(ctx)
	params := db.InsertAuditLogParams{
		TenantID: e.TenantID, ActorType: "system", Action: e.Action, ResourceType: e.ResourceType,
		ResourceID: optional(e.ResourceID), ActorUserID: optional(e.UserID), IpAddress: request.Address(),
	}
	if e.Visitor {
		params.ActorType = "visitor"
	}
	if e.UserID != uuid.Nil {
		params.ActorType = "user"
	}
	if request.ID != "" {
		params.RequestID = &request.ID
	}
	if request.UserAgent != "" {
		params.UserAgent = &request.UserAgent
	}
	var err error
	if params.BeforeData, err = encode(e.Before); err != nil {
		return err
	}
	if params.AfterData, err = encode(e.After); err != nil {
		return err
	}
	if err := q.InsertAuditLog(ctx, params); err != nil {
		return fmt.Errorf("write audit log: %w", err)
	}
	return nil
}

func encode(value any) (json.RawMessage, error) {
	if value == nil {
		return nil, nil
	}
	data, err := json.Marshal(value)
	if err != nil {
		return nil, fmt.Errorf("encode audit data: %w", err)
	}
	return data, nil
}

func optional(id uuid.UUID) *uuid.UUID {
	if id == uuid.Nil {
		return nil
	}
	return &id
}

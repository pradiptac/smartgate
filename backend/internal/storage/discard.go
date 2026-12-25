package storage

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/google/uuid"

	"github.com/pradiptac/smartgate/backend/internal/outbox"
)

// EventDiscard asks the worker to delete files that nothing refers to any more.
const EventDiscard = "file.discard"

// patience is the number of attempts for work that must not be given up on because a
// service is down for some hours. With the longest delay between attempts it lasts weeks.
const patience = 1000

type discardPayload struct {
	Keys []string `json:"keys"`
}

// Discard is the event that deletes files once the caller's transaction commits.
func Discard(tenantID uuid.UUID, keys ...string) outbox.Event {
	return outbox.Event{TenantID: tenantID, Type: EventDiscard, Payload: discardPayload{Keys: keys}, MaxAttempts: patience}
}

// HandleDiscard does the work of Discard.
func (s *Store) HandleDiscard(ctx context.Context, d outbox.Delivery) error {
	var payload discardPayload
	if err := json.Unmarshal(d.Payload, &payload); err != nil {
		return outbox.Permanent(fmt.Errorf("decode payload: %w", err))
	}
	for _, key := range payload.Keys {
		if !strings.HasPrefix(key, "tenant/"+d.TenantID.String()+"/") {
			return outbox.Permanent(fmt.Errorf("file %q belongs to another tenant", key))
		}
	}
	return s.Delete(ctx, payload.Keys...)
}

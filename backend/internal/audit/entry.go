package audit

import (
	"encoding/json"
	"net/netip"
	"time"

	"github.com/google/uuid"
)

// Entry is an audit log entry as the API returns it.
type Entry struct {
	ID           uuid.UUID       `json:"id"`
	ActorType    string          `json:"actor_type"`
	ActorUserID  *uuid.UUID      `json:"actor_user_id"`
	ActorName    *string         `json:"actor_name"`
	Action       string          `json:"action"`
	ResourceType string          `json:"resource_type"`
	ResourceID   *uuid.UUID      `json:"resource_id"`
	RequestID    *string         `json:"request_id"`
	IPAddress    *netip.Addr     `json:"ip_address"`
	Before       json.RawMessage `json:"before"`
	After        json.RawMessage `json:"after"`
	CreatedAt    time.Time       `json:"created_at"`
}

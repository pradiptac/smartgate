package contact

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/pradiptac/smartgate/backend/internal/httpx"
)

// PublicRoutes serves visitors, who have no account.
func (s *Service) PublicRoutes(r chi.Router) {
	r.Method(http.MethodPost, "/auth/visitor/challenge", httpx.Handler(s.challenge))
	r.Method(http.MethodPost, "/auth/visitor/verify", httpx.Handler(s.verify))
}

func (s *Service) challenge(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Tenant string `json:"tenant"`
		Type   Type   `json:"type"`
		Value  string `json:"value"`
	}
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	challenge, err := s.Start(r.Context(), in.Tenant, in.Type, in.Value)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusCreated, challenge)
	return nil
}

func (s *Service) verify(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Tenant      string    `json:"tenant"`
		ChallengeID uuid.UUID `json:"challenge_id"`
		Code        string    `json:"code"`
	}
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	verification, err := s.Verify(r.Context(), in.Tenant, in.ChallengeID, in.Code)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, verification)
	return nil
}

package auth

import (
	"errors"
	"fmt"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"

	"github.com/pradiptac/smartgate/backend/internal/apperr"
	"github.com/pradiptac/smartgate/backend/internal/secrets"
)

const (
	accessLifetime = 10 * time.Minute
	tokenIssuer    = "gatepass"
	tokenAudience  = "gatepass-api"
)

type claims struct {
	jwt.RegisteredClaims
	TenantID  uuid.UUID `json:"tid"`
	SessionID uuid.UUID `json:"sid"`
}

type identity struct {
	tenantID, userID, sessionID uuid.UUID
}

// Tokens signs and checks access tokens.
type Tokens struct {
	current string
	keys    map[string][]byte
}

// NewTokens reads signing keys in the format of secrets.ParseKeys.
func NewTokens(text string) (*Tokens, error) {
	ids, keys, err := secrets.ParseKeys(text)
	if err != nil {
		return nil, fmt.Errorf("JWT keys: %w", err)
	}
	return &Tokens{current: ids[0], keys: keys}, nil
}

func (t *Tokens) sign(who identity, now time.Time) (string, time.Time, error) {
	expires := now.Add(accessLifetime)
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims{
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer: tokenIssuer, Audience: jwt.ClaimStrings{tokenAudience}, Subject: who.userID.String(),
			IssuedAt: jwt.NewNumericDate(now), ExpiresAt: jwt.NewNumericDate(expires),
		},
		TenantID: who.tenantID, SessionID: who.sessionID,
	})
	token.Header["kid"] = t.current
	signed, err := token.SignedString(t.keys[t.current])
	if err != nil {
		return "", time.Time{}, fmt.Errorf("sign access token: %w", err)
	}
	return signed, expires, nil
}

func (t *Tokens) parse(text string, now time.Time) (identity, error) {
	var c claims
	_, err := jwt.ParseWithClaims(text, &c, func(token *jwt.Token) (any, error) {
		id, _ := token.Header["kid"].(string)
		key, ok := t.keys[id]
		if !ok {
			return nil, errors.New("unknown key")
		}
		return key, nil
	},
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}), jwt.WithIssuer(tokenIssuer),
		jwt.WithAudience(tokenAudience), jwt.WithExpirationRequired(), jwt.WithTimeFunc(func() time.Time { return now }))
	if err != nil {
		return identity{}, apperr.Unauthenticated
	}
	userID, err := uuid.Parse(c.Subject)
	if err != nil {
		return identity{}, apperr.Unauthenticated
	}
	return identity{tenantID: c.TenantID, userID: userID, sessionID: c.SessionID}, nil
}

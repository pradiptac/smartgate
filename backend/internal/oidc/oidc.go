// Package oidc signs people in with an account that their company manages, by OpenID Connect
// with an authorization code. It knows Microsoft Entra and Google Workspace, and their
// addresses are fixed: no customer can make the server call an address of their choice.
package oidc

import (
	"context"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// The kinds of provider.
const (
	Microsoft = "microsoft"
	Google    = "google"
)

// MicrosoftAddress is where most of the world signs in to Microsoft. Some national clouds have their own.
const MicrosoftAddress = "https://login.microsoftonline.com"

const (
	callTimeout = 8 * time.Second
	maxAnswer   = 1 << 20
	keyLifetime = 24 * time.Hour
	// keyPause is the least time between two looks for a key that is not known.
	keyPause = time.Minute
	leeway   = time.Minute
)

// Errors that the person, or their IT, can do something about.
var (
	// ErrExpired says that the code was used, is too old, or belongs to another sign-in.
	ErrExpired = errors.New("the provider does not know the code")
	// ErrSetup says that the provider does not accept GatePass itself.
	ErrSetup = errors.New("the provider refused the client")
	// ErrOutsider says that the account does not belong to the directory of the customer.
	ErrOutsider = errors.New("the account is not a member of the directory")
	// ErrToken says that the proof of who signed in is not good.
	ErrToken = errors.New("the ID token is not valid")
)

// errNoKeys says that the keys of the provider cannot be read now.
var errNoKeys = errors.New("no keys to check the ID token with")

// Provider is one customer's directory and what GatePass is registered as in it.
type Provider struct {
	Kind string
	// Directory is the ID of a Microsoft directory, or the domain of a Google Workspace.
	Directory    string
	ClientID     string
	ClientSecret string
}

// Attempt is what must be the same at the start and the end of a sign-in.
type Attempt struct {
	State, Nonce, Verifier, RedirectURL string
}

// Account is who signed in. Issuer and Subject together never change and are never given to
// somebody else. Email can change, so it serves to find a person once and never again.
type Account struct {
	Issuer, Subject, Email string
}

// Endpoints are the addresses of a provider.
type Endpoints struct {
	Issuers                []string
	Authorize, Token, Keys string
}

// Client talks to the providers.
type Client struct {
	HTTP *http.Client
	Now  func() time.Time
	// MicrosoftAddress replaces the usual one.
	MicrosoftAddress string
	// Google replaces the usual addresses in tests.
	Google *Endpoints

	mu   sync.Mutex
	keys map[string]keySet
}

type keySet struct {
	keys map[string]*rsa.PublicKey
	at   time.Time
}

// NewClient returns a client that follows no redirects and does not wait long.
func NewClient(microsoftAddress string, now func() time.Time) *Client {
	return &Client{Now: now, MicrosoftAddress: microsoftAddress, HTTP: &http.Client{
		Timeout:       callTimeout,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

func (c *Client) endpoints(p Provider) (Endpoints, error) {
	switch {
	case p.Kind == Microsoft:
		base := c.MicrosoftAddress + "/" + url.PathEscape(p.Directory)
		return Endpoints{
			Issuers:   []string{base + "/v2.0"},
			Authorize: base + "/oauth2/v2.0/authorize", Token: base + "/oauth2/v2.0/token", Keys: base + "/discovery/v2.0/keys",
		}, nil
	case p.Kind == Google && c.Google != nil:
		return *c.Google, nil
	case p.Kind == Google:
		return Endpoints{ //nolint:gosec // Public addresses and no credentials.
			Issuers:   []string{"https://accounts.google.com", "accounts.google.com"},
			Authorize: "https://accounts.google.com/o/oauth2/v2/auth", Token: "https://oauth2.googleapis.com/token", Keys: "https://www.googleapis.com/oauth2/v3/certs",
		}, nil
	}
	return Endpoints{}, fmt.Errorf("unknown provider %q", p.Kind)
}

// SignInURL is where the browser goes to sign in.
func (c *Client) SignInURL(p Provider, a Attempt) (string, error) {
	e, err := c.endpoints(p)
	if err != nil {
		return "", err
	}
	challenge := sha256.Sum256([]byte(a.Verifier))
	query := url.Values{
		"client_id": {p.ClientID}, "response_type": {"code"}, "response_mode": {"query"}, "redirect_uri": {a.RedirectURL},
		"scope": {"openid profile email"}, "state": {a.State}, "nonce": {a.Nonce},
		"code_challenge": {base64.RawURLEncoding.EncodeToString(challenge[:])}, "code_challenge_method": {"S256"},
		// Desks are shared: whoever signs in chooses the account.
		"prompt": {"select_account"},
	}
	if p.Kind == Google {
		query.Set("hd", p.Directory) // Only a hint. The answer is checked in accept.
	}
	return e.Authorize + "?" + query.Encode(), nil
}

// Finish exchanges the code for the account that signed in.
func (c *Client) Finish(ctx context.Context, p Provider, a Attempt, code string) (Account, error) {
	e, err := c.endpoints(p)
	if err != nil {
		return Account{}, err
	}
	form := url.Values{
		"grant_type": {"authorization_code"}, "code": {code}, "redirect_uri": {a.RedirectURL}, "code_verifier": {a.Verifier},
		"client_id": {p.ClientID}, "client_secret": {p.ClientSecret},
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, e.Token, strings.NewReader(form.Encode()))
	if err != nil {
		return Account{}, err
	}
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	var answer struct {
		IDToken string `json:"id_token"`
		Error   string `json:"error"`
	}
	status, err := c.call(request, &answer)
	switch {
	case err != nil:
		return Account{}, fmt.Errorf("exchange code: %w", err)
	case answer.Error == "invalid_grant":
		return Account{}, ErrExpired
	case answer.Error != "" && status < http.StatusInternalServerError:
		return Account{}, fmt.Errorf("%w: %.60q", ErrSetup, answer.Error)
	case status != http.StatusOK || answer.IDToken == "":
		return Account{}, fmt.Errorf("exchange code: status %d without an ID token", status)
	}
	return c.accept(ctx, p, e, answer.IDToken, a.Nonce)
}

type claims struct {
	jwt.RegisteredClaims
	Nonce string `json:"nonce"`
	// Of Microsoft. ObjectID is the same for every application of a directory, unlike the subject.
	// IdentityProvider is there if the account belongs to another directory.
	DirectoryID       string `json:"tid"`
	ObjectID          string `json:"oid"`
	IdentityProvider  string `json:"idp"`
	PreferredUsername string `json:"preferred_username"`
	// Of Google.
	HostedDomain  string `json:"hd"`
	Email         string `json:"email"`
	EmailVerified bool   `json:"email_verified"`
}

func (c *Client) accept(ctx context.Context, p Provider, e Endpoints, token, nonce string) (Account, error) {
	var got claims
	_, err := jwt.ParseWithClaims(token, &got, func(t *jwt.Token) (any, error) {
		id, _ := t.Header["kid"].(string)
		return c.key(ctx, e.Keys, id)
	},
		jwt.WithValidMethods([]string{jwt.SigningMethodRS256.Alg()}), jwt.WithAudience(p.ClientID),
		jwt.WithExpirationRequired(), jwt.WithIssuedAt(), jwt.WithLeeway(leeway), jwt.WithTimeFunc(c.Now))
	switch {
	case errors.Is(err, errNoKeys):
		return Account{}, err
	case err != nil:
		return Account{}, fmt.Errorf("%w: %w", ErrToken, err)
	case !slices.Contains(e.Issuers, got.Issuer):
		return Account{}, fmt.Errorf("%w: another issuer", ErrToken)
	case got.Nonce == "" || got.Nonce != nonce:
		return Account{}, fmt.Errorf("%w: another sign-in", ErrToken)
	}
	account := Account{Issuer: e.Issuers[0]}
	if p.Kind == Microsoft {
		// A guest has an address that another company, or the guest, has chosen.
		if !strings.EqualFold(got.DirectoryID, p.Directory) || got.IdentityProvider != "" && got.IdentityProvider != got.Issuer {
			return Account{}, ErrOutsider
		}
		account.Subject, account.Email = got.ObjectID, got.PreferredUsername
	} else {
		if !strings.EqualFold(got.HostedDomain, p.Directory) || !got.EmailVerified {
			return Account{}, ErrOutsider
		}
		account.Subject, account.Email = got.Subject, got.Email
	}
	if account.Subject == "" {
		return Account{}, fmt.Errorf("%w: it does not say whose it is", ErrToken)
	}
	return account, nil
}

// key finds a signing key. Providers replace theirs without notice, so an unknown one is
// looked for again, but not so often that made-up tokens cause many calls.
func (c *Client) key(ctx context.Context, address, id string) (*rsa.PublicKey, error) {
	c.mu.Lock()
	set := c.keys[address]
	c.mu.Unlock()
	age := c.Now().Sub(set.at)
	key := set.keys[id]
	if key == nil && age > keyPause || age > keyLifetime {
		fresh, err := c.fetchKeys(ctx, address)
		if err != nil {
			return nil, fmt.Errorf("%w: %w", errNoKeys, err)
		}
		c.mu.Lock()
		if c.keys == nil {
			c.keys = map[string]keySet{}
		}
		c.keys[address] = keySet{keys: fresh, at: c.Now()}
		c.mu.Unlock()
		key = fresh[id]
	}
	if key == nil {
		return nil, errors.New("unknown key")
	}
	return key, nil
}

func (c *Client) fetchKeys(ctx context.Context, address string) (map[string]*rsa.PublicKey, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	var answer struct {
		Keys []struct {
			ID       string `json:"kid"`
			Type     string `json:"kty"`
			Use      string `json:"use"`
			Modulus  string `json:"n"`
			Exponent string `json:"e"`
		} `json:"keys"`
	}
	status, err := c.call(request, &answer)
	if err != nil {
		return nil, fmt.Errorf("fetch keys: %w", err)
	}
	if status != http.StatusOK {
		return nil, fmt.Errorf("fetch keys: status %d", status)
	}
	keys := map[string]*rsa.PublicKey{}
	for _, k := range answer.Keys {
		modulus, err1 := base64.RawURLEncoding.DecodeString(k.Modulus)
		exponent, err2 := base64.RawURLEncoding.DecodeString(k.Exponent)
		if k.Type != "RSA" || k.Use != "" && k.Use != "sig" || err1 != nil || err2 != nil || len(modulus) < 256 || len(exponent) == 0 || len(exponent) > 4 {
			continue
		}
		keys[k.ID] = &rsa.PublicKey{N: new(big.Int).SetBytes(modulus), E: int(new(big.Int).SetBytes(exponent).Int64())}
	}
	return keys, nil
}

// call sends a request and reads the answer, which is JSON also if it is an error.
func (c *Client) call(request *http.Request, into any) (int, error) {
	request.Header.Set("Accept", "application/json")
	response, err := c.HTTP.Do(request)
	if err != nil {
		return 0, err
	}
	defer response.Body.Close() //nolint:errcheck // Nothing is written.
	body, err := io.ReadAll(io.LimitReader(response.Body, maxAnswer))
	if err != nil {
		return 0, err
	}
	if err := json.Unmarshal(body, into); err != nil {
		return 0, fmt.Errorf("status %d is not JSON", response.StatusCode)
	}
	return response.StatusCode, nil
}

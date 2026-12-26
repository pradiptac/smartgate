// Package testkit gives each test its own migrated PostgreSQL database and an API that
// checks its own responses against the OpenAPI contract.
package testkit

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/base32"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/getkin/kin-openapi/openapi3filter"
	"github.com/getkin/kin-openapi/routers"
	"github.com/getkin/kin-openapi/routers/gorillamux"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	_ "github.com/jackc/pgx/v5/stdlib" // Registers the driver for goose.
	"github.com/pressly/goose/v3"

	"github.com/pradiptac/smartgate/backend/api"
	"github.com/pradiptac/smartgate/backend/internal/auth"
	"github.com/pradiptac/smartgate/backend/internal/database"
	"github.com/pradiptac/smartgate/backend/internal/database/db"
	"github.com/pradiptac/smartgate/backend/internal/oidc"
	"github.com/pradiptac/smartgate/backend/internal/rbac"
	"github.com/pradiptac/smartgate/backend/internal/secrets"
	"github.com/pradiptac/smartgate/backend/internal/server"
	"github.com/pradiptac/smartgate/backend/internal/storage"
	"github.com/pradiptac/smartgate/backend/internal/tenant"
	"github.com/pradiptac/smartgate/backend/migrations"
)

// Password is the password of every user that the kit creates.
const Password = "correct horse battery"

var passwordHash = sync.OnceValue(func() string { return secrets.HashPassword(Password) })

// Database is a migrated database and the logins of each role. The logins have no
// special rights, so tests meet the same row-level security as production.
type Database struct {
	Owner    *pgxpool.Pool
	App      *database.DB
	Worker   *database.DB
	Platform *database.DB
	AppPool  *pgxpool.Pool
	WorkPool *pgxpool.Pool
}

func adminURL(t testing.TB) string {
	t.Helper()
	if testing.Short() {
		t.Skip("needs PostgreSQL")
	}
	// A missing database fails the test and does not skip it. Isolation tests that
	// quietly do not run are worse than none.
	return cmpOr(os.Getenv("GATEPASS_TEST_DATABASE_URL"), "postgres://postgres:postgres@localhost:5432/postgres?sslmode=disable")
}

func cmpOr(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

func with(t testing.TB, base, dbName, user string) string {
	t.Helper()
	u, err := url.Parse(base)
	Must(t, err)
	u.Path = "/" + dbName
	if user != "" {
		u.User = url.UserPassword(user, "test")
	}
	return u.String()
}

var (
	templateOnce sync.Once
	templateName string
	templateErr  error
)

// prepare migrates a template database once per version of the migrations. Copying it is
// much faster than migrating again for every test.
func prepare(admin string) (string, error) {
	hash := sha256.New()
	err := fs.WalkDir(migrations.FS, ".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		data, err := migrations.FS.ReadFile(path)
		hash.Write(data)
		return err
	})
	if err != nil {
		return "", err
	}
	name := fmt.Sprintf("gatepass_template_%x", hash.Sum(nil)[:6])

	ctx := context.Background()
	conn, err := sql.Open("pgx", admin)
	if err != nil {
		return "", err
	}
	defer conn.Close() //nolint:errcheck // Test code.
	lock, err := conn.Conn(ctx)
	if err != nil {
		return "", fmt.Errorf("tests need PostgreSQL (see backend/README.md): %w", err)
	}
	defer lock.Close() //nolint:errcheck // Test code.
	// Go runs the tests of each package in its own process.
	if _, err := lock.ExecContext(ctx, "SELECT pg_advisory_lock(727360)"); err != nil {
		return "", err
	}
	defer lock.ExecContext(ctx, "SELECT pg_advisory_unlock(727360)") //nolint:errcheck // Closing frees it too.

	var exists bool
	if err := lock.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM pg_database WHERE datname = $1)", name).Scan(&exists); err != nil || exists {
		return name, err
	}
	building := name + "_building"
	for _, statement := range []string{"DROP DATABASE IF EXISTS " + building, "CREATE DATABASE " + building} {
		if _, err := lock.ExecContext(ctx, statement); err != nil {
			return "", err
		}
	}
	u, err := url.Parse(admin)
	if err != nil {
		return "", err
	}
	u.Path = "/" + building
	if err := migrate(ctx, u.String()); err != nil {
		return "", err
	}
	for _, role := range []string{"app", "worker", "platform"} {
		if _, err := lock.ExecContext(ctx, fmt.Sprintf(`DO $$ BEGIN
			IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'gatepass_test_%[1]s') THEN
				CREATE ROLE gatepass_test_%[1]s LOGIN PASSWORD 'test' IN ROLE gatepass_%[1]s;
			END IF; END $$`, role)); err != nil {
			return "", err
		}
	}
	_, err = lock.ExecContext(ctx, "ALTER DATABASE "+building+" RENAME TO "+name)
	return name, err
}

func migrate(ctx context.Context, url string) error {
	conn, err := sql.Open("pgx", url)
	if err != nil {
		return err
	}
	defer conn.Close() //nolint:errcheck // Test code.
	provider, err := goose.NewProvider(goose.DialectPostgres, conn, migrations.FS)
	if err != nil {
		return err
	}
	_, err = provider.Up(ctx)
	return err
}

// NewDatabase returns a database that no other test uses.
func NewDatabase(t testing.TB) *Database {
	t.Helper()
	admin := adminURL(t)
	templateOnce.Do(func() { templateName, templateErr = prepare(admin) })
	Must(t, templateErr)

	ctx := context.Background()
	name := "gatepass_test_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	control, err := pgxpool.New(ctx, admin)
	Must(t, err)
	_, err = control.Exec(ctx, "CREATE DATABASE "+name+" TEMPLATE "+templateName)
	Must(t, err)

	d := &Database{}
	pool := func(user string) *pgxpool.Pool {
		p, err := pgxpool.New(ctx, with(t, admin, name, user))
		Must(t, err)
		return p
	}
	open := func(user string) *database.DB {
		opened, err := database.Open(ctx, with(t, admin, name, user))
		Must(t, err)
		return opened
	}
	d.Owner, d.AppPool, d.WorkPool = pool(""), pool("gatepass_test_app"), pool("gatepass_test_worker")
	d.App, d.Worker, d.Platform = open("gatepass_test_app"), open("gatepass_test_worker"), open("gatepass_test_platform")
	t.Cleanup(func() {
		for _, p := range []*pgxpool.Pool{d.Owner, d.AppPool, d.WorkPool} {
			p.Close()
		}
		for _, p := range []*database.DB{d.App, d.Worker, d.Platform} {
			p.Close()
		}
		if _, err := control.Exec(ctx, "DROP DATABASE "+name+" WITH (FORCE)"); err != nil {
			t.Logf("drop test database: %v", err)
		}
		control.Close()
	})
	return d
}

// WebOrigin is the web app that may upload to the test bucket.
const WebOrigin = "https://reception.test"

var openStore = sync.OnceValues(func() (*storage.Store, error) {
	s := storage.Open(storage.Config{
		Endpoint: cmpOr(os.Getenv("GATEPASS_TEST_STORAGE_ENDPOINT"), "http://localhost:9000"),
		Region:   "us-east-1", Bucket: "gatepass-test", AccessKey: "gatepass", SecretKey: "gatepass-dev",
	})
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	return s, s.Prepare(ctx, []string{WebOrigin})
})

// Store returns a bucket in a real storage service. All tests share it; keys hold random
// IDs, so they do not meet.
func Store(t testing.TB) *storage.Store {
	t.Helper()
	s, err := openStore()
	if err != nil {
		t.Fatalf("tests need the storage service (see backend/README.md): %v", err)
	}
	return s
}

// Clock is a clock that tests move by hand.
type Clock struct {
	mu  sync.Mutex
	now time.Time
}

// Now returns the clock's time.
func (c *Clock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

// Advance moves the clock.
func (c *Clock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

// registerFiles teaches the contract check the kinds of file that the API sends.
var registerFiles = sync.OnceFunc(func() {
	for _, kind := range []string{"application/pdf", "image/svg+xml", "text/csv", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"} {
		openapi3filter.RegisterBodyDecoder(kind, openapi3filter.FileBodyDecoder)
	}
})

// Env is a running API with its database.
type Env struct {
	*Database
	Box   *secrets.Box
	Clock *Clock
	Store *storage.Store
	// Companies is the client for company accounts. Tests point it to a provider of their own.
	Companies *oidc.Client
	Handler   http.Handler
	router    routers.Router
}

const tokenKey = 3

func key(b byte) string { return base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{b}, 32)) }

// Box returns encryption keys for tests.
func Box(t testing.TB) *secrets.Box {
	t.Helper()
	box, err := secrets.NewBox("test:"+key(1), key(2))
	Must(t, err)
	return box
}

// New starts an API. It has no Redis, so rate limits count in memory per Env.
func New(t testing.TB) *Env {
	t.Helper()
	d := NewDatabase(t)
	// Whole seconds survive the trip through PostgreSQL and JWT unchanged.
	e := &Env{Database: d, Box: Box(t), Clock: &Clock{now: time.Now().UTC().Truncate(time.Second)}, Store: Store(t)}
	e.Companies = oidc.NewClient("https://login.test", e.Clock.Now)
	tokens, err := auth.NewTokens("test:" + key(tokenKey))
	Must(t, err)
	e.Handler = server.New(server.Dependencies{
		DB: d.App, Box: e.Box, Store: e.Store, Tokens: tokens, Now: e.Clock.Now, PhoneRegion: "IN", VisitorWebURL: "https://visit.example", SecureCookies: true,
		Companies: e.Companies, AdminWebURL: "https://admin.example", ReceptionWebURL: "https://reception.example",
		Log: slog.New(slog.DiscardHandler),
	})
	registerFiles()
	contract, err := openapi3.NewLoader().LoadFromData(api.Contract)
	Must(t, err)
	e.router, err = gorillamux.NewRouter(contract)
	Must(t, err)
	return e
}

// Response is an API response that has been checked against the contract.
type Response struct {
	t       testing.TB
	Status  int
	Header  http.Header
	Cookies []*http.Cookie
	Body    []byte
}

// Decode reads the body into a value.
func (r *Response) Decode(into any) {
	r.t.Helper()
	if err := json.Unmarshal(r.Body, into); err != nil {
		r.t.Fatalf("decode %s: %v", r.Body, err)
	}
}

// Want fails the test unless the response has this status and, for errors, this code.
func (r *Response) Want(status int, code string) *Response {
	r.t.Helper()
	var body struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	if status >= 400 {
		r.Decode(&body)
	}
	if r.Status != status || body.Error.Code != code {
		r.t.Fatalf("got %d %s, want %d %s\n%s", r.Status, body.Error.Code, status, code, r.Body)
	}
	return r
}

// Option changes a request.
type Option func(*http.Request)

// Bearer adds an access token.
func Bearer(token string) Option {
	return func(r *http.Request) { r.Header.Set("Authorization", "Bearer "+token) }
}

// Lasting keeps a session alive however far a test moves the clock.
func (e *Env) Lasting(t testing.TB, session Option) Option {
	t.Helper()
	signingKey := bytes.Repeat([]byte{tokenKey}, 32)
	return func(r *http.Request) {
		session(r)
		now, claims := e.Clock.Now(), jwt.MapClaims{}
		_, _, err := jwt.NewParser().ParseUnverified(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "), claims)
		Must(t, err)
		claims["iat"], claims["exp"] = now.Unix(), now.Add(time.Minute).Unix()
		token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
		token.Header["kid"] = "test"
		signed, err := token.SignedString(signingKey)
		Must(t, err)
		_, err = e.Owner.Exec(r.Context(), `UPDATE user_sessions SET expires_at = $2 WHERE id = $1`, claims["sid"], now.Add(time.Hour))
		Must(t, err)
		r.Header.Set("Authorization", "Bearer "+signed)
	}
}

// CSV is a request body that is sent as it is.
type CSV string

// JPEG is a photo that is sent as it is.
type JPEG []byte

// Do calls the API and checks the response against the contract.
func (e *Env) Do(t testing.TB, method, path string, body any, options ...Option) *Response {
	t.Helper()
	var payload []byte
	contentType := "application/json"
	switch body := body.(type) {
	case nil:
	case CSV:
		payload, contentType = []byte(body), "text/csv"
	case JPEG:
		payload, contentType = body, "image/jpeg"
	default:
		var err error
		payload, err = json.Marshal(body)
		Must(t, err)
	}
	r := httptest.NewRequestWithContext(t.Context(), method, "/api/v1"+path, bytes.NewReader(payload))
	if body != nil {
		r.Header.Set("Content-Type", contentType)
	}
	for _, option := range options {
		option(r)
	}
	recorder := httptest.NewRecorder()
	e.Handler.ServeHTTP(recorder, r)

	route, params, err := e.router.FindRoute(r)
	if err != nil {
		t.Fatalf("%s %s is not in the contract: %v", method, path, err)
	}
	input := &openapi3filter.ResponseValidationInput{
		RequestValidationInput: &openapi3filter.RequestValidationInput{Request: r, PathParams: params, Route: route},
		Status:                 recorder.Code, Header: recorder.Header(),
		Options: &openapi3filter.Options{IncludeResponseStatus: true},
	}
	input.SetBodyBytes(recorder.Body.Bytes())
	if err := openapi3filter.ValidateResponse(context.Background(), input); err != nil {
		t.Fatalf("%s %s breaks the contract: %v", method, path, err)
	}
	return &Response{t: t, Status: recorder.Code, Header: recorder.Header(), Cookies: recorder.Result().Cookies(), Body: recorder.Body.Bytes()}
}

// Tenant is a provisioned tenant.
type Tenant struct {
	tenant.Provisioned
	Slug string
	env  *Env
}

// NewTenant provisions a tenant the way production does.
func (e *Env) NewTenant(t testing.TB, slug string) *Tenant {
	t.Helper()
	p, err := tenant.Provision(context.Background(), e.Platform, e.Box, tenant.NewTenant{
		Slug: slug, Name: "Tenant " + slug, Timezone: "Asia/Kolkata", Mode: "saas",
		AdminName: "Admin", AdminEmail: "admin@" + slug + ".example", Actor: "test",
	}, nil)
	Must(t, err)
	return &Tenant{Provisioned: p, Slug: slug, env: e}
}

// User is an account that can sign in.
type User struct {
	ID         uuid.UUID
	EmployeeID uuid.UUID
	Email      string
	tenant     *Tenant
}

// NewUser adds an active employee with an account. A role is given tenant-wide unless
// scopes are passed. An empty role adds none.
func (tn *Tenant) NewUser(t testing.TB, name, role string, scopes ...rbac.Scope) *User {
	t.Helper()
	ctx := context.Background()
	u := &User{Email: name + "@" + tn.Slug + ".example", tenant: tn}
	hash := passwordHash()
	owner := db.New(tn.env.Owner)
	var err error
	u.EmployeeID, err = owner.InsertEmployee(ctx, db.InsertEmployeeParams{TenantID: tn.TenantID, CompanyID: tn.CompanyID, FullName: name, WorkEmail: &u.Email, AcceptsVisitors: true})
	Must(t, err)
	u.ID, err = owner.InsertUser(ctx, db.InsertUserParams{
		TenantID: tn.TenantID, DisplayName: name, Status: "active", PasswordHash: &hash, EmployeeID: &u.EmployeeID,
	})
	Must(t, err)
	Must(t, owner.InsertUserIdentity(ctx, db.InsertUserIdentityParams{TenantID: tn.TenantID, UserID: u.ID, IdentityType: "email", Value: u.Email}))
	if role == "" {
		return u
	}
	roleID, ok := tn.Roles[role]
	if !ok {
		t.Fatalf("no role %q", role)
	}
	tn.Assign(t, u, roleID, scopes...)
	return u
}

// Assign gives a role directly in the database, past every rule of the API.
func (tn *Tenant) Assign(t testing.TB, u *User, roleID uuid.UUID, scopes ...rbac.Scope) {
	t.Helper()
	ctx := context.Background()
	owner := db.New(tn.env.Owner)
	mode := "tenant"
	if len(scopes) > 0 {
		mode = "restricted"
	}
	id, err := owner.InsertUserRole(ctx, db.InsertUserRoleParams{TenantID: tn.TenantID, UserID: u.ID, RoleID: roleID, ScopeMode: mode})
	Must(t, err)
	for _, s := range scopes {
		params := db.InsertRoleScopeParams{TenantID: tn.TenantID, UserRoleID: id}
		switch s.Type {
		case rbac.CompanyScope:
			params.CompanyID = &s.ID
		case rbac.LocationScope:
			params.LocationID = &s.ID
		case rbac.DepartmentScope:
			params.DepartmentID = &s.ID
		case rbac.GateScope:
			params.GateID = &s.ID
		}
		Must(t, owner.InsertRoleScope(ctx, params))
	}
}

// NewRole adds a custom role directly in the database.
func (tn *Tenant) NewRole(t testing.TB, name string, permissions ...rbac.Permission) uuid.UUID {
	t.Helper()
	ctx := context.Background()
	owner := db.New(tn.env.Owner)
	id, err := owner.InsertRole(ctx, db.InsertRoleParams{TenantID: tn.TenantID, Key: name, Name: name})
	Must(t, err)
	texts := make([]string, len(permissions))
	for i, p := range permissions {
		texts[i] = string(p)
	}
	Must(t, owner.InsertRolePermissions(ctx, db.InsertRolePermissionsParams{TenantID: tn.TenantID, RoleID: id, Permissions: texts}))
	return id
}

// Session mirrors the session in the contract.
type Session struct {
	AccessToken  string    `json:"access_token"`
	RefreshToken string    `json:"refresh_token"`
	ExpiresAt    time.Time `json:"expires_at"`
	Next         string    `json:"next"`
}

// Login signs in from a mobile client, which receives every token in the body.
func (u *User) Login(t testing.TB) Session {
	t.Helper()
	var s Session
	u.tenant.env.Do(t, http.MethodPost, "/auth/login", map[string]string{
		"tenant": u.tenant.Slug, "identifier": u.Email, "password": Password, "client_type": "employee_mobile",
	}).Want(http.StatusOK, "").Decode(&s)
	return s
}

// SignIn signs in, sets up two-step verification if the role demands it, and returns an
// access token.
func (u *User) SignIn(t testing.TB) Option {
	t.Helper()
	e, s := u.tenant.env, u.Login(t)
	if s.Next == "mfa_enroll" {
		EnrollAndVerify(t, e, s.AccessToken).Want(http.StatusOK, "").Decode(&s)
	}
	if s.Next != "none" {
		t.Fatalf("sign-in stopped at %s", s.Next)
	}
	return Bearer(s.AccessToken)
}

// EnrollAndVerify sets up an authenticator and enters a code from it.
func EnrollAndVerify(t testing.TB, e *Env, accessToken string) *Response {
	t.Helper()
	secret := Enroll(t, e, accessToken)
	return e.Do(t, http.MethodPost, "/auth/mfa/verify", map[string]string{"code": secrets.TOTPCode(secret, e.Clock.Now())}, Bearer(accessToken))
}

// Must fails the test on an error.
func Must(t testing.TB, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// Enroll sets up an authenticator and returns its secret.
func Enroll(t testing.TB, e *Env, accessToken string) []byte {
	t.Helper()
	var enrollment struct {
		Secret string `json:"secret"`
	}
	e.Do(t, http.MethodPost, "/auth/mfa/enroll", nil, Bearer(accessToken)).Want(http.StatusOK, "").Decode(&enrollment)
	secret, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(enrollment.Secret)
	Must(t, err)
	return secret
}

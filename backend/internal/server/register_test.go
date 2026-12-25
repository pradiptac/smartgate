package server_test

import (
	"bytes"
	"context"
	"image"
	"image/jpeg"
	"image/png"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/pradiptac/smartgate/backend/internal/rbac"
	"github.com/pradiptac/smartgate/backend/internal/testkit"
)

type contactView struct {
	Value      string     `json:"value"`
	VerifiedAt *time.Time `json:"verified_at"`
}

type visitorView struct {
	ID           uuid.UUID    `json:"id"`
	FullName     string       `json:"full_name"`
	Organization *string      `json:"organization"`
	Mobile       *contactView `json:"mobile"`
	Email        *contactView `json:"email"`
	PhotoURL     *string      `json:"photo_url"`
}

func getVisitor(t *testing.T, e *testkit.Env, as testkit.Option, id uuid.UUID) visitorView {
	t.Helper()
	var v visitorView
	e.Do(t, http.MethodGet, "/reception/visitors/"+id.String(), nil, as).Want(200, "").Decode(&v)
	return v
}

// desk returns a signed-in receptionist of the main location only.
func desk(t *testing.T, tn *testkit.Tenant, name string) testkit.Option {
	t.Helper()
	return tn.NewUser(t, name, rbac.RoleReception, rbac.Scope{Type: rbac.LocationScope, ID: tn.LocationID}).SignIn(t)
}

// verifyContact proves to the API that a visitor controls a contact.
func verifyContact(t *testing.T, e *testkit.Env, tn *testkit.Tenant, kind, value string) string {
	t.Helper()
	c := startChallenge(t, e, tn.Slug, kind, value)
	var verification struct {
		Token string `json:"verification_token"`
	}
	verifyCode(t, e, tn.Slug, c.ID, sentCode(t, e, tn.TenantID).Code).Want(200, "").Decode(&verification)
	return verification.Token
}

// auditTrail lists the actions about one thing, the oldest first, and their contents.
func auditTrail(t *testing.T, e *testkit.Env, resource uuid.UUID) (actions, contents string) {
	t.Helper()
	testkit.Must(t, e.Owner.QueryRow(context.Background(), `SELECT coalesce(string_agg(action, ', ' ORDER BY created_at, id), ''),
		coalesce(string_agg(to_jsonb(a)::text, ' '), '') FROM audit_logs a WHERE resource_id = $1`, resource).Scan(&actions, &contents))
	return actions, contents
}

func TestVisitorRegister(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	acme := e.NewTenant(t, "acme")
	front := desk(t, acme, "front")
	asha := object{"full_name": " Asha  Menon ", "organization": "Blue Tools", "mobile": "98765 43210", "email": "Asha@Blue.example", "location_id": acme.LocationID}
	id := add(t, e, front, "/reception/visitors", asha)
	v := getVisitor(t, e, front, id)
	if v.FullName != "Asha Menon" || *v.Organization != "Blue Tools" || v.Mobile.Value != "+919876543210" || v.Email.Value != "asha@blue.example" || v.Mobile.VerifiedAt != nil {
		t.Fatalf("stored %+v", v)
	}
	for name, body := range map[string]object{
		"no name":            asha.with(object{"full_name": " "}),
		"bad mobile":         asha.with(object{"mobile": "123"}),
		"bad email":          asha.with(object{"email": "asha"}),
		"no contact":         asha.with(object{"mobile": "", "email": nil}),
		"no location":        asha.with(object{"location_id": nil}),
		"location not known": asha.with(object{"location_id": uuid.New()}),
	} {
		t.Run(name, func(t *testing.T) {
			e.Do(t, http.MethodPost, "/reception/visitors", body, front).Want(422, "INVALID_REQUEST")
		})
	}

	// Contacts are stored encrypted, and a whole one finds its owner.
	var stored string
	testkit.Must(t, e.Owner.QueryRow(context.Background(), `SELECT string_agg(to_jsonb(c)::text || encode(encrypted_value, 'escape'), ' ') FROM visitor_contacts c`).Scan(&stored))
	if strings.Contains(stored, "9876543210") || strings.Contains(stored, "blue.example") {
		t.Fatalf("readable contact in %s", stored)
	}
	add(t, e, front, "/reception/visitors", object{"full_name": "Zubin", "mobile": "98765 43211", "location_id": acme.LocationID})
	for search, want := range map[string]string{
		"": "Asha Menon, Zubin", "menon": "Asha Menon", "blue": "Asha Menon", "98765%2043210": "Asha Menon", "asha@blue.example": "Asha Menon", "9876543": "", "%25": "",
	} {
		expect(t, "search "+search, names(t, e, front, "/reception/visitors?search="+search), want)
	}
	list := e.Do(t, http.MethodGet, "/reception/visitors", nil, front)
	if text := string(list.Body); strings.Contains(text, "9876543210") || strings.Contains(text, "asha@") || !strings.Contains(text, "3210") || !strings.Contains(text, "@blue.example") {
		t.Errorf("list does not mask contacts: %s", text)
	}

	// Verification belongs to one contact and ends when the contact changes.
	verify := func(kind, token string) *testkit.Response {
		return e.Do(t, http.MethodPost, "/reception/visitors/"+id.String()+"/contacts/"+kind+"/verify", object{"verification_token": token}, front)
	}
	token := verifyContact(t, e, acme, "mobile", "98765 43210")
	verify("email", token).Want(422, "CONTACT_NOT_VERIFIED")
	verify("mobile", token).Want(204, "")
	verify("mobile", token).Want(422, "CONTACT_NOT_VERIFIED")
	put := func(body object) *testkit.Response {
		delete(body, "location_id")
		return e.Do(t, http.MethodPut, "/reception/visitors/"+id.String(), body, front)
	}
	put(asha.with(object{"email": "asha@new.example"})).Want(204, "")
	if v = getVisitor(t, e, front, id); v.Mobile.VerifiedAt == nil || v.Email.Value != "asha@new.example" {
		t.Fatalf("after changing the email: %+v", v)
	}
	put(asha.with(object{"mobile": nil})).Want(204, "")
	put(asha).Want(204, "")
	if v = getVisitor(t, e, front, id); v.Mobile.VerifiedAt != nil {
		t.Fatal("a contact that was removed is still verified")
	}
	put(asha).Want(204, "") // No change, so no audit entry.
	put(asha.with(object{"mobile": nil, "email": nil})).Want(422, "INVALID_REQUEST")

	actions, contents := auditTrail(t, e, id)
	expect(t, "audit", actions, "visitor.created, visitor.contact_verified, visitor.updated, visitor.updated, visitor.updated")
	for _, private := range []string{"Asha", "Menon", "Blue", "9876543210", "asha@"} {
		if strings.Contains(contents, private) {
			t.Errorf("the audit log contains %q", private)
		}
	}
}

func TestVisitorPolicy(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	acme, globex := e.NewTenant(t, "acme"), e.NewTenant(t, "globex")
	boss, front := acme.NewUser(t, "boss", rbac.RoleTenantAdmin).SignIn(t), desk(t, acme, "front")
	nobody := object{"full_name": "Walk In", "location_id": acme.LocationID}
	e.Do(t, http.MethodPost, "/reception/visitors", nobody, front).Want(422, "INVALID_REQUEST")

	rules := object{"contact_required": false, "document_retention_days": 30, "visitor_retention_days": 100}
	e.Do(t, http.MethodPut, "/admin/visitor-policy", rules, front).Want(403, "FORBIDDEN")
	e.Do(t, http.MethodPut, "/admin/visitor-policy", rules.with(object{"document_retention_days": 0}), boss).Want(422, "INVALID_REQUEST")
	e.Do(t, http.MethodPut, "/admin/visitor-policy", rules, boss).Want(204, "")
	var got object
	e.Do(t, http.MethodGet, "/reception/visitor-policy", nil, front).Want(200, "").Decode(&got)
	if got["contact_required"] != false || got["document_retention_days"] != 30.0 {
		t.Fatalf("policy %v", got)
	}
	id := add(t, e, front, "/reception/visitors", nobody)
	var days int
	testkit.Must(t, e.Owner.QueryRow(context.Background(), `SELECT round(extract(epoch FROM retention_until - created_at) / 86400) FROM visitors WHERE id = $1`, id).Scan(&days))
	if days != 100 {
		t.Errorf("a visitor is kept for %d days", days)
	}
	expect(t, "audit", first(auditTrail(t, e, acme.TenantID)), "settings.visitor_policy_updated")
	e.Do(t, http.MethodPost, "/reception/visitors", object{"full_name": "Walk In", "location_id": globex.LocationID}, desk(t, globex, "front")).Want(422, "INVALID_REQUEST")
}

func first(a, _ string) string { return a }

func TestDuplicatesAreOnlySuggested(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	acme, globex := e.NewTenant(t, "acme"), e.NewTenant(t, "globex")
	front := desk(t, acme, "front")
	asha := object{"full_name": "Asha Menon", "mobile": "98765 43210", "email": "asha@example.com", "location_id": acme.LocationID}
	first := add(t, e, front, "/reception/visitors", asha)
	add(t, e, front, "/reception/visitors", object{"full_name": "ASHA MENON", "mobile": "98765 00000", "location_id": acme.LocationID})
	add(t, e, desk(t, globex, "front"), "/reception/visitors", asha.with(object{"location_id": globex.LocationID}))

	matches := func(body object) string {
		var found struct {
			Items []struct {
				Visitor visitorView `json:"visitor"`
				Same    []string    `json:"same"`
			} `json:"items"`
		}
		r := e.Do(t, http.MethodPost, "/reception/visitors/matches", body, front).Want(200, "")
		if strings.Contains(string(r.Body), "9876543210") {
			t.Errorf("a suggestion shows the whole number: %s", r.Body)
		}
		r.Decode(&found)
		all := []string{}
		for _, item := range found.Items {
			all = append(all, item.Visitor.FullName+" by "+strings.Join(item.Same, "+"))
		}
		return strings.Join(all, ", ")
	}
	expect(t, "everything", matches(object{"full_name": "asha menon", "mobile": "+919876543210", "email": "ASHA@example.com"}), "Asha Menon by mobile+email+full_name, ASHA MENON by full_name")
	expect(t, "same phone", matches(object{"full_name": "Ravi", "mobile": "9876543210"}), "Asha Menon by mobile")
	expect(t, "a stranger", matches(object{"full_name": "Ravi", "mobile": "9999999999"}), "")

	// The same person can be registered again: reception decides, and nothing is merged.
	if second := add(t, e, front, "/reception/visitors", asha); second == first {
		t.Fatal("merged")
	}
	expect(t, "register", strings.ToLower(names(t, e, front, "/reception/visitors")), "asha menon, asha menon, asha menon")
}

func photo(t *testing.T, side int) testkit.JPEG {
	t.Helper()
	var file bytes.Buffer
	testkit.Must(t, jpeg.Encode(&file, image.NewGray(image.Rect(0, 0, side, side)), nil))
	return file.Bytes()
}

func fetch(t *testing.T, link string) (int, []byte) {
	t.Helper()
	r, err := http.NewRequestWithContext(t.Context(), http.MethodGet, link, nil)
	testkit.Must(t, err)
	response, err := http.DefaultClient.Do(r)
	testkit.Must(t, err)
	defer response.Body.Close() //nolint:errcheck // Test code.
	body, err := io.ReadAll(response.Body)
	testkit.Must(t, err)
	return response.StatusCode, body
}

func TestVisitorPhoto(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	acme := e.NewTenant(t, "acme")
	front := desk(t, acme, "front")
	id := add(t, e, front, "/reception/visitors", object{"full_name": "Asha", "email": "a@example.com", "location_id": acme.LocationID})
	put := func(body any, as testkit.Option) *testkit.Response {
		return e.Do(t, http.MethodPut, "/reception/visitors/"+id.String()+"/photo", body, as)
	}
	var drawing bytes.Buffer
	testkit.Must(t, png.Encode(&drawing, image.NewGray(image.Rect(0, 0, 8, 8))))
	put(object{}, front).Want(415, "UNSUPPORTED_MEDIA_TYPE")
	put(testkit.JPEG(drawing.Bytes()), front).Want(422, "INVALID_PHOTO")
	put(photo(t, 8)[:100], front).Want(422, "INVALID_PHOTO")
	put(photo(t, 2049), front).Want(422, "INVALID_PHOTO")
	put(testkit.JPEG(make([]byte, 2<<20+1)), front).Want(413, "REQUEST_TOO_LARGE")

	// Anything hidden in the file is lost, because only the picture is kept.
	secret := []byte("GPS 12.9716 N 77.5946 E")
	put(append(photo(t, 64), secret...), front).Want(204, "")
	before := *getVisitor(t, e, front, id).PhotoURL
	status, stored := fetch(t, before)
	if config, err := jpeg.DecodeConfig(bytes.NewReader(stored)); status != 200 || err != nil || config.Width != 64 || bytes.Contains(stored, secret) {
		t.Fatalf("stored photo: %d %v %v", status, config.Width, err)
	}
	if status, _ := fetch(t, strings.Split(before, "?")[0]); status != 403 {
		t.Errorf("a photo without a signed link: %d", status)
	}

	put(photo(t, 32), front).Want(204, "")
	if after := *getVisitor(t, e, front, id).PhotoURL; strings.Split(after, "?")[0] == strings.Split(before, "?")[0] {
		t.Error("the new photo has the address of the old one")
	}
	runFiles(t, e, nil)
	if status, _ := fetch(t, before); status != 404 {
		t.Errorf("the old photo still exists: %d", status)
	}
	expect(t, "audit", first(auditTrail(t, e, id)), "visitor.created, visitor.photo_changed, visitor.photo_changed")

	// Those who may only look may not change it.
	put(photo(t, 8), acme.NewUser(t, "hr", rbac.RoleHRAdmin).SignIn(t)).Want(403, "FORBIDDEN")
}

func TestVisitorsStayWithinReach(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	acme, globex := e.NewTenant(t, "acme"), e.NewTenant(t, "globex")
	boss := acme.NewUser(t, "boss", rbac.RoleTenantAdmin).SignIn(t)
	plant := add(t, e, boss, "/admin/locations", object{"company_id": acme.CompanyID, "name": "Plant", "timezone": "Asia/Kolkata"})
	front := desk(t, acme, "front")
	back := acme.NewUser(t, "back", rbac.RoleReception, rbac.Scope{Type: rbac.LocationScope, ID: plant}).SignIn(t)
	company := acme.NewUser(t, "company", rbac.RoleReception, rbac.Scope{Type: rbac.CompanyScope, ID: acme.CompanyID}).SignIn(t)
	hr := acme.NewUser(t, "hr", rbac.RoleHRAdmin).SignIn(t)
	stranger := globex.NewUser(t, "stranger", rbac.RoleReception).SignIn(t)

	asha := object{"full_name": "Asha", "mobile": "98765 43210", "location_id": acme.LocationID}
	id := add(t, e, front, "/reception/visitors", asha)
	everywhere := add(t, e, boss, "/reception/visitors", object{"full_name": "Boss guest", "mobile": "98765 43212"})
	e.Do(t, http.MethodPost, "/reception/visitors", asha, back).Want(422, "INVALID_REQUEST")
	expect(t, "front", names(t, e, front, "/reception/visitors"), "Asha")
	expect(t, "company", names(t, e, company, "/reception/visitors"), "Asha")
	expect(t, "back", names(t, e, back, "/reception/visitors"), "")
	expect(t, "boss", names(t, e, boss, "/reception/visitors"), "Asha, Boss guest")
	expect(t, "stranger", names(t, e, stranger, "/reception/visitors"), "")

	path := "/reception/visitors/" + id.String()
	for who, as := range map[string]testkit.Option{"other location": back, "other tenant": stranger} {
		t.Run(who, func(t *testing.T) {
			e.Do(t, http.MethodGet, path, nil, as).Want(404, "NOT_FOUND")
			e.Do(t, http.MethodPut, path, object{"full_name": "Changed", "mobile": "98765 43210"}, as).Want(404, "NOT_FOUND")
			e.Do(t, http.MethodPut, path+"/photo", photo(t, 8), as).Want(404, "NOT_FOUND")
			e.Do(t, http.MethodPost, path+"/contacts/mobile/verify", object{"verification_token": "x"}, as).Want(404, "NOT_FOUND")
			e.Do(t, http.MethodGet, path+"/documents", nil, as).Want(404, "NOT_FOUND")
			e.Do(t, http.MethodPost, path+"/documents", passport(5), as).Want(404, "NOT_FOUND")
			var found struct{ Items []any }
			e.Do(t, http.MethodPost, "/reception/visitors/matches", object{"full_name": "Asha", "mobile": "98765 43210"}, as).Want(200, "").Decode(&found)
			if len(found.Items) != 0 {
				t.Errorf("suggests %v", found.Items)
			}
		})
	}
	e.Do(t, http.MethodGet, "/reception/visitors/"+everywhere.String(), nil, front).Want(404, "NOT_FOUND")

	// HR sees who visits, but neither how to reach them nor their documents.
	if v := getVisitor(t, e, hr, id); v.Mobile.Value != "••••••3210" {
		t.Errorf("HR sees %q", v.Mobile.Value)
	}
	e.Do(t, http.MethodGet, path+"/documents", nil, hr).Want(403, "FORBIDDEN")
}

func TestPagesOfVisitors(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	acme := e.NewTenant(t, "acme")
	boss := acme.NewUser(t, "boss", rbac.RoleTenantAdmin).SignIn(t)
	_, err := e.Owner.Exec(context.Background(), `INSERT INTO visitors (tenant_id, full_name) SELECT $1, 'Person ' || lpad((n / 2)::text, 3, '0') FROM generate_series(1, 120) n`, acme.TenantID)
	testkit.Must(t, err)
	seen, cursor := []uuid.UUID{}, ""
	for range 3 {
		var page struct {
			Items      []visitorView
			NextCursor *string `json:"next_cursor"`
		}
		e.Do(t, http.MethodGet, "/reception/visitors?cursor="+cursor, nil, boss).Want(200, "").Decode(&page)
		for _, v := range page.Items {
			seen = append(seen, v.ID)
		}
		if page.NextCursor == nil {
			break
		}
		cursor = *page.NextCursor
	}
	slices.SortFunc(seen, func(a, b uuid.UUID) int { return bytes.Compare(a[:], b[:]) })
	if len(slices.Compact(seen)) != 120 {
		t.Errorf("saw %d different people", len(slices.Compact(seen)))
	}
}

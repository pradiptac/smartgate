package server_test

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"

	"github.com/pradiptac/smartgate/backend/internal/auth"
	"github.com/pradiptac/smartgate/backend/internal/rbac"
	"github.com/pradiptac/smartgate/backend/internal/testkit"
)

type employeeView struct {
	ID          uuid.UUID   `json:"id"`
	FullName    string      `json:"full_name"`
	WorkEmail   *string     `json:"work_email"`
	WorkMobile  *string     `json:"work_mobile"`
	Status      string      `json:"status"`
	LocationIDs []uuid.UUID `json:"location_ids"`
	Account     *struct {
		UserID uuid.UUID `json:"user_id"`
		Status string    `json:"status"`
	} `json:"account"`
}

func getEmployee(t *testing.T, e *testkit.Env, as testkit.Option, id uuid.UUID) employeeView {
	t.Helper()
	var v employeeView
	e.Do(t, http.MethodGet, "/admin/employees/"+id.String(), nil, as).Want(200, "").Decode(&v)
	return v
}

func change(t *testing.T, e *testkit.Env, as testkit.Option, id uuid.UUID, body any) *testkit.Response {
	t.Helper()
	return e.Do(t, http.MethodPut, "/admin/employees/"+id.String(), body, as)
}

func setStatus(t *testing.T, e *testkit.Env, as testkit.Option, id uuid.UUID, status string) *testkit.Response {
	t.Helper()
	return e.Do(t, http.MethodPut, "/admin/employees/"+id.String()+"/status", object{"status": status}, as)
}

func invite(t *testing.T, e *testkit.Env, as testkit.Option, id uuid.UUID) *testkit.Response {
	t.Helper()
	return e.Do(t, http.MethodPost, "/admin/employees/"+id.String()+"/invite", nil, as)
}

func setPassword(t *testing.T, e *testkit.Env, token string) *testkit.Response {
	t.Helper()
	return e.Do(t, http.MethodPost, "/auth/password/set", object{"token": token, "password": testkit.Password})
}

func login(t *testing.T, e *testkit.Env, identifier string) *testkit.Response {
	t.Helper()
	return e.Do(t, http.MethodPost, "/auth/login", loginBody("acme", identifier, testkit.Password))
}

func TestEmployeeFromInvitationToDeparture(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	acme := e.NewTenant(t, "acme")
	hr := acme.NewUser(t, "hr", rbac.RoleHRAdmin).SignIn(t)
	nila := object{
		"company_id": acme.CompanyID, "full_name": " Nila  Bose ", "work_email": "Nila@Acme.example", "work_mobile": "98765 43210",
		"location_ids": []uuid.UUID{acme.LocationID, acme.LocationID}, "accepts_visitors": true, "invite": true,
	}
	id := add(t, e, hr, "/admin/employees", nila)
	v := getEmployee(t, e, hr, id)
	expect(t, "name", v.FullName, "Nila Bose")
	if *v.WorkEmail != "nila@acme.example" || *v.WorkMobile != "+919876543210" || len(v.LocationIDs) != 1 || v.Account.Status != "invited" {
		t.Fatalf("stored %+v", v)
	}

	// The newest invitation works, once, for the address it went to.
	first := link(t, e, auth.Invitation)
	expect(t, "sent to", first.To, "nila@acme.example")
	invite(t, e, hr, id).Want(204, "")
	second := link(t, e, auth.Invitation)
	setPassword(t, e, first.Token).Want(422, "INVALID_LINK")
	setPassword(t, e, second.Token).Want(204, "")
	invite(t, e, hr, id).Want(409, "ALREADY_JOINED")
	login(t, e, "+919876543210").Want(401, "INVALID_CREDENTIALS")
	var session testkit.Session
	login(t, e, "nila@acme.example").Want(200, "").Decode(&session)
	nilaToken := testkit.Bearer(session.AccessToken)
	var own employeeView
	e.Do(t, http.MethodGet, "/employee/me", nil, nilaToken).Want(200, "").Decode(&own)
	expect(t, "own profile", own.ID.String(), id.String())
	e.Do(t, http.MethodGet, "/admin/employees", nil, nilaToken).Want(403, "FORBIDDEN")

	// Leaving ends everything at once, and coming back restores the account.
	setStatus(t, e, hr, id, "inactive").Want(204, "")
	e.Do(t, http.MethodGet, "/employee/me", nil, nilaToken).Want(401, "UNAUTHENTICATED")
	refresh(t, e, session.RefreshToken).Want(401, "UNAUTHENTICATED")
	login(t, e, "nila@acme.example").Want(401, "INVALID_CREDENTIALS")
	invite(t, e, hr, id).Want(409, "INVALID_STATE")
	setStatus(t, e, hr, id, "active").Want(204, "")
	login(t, e, "nila@acme.example").Want(200, "")
	setStatus(t, e, hr, id, "gone").Want(422, "INVALID_REQUEST")
}

func TestInvitationCannotBeUsedAfterDeactivation(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	acme := e.NewTenant(t, "acme")
	hr := acme.NewUser(t, "hr", rbac.RoleHRAdmin).SignIn(t)
	id := add(t, e, hr, "/admin/employees", object{
		"company_id": acme.CompanyID, "full_name": "Nila Bose", "work_mobile": "9876543210", "accepts_visitors": true, "invite": true,
	})
	sent := link(t, e, auth.Invitation)
	expect(t, "sent to", sent.To, "+919876543210")
	setStatus(t, e, hr, id, "suspended").Want(204, "")
	setPassword(t, e, sent.Token).Want(422, "INVALID_LINK")

	for range 5 {
		setStatus(t, e, hr, id, "active").Want(204, "")
		invite(t, e, hr, id).Want(204, "")
	}
	invite(t, e, hr, id).Want(429, "RATE_LIMITED")
}

func TestNewSignInAddress(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	acme := e.NewTenant(t, "acme")
	hr := acme.NewUser(t, "hr", rbac.RoleHRAdmin)
	as := hr.SignIn(t)
	asha := acme.NewUser(t, "asha", rbac.RoleEmployee)
	body := object{"company_id": acme.CompanyID, "full_name": "Asha Menon", "work_email": asha.Email, "accepts_visitors": true}

	// Other details leave the account alone.
	session := testkit.Bearer(asha.Login(t).AccessToken)
	change(t, e, as, asha.EmployeeID, body.with(object{"work_mobile": "9876543210"})).Want(204, "")
	me(t, e, session).Want(200, "")

	change(t, e, as, asha.EmployeeID, body.with(object{"work_email": nil})).Want(422, "INVALID_REQUEST")
	change(t, e, as, asha.EmployeeID, body.with(object{"work_email": hr.Email})).Want(422, "INVALID_REQUEST")
	change(t, e, as, asha.EmployeeID, body.with(object{"work_email": "admin@acme.example"})).Want(422, "INVALID_REQUEST")
	change(t, e, as, asha.EmployeeID, body.with(object{"work_email": "asha.menon@acme.example"})).Want(204, "")
	me(t, e, session).Want(401, "UNAUTHENTICATED")
	login(t, e, asha.Email).Want(401, "INVALID_CREDENTIALS")
	login(t, e, "asha.menon@acme.example").Want(200, "")

	// Someone who has not joined yet gets a new invitation at the new address.
	id := add(t, e, as, "/admin/employees", body.with(object{"work_email": "typo@acme.example", "invite": true}))
	old := link(t, e, auth.Invitation)
	change(t, e, as, id, body.with(object{"work_email": "right@acme.example"})).Want(204, "")
	expect(t, "sent to", link(t, e, auth.Invitation).To, "right@acme.example")
	setPassword(t, e, old.Token).Want(422, "INVALID_LINK")
}

func TestHRCannotTakeOverAnAdministrator(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	acme := e.NewTenant(t, "acme")
	hr, boss := acme.NewUser(t, "hr", rbac.RoleHRAdmin), acme.NewUser(t, "boss", rbac.RoleTenantAdmin)
	as := hr.SignIn(t)
	body := object{"company_id": acme.CompanyID, "full_name": "Boss", "accepts_visitors": true}
	change(t, e, as, boss.EmployeeID, body.with(object{"work_email": "mine@acme.example"})).Want(403, "EXCEEDS_OWN_PERMISSIONS")
	setStatus(t, e, as, boss.EmployeeID, "inactive").Want(403, "EXCEEDS_OWN_PERMISSIONS")
	change(t, e, as, boss.EmployeeID, body.with(object{"work_email": boss.Email, "designation": "Director"})).Want(204, "")

	own := body.with(object{"full_name": "HR", "work_email": "new@acme.example"})
	setStatus(t, e, as, hr.EmployeeID, "inactive").Want(409, "OWN_ACCOUNT")
	change(t, e, as, hr.EmployeeID, own).Want(409, "OWN_ACCOUNT")
}

func TestEmployeeDetailsAreValidated(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	acme, other := e.NewTenant(t, "acme"), e.NewTenant(t, "other")
	as := acme.NewUser(t, "boss", rbac.RoleTenantAdmin).SignIn(t)
	labs := add(t, e, as, "/admin/companies", object{"name": "Labs"})
	department := add(t, e, as, "/admin/departments", object{"company_id": labs, "name": "Research"})
	nila := object{"company_id": acme.CompanyID, "full_name": "Nila Bose", "employee_code": "E1", "work_email": "nila@acme.example", "accepts_visitors": true}
	id := add(t, e, as, "/admin/employees", nila)
	free := nila.with(object{"employee_code": nil, "work_email": nil})
	for name, body := range map[string]object{
		"no name":                         free.with(object{"full_name": " "}),
		"no choice about visitors":        free.with(object{"accepts_visitors": nil}),
		"invalid email":                   free.with(object{"work_email": "nila"}),
		"invalid mobile":                  free.with(object{"work_mobile": "12345"}),
		"email in use":                    free.with(object{"work_email": "NILA@acme.example"}),
		"code in use":                     free.with(object{"employee_code": "e1"}),
		"department of another company":   free.with(object{"department_id": department}),
		"company of another tenant":       free.with(object{"company_id": other.CompanyID}),
		"location of another tenant":      free.with(object{"location_ids": []uuid.UUID{other.LocationID}}),
		"invitation without any contact":  free.with(object{"invite": true}),
		"invitation to a taken sign-in":   free.with(object{"work_email": "admin@acme.example", "invite": true}),
		"invitation by mail to one's own": free.with(object{"work_email": "nila@acme.example", "invite": true}),
	} {
		t.Run(name, func(t *testing.T) {
			e.Do(t, http.MethodPost, "/admin/employees", body, as).Want(422, "INVALID_REQUEST")
		})
	}
	e.Do(t, http.MethodPost, "/admin/employees", free.with(object{"status": "active"}), as).Want(400, "MALFORMED_REQUEST")
	expect(t, "saved", names(t, e, as, "/admin/employees?search=nila"), "Nila Bose")

	// A department with people stays open. Once they left, it can close, and they need a
	// new place to come back.
	change(t, e, as, id, nila.with(object{"company_id": labs, "department_id": department})).Want(204, "")
	closed := object{"company_id": labs, "name": "Research", "status": "inactive"}
	e.Do(t, http.MethodPut, "/admin/departments/"+department.String(), closed, as).Want(409, "IN_USE")
	setStatus(t, e, as, id, "inactive").Want(204, "")
	e.Do(t, http.MethodPut, "/admin/departments/"+department.String(), closed, as).Want(204, "")
	change(t, e, as, id, nila.with(object{"company_id": labs, "department_id": department, "designation": "Former chemist"})).Want(204, "")
	setStatus(t, e, as, id, "active").Want(422, "INVALID_REQUEST")
	change(t, e, as, id, nila).Want(204, "")
	setStatus(t, e, as, id, "active").Want(204, "")
}

func TestEmployeeAccessFollowsScope(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	acme, other := e.NewTenant(t, "acme"), e.NewTenant(t, "other")
	admin := acme.NewUser(t, "boss", rbac.RoleTenantAdmin).SignIn(t)
	yard := add(t, e, admin, "/admin/locations", object{"company_id": acme.CompanyID, "name": "Yard", "timezone": "UTC"})
	person := func(name string, locations ...uuid.UUID) object {
		return object{"company_id": acme.CompanyID, "full_name": name, "location_ids": locations, "accepts_visitors": true}
	}
	here := add(t, e, admin, "/admin/employees", person("Here", yard))
	both := add(t, e, admin, "/admin/employees", person("Both", yard, acme.LocationID))
	away := add(t, e, admin, "/admin/employees", person("Away", acme.LocationID))

	as := acme.NewUser(t, "yard-hr", rbac.RoleHRAdmin, rbac.Scope{Type: rbac.LocationScope, ID: yard}).SignIn(t)
	expect(t, "visible", names(t, e, as, "/admin/employees"), "Both, Here")
	e.Do(t, http.MethodGet, "/admin/employees/"+away.String(), nil, as).Want(404, "NOT_FOUND")
	add(t, e, as, "/admin/employees", person("New", yard))
	e.Do(t, http.MethodPost, "/admin/employees", person("New", acme.LocationID), as).Want(403, "FORBIDDEN")
	e.Do(t, http.MethodPost, "/admin/employees", person("New"), as).Want(403, "FORBIDDEN")
	change(t, e, as, here, person("Here", yard)).Want(204, "")
	change(t, e, as, here, person("Here", yard, acme.LocationID)).Want(403, "FORBIDDEN")
	change(t, e, as, both, person("Both", yard)).Want(403, "FORBIDDEN")
	setStatus(t, e, as, away, "inactive").Want(403, "FORBIDDEN")

	stranger := other.NewUser(t, "boss", rbac.RoleTenantAdmin).SignIn(t)
	expect(t, "other tenant", names(t, e, stranger, "/admin/employees"), "boss")
	change(t, e, stranger, here, person("Stolen").with(object{"company_id": other.CompanyID})).Want(404, "NOT_FOUND")
	setStatus(t, e, stranger, here, "inactive").Want(404, "NOT_FOUND")
	invite(t, e, stranger, here).Want(404, "NOT_FOUND")
}

func TestEmployeeSearch(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	acme := e.NewTenant(t, "acme")
	as := acme.NewUser(t, "hr", rbac.RoleHRAdmin).SignIn(t)
	for i := range 55 {
		add(t, e, as, "/admin/employees", object{"company_id": acme.CompanyID, "full_name": fmt.Sprintf("Person %02d", i), "employee_code": fmt.Sprintf("P%d", i), "accepts_visitors": true})
	}
	last := add(t, e, as, "/admin/employees", object{
		"company_id": acme.CompanyID, "full_name": "Zara 100%", "work_mobile": "9876543210", "location_ids": []uuid.UUID{acme.LocationID}, "accepts_visitors": true,
	})
	setStatus(t, e, as, last, "inactive").Want(204, "")
	for query, want := range map[string]string{
		"search=zar":       "Zara 100%",
		"search=%25":       "Zara 100%",
		"search=987654":    "Zara 100%",
		"search=p7":        "Person 07",
		"search=nobody":    "",
		"status=inactive":  "Zara 100%",
		"status=suspended": "",
		"location_id=" + acme.LocationID.String():               "Zara 100%",
		"search=person&location_id=" + acme.LocationID.String(): "",
	} {
		expect(t, query, names(t, e, as, "/admin/employees?"+query), want)
	}
	e.Do(t, http.MethodGet, "/admin/employees?company_id=1", nil, as).Want(422, "INVALID_REQUEST")

	var page struct {
		Items      []employeeView
		NextCursor *string `json:"next_cursor"`
	}
	seen := map[uuid.UUID]bool{}
	for path := "/admin/employees"; path != ""; {
		page.NextCursor = nil
		e.Do(t, http.MethodGet, path, nil, as).Want(200, "").Decode(&page)
		for _, item := range page.Items {
			seen[item.ID] = true
		}
		path = ""
		if page.NextCursor != nil {
			path = "/admin/employees?cursor=" + *page.NextCursor
		}
	}
	if len(seen) != 57 {
		t.Errorf("paging found %d people, want 57", len(seen))
	}
}

type report struct {
	Rows     int
	Saved    bool
	Problems []struct {
		Row             int
		Column, Message string
	}
}

func importCSV(t *testing.T, e *testkit.Env, as testkit.Option, query, file string) report {
	t.Helper()
	var r report
	e.Do(t, http.MethodPost, "/admin/employees/import"+query, testkit.CSV(file), as).Want(200, "").Decode(&r)
	return r
}

func TestImport(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	acme := e.NewTenant(t, "acme")
	as := acme.NewUser(t, "boss", rbac.RoleTenantAdmin).SignIn(t)
	add(t, e, as, "/admin/departments", object{"company_id": acme.CompanyID, "name": "Research", "code": "RND"})
	add(t, e, as, "/admin/locations", object{"company_id": acme.CompanyID, "name": "Yard", "code": "Y1", "timezone": "UTC"})

	header := "Employee Code,Full Name,Work email,work_mobile,department,locations,accepts_visitors\r\n"
	good := "\ufeff" + header + "E1,\"Bose, Nila\",nila@acme.example,98765 43210,rnd,Y1; Main office,no\r\n\r\n,,,,,,\r\nE2,Om Rao,,+91 98765 43211,,,\r\n"
	if r := importCSV(t, e, as, "?check=true&invite=true", good); r.Rows != 2 || r.Saved || len(r.Problems) != 0 {
		t.Fatalf("check: %+v", r)
	}
	expect(t, "after a check", names(t, e, as, "/admin/employees"), "boss")
	if r := importCSV(t, e, as, "?invite=true", good); !r.Saved {
		t.Fatalf("import: %+v", r)
	}
	expect(t, "after the import", names(t, e, as, "/admin/employees"), "Bose, Nila, boss, Om Rao")
	var sent int
	testkit.Must(t, e.Owner.QueryRow(context.Background(), "SELECT count(*) FROM outbox_events WHERE payload ->> 'tenant_slug' = 'acme'").Scan(&sent))
	if sent != 3 {
		t.Errorf("%d invitations with the administrator's, want 3", sent)
	}

	// Every mistake is reported at once, and nobody is added.
	bad := header + strings.Join([]string{
		"E1,Again,,,,,",
		"E3,,,,,,",
		"E4,Three,nope,123,Sales,Moon,maybe",
		"E5,Four,same@acme.example,,,,",
		"e5,Five,SAME@acme.example,,,,",
		"E6,Fine,,,,,",
	}, "\n")
	r := importCSV(t, e, as, "", bad)
	found := []string{}
	for _, p := range r.Problems {
		found = append(found, fmt.Sprintf("%d %s", p.Row, p.Column))
	}
	expect(t, "problems", strings.Join(found, ", "),
		"2 employee_code, 3 full_name, 4 work_email, 4 work_mobile, 4 department, 4 locations, 4 accepts_visitors, 6 employee_code, 6 work_email")
	if r.Saved {
		t.Error("a file with problems was saved")
	}
	expect(t, "nobody added", names(t, e, as, "/admin/employees?search=fine"), "")

	for name, file := range map[string]string{
		"empty":           "",
		"no people":       header,
		"unknown column":  "full_name,salary\nNila,1",
		"repeated column": "full_name,full_name\nNila,Nila",
		"no names":        "employee_code\nE9",
		"uneven rows":     "full_name,designation\nNila",
		"wrong encoding":  "full_name\nJos\xe9",
		"too many":        "full_name\n" + strings.Repeat("Nila\n", 1001),
	} {
		t.Run(name, func(t *testing.T) {
			e.Do(t, http.MethodPost, "/admin/employees/import", testkit.CSV(file), as).Want(422, "INVALID_REQUEST")
		})
	}
	e.Do(t, http.MethodPost, "/admin/employees/import", testkit.CSV(strings.Repeat("x", 1<<20+1)), as).Want(413, "REQUEST_TOO_LARGE")
	e.Do(t, http.MethodPost, "/admin/employees/import", object{}, as).Want(415, "UNSUPPORTED_MEDIA_TYPE")

	// Someone who is limited to a location may add people there only.
	yardID := func() uuid.UUID {
		var id uuid.UUID
		testkit.Must(t, e.Owner.QueryRow(context.Background(), "SELECT id FROM locations WHERE name = 'Yard'").Scan(&id))
		return id
	}()
	yard := acme.NewUser(t, "yard-hr", rbac.RoleHRAdmin, rbac.Scope{Type: rbac.LocationScope, ID: yardID}).SignIn(t)
	if r := importCSV(t, e, yard, "", "full_name,locations\nIn,Yard\nOut,Main office"); r.Saved || len(r.Problems) != 1 || r.Problems[0].Row != 3 {
		t.Errorf("limited import: %+v", r)
	}
}

func TestMeetingPersonDirectory(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	acme := e.NewTenant(t, "acme")
	as := acme.NewUser(t, "hr", rbac.RoleHRAdmin).SignIn(t)
	person := func(name string, changes object) uuid.UUID {
		return add(t, e, as, "/admin/employees", object{
			"company_id": acme.CompanyID, "full_name": name, "work_mobile": "9876543210", "accepts_visitors": true, "location_ids": []uuid.UUID{acme.LocationID},
		}.with(changes))
	}
	person("Asha Menon", object{"work_email": "asha@acme.example", "employee_code": "E77"})
	person("Asha Private", object{"accepts_visitors": false})
	person("Asha Elsewhere", object{"location_ids": []uuid.UUID{}})
	setStatus(t, e, as, person("Asha Gone", nil), "inactive").Want(204, "")
	setStatus(t, e, as, person("Asha Away", nil), "suspended").Want(204, "")

	anyone := func(*http.Request) {}
	for query, want := range map[string]string{
		"search=asha":  "Asha Elsewhere, Asha Menon",
		"search=MENON": "Asha Menon",
		"search=asha%20%20men&location_id=" + acme.LocationID.String(): "Asha Menon",
		"search=sha":         "",
		"search=%25%25%25":   "",
		"search=asha%40acme": "",
		"search=9876543210":  "",
		"search=e77":         "",
	} {
		expect(t, query, names(t, e, anyone, "/public/acme/employees?"+query), want)
	}
	answer := string(e.Do(t, http.MethodGet, "/public/acme/employees?search=menon", nil).Want(200, "").Body)
	for _, private := range []string{"acme.example", "98765", "E77"} {
		if strings.Contains(answer, private) {
			t.Errorf("the public directory shows %s", private)
		}
	}
	for _, query := range []string{"", "?search=as", "?search=%20a%20%20"} {
		e.Do(t, http.MethodGet, "/public/acme/employees"+query, nil).Want(422, "INVALID_REQUEST")
	}
	e.Do(t, http.MethodGet, "/public/nobody/employees?search=asha", nil).Want(404, "TENANT_NOT_FOUND")
	for i := range 11 {
		person(fmt.Sprintf("Ravi %d", i), nil)
	}
	var page struct {
		Items []any
		More  bool
	}
	e.Do(t, http.MethodGet, "/public/acme/employees?search=ravi", nil).Want(200, "").Decode(&page)
	if len(page.Items) != 10 || !page.More {
		t.Errorf("%d people, more: %v", len(page.Items), page.More)
	}
	_, err := e.Owner.Exec(context.Background(), "UPDATE tenant_settings SET public_booking_enabled = false")
	testkit.Must(t, err)
	e.Do(t, http.MethodGet, "/public/acme/employees?search=asha", nil).Want(403, "BOOKING_DISABLED")
	for range 120 {
		if e.Do(t, http.MethodGet, "/public/acme/employees?search=asha", nil).Status == 429 {
			return
		}
	}
	t.Error("the directory can be searched without limit")
}

// TestPlaceCannotCloseWhileSomeoneMovesIn runs both at once, many times.
func TestPlaceCannotCloseWhileSomeoneMovesIn(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	acme := e.NewTenant(t, "acme")
	as := acme.NewUser(t, "boss", rbac.RoleTenantAdmin).SignIn(t)
	for i := range 10 {
		name := fmt.Sprintf("Department %d", i)
		id := add(t, e, as, "/admin/departments", object{"company_id": acme.CompanyID, "name": name})
		var wg sync.WaitGroup
		wg.Go(func() {
			e.Do(t, http.MethodPut, "/admin/departments/"+id.String(), object{"company_id": acme.CompanyID, "name": name, "status": "inactive"}, as)
		})
		wg.Go(func() {
			e.Do(t, http.MethodPost, "/admin/employees", object{"company_id": acme.CompanyID, "full_name": name, "department_id": id, "accepts_visitors": true}, as)
		})
		wg.Wait()
	}
	var wrong int
	testkit.Must(t, e.Owner.QueryRow(context.Background(), `SELECT count(*) FROM employees e
		JOIN departments d ON d.id = e.department_id WHERE e.status = 'active' AND d.status = 'inactive'`).Scan(&wrong))
	if wrong != 0 {
		t.Errorf("%d active employees are in closed departments", wrong)
	}
}

func TestAccountShowsWhereRolesApply(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	acme, other := e.NewTenant(t, "acme"), e.NewTenant(t, "other")
	desk := acme.NewUser(t, "desk", rbac.RoleReception, rbac.Scope{Type: rbac.LocationScope, ID: acme.LocationID})
	as := acme.NewUser(t, "boss", rbac.RoleTenantAdmin).SignIn(t)
	var account struct {
		Roles []struct {
			Key        string
			TenantWide bool `json:"tenant_wide"`
			Scopes     []rbac.Scope
		}
	}
	e.Do(t, http.MethodGet, "/admin/users/"+desk.ID.String(), nil, as).Want(200, "").Decode(&account)
	if len(account.Roles) != 1 || account.Roles[0].TenantWide || account.Roles[0].Scopes[0].ID != acme.LocationID {
		t.Errorf("got %+v", account)
	}
	e.Do(t, http.MethodGet, "/admin/users/"+other.AdminID.String(), nil, as).Want(404, "NOT_FOUND")
}

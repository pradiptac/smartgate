package server_test

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/google/uuid"

	"github.com/pradiptac/smartgate/backend/api"
	"github.com/pradiptac/smartgate/backend/internal/rbac"
	"github.com/pradiptac/smartgate/backend/internal/testkit"
)

type operation struct {
	method, path string
	*openapi3.Operation
	params openapi3.Parameters
}

// operations are all of them, straight from the contract, so that a new one cannot be forgotten.
func operations(t *testing.T) (all []operation) {
	t.Helper()
	contract, err := openapi3.NewLoader().LoadFromData(api.Contract)
	testkit.Must(t, err)
	for _, path := range contract.Paths.InMatchingOrder() {
		item := contract.Paths.Value(path)
		for method, o := range item.Operations() {
			all = append(all, operation{method, path, o, append(slices.Clone(item.Parameters), o.Parameters...)})
		}
	}
	if len(all) < 100 {
		t.Fatalf("only %d operations", len(all))
	}
	return all
}

func (o operation) public() bool { return o.Security != nil && len(*o.Security) == 0 }

// target fills in the path, and says whether it has the ID of a thing.
func (o operation) target(id string) (path string, hasID bool) {
	path = o.path
	for _, p := range o.params {
		if p.Value.In != "path" {
			continue
		}
		value := "x"
		switch {
		case p.Value.Name == "tenantSlug":
			value = "globex"
		case p.Value.Schema.Value.Format == "uuid":
			value, hasID = id, true
		case len(p.Value.Schema.Value.Enum) > 0:
			value = p.Value.Schema.Value.Enum[0].(string)
		}
		path = strings.ReplaceAll(path, "{"+p.Value.Name+"}", value)
	}
	return path, hasID
}

// body is one that the contract allows, with the ID wherever one fits.
func (o operation) body(id string, known object) any {
	if o.RequestBody == nil {
		return nil
	}
	content := o.RequestBody.Value.Content
	if json := content.Get("application/json"); json != nil {
		return example(json.Schema.Value, id, known, 0)
	}
	if content.Get("text/csv") != nil {
		return testkit.CSV("full_name\nx")
	}
	return testkit.JPEG("x")
}

// known are values that the contract cannot tell, by the name of the field.
var known = object{
	"mobile": "98765 43210", "work_mobile": "98765 43210", "email": "somebody@globex.example", "work_email": "somebody@globex.example",
	"timezone": "Asia/Kolkata", "color": "#00604a", "permissions": []string{"gate.scan"}, "tenant_wide": false,
}

func example(s *openapi3.Schema, id string, known object, depth int) any {
	switch {
	case len(s.AllOf) > 0:
		whole := object{}
		for _, part := range s.AllOf {
			if fields, ok := example(part.Value, id, known, depth+1).(object); ok {
				whole = whole.with(fields)
			}
		}
		return whole
	case len(s.OneOf) > 0:
		return example(s.OneOf[0].Value, id, known, depth+1)
	case len(s.AnyOf) > 0:
		return example(s.AnyOf[0].Value, id, known, depth+1)
	case len(s.Enum) > 0:
		return s.Enum[0]
	case s.Type.Is("object"):
		fields := object{}
		for name, field := range s.Properties {
			if value, ok := known[name]; ok {
				fields[name] = value
			} else if depth < 6 {
				fields[name] = example(field.Value, id, known, depth+1)
			}
		}
		return fields
	case s.Type.Is("array"):
		return []any{example(s.Items.Value, id, known, depth+1)}
	case s.Type.Is("integer"), s.Type.Is("number"):
		if s.Min != nil {
			return *s.Min
		}
		return 1
	case s.Type.Is("boolean"):
		return true
	}
	switch s.Format {
	case "uuid":
		return id
	case "date-time":
		return time.Now().Add(48 * time.Hour).UTC().Format(time.RFC3339)
	case "date":
		return time.Now().Format(time.DateOnly)
	case "email":
		return "somebody@globex.example"
	}
	return "Example"
}

func TestEveryOperationAsksWhoCalls(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	nobody := testkit.Bearer(e.NewTenant(t, "acme").NewUser(t, "nobody", "").Login(t).AccessToken)
	id := uuid.NewString()
	// What everybody with an account may do, with nothing but their own.
	own := []string{
		"GET /auth/me", "GET /auth/sessions", "POST /auth/mfa/enroll", "DELETE /auth/push-token",
		"GET /employee/me", "GET /employee/notifications", "POST /employee/notifications/read",
	}
	for _, o := range operations(t) {
		path, _ := o.target(id)
		name := o.method + " " + o.path
		if o.public() {
			continue
		}
		if r := e.Do(t, o.method, path, o.body(id, known)); r.Status != http.StatusUnauthorized {
			t.Errorf("%s without a session: %d", name, r.Status)
		}
		if name == "POST /auth/logout" {
			continue
		}
		if r := e.Do(t, o.method, path, o.body(id, known), nobody); r.Status < 300 && !slices.Contains(own, name) {
			t.Errorf("%s without a role: %d %s", name, r.Status, r.Body)
		}
	}
}

// Somebody who may do everything in one organization tries all operations with the IDs of
// another one.
func TestNoOperationReachesAnotherTenant(t *testing.T) {
	t.Parallel()
	c := newCheckpoint(t)
	_, token := c.expected(t)
	c.through(t, "entry", token).Want(200, "")
	k := c.booked(t)
	c.Do(t, http.MethodPost, "/admin/restrictions", object{"visitor_id": c.visitorOf(t, k), "type": "watch", "reason": "Test"}, c.boss).Want(201, "")

	ctx := context.Background()
	var tables []string
	testkit.Must(t, c.Owner.QueryRow(ctx, `SELECT array_agg(c.relname::text ORDER BY c.relname) FROM pg_class c JOIN pg_attribute a ON a.attrelid = c.oid
		WHERE a.attname = 'tenant_id' AND NOT a.attisdropped AND c.relkind IN ('r', 'p') AND NOT c.relispartition AND c.relnamespace = 'public'::regnamespace`).Scan(&tables))
	contents := func() map[string]string {
		found := map[string]string{}
		for _, table := range tables {
			var rows string
			testkit.Must(t, c.Owner.QueryRow(ctx, `SELECT coalesce(string_agg(x::text, E'\n' ORDER BY x::text), '') FROM `+table+` x WHERE tenant_id = $1`, c.acme.TenantID).Scan(&rows))
			found[table] = rows
		}
		return found
	}
	before := contents()
	// One thing of each kind.
	things := map[string]string{}
	for _, table := range tables {
		var hasID bool
		testkit.Must(t, c.Owner.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM information_schema.columns WHERE table_name = $1 AND column_name = 'id')`, table).Scan(&hasID))
		if hasID && before[table] != "" {
			var id string
			testkit.Must(t, c.Owner.QueryRow(ctx, `SELECT id::text FROM `+table+` WHERE tenant_id = $1 LIMIT 1`, c.acme.TenantID).Scan(&id))
			things[table] = id
		}
	}
	if len(things) < 25 {
		t.Fatalf("only %d kinds of things", len(things))
	}

	globex := c.NewTenant(t, "globex")
	mighty := globex.NewUser(t, "mighty", rbac.RoleTenantAdmin)
	for _, role := range []string{rbac.RoleReception, rbac.RoleSecuritySupervisor, rbac.RoleEmployee} {
		var id uuid.UUID
		testkit.Must(t, c.Owner.QueryRow(ctx, `SELECT id FROM roles WHERE tenant_id = $1 AND key = $2`, globex.TenantID, role).Scan(&id))
		globex.Assign(t, mighty, id)
	}
	as := c.Lasting(t, mighty.SignIn(t))
	start := c.Clock.Now().Add(48 * time.Hour)
	valid := known.with(object{
		"scheduled_start": start, "scheduled_end": start.Add(time.Hour), "verification_token": verifyContact(t, c.Env, globex, "email", "somebody@globex.example"),
	})
	for _, o := range operations(t) {
		if o.path == "/auth/logout" {
			continue
		}
		answers, last := map[int]int{}, ""
		for table, id := range things {
			path, hasID := o.target(id)
			r := c.Do(t, o.method, path, o.body(id, valid), as, idempotencyKey(uuid.NewString()))
			answers[r.Status]++
			last = string(r.Body)
			if hasID && r.Status < 300 || r.Status == http.StatusUnauthorized && !o.public() || r.Status >= 500 {
				t.Errorf("%s %s with an ID from %s: %d %s", o.method, o.path, table, r.Status, r.Body)
			}
			for other, foreign := range things {
				if foreign != id && strings.Contains(string(r.Body), foreign) {
					t.Errorf("%s %s shows an ID from %s", o.method, o.path, other)
				}
			}
			if !hasID && !strings.Contains(string(r.Body), id) && o.RequestBody == nil {
				break // Nothing of the request names the thing, so others make no difference.
			}
		}
		if _, hasID := o.target(""); hasID && answers[http.StatusNotFound] == 0 {
			t.Errorf("%s %s never looked for the thing: %v %s", o.method, o.path, answers, last)
		}
	}
	for table, rows := range contents() {
		if rows != before[table] {
			t.Errorf("%s has changed:\n%s\n\nwas\n%s", table, rows, before[table])
		}
	}
}

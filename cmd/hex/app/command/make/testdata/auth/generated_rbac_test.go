package app_test

import (
	"context"
	"database/sql"
	"encoding/base64"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/labstack/echo/v5"

	"github.com/jordanbrauer/hex/auth"
	"github.com/jordanbrauer/hex/auth/rbac"
	rbacprovider "github.com/jordanbrauer/hex/auth/rbac/provider"
	"github.com/jordanbrauer/hex/container"
	hexerrors "github.com/jordanbrauer/hex/errors"
	"github.com/jordanbrauer/hex/session"
	"github.com/jordanbrauer/hex/web/csrf"
)

func runRBACBinary(t *testing.T, args ...string) string {
	t.Helper()
	chdirProjectRoot(t)

	cmd := exec.Command("./demo", args...) //nolint:gosec // G204: fixed generated binary path and test args
	cmd.Env = append(os.Environ(), "GOWORK=off")

	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("demo %v: %v\n%s", args, err, out)
	}

	return string(out)
}

func rebootRBACStack(t *testing.T, stack testStack) testStack {
	t.Helper()

	if err := stack.kernel.Shutdown(context.Background()); err != nil {
		t.Fatalf("shutdown stack: %v", err)
	}

	return bootStack(t)
}

func rbacHTTPAuth(t *testing.T, stack testStack, identifier, password string) (map[string]string, []*http.Cookie) {
	t.Helper()

	if stack.services.Config.Guard != "session" {
		credentials := base64.StdEncoding.EncodeToString([]byte(identifier + ":" + password))

		return map[string]string{"Authorization": "Basic " + credentials}, nil
	}

	token, oldCookie := newCSRFSession(t, stack)
	login := stack.request(http.MethodPost, "/login", loginForm(identifier, password), map[string]string{
		"Content-Type":  "application/x-www-form-urlencoded",
		csrf.HeaderName: token,
	}, oldCookie)
	if login.Code != http.StatusOK {
		t.Fatalf("POST /login = %d, want 200: %s", login.Code, login.Body.String())
	}

	sessionID := sessionCookieFor(login, session.DefaultCookieName)
	if sessionID == "" {
		t.Fatal("login did not set a session cookie")
	}

	return nil, []*http.Cookie{{Name: session.DefaultCookieName, Value: sessionID}}
}

func TestGeneratedRBAC_neutralSchemaAuthorizerHTTPSAndCLIPersistence(t *testing.T) {
	stack := bootStack(t)
	ctx := context.Background()

	services, err := container.Make[*rbacprovider.Services](stack.kernel, rbacprovider.DefaultBinding)
	if err != nil {
		t.Fatalf("resolve rbac services: %v", err)
	}

	if !services.Config.Enabled || services.Service == nil || services.Enricher == nil {
		t.Fatalf("rbac services not active: %+v", services)
	}

	db, err := container.Make[*sql.DB](stack.kernel, "db")
	if err != nil {
		t.Fatalf("resolve db: %v", err)
	}

	rows, err := db.QueryContext(ctx, "SELECT name FROM sqlite_master WHERE type = 'table'")
	if err != nil {
		t.Fatalf("list tables: %v", err)
	}

	var tables []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatalf("scan table: %v", err)
		}

		tables = append(tables, name)
	}

	if err := rows.Err(); err != nil {
		t.Fatalf("iterate tables: %v", err)
	}

	_ = rows.Close()

	if !containsString(tables, "authz_rules") {
		t.Fatalf("tables = %v, want neutrally named authz_rules", tables)
	}

	for _, forbidden := range []string{"casbin_rule", "user_roles"} {
		if containsString(tables, forbidden) {
			t.Errorf("tables = %v, must not contain %s", tables, forbidden)
		}
	}

	columns, err := tableColumns(t, db, "users")
	if err != nil {
		t.Fatalf("users columns: %v", err)
	}

	if containsString(columns, "roles") {
		t.Errorf("users columns = %v, must not include roles", columns)
	}

	record, principal, err := stack.services.Passwords.Authenticate(ctx, "alice@example.com", "secret123")
	if err != nil {
		t.Fatalf("authenticate alice: %v", err)
	}

	authorizer, err := container.Make[*auth.Authorizer](stack.kernel, "authz")
	if err != nil {
		t.Fatalf("resolve authorizer: %v", err)
	}

	anonymousCtx := rbac.WithService(auth.WithAuthorizer(context.Background(), authorizer), services.Service)
	if err := auth.CheckNamed(anonymousCtx, "users.manage"); err == nil {
		t.Fatal("anonymous users.manage allowed; want unauthorized")
	} else if hexerrors.KindOf(err) != hexerrors.KindUnauthorized {
		t.Fatalf("anonymous users.manage kind = %v, want unauthorized", hexerrors.KindOf(err))
	}

	memberCtx := rbac.WithService(auth.WithPrincipal(auth.WithAuthorizer(context.Background(), authorizer), principal), services.Service)
	if err := auth.CheckNamed(memberCtx, "users.manage"); err == nil {
		t.Fatal("initial member users.manage allowed; want forbidden")
	} else if hexerrors.KindOf(err) != hexerrors.KindForbidden {
		t.Fatalf("initial member users.manage kind = %v, want forbidden", hexerrors.KindOf(err))
	}

	out := runRBACBinary(t, "rbac", "list", record.ID)
	for _, want := range []string{"roles: (none)", "permissions:", "(none)"} {
		if !strings.Contains(out, want) {
			t.Errorf("rbac list before mutations = %q, want %q", out, want)
		}
	}

	out = runRBACBinary(t, "rbac", "assign", record.ID, "admin")
	if !strings.Contains(out, "assigned role admin to "+record.ID) {
		t.Errorf("rbac assign output = %q", out)
	}

	out = runRBACBinary(t, "rbac", "grant", "admin", "users", "manage")
	if !strings.Contains(out, "granted allow users:manage to admin") {
		t.Errorf("rbac grant output = %q", out)
	}

	out = runRBACBinary(t, "rbac", "list", record.ID)
	for _, want := range []string{"roles: admin", "allow users manage"} {
		if !strings.Contains(out, want) {
			t.Errorf("rbac list after assign/grant = %q, want %q", out, want)
		}
	}

	// A fresh boot reads persisted authz_rules without duplicating providers or
	// schema, and the guard-enriched authorizer allows the granted permission.
	stack = rebootRBACStack(t, stack)

	record, principal, err = stack.services.Passwords.Authenticate(ctx, "alice@example.com", "secret123")
	if err != nil {
		t.Fatalf("authenticate alice after reload: %v", err)
	}

	services, err = container.Make[*rbacprovider.Services](stack.kernel, rbacprovider.DefaultBinding)
	if err != nil {
		t.Fatalf("resolve rbac services after reload: %v", err)
	}

	authorizer, err = container.Make[*auth.Authorizer](stack.kernel, "authz")
	if err != nil {
		t.Fatalf("resolve authorizer after reload: %v", err)
	}

	allowedCtx := rbac.WithService(auth.WithPrincipal(auth.WithAuthorizer(context.Background(), authorizer), principal), services.Service)
	if err := auth.CheckNamed(allowedCtx, "users.manage"); err != nil {
		t.Fatalf("users.manage after reload = %v, want nil", err)
	}

	addRBACCheckRoute(stack)

	if rec := stack.request(http.MethodGet, "/rbac-check", "", nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated GET /rbac-check = %d, want 401", rec.Code)
	}

	headers, cookies := rbacHTTPAuth(t, stack, "alice@example.com", "secret123")
	rec := stack.request(http.MethodGet, "/rbac-check", "", headers, cookies...)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("granted GET /rbac-check = %d, want 204: %s", rec.Code, rec.Body.String())
	}

	me := stack.request(http.MethodGet, "/me", "", headers, cookies...)
	if me.Code != http.StatusOK {
		t.Fatalf("GET /me = %d, want 200: %s", me.Code, me.Body.String())
	}

	for _, leaked := range []string{"role:admin", "admin", "secret123", "password", "authz_rules"} {
		if strings.Contains(me.Body.String(), leaked) {
			t.Errorf("GET /me leaked %q: %s", leaked, me.Body.String())
		}
	}

	// Deny rules take precedence over allow rules and persist through the CLI.
	out = runRBACBinary(t, "rbac", "grant", "admin", "users", "manage", "--effect", "deny")
	if !strings.Contains(out, "granted deny users:manage to admin") {
		t.Errorf("rbac deny grant output = %q", out)
	}

	stack = rebootRBACStack(t, stack)
	addRBACCheckRoute(stack)
	headers, cookies = rbacHTTPAuth(t, stack, "alice@example.com", "secret123")
	rec = stack.request(http.MethodGet, "/rbac-check", "", headers, cookies...)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("denied GET /rbac-check = %d, want 403: %s", rec.Code, rec.Body.String())
	}

	for _, leaked := range []string{record.ID, "role:admin", "admin", "authz_rules", "effect"} {
		if strings.Contains(rec.Body.String(), leaked) {
			t.Errorf("denied GET /rbac-check leaked %q: %s", leaked, rec.Body.String())
		}
	}

	out = runRBACBinary(t, "rbac", "revoke", "admin", "users", "manage", "--effect", "deny")
	if !strings.Contains(out, "revoked users:manage from admin") {
		t.Errorf("rbac revoke output = %q", out)
	}

	stack = rebootRBACStack(t, stack)
	addRBACCheckRoute(stack)
	headers, cookies = rbacHTTPAuth(t, stack, "alice@example.com", "secret123")
	rec = stack.request(http.MethodGet, "/rbac-check", "", headers, cookies...)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("GET /rbac-check after deny revoke = %d, want 204: %s", rec.Code, rec.Body.String())
	}

	out = runRBACBinary(t, "rbac", "remove", record.ID, "admin")
	if !strings.Contains(out, "removed role admin from "+record.ID) {
		t.Errorf("rbac remove output = %q", out)
	}

	out = runRBACBinary(t, "rbac", "revoke", "admin", "users", "manage")
	if !strings.Contains(out, "revoked users:manage from admin") {
		t.Errorf("rbac revoke all output = %q", out)
	}

	stack = rebootRBACStack(t, stack)
	addRBACCheckRoute(stack)
	headers, cookies = rbacHTTPAuth(t, stack, "alice@example.com", "secret123")
	rec = stack.request(http.MethodGet, "/rbac-check", "", headers, cookies...)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("GET /rbac-check after role removal = %d, want 403: %s", rec.Code, rec.Body.String())
	}

	if rec := stack.request(http.MethodGet, "/missing", "", nil); rec.Code != http.StatusNotFound {
		t.Fatalf("GET /missing = %d, want 404", rec.Code)
	}

	db, err = container.Make[*sql.DB](stack.kernel, "db")
	if err != nil {
		t.Fatalf("resolve db after reload: %v", err)
	}

	tables = nil
	rows, err = db.QueryContext(ctx, "SELECT name FROM sqlite_master WHERE type = 'table'")
	if err != nil {
		t.Fatalf("list tables after reload: %v", err)
	}

	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatalf("scan table after reload: %v", err)
		}

		tables = append(tables, name)
	}

	_ = rows.Close()

	if count := countString(tables, "authz_rules"); count != 1 {
		t.Errorf("authz_rules table count = %d, want 1 (tables=%v)", count, tables)
	}
}

func addRBACCheckRoute(stack testStack) {
	stack.server.Echo().GET("/rbac-check", func(c *echo.Context) error {
		if err := auth.CheckNamed(c.Request().Context(), "users.manage"); err != nil {
			return err
		}

		return c.NoContent(http.StatusNoContent)
	}, stack.services.Require())
}

func tableColumns(t *testing.T, db *sql.DB, table string) ([]string, error) {
	t.Helper()

	rows, err := db.QueryContext(context.Background(), "PRAGMA table_info("+table+")")
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var columns []string
	for rows.Next() {
		var (
			cid      int
			name     string
			colType  string
			notNull  int
			defaultV any
			primary  int
		)
		if err := rows.Scan(&cid, &name, &colType, &notNull, &defaultV, &primary); err != nil {
			return nil, err
		}

		columns = append(columns, name)
	}

	return columns, rows.Err()
}

func containsString(values []string, want string) bool {
	return countString(values, want) > 0
}

func countString(values []string, want string) int {
	count := 0
	for _, value := range values {
		if value == want {
			count++
		}
	}

	return count
}

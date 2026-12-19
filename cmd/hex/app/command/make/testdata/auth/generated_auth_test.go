package app_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/jordanbrauer/hex"
	"github.com/jordanbrauer/hex/auth"
	authprovider "github.com/jordanbrauer/hex/auth/provider"
	configprovider "github.com/jordanbrauer/hex/config/provider"
	"github.com/jordanbrauer/hex/container"
	hexerrors "github.com/jordanbrauer/hex/errors"
	"github.com/jordanbrauer/hex/model"
	"github.com/jordanbrauer/hex/session"
	sessionfile "github.com/jordanbrauer/hex/session/file"
	sessionprovider "github.com/jordanbrauer/hex/session/provider"
	"github.com/jordanbrauer/hex/web"
	"github.com/jordanbrauer/hex/web/csrf"

	"example.com/demo/app"
	"example.com/demo/domain/user"
)

func chdirProjectRoot(t *testing.T) {
	t.Helper()

	wd, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}

	if filepath.Base(wd) == "app" {
		if err := os.Chdir(".."); err != nil {
			t.Fatalf("chdir project root: %v", err)
		}
	}
}

type testStack struct {
	kernel   *hex.App
	server   *web.Server
	services *authprovider.Services[user.User]
}

func bootStack(t *testing.T) testStack {
	t.Helper()
	chdirProjectRoot(t)

	t.Setenv("HEX_AUTH_BASIC_ALLOW_PLAIN_HTTP", "true")
	t.Setenv("HEX_SESSION_COOKIE_SECURE", "false")

	kernel := hex.New()
	if err := app.Bootstrap(context.Background(), kernel); err != nil {
		t.Fatalf("Bootstrap: %v", err)
	}

	t.Cleanup(func() {
		_ = kernel.Shutdown(context.Background())
	})

	server, err := container.Make[*web.Server](kernel, "http")
	if err != nil {
		t.Fatalf("resolve server: %v", err)
	}

	services, err := container.Make[*authprovider.Services[user.User]](kernel, "auth")
	if err != nil {
		t.Fatalf("resolve auth services: %v", err)
	}

	return testStack{kernel: kernel, server: server, services: services}
}

func (s testStack) request(method, path string, body string, headers map[string]string, cookies ...*http.Cookie) *httptest.ResponseRecorder {
	var reader *strings.Reader
	if body != "" {
		reader = strings.NewReader(body)
	}

	var req *http.Request
	if reader != nil {
		req = httptest.NewRequest(method, path, reader)
	} else {
		req = httptest.NewRequest(method, path, nil)
	}

	for key, value := range headers {
		req.Header.Set(key, value)
	}

	for _, cookie := range cookies {
		req.AddCookie(cookie)
	}

	rec := httptest.NewRecorder()
	s.server.Echo().ServeHTTP(rec, req)

	return rec
}

func sessionCookieFor(rec *httptest.ResponseRecorder, name string) string {
	for _, cookie := range rec.Result().Cookies() {
		if cookie.Name == name && cookie.Value != "" {
			return cookie.Value
		}
	}

	return ""
}

func decodeBody(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()

	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode body %q: %v", rec.Body.String(), err)
	}

	return body
}

func newCSRFSession(t *testing.T, stack testStack) (string, *http.Cookie) {
	t.Helper()

	manager, err := container.Make[*session.Manager](stack.kernel, "session")
	if err != nil {
		t.Fatalf("resolve session manager: %v", err)
	}

	ctx := context.Background()

	sess, err := manager.Create(ctx)
	if err != nil {
		t.Fatalf("create session: %v", err)
	}

	token, err := csrf.GenerateToken()
	if err != nil {
		t.Fatalf("generate csrf token: %v", err)
	}

	if err := sess.Set(csrf.SessionKey, token); err != nil {
		t.Fatalf("set csrf token: %v", err)
	}

	if err := manager.Save(ctx, sess); err != nil {
		t.Fatalf("save session: %v", err)
	}

	return token, &http.Cookie{Name: session.DefaultCookieName, Value: sess.ID()}
}

func loginForm(identifier, password string) string {
	return url.Values{"identifier": {identifier}, "password": {password}}.Encode()
}

func TestGeneratedAuth_noDefaultUserCRUDOrModelLeaks(t *testing.T) {
	stack := bootStack(t)

	for _, tc := range []struct {
		method string
		path   string
		want   []int
	}{
		{http.MethodGet, "/users", []int{http.StatusNotFound}},
		{http.MethodPost, "/users", []int{http.StatusForbidden, http.StatusNotFound, http.StatusMethodNotAllowed}},
		{http.MethodGet, "/users/u-1", []int{http.StatusNotFound}},
	} {
		rec := stack.request(tc.method, tc.path, "", nil)
		ok := false

		for _, status := range tc.want {
			if rec.Code == status {
				ok = true
				break
			}
		}

		if !ok {
			t.Errorf("%s %s = %d, want %v (no default user CRUD)", tc.method, tc.path, rec.Code, tc.want)
		}
	}

	catalog, err := container.Make[*model.Catalog](stack.kernel, "models")
	if err != nil {
		t.Fatalf("resolve catalog: %v", err)
	}

	schema, ok := catalog.Schema(reflect.TypeFor[user.User]())
	if !ok {
		t.Fatal("user model is not registered in the catalog")
	}

	if actions := schema.Actions(); len(actions) != 0 {
		t.Errorf("User default actions = %v, want none", actions)
	}

	for _, field := range []string{"password_hash", "roles"} {
		fieldSchema, exists := schema.Field(field)
		if !exists {
			continue
		}

		if fieldSchema.HTTPX.Visible || fieldSchema.Lua.Visible || fieldSchema.CLI.Visible {
			t.Errorf("%s must be hidden from HTTP/Lua/CLI surfaces: %+v", field, fieldSchema)
		}

		if fieldSchema.HTTPX.Visible {
			t.Errorf("%s HTTPX surface visible", field)
		}
	}

	record := user.User{ID: "u-1", Email: "a@example.com", PasswordHash: "hash-secret"}
	if field := reflect.ValueOf(&record).Elem().FieldByName("Roles"); field.IsValid() && field.CanSet() {
		field.SetString(`["role-secret"]`)
	}

	encoded, err := json.Marshal(record)
	if err != nil {
		t.Fatalf("marshal user: %v", err)
	}

	for _, secret := range []string{"hash-secret", "role-secret", "password_hash"} {
		if strings.Contains(string(encoded), secret) {
			t.Errorf("JSON marshaling leaked %q: %s", secret, encoded)
		}
	}
}

func TestGeneratedAuth_authorizerAbilities(t *testing.T) {
	stack := bootStack(t)

	authorizer, err := container.Make[*auth.Authorizer](stack.kernel, "authz")
	if err != nil {
		t.Fatalf("resolve authorizer: %v", err)
	}

	ctx := auth.WithAuthorizer(context.Background(), authorizer)

	if err := auth.CheckNamed(ctx, "profile.view"); err == nil {
		t.Fatal("anonymous profile.view allowed")
	} else if hexerrors.KindOf(err) != hexerrors.KindUnauthorized {
		t.Fatalf("anonymous profile.view kind = %v, want unauthorized", hexerrors.KindOf(err))
	}

	alice, memberPrincipal, err := stack.services.Passwords.Authenticate(context.Background(), "alice@example.com", "secret123")
	if err != nil {
		t.Fatalf("authenticate alice: %v", err)
	}

	memberCtx := auth.WithPrincipal(ctx, memberPrincipal)
	if err := auth.CheckNamed(memberCtx, "profile.view"); err != nil {
		t.Errorf("member profile.view = %v, want nil", err)
	}

	if err := auth.CheckNamed(memberCtx, "users.manage"); err == nil {
		t.Error("member users.manage allowed; want forbidden")
	} else if hexerrors.KindOf(err) != hexerrors.KindForbidden {
		t.Errorf("member users.manage kind = %v, want forbidden", hexerrors.KindOf(err))
	}

	if err := auth.Check(memberCtx, auth.AbilityView, alice); err != nil {
		t.Errorf("member view self = %v, want nil", err)
	}

	other := &user.User{ID: "u-other", Email: "other@example.com"}
	if err := auth.Check(memberCtx, auth.AbilityUpdate, other); err == nil {
		t.Error("member update other allowed; want forbidden")
	} else if hexerrors.KindOf(err) != hexerrors.KindForbidden {
		t.Errorf("member update other kind = %v, want forbidden", hexerrors.KindOf(err))
	}

	catalog, err := container.Make[*model.Catalog](stack.kernel, "models")
	if err != nil {
		t.Fatalf("resolve catalog: %v", err)
	}

	schema, ok := catalog.Schema(reflect.TypeFor[user.User]())
	if !ok {
		t.Fatal("user model missing from catalog")
	}

	if _, hasRoles := schema.Field("roles"); hasRoles {
		_, adminPrincipal, err := stack.services.Passwords.Authenticate(context.Background(), "admin@example.com", "secret123")
		if err != nil {
			t.Fatalf("authenticate admin: %v", err)
		}

		adminCtx := auth.WithPrincipal(ctx, adminPrincipal)
		if err := auth.CheckNamed(adminCtx, "users.manage"); err != nil {
			t.Errorf("admin users.manage = %v, want nil", err)
		}

		if !adminPrincipal.HasRole("admin") {
			t.Errorf("admin principal roles = %v, want admin", adminPrincipal.Roles)
		}
	}

}

func TestGeneratedAuth_sessionFlowAndCSRF(t *testing.T) {
	stack := bootStack(t)

	if stack.services.Config.Guard != "session" {
		t.Skipf("session-only test; guard=%s", stack.services.Config.Guard)
	}

	if rec := stack.request(http.MethodGet, "/me", "", nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated GET /me = %d, want 401: %s", rec.Code, rec.Body.String())
	}

	// Missing CSRF token is rejected before credential verification.
	noToken := stack.request(http.MethodPost, "/login", "identifier=alice%40example.com&password=secret123",
		map[string]string{"Content-Type": "application/x-www-form-urlencoded"})
	if noToken.Code != http.StatusForbidden {
		t.Errorf("POST /login without CSRF = %d, want 403", noToken.Code)
	}

	manager, err := container.Make[*session.Manager](stack.kernel, "session")
	if err != nil {
		t.Fatalf("resolve session manager: %v", err)
	}

	ctx := context.Background()
	sess, err := manager.Create(ctx)
	if err != nil {
		t.Fatalf("create session: %v", err)
	}

	token, err := csrf.GenerateToken()
	if err != nil {
		t.Fatalf("generate csrf token: %v", err)
	}

	if err := sess.Set(csrf.SessionKey, token); err != nil {
		t.Fatalf("set csrf token: %v", err)
	}

	if err := manager.Save(ctx, sess); err != nil {
		t.Fatalf("save session: %v", err)
	}

	oldCookie := &http.Cookie{Name: session.DefaultCookieName, Value: sess.ID()}
	form := url.Values{"identifier": {"alice@example.com"}, "password": {"secret123"}}.Encode()
	login := stack.request(http.MethodPost, "/login", form,
		map[string]string{
			"Content-Type": "application/x-www-form-urlencoded",
			"X-CSRF-Token": token,
		},
		oldCookie,
	)

	if login.Code != http.StatusOK {
		t.Fatalf("POST /login = %d, want 200: %s", login.Code, login.Body.String())
	}

	for _, leak := range []string{"secret123", "password_hash", "role-secret", "roles"} {
		if strings.Contains(login.Body.String(), leak) {
			t.Errorf("login response leaked %q: %s", leak, login.Body.String())
		}
	}

	loginBody := decodeBody(t, login)
	if loginBody["email"] != "alice@example.com" {
		t.Errorf("login body = %v, want alice@example.com", loginBody)
	}

	newSessionID := sessionCookieFor(login, session.DefaultCookieName)
	if newSessionID == "" {
		t.Fatal("login did not set a rotated session cookie")
	}

	if newSessionID == sess.ID() {
		t.Fatal("login did not rotate the session ID")
	}

	if _, err := manager.Load(ctx, sess.ID()); err == nil {
		t.Fatal("old session ID still loads after login rotation")
	}

	newSession, err := manager.Load(ctx, newSessionID)
	if err != nil {
		t.Fatalf("load rotated session: %v", err)
	}

	rotatedTokenRaw, ok := newSession.Get(csrf.SessionKey)
	if !ok {
		t.Fatal("rotated session has no CSRF token")
	}

	rotatedToken, _ := rotatedTokenRaw.(string)
	if rotatedToken == "" || rotatedToken == token {
		t.Fatalf("CSRF token after login = %q, want rotated value", rotatedToken)
	}

	newCookie := &http.Cookie{Name: session.DefaultCookieName, Value: newSessionID}
	me := stack.request(http.MethodGet, "/me", "", nil, newCookie)
	if me.Code != http.StatusOK {
		t.Fatalf("GET /me = %d, want 200: %s", me.Code, me.Body.String())
	}

	if strings.Contains(me.Body.String(), "password") || strings.Contains(me.Body.String(), "role-secret") {
		t.Errorf("GET /me leaked hidden fields: %s", me.Body.String())
	}

	logout := stack.request(http.MethodPost, "/logout", "", map[string]string{
		"X-CSRF-Token": rotatedToken,
	}, newCookie)
	if logout.Code != http.StatusNoContent {
		t.Fatalf("POST /logout = %d, want 204: %s", logout.Code, logout.Body.String())
	}

	if rec := stack.request(http.MethodGet, "/me", "", nil, newCookie); rec.Code != http.StatusUnauthorized {
		t.Errorf("GET /me after logout = %d, want 401", rec.Code)
	}
}

func TestGeneratedAuth_loginThrottleAndGenericCredentialErrors(t *testing.T) {
	stack := bootStack(t)

	if stack.services.Config.Guard != "session" {
		t.Skipf("session-only test; guard=%s", stack.services.Config.Guard)
	}

	token, cookie := newCSRFSession(t, stack)
	headers := map[string]string{
		"Content-Type":  "application/x-www-form-urlencoded",
		csrf.HeaderName: token,
	}

	var reports []web.ErrorReport
	stack.server.SetErrorReporter(func(report web.ErrorReport) {
		reports = append(reports, report)
	})

	attempt := func(identifier, password string) *httptest.ResponseRecorder {
		return stack.request(http.MethodPost, "/login", loginForm(identifier, password), headers, cookie)
	}

	unknown := attempt("missing@example.com", "secret123")
	wrong := attempt("alice@example.com", "wrong")

	for name, rec := range map[string]*httptest.ResponseRecorder{"unknown": unknown, "wrong": wrong} {
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("%s login = %d, want 401: %s", name, rec.Code, rec.Body.String())
		}

		body := decodeBody(t, rec)
		if body["code"] != "unauthorized" || body["kind"] != "unauthorized" || body["detail"] != "invalid credentials" {
			t.Errorf("%s login body = %v, want generic unauthorized", name, body)
		}
	}

	unknownBody := decodeBody(t, unknown)
	wrongBody := decodeBody(t, wrong)
	for _, key := range []string{"type", "title", "status", "detail", "code", "kind", "retryable"} {
		if !reflect.DeepEqual(unknownBody[key], wrongBody[key]) {
			t.Errorf("unknown vs wrong login field %q differs: %v != %v", key, unknownBody[key], wrongBody[key])
		}
	}

	for i := 0; i < 4; i++ {
		rec := attempt("alice@example.com", "wrong")
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("failure %d = %d, want 401: %s", i+2, rec.Code, rec.Body.String())
		}
	}

	limited := attempt("alice@example.com", "secret123")
	if limited.Code != http.StatusTooManyRequests {
		t.Fatalf("throttled login = %d, want 429: %s", limited.Code, limited.Body.String())
	}

	limitedBody := decodeBody(t, limited)
	if limitedBody["code"] != "rate_limited" || limitedBody["kind"] != "rate_limited" {
		t.Errorf("throttled login body = %v, want rate_limited", limitedBody)
	}

	if len(reports) != 7 {
		t.Fatalf("error reports = %d, want 7", len(reports))
	}

	if reports[len(reports)-1].Envelope.Code != hexerrors.CodeRateLimited {
		t.Errorf("last report code = %q, want rate_limited", reports[len(reports)-1].Envelope.Code)
	}

	for _, report := range reports {
		for _, secret := range []string{"secret123", "wrong", "$argon2id$"} {
			if strings.Contains(report.Envelope.Message, secret) || strings.Contains(report.Error.Error(), secret) {
				t.Errorf("error report leaked %q: %v", secret, report)
			}
		}
	}
}

func TestGeneratedAuth_identityLoadsBeforeCSRFAndCorrelatesPrincipal(t *testing.T) {
	stack := bootStack(t)

	if stack.services.Config.Guard != "session" {
		t.Skipf("session-only test; guard=%s", stack.services.Config.Guard)
	}

	token, oldCookie := newCSRFSession(t, stack)
	login := stack.request(http.MethodPost, "/login", loginForm("alice@example.com", "secret123"), map[string]string{
		"Content-Type":  "application/x-www-form-urlencoded",
		csrf.HeaderName: token,
	}, oldCookie)
	if login.Code != http.StatusOK {
		t.Fatalf("POST /login = %d, want 200: %s", login.Code, login.Body.String())
	}

	loginBody := decodeBody(t, login)
	userID, _ := loginBody["id"].(string)
	if userID == "" {
		t.Fatalf("login body = %v, want user id", loginBody)
	}

	newSessionID := sessionCookieFor(login, session.DefaultCookieName)
	if newSessionID == "" {
		t.Fatal("login did not set a rotated session cookie")
	}

	newCookie := &http.Cookie{Name: session.DefaultCookieName, Value: newSessionID}

	var reports []web.ErrorReport
	stack.server.SetErrorReporter(func(report web.ErrorReport) {
		reports = append(reports, report)
	})

	missing := stack.request(http.MethodPost, "/logout", "", nil, newCookie)
	if missing.Code != http.StatusForbidden || !strings.Contains(missing.Body.String(), `"code":"csrf.invalid"`) {
		t.Fatalf("POST /logout without CSRF = %d %s, want 403 csrf.invalid", missing.Code, missing.Body.String())
	}

	if len(reports) != 1 {
		t.Fatalf("error reports = %d, want 1", len(reports))
	}

	if reports[0].Context.Principal != userID {
		t.Errorf("error report principal = %q, want %q (auth guard must load before CSRF)", reports[0].Context.Principal, userID)
	}

	for _, secret := range []string{userID, "secret123", "$argon2id$"} {
		if strings.Contains(missing.Body.String(), secret) {
			t.Errorf("CSRF error response leaked %q: %s", secret, missing.Body.String())
		}
	}
}

func TestGeneratedAuth_basicAndFileGuards(t *testing.T) {
	stack := bootStack(t)

	if stack.services.Config.Guard == "session" {
		t.Skip("session guard covered by TestGeneratedAuth_sessionFlowAndCSRF")
	}

	if rec := stack.request(http.MethodGet, "/me", "", nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated GET /me = %d, want 401", rec.Code)
	}

	credentials := base64.StdEncoding.EncodeToString([]byte("alice@example.com:secret123"))
	rec := stack.request(http.MethodGet, "/me", "", map[string]string{
		"Authorization": "Basic " + credentials,
	})

	if rec.Code != http.StatusOK {
		t.Fatalf("Basic GET /me = %d, want 200: %s", rec.Code, rec.Body.String())
	}

	if strings.Contains(rec.Body.String(), "password") || strings.Contains(rec.Body.String(), "secret123") {
		t.Errorf("Basic GET /me leaked secrets: %s", rec.Body.String())
	}

	if sessionCookieFor(rec, session.DefaultCookieName) != "" {
		t.Error("stateless basic guard must not set a session cookie")
	}

	bad := base64.StdEncoding.EncodeToString([]byte("alice@example.com:wrong"))
	if rec := stack.request(http.MethodGet, "/me", "", map[string]string{"Authorization": "Basic " + bad}); rec.Code != http.StatusUnauthorized {
		t.Errorf("invalid Basic GET /me = %d, want 401", rec.Code)
	}
}

type customUserProvider struct {
	user *user.User
}

func (p *customUserProvider) FindByID(_ context.Context, id string) (*user.User, auth.Principal, error) {
	if id != p.user.ID {
		return nil, auth.Principal{}, auth.ErrInvalidCredentials
	}

	return p.user, auth.NewUserPrincipal(p.user.ID, []string{"custom"}, nil), nil
}

func (p *customUserProvider) Authenticate(_ context.Context, identifier, password string) (*user.User, auth.Principal, error) {
	if identifier != p.user.Email || password != "custom-password" {
		return nil, auth.Principal{}, auth.ErrInvalidCredentials
	}

	return p.user, auth.NewUserPrincipal(p.user.ID, []string{"custom"}, nil), nil
}

func (p *customUserProvider) SetPasswordHash(context.Context, string, string) error { return nil }

func TestGeneratedAuth_customProviderReplacement(t *testing.T) {
	store, err := sessionfile.New(sessionfile.Options{Dir: filepath.Join(t.TempDir(), "sessions")})
	if err != nil {
		t.Fatalf("session file store: %v", err)
	}

	custom := &customUserProvider{user: &user.User{ID: "custom-1", Email: "custom@example.com"}}
	configFS := fstest.MapFS{
		"auth.toml": &fstest.MapFile{Data: []byte("guard = \"session\"\nprovider = \"custom\"\n\n[throttle]\nenabled = false\n")},
	}

	kernel := hex.New()
	if err := kernel.Register(
		&configprovider.Provider{Sources: []fs.FS{authprovider.Configs(), sessionprovider.Configs(), configFS}},
		&sessionprovider.Provider{Store: store},
		&authprovider.Provider[user.User]{UserProvider: custom, PasswordProvider: custom},
	); err != nil {
		t.Fatalf("register custom provider app: %v", err)
	}

	if err := kernel.Bootstrap(context.Background()); err != nil {
		t.Fatalf("bootstrap custom provider app: %v", err)
	}

	t.Cleanup(func() { _ = kernel.Shutdown(context.Background()) })

	services, err := container.Make[*authprovider.Services[user.User]](kernel, "auth")
	if err != nil {
		t.Fatalf("resolve custom auth services: %v", err)
	}

	userRecord, principal, err := services.Passwords.Authenticate(context.Background(), "custom@example.com", "custom-password")
	if err != nil {
		t.Fatalf("custom authenticate: %v", err)
	}

	if userRecord.ID != "custom-1" || !principal.HasRole("custom") {
		t.Errorf("custom provider result = %+v / %+v", userRecord, principal)
	}
}

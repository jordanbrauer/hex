package provider_test

import (
	"context"
	"net/http"
	"testing"

	"github.com/labstack/echo/v5"

	"github.com/jordanbrauer/hex"
	"github.com/jordanbrauer/hex/auth"
	authprovider "github.com/jordanbrauer/hex/auth/provider"
	"github.com/jordanbrauer/hex/auth/rbac"
	rbacprovider "github.com/jordanbrauer/hex/auth/rbac/provider"
	"github.com/jordanbrauer/hex/container"
	sessionprovider "github.com/jordanbrauer/hex/session/provider"
	"github.com/jordanbrauer/hex/web"
)

type meResponse struct {
	Roles        []string `json:"roles"`
	AuthorizeOK  bool     `json:"authorize_ok"`
	ArchiveOK    bool     `json:"archive_ok"`
	NamedOK      bool     `json:"named_ok"`
	ServiceInCtx bool     `json:"service_in_ctx"`
}

func newRbacAuthorizer(t *testing.T) *auth.Authorizer {
	t.Helper()

	authorizer, err := auth.NewAuthorizer(
		auth.Define("widget.publish", rbac.Named("widget", "publish")),
	)
	if err != nil {
		t.Fatalf("NewAuthorizer: %v", err)
	}

	return authorizer
}

func meHandler(authorizer *auth.Authorizer) echo.HandlerFunc {
	return func(c *echo.Context) error {
		ctx := c.Request().Context()
		principal, _ := auth.PrincipalFrom(ctx)

		namedCtx := auth.WithAuthorizer(ctx, authorizer)
		_, serviceInCtx := rbac.ServiceFrom(ctx)

		return c.JSON(http.StatusOK, meResponse{
			Roles:        principal.Roles,
			AuthorizeOK:  rbac.Authorize(ctx, principal, "widget", "publish") == nil,
			ArchiveOK:    rbac.Authorize(ctx, principal, "widget", "archive") == nil,
			NamedOK:      auth.CheckNamed(namedCtx, "widget.publish") == nil,
			ServiceInCtx: serviceInCtx,
		})
	}
}

func hasRole(roles []string, target string) bool {
	for _, role := range roles {
		if role == target {
			return true
		}
	}

	return false
}

//nolint:gocognit,funlen,maintidx // end-to-end session login, reload, and role-change integration scenario.
func TestProvider_authSessionGuardEnrichesRolesAndReloadKeepsAuthWiring(t *testing.T) {
	clearEnv(t)

	ctx := context.Background()
	conn := openSQLite(t)
	kernel := hex.New()

	rbacP := &rbacprovider.Provider{}
	fake := newFakeProvider()
	authP := &authprovider.Provider[testUser]{
		UserProvider:     fake,
		PasswordProvider: fake,
	}

	if err := kernel.Register(
		configProvider(authprovider.Configs(), sessionprovider.Configs(), rbacprovider.Configs()),
		&dbProvider{db: conn},
		&sessionprovider.Provider{},
		rbacP,
		authP,
	); err != nil {
		t.Fatalf("Register: %v", err)
	}

	bootstrap(t, kernel)

	rbacServices := makeServices(t, kernel)
	authServices, err := container.Make[*authprovider.Services[testUser]](kernel, authprovider.DefaultBinding)
	if err != nil {
		t.Fatalf("Make(auth): %v", err)
	}

	if err := rbacServices.Service.AssignRole(ctx, "u-1", "role:editor"); err != nil {
		t.Fatalf("AssignRole: %v", err)
	}

	if err := rbacServices.Service.Grant(ctx, "role:editor", "widget", "publish", rbac.EffectAllow); err != nil {
		t.Fatalf("Grant: %v", err)
	}

	authorizer := newRbacAuthorizer(t)
	srv := web.New(web.Options{
		DisableLogger:    true,
		DisableRequestID: true,
		HealthPath:       "-",
		ReadyPath:        "-",
	})

	srv.Echo().Use(authServices.SessionMiddleware.Handler())
	srv.Echo().POST("/login", func(c *echo.Context) error {
		user, principal, err := authServices.Attempt(c, auth.Credentials{
			Identifier: c.QueryParam("identifier"),
			Password:   c.QueryParam("password"),
		})
		if err != nil {
			return err
		}

		return c.JSON(http.StatusOK, map[string]any{
			"user":      user.ID,
			"principal": principal.ID,
			"roles":     principal.Roles,
		})
	})
	srv.Echo().GET("/me", meHandler(authorizer), authServices.Require())

	login := request(srv, http.MethodPost, "/login?identifier=alice@example.com&password=secret", nil)
	if login.Code != http.StatusOK {
		t.Fatalf("POST /login = %d %s", login.Code, login.Body.String())
	}

	loginBody := decodeBody[struct {
		User      string   `json:"user"`
		Principal string   `json:"principal"`
		Roles     []string `json:"roles"`
	}](t, login)
	if loginBody.User != "u-1" || loginBody.Principal != "u-1" {
		t.Fatalf("login identity = %+v", loginBody)
	}

	if len(loginBody.Roles) != 1 || loginBody.Roles[0] != "role:editor" {
		t.Fatalf("login roles = %v, want [role:editor]", loginBody.Roles)
	}

	sessionCookie := cookieNamed(login, "hex_session")
	if sessionCookie == nil {
		t.Fatal("login did not set session cookie")
	}

	me := request(srv, http.MethodGet, "/me", nil, sessionCookie)
	if me.Code != http.StatusOK {
		t.Fatalf("GET /me = %d %s", me.Code, me.Body.String())
	}

	body := decodeBody[meResponse](t, me)
	if len(body.Roles) != 1 || body.Roles[0] != "role:editor" {
		t.Fatalf("me roles = %v, want [role:editor]", body.Roles)
	}

	if !body.AuthorizeOK || !body.NamedOK || !body.ServiceInCtx || body.ArchiveOK {
		t.Fatalf("me authorization = %+v", body)
	}

	// Persist new rules outside the process enforcer and reload: roles and
	// permissions update while auth services keep their existing wiring.
	if _, err := conn.ExecContext(ctx,
		"INSERT INTO authz_rules (kind, subject, object, action, effect) VALUES (?, ?, ?, ?, ?)",
		"role", "u-1", "role:external", "", "",
	); err != nil {
		t.Fatalf("insert role: %v", err)
	}

	if _, err := conn.ExecContext(ctx,
		"INSERT INTO authz_rules (kind, subject, object, action, effect) VALUES (?, ?, ?, ?, ?)",
		"grant", "role:external", "widget", "archive", "allow",
	); err != nil {
		t.Fatalf("insert grant: %v", err)
	}

	if err := rbacP.Reload(ctx, kernel); err != nil {
		t.Fatalf("Reload: %v", err)
	}

	reloaded := makeServices(t, kernel)
	if reloaded.Enforcer != rbacServices.Enforcer || reloaded.Service != rbacServices.Service || reloaded.Enricher != rbacServices.Enricher {
		t.Fatal("Reload replaced RBAC enforcer/service/enricher")
	}

	authAfter, err := container.Make[*authprovider.Services[testUser]](kernel, authprovider.DefaultBinding)
	if err != nil {
		t.Fatalf("Make(auth) after RBAC reload: %v", err)
	}

	if authAfter != authServices {
		t.Fatal("RBAC Reload unexpectedly replaced auth services")
	}

	me = request(srv, http.MethodGet, "/me", nil, sessionCookie)
	if me.Code != http.StatusOK {
		t.Fatalf("GET /me after reload = %d %s", me.Code, me.Body.String())
	}

	body = decodeBody[meResponse](t, me)
	if !hasRole(body.Roles, "role:editor") || !hasRole(body.Roles, "role:external") {
		t.Fatalf("me roles after reload = %v, want editor+external", body.Roles)
	}

	if !body.AuthorizeOK || !body.ArchiveOK || !body.NamedOK || !body.ServiceInCtx {
		t.Fatalf("me authorization after reload = %+v", body)
	}

	// Role changes through the RBAC service are visible on the next request.
	if err := reloaded.Service.RemoveRole(ctx, "u-1", "role:editor"); err != nil {
		t.Fatalf("RemoveRole: %v", err)
	}

	if err := reloaded.Service.AssignRole(ctx, "u-1", "role:admin"); err != nil {
		t.Fatalf("AssignRole: %v", err)
	}

	me = request(srv, http.MethodGet, "/me", nil, sessionCookie)
	if me.Code != http.StatusOK {
		t.Fatalf("GET /me after role change = %d %s", me.Code, me.Body.String())
	}

	body = decodeBody[meResponse](t, me)
	if !hasRole(body.Roles, "role:admin") || hasRole(body.Roles, "role:editor") {
		t.Fatalf("me roles after role change = %v, want admin without editor", body.Roles)
	}
}

func TestProvider_authBasicGuardWithCustomProviderEnrichesRoles(t *testing.T) {
	clearEnv(t)
	t.Setenv(authprovider.EnvGuard, authprovider.GuardBasic)
	t.Setenv(authprovider.EnvBasicAllowPlainHTTP, "true")

	ctx := context.Background()
	conn := openSQLite(t)
	kernel := hex.New()

	rbacP := &rbacprovider.Provider{}
	fake := newFakeProvider()
	authP := &authprovider.Provider[testUser]{
		UserProvider:     fake,
		PasswordProvider: fake,
	}

	if err := kernel.Register(
		configProvider(authprovider.Configs(), rbacprovider.Configs()),
		&dbProvider{db: conn},
		rbacP,
		authP,
	); err != nil {
		t.Fatalf("Register: %v", err)
	}

	bootstrap(t, kernel)

	rbacServices := makeServices(t, kernel)
	if err := rbacServices.Service.AssignRole(ctx, "u-1", "role:basic"); err != nil {
		t.Fatalf("AssignRole: %v", err)
	}

	if err := rbacServices.Service.Grant(ctx, "role:basic", "widget", "publish", rbac.EffectAllow); err != nil {
		t.Fatalf("Grant: %v", err)
	}

	authServices, err := container.Make[*authprovider.Services[testUser]](kernel, authprovider.DefaultBinding)
	if err != nil {
		t.Fatalf("Make(auth): %v", err)
	}

	authorizer := newRbacAuthorizer(t)
	srv := web.New(web.Options{
		DisableLogger:    true,
		DisableRequestID: true,
		HealthPath:       "-",
		ReadyPath:        "-",
	})
	srv.Echo().GET("/me", meHandler(authorizer), authServices.Require())

	rec := request(srv, http.MethodGet, "/me", map[string]string{
		"Authorization": basicHeader("alice@example.com", "secret"),
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /me basic = %d %s", rec.Code, rec.Body.String())
	}

	body := decodeBody[meResponse](t, rec)
	if len(body.Roles) != 1 || body.Roles[0] != "role:basic" {
		t.Fatalf("basic roles = %v, want [role:basic]", body.Roles)
	}

	if !body.AuthorizeOK || !body.NamedOK || !body.ServiceInCtx || body.ArchiveOK {
		t.Fatalf("basic authorization = %+v", body)
	}

	unauthorized := request(srv, http.MethodGet, "/me", nil)
	if unauthorized.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous GET /me = %d, want 401", unauthorized.Code)
	}
}

func TestProvider_authFileGuardEnrichesRolesThroughFileMapper(t *testing.T) {
	clearEnv(t)
	t.Setenv(authprovider.EnvGuard, authprovider.GuardFile)
	t.Setenv(authprovider.EnvBasicAllowPlainHTTP, "true")
	t.Setenv(authprovider.EnvFilePath, "users.htpasswd")

	ctx := context.Background()
	conn := openSQLite(t)
	kernel := hex.New()

	rbacP := &rbacprovider.Provider{}
	authP := &authprovider.Provider[testUser]{
		FileFS: testdataSub(t, "testdata"),
		FileMapper: func(_ context.Context, username string) (*testUser, auth.Principal, error) {
			if username != "alice" {
				return nil, auth.Principal{}, auth.ErrInvalidCredentials
			}

			return &testUser{ID: "alice", Email: "alice@example.com"}, auth.NewUserPrincipal("alice", []string{"legacy-file"}, nil), nil
		},
	}

	if err := kernel.Register(
		configProvider(authprovider.Configs(), rbacprovider.Configs()),
		&dbProvider{db: conn},
		rbacP,
		authP,
	); err != nil {
		t.Fatalf("Register: %v", err)
	}

	bootstrap(t, kernel)

	rbacServices := makeServices(t, kernel)
	if err := rbacServices.Service.AssignRole(ctx, "alice", "role:file"); err != nil {
		t.Fatalf("AssignRole: %v", err)
	}

	if err := rbacServices.Service.Grant(ctx, "role:file", "widget", "publish", rbac.EffectAllow); err != nil {
		t.Fatalf("Grant: %v", err)
	}

	authServices, err := container.Make[*authprovider.Services[testUser]](kernel, authprovider.DefaultBinding)
	if err != nil {
		t.Fatalf("Make(auth): %v", err)
	}

	authorizer := newRbacAuthorizer(t)
	srv := web.New(web.Options{
		DisableLogger:    true,
		DisableRequestID: true,
		HealthPath:       "-",
		ReadyPath:        "-",
	})
	srv.Echo().GET("/me", meHandler(authorizer), authServices.Require())

	rec := request(srv, http.MethodGet, "/me", map[string]string{
		"Authorization": basicHeader("alice", "argon-secret"),
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /me file = %d %s", rec.Code, rec.Body.String())
	}

	body := decodeBody[meResponse](t, rec)
	if len(body.Roles) != 1 || body.Roles[0] != "role:file" {
		t.Fatalf("file roles = %v, want [role:file]", body.Roles)
	}

	if !body.AuthorizeOK || !body.NamedOK || !body.ServiceInCtx || body.ArchiveOK {
		t.Fatalf("file authorization = %+v", body)
	}
}

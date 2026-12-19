package authhttp_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/labstack/echo/v5"

	"github.com/jordanbrauer/hex/auth"
	"github.com/jordanbrauer/hex/auth/http"
	"github.com/jordanbrauer/hex/errors"
	"github.com/jordanbrauer/hex/web"
)

type canWidget struct {
	ID      string
	OwnerID string
}

func canPrincipalMiddleware(authorizer *auth.Authorizer) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			ctx := auth.WithAuthorizer(c.Request().Context(), authorizer)

			switch c.Request().Header.Get("X-Principal") {
			case "owner":
				ctx = auth.WithPrincipal(ctx, auth.NewUserPrincipal("u-1", []string{"editor"}, map[string]any{"tenant": "acme"}))
			case "other":
				ctx = auth.WithPrincipal(ctx, auth.NewUserPrincipal("u-2", []string{"editor"}, nil))
			case "admin":
				ctx = auth.WithPrincipal(ctx, auth.NewUserPrincipal("u-3", []string{"admin"}, nil))
			case "system":
				ctx = auth.WithPrincipal(ctx, auth.System())
			default:
				ctx = auth.WithPrincipal(ctx, auth.Anonymous())
			}

			c.SetRequest(c.Request().WithContext(ctx))

			return next(c)
		}
	}
}

func canAuthorizer(t *testing.T, policyCalls, resourceCalls *atomic.Int32) *auth.Authorizer {
	t.Helper()

	authorizer, err := auth.NewAuthorizer(
		auth.Define("reports.export", auth.AnyRole("admin")),
		auth.Define("system.health", auth.Authenticated()),
		auth.Resource[canWidget](auth.ResourceAbilities[canWidget]{
			auth.AbilityView: func(_ context.Context, principal auth.Principal, widget *canWidget) error {
				policyCalls.Add(1)

				if !principal.IsAuthenticated() {
					return auth.ErrUnauthorized
				}

				return nil
			},
			auth.AbilityUpdate: func(_ context.Context, principal auth.Principal, widget *canWidget) error {
				resourceCalls.Add(1)
				policyCalls.Add(1)

				if !principal.IsAuthenticated() {
					return auth.ErrUnauthorized
				}

				if principal.HasRole("admin") || widget.OwnerID == principal.ID {
					return nil
				}

				return errors.Forbidden("widget.secret_reason", "internal policy reason").With("secret", "hunter2")
			},
		}),
	)
	if err != nil {
		t.Fatalf("NewAuthorizer: %v", err)
	}

	return authorizer
}

type canStack struct {
	server      *web.Server
	loadCalls   atomic.Int32
	policyCalls atomic.Int32
	resourceHit atomic.Int32
	loadErr     error
}

func newCanStack(t *testing.T) *canStack {
	t.Helper()

	stack := &canStack{}

	authorizer := canAuthorizer(t, &stack.policyCalls, &stack.resourceHit)
	loader := func(c *echo.Context) (*canWidget, error) {
		stack.loadCalls.Add(1)

		if stack.loadErr != nil {
			return nil, stack.loadErr
		}

		id := c.Param("id")
		if id == "missing" {
			return nil, errors.NotFound("widget.not_found", "widget not found").With("id", id)
		}

		if id == "nil" {
			return nil, nil
		}

		owner := "u-1"
		if id == "w2" {
			owner = "u-2"
		}

		return &canWidget{ID: id, OwnerID: owner}, nil
	}

	stack.server = web.New(web.Options{
		DisableLogger:    true,
		DisableRequestID: true,
		ErrorReporter:    func(web.ErrorReport) {},
	})
	stack.server.Echo().Use(canPrincipalMiddleware(authorizer))

	stack.server.Echo().GET("/widgets/:id", func(c *echo.Context) error {
		loaded, ok := authhttp.ResourceFrom[canWidget](c.Request().Context())
		if !ok {
			return errors.Internal("test.missing_loaded", "loaded resource missing from context")
		}

		return c.String(http.StatusOK, "loaded:"+loaded.ID+":"+loaded.OwnerID)
	}, authhttp.Can(auth.AbilityView, loader))

	stack.server.Echo().PATCH("/widgets/:id", func(c *echo.Context) error {
		loaded, ok := authhttp.ResourceFrom[canWidget](c.Request().Context())
		if !ok {
			return errors.Internal("test.missing_loaded", "loaded resource missing from context")
		}

		return c.String(http.StatusOK, "updated:"+loaded.ID)
	}, authhttp.Can(auth.AbilityUpdate, loader))

	stack.server.Echo().GET("/named/export", func(c *echo.Context) error {
		return c.String(http.StatusOK, "exported")
	}, authhttp.CanNamed("reports.export"))

	stack.server.Echo().GET("/named/health", func(c *echo.Context) error {
		return c.String(http.StatusOK, "healthy")
	}, authhttp.CanNamed("system.health"))

	stack.server.Echo().GET("/require", func(c *echo.Context) error {
		return c.String(http.StatusOK, "required")
	}, authhttp.Require())

	return stack
}

func doCanRequest(server *web.Server, method, target, principal string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, target, nil)
	if principal != "" {
		req.Header.Set("X-Principal", principal)
	}

	rec := httptest.NewRecorder()
	server.Echo().ServeHTTP(rec, req)

	return rec
}

func TestCan_loaderRunsBeforeAuthorizationAndLoadedResourceIsAvailable(t *testing.T) {
	stack := newCanStack(t)

	rec := doCanRequest(stack.server, http.MethodPatch, "/widgets/w1", "owner")
	if rec.Code != http.StatusOK || rec.Body.String() != "updated:w1" {
		t.Fatalf("owner PATCH = %d %q, want 200 updated:w1", rec.Code, rec.Body.String())
	}

	if stack.loadCalls.Load() != 1 {
		t.Errorf("loader calls = %d, want 1", stack.loadCalls.Load())
	}

	if stack.resourceHit.Load() != 1 {
		t.Errorf("resource policy calls = %d, want 1", stack.resourceHit.Load())
	}
}

func TestCan_missingResourceIs404BeforeAuthorization(t *testing.T) {
	cases := []struct {
		name      string
		principal string
	}{
		{"authenticated", "owner"},
		{"anonymous", ""},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			stack := newCanStack(t)

			rec := doCanRequest(stack.server, http.MethodPatch, "/widgets/missing", tc.principal)
			if rec.Code != http.StatusNotFound {
				t.Fatalf("PATCH missing = %d, want 404: %s", rec.Code, rec.Body.String())
			}

			problem := problem(t, rec)
			if problem.Code != "widget.not_found" || problem.Kind != errors.KindNotFound {
				t.Errorf("missing problem = %q/%q, want widget.not_found/not_found", problem.Code, problem.Kind)
			}

			if stack.resourceHit.Load() != 0 {
				t.Errorf("resource policy ran on missing resource: calls = %d", stack.resourceHit.Load())
			}
		})
	}
}

func TestCan_returnsCanonical401And403WithoutPolicyLeak(t *testing.T) {
	stack := newCanStack(t)

	anonymous := doCanRequest(stack.server, http.MethodPatch, "/widgets/w1", "")
	if anonymous.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous PATCH = %d, want 401: %s", anonymous.Code, anonymous.Body.String())
	}

	anonymousProblem := problem(t, anonymous)
	if anonymousProblem.Code != errors.CodeUnauthorized || anonymousProblem.Kind != errors.KindUnauthorized {
		t.Errorf("anonymous problem = %q/%q, want unauthorized", anonymousProblem.Code, anonymousProblem.Kind)
	}

	denied := doCanRequest(stack.server, http.MethodPatch, "/widgets/w2", "owner")
	if denied.Code != http.StatusForbidden {
		t.Fatalf("non-owner PATCH = %d, want 403: %s", denied.Code, denied.Body.String())
	}

	deniedProblem := problem(t, denied)
	if deniedProblem.Code != errors.CodeForbidden || deniedProblem.Kind != errors.KindForbidden {
		t.Errorf("denied problem = %q/%q, want forbidden", deniedProblem.Code, deniedProblem.Kind)
	}

	if deniedProblem.Attrs[auth.AttrAction] != auth.AbilityUpdate ||
		deniedProblem.Attrs[auth.AttrResourceType] != "canWidget" ||
		deniedProblem.Attrs[auth.AttrResourceID] != "w2" {
		t.Errorf("denied attrs = %v, want update/canWidget/w2", deniedProblem.Attrs)
	}

	body := denied.Body.String()
	for _, leaked := range []string{"hunter2", "secret", "internal policy reason"} {
		if strings.Contains(body, leaked) {
			t.Errorf("denied body leaked %q: %s", leaked, body)
		}
	}
}

func TestCan_loaderErrorsPropagateBeforeAuthorization(t *testing.T) {
	stack := newCanStack(t)
	stack.loadErr = errors.Unavailable("store.down", "backend unavailable")

	rec := doCanRequest(stack.server, http.MethodPatch, "/widgets/w1", "owner")
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("loader error = %d, want 503: %s", rec.Code, rec.Body.String())
	}

	if problem := problem(t, rec); problem.Code != "store.down" || problem.Kind != errors.KindUnavailable {
		t.Errorf("loader problem = %q/%q", problem.Code, problem.Kind)
	}

	if stack.resourceHit.Load() != 0 {
		t.Errorf("policy ran after loader error: calls = %d", stack.resourceHit.Load())
	}
}

func TestCan_nilResourceNeverInvokesPolicyCallback(t *testing.T) {
	stack := newCanStack(t)

	rec := doCanRequest(stack.server, http.MethodPatch, "/widgets/nil", "owner")
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("nil resource = %d, want 400: %s", rec.Code, rec.Body.String())
	}

	if problem := problem(t, rec); problem.Code != "auth.nil_resource" || problem.Kind != errors.KindInvalidArgument {
		t.Errorf("nil resource problem = %q/%q, want auth.nil_resource/invalid_argument", problem.Code, problem.Kind)
	}

	if stack.resourceHit.Load() != 0 {
		t.Errorf("nil resource invoked policy callback: calls = %d", stack.resourceHit.Load())
	}
}

func TestCanNamed_andRequireAuthorizeStandaloneAbilitiesAndSystemPrincipal(t *testing.T) {
	stack := newCanStack(t)

	anonymous := doCanRequest(stack.server, http.MethodGet, "/named/export", "")
	if anonymous.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous named = %d, want 401", anonymous.Code)
	}

	denied := doCanRequest(stack.server, http.MethodGet, "/named/export", "owner")
	if denied.Code != http.StatusForbidden {
		t.Fatalf("editor named = %d, want 403: %s", denied.Code, denied.Body.String())
	}

	if problem := problem(t, denied); problem.Attrs[auth.AttrAction] != "reports.export" {
		t.Errorf("named denial attrs = %v, want action=reports.export", problem.Attrs)
	}

	allowed := doCanRequest(stack.server, http.MethodGet, "/named/export", "admin")
	if allowed.Code != http.StatusOK || allowed.Body.String() != "exported" {
		t.Fatalf("admin named = %d %q, want 200 exported", allowed.Code, allowed.Body.String())
	}

	if missing := doCanRequest(stack.server, http.MethodGet, "/require", ""); missing.Code != http.StatusUnauthorized {
		t.Fatalf("require anonymous = %d, want 401", missing.Code)
	}

	if system := doCanRequest(stack.server, http.MethodGet, "/require", "system"); system.Code != http.StatusOK {
		t.Fatalf("require system = %d, want 200", system.Code)
	}

	if system := doCanRequest(stack.server, http.MethodGet, "/named/health", "system"); system.Code != http.StatusOK {
		t.Fatalf("system named health = %d, want 200", system.Code)
	}

	if system := doCanRequest(stack.server, http.MethodGet, "/widgets/w1", "system"); system.Code != http.StatusOK {
		t.Fatalf("system resource view = %d, want 200", system.Code)
	}
}

func TestCan_missingNamedAbilityDefaultDenies(t *testing.T) {
	authorizer, err := auth.NewAuthorizer()
	if err != nil {
		t.Fatalf("NewAuthorizer: %v", err)
	}

	server := web.New(web.Options{
		DisableLogger:    true,
		DisableRequestID: true,
		ErrorReporter:    func(web.ErrorReport) {},
	})
	server.Echo().Use(canPrincipalMiddleware(authorizer))
	server.Echo().GET("/missing", func(c *echo.Context) error {
		return c.String(http.StatusOK, "unreachable")
	}, authhttp.CanNamed("reports.missing"))

	anonymous := doCanRequest(server, http.MethodGet, "/missing", "")
	if anonymous.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous missing named = %d, want 401", anonymous.Code)
	}

	authenticated := doCanRequest(server, http.MethodGet, "/missing", "admin")
	if authenticated.Code != http.StatusForbidden {
		t.Fatalf("authenticated missing named = %d, want 403", authenticated.Code)
	}

	if problem := problem(t, authenticated); problem.Attrs[auth.AttrAction] != "reports.missing" {
		t.Errorf("missing named attrs = %v, want action=reports.missing", problem.Attrs)
	}
}

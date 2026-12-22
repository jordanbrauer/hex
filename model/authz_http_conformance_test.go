package model_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/labstack/echo/v5"

	"github.com/jordanbrauer/hex/auth"
	"github.com/jordanbrauer/hex/auth/http"
	"github.com/jordanbrauer/hex/errors"
	"github.com/jordanbrauer/hex/model"
	"github.com/jordanbrauer/hex/model/authz"
	"github.com/jordanbrauer/hex/web"
)

type OwnedWidget struct {
	ID      string `model:"primary" httpx:"id" lua:"id" cli:"id"`
	Name    string `httpx:"name" lua:"name" cli:"name" validate:"required"`
	OwnerID string `httpx:"owner_id" lua:"owner_id" cli:"owner_id"`
	Tenant  string `httpx:"tenant" lua:"tenant" cli:"tenant"`
}

type ownedPublishInput struct {
	ID string `httpx:"id" lua:"id" cli:"id" validate:"required"`
}

type ownedPublishOutput struct {
	ID string `httpx:"id" lua:"id" cli:"id"`
}

func ownedPublishOption() model.Option {
	return model.WithAction(model.ActionSpec[ownedPublishInput, ownedPublishOutput]{
		Name: "publish",
		Handler: func(_ context.Context, input ownedPublishInput) (ownedPublishOutput, error) {
			return ownedPublishOutput(input), nil
		},
	})
}

type ownedWidgetRepo struct {
	mu          sync.Mutex
	records     map[string]OwnedWidget
	getCalls    int
	updateCalls int
	deleteCalls int
	createCalls int
	getErr      error
}

var _ model.CRUDRepository[OwnedWidget, string] = (*ownedWidgetRepo)(nil)

func newOwnedWidgetRepo() *ownedWidgetRepo {
	return &ownedWidgetRepo{records: make(map[string]OwnedWidget)}
}

func (r *ownedWidgetRepo) Query(ctx context.Context) model.Query[OwnedWidget] {
	return newDelegatingQuery(ctx, r.List, func(ctx context.Context, id any) (OwnedWidget, error) {
		text, _ := id.(string)
		return r.Get(ctx, text)
	})
}

func (r *ownedWidgetRepo) List(_ context.Context, _ fixtureListQuery) ([]OwnedWidget, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	out := make([]OwnedWidget, 0, len(r.records))
	for _, record := range r.records {
		out = append(out, record)
	}

	return out, nil
}

func (r *ownedWidgetRepo) Get(_ context.Context, id string) (OwnedWidget, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.getCalls++
	if r.getErr != nil {
		return OwnedWidget{}, r.getErr
	}

	record, ok := r.records[id]
	if !ok {
		return OwnedWidget{}, errors.NotFound("owned_widget.not_found", "owned widget not found").With("id", id)
	}

	return record, nil
}

func (r *ownedWidgetRepo) Create(_ context.Context, input OwnedWidget) (OwnedWidget, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.createCalls++
	r.records[input.ID] = input

	return input, nil
}

func (r *ownedWidgetRepo) Update(_ context.Context, id string, input OwnedWidget) (OwnedWidget, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.updateCalls++
	input.ID = id
	r.records[id] = input

	return input, nil
}

func (r *ownedWidgetRepo) Delete(_ context.Context, id string) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.deleteCalls++
	delete(r.records, id)

	return nil
}

func (r *ownedWidgetRepo) counts() (get, create, update, deleted int) {
	r.mu.Lock()
	defer r.mu.Unlock()

	return r.getCalls, r.createCalls, r.updateCalls, r.deleteCalls
}

type ownedCounters struct {
	view    atomic.Int32
	update  atomic.Int32
	delete  atomic.Int32
	publish atomic.Int32
}

//nolint:gocognit // inline ownership policy matrix for the HTTP conformance fixture.
func ownedAuthorizer(t *testing.T, counters *ownedCounters) *auth.Authorizer {
	t.Helper()

	authenticated := func(principal auth.Principal) error {
		if !principal.IsAuthenticated() {
			return auth.ErrUnauthorized
		}

		return nil
	}

	authorizer, err := auth.NewAuthorizer(
		auth.Define("reports.export", auth.AnyRole("admin")),
		auth.Define("system.health", auth.Authenticated()),
		auth.Collection[OwnedWidget](auth.CollectionAbilities[OwnedWidget]{
			auth.AbilityViewAny: auth.Authenticated(),
			auth.AbilityCreate:  auth.AnyRole("admin"),
		}),
		auth.Resource[OwnedWidget](auth.ResourceAbilities[OwnedWidget]{
			auth.AbilityView: func(_ context.Context, principal auth.Principal, widget *OwnedWidget) error {
				counters.view.Add(1)
				if err := authenticated(principal); err != nil {
					return err
				}

				if principal.IsSystem() || principal.HasRole("admin") {
					return nil
				}

				if tenant, _ := principal.Attribute("tenant"); tenant == widget.Tenant {
					return nil
				}

				return errors.Forbidden("owned.secret", "internal policy reason").With("secret", "hunter2")
			},
			auth.AbilityUpdate: func(_ context.Context, principal auth.Principal, widget *OwnedWidget) error {
				counters.update.Add(1)
				if err := authenticated(principal); err != nil {
					return err
				}

				if principal.HasRole("admin") || widget.OwnerID == principal.ID {
					return nil
				}

				return errors.Forbidden("owned.secret", "internal policy reason").With("secret", "hunter2")
			},
			auth.AbilityDelete: func(_ context.Context, principal auth.Principal, _ *OwnedWidget) error {
				counters.delete.Add(1)
				if err := authenticated(principal); err != nil {
					return err
				}

				if principal.HasRole("admin") {
					return nil
				}

				return errors.Forbidden("owned.secret", "internal policy reason").With("secret", "hunter2")
			},
			"publish": func(_ context.Context, principal auth.Principal, widget *OwnedWidget) error {
				counters.publish.Add(1)
				if err := authenticated(principal); err != nil {
					return err
				}

				if principal.HasRole("admin") || widget.OwnerID == principal.ID {
					return nil
				}

				return errors.Forbidden("owned.secret", "internal policy reason").With("secret", "hunter2")
			},
		}),
	)
	if err != nil {
		t.Fatalf("NewAuthorizer: %v", err)
	}

	return authorizer
}

type ownedStack struct {
	server   *web.Server
	repo     *ownedWidgetRepo
	counters *ownedCounters
	loads    atomic.Int32
	reports  []web.ErrorReport
}

func ownedPrincipalFromHeader(header string) auth.Principal {
	switch header {
	case "owner":
		return auth.NewUserPrincipal("u-1", []string{"member"}, map[string]any{"tenant": "acme"})
	case "other":
		return auth.NewUserPrincipal("u-2", []string{"member"}, map[string]any{"tenant": "acme"})
	case "admin":
		return auth.NewUserPrincipal("u-3", []string{"admin"}, map[string]any{"tenant": "acme"})
	case "system":
		return auth.System()
	default:
		return auth.Anonymous()
	}
}

//nolint:funlen // builds the shared test route matrix.
func newOwnedStack(t *testing.T) *ownedStack {
	t.Helper()

	stack := &ownedStack{
		repo:     newOwnedWidgetRepo(),
		counters: &ownedCounters{},
	}

	stack.repo.records["w1"] = OwnedWidget{ID: "w1", Name: "Sprocket", OwnerID: "u-1", Tenant: "acme"}
	stack.repo.records["w2"] = OwnedWidget{ID: "w2", Name: "Gear", OwnerID: "u-2", Tenant: "acme"}

	authorizer := ownedAuthorizer(t, stack.counters)

	policy, err := modelauthz.NewPolicy[OwnedWidget](authorizer)
	if err != nil {
		t.Fatalf("NewPolicy: %v", err)
	}

	catalog, err := model.NewCatalog(model.Define[OwnedWidget](
		model.WithRepository(stack.repo),
		model.WithCollection("owned_widgets"),
		model.WithPolicy(policy),
		ownedPublishOption(),
	))
	if err != nil {
		t.Fatalf("NewCatalog: %v", err)
	}

	dispatcher, err := model.NewDispatcher(catalog)
	if err != nil {
		t.Fatalf("NewDispatcher: %v", err)
	}

	stack.server = web.New(web.Options{
		DisableLogger:    true,
		DisableRequestID: true,
		ErrorReporter: func(report web.ErrorReport) {
			stack.reports = append(stack.reports, report)
		},
	})

	stack.server.Echo().Use(func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			principal := ownedPrincipalFromHeader(c.Request().Header.Get("X-Principal"))
			ctx := auth.WithPrincipal(c.Request().Context(), principal)
			ctx = auth.WithAuthorizer(ctx, authorizer)
			c.SetRequest(c.Request().WithContext(ctx))

			return next(c)
		}
	})

	loader := func(c *echo.Context) (*OwnedWidget, error) {
		stack.loads.Add(1)

		return stack.getOwned(c.Request().Context(), c.Param("id"))
	}

	stack.server.Echo().GET("/owned/:id", func(c *echo.Context) error {
		loaded, ok := authhttp.ResourceFrom[OwnedWidget](c.Request().Context())
		if !ok {
			return errors.Internal("owned.missing_loaded", "loaded resource missing")
		}

		return c.JSON(http.StatusOK, map[string]any{"id": loaded.ID, "owner_id": loaded.OwnerID})
	}, authhttp.Can(auth.AbilityView, loader))

	stack.server.Echo().PATCH("/owned/:id", func(c *echo.Context) error {
		loaded, ok := authhttp.ResourceFrom[OwnedWidget](c.Request().Context())
		if !ok {
			return errors.Internal("owned.missing_loaded", "loaded resource missing")
		}

		output, err := model.InvokeAs[OwnedWidget](c.Request().Context(), dispatcher, model.Invocation{
			Model:  "OwnedWidget",
			Action: model.ActionUpdate,
			Input: OwnedWidget{
				ID:      loaded.ID,
				Name:    "Updated",
				OwnerID: loaded.OwnerID,
				Tenant:  loaded.Tenant,
			},
		})
		if err != nil {
			return err
		}

		return c.JSON(http.StatusOK, map[string]any{"id": output.ID, "name": output.Name})
	}, authhttp.Can(auth.AbilityUpdate, loader))

	stack.server.Echo().POST("/owned/:id/publish", func(c *echo.Context) error {
		loaded, ok := authhttp.ResourceFrom[OwnedWidget](c.Request().Context())
		if !ok {
			return errors.Internal("owned.missing_loaded", "loaded resource missing")
		}

		output, err := model.InvokeAs[ownedPublishOutput](c.Request().Context(), dispatcher, model.Invocation{
			Model:  "OwnedWidget",
			Action: "publish",
			Input:  ownedPublishInput{ID: loaded.ID},
		})
		if err != nil {
			return err
		}

		return c.JSON(http.StatusOK, map[string]any{"id": output.ID})
	}, authhttp.Can("publish", loader))

	stack.server.Echo().DELETE("/owned/:id", func(c *echo.Context) error {
		loaded, ok := authhttp.ResourceFrom[OwnedWidget](c.Request().Context())
		if !ok {
			return errors.Internal("owned.missing_loaded", "loaded resource missing")
		}

		if _, err := model.InvokeAs[struct{}](c.Request().Context(), dispatcher, model.Invocation{
			Model:  "OwnedWidget",
			Action: model.ActionDestroy,
			Input:  loaded.ID,
		}); err != nil {
			return err
		}

		return c.NoContent(http.StatusNoContent)
	}, authhttp.Can(auth.AbilityDelete, loader))

	stack.server.Echo().GET("/reports/export", func(c *echo.Context) error {
		return c.String(http.StatusOK, "exported")
	}, authhttp.CanNamed("reports.export"))

	stack.server.Echo().GET("/system/health", func(c *echo.Context) error {
		return c.String(http.StatusOK, "healthy")
	}, authhttp.CanNamed("system.health"))

	return stack
}

func (s *ownedStack) getOwned(ctx context.Context, id string) (*OwnedWidget, error) {
	record, err := s.repo.Get(ctx, id)
	if err != nil {
		return nil, err
	}

	return &record, nil
}

func (s *ownedStack) request(method, target, principal string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, target, nil)
	if principal != "" {
		req.Header.Set("X-Principal", principal)
	}

	rec := httptest.NewRecorder()
	s.server.Echo().ServeHTTP(rec, req)

	return rec
}

func decodeOwnedProblem(t *testing.T, rec *httptest.ResponseRecorder) web.Problem {
	t.Helper()

	var problem web.Problem
	if err := json.Unmarshal(rec.Body.Bytes(), &problem); err != nil {
		t.Fatalf("decode problem (%d): %v\n%s", rec.Code, err, rec.Body.String())
	}

	return problem
}

//nolint:gocognit // end-to-end ordering assertions form one scenario sequence.
func TestAuthz_HTTPResourceRoutesLoadBefore403WithoutDoubleCheck(t *testing.T) {
	stack := newOwnedStack(t)

	missing := stack.request(http.MethodPatch, "/owned/missing", "owner")
	if missing.Code != http.StatusNotFound {
		t.Fatalf("PATCH missing = %d, want 404: %s", missing.Code, missing.Body.String())
	}

	if problem := decodeOwnedProblem(t, missing); problem.Code != "owned_widget.not_found" || problem.Kind != errors.KindNotFound {
		t.Errorf("missing problem = %q/%q", problem.Code, problem.Kind)
	}

	if stack.counters.update.Load() != 0 {
		t.Errorf("update policy ran for missing resource: calls=%d", stack.counters.update.Load())
	}

	anonymousMissing := stack.request(http.MethodPatch, "/owned/missing", "")
	if anonymousMissing.Code != http.StatusNotFound {
		t.Fatalf("anonymous PATCH missing = %d, want 404 before 401", anonymousMissing.Code)
	}

	stack.repo.records["w1"] = OwnedWidget{ID: "w1", Name: "Sprocket", OwnerID: "u-1", Tenant: "acme"}
	stack.repo.records["w2"] = OwnedWidget{ID: "w2", Name: "Gear", OwnerID: "u-2", Tenant: "acme"}

	anonymous := stack.request(http.MethodPatch, "/owned/w1", "")
	if anonymous.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous PATCH = %d, want 401: %s", anonymous.Code, anonymous.Body.String())
	}

	if problem := decodeOwnedProblem(t, anonymous); problem.Code != errors.CodeUnauthorized || problem.Kind != errors.KindUnauthorized {
		t.Errorf("anonymous problem = %q/%q, want unauthorized", problem.Code, problem.Kind)
	}

	beforeUpdate := stack.repo.updateCalls

	denied := stack.request(http.MethodPatch, "/owned/w2", "owner")
	if denied.Code != http.StatusForbidden {
		t.Fatalf("non-owner PATCH = %d, want 403: %s", denied.Code, denied.Body.String())
	}

	deniedProblem := decodeOwnedProblem(t, denied)
	if deniedProblem.Code != errors.CodeForbidden || deniedProblem.Kind != errors.KindForbidden {
		t.Errorf("denied problem = %q/%q, want forbidden", deniedProblem.Code, deniedProblem.Kind)
	}

	if deniedProblem.Attrs[auth.AttrAction] != auth.AbilityUpdate ||
		deniedProblem.Attrs[auth.AttrResourceType] != "OwnedWidget" ||
		deniedProblem.Attrs[auth.AttrResourceID] != "w2" {
		t.Errorf("denied attrs = %v, want update/OwnedWidget/w2", deniedProblem.Attrs)
	}

	body := denied.Body.String()
	for _, leaked := range []string{"hunter2", "internal policy reason", "secret"} {
		if strings.Contains(body, leaked) {
			t.Errorf("denied response leaked %q: %s", leaked, body)
		}
	}

	if stack.repo.updateCalls != beforeUpdate {
		t.Errorf("non-owner update persisted: update calls %d -> %d", beforeUpdate, stack.repo.updateCalls)
	}

	if stack.counters.update.Load() != 2 {
		t.Errorf("update policy calls after anonymous+denied = %d, want 2 (route guard only)", stack.counters.update.Load())
	}

	if len(stack.reports) == 0 {
		t.Fatal("denied request produced no web error report")
	}

	lastReport := stack.reports[len(stack.reports)-1]
	if lastReport.Envelope.Code != errors.CodeForbidden || lastReport.Envelope.Attrs[auth.AttrAction] != auth.AbilityUpdate {
		t.Errorf("denied report = %+v", lastReport.Envelope)
	}

	allowed := stack.request(http.MethodPatch, "/owned/w1", "owner")
	if allowed.Code != http.StatusOK {
		t.Fatalf("owner PATCH = %d, want 200: %s", allowed.Code, allowed.Body.String())
	}

	if stack.counters.update.Load() != 3 {
		t.Errorf("update policy calls after allowed = %d, want 3 (no dispatcher double-check)", stack.counters.update.Load())
	}

	if stack.repo.updateCalls != beforeUpdate+1 {
		t.Errorf("owner update calls = %d, want %d", stack.repo.updateCalls, beforeUpdate+1)
	}
}

func TestAuthz_HTTPCustomAndDeleteResourceAbilities(t *testing.T) {
	stack := newOwnedStack(t)

	allowed := stack.request(http.MethodPost, "/owned/w1/publish", "owner")
	if allowed.Code != http.StatusOK || !strings.Contains(allowed.Body.String(), `"id":"w1"`) {
		t.Fatalf("owner publish = %d %s, want 200 id=w1", allowed.Code, allowed.Body.String())
	}

	if stack.counters.publish.Load() != 1 {
		t.Errorf("publish policy calls = %d, want 1", stack.counters.publish.Load())
	}

	denied := stack.request(http.MethodPost, "/owned/w2/publish", "owner")
	if denied.Code != http.StatusForbidden {
		t.Fatalf("non-owner publish = %d, want 403: %s", denied.Code, denied.Body.String())
	}

	problem := decodeOwnedProblem(t, denied)
	if problem.Attrs[auth.AttrAction] != "publish" ||
		problem.Attrs[auth.AttrResourceType] != "OwnedWidget" ||
		problem.Attrs[auth.AttrResourceID] != "w2" {
		t.Errorf("publish denial attrs = %v, want publish/OwnedWidget/w2", problem.Attrs)
	}

	missing := stack.request(http.MethodPost, "/owned/missing/publish", "owner")
	if missing.Code != http.StatusNotFound {
		t.Fatalf("missing publish = %d, want 404 before 403", missing.Code)
	}

	deleteDenied := stack.request(http.MethodDelete, "/owned/w1", "owner")
	if deleteDenied.Code != http.StatusForbidden {
		t.Fatalf("owner delete = %d, want 403: %s", deleteDenied.Code, deleteDenied.Body.String())
	}

	if problem := decodeOwnedProblem(t, deleteDenied); problem.Attrs[auth.AttrAction] != auth.AbilityDelete {
		t.Errorf("delete denial attrs = %v, want action=delete", problem.Attrs)
	}

	if stack.repo.deleteCalls != 0 {
		t.Errorf("denied delete persisted: calls=%d", stack.repo.deleteCalls)
	}

	deleteAllowed := stack.request(http.MethodDelete, "/owned/w1", "admin")
	if deleteAllowed.Code != http.StatusNoContent {
		t.Fatalf("admin delete = %d, want 204: %s", deleteAllowed.Code, deleteAllowed.Body.String())
	}

	if stack.repo.deleteCalls != 1 {
		t.Errorf("admin delete repository calls = %d, want 1", stack.repo.deleteCalls)
	}
}

func TestAuthz_HTTPNamedStandaloneAndSystemAbilities(t *testing.T) {
	stack := newOwnedStack(t)

	anonymous := stack.request(http.MethodGet, "/reports/export", "")
	if anonymous.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous export = %d, want 401", anonymous.Code)
	}

	denied := stack.request(http.MethodGet, "/reports/export", "owner")
	if denied.Code != http.StatusForbidden {
		t.Fatalf("member export = %d, want 403: %s", denied.Code, denied.Body.String())
	}

	if problem := decodeOwnedProblem(t, denied); problem.Attrs[auth.AttrAction] != "reports.export" {
		t.Errorf("export denial attrs = %v, want action=reports.export", problem.Attrs)
	}

	allowed := stack.request(http.MethodGet, "/reports/export", "admin")
	if allowed.Code != http.StatusOK || allowed.Body.String() != "exported" {
		t.Fatalf("admin export = %d %q, want 200 exported", allowed.Code, allowed.Body.String())
	}

	if system := stack.request(http.MethodGet, "/reports/export", "system"); system.Code != http.StatusForbidden {
		t.Fatalf("system export = %d, want 403 (missing admin role)", system.Code)
	}

	if system := stack.request(http.MethodGet, "/system/health", "system"); system.Code != http.StatusOK {
		t.Fatalf("system health = %d, want 200", system.Code)
	}

	if health := stack.request(http.MethodGet, "/system/health", ""); health.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous health = %d, want 401", health.Code)
	}

	if system := stack.request(http.MethodGet, "/owned/w1", "system"); system.Code != http.StatusOK {
		t.Fatalf("system view = %d, want 200: %s", system.Code, system.Body.String())
	}

	if stack.loads.Load() == 0 {
		t.Error("resource loader was never called")
	}

	if got := stack.counters.view.Load(); got != 1 {
		t.Errorf("view policy calls = %d, want 1", got)
	}

	// Named abilities never touch a resource loader.
	stack.loads.Store(0)
	_ = stack.request(http.MethodGet, "/reports/export", "admin")
	_ = stack.request(http.MethodGet, "/system/health", "system")

	if stack.loads.Load() != 0 {
		t.Errorf("named ability routes invoked resource loader %d times, want 0", stack.loads.Load())
	}
}

func TestAuthz_HTTPLoaderBackendErrorPrecedesAuthorization(t *testing.T) {
	stack := newOwnedStack(t)
	stack.repo.getErr = errors.Unavailable("store.unavailable", "backend unavailable")

	rec := stack.request(http.MethodGet, "/owned/w1", "")
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("loader backend error = %d, want 503: %s", rec.Code, rec.Body.String())
	}

	problem := decodeOwnedProblem(t, rec)
	if problem.Code != "store.unavailable" || problem.Kind != errors.KindUnavailable {
		t.Errorf("backend problem = %q/%q, want store.unavailable/unavailable", problem.Code, problem.Kind)
	}

	if stack.counters.view.Load() != 0 {
		t.Errorf("view policy ran after loader error: calls=%d", stack.counters.view.Load())
	}
}

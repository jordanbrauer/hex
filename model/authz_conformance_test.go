package model_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/labstack/echo/v5"
	"github.com/mark3labs/mcp-go/client"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/spf13/cobra"

	"github.com/jordanbrauer/hex/auth"
	"github.com/jordanbrauer/hex/auth/rbac"
	"github.com/jordanbrauer/hex/errors"
	"github.com/jordanbrauer/hex/lua"
	hexmcp "github.com/jordanbrauer/hex/mcp"
	"github.com/jordanbrauer/hex/model"
	"github.com/jordanbrauer/hex/model/authz"
	"github.com/jordanbrauer/hex/model/cli"
	"github.com/jordanbrauer/hex/model/http"
	"github.com/jordanbrauer/hex/model/lua"
	"github.com/jordanbrauer/hex/model/mcp"
	"github.com/jordanbrauer/hex/policy"
	"github.com/jordanbrauer/hex/web"
)

type authzPublishInput struct {
	ID string `httpx:"id" lua:"id" cli:"id" validate:"required"`
}

type authzPublishOutput struct {
	ID string `httpx:"id" lua:"id" cli:"id"`
}

func authzPublishOption() model.Option {
	return model.WithAction(model.ActionSpec[authzPublishInput, authzPublishOutput]{
		Name: "publish",
		Handler: func(_ context.Context, input authzPublishInput) (authzPublishOutput, error) {
			return authzPublishOutput(input), nil
		},
	})
}

func authzCreatePolicy(_ context.Context, principal auth.Principal) error {
	if !principal.IsAuthenticated() {
		return auth.ErrUnauthorized
	}

	if principal.IsSystem() {
		return nil
	}

	if !principal.HasRole("admin") {
		return auth.ErrForbidden
	}

	if tenant, _ := principal.Attribute("tenant"); tenant != "acme" {
		return errors.Forbidden("tenant.secret", "internal policy reason").With("secret", "hunter2")
	}

	return nil
}

func authzAuthorizer(t *testing.T, includeCreate bool) *auth.Authorizer {
	t.Helper()

	options := []auth.Option{
		auth.Collection[ConformanceWidget](auth.CollectionAbilities[ConformanceWidget]{
			auth.AbilityViewAny: auth.Authenticated(),
		}),
	}

	if includeCreate {
		options = append(options, auth.Collection[ConformanceWidget](auth.CollectionAbilities[ConformanceWidget]{
			auth.AbilityCreate: authzCreatePolicy,
		}))
	}

	authorizer, err := auth.NewAuthorizer(options...)
	if err != nil {
		t.Fatalf("NewAuthorizer: %v", err)
	}

	return authorizer
}

// rbacAuthzAuthorizer builds an Option A authorizer whose collection policy
// delegates to an RBAC Service. The viewer principal is granted list but has
// both allow and deny publish grants; deny wins, and none of the role, subject,
// effect, or policy-row data may leak through projection error envelopes.
func rbacAuthzAuthorizer(t *testing.T) (*auth.Authorizer, func(context.Context) context.Context) {
	t.Helper()

	enforcer, err := rbac.NewEnforcer(policy.NewMemoryAdapter())
	if err != nil {
		t.Fatalf("rbac.NewEnforcer: %v", err)
	}

	service, err := rbac.New(enforcer)
	if err != nil {
		t.Fatalf("rbac.New: %v", err)
	}

	ctx := context.Background()
	if err := service.AssignRole(ctx, "u-viewer", "role:classified-admin"); err != nil {
		t.Fatalf("AssignRole: %v", err)
	}

	if err := service.Grant(ctx, "role:classified-admin", "widget", "list", rbac.EffectAllow); err != nil {
		t.Fatalf("Grant list: %v", err)
	}

	if err := service.Grant(ctx, "role:classified-admin", "widget", "publish", rbac.EffectAllow); err != nil {
		t.Fatalf("Grant publish allow: %v", err)
	}

	if err := service.Grant(ctx, "role:classified-admin", "widget", "publish", rbac.EffectDeny); err != nil {
		t.Fatalf("Grant publish deny: %v", err)
	}

	authorizer, err := auth.NewAuthorizer(
		auth.Collection[ConformanceWidget](auth.CollectionAbilities[ConformanceWidget]{
			auth.AbilityViewAny: auth.Authenticated(),
			auth.AbilityCreate:  rbac.Collection("widget", "publish"),
		}),
	)
	if err != nil {
		t.Fatalf("NewAuthorizer: %v", err)
	}

	install := func(ctx context.Context) context.Context {
		return rbac.WithService(ctx, service)
	}

	return authorizer, install
}

func authzScenarioAuthorizer(t *testing.T, scenario authzScenario) (*auth.Authorizer, func(context.Context) context.Context) {
	t.Helper()

	if scenario.rbac {
		return rbacAuthzAuthorizer(t)
	}

	return authzAuthorizer(t, scenario.includeCreate), func(ctx context.Context) context.Context { return ctx }
}

func authzContext(principal auth.Principal, authorizer *auth.Authorizer) context.Context {
	ctx := auth.WithPrincipal(context.Background(), principal)
	if authorizer != nil {
		ctx = auth.WithAuthorizer(ctx, authorizer)
	}

	return ctx
}

func authzPrincipal(kind string) auth.Principal {
	switch kind {
	case "admin_acme":
		return auth.NewUserPrincipal("u-admin", []string{"admin"}, map[string]any{"tenant": "acme"})
	case "admin_other":
		return auth.NewUserPrincipal("u-admin", []string{"admin"}, map[string]any{"tenant": "other"})
	case "viewer_acme":
		return auth.NewUserPrincipal("u-viewer", []string{"viewer"}, map[string]any{"tenant": "acme"})
	case "system":
		return auth.System()
	default:
		return auth.Anonymous()
	}
}

type authzScenario struct {
	name          string
	action        string
	principal     string
	includeCreate bool
	rbac          bool
	noLeak        []string
	wantSuccess   bool
	wantStatus    int
	wantCode      errors.Code
	wantKind      errors.Kind
	wantAttrs     map[string]any
	wantCreate    int
	wantList      int
	wantBegins    int
}

func authzConformanceScenarios() []authzScenario {
	return []authzScenario{
		{
			name:          "allow_store",
			action:        "store",
			principal:     "admin_acme",
			includeCreate: true,
			wantSuccess:   true,
			wantStatus:    http.StatusCreated,
			wantCreate:    1,
			wantBegins:    1,
		},
		{
			name:          "deny_role_store",
			action:        "store",
			principal:     "viewer_acme",
			includeCreate: true,
			wantStatus:    http.StatusForbidden,
			wantCode:      errors.CodeForbidden,
			wantKind:      errors.KindForbidden,
			wantAttrs:     map[string]any{auth.AttrAction: auth.AbilityCreate},
		},
		{
			name:          "deny_tenant_store",
			action:        "store",
			principal:     "admin_other",
			includeCreate: true,
			wantStatus:    http.StatusForbidden,
			wantCode:      errors.CodeForbidden,
			wantKind:      errors.KindForbidden,
			wantAttrs:     map[string]any{auth.AttrAction: auth.AbilityCreate},
		},
		{
			name:          "default_deny_missing_ability_store",
			action:        "store",
			principal:     "admin_acme",
			includeCreate: false,
			wantStatus:    http.StatusForbidden,
			wantCode:      errors.CodeForbidden,
			wantKind:      errors.KindForbidden,
			wantAttrs:     map[string]any{auth.AttrAction: auth.AbilityCreate},
		},
		{
			name:          "anonymous_store",
			action:        "store",
			principal:     "anonymous",
			includeCreate: true,
			wantStatus:    http.StatusUnauthorized,
			wantCode:      errors.CodeUnauthorized,
			wantKind:      errors.KindUnauthorized,
		},
		{
			name:          "system_store",
			action:        "store",
			principal:     "system",
			includeCreate: true,
			wantSuccess:   true,
			wantStatus:    http.StatusCreated,
			wantCreate:    1,
			wantBegins:    1,
		},
		{
			name:          "allow_index",
			action:        "index",
			principal:     "admin_acme",
			includeCreate: true,
			wantSuccess:   true,
			wantStatus:    http.StatusOK,
			wantList:      1,
		},
		{
			name:          "rbac_deny_store",
			action:        "store",
			principal:     "viewer_acme",
			includeCreate: true,
			rbac:          true,
			noLeak:        []string{"role:classified-admin", "u-viewer", "authz_rules", "publish", "effect"},
			wantStatus:    http.StatusForbidden,
			wantCode:      errors.CodeForbidden,
			wantKind:      errors.KindForbidden,
			wantAttrs:     map[string]any{auth.AttrAction: auth.AbilityCreate},
		},
	}
}

type authzResult struct {
	success   bool
	status    int
	code      errors.Code
	kind      errors.Kind
	message   string
	fields    []errors.FieldError
	attrs     map[string]any
	details   map[string]any
	retryable bool
	model     string
	action    string
}

func authzResultFromError(err error) authzResult {
	envelope := errors.EnvelopeOf(err)

	result := authzResult{
		code:      envelope.Code,
		kind:      envelope.Kind,
		message:   envelope.Message,
		fields:    envelope.Fields,
		attrs:     envelope.Attrs,
		details:   envelope.Details,
		retryable: envelope.Retryable,
	}

	var carrier interface {
		Model() string
		Action() string
	}
	if errors.As(err, &carrier) {
		result.model = carrier.Model()
		result.action = carrier.Action()
	}

	return result
}

type authzSurface struct {
	name    string
	observe func(*testing.T, authzScenario) authzResult
}

func authzSurfaces() []authzSurface {
	return []authzSurface{
		{"http", observeAuthzHTTP},
		{"lua", observeAuthzLua},
		{"mcp", observeAuthzMCP},
		{"cli", observeAuthzCLI},
		{"dispatcher", observeAuthzDispatcher},
	}
}

func newAuthzConformanceCatalog(
	t *testing.T,
	authorizer *auth.Authorizer,
) (*model.Catalog, *conformanceRepo) {
	t.Helper()

	policy, err := modelauthz.NewPolicy[ConformanceWidget](authorizer)
	if err != nil {
		t.Fatalf("NewPolicy: %v", err)
	}

	return newConformanceCatalog(t, func(*conformanceRepo) []model.Option {
		return []model.Option{
			model.WithPolicy(policy),
			authzPublishOption(),
		}
	})
}

func TestConformance_authzCollectionActionsAcrossProjections(t *testing.T) {
	for _, scenario := range authzConformanceScenarios() {
		t.Run(scenario.name, func(t *testing.T) {
			for _, surface := range authzSurfaces() {
				t.Run(surface.name, func(t *testing.T) {
					result := surface.observe(t, scenario)
					assertAuthzScenario(t, surface.name, scenario, result)
				})
			}
		})
	}
}

func assertAuthzScenario(t *testing.T, surface string, scenario authzScenario, result authzResult) {
	t.Helper()

	if scenario.wantSuccess {
		if !result.success {
			t.Fatalf("%s: expected success, got error %q/%q: %s", surface, result.code, result.kind, result.message)
		}

		if surface == "http" && result.status != scenario.wantStatus {
			t.Errorf("%s: status = %d, want %d", surface, result.status, scenario.wantStatus)
		}

		return
	}

	if result.success {
		t.Fatalf("%s: unexpected success", surface)
	}

	if result.code != scenario.wantCode || result.kind != scenario.wantKind {
		t.Errorf("%s: code/kind = %q/%q, want %q/%q", surface, result.code, result.kind, scenario.wantCode, scenario.wantKind)
	}

	if surface == "http" && result.status != scenario.wantStatus {
		t.Errorf("%s: status = %d, want %d", surface, result.status, scenario.wantStatus)
	}

	if result.model != "ConformanceWidget" || result.action != scenario.action {
		t.Errorf("%s: model/action = %q/%q, want ConformanceWidget/%s", surface, result.model, result.action, scenario.action)
	}

	if !strings.Contains(result.message, "model ConformanceWidget action "+scenario.action) {
		t.Errorf("%s: message = %q, want model/action context", surface, result.message)
	}

	if scenario.wantAttrs == nil && len(result.attrs) != 0 {
		t.Errorf("%s: attrs = %v, want none", surface, result.attrs)
	}

	if scenario.wantAttrs != nil && !reflect.DeepEqual(result.attrs, scenario.wantAttrs) {
		t.Errorf("%s: attrs = %v, want %v", surface, result.attrs, scenario.wantAttrs)
	}

	leaks := []string{"hunter2", "internal policy reason", "tenant.secret"}
	leaks = append(leaks, scenario.noLeak...)
	surfaceText := strings.Join([]string{
		result.message,
		errorString(result.attrs),
		errorString(result.details),
		errorString(result.fields),
	}, " ")

	for _, leaked := range leaks {
		if strings.Contains(surfaceText, leaked) {
			t.Errorf("%s: policy internals leaked %q: message=%q attrs=%v details=%v fields=%v", surface, leaked, result.message, result.attrs, result.details, result.fields)
		}
	}
}

func errorString(value any) string {
	data, err := json.Marshal(value)
	if err != nil {
		return ""
	}

	return string(data)
}

func assertAuthzRepoCounts(t *testing.T, surface string, scenario authzScenario, repo *conformanceRepo) {
	t.Helper()

	if got := repo.call("Create"); got != scenario.wantCreate {
		t.Errorf("%s: Create calls = %d, want %d", surface, got, scenario.wantCreate)
	}

	if got := repo.call("List"); got != scenario.wantList {
		t.Errorf("%s: List calls = %d, want %d", surface, got, scenario.wantList)
	}

	begins, _, _, _ := repo.counts()
	if begins != scenario.wantBegins {
		t.Errorf("%s: transaction begins = %d, want %d", surface, begins, scenario.wantBegins)
	}
}

func observeAuthzHTTP(t *testing.T, scenario authzScenario) authzResult {
	t.Helper()

	authorizer, install := authzScenarioAuthorizer(t, scenario)
	catalog, repo := newAuthzConformanceCatalog(t, authorizer)
	principal := authzPrincipal(scenario.principal)

	adapter, err := modelhttp.New(catalog, modelhttp.Options{})
	if err != nil {
		t.Fatalf("modelhttp.New: %v", err)
	}

	var reports []web.ErrorReport

	server := web.New(web.Options{
		DisableLogger:    true,
		DisableRequestID: true,
		ErrorReporter: func(report web.ErrorReport) {
			reports = append(reports, report)
		},
	})

	middleware := func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			req := c.Request()
			ctx := install(auth.WithPrincipal(req.Context(), principal))
			ctx = auth.WithAuthorizer(ctx, authorizer)
			c.SetRequest(req.WithContext(ctx))

			return next(c)
		}
	}

	if err := adapter.Mount(server, middleware); err != nil {
		t.Fatalf("Mount: %v", err)
	}

	method := http.MethodPost
	target := "/conformance_widgets"
	var body []byte

	if scenario.action == "index" {
		method = http.MethodGet
		target = "/conformance_widgets?limit=1"
	} else {
		body = conformanceFixture(t, "store_valid.json")
	}

	req := httptest.NewRequest(method, target, bytes.NewReader(body))
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	rec := httptest.NewRecorder()
	server.Echo().ServeHTTP(rec, req)

	if scenario.wantSuccess {
		if rec.Code != scenario.wantStatus {
			t.Fatalf("HTTP %s %s = %d, want %d: %s", method, target, rec.Code, scenario.wantStatus, rec.Body.String())
		}

		assertAuthzRepoCounts(t, "http", scenario, repo)

		return authzResult{success: true, status: rec.Code}
	}

	var problem web.Problem
	if err := json.Unmarshal(rec.Body.Bytes(), &problem); err != nil {
		t.Fatalf("decode problem+json (%d): %v\n%s", rec.Code, err, rec.Body.String())
	}

	if len(reports) != 1 {
		t.Errorf("http: error reporter calls = %d, want 1", len(reports))
	} else {
		report := reports[0]
		if report.Envelope.Code != problem.Code || report.Envelope.Kind != problem.Kind || report.Problem.Attrs[auth.AttrAction] != problem.Attrs[auth.AttrAction] {
			t.Errorf("http: report = %+v, problem = %+v", report.Envelope, problem)
		}
	}

	assertAuthzRepoCounts(t, "http", scenario, repo)

	return authzResult{
		status:    rec.Code,
		code:      problem.Code,
		kind:      problem.Kind,
		message:   problem.Detail,
		fields:    problem.Fields,
		attrs:     problem.Attrs,
		details:   problem.Details,
		retryable: problem.Retryable,
		model:     problem.Model,
		action:    problem.Action,
	}
}

func observeAuthzLua(t *testing.T, scenario authzScenario) authzResult {
	t.Helper()

	authorizer, install := authzScenarioAuthorizer(t, scenario)
	catalog, repo := newAuthzConformanceCatalog(t, authorizer)
	ctx := install(authzContext(authzPrincipal(scenario.principal), authorizer))

	adapter, err := modellua.New(catalog, modellua.Options{Context: ctx})
	if err != nil {
		t.Fatalf("modellua.New: %v", err)
	}

	module, ok := adapter.Module("ConformanceWidget")
	if !ok {
		t.Fatal("modellua adapter missing ConformanceWidget module")
	}

	env := lua.New()
	t.Cleanup(func() { _ = env.Close() })

	if err := module.Install(env); err != nil {
		t.Fatalf("Install: %v", err)
	}

	if err := env.SetGlobal("AUTHZ_ACTION", scenario.action); err != nil {
		t.Fatalf("SetGlobal action: %v", err)
	}

	if err := env.SetGlobal("AUTHZ_EXPECT_SUCCESS", scenario.wantSuccess); err != nil {
		t.Fatalf("SetGlobal expect: %v", err)
	}

	if err := env.ExecString(string(conformanceFixture(t, "authz.lua")), "authz.lua"); err != nil {
		t.Fatalf("authz.lua: %v", err)
	}

	assertAuthzRepoCounts(t, "lua", scenario, repo)

	if scenario.wantSuccess {
		return authzResult{success: true}
	}

	err = lua.ErrorFromLua(env.GetGlobal("AUTHZ_RESULT"))
	if err == nil {
		t.Fatal("lua: expected error result, got nil")
	}

	result := authzResultFromError(err)
	result.model = "ConformanceWidget"
	result.action = scenario.action

	attrs := make(map[string]any, len(result.attrs))
	for key, value := range result.attrs {
		attrs[key] = value
	}

	delete(attrs, "model")

	if actionValue, ok := attrs["action"].(string); ok {
		expectedAbility, hasExpected := scenario.wantAttrs["action"]
		if !hasExpected || expectedAbility != actionValue {
			delete(attrs, "action")
		}
	}

	result.attrs = attrs

	return result
}

func observeAuthzMCP(t *testing.T, scenario authzScenario) authzResult {
	t.Helper()

	authorizer, install := authzScenarioAuthorizer(t, scenario)
	catalog, repo := newAuthzConformanceCatalog(t, authorizer)
	ctx := install(authzContext(authzPrincipal(scenario.principal), authorizer))

	srv := hexmcp.New(hexmcp.Options{})
	adapter, err := modelmcp.New(catalog, modelmcp.Options{})
	if err != nil {
		t.Fatalf("modelmcp.New: %v", err)
	}

	if err := adapter.Mount(srv); err != nil {
		t.Fatalf("Mount: %v", err)
	}

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		srv.Handler().ServeHTTP(w, r.WithContext(ctx))
	})

	client := authzMCPClient(t, handler)
	args := map[string]any{}
	if scenario.action == "store" {
		args = conformanceFixtureMap(t, "store_valid.json")
	}

	res := callAuthzMCP(t, client, "conformance_widget_"+scenario.action, args)
	assertAuthzRepoCounts(t, "mcp", scenario, repo)

	if scenario.wantSuccess {
		if res.IsError {
			t.Fatalf("mcp: unexpected tool error: %v", res.Content)
		}

		return authzResult{success: true}
	}

	if !res.IsError || res.StructuredContent == nil {
		t.Fatalf("mcp: result IsError=%v structured=%v, want structured tool error", res.IsError, res.StructuredContent)
	}

	raw, err := json.Marshal(res.StructuredContent)
	if err != nil {
		t.Fatalf("marshal structured content: %v", err)
	}

	var payload struct {
		Code      errors.Code         `json:"code"`
		Kind      errors.Kind         `json:"kind"`
		Message   string              `json:"message"`
		Fields    []errors.FieldError `json:"fields"`
		Attrs     map[string]any      `json:"attrs"`
		Details   map[string]any      `json:"details"`
		Retryable bool                `json:"retryable"`
		Model     string              `json:"model"`
		Action    string              `json:"action"`
	}

	if err := json.Unmarshal(raw, &payload); err != nil {
		t.Fatalf("decode structured content: %v\n%s", err, raw)
	}

	return authzResult{
		code:      payload.Code,
		kind:      payload.Kind,
		message:   payload.Message,
		fields:    payload.Fields,
		attrs:     payload.Attrs,
		details:   payload.Details,
		retryable: payload.Retryable,
		model:     payload.Model,
		action:    payload.Action,
	}
}

func authzMCPClient(t *testing.T, handler http.Handler) *client.Client {
	t.Helper()

	httpSrv := httptest.NewServer(handler)
	t.Cleanup(httpSrv.Close)

	client, err := client.NewStreamableHttpClient(httpSrv.URL)
	if err != nil {
		t.Fatalf("mcp client: %v", err)
	}

	t.Cleanup(func() { _ = client.Close() })

	initReq := mcp.InitializeRequest{}
	initReq.Params.ProtocolVersion = mcp.LATEST_PROTOCOL_VERSION
	initReq.Params.ClientInfo = mcp.Implementation{Name: "authz-conformance", Version: "1"}

	if _, err := client.Initialize(context.Background(), initReq); err != nil {
		t.Fatalf("Initialize: %v", err)
	}

	return client
}

func callAuthzMCP(t *testing.T, client *client.Client, tool string, args map[string]any) *mcp.CallToolResult {
	t.Helper()

	req := mcp.CallToolRequest{}
	req.Params.Name = tool
	req.Params.Arguments = args

	res, err := client.CallTool(context.Background(), req)
	if err != nil {
		t.Fatalf("CallTool(%s): %v", tool, err)
	}

	return res
}

func observeAuthzCLI(t *testing.T, scenario authzScenario) authzResult {
	t.Helper()

	authorizer, install := authzScenarioAuthorizer(t, scenario)
	catalog, repo := newAuthzConformanceCatalog(t, authorizer)
	ctx := install(authzContext(authzPrincipal(scenario.principal), authorizer))

	root := &cobra.Command{
		Use:           "app",
		SilenceErrors: true,
		SilenceUsage:  true,
	}

	adapter, err := modelcli.New(catalog, modelcli.Options{})
	if err != nil {
		t.Fatalf("modelcli.New: %v", err)
	}

	if err := adapter.Mount(root); err != nil {
		t.Fatalf("Mount: %v", err)
	}

	var out bytes.Buffer

	root.SetOut(&out)
	root.SetErr(io.Discard)

	args := []string{"conformance_widgets", scenario.action}
	if scenario.action == "store" {
		args = append(args, conformanceValidStoreCLIArgs()...)
	}

	root.SetArgs(args)

	err = root.ExecuteContext(ctx)
	assertAuthzRepoCounts(t, "cli", scenario, repo)

	if scenario.wantSuccess {
		if err != nil {
			t.Fatalf("cli: unexpected error: %v", err)
		}

		return authzResult{success: true}
	}

	if err == nil {
		t.Fatalf("cli: %v succeeded, want error", args)
	}

	return authzResultFromError(err)
}

func observeAuthzDispatcher(t *testing.T, scenario authzScenario) authzResult {
	t.Helper()

	authorizer, install := authzScenarioAuthorizer(t, scenario)
	catalog, repo := newAuthzConformanceCatalog(t, authorizer)
	ctx := install(authzContext(authzPrincipal(scenario.principal), authorizer))

	dispatcher, err := model.NewDispatcher(catalog)
	if err != nil {
		t.Fatalf("NewDispatcher: %v", err)
	}

	invocation := model.Invocation{
		Model:  "ConformanceWidget",
		Action: scenario.action,
	}

	switch scenario.action {
	case "store":
		invocation.Input = conformanceFixtureMapToWidget(t)
	case "index":
		invocation.Input = map[string]any{"limit": 1}
	}

	_, err = dispatcher.Invoke(ctx, invocation)
	assertAuthzRepoCounts(t, "dispatcher", scenario, repo)

	if scenario.wantSuccess {
		if err != nil {
			t.Fatalf("dispatcher: unexpected error: %v", err)
		}

		return authzResult{success: true}
	}

	if err == nil {
		t.Fatal("dispatcher: succeeded, want error")
	}

	return authzResultFromError(err)
}

func conformanceFixtureMapToWidget(t *testing.T) ConformanceWidget {
	t.Helper()

	raw := conformanceFixture(t, "store_valid.json")

	var input struct {
		ID         string `json:"id"`
		Name       string `json:"name"`
		PriceCents int    `json:"price_cents"`
		Status     string `json:"status"`
		CustomerID string `json:"customer_id"`
	}
	if err := json.Unmarshal(raw, &input); err != nil {
		t.Fatalf("decode fixture: %v", err)
	}

	return ConformanceWidget{
		ID:         input.ID,
		Name:       input.Name,
		PriceCents: input.PriceCents,
		Status:     input.Status,
		CustomerID: input.CustomerID,
	}
}

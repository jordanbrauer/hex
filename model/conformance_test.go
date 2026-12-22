package model_test

import (
	"bytes"
	"context"
	"embed"
	"encoding/json"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"reflect"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mark3labs/mcp-go/client"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/spf13/cobra"

	"github.com/jordanbrauer/hex/errors"
	"github.com/jordanbrauer/hex/lua"
	hexmcp "github.com/jordanbrauer/hex/mcp"
	"github.com/jordanbrauer/hex/model"
	"github.com/jordanbrauer/hex/model/cli"
	"github.com/jordanbrauer/hex/model/http"
	"github.com/jordanbrauer/hex/model/lua"
	"github.com/jordanbrauer/hex/model/mcp"
	"github.com/jordanbrauer/hex/web"
)

//go:embed testdata/conformance
var conformanceFS embed.FS

type ConformanceCustomer struct {
	ID   string `model:"primary" httpx:"id" lua:"id" cli:"id"`
	Name string `httpx:"name" lua:"name" cli:"name"`
}

// ConformanceWidget is the shared model used by the cross-projection suite.
type ConformanceWidget struct {
	ID         string               `model:"primary" httpx:"id" lua:"id" cli:"id"`
	Name       string               `httpx:"name" lua:"name" cli:"name" validate:"required,min=2"`
	PriceCents int                  `httpx:"price_cents" lua:"price_cents" cli:"price_cents" validate:"min=0"`
	Status     string               `httpx:"status" lua:"status" cli:"status" validate:"oneof=draft published"`
	Secret     string               `httpx:"-" lua:"-" cli:"-"`
	Computed   string               `model:"transient" httpx:"computed" lua:"computed" cli:"computed"`
	CreatedAt  time.Time            `model:"readonly" httpx:"created_at" lua:"created_at" cli:"created_at"`
	CustomerID string               `httpx:"customer_id" lua:"customer_id" cli:"customer_id"`
	Customer   *ConformanceCustomer `model:"belongs_to=customer_id" httpx:"customer" lua:"customer" cli:"customer"`
}

type conformanceRepo struct {
	mu         sync.Mutex
	records    map[string]ConformanceWidget
	errs       map[string]error
	commitErr  error
	calls      map[string]int
	begins     int
	commitCall int
	commits    int
	rollbacks  int
	lastCreate ConformanceWidget
}

var _ model.CRUDRepository[ConformanceWidget, string] = (*conformanceRepo)(nil)
var _ model.Transactor = (*conformanceRepo)(nil)

func newConformanceRepo() *conformanceRepo {
	return &conformanceRepo{
		records: make(map[string]ConformanceWidget),
		errs:    make(map[string]error),
		calls:   make(map[string]int),
	}
}

func (r *conformanceRepo) call(method string) int {
	r.mu.Lock()
	defer r.mu.Unlock()

	return r.calls[method]
}

func (r *conformanceRepo) counts() (begins, commitCalls, commits, rollbacks int) {
	r.mu.Lock()
	defer r.mu.Unlock()

	return r.begins, r.commitCall, r.commits, r.rollbacks
}

func (r *conformanceRepo) lastCreated() ConformanceWidget {
	r.mu.Lock()
	defer r.mu.Unlock()

	return r.lastCreate
}

func (r *conformanceRepo) Query(ctx context.Context) model.Query[ConformanceWidget] {
	return newDelegatingQuery(ctx, r.List, func(ctx context.Context, id any) (ConformanceWidget, error) {
		text, _ := id.(string)
		return r.Get(ctx, text)
	})
}

func (r *conformanceRepo) List(_ context.Context, _ fixtureListQuery) ([]ConformanceWidget, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.calls["List"]++
	if err := r.errs["List"]; err != nil {
		return nil, err
	}

	keys := make([]string, 0, len(r.records))
	for id := range r.records {
		keys = append(keys, id)
	}

	sort.Strings(keys)
	out := make([]ConformanceWidget, 0, len(keys))
	for _, id := range keys {
		out = append(out, r.records[id])
	}

	return out, nil
}

func (r *conformanceRepo) Get(_ context.Context, id string) (ConformanceWidget, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.calls["Get"]++
	if err := r.errs["Get"]; err != nil {
		return ConformanceWidget{}, err
	}

	record, ok := r.records[id]
	if !ok {
		return ConformanceWidget{}, errors.NotFound("conformance_widget.not_found", "widget {id} missing").With("id", id)
	}

	return record, nil
}

func (r *conformanceRepo) Create(ctx context.Context, input ConformanceWidget) (ConformanceWidget, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.calls["Create"]++
	r.lastCreate = input
	if _, ok := model.TransactionFromContext(ctx); !ok {
		r.calls["CreateWithoutTx"]++
	}

	if err := r.errs["Create"]; err != nil {
		return ConformanceWidget{}, err
	}

	enriched := input
	enriched.Computed = "server-computed"
	enriched.CreatedAt = time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	enriched.Customer = &ConformanceCustomer{ID: "c1", Name: "Customer"}
	enriched.Secret = "top-secret"
	r.records[input.ID] = enriched

	return enriched, nil
}

func (r *conformanceRepo) Update(_ context.Context, id string, input ConformanceWidget) (ConformanceWidget, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.calls["Update"]++
	if err := r.errs["Update"]; err != nil {
		return ConformanceWidget{}, err
	}

	if existing, ok := r.records[id]; ok {
		input.CreatedAt = existing.CreatedAt
		input.Computed = existing.Computed
		input.Customer = existing.Customer
		input.Secret = existing.Secret
	}

	r.records[id] = input

	return input, nil
}

func (r *conformanceRepo) Delete(_ context.Context, id string) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.calls["Delete"]++
	if err := r.errs["Delete"]; err != nil {
		return err
	}

	delete(r.records, id)

	return nil
}

func (r *conformanceRepo) Begin(ctx context.Context) (context.Context, model.Transaction, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.begins++

	return ctx, &conformanceTx{repo: r}, nil
}

type conformanceTx struct {
	repo *conformanceRepo
}

func (t *conformanceTx) Commit(context.Context) error {
	t.repo.mu.Lock()
	defer t.repo.mu.Unlock()

	t.repo.commitCall++
	if t.repo.commitErr != nil {
		return t.repo.commitErr
	}

	t.repo.commits++

	return nil
}

func (t *conformanceTx) Rollback(context.Context) error {
	t.repo.mu.Lock()
	defer t.repo.mu.Unlock()

	t.repo.rollbacks++

	return nil
}

func newConformanceCatalog(t *testing.T, configure func(*conformanceRepo) []model.Option) (*model.Catalog, *conformanceRepo) {
	t.Helper()

	repo := newConformanceRepo()
	opts := []model.Option{
		model.WithRepository(repo),
		model.WithCollection("conformance_widgets"),
	}
	if configure != nil {
		opts = append(opts, configure(repo)...)
	}

	catalog, err := model.NewCatalog(model.Define[ConformanceWidget](opts...))
	if err != nil {
		t.Fatalf("NewCatalog: %v", err)
	}

	return catalog, repo
}

func conformanceFixture(t *testing.T, name string) []byte {
	t.Helper()

	data, err := fs.ReadFile(conformanceFS, "testdata/conformance/"+name)
	if err != nil {
		t.Fatalf("read conformance fixture %s: %v", name, err)
	}

	return data
}

func conformanceFixtureMap(t *testing.T, name string) map[string]any {
	t.Helper()

	var out map[string]any
	if err := json.Unmarshal(conformanceFixture(t, name), &out); err != nil {
		t.Fatalf("decode conformance fixture %s: %v", name, err)
	}

	return out
}

type conformanceEnvelope struct {
	Code      errors.Code         `json:"code"`
	Kind      errors.Kind         `json:"kind"`
	Message   string              `json:"message"`
	Fields    []errors.FieldError `json:"fields,omitempty"`
	Attrs     map[string]any      `json:"attrs,omitempty"`
	Details   map[string]any      `json:"details,omitempty"`
	Retryable bool                `json:"retryable"`
	Model     string              `json:"model,omitempty"`
	Action    string              `json:"action,omitempty"`
	Status    int                 `json:"-"`
}

type conformanceScenario struct {
	name          string
	action        string
	id            string
	bodyFixture   string
	cliStoreArgs  []string
	cliShow       bool
	luaScenario   string
	wantStatus    int
	wantCode      errors.Code
	wantKind      errors.Kind
	wantFields    []string
	wantAttrs     map[string]any
	wantDetails   map[string]any
	wantRetryable bool
	wantMessage   []string
	exactMessage  bool
	configure     func(*conformanceRepo) []model.Option
	verify        func(t *testing.T, surface string, repo *conformanceRepo)
}

func makeConformanceEnvelope(err error) conformanceEnvelope {
	env := errors.EnvelopeOf(err)
	out := conformanceEnvelope{
		Code:      env.Code,
		Kind:      env.Kind,
		Message:   env.Message,
		Fields:    env.Fields,
		Attrs:     env.Attrs,
		Details:   env.Details,
		Retryable: env.Retryable,
	}

	var context interface {
		Model() string
		Action() string
	}
	if errors.As(err, &context) {
		out.Model = context.Model()
		out.Action = context.Action()
	}

	return out
}

func normalizeConformanceEnvelope(in conformanceEnvelope) conformanceEnvelope {
	in.Attrs = normalizeConformanceMap(in.Attrs)
	in.Details = normalizeConformanceMap(in.Details)

	return in
}

func normalizeConformanceMap(in map[string]any) map[string]any {
	if len(in) == 0 {
		return nil
	}

	data, err := json.Marshal(in)
	if err != nil {
		return in
	}

	var out map[string]any
	if err := json.Unmarshal(data, &out); err != nil {
		return in
	}

	return out
}

func conformanceFieldNames(fields []errors.FieldError) []string {
	if len(fields) == 0 {
		return nil
	}

	names := make([]string, 0, len(fields))
	for _, field := range fields {
		names = append(names, field.Field)
	}

	return names
}

func TestConformance_modelErrorEnvelopeAcrossProjections(t *testing.T) {
	for _, scenario := range conformanceErrorScenarios() {
		t.Run(scenario.name, func(t *testing.T) {
			runConformanceScenario(t, scenario)
		})
	}
}

//nolint:gocognit,funlen // scenario table with per-scenario setup/verification closures.
func conformanceErrorScenarios() []conformanceScenario {
	return []conformanceScenario{
		{
			name:          "validation",
			action:        "store",
			bodyFixture:   "store_invalid.json",
			cliStoreArgs:  []string{"--id", "bad", "--name=", "--price_cents=-1", "--status", "nope"},
			luaScenario:   "validation",
			wantStatus:    http.StatusUnprocessableEntity,
			wantCode:      errors.CodeInvalidArgument,
			wantKind:      errors.KindInvalidArgument,
			wantFields:    []string{"name", "price_cents", "status"},
			wantRetryable: false,
			wantMessage:   []string{"model ConformanceWidget action store", "validation failed"},
			exactMessage:  true,
			verify: func(t *testing.T, surface string, repo *conformanceRepo) {
				if repo.call("Create") != 0 {
					t.Errorf("%s: Create calls = %d, want 0", surface, repo.call("Create"))
				}

				begins, _, _, _ := repo.counts()
				if begins != 0 {
					t.Errorf("%s: begins = %d, want 0 after validation failure", surface, begins)
				}
			},
		},
		{
			name:          "not_found",
			action:        "show",
			id:            "missing",
			cliShow:       true,
			luaScenario:   "not_found",
			wantStatus:    http.StatusNotFound,
			wantCode:      "conformance_widget.not_found",
			wantKind:      errors.KindNotFound,
			wantAttrs:     map[string]any{"id": "missing"},
			wantDetails:   map[string]any{"hint": "check the id"},
			wantRetryable: false,
			wantMessage:   []string{"model ConformanceWidget action show", "widget missing missing"},
			exactMessage:  true,
			configure: func(repo *conformanceRepo) []model.Option {
				repo.errs["Get"] = errors.NotFound("conformance_widget.not_found", "widget {id} missing").
					With("id", "missing").
					WithDetail("hint", "check the id")

				return nil
			},
			verify: func(t *testing.T, surface string, repo *conformanceRepo) {
				if repo.call("Get") != 1 {
					t.Errorf("%s: Get calls = %d, want 1", surface, repo.call("Get"))
				}
			},
		},
		{
			name:          "conflict",
			action:        "store",
			bodyFixture:   "store_valid.json",
			cliStoreArgs:  conformanceValidStoreCLIArgs(),
			luaScenario:   "conflict",
			wantStatus:    http.StatusConflict,
			wantCode:      "widget.out_of_stock",
			wantKind:      errors.KindConflict,
			wantFields:    []string{"quantity"},
			wantAttrs:     map[string]any{"sku": "A-1", "requested": 3, "available": 1},
			wantDetails:   map[string]any{"warehouse": "west"},
			wantRetryable: false,
			wantMessage:   []string{"model ConformanceWidget action store", "insufficient stock for A-1"},
			exactMessage:  true,
			configure: func(repo *conformanceRepo) []model.Option {
				repo.errs["Create"] = errors.Conflict("widget.out_of_stock", "insufficient stock for {sku}").
					With("sku", "A-1", "requested", 3, "available", 1).
					WithFields(errors.FieldError{
						Field:   "quantity",
						Path:    []string{"quantity"},
						Code:    "max",
						Message: "exceeds stock",
					}).
					WithDetail("warehouse", "west")

				return nil
			},
			verify: func(t *testing.T, surface string, repo *conformanceRepo) {
				if repo.call("Create") != 1 {
					t.Errorf("%s: Create calls = %d, want 1", surface, repo.call("Create"))
				}

				_, _, commits, rollbacks := repo.counts()
				if commits != 0 || rollbacks != 1 {
					t.Errorf("%s: commits/rollbacks = %d/%d, want 0/1", surface, commits, rollbacks)
				}
			},
		},
		{
			name:          "hook_failure",
			action:        "store",
			bodyFixture:   "store_valid.json",
			cliStoreArgs:  conformanceValidStoreCLIArgs(),
			luaScenario:   "hook_failure",
			wantStatus:    http.StatusServiceUnavailable,
			wantCode:      "conformance_widget.hook_failed",
			wantKind:      errors.KindUnavailable,
			wantAttrs:     map[string]any{"id": "w1"},
			wantRetryable: true,
			// Lua keeps the trusted local hook-wrapper prefix in its table message,
			// while HTTP/MCP/CLI expose the canonical public envelope message.
			wantMessage: []string{"model ConformanceWidget action store", "before create failed for w1"},
			configure: func(*conformanceRepo) []model.Option {
				return []model.Option{model.WithHooks(model.Hooks{
					BeforeCreate: func(context.Context, *model.HookCall) error {
						return errors.Unavailable("conformance_widget.hook_failed", "before create failed for {id}").
							With("id", "w1")
					},
				})}
			},
			verify: func(t *testing.T, surface string, repo *conformanceRepo) {
				if repo.call("Create") != 0 {
					t.Errorf("%s: Create calls = %d, want 0 after hook failure", surface, repo.call("Create"))
				}

				_, _, commits, rollbacks := repo.counts()
				if commits != 0 || rollbacks != 1 {
					t.Errorf("%s: commits/rollbacks = %d/%d, want 0/1", surface, commits, rollbacks)
				}
			},
		},
		{
			name:          "transaction_failure",
			action:        "store",
			bodyFixture:   "store_valid.json",
			cliStoreArgs:  conformanceValidStoreCLIArgs(),
			luaScenario:   "transaction_failure",
			wantStatus:    http.StatusGatewayTimeout,
			wantCode:      "conformance_widget.commit_timeout",
			wantKind:      errors.KindTimeout,
			wantAttrs:     map[string]any{"id": "w1"},
			wantRetryable: true,
			wantMessage:   []string{"model ConformanceWidget action store", "commit timed out for w1"},
			exactMessage:  true,
			configure: func(repo *conformanceRepo) []model.Option {
				repo.commitErr = errors.Timeout("conformance_widget.commit_timeout", "commit timed out for {id}").
					With("id", "w1")

				return nil
			},
			verify: func(t *testing.T, surface string, repo *conformanceRepo) {
				if repo.call("Create") != 1 {
					t.Errorf("%s: Create calls = %d, want 1", surface, repo.call("Create"))
				}

				_, commitCalls, _, rollbacks := repo.counts()
				if commitCalls != 1 || rollbacks != 1 {
					t.Errorf("%s: commit calls/rollbacks = %d/%d, want 1/1", surface, commitCalls, rollbacks)
				}
			},
		},
		{
			name:          "policy_denial",
			action:        "show",
			id:            "w1",
			cliShow:       true,
			luaScenario:   "policy_denial",
			wantStatus:    http.StatusForbidden,
			wantCode:      "conformance_widget.denied",
			wantKind:      errors.KindForbidden,
			wantAttrs:     map[string]any{"reason": "role"},
			wantRetryable: false,
			wantMessage:   []string{"model ConformanceWidget action show", "denied by policy"},
			exactMessage:  true,
			configure: func(*conformanceRepo) []model.Option {
				return []model.Option{model.WithPolicy(model.PolicyFunc(func(context.Context, model.PolicyRequest) error {
					return errors.Forbidden("conformance_widget.denied", "denied by policy").With("reason", "role")
				}))}
			},
			verify: func(t *testing.T, surface string, repo *conformanceRepo) {
				if repo.call("Get") != 0 {
					t.Errorf("%s: Get calls = %d, want 0 after policy denial", surface, repo.call("Get"))
				}

				begins, _, commits, rollbacks := repo.counts()
				if begins != 0 || commits != 0 || rollbacks != 0 {
					t.Errorf("%s: tx counts = %d/%d/%d, want 0/0/0", surface, begins, commits, rollbacks)
				}
			},
		},
	}

}

type conformanceSurface struct {
	name    string
	observe func(*testing.T, *model.Catalog, conformanceScenario) conformanceEnvelope
}

func conformanceSurfaces() []conformanceSurface {
	return []conformanceSurface{
		{"http", observeConformanceHTTPError},
		{"mcp", observeConformanceMCPError},
		{"lua", observeConformanceLuaError},
		{"cli", observeConformanceCLIError},
	}
}

func runConformanceScenario(t *testing.T, scenario conformanceScenario) {
	t.Helper()

	observed := make(map[string]conformanceEnvelope, 4)
	for _, surface := range conformanceSurfaces() {
		observed[surface.name] = observeConformanceSurface(t, scenario, surface)
	}

	assertConformanceSurfacesAgree(t, scenario, observed)
}

func observeConformanceSurface(
	t *testing.T,
	scenario conformanceScenario,
	surface conformanceSurface,
) conformanceEnvelope {
	t.Helper()

	catalog, repo := newConformanceCatalog(t, scenario.configure)
	got := surface.observe(t, catalog, scenario)
	want := conformanceEnvelope{
		Code:      scenario.wantCode,
		Kind:      scenario.wantKind,
		Attrs:     scenario.wantAttrs,
		Details:   scenario.wantDetails,
		Retryable: scenario.wantRetryable,
		Model:     "ConformanceWidget",
		Action:    scenario.action,
	}

	assertConformanceEnvelope(t, surface.name, got, want, scenario)
	if scenario.verify != nil {
		scenario.verify(t, surface.name, repo)
	}

	return normalizeConformanceEnvelope(got)
}

func assertConformanceSurfacesAgree(
	t *testing.T,
	scenario conformanceScenario,
	observed map[string]conformanceEnvelope,
) {
	t.Helper()

	baseline := observed["http"]
	for name, got := range observed {
		if name == "http" {
			continue
		}

		assertConformanceMatchesBaseline(t, scenario, name, got, baseline)
	}
}

func assertConformanceMatchesBaseline(
	t *testing.T,
	scenario conformanceScenario,
	name string,
	got, baseline conformanceEnvelope,
) {
	t.Helper()

	if got.Code != baseline.Code || got.Kind != baseline.Kind ||
		got.Retryable != baseline.Retryable || got.Model != baseline.Model || got.Action != baseline.Action {
		t.Errorf("%s canonical metadata = %+v, want http baseline %+v", name, got, baseline)
	}

	if !reflect.DeepEqual(got.Fields, baseline.Fields) {
		t.Errorf("%s fields = %+v, want http baseline %+v", name, got.Fields, baseline.Fields)
	}

	if !reflect.DeepEqual(got.Attrs, baseline.Attrs) {
		t.Errorf("%s attrs = %#v, want http baseline %#v", name, got.Attrs, baseline.Attrs)
	}

	if !reflect.DeepEqual(got.Details, baseline.Details) {
		t.Errorf("%s details = %#v, want http baseline %#v", name, got.Details, baseline.Details)
	}

	if scenario.exactMessage && got.Message != baseline.Message {
		t.Errorf("%s message = %q, want http baseline %q", name, got.Message, baseline.Message)
	}
}

func conformanceValidStoreCLIArgs() []string {
	return []string{"--id", "w1", "--name", "Sprocket", "--price_cents", "1200", "--status", "draft", "--customer_id", "c1"}
}

func assertConformanceEnvelope(
	t *testing.T,
	surface string,
	got, want conformanceEnvelope,
	scenario conformanceScenario,
) {
	t.Helper()

	if got.Code != want.Code || got.Kind != want.Kind {
		t.Errorf("%s code/kind = %q/%q, want %q/%q", surface, got.Code, got.Kind, want.Code, want.Kind)
	}

	if got.Retryable != want.Retryable {
		t.Errorf("%s retryable = %v, want %v", surface, got.Retryable, want.Retryable)
	}

	if got.Model != want.Model || got.Action != want.Action {
		t.Errorf("%s model/action = %q/%q, want %q/%q", surface, got.Model, got.Action, want.Model, want.Action)
	}

	if scenario.wantStatus != 0 && surface == "http" && got.Status != scenario.wantStatus {
		t.Errorf("%s status = %d, want %d", surface, got.Status, scenario.wantStatus)
	}

	for _, part := range scenario.wantMessage {
		if !strings.Contains(got.Message, part) {
			t.Errorf("%s message = %q, want substring %q", surface, got.Message, part)
		}
	}

	if gotFields := conformanceFieldNames(got.Fields); !reflect.DeepEqual(gotFields, scenario.wantFields) {
		t.Errorf("%s field names = %v, want %v", surface, gotFields, scenario.wantFields)
	}

	got.Attrs = normalizeConformanceMap(got.Attrs)
	want.Attrs = normalizeConformanceMap(want.Attrs)
	if !reflect.DeepEqual(got.Attrs, want.Attrs) {
		t.Errorf("%s attrs = %#v, want %#v", surface, got.Attrs, want.Attrs)
	}

	got.Details = normalizeConformanceMap(got.Details)
	want.Details = normalizeConformanceMap(want.Details)
	if !reflect.DeepEqual(got.Details, want.Details) {
		t.Errorf("%s details = %#v, want %#v", surface, got.Details, want.Details)
	}
}

func observeConformanceHTTPError(t *testing.T, catalog *model.Catalog, scenario conformanceScenario) conformanceEnvelope {
	t.Helper()

	adapter, err := modelhttp.New(catalog, modelhttp.Options{})
	if err != nil {
		t.Fatalf("modelhttp.New: %v", err)
	}

	server := web.New(web.Options{DisableLogger: true, ErrorReporter: func(web.ErrorReport) {}})
	if err := adapter.Mount(server); err != nil {
		t.Fatalf("Mount: %v", err)
	}

	method := http.MethodPost
	target := "/conformance_widgets"
	var body []byte

	if scenario.cliShow {
		method = http.MethodGet
		target = "/conformance_widgets/" + scenario.id
	} else {
		body = conformanceFixture(t, scenario.bodyFixture)
	}

	req := httptest.NewRequest(method, target, bytes.NewReader(body))
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	rec := httptest.NewRecorder()
	server.Echo().ServeHTTP(rec, req)

	var problem web.Problem
	if err := json.Unmarshal(rec.Body.Bytes(), &problem); err != nil {
		t.Fatalf("decode problem+json (%d): %v\n%s", rec.Code, err, rec.Body.String())
	}

	return conformanceEnvelope{
		Code:      problem.Code,
		Kind:      problem.Kind,
		Message:   problem.Detail,
		Fields:    problem.Fields,
		Attrs:     problem.Attrs,
		Details:   problem.Details,
		Retryable: problem.Retryable,
		Model:     problem.Model,
		Action:    problem.Action,
		Status:    rec.Code,
	}
}

func conformanceMCPClient(t *testing.T, srv *hexmcp.Server) *client.Client {
	t.Helper()

	httpSrv := httptest.NewServer(srv.Handler())
	t.Cleanup(httpSrv.Close)

	c, err := client.NewStreamableHttpClient(httpSrv.URL)
	if err != nil {
		t.Fatalf("mcp client: %v", err)
	}

	t.Cleanup(func() { _ = c.Close() })

	initReq := mcp.InitializeRequest{}
	initReq.Params.ProtocolVersion = mcp.LATEST_PROTOCOL_VERSION
	initReq.Params.ClientInfo = mcp.Implementation{Name: "conformance", Version: "1"}

	if _, err := c.Initialize(context.Background(), initReq); err != nil {
		t.Fatalf("Initialize: %v", err)
	}

	return c
}

func callConformanceMCP(
	t *testing.T,
	c *client.Client,
	tool string,
	args map[string]any,
) *mcp.CallToolResult {
	t.Helper()

	req := mcp.CallToolRequest{}
	req.Params.Name = tool
	req.Params.Arguments = args

	res, err := c.CallTool(context.Background(), req)
	if err != nil {
		t.Fatalf("CallTool(%s): %v", tool, err)
	}

	return res
}

func observeConformanceMCPError(t *testing.T, catalog *model.Catalog, scenario conformanceScenario) conformanceEnvelope {
	t.Helper()

	srv := hexmcp.New(hexmcp.Options{})
	adapter, err := modelmcp.New(catalog, modelmcp.Options{})
	if err != nil {
		t.Fatalf("modelmcp.New: %v", err)
	}

	if err := adapter.Mount(srv); err != nil {
		t.Fatalf("Mount: %v", err)
	}

	c := conformanceMCPClient(t, srv)

	var args map[string]any
	if scenario.cliShow {
		args = map[string]any{"id": scenario.id}
	} else {
		args = conformanceFixtureMap(t, scenario.bodyFixture)
	}

	res := callConformanceMCP(t, c, "conformance_widget_"+scenario.action, args)
	if !res.IsError {
		t.Fatalf("MCP result IsError = false: %v", res.Content)
	}

	if res.StructuredContent == nil {
		t.Fatal("MCP tool error has no structured content")
	}

	raw, err := json.Marshal(res.StructuredContent)
	if err != nil {
		t.Fatalf("marshal structured content: %v", err)
	}

	var out conformanceEnvelope
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("decode structured content: %v\n%s", err, raw)
	}

	return out
}

func observeConformanceLuaError(t *testing.T, catalog *model.Catalog, scenario conformanceScenario) conformanceEnvelope {
	t.Helper()

	env := lua.New()
	t.Cleanup(func() { _ = env.Close() })

	adapter, err := modellua.New(catalog, modellua.Options{})
	if err != nil {
		t.Fatalf("modellua.New: %v", err)
	}

	module, ok := adapter.Module("ConformanceWidget")
	if !ok {
		t.Fatal("modellua adapter missing ConformanceWidget module")
	}

	if err := module.Install(env); err != nil {
		t.Fatalf("Install: %v", err)
	}

	if err := env.SetGlobal("CONFORMANCE_SCENARIO", scenario.luaScenario); err != nil {
		t.Fatalf("SetGlobal: %v", err)
	}

	if err := env.ExecString(string(conformanceFixture(t, "conformance.lua")), "conformance.lua"); err != nil {
		t.Fatalf("conformance.lua: %v", err)
	}

	err = lua.ErrorFromLua(env.GetGlobal("CONFORMANCE_RESULT"))
	if err == nil {
		t.Fatal("Lua scenario did not capture an error")
	}

	out := makeConformanceEnvelope(err)
	attrs := errors.AttrsOf(err)
	if modelName, ok := attrs["model"].(string); ok {
		out.Model = modelName
		delete(attrs, "model")
	}

	if actionName, ok := attrs["action"].(string); ok {
		out.Action = actionName
		delete(attrs, "action")
	}

	out.Attrs = attrs

	return out
}

func observeConformanceCLIError(t *testing.T, catalog *model.Catalog, scenario conformanceScenario) conformanceEnvelope {
	t.Helper()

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

	root.SetOut(io.Discard)
	root.SetErr(io.Discard)

	args := []string{"conformance_widgets", scenario.action}
	if scenario.cliShow {
		args = append(args, scenario.id)
	} else {
		args = append(args, scenario.cliStoreArgs...)
	}

	root.SetArgs(args)

	err = root.Execute()
	if err == nil {
		t.Fatalf("CLI %v succeeded, want error", args)
	}

	return makeConformanceEnvelope(err)
}

func TestConformance_readonlyTransientAndRelationsAcrossProjections(t *testing.T) {
	t.Run("http", testConformanceReadonlyHTTP)
	t.Run("mcp", testConformanceReadonlyMCP)
	t.Run("lua", testConformanceReadonlyLua)
	t.Run("cli", testConformanceReadonlyCLI)
}

func assertConformanceReadonlyCreate(t *testing.T, surface string, repo *conformanceRepo) {
	t.Helper()

	input := repo.lastCreated()
	if input.Computed != "" || !input.CreatedAt.IsZero() || input.Customer != nil || input.Secret != "" {
		t.Errorf("%s: repository received protected fields: %+v", surface, input)
	}

	if input.CustomerID != "c1" {
		t.Errorf("%s: repository customer_id = %q, want c1", surface, input.CustomerID)
	}
}

func assertConformanceProjectionOutput(t *testing.T, surface string, output map[string]any) {
	t.Helper()

	if output["id"] != "w1" || output["name"] != "Sprocket" {
		t.Errorf("%s: output = %v", surface, output)
	}

	if output["computed"] != "server-computed" {
		t.Errorf("%s: computed = %v, want server-computed", surface, output["computed"])
	}

	if output["created_at"] != "2026-01-02T03:04:05Z" {
		t.Errorf("%s: created_at = %v, want RFC3339 server value", surface, output["created_at"])
	}

	customer, _ := output["customer"].(map[string]any)
	if customer["id"] != "c1" || customer["name"] != "Customer" {
		t.Errorf("%s: customer relation = %v, want c1/Customer", surface, output["customer"])
	}

	raw, _ := json.Marshal(output)
	for _, leaked := range []string{"secret", "top-secret", "hunter2", "hacked", "c9", "2030-"} {
		if strings.Contains(string(raw), leaked) {
			t.Errorf("%s: output leaked %q: %s", surface, leaked, raw)
		}
	}
}

func testConformanceReadonlyHTTP(t *testing.T) {
	catalog, repo := newConformanceCatalog(t, nil)

	adapter, err := modelhttp.New(catalog, modelhttp.Options{})
	if err != nil {
		t.Fatalf("modelhttp.New: %v", err)
	}

	server := web.New(web.Options{DisableLogger: true, ErrorReporter: func(web.ErrorReport) {}})
	if err := adapter.Mount(server); err != nil {
		t.Fatalf("Mount: %v", err)
	}

	body := conformanceFixture(t, "store_protected.json")
	req := httptest.NewRequest(http.MethodPost, "/conformance_widgets", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	server.Echo().ServeHTTP(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("POST /conformance_widgets = %d, want 201: %s", rec.Code, rec.Body.String())
	}

	var output map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &output); err != nil {
		t.Fatalf("decode output: %v\n%s", err, rec.Body.String())
	}

	assertConformanceReadonlyCreate(t, "http", repo)
	assertConformanceProjectionOutput(t, "http", output)
}

func testConformanceReadonlyMCP(t *testing.T) {
	catalog, repo := newConformanceCatalog(t, nil)
	srv := hexmcp.New(hexmcp.Options{})
	adapter, err := modelmcp.New(catalog, modelmcp.Options{})
	if err != nil {
		t.Fatalf("modelmcp.New: %v", err)
	}

	if err := adapter.Mount(srv); err != nil {
		t.Fatalf("Mount: %v", err)
	}

	c := conformanceMCPClient(t, srv)
	res := callConformanceMCP(t, c, "conformance_widget_store", conformanceFixtureMap(t, "store_protected.json"))
	if res.IsError {
		t.Fatalf("MCP store returned tool error: %v", res.Content)
	}

	text, ok := res.Content[0].(mcp.TextContent)
	if !ok {
		t.Fatalf("content = %T, want text", res.Content[0])
	}

	var output map[string]any
	if err := json.Unmarshal([]byte(text.Text), &output); err != nil {
		t.Fatalf("decode MCP output: %v\n%s", err, text.Text)
	}

	assertConformanceReadonlyCreate(t, "mcp", repo)
	assertConformanceProjectionOutput(t, "mcp", output)
}

func testConformanceReadonlyLua(t *testing.T) {
	catalog, repo := newConformanceCatalog(t, nil)
	env := lua.New()
	t.Cleanup(func() { _ = env.Close() })

	adapter, err := modellua.New(catalog, modellua.Options{})
	if err != nil {
		t.Fatalf("modellua.New: %v", err)
	}

	module, ok := adapter.Module("ConformanceWidget")
	if !ok {
		t.Fatal("modellua adapter missing ConformanceWidget module")
	}

	if err := module.Install(env); err != nil {
		t.Fatalf("Install: %v", err)
	}

	if err := env.SetGlobal("CONFORMANCE_SCENARIO", "readonly"); err != nil {
		t.Fatalf("SetGlobal: %v", err)
	}

	if err := env.ExecString(string(conformanceFixture(t, "conformance.lua")), "conformance.lua"); err != nil {
		t.Fatalf("conformance.lua: %v", err)
	}

	assertConformanceReadonlyCreate(t, "lua", repo)
}

func testConformanceReadonlyCLI(t *testing.T) {
	catalog, repo := newConformanceCatalog(t, nil)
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
	root.SetArgs(append([]string{"conformance_widgets", "store"}, conformanceValidStoreCLIArgs()...))

	if err := root.Execute(); err != nil {
		t.Fatalf("CLI store: %v", err)
	}

	var output map[string]any
	if err := json.Unmarshal(out.Bytes(), &output); err != nil {
		t.Fatalf("decode CLI output: %v\n%s", err, out.String())
	}

	assertConformanceReadonlyCreate(t, "cli", repo)
	assertConformanceProjectionOutput(t, "cli", output)
}

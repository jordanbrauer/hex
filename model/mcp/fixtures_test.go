package modelmcp_test

import (
	"bytes"
	"context"
	"embed"
	"encoding/json"
	"io/fs"
	"net/http/httptest"
	"reflect"
	"sort"
	"sync"
	"testing"
	"time"

	mcpclient "github.com/mark3labs/mcp-go/client"
	mcplib "github.com/mark3labs/mcp-go/mcp"

	"github.com/jordanbrauer/hex/errors"
	hexmcp "github.com/jordanbrauer/hex/mcp"
	"github.com/jordanbrauer/hex/model"
	modelmcp "github.com/jordanbrauer/hex/model/mcp"
)

//go:embed testdata
var fixtureFS embed.FS

func fixture(t *testing.T, name string) []byte {
	t.Helper()

	data, err := fs.ReadFile(fixtureFS, "testdata/"+name)
	if err != nil {
		t.Fatalf("read fixture %s: %v", name, err)
	}

	return data
}

func fixtureArgs(t *testing.T, name string) map[string]any {
	t.Helper()

	decoder := json.NewDecoder(bytes.NewReader(fixture(t, name)))
	decoder.UseNumber()

	var args map[string]any
	if err := decoder.Decode(&args); err != nil {
		t.Fatalf("decode fixture %s: %v", name, err)
	}

	return args
}

// WidgetStatus is a named string enum used to exercise enum schemas.
type WidgetStatus string

// Customer is a belongs_to relation target and second catalog model.
type Customer struct {
	ID   string `model:"primary" httpx:"id"`
	Name string `httpx:"name"`
}

// Item is a has_many relation target.
type Item struct {
	ID       string `model:"primary" httpx:"id"`
	WidgetID string `httpx:"widget_id"`
}

// Widget exercises the model tag contract through the MCP adapter.
type Widget struct {
	ID          string       `model:"primary" httpx:"widget_id"`
	Name        string       `httpx:"name" query:"name" validate:"required,min=2"`
	PriceCents  int          `query:"price_cents" validate:"min=0"`
	Status      WidgetStatus `query:"state" validate:"oneof=draft published"`
	Secret      string       `httpx:"-" json:"leak"`
	Computed    string       `model:"transient" httpx:"computed"`
	CreatedAt   time.Time    `model:"readonly" httpx:"created_at"`
	CustomerID  string       `httpx:"customer_id"`
	Customer    *Customer    `model:"belongs_to=customer_id" httpx:"customer"`
	Items       []Item       `model:"has_many=widget_id" httpx:"items"`
	DisplayName string       `httpx:"display_name" json:"display_name_json"`
}

// PublishInput is a custom action input with httpx names, visibility, rules,
// and an HTTP location prefix that flattens into an MCP argument.
type PublishInput struct {
	ID        string `httpx:"id" validate:"required"`
	Channel   string `httpx:"channel" validate:"required,oneof=email sms"`
	RequestID string `httpx:"request_id"`
	DryRun    bool   `httpx:"query:dry_run"`
	Secret    string `httpx:"-" json:"leak"`
}

// PublishOutput is a custom action output.
type PublishOutput struct {
	ID        string `httpx:"id"`
	Channel   string `httpx:"channel"`
	Published bool   `httpx:"published"`
	RequestID string `httpx:"request_id"`
	DryRun    bool   `httpx:"dry_run"`
	Hidden    string `httpx:"-" json:"hidden_leak"`
}

func publishOption() model.Option {
	return model.WithAction(model.ActionSpec[PublishInput, PublishOutput]{
		Name:        "publish",
		Description: "Publish a widget",
		Handler: func(_ context.Context, input PublishInput) (PublishOutput, error) {
			if input.ID == "conflict" {
				return PublishOutput{}, errors.New(errors.CodeConflict, "already published")
			}

			return PublishOutput{
				ID:        input.ID,
				Channel:   input.Channel,
				Published: true,
				RequestID: input.RequestID,
				DryRun:    input.DryRun,
				Hidden:    "do-not-leak",
			}, nil
		},
	})
}

func pingOption() model.Option {
	return model.WithAction(model.ActionSpec[struct{}, struct{}]{
		Name: "ping",
		Handler: func(context.Context, struct{}) (struct{}, error) {
			return struct{}{}, nil
		},
	})
}

type fixtureListQuery struct {
	Limit   int
	Offset  int
	Filters map[string]any
	Sorts   []string
	Include []string
}

type widgetRepo struct {
	mu           sync.Mutex
	records      map[string]Widget
	listQuery    fixtureListQuery
	showQuery    fixtureListQuery
	calls        map[string]int
	errs         map[string]error
	lastUpdateID string
	createSawTx  bool
}

type fixtureQuery[T any] struct {
	ctx     context.Context
	list    func(context.Context, fixtureListQuery) ([]T, error)
	get     func(context.Context, any, fixtureListQuery) (T, error)
	filter  any
	filters map[string]any
	sorts   []string
	include []string
}

func (q *fixtureQuery[T]) Query(ctx context.Context) model.Query[T] { return q }

func (q *fixtureQuery[T]) WhereEq(column string, value any) model.Query[T] {
	if q.filters == nil {
		q.filters = make(map[string]any)
	}
	q.filters[column] = value
	q.filter = value

	return q
}
func (q *fixtureQuery[T]) WhereNe(string, any) model.Query[T]    { return q }
func (q *fixtureQuery[T]) WhereGt(string, any) model.Query[T]    { return q }
func (q *fixtureQuery[T]) WhereGe(string, any) model.Query[T]    { return q }
func (q *fixtureQuery[T]) WhereLt(string, any) model.Query[T]    { return q }
func (q *fixtureQuery[T]) WhereLe(string, any) model.Query[T]    { return q }
func (q *fixtureQuery[T]) WhereIn(string, ...any) model.Query[T] { return q }
func (q *fixtureQuery[T]) WhereNotNull(string) model.Query[T]    { return q }
func (q *fixtureQuery[T]) WhereNull(string) model.Query[T]       { return q }
func (q *fixtureQuery[T]) OrderBy(column string) model.Query[T] {
	q.sorts = append(q.sorts, column)

	return q
}
func (q *fixtureQuery[T]) OrderByDesc(column string) model.Query[T] {
	q.sorts = append(q.sorts, "-"+column)

	return q
}
func (q *fixtureQuery[T]) Latest(...string) model.Query[T] { return q }
func (q *fixtureQuery[T]) With(relations ...string) model.Query[T] {
	q.include = append(q.include, relations...)

	return q
}
func (q *fixtureQuery[T]) Limit(int) model.Query[T]  { return q }
func (q *fixtureQuery[T]) Offset(int) model.Query[T] { return q }
func (q *fixtureQuery[T]) query() fixtureListQuery {
	return fixtureListQuery{
		Filters: q.filters,
		Sorts:   append([]string(nil), q.sorts...),
		Include: append([]string(nil), q.include...),
	}
}
func (q *fixtureQuery[T]) Get() ([]T, error) { return q.list(q.ctx, q.query()) }
func (q *fixtureQuery[T]) First() (T, error) {
	var zero T
	if q.get == nil {
		return zero, nil
	}
	return q.get(q.ctx, q.filter, q.query())
}
func (q *fixtureQuery[T]) Paginate(limit, offset int) (model.Page[T], error) {
	query := q.query()
	query.Limit = limit
	query.Offset = offset
	items, err := q.list(q.ctx, query)
	if err != nil {
		return model.Page[T]{}, err
	}
	return model.Page[T]{Items: items, Total: len(items), Limit: limit, Offset: offset}, nil
}
func (q *fixtureQuery[T]) Count() (int, error) {
	items, err := q.list(q.ctx, q.query())
	return len(items), err
}

func (r *widgetRepo) Query(ctx context.Context) model.Query[Widget] {
	return &fixtureQuery[Widget]{
		ctx:  ctx,
		list: r.List,
		get: func(ctx context.Context, id any, query fixtureListQuery) (Widget, error) {
			r.mu.Lock()
			r.showQuery = query
			r.mu.Unlock()

			text, _ := id.(string)
			return r.Get(ctx, text)
		},
	}
}

var _ model.CRUDRepository[Widget, string] = (*widgetRepo)(nil)

func newWidgetRepo() *widgetRepo {
	return &widgetRepo{
		records: make(map[string]Widget),
		calls:   make(map[string]int),
		errs:    make(map[string]error),
	}
}

func (r *widgetRepo) count(method string) int {
	r.mu.Lock()
	defer r.mu.Unlock()

	return r.calls[method]
}

func (r *widgetRepo) showQuerySnapshot() fixtureListQuery {
	r.mu.Lock()
	defer r.mu.Unlock()

	return r.showQuery
}

func (r *widgetRepo) createSawTransaction() bool {
	r.mu.Lock()
	defer r.mu.Unlock()

	return r.createSawTx
}

func (r *widgetRepo) setError(method string, err error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.errs[method] = err
}

func (r *widgetRepo) callLocked(method string) error {
	r.calls[method]++

	return r.errs[method]
}

func (r *widgetRepo) List(_ context.Context, query fixtureListQuery) ([]Widget, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.listQuery = query
	if err := r.callLocked("List"); err != nil {
		return nil, err
	}

	keys := make([]string, 0, len(r.records))
	for id := range r.records {
		keys = append(keys, id)
	}

	sort.Strings(keys)
	out := make([]Widget, 0, len(keys))
	for _, id := range keys {
		out = append(out, r.records[id])
	}

	return out, nil
}

func (r *widgetRepo) Get(_ context.Context, id string) (Widget, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if err := r.callLocked("Get"); err != nil {
		return Widget{}, err
	}

	record, ok := r.records[id]
	if !ok {
		return Widget{}, errors.New(errors.CodeNotFound, "widget missing")
	}

	return record, nil
}

func (r *widgetRepo) Create(ctx context.Context, input Widget) (Widget, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if _, ok := model.TransactionFromContext(ctx); ok {
		r.createSawTx = true
	}

	if err := r.callLocked("Create"); err != nil {
		return Widget{}, err
	}

	r.records[input.ID] = input

	return input, nil
}

func (r *widgetRepo) Update(_ context.Context, id string, input Widget) (Widget, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if err := r.callLocked("Update"); err != nil {
		return Widget{}, err
	}

	r.lastUpdateID = id
	if existing, ok := r.records[id]; ok {
		input.CreatedAt = existing.CreatedAt
	}

	r.records[id] = input

	return input, nil
}

func (r *widgetRepo) Delete(_ context.Context, id string) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	if err := r.callLocked("Delete"); err != nil {
		return err
	}

	delete(r.records, id)

	return nil
}

type transactionalWidgetRepo struct {
	*widgetRepo

	txMu      sync.Mutex
	begins    int
	commits   int
	rollbacks int
}

var (
	_ model.CRUDRepository[Widget, string] = (*transactionalWidgetRepo)(nil)
	_ model.Transactor                     = (*transactionalWidgetRepo)(nil)
)

func newTransactionalWidgetRepo() *transactionalWidgetRepo {
	return &transactionalWidgetRepo{widgetRepo: newWidgetRepo()}
}

func (r *transactionalWidgetRepo) Begin(ctx context.Context) (context.Context, model.Transaction, error) {
	r.txMu.Lock()
	r.begins++
	r.txMu.Unlock()

	return ctx, &fakeTransaction{repo: r}, nil
}

func (r *transactionalWidgetRepo) counts() (begins, commits, rollbacks int) {
	r.txMu.Lock()
	defer r.txMu.Unlock()

	return r.begins, r.commits, r.rollbacks
}

type fakeTransaction struct {
	repo *transactionalWidgetRepo
}

func (t *fakeTransaction) Commit(context.Context) error {
	t.repo.txMu.Lock()
	t.repo.commits++
	t.repo.txMu.Unlock()

	return nil
}

func (t *fakeTransaction) Rollback(context.Context) error {
	t.repo.txMu.Lock()
	t.repo.rollbacks++
	t.repo.txMu.Unlock()

	return nil
}

type hookEvent struct {
	phase  model.HookPhase
	hasTx  bool
	ctxTx  bool
	hasErr bool
}

type hookLog struct {
	mu     sync.Mutex
	events []hookEvent
}

func (l *hookLog) record(ctx context.Context, call *model.HookCall) error {
	_, ctxTx := model.TransactionFromContext(ctx)

	l.mu.Lock()
	l.events = append(l.events, hookEvent{
		phase:  call.Phase,
		hasTx:  call.Transaction != nil,
		ctxTx:  ctxTx,
		hasErr: call.Err != nil,
	})
	l.mu.Unlock()

	return nil
}

func (l *hookLog) snapshot() []hookEvent {
	l.mu.Lock()
	defer l.mu.Unlock()

	return append([]hookEvent(nil), l.events...)
}

func hooksOption(log *hookLog) model.Option {
	return model.WithHooks(model.Hooks{
		BeforeCreate:  log.record,
		AfterCreate:   log.record,
		AfterCommit:   log.record,
		AfterRollback: log.record,
	})
}

func newWidgetCatalog(t *testing.T, repo any, opts ...model.Option) *model.Catalog {
	t.Helper()

	options := append([]model.Option{model.WithRepository(repo)}, opts...)

	catalog, err := model.NewCatalog(model.Define[Widget](options...))
	if err != nil {
		t.Fatalf("NewCatalog: %v", err)
	}

	return catalog
}

func newMCP() *hexmcp.Server {
	return hexmcp.New(hexmcp.Options{})
}

func mountAdapter(t *testing.T, srv *hexmcp.Server, catalog *model.Catalog, opts modelmcp.Options) *modelmcp.Adapter {
	t.Helper()

	adapter, err := modelmcp.New(catalog, opts)
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	if err := adapter.Mount(srv); err != nil {
		t.Fatalf("Mount: %v", err)
	}

	return adapter
}

func connect(t *testing.T, srv *hexmcp.Server) *mcpclient.Client {
	t.Helper()

	httpSrv := httptest.NewServer(srv.Handler())
	t.Cleanup(httpSrv.Close)

	c, err := mcpclient.NewStreamableHttpClient(httpSrv.URL)
	if err != nil {
		t.Fatalf("client: %v", err)
	}

	t.Cleanup(func() { _ = c.Close() })

	initReq := mcplib.InitializeRequest{}
	initReq.Params.ProtocolVersion = mcplib.LATEST_PROTOCOL_VERSION
	initReq.Params.ClientInfo = mcplib.Implementation{Name: "test", Version: "0"}

	if _, err := c.Initialize(context.Background(), initReq); err != nil {
		t.Fatalf("Initialize: %v", err)
	}

	return c
}

func listTools(t *testing.T, c *mcpclient.Client) map[string]mcplib.Tool {
	t.Helper()

	res, err := c.ListTools(context.Background(), mcplib.ListToolsRequest{})
	if err != nil {
		t.Fatalf("ListTools: %v", err)
	}

	out := make(map[string]mcplib.Tool, len(res.Tools))
	for _, tool := range res.Tools {
		out[tool.Name] = tool
	}

	return out
}

func callTool(t *testing.T, c *mcpclient.Client, name string, args map[string]any) *mcplib.CallToolResult {
	t.Helper()

	call := mcplib.CallToolRequest{}
	call.Params.Name = name
	call.Params.Arguments = args

	res, err := c.CallTool(context.Background(), call)
	if err != nil {
		t.Fatalf("CallTool(%s): %v", name, err)
	}

	return res
}

func resultText(t *testing.T, res *mcplib.CallToolResult) string {
	t.Helper()

	if len(res.Content) == 0 {
		t.Fatal("result has no content")
	}

	text, ok := res.Content[0].(mcplib.TextContent)
	if !ok {
		t.Fatalf("content = %T, want TextContent", res.Content[0])
	}

	return text.Text
}

func decodeResult(t *testing.T, res *mcplib.CallToolResult) any {
	t.Helper()

	var out any
	if err := json.Unmarshal([]byte(resultText(t, res)), &out); err != nil {
		t.Fatalf("decode tool result JSON: %v\n%s", err, resultText(t, res))
	}

	return out
}

func decodeErrorPayload(t *testing.T, res *mcplib.CallToolResult) map[string]any {
	t.Helper()

	if !res.IsError {
		t.Fatalf("tool result IsError = false: %s", resultText(t, res))
	}

	if res.StructuredContent == nil {
		t.Fatalf("tool error has no structured content: %s", resultText(t, res))
	}

	structuredRaw, err := json.Marshal(res.StructuredContent)
	if err != nil {
		t.Fatalf("marshal structured content: %v", err)
	}

	var structured map[string]any
	if err := json.Unmarshal(structuredRaw, &structured); err != nil {
		t.Fatalf("decode structured content: %v\n%s", err, structuredRaw)
	}

	var textPayload map[string]any
	if err := json.Unmarshal([]byte(resultText(t, res)), &textPayload); err != nil {
		t.Fatalf("decode tool error text JSON: %v\n%s", err, resultText(t, res))
	}

	if !reflect.DeepEqual(structured, textPayload) {
		t.Fatalf("structured content = %v, text content = %v; want equivalent payloads", structured, textPayload)
	}

	return structured
}

type mcpClient = mcpclient.Client

var _ modelmcp.Server = (*hexmcp.Server)(nil)

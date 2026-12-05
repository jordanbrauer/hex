package provider_test

import (
	"context"
	"embed"
	"encoding/json"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/jordanbrauer/hex"
	configprovider "github.com/jordanbrauer/hex/config/provider"
	"github.com/jordanbrauer/hex/container"
	mcpprovider "github.com/jordanbrauer/hex/mcp/provider"
	hexprovider "github.com/jordanbrauer/hex/provider"
	"github.com/jordanbrauer/hex/search"
	searchprovider "github.com/jordanbrauer/hex/search/provider"
	"github.com/jordanbrauer/hex/web"
	"github.com/jordanbrauer/hex/wiki"
	"github.com/jordanbrauer/hex/wiki/provider"
	"github.com/jordanbrauer/hex/wiki/render"
	mcpclient "github.com/mark3labs/mcp-go/client"
	mcplib "github.com/mark3labs/mcp-go/mcp"
)

//go:embed testdata
var testdataFS embed.FS

// stubWeb binds an unstarted *web.Server as "http" (web/provider would open
// a real port on Boot).
type stubWeb struct {
	hexprovider.Base

	server *web.Server
}

func (p *stubWeb) Register(app hexprovider.Application) error {
	p.server = web.New(web.Options{})

	app.Singleton("http", func(*container.Container) (any, error) {
		return p.server, nil
	})

	return nil
}

func contentFS(t *testing.T) fs.FS {
	t.Helper()

	s, err := fs.Sub(testdataFS, "testdata/content")
	if err != nil {
		t.Fatalf("sub testdata/content: %v", err)
	}

	return s
}

func boot(t *testing.T, withSearch bool, withMCP bool, opts ...func(*provider.Provider)) (*stubWeb, *provider.Provider, *hex.App) {
	t.Helper()

	stub := &stubWeb{}
	p := &provider.Provider{Source: contentFS(t)}

	for _, fn := range opts {
		fn(p)
	}

	sources := []fs.FS{provider.Configs()}

	// App-level config (sections, site identity) layers over the
	// embedded defaults.
	appCfg, err := fs.Sub(testdataFS, "testdata/config")
	if err != nil {
		t.Fatalf("sub testdata/config: %v", err)
	}

	sources = append(sources, appCfg)

	if withSearch {
		sources = append(sources, searchprovider.Configs())
	}

	if withMCP {
		sources = append(sources, mcpprovider.Configs())
	}

	providers := []hexprovider.Service{
		&configprovider.Provider{Sources: sources},
	}

	if withSearch {
		providers = append(providers, &searchprovider.Provider{})
	}

	if withMCP {
		providers = append(providers, &mcpprovider.Provider{})
	}

	providers = append(providers, stub, p)

	kernel := hex.New()
	if err := kernel.Register(providers...); err != nil {
		t.Fatalf("Register: %v", err)
	}

	if err := kernel.Bootstrap(context.Background()); err != nil {
		t.Fatalf("Bootstrap: %v", err)
	}

	t.Cleanup(func() { _ = kernel.Shutdown(context.Background()) })

	return stub, p, kernel
}

// get issues a request against the mounted echo instance.
func get(t *testing.T, stub *stubWeb, path string) *httptest.ResponseRecorder {
	t.Helper()

	rec := httptest.NewRecorder()
	stub.server.Echo().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))

	return rec
}

func TestProvider_bindsSiteAndRenderer(t *testing.T) {
	_, _, kernel := boot(t, false, false)

	if _, err := container.Make[*wiki.Site](kernel, "wiki"); err != nil {
		t.Errorf("Make(wiki): %v", err)
	}

	if _, err := container.Make[*render.Renderer](kernel, "wiki.renderer"); err != nil {
		t.Errorf("Make(wiki.renderer): %v", err)
	}
}

func TestProvider_mountsEveryRoute(t *testing.T) {
	stub, _, _ := boot(t, false, false)

	cases := map[string][]string{
		"/":                       {"<title>", "Getting Started"},
		"/guides/getting-started": {"Getting Started", "On this page"},
		"/guides/":                {"Guides", "Getting Started"},
		"/tags":                   {"Tags", "setup"},
		"/lexicon":                {"All pages", "Getting Started"},
		"/search?q=connection":    {"Search", "Connection Account"},
		"/nope":                   {"Not found"},
	}

	for path, wants := range cases {
		rec := get(t, stub, path)

		wantStatus := http.StatusOK
		if path == "/nope" {
			wantStatus = http.StatusNotFound
		}

		if rec.Code != wantStatus {
			t.Errorf("GET %s = %d, want %d", path, rec.Code, wantStatus)
			continue
		}

		for _, want := range wants {
			if !strings.Contains(rec.Body.String(), want) {
				t.Errorf("GET %s missing %q", path, want)
			}
		}
	}
}

func TestProvider_servesSearchIndexAndHashedAssets(t *testing.T) {
	stub, _, _ := boot(t, false, false)

	rec := get(t, stub, "/search-index.json")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /search-index.json = %d", rec.Code)
	}

	var payload struct {
		Docs []struct {
			S string `json:"s"`
		} `json:"docs"`
	}

	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("search index not JSON: %v", err)
	}

	if len(payload.Docs) == 0 {
		t.Fatal("search index empty")
	}

	// Extract the hashed theme asset URL from a rendered page and fetch it
	// (chroma.css is theme-owned and always present; wiki.css/wiki.js are
	// built by npm and covered by the palette test).
	page := get(t, stub, "/").Body.String()

	start := strings.Index(page, `href="/assets/chroma.`)
	if start < 0 {
		t.Fatalf("no hashed asset URL in page: %.300q", page)
	}

	start += len(`href="`)

	end := strings.Index(page[start:], `"`)
	assetURL := page[start : start+end]

	rec = get(t, stub, assetURL)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET %s = %d", assetURL, rec.Code)
	}

	if cc := rec.Header().Get("Cache-Control"); !strings.Contains(cc, "immutable") {
		t.Errorf("asset Cache-Control = %q, want immutable", cc)
	}

	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/css") {
		t.Errorf("asset Content-Type = %q, want text/css", ct)
	}
}

func TestProvider_usesBoundSearchOpener(t *testing.T) {
	stub, _, kernel := boot(t, true, false)

	opener, err := container.Make[search.Opener](kernel, "search")
	if err != nil {
		t.Fatalf("Make(search): %v", err)
	}

	if opener == nil {
		t.Fatal("search opener not bound")
	}

	// Site search still works end to end with the provider-supplied
	// driver (sqlite FTS5 by default).
	rec := get(t, stub, "/search?q=services")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Connection Account") {
		t.Errorf("search via bound opener failed: %d %.200q", rec.Code, rec.Body.String())
	}
}

func TestProvider_requiresSource(t *testing.T) {
	kernel := hex.New()

	err := kernel.Register(
		&configprovider.Provider{Sources: []fs.FS{provider.Configs()}},
		&provider.Provider{},
	)
	if err != nil {
		t.Fatalf("Register: %v", err)
	}

	if err := kernel.Bootstrap(context.Background()); err == nil ||
		!strings.Contains(err.Error(), "Source is required") {
		t.Fatalf("Bootstrap without Source = %v, want Source-required error", err)
	}
}

func TestProvider_registersMCPToolsWhenServerPresent(t *testing.T) {
	stub, _, _ := boot(t, false, true)

	httpSrv := httptest.NewServer(stub.server.Echo())
	t.Cleanup(httpSrv.Close)

	c, err := mcpclient.NewStreamableHttpClient(httpSrv.URL + "/mcp")
	if err != nil {
		t.Fatalf("client: %v", err)
	}

	t.Cleanup(func() { c.Close() })

	initReq := mcplib.InitializeRequest{}
	initReq.Params.ProtocolVersion = mcplib.LATEST_PROTOCOL_VERSION
	initReq.Params.ClientInfo = mcplib.Implementation{Name: "test", Version: "0"}

	if _, err := c.Initialize(context.Background(), initReq); err != nil {
		t.Fatalf("Initialize: %v", err)
	}

	tools, err := c.ListTools(context.Background(), mcplib.ListToolsRequest{})
	if err != nil {
		t.Fatalf("ListTools: %v", err)
	}

	names := map[string]bool{}
	for _, tool := range tools.Tools {
		names[tool.Name] = true
	}

	for _, want := range []string{"search_wiki", "get_entry", "list_sections", "list_tags"} {
		if !names[want] {
			t.Errorf("MCP tool %q not registered (have %v)", want, names)
		}
	}

	// search_wiki must find the fixture page.
	call := mcplib.CallToolRequest{}
	call.Params.Name = "search_wiki"
	call.Params.Arguments = map[string]any{"query": "connection"}

	res, err := c.CallTool(context.Background(), call)
	if err != nil {
		t.Fatalf("CallTool: %v", err)
	}

	text, ok := res.Content[0].(mcplib.TextContent)
	if !ok || !strings.Contains(text.Text, "Connection Account") {
		t.Errorf("search_wiki result = %+v, want Connection Account", res.Content)
	}

	// get_entry for a missing slug is a tool error, not a transport error.
	call = mcplib.CallToolRequest{}
	call.Params.Name = "get_entry"
	call.Params.Arguments = map[string]any{"slug": "/nope"}

	res, err = c.CallTool(context.Background(), call)
	if err != nil {
		t.Fatalf("CallTool: %v", err)
	}

	if !res.IsError {
		t.Error("get_entry(/nope) = success, want a tool error")
	}
}

func TestProvider_appliesTheDocsMarkdownPipeline(t *testing.T) {
	stub, _, _ := boot(t, false, false)

	rec := get(t, stub, "/guides/markdown-features")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET markdown-features = %d", rec.Code)
	}

	html := rec.Body.String()

	// GFM table (embedded defaults enable it).
	if !strings.Contains(html, "<table>") || !strings.Contains(html, "<th>Feature</th>") {
		t.Errorf("GFM table did not render: %.300q", html)
	}

	// Class-based chroma highlighting on the go fence.
	if !strings.Contains(html, `class="chroma"`) {
		t.Errorf("code fence not highlighted: %.300q", html)
	}
}

func TestProvider_themeServesChromaStylesheetForHighlighting(t *testing.T) {
	stub, _, _ := boot(t, false, false)

	// The page must link the chroma stylesheet and the asset must exist
	// and contain class rules, or class-based highlighting renders plain.
	page := get(t, stub, "/guides/markdown-features").Body.String()

	start := strings.Index(page, `href="/assets/chroma.`)
	if start < 0 {
		t.Fatalf("page does not link the chroma stylesheet: %.300q", page)
	}

	start += len(`href="`)
	end := strings.Index(page[start:], `"`)
	assetURL := page[start : start+end]

	rec := get(t, stub, assetURL)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET %s = %d", assetURL, rec.Code)
	}

	if !strings.Contains(rec.Body.String(), ".chroma .k") {
		t.Error("chroma stylesheet missing keyword class rules")
	}
}

func TestProvider_servesThePaletteAndFrontendBundle(t *testing.T) {
	stub, _, kernel := boot(t, false, false)

	renderer, err := container.Make[*render.Renderer](kernel, "wiki.renderer")
	if err != nil {
		t.Fatalf("Make(wiki.renderer): %v", err)
	}

	if _, ok := renderer.AssetFiles()["/assets/wiki.js"]; !ok {
		t.Skip("frontend not built: run `just frontend`")
	}

	page := get(t, stub, "/guides/getting-started").Body.String()

	for _, want := range []string{"data-search-dialog", "data-search-input", "data-theme-toggle", "data-toc", "/assets/wiki."} {
		if !strings.Contains(page, want) {
			t.Errorf("served page missing %q", want)
		}
	}

	script := renderer.AssetURL("wiki.js")

	rec := get(t, stub, script)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Alpine") {
		t.Fatalf("GET %s = %d, want the bundled frontend", script, rec.Code)
	}

	// The index the palette fetches is v2-shaped with serve URLs.
	index := get(t, stub, "/search-index.json").Body.String()

	for _, want := range []string{`"id":"/guides/getting-started"`, `"url":"/guides/getting-started"`, `"aliases":`, `"infobox":`} {
		if !strings.Contains(index, want) {
			t.Errorf("search index missing %q: %.400q", want, index)
		}
	}
}

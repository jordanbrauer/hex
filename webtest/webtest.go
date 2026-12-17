// Package webtest is a supertest-flavoured HTTP client + a
// react-testing-library-flavoured DOM query surface for testing
// hex web apps end-to-end.
//
// Three use modes:
//
//  1. Direct Go tests — build a Client, chain request/assert calls:
//
//     client := webtest.New(t, app)
//     client.Get("/dashboard").
//     StatusIs(200).
//     See("Welcome, Alice").
//     Find(".user-card").HasClass("active").
//     Find("button").Count(3)
//
//  2. Against an already-running server — point the same Client surface at
//     any base URL with webtest.NewURL(t, baseURL):
//
//     client := webtest.NewURL(t, "http://127.0.0.1:8080")
//
//  3. Page objects and BDD/Gherkin — webtest.NewPage builds a transport-
//     agnostic Page over a Driver (Client implements it), and
//     hex/webtest/bdd.Register wires the standard Gherkin step vocabulary
//     into a hex/bdd suite. hex/webtest/lua exposes the same Driver/Element/
//     Page vocabulary to Lua/Teal page objects and bdd/lua suites.
//
// New boots the app once (via httptest.NewServer wrapping the Echo
// instance the web provider registers under "http"), then runs real
// requests through the real network stack. Fast enough for a tight
// feedback loop; realistic enough that middleware, routing, cookies,
// and redirects all behave the same as production.
//
// Server-side rendering (Go templates, Jade, Markdown) is fully
// covered. JavaScript behaviour (Alpine, HTMX transitions on the
// browser side) is NOT executed at this tier; for real-browser
// behaviour use hex/webtest/browser with the chromedp adapter
// (hex/webtest/browser/chromedp), which shares the Page/Driver seam
// and adds capability-gated browser operations. HTMX-triggered server
// routes DO get exercised here, since HTMX is just a normal HTTP
// request with special headers; use Client.Header("HX-Request", "true")
// to simulate the header the client would send.
package webtest

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/PuerkitoBio/goquery"

	"github.com/jordanbrauer/hex"
	"github.com/jordanbrauer/hex/container"
	hexweb "github.com/jordanbrauer/hex/web"
)

// maxDumpBytes bounds the response body included in failure diagnostics
// and Dump. Large pages are truncated with a marker naming the full size.
const maxDumpBytes = 2048

// Client is a stateful HTTP client bound to either an in-process hex
// app (New) or an already-running server (NewURL). After every request
// the response body is parsed as HTML (via goquery) so assertions like
// Find(".selector") work without a second network round-trip.
//
// Client is NOT goroutine-safe — one Client per test scenario.
type Client struct {
	t       testing.TB
	baseURL string
	http    *http.Client
	headers http.Header

	lastResp *http.Response
	lastBody []byte
	lastDoc  *goquery.Document
	lastReq  string // "GET /path" for error messages
	lastPath string // path passed to the last request
}

// New starts a test HTTP server wrapping the app's Echo instance
// (resolved from the container under "http") and returns a Client
// bound to it. The server is torn down via t.Cleanup.
func New(t testing.TB, app *hex.App) *Client {
	t.Helper()

	srv, err := container.Make[*hexweb.Server](app.Container(), "http")
	if err != nil {
		t.Fatalf("webtest: resolve *web.Server: %v", err)
	}

	ts := httptest.NewServer(srv.Echo())
	t.Cleanup(ts.Close)

	return newClient(t, ts.URL)
}

// NewURL returns a Client bound to an already-running HTTP server at
// baseURL. It has the same cookie jar, default headers, request helpers,
// and assertion surface as New; trailing slashes on baseURL are
// normalised so path joining is predictable. The caller owns the server.
func NewURL(t testing.TB, baseURL string) *Client {
	t.Helper()

	cleaned := strings.TrimRight(strings.TrimSpace(baseURL), "/")

	u, err := url.Parse(cleaned)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		t.Fatalf("webtest: NewURL: invalid base URL %q", baseURL)
	}

	return newClient(t, cleaned)
}

func newClient(t testing.TB, baseURL string) *Client {
	t.Helper()

	jar, _ := newCookieJar()

	return &Client{
		t:       t,
		baseURL: baseURL,
		http: &http.Client{
			Jar: jar,
		},
		headers: http.Header{},
	}
}

// URL returns the base URL of the target server. Handy for building
// absolute URLs (redirect targets, etc.).
func (c *Client) URL() string { return c.baseURL }

// Header sets a default header applied to every subsequent request.
// Multiple calls with the same name append values.
func (c *Client) Header(name, value string) *Client {
	c.headers.Add(name, value)

	return c
}

// -- Requests ------------------------------------------------------------

// Get performs a GET at path (relative to the test server root).
// Returns c for chaining.
func (c *Client) Get(path string) *Client {
	return c.do(http.MethodGet, path, nil, "")
}

// Post performs a POST with a raw body. contentType is stored in the
// Content-Type header; pass an empty string to skip.
func (c *Client) Post(path string, body io.Reader, contentType string) *Client {
	return c.do(http.MethodPost, path, body, contentType)
}

// PostForm posts a url-encoded form.
func (c *Client) PostForm(path string, form url.Values) *Client {
	return c.do(http.MethodPost, path, strings.NewReader(form.Encode()), "application/x-www-form-urlencoded")
}

// PostJSON posts a JSON-encoded body.
func (c *Client) PostJSON(path string, body any) *Client {
	buf, err := json.Marshal(body)
	if err != nil {
		c.t.Fatalf("webtest: PostJSON: encode body: %v", err)
	}

	return c.do(http.MethodPost, path, bytes.NewReader(buf), "application/json")
}

// Delete performs a DELETE.
func (c *Client) Delete(path string) *Client {
	return c.do(http.MethodDelete, path, nil, "")
}

// Put performs a PUT with the given body. Empty contentType omits the
// Content-Type header.
func (c *Client) Put(path string, body io.Reader, contentType string) *Client {
	return c.do(http.MethodPut, path, body, contentType)
}

// Patch performs a PATCH with the given body. Empty contentType omits
// the Content-Type header.
func (c *Client) Patch(path string, body io.Reader, contentType string) *Client {
	return c.do(http.MethodPatch, path, body, contentType)
}

func (c *Client) resolve(path string) string {
	if path == "" {
		return c.baseURL
	}

	if u, err := url.Parse(path); err == nil && u.IsAbs() {
		return path
	}

	if strings.HasPrefix(path, "/") || strings.HasPrefix(path, "?") {
		return c.baseURL + path
	}

	return c.baseURL + "/" + path
}

func (c *Client) do(method, path string, body io.Reader, contentType string) *Client {
	c.t.Helper()

	req, err := http.NewRequest(method, c.resolve(path), body)
	if err != nil {
		c.t.Fatalf("webtest: build request %s %s: %v", method, path, err)
	}

	for name, values := range c.headers {
		for _, v := range values {
			req.Header.Add(name, v)
		}
	}

	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}

	resp, err := c.http.Do(req)
	if err != nil {
		c.t.Fatalf("webtest: %s %s: %v", method, path, err)
	}

	defer func() { _ = resp.Body.Close() }()

	buf, err := io.ReadAll(resp.Body)
	if err != nil {
		c.t.Fatalf("webtest: %s %s: read body: %v", method, path, err)
	}

	c.lastResp = resp
	c.lastBody = buf
	c.lastDoc = nil // lazy re-parse
	c.lastReq = fmt.Sprintf("%s %s", method, path)
	c.lastPath = path

	return c
}

// -- Response assertions -------------------------------------------------

// Status returns the last response's HTTP status code. Fails the
// test if no request has been sent yet.
func (c *Client) Status() int {
	c.requireResp()

	return c.lastResp.StatusCode
}

// StatusIs asserts the last response status equals expected.
func (c *Client) StatusIs(expected int) *Client {
	c.t.Helper()
	c.requireResp()

	if c.lastResp.StatusCode != expected {
		c.failf("status = %d, want %d", c.lastResp.StatusCode, expected)
	}

	return c
}

// Body returns the last response body as a string.
func (c *Client) Body() string {
	c.requireResp()

	return string(c.lastBody)
}

// BodyContains asserts the response body contains substring.
func (c *Client) BodyContains(substring string) *Client {
	c.t.Helper()
	c.requireResp()

	if !strings.Contains(string(c.lastBody), substring) {
		c.failf("body missing %q", substring)
	}

	return c
}

// HeaderIs asserts the response has the given header name/value.
func (c *Client) HeaderIs(name, value string) *Client {
	c.t.Helper()
	c.requireResp()

	got := c.lastResp.Header.Get(name)
	if got != value {
		c.failf("header %s = %q, want %q", name, got, value)
	}

	return c
}

// LocationIs asserts the Location header equals path (for redirects).
func (c *Client) LocationIs(path string) *Client {
	return c.HeaderIs("Location", path)
}

// See asserts text appears anywhere in the response body.
func (c *Client) See(text string) *Client {
	return c.BodyContains(text)
}

// NotSee asserts text does not appear in the response body.
func (c *Client) NotSee(text string) *Client {
	c.t.Helper()
	c.requireResp()

	if strings.Contains(string(c.lastBody), text) {
		c.failf("body unexpectedly contains %q", text)
	}

	return c
}

// -- DOM queries via goquery --------------------------------------------

// Doc lazily parses the last body as HTML and returns the *goquery
// document. Escape hatch for callers who want the full goquery API.
func (c *Client) Doc() *goquery.Document {
	c.t.Helper()
	c.requireResp()

	if c.lastDoc == nil {
		doc, err := goquery.NewDocumentFromReader(bytes.NewReader(c.lastBody))
		if err != nil {
			c.t.Fatalf("webtest: parse HTML: %v", err)
		}

		c.lastDoc = doc
	}

	return c.lastDoc
}

// Find selects elements matching sel. See Selection for chainable
// assertions.
func (c *Client) Find(sel string) *Selection {
	return &Selection{
		t:        c.t,
		selector: sel,
		sel:      c.Doc().Find(sel),
		client:   c,
	}
}

// -- Failure diagnostics -------------------------------------------------

// Dump returns a bounded diagnostic for the last response: the request
// line, status code, and up to maxDumpBytes of the body. Headers are
// never included, so default request headers and response cookies do not
// leak into failure output.
func (c *Client) Dump() string {
	c.t.Helper()
	c.requireResp()

	return fmt.Sprintf("last response: %s -> %d\nbody:\n%s", c.lastReq, c.lastResp.StatusCode, c.boundedBody())
}

func (c *Client) boundedBody() string {
	if len(c.lastBody) <= maxDumpBytes {
		return string(c.lastBody)
	}

	prefix := c.lastBody[:maxDumpBytes]

	// Do not slice through a multi-byte UTF-8 rune.
	for len(prefix) > 0 && !utf8.Valid(prefix) {
		prefix = prefix[:len(prefix)-1]
	}

	return fmt.Sprintf("%s\n... (truncated, %d bytes total)", prefix, len(c.lastBody))
}

func (c *Client) failf(format string, args ...any) {
	c.t.Helper()
	c.t.Errorf("%s: %s\n%s", c.lastReq, fmt.Sprintf(format, args...), c.Dump())
}

// -- helpers ------------------------------------------------------------

func (c *Client) requireResp() {
	c.t.Helper()

	if c.lastResp == nil {
		c.t.Fatal("webtest: no request has been sent yet")
	}
}

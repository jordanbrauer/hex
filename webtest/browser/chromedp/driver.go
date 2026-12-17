// Package chromedp is the first hex/webtest/browser adapter: it drives an
// installed Chrome-family browser (Chrome, Chromium, Edge, or Brave) over the
// Chrome DevTools Protocol using github.com/chromedp/chromedp.
//
// No browser is bundled or downloaded. New discovers an installed browser on
// the host, or launches options.ExecutablePath, or attaches to an existing
// remote-debug browser with options.RemoteURL. When no browser is available New
// returns an error wrapping ErrBrowserUnavailable so tests can skip cleanly:
//
//	driver, err := chromedp.New(t, chromedp.WithBaseURL(ts.URL))
//	if errors.Is(err, chromedp.ErrBrowserUnavailable) {
//		t.Skip(err)
//	}
//	if err != nil {
//		t.Fatal(err)
//	}
//
// The driver defaults to headless mode; set HEX_BROWSER_HEADED=1 or pass
// WithHeadless(false) to watch a local browser window. See ADR-0035 and
// decision-16.
package chromedp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/chromedp/cdproto/page"
	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/remote"

	"github.com/jordanbrauer/hex/webtest"
	"github.com/jordanbrauer/hex/webtest/browser"
)

const (
	defaultTimeout = 30 * time.Second
	maxDumpBytes   = 2048
)

// ErrBrowserUnavailable is returned by New when no installed Chrome-family
// browser can be found (or an explicitly configured executable is missing).
var ErrBrowserUnavailable = errors.New("webtest/browser/chromedp: browser unavailable")

// Driver implements browser.Driver over a single chromedp tab. It is not
// goroutine-safe: one driver per test or scenario.
type Driver struct {
	t    testing.TB
	opts Options
	caps browser.Capabilities

	ctx    context.Context
	cancel context.CancelFunc

	mu        sync.Mutex
	lastPath  string
	lastStat  int
	navigated bool
	closed    bool
}

var _ browser.Driver = (*Driver)(nil)

// New launches or attaches to a browser and returns a ready driver. The
// browser is closed in t.Cleanup; Close is exported for callers with their own
// teardown ordering. When no browser is available the returned error wraps
// ErrBrowserUnavailable.
func New(t testing.TB, options ...Option) (*Driver, error) {
	t.Helper()

	opts := DefaultOptions()

	for _, opt := range options {
		if opt != nil {
			opt(&opts)
		}
	}

	if opts.Timeout <= 0 {
		opts.Timeout = defaultTimeout
	}

	opts.BaseURL = strings.TrimRight(strings.TrimSpace(opts.BaseURL), "/")

	if err := validateBaseURL(opts.BaseURL); err != nil {
		return nil, err
	}

	d := &Driver{
		t:    t,
		opts: opts,
		caps: browser.Capabilities{
			WaitFor:      true,
			Interactions: true,
			JavaScript:   true,
			Dialogs:      true,
			Screenshot:   true,
			HTML:         true,
		},
	}

	if err := d.start(); err != nil {
		return nil, err
	}

	t.Cleanup(func() { _ = d.Close() })

	return d, nil
}

func validateBaseURL(raw string) error {
	if raw == "" {
		return nil
	}

	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return fmt.Errorf("webtest/browser/chromedp: invalid base URL %q", raw)
	}

	return nil
}

func (d *Driver) start() error {
	parent := context.Background()

	contextOpts := []chromedp.ContextOption{}

	if d.opts.Debug {
		contextOpts = append(contextOpts, chromedp.WithDebugf(func(format string, args ...any) {
			d.t.Logf("chromedp: "+format, args...)
		}))
	}

	var (
		ctx    context.Context
		cancel context.CancelFunc
	)

	if d.opts.RemoteURL != "" {
		remoteCtx, remoteCancel := remote.NewAllocator(parent, d.opts.RemoteURL,
			remote.WithDialTimeout(d.opts.Timeout))

		ctx, cancel = chromedp.NewContext(remoteCtx, contextOpts...)
		d.ctx = ctx
		d.cancel = func() {
			cancel()
			remoteCancel()
		}
	} else {
		executable, err := findExecutable(d.opts.ExecutablePath)
		if err != nil {
			return fmt.Errorf("%w: %v", ErrBrowserUnavailable, err)
		}

		d.opts.ExecutablePath = executable

		allocOpts := append([]chromedp.ExecAllocatorOption{}, chromedp.DefaultExecAllocatorOptions[:]...)
		allocOpts = append(allocOpts, chromedp.ExecPath(executable))

		if !d.opts.Headless {
			allocOpts = append(allocOpts, chromedp.VisibleWindow)
		}

		if d.opts.Debug {
			allocOpts = append(allocOpts, chromedp.CombinedOutput(browserLogWriter{t: d.t}))
		}

		allocCtx, allocCancel := chromedp.NewExecAllocator(parent, allocOpts...)

		ctx, cancel = chromedp.NewContext(allocCtx, contextOpts...)
		d.ctx = ctx
		d.cancel = func() {
			cancel()
			allocCancel()
		}
	}

	// Start the browser and attach the tab now, without a timeout on this
	// first Run: chromedp ties the browser process lifetime to this context.
	if err := chromedp.Do(ctx); err != nil {
		d.cancel()
		d.ctx = nil
		d.cancel = nil

		if d.opts.RemoteURL != "" {
			return fmt.Errorf("webtest/browser/chromedp: attach remote browser: %w", err)
		}

		return fmt.Errorf("webtest/browser/chromedp: launch browser: %w", err)
	}

	return nil
}

// Close shuts down the browser or detaches from the remote browser. It is
// idempotent and safe to call after New's cleanup.
func (d *Driver) Close() error {
	d.mu.Lock()
	if d.closed {
		d.mu.Unlock()

		return nil
	}

	d.closed = true
	cancel := d.cancel
	d.mu.Unlock()

	if cancel != nil {
		cancel()
	}

	return nil
}

// Capabilities reports the browser-only operations this adapter supports.
func (d *Driver) Capabilities() browser.Capabilities { return d.caps }

// Options returns the resolved driver-agnostic options.
func (d *Driver) Options() browser.Options { return d.opts.Options }

// Config returns the full adapter options, including ExecutablePath and
// RemoteURL.
func (d *Driver) Config() Options { return d.opts }

// Visit navigates to path, resolving relative paths against BaseURL, and
// records the response status.
func (d *Driver) Visit(path string) {
	d.t.Helper()

	if err := d.visit(path); err != nil {
		d.t.Fatalf("webtest/browser/chromedp: visit %q: %v\n%s", path, err, d.Dump())
	}
}

func (d *Driver) visit(path string) error {
	target, err := d.resolve(path)
	if err != nil {
		return err
	}

	ctx, cancel := d.actionContext()
	defer cancel()

	resp, err := chromedp.Run(ctx, chromedp.NavigateResponse(target))
	if err != nil {
		return err
	}

	d.mu.Lock()
	d.lastPath = path
	d.navigated = true
	if resp != nil {
		d.lastStat = int(resp.Status)
	}
	d.mu.Unlock()

	return nil
}

func (d *Driver) resolve(path string) (string, error) {
	if path == "" {
		if d.opts.BaseURL == "" {
			return "", errors.New("empty path with no BaseURL")
		}

		return d.opts.BaseURL, nil
	}

	if u, err := url.Parse(path); err == nil && u.IsAbs() {
		return path, nil
	}

	if d.opts.BaseURL == "" {
		return "", fmt.Errorf("relative path %q requires BaseURL", path)
	}

	if strings.HasPrefix(path, "/") || strings.HasPrefix(path, "?") {
		return d.opts.BaseURL + path, nil
	}

	return d.opts.BaseURL + "/" + path, nil
}

// CurrentPath returns the path of the most recent Visit (the requested path,
// not a redirect target) or form submission's final URL path.
func (d *Driver) CurrentPath() string {
	d.mu.Lock()
	defer d.mu.Unlock()

	return d.lastPath
}

// Status returns the last navigation's HTTP status code.
func (d *Driver) Status() int {
	d.t.Helper()
	d.requireNavigation()

	d.mu.Lock()
	defer d.mu.Unlock()

	return d.lastStat
}

func (d *Driver) requireNavigation() {
	d.t.Helper()

	d.mu.Lock()
	navigated := d.navigated
	d.mu.Unlock()

	if !navigated {
		d.t.Fatal("webtest/browser/chromedp: no navigation has been sent yet")
	}
}

// Body returns the current rendered document's outer HTML.
func (d *Driver) Body() string {
	d.t.Helper()

	body, err := d.rawHTML()
	if err != nil {
		d.t.Fatalf("webtest/browser/chromedp: read body: %v\n%s", err, d.Dump())
	}

	return body
}

// Query returns the portable Element view of QueryElement(selector).
func (d *Driver) Query(selector string) webtest.Element {
	return d.QueryElement(selector)
}

// QueryElement returns a browser-capable Element for the CSS selector.
func (d *Driver) QueryElement(selector string) browser.Element {
	return &element{
		driver:   d,
		selector: selector,
		expr:     "Array.from(document.querySelectorAll(" + jsString(selector) + "))",
	}
}

// AssertSee asserts the rendered document contains text.
func (d *Driver) AssertSee(text string) {
	d.t.Helper()

	if !strings.Contains(d.Body(), text) {
		d.failf(`body missing %q`, text)
	}
}

// AssertNotSee asserts the rendered document does not contain text.
func (d *Driver) AssertNotSee(text string) {
	d.t.Helper()

	if strings.Contains(d.Body(), text) {
		d.failf(`body unexpectedly contains %q`, text)
	}
}

// SubmitForm fills form values and submits the named form in the browser,
// waiting for the resulting navigation. An empty selector creates and submits
// a POST form to the current URL path with the given values.
func (d *Driver) SubmitForm(formSelector string, form url.Values) {
	d.t.Helper()

	if !d.caps.Supports(browser.CapabilityInteractions) {
		d.t.Fatalf("%v", d.caps.Require(browser.CapabilityInteractions))
	}

	script, err := submitFormScript(formSelector, form)
	if err != nil {
		d.t.Fatalf("webtest/browser/chromedp: submit form %q: build script: %v", formSelector, err)
	}

	ctx, cancel := d.actionContext()
	defer cancel()

	resp, err := chromedp.RunResponse(ctx, chromedp.Evaluate[chromedp.Void](script))
	if err != nil {
		d.t.Fatalf("webtest/browser/chromedp: submit form %q: %v\n%s", formSelector, err, d.Dump())
	}

	d.mu.Lock()
	d.navigated = true
	if resp != nil {
		d.lastStat = int(resp.Status)
		if u, parseErr := url.Parse(resp.URL); parseErr == nil && u.Path != "" {
			d.lastPath = u.RequestURI()
		}
	}
	d.mu.Unlock()
}

func submitFormScript(formSelector string, form url.Values) (string, error) {
	values := map[string][]string{}
	for name, vals := range form {
		values[name] = append([]string(nil), vals...)
	}

	selJSON, err := json.Marshal(formSelector)
	if err != nil {
		return "", err
	}

	valsJSON, err := json.Marshal(values)
	if err != nil {
		return "", err
	}

	script := `(function(selector, values) {
  function addHidden(form, name, value) {
    const input = document.createElement('input');
    input.type = 'hidden';
    input.name = name;
    input.value = value;
    form.appendChild(input);
  }
  function applyValues(form, values) {
    for (const [name, vals] of Object.entries(values || {})) {
      const controls = Array.from(form.elements).filter((el) => el.name === name);
      if (controls.length === 0) {
        for (const value of vals) addHidden(form, name, value);
        continue;
      }
      for (const control of controls) {
        if (control.type === 'checkbox' || control.type === 'radio') {
          control.checked = vals.includes(control.value);
        } else if (control.tagName === 'SELECT') {
          for (const option of control.options) {
            option.selected = vals.includes(option.value);
          }
        } else {
          control.value = vals.length > 0 ? vals[0] : '';
        }
        control.dispatchEvent(new Event('input', {bubbles: true}));
        control.dispatchEvent(new Event('change', {bubbles: true}));
      }
    }
  }
  if (!selector) {
    const form = document.createElement('form');
    form.method = 'POST';
    form.action = window.location.pathname + window.location.search;
    form.style.display = 'none';
    applyValues(form, values);
    document.body.appendChild(form);
    form.requestSubmit();
    return true;
  }
  const target = document.querySelector(selector);
  if (!target) throw new Error('form selector matched no elements: ' + selector);
  const form = target.tagName === 'FORM' ? target : target.closest('form');
  if (!form) throw new Error('form selector matched no form: ' + selector);
  applyValues(form, values);
  form.requestSubmit();
  return true;
})(` + string(selJSON) + `, ` + string(valsJSON) + `)`

	return script, nil
}

// WaitFor waits until selector exists and is visible.
func (d *Driver) WaitFor(selector string) error {
	if err := d.caps.Require(browser.CapabilityWaitFor); err != nil {
		return err
	}

	return d.QueryElement(selector).WaitFor()
}

// Click clicks the first element matching selector through the browser.
func (d *Driver) Click(selector string) error {
	if err := d.caps.Require(browser.CapabilityInteractions); err != nil {
		return err
	}

	return d.QueryElement(selector).Click()
}

// Fill sets value on the first element matching selector and dispatches
// input/change events.
func (d *Driver) Fill(selector, value string) error {
	if err := d.caps.Require(browser.CapabilityInteractions); err != nil {
		return err
	}

	return d.QueryElement(selector).Fill(value)
}

// Evaluate runs script in the page and returns its JSON-decoded result.
func (d *Driver) Evaluate(script string) (any, error) {
	if err := d.caps.Require(browser.CapabilityJavaScript); err != nil {
		return nil, err
	}

	ctx, cancel := d.actionContext()
	defer cancel()

	out, err := chromedp.Run(ctx, chromedp.Evaluate[any](script, chromedp.EvalAwaitPromise))
	if err != nil {
		return nil, fmt.Errorf("evaluate script: %w", err)
	}

	return out, nil
}

// Screenshot captures a PNG screenshot of the viewport.
func (d *Driver) Screenshot() ([]byte, error) {
	if err := d.caps.Require(browser.CapabilityScreenshot); err != nil {
		return nil, err
	}

	ctx, cancel := d.actionContext()
	defer cancel()

	png, err := chromedp.Run(ctx, chromedp.CaptureScreenshot())
	if err != nil {
		return nil, fmt.Errorf("screenshot: %w", err)
	}

	return png, nil
}

// HTML returns the rendered document's outer HTML.
func (d *Driver) HTML() (string, error) {
	if err := d.caps.Require(browser.CapabilityHTML); err != nil {
		return "", err
	}

	return d.rawHTML()
}

// HandleDialog accepts or dismisses the open JavaScript dialog.
func (d *Driver) HandleDialog(accept bool) error {
	if err := d.caps.Require(browser.CapabilityDialogs); err != nil {
		return err
	}

	ctx, cancel := d.actionContext()
	defer cancel()

	if _, err := chromedp.Call(ctx, page.HandleJavaScriptDialog, page.HandleJavaScriptDialogParams{
		Accept: accept,
	}); err != nil {
		return fmt.Errorf("handle dialog: %w", err)
	}

	return nil
}

func (d *Driver) rawHTML() (string, error) {
	ctx, cancel := d.actionContext()
	defer cancel()

	html, err := chromedp.Run(ctx, chromedp.Evaluate[string](
		`document.documentElement ? document.documentElement.outerHTML : ''`))
	if err != nil {
		return "", err
	}

	return html, nil
}

// Dump returns a bounded diagnostic of the last browser page: path, status,
// and rendered HTML. Headers and cookies are never included.
func (d *Driver) Dump() string {
	d.t.Helper()

	d.mu.Lock()
	path := d.lastPath
	status := d.lastStat
	d.mu.Unlock()

	if path == "" {
		path = "(no navigation)"
	}

	body := d.safeHTML()

	return fmt.Sprintf("last browser page: %s -> %d\nbody:\n%s", path, status, bounded(body))
}

func (d *Driver) safeHTML() string {
	ctx, cancel := d.actionContextWith(min(d.opts.Timeout, 2*time.Second))
	defer cancel()

	html, err := chromedp.Run(ctx, chromedp.Evaluate[string](
		`document.documentElement ? document.documentElement.outerHTML : ''`))
	if err != nil {
		return fmt.Sprintf("<unavailable: %v>", err)
	}

	return html
}

func bounded(body string) string {
	if len(body) <= maxDumpBytes {
		return body
	}

	prefix := body[:maxDumpBytes]
	for len(prefix) > 0 && !utf8.ValidString(prefix) {
		prefix = prefix[:len(prefix)-1]
	}

	return fmt.Sprintf("%s\n... (truncated, %d bytes total)", prefix, len(body))
}

func (d *Driver) failf(format string, args ...any) {
	d.t.Helper()

	d.mu.Lock()
	path := d.lastPath
	d.mu.Unlock()

	if path == "" {
		path = "(no navigation)"
	}

	d.t.Errorf("%s: %s\n%s", path, fmt.Sprintf(format, args...), d.Dump())
}

func (d *Driver) actionContext() (context.Context, context.CancelFunc) {
	return d.actionContextWith(d.opts.Timeout)
}

func (d *Driver) actionContextWith(timeout time.Duration) (context.Context, context.CancelFunc) {
	if timeout <= 0 {
		return context.WithCancel(d.ctx)
	}

	return context.WithTimeout(d.ctx, timeout)
}

func jsString(s string) string {
	data, err := json.Marshal(s)
	if err != nil {
		return `""`
	}

	return string(data)
}

type browserLogWriter struct {
	t testing.TB
}

func (w browserLogWriter) Write(p []byte) (int, error) {
	if line := strings.TrimSpace(string(p)); line != "" {
		w.t.Logf("browser: %s", line)
	}

	return len(p), nil
}

var _ io.Writer = browserLogWriter{}

// findExecutable resolves an explicit path or discovers an installed
// Chrome-family browser. It never downloads a browser.
func findExecutable(configured string) (string, error) {
	if configured != "" {
		path, err := exec.LookPath(configured)
		if err != nil {
			clean := filepath.Clean(configured)
			info, statErr := os.Stat(clean)
			if statErr != nil || info.IsDir() {
				return "", fmt.Errorf("configured browser executable %q not found", configured)
			}

			return clean, nil
		}

		return path, nil
	}

	for _, candidate := range executableCandidates() {
		path, err := exec.LookPath(candidate)
		if err == nil {
			return path, nil
		}

		if filepath.IsAbs(candidate) {
			if info, statErr := os.Stat(candidate); statErr == nil && !info.IsDir() {
				return candidate, nil
			}
		}
	}

	return "", errors.New("no Chrome/Chromium/Edge/Brave executable found; install one or set WithExecutablePath/WithRemoteURL")
}

func executableCandidates() []string {
	home, _ := os.UserHomeDir()

	switch runtime.GOOS {
	case "darwin":
		candidates := []string{
			"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
			"/Applications/Chromium.app/Contents/MacOS/Chromium",
			"/Applications/Microsoft Edge.app/Contents/MacOS/Microsoft Edge",
			"/Applications/Brave Browser.app/Contents/MacOS/Brave Browser",
			"google-chrome",
			"chromium",
			"chromium-browser",
			"brave-browser",
			"microsoft-edge",
		}

		if home != "" {
			candidates = append(candidates,
				filepath.Join(home, "Applications/Google Chrome.app/Contents/MacOS/Google Chrome"),
				filepath.Join(home, "Applications/Chromium.app/Contents/MacOS/Chromium"),
				filepath.Join(home, "Applications/Microsoft Edge.app/Contents/MacOS/Microsoft Edge"),
				filepath.Join(home, "Applications/Brave Browser.app/Contents/MacOS/Brave Browser"),
			)
		}

		return candidates
	case "windows":
		programFiles := os.Getenv("ProgramFiles")
		programFilesX86 := os.Getenv("ProgramFiles(x86)")
		localAppData := os.Getenv("LOCALAPPDATA")

		candidates := []string{
			"chrome",
			"chrome.exe",
			"msedge",
			"msedge.exe",
		}

		for _, root := range []string{programFiles, programFilesX86} {
			if root == "" {
				continue
			}

			candidates = append(candidates,
				filepath.Join(root, `Google\Chrome\Application\chrome.exe`),
				filepath.Join(root, `Microsoft\Edge\Application\msedge.exe`),
				filepath.Join(root, `BraveSoftware\Brave-Browser\Application\brave.exe`),
			)
		}

		if localAppData != "" {
			candidates = append(candidates,
				filepath.Join(localAppData, `Google\Chrome\Application\chrome.exe`),
				filepath.Join(localAppData, `Chromium\Application\chrome.exe`),
			)
		}

		return candidates
	default:
		return []string{
			"google-chrome",
			"google-chrome-stable",
			"chromium",
			"chromium-browser",
			"microsoft-edge",
			"microsoft-edge-stable",
			"brave-browser",
			"brave",
			"/usr/bin/google-chrome",
			"/usr/local/bin/chrome",
			"/snap/bin/chromium",
		}
	}
}

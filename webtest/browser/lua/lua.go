// Package lua binds a hex/webtest/browser Driver to the portable "webtest" Lua
// page-object module from hex/webtest/lua.
//
// The binding installs the same require("webtest") module, page/element
// tables, and plain Lua page/action conventions as the HTTP tier, so the same
// Gherkin features, Lua global steps, and Lua page modules run over a
// webtest.Client or a real browser by choosing the module installation:
//
//	driver, err := chromedp.New(t, chromedp.WithBaseURL(baseURL))
//	if errors.Is(err, chromedp.ErrBrowserUnavailable) {
//	    t.Skip(err)
//	}
//	if err != nil {
//	    t.Fatal(err)
//	}
//
//	adapter := browserlua.NewAdapter(driver)
//	t.Cleanup(func() { _ = adapter.Close() })
//
//	suites, err := bddlua.LoadFS(t, features,
//	    bddlua.WithModules(adapter.Module()),
//	)
//
// For one-shot setup, browserlua.New(browserlua.Bindings{Driver: driver})
// returns the same descriptor. Browser-only methods (wait_for, click,
// element fill, evaluate, handle_dialog, screenshot, html, and dump) are
// delegated to the TASK-97 browser.Driver contract and gated by its declared
// Capabilities. Failed browser interactions append the driver's bounded Dump
// diagnostic; Adapter.Close shuts down the wrapped driver when it implements
// io.Closer. See decision-16, decision-26, and ADR-0035.
package lua

import (
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
	"unicode/utf8"

	hexlua "github.com/jordanbrauer/hex/lua"
	"github.com/jordanbrauer/hex/webtest"
	"github.com/jordanbrauer/hex/webtest/browser"
	webtestlua "github.com/jordanbrauer/hex/webtest/lua"
)

// maxDumpBytes bounds diagnostics returned from Driver.Dump and appended to
// browser interaction errors.
const maxDumpBytes = 2048

// Bindings configures the browser-tier `webtest` Lua module. New never
// dereferences Driver, so New(Bindings{}) builds the complete module
// descriptor for schema and stub inspection without a live browser.
type Bindings struct {
	// Driver is the browser-tier transport. It satisfies the portable
	// webtest.Driver seam and supplies the TASK-97 browser capabilities. Use
	// NewAdapter when you also want an explicit Close lifecycle over the
	// driver.
	Driver browser.Driver
}

// New returns the portable `webtest` module descriptor bound to b.Driver with
// browser-only capabilities delegated to the TASK-97 browser driver. It never
// dereferences b.Driver at construction time; New(Bindings{}) matches the
// unbound HTTP descriptor.
func New(b Bindings) *hexlua.Module {
	if b.Driver == nil {
		return webtestlua.New(webtestlua.Bindings{})
	}

	return NewAdapter(b.Driver).Module()
}

// Adapter binds one browser.Driver to the portable webtest Lua module and owns
// optional browser cleanup. It implements webtestlua.CapabilityDriver and
// webtestlua.DiagnosticsDriver over the TASK-97 contract, wraps the driver's
// Query/QueryElement so narrowed elements keep browser operations, and bounds
// diagnostics on errors and page:dump.
type Adapter struct {
	driver    browser.Driver
	transport *driverTransport

	mu       sync.Mutex
	closed   bool
	closeErr error
}

var (
	_ webtestlua.CapabilityDriver  = (*Adapter)(nil)
	_ webtestlua.DiagnosticsDriver = (*Adapter)(nil)
)

// NewAdapter wraps driver for the portable webtest Lua module. A nil driver is
// tolerated for descriptor inspection; calls that need the browser report an
// error instead of panicking. Close closes the underlying driver when it
// implements io.Closer.
func NewAdapter(driver browser.Driver) *Adapter {
	a := &Adapter{driver: driver}
	if driver != nil {
		a.transport = &driverTransport{Driver: driver, adapter: a}
	}

	return a
}

// Module returns the portable `webtest` module descriptor bound to the
// adapter. Install it with bddlua.WithModules or hex/lua directly.
func (a *Adapter) Module() *hexlua.Module {
	if a == nil || a.driver == nil {
		return webtestlua.New(webtestlua.Bindings{})
	}

	return webtestlua.New(webtestlua.Bindings{
		Driver:  a.transport,
		Browser: a,
	})
}

// Driver returns the wrapped browser driver, or nil for an empty adapter.
func (a *Adapter) Driver() browser.Driver {
	if a == nil {
		return nil
	}

	return a.driver
}

// Capabilities reports the browser-only operations the wrapped driver
// supports. An empty adapter supports none.
func (a *Adapter) Capabilities() browser.Capabilities {
	if a == nil || a.driver == nil {
		return browser.Capabilities{}
	}

	return a.driver.Capabilities()
}

// Dump returns the wrapped driver's bounded failure diagnostic, capped to a
// small UTF-8-safe prefix plus a truncation marker. An empty adapter, or a
// driver with an empty dump, returns "".
func (a *Adapter) Dump() string {
	if a == nil || a.driver == nil {
		return ""
	}

	return bounded(a.driver.Dump())
}

// Close closes the wrapped browser driver when it implements io.Closer. It is
// idempotent and returns the first close error on every subsequent call.
func (a *Adapter) Close() error {
	if a == nil {
		return nil
	}

	a.mu.Lock()
	defer a.mu.Unlock()

	if a.closed {
		return a.closeErr
	}

	a.closed = true

	if closer, ok := a.driver.(io.Closer); ok {
		a.closeErr = closer.Close()
	}

	return a.closeErr
}

// WaitFor waits until selector exists and is visible.
func (a *Adapter) WaitFor(selector string) error {
	if err := a.require(browser.CapabilityWaitFor); err != nil {
		return err
	}

	return a.wrapErr(a.driver.WaitFor(selector))
}

// Click clicks the first element matching selector through the browser.
func (a *Adapter) Click(selector string) error {
	if err := a.require(browser.CapabilityInteractions); err != nil {
		return err
	}

	return a.wrapErr(a.driver.Click(selector))
}

// Evaluate runs script in the page and returns its JSON-decoded result.
func (a *Adapter) Evaluate(script string) (any, error) {
	if err := a.require(browser.CapabilityJavaScript); err != nil {
		return nil, err
	}

	result, err := a.driver.Evaluate(script)
	if err != nil {
		return nil, a.wrapErr(err)
	}

	return result, nil
}

// HandleDialog accepts or dismisses the open JavaScript dialog.
func (a *Adapter) HandleDialog(accept bool) error {
	if err := a.require(browser.CapabilityDialogs); err != nil {
		return err
	}

	return a.wrapErr(a.driver.HandleDialog(accept))
}

// Screenshot captures a PNG screenshot of the viewport.
func (a *Adapter) Screenshot() ([]byte, error) {
	if err := a.require(browser.CapabilityScreenshot); err != nil {
		return nil, err
	}

	data, err := a.driver.Screenshot()
	if err != nil {
		return nil, a.wrapErr(err)
	}

	return data, nil
}

// HTML returns the rendered document's outer HTML.
func (a *Adapter) HTML() (string, error) {
	if err := a.require(browser.CapabilityHTML); err != nil {
		return "", err
	}

	html, err := a.driver.HTML()
	if err != nil {
		return "", a.wrapErr(err)
	}

	return html, nil
}

// require checks the driver is present and advertises capability.
func (a *Adapter) require(capability browser.Capability) error {
	if a == nil || a.driver == nil {
		return errors.New("webtest/browser/lua: no browser driver configured")
	}

	return a.driver.Capabilities().Require(capability)
}

// wrapErr appends the bounded browser dump to a failed interaction while
// preserving sentinel matching. Unsupported-capability errors are returned
// unchanged so gating stays crisp and skippable.
func (a *Adapter) wrapErr(err error) error {
	if err == nil || errors.Is(err, browser.ErrUnsupportedCapability) {
		return err
	}

	dump := a.Dump()
	if dump == "" {
		return err
	}

	return fmt.Errorf("%w\n%s", err, dump)
}

// driverTransport adapts a browser.Driver to the portable webtest.Driver seam
// while keeping Query/QueryElement results browser-capable after narrowing.
type driverTransport struct {
	browser.Driver
	adapter *Adapter
}

var (
	_ webtest.Driver = (*driverTransport)(nil)
	_ browser.Driver = (*driverTransport)(nil)
)

// Query returns the browser-capable Element wrapper for selector.
func (t *driverTransport) Query(selector string) webtest.Element {
	return t.QueryElement(selector)
}

// QueryElement returns the wrapped browser Element for selector.
func (t *driverTransport) QueryElement(selector string) browser.Element {
	element := t.Driver.QueryElement(selector)
	if element == nil {
		return nil
	}

	return wrapBrowserElement(t.adapter, element)
}

// Dump returns the adapter's bounded diagnostic rather than the raw driver
// dump.
func (t *driverTransport) Dump() string {
	return t.adapter.Dump()
}

// elementAdapter wraps a TASK-97 browser.Element as both a portable
// webtest.Element and a browser.Element so assertion chains keep browser
// operations. Narrowed results that do not implement browser.Element keep the
// portable assertions and report unsupported browser operations clearly.
type elementAdapter struct {
	adapter *Adapter
	element webtest.Element
	browser browser.Element
}

var (
	_ webtest.Element = (*elementAdapter)(nil)
	_ browser.Element = (*elementAdapter)(nil)
)

// wrapBrowserElement wraps a browser Element for the Lua module.
func wrapBrowserElement(adapter *Adapter, element browser.Element) browser.Element {
	if element == nil {
		return nil
	}

	wrapped, _ := wrapElement(adapter, element).(*elementAdapter)

	return wrapped
}

// wrapElement wraps a portable Element result, preserving browser operations
// when the underlying value implements browser.Element.
func wrapElement(adapter *Adapter, element webtest.Element) webtest.Element {
	if element == nil {
		return nil
	}

	if wrapped, ok := element.(*elementAdapter); ok {
		return wrapped
	}

	wrapped := &elementAdapter{adapter: adapter, element: element}

	if browserElement, ok := element.(browser.Element); ok {
		wrapped.browser = browserElement
	}

	return wrapped
}

// Exists asserts at least one element matches the selector.
func (e *elementAdapter) Exists() webtest.Element {
	return wrapElement(e.adapter, e.element.Exists())
}

// DoesNotExist asserts no elements match the selector.
func (e *elementAdapter) DoesNotExist() webtest.Element {
	return wrapElement(e.adapter, e.element.DoesNotExist())
}

// Count asserts the selection contains exactly n elements.
func (e *elementAdapter) Count(n int) webtest.Element {
	return wrapElement(e.adapter, e.element.Count(n))
}

// HasText asserts the selected elements' combined text contains substring.
func (e *elementAdapter) HasText(substring string) webtest.Element {
	return wrapElement(e.adapter, e.element.HasText(substring))
}

// HasExactText asserts the selected elements' trimmed combined text equals want.
func (e *elementAdapter) HasExactText(want string) webtest.Element {
	return wrapElement(e.adapter, e.element.HasExactText(want))
}

// HasClass asserts any matched element has the CSS class.
func (e *elementAdapter) HasClass(class string) webtest.Element {
	return wrapElement(e.adapter, e.element.HasClass(class))
}

// HasAttribute asserts the first matched element has attribute name.
func (e *elementAdapter) HasAttribute(name string) webtest.Element {
	return wrapElement(e.adapter, e.element.HasAttribute(name))
}

// HasAttributeValue asserts the first matched element's attribute equals want.
func (e *elementAdapter) HasAttributeValue(name, want string) webtest.Element {
	return wrapElement(e.adapter, e.element.HasAttributeValue(name, want))
}

// Attr returns the named attribute of the first matched element, or "".
func (e *elementAdapter) Attr(name string) string {
	return e.element.Attr(name)
}

// Text returns the combined text content of the matched elements.
func (e *elementAdapter) Text() string {
	return e.element.Text()
}

// Find scopes a descendant query inside the current selection.
func (e *elementAdapter) Find(selector string) webtest.Element {
	return wrapElement(e.adapter, e.element.Find(selector))
}

// First narrows the selection to the first matched element.
func (e *elementAdapter) First() webtest.Element {
	return wrapElement(e.adapter, e.element.First())
}

// Nth narrows the selection to the nth (0-indexed) matched element.
func (e *elementAdapter) Nth(n int) webtest.Element {
	return wrapElement(e.adapter, e.element.Nth(n))
}

// WaitFor waits until a matching element exists and is visible.
func (e *elementAdapter) WaitFor() error {
	if err := e.adapter.require(browser.CapabilityWaitFor); err != nil {
		return err
	}

	if e.browser == nil {
		return fmt.Errorf("%w: element wait_for requires a browser element", browser.ErrUnsupportedCapability)
	}

	return e.adapter.wrapErr(e.browser.WaitFor())
}

// Click clicks the first matching element through the browser.
func (e *elementAdapter) Click() error {
	if err := e.adapter.require(browser.CapabilityInteractions); err != nil {
		return err
	}

	if e.browser == nil {
		return fmt.Errorf("%w: element click requires a browser element", browser.ErrUnsupportedCapability)
	}

	return e.adapter.wrapErr(e.browser.Click())
}

// Fill sets value on the first matching element and dispatches input/change
// events.
func (e *elementAdapter) Fill(value string) error {
	if err := e.adapter.require(browser.CapabilityInteractions); err != nil {
		return err
	}

	if e.browser == nil {
		return fmt.Errorf("%w: element fill requires a browser element", browser.ErrUnsupportedCapability)
	}

	return e.adapter.wrapErr(e.browser.Fill(value))
}

// HTML returns the first matching element's outer HTML.
func (e *elementAdapter) HTML() (string, error) {
	if err := e.adapter.require(browser.CapabilityHTML); err != nil {
		return "", err
	}

	if e.browser == nil {
		return "", fmt.Errorf("%w: element html requires a browser element", browser.ErrUnsupportedCapability)
	}

	html, err := e.browser.HTML()
	if err != nil {
		return "", e.adapter.wrapErr(err)
	}

	return html, nil
}

// bounded trims s to maxDumpBytes on a UTF-8 boundary and appends a truncation
// marker, matching the TASK-97 diagnostic shape.
func bounded(s string) string {
	if len(s) <= maxDumpBytes {
		return s
	}

	prefix := s[:maxDumpBytes]
	for len(prefix) > 0 && !utf8.ValidString(prefix) {
		prefix = prefix[:len(prefix)-1]
	}

	return fmt.Sprintf("%s\n... (truncated, %d bytes total)", strings.TrimRight(prefix, "\n"), len(s))
}

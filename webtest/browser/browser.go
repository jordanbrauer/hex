// Package browser defines the portable browser-tier acceptance contract for
// hex/webtest: the driver-agnostic Driver, Element, Page, Options and
// Capabilities types shared by real-browser adapters and future Lua bindings.
//
// The portable half embeds webtest.Driver and webtest.Element, so the same page
// objects and Gherkin step vocabulary run against the in-process HTTP tier and
// a driven browser. Browser-only operations — waiting for elements, clicks and
// form-field interactions, JavaScript evaluation, dialogs, screenshots, and raw
// HTML extraction — are declared explicitly and gated on Capabilities so a
// driver (or the HTTP tier) can report what it supports instead of silently
// failing.
//
// The first adapter is hex/webtest/browser/chromedp, which drives an installed
// Chrome-family browser over CDP. See ADR-0035 and decision-16.
package browser

import (
	"errors"
	"fmt"
	"time"

	"github.com/jordanbrauer/hex/webtest"
)

// ErrUnsupportedCapability is the sentinel error a driver returns when a
// browser-only operation is called without the required capability.
var ErrUnsupportedCapability = errors.New("webtest/browser: unsupported capability")

// Capability names one browser-only operation. Portable operations
// (Visit/Fill/Submit/Find/See/NotSee/Status/CurrentPath) are not capability
// names; they are part of webtest.Driver.
type Capability string

const (
	// CapabilityWaitFor waits for an element to exist and be visible.
	CapabilityWaitFor Capability = "wait_for"
	// CapabilityInteractions covers clicks, JS-backed clicks, and input fills.
	CapabilityInteractions Capability = "interactions"
	// CapabilityJavaScript covers evaluating JavaScript in the page.
	CapabilityJavaScript Capability = "javascript"
	// CapabilityDialogs covers accepting or dismissing JavaScript dialogs.
	CapabilityDialogs Capability = "dialogs"
	// CapabilityScreenshot covers capturing a PNG screenshot of the viewport.
	CapabilityScreenshot Capability = "screenshot"
	// CapabilityHTML covers extracting raw rendered HTML beyond the portable
	// Body() string.
	CapabilityHTML Capability = "html"
)

// Capabilities describes the browser-only operations a Driver supports.
// The zero value supports none, which is the right default for an HTTP-only
// driver or a limited adapter.
type Capabilities struct {
	WaitFor      bool
	Interactions bool
	JavaScript   bool
	Dialogs      bool
	Screenshot   bool
	HTML         bool
}

// Supports reports whether c includes capability cap.
func (c Capabilities) Supports(capability Capability) bool {
	switch capability {
	case CapabilityWaitFor:
		return c.WaitFor
	case CapabilityInteractions:
		return c.Interactions
	case CapabilityJavaScript:
		return c.JavaScript
	case CapabilityDialogs:
		return c.Dialogs
	case CapabilityScreenshot:
		return c.Screenshot
	case CapabilityHTML:
		return c.HTML
	default:
		return false
	}
}

// Require returns nil when c supports cap and a wrapped
// ErrUnsupportedCapability error otherwise.
func (c Capabilities) Require(capability Capability) error {
	if c.Supports(capability) {
		return nil
	}

	return fmt.Errorf("%w: %s", ErrUnsupportedCapability, capability)
}

// List returns the supported capabilities in a stable order.
func (c Capabilities) List() []Capability {
	all := []Capability{
		CapabilityWaitFor,
		CapabilityInteractions,
		CapabilityJavaScript,
		CapabilityDialogs,
		CapabilityScreenshot,
		CapabilityHTML,
	}

	out := make([]Capability, 0, len(all))

	for _, capability := range all {
		if c.Supports(capability) {
			out = append(out, capability)
		}
	}

	return out
}

// Options are the driver-agnostic browser settings every adapter accepts.
// Adapters may layer their own executable/remote-attach options on top.
type Options struct {
	// BaseURL is the root URL relative Visit paths resolve against. Empty
	// requires absolute URLs.
	BaseURL string

	// Headless runs the browser without a visible window. Drivers default
	// this to true for CI.
	Headless bool

	// Timeout bounds an individual browser action. Zero means the adapter
	// default.
	Timeout time.Duration

	// Debug enables adapter-specific browser logging.
	Debug bool
}

// DefaultOptions returns the portable defaults: headless with a 30-second
// per-action timeout.
func DefaultOptions() Options {
	return Options{
		Headless: true,
		Timeout:  30 * time.Second,
	}
}

// Driver is the portable browser-tier contract. It embeds webtest.Driver so
// Page objects written against the HTTP tier work unchanged over a browser,
// and adds capability-gated browser-only operations plus a browser-capable
// query that returns Element (rather than only webtest.Element).
//
// Implementations are not goroutine-safe: one driver drives one browser tab
// for one scenario or test.
type Driver interface {
	webtest.Driver

	// Capabilities reports the browser-only operations this driver supports.
	Capabilities() Capabilities
	// Options returns the resolved driver-agnostic options.
	Options() Options
	// QueryElement returns the browser-capable Element for selector. It is the
	// browser-tier counterpart to webtest.Driver.Query.
	QueryElement(selector string) Element
	// Dump returns a bounded failure diagnostic: the last navigation, status
	// code, and rendered HTML, never headers.
	Dump() string

	// WaitFor waits until selector exists and is visible.
	WaitFor(selector string) error
	// Click clicks the first element matching selector through the browser.
	Click(selector string) error
	// Fill sets value on the first element matching selector and dispatches
	// input/change events.
	Fill(selector, value string) error
	// Evaluate runs script in the page and returns its JSON-decoded result.
	Evaluate(script string) (any, error)
	// Screenshot captures a PNG screenshot of the viewport.
	Screenshot() ([]byte, error)
	// HTML returns the rendered document's outer HTML.
	HTML() (string, error)
	// HandleDialog accepts or dismisses the open JavaScript dialog.
	HandleDialog(accept bool) error
}

// Element is the browser-tier element query. It embeds webtest.Element so
// portable DOM assertions stay shared, and adds browser-only interactions.
type Element interface {
	webtest.Element

	// WaitFor waits until a matching element exists and is visible.
	WaitFor() error
	// Click clicks the first matching element through the browser.
	Click() error
	// Fill sets value on the first matching element and dispatches
	// input/change events.
	Fill(value string) error
	// HTML returns the first matching element's outer HTML.
	HTML() (string, error)
}

// Page is the browser-tier page object helper. It embeds webtest.Page so every
// portable method — Visit, Fill, Submit, SubmitForm, See, NotSee, Component,
// Path, Root — behaves identically over HTTP and browser drivers, and exposes
// browser-only operations with capability checks delegated to the driver.
type Page struct {
	*webtest.Page

	driver Driver
}

// NewPage returns a browser Page bound to driver for path, optionally scoped
// to the CSS selector root. A blank root searches the whole document.
func NewPage(driver Driver, path, root string) *Page {
	return &Page{
		Page:   webtest.NewPage(driver, path, root),
		driver: driver,
	}
}

// Driver returns the browser driver backing the page.
func (p *Page) Driver() Driver { return p.driver }

// Component returns a browser Page over the same driver and path scoped to
// root, mirroring webtest.Page.Component with the browser tier's return type.
func (p *Page) Component(root string) *Page {
	return &Page{Page: p.Page.Component(root), driver: p.driver}
}

// Visit navigates to the page's path and returns p for chaining.
func (p *Page) Visit() *Page {
	p.Page.Visit()

	return p
}

// Fill records a form field value for the next Submit or SubmitForm and
// returns p for chaining.
func (p *Page) Fill(field, value string) *Page {
	p.Page.Fill(field, value)

	return p
}

// Submit submits the filled fields as a url-encoded form to the page path and
// returns p for chaining.
func (p *Page) Submit() *Page {
	p.Page.Submit()

	return p
}

// SubmitForm submits the filled fields through formSelector and returns p.
func (p *Page) SubmitForm(formSelector string) *Page {
	p.Page.SubmitForm(formSelector)

	return p
}

// See asserts the rendered page contains text and returns p for chaining.
func (p *Page) See(text string) *Page {
	p.Page.See(text)

	return p
}

// NotSee asserts the rendered page does not contain text and returns p.
func (p *Page) NotSee(text string) *Page {
	p.Page.NotSee(text)

	return p
}

// Capabilities reports the backing driver's browser-only capabilities.
func (p *Page) Capabilities() Capabilities { return p.driver.Capabilities() }

// Find returns a browser-capable Element query scoped under the page's root
// selector, mirroring webtest.Page.Find.
func (p *Page) Find(selector string) Element {
	root := p.Root()

	switch {
	case root == "":
		return p.driver.QueryElement(selector)
	case selector == "":
		return p.driver.QueryElement(root)
	default:
		return p.driver.QueryElement(root + " " + selector)
	}
}

// WaitFor waits until selector (scoped under the page root) is visible.
func (p *Page) WaitFor(selector string) error {
	return p.Find(selector).WaitFor()
}

// Click clicks the first element matching selector in the page scope.
func (p *Page) Click(selector string) error {
	return p.Find(selector).Click()
}

// Evaluate runs script in the page and returns its JSON-decoded result.
func (p *Page) Evaluate(script string) (any, error) {
	return p.driver.Evaluate(script)
}

// Screenshot captures a PNG screenshot of the viewport.
func (p *Page) Screenshot() ([]byte, error) {
	return p.driver.Screenshot()
}

// HTML returns the rendered document's outer HTML.
func (p *Page) HTML() (string, error) {
	return p.driver.HTML()
}

// HandleDialog accepts or dismisses the open JavaScript dialog.
func (p *Page) HandleDialog(accept bool) error {
	return p.driver.HandleDialog(accept)
}

// Package lua exposes hex/webtest to Lua acceptance tests as the "webtest"
// module.
//
// The package is a descriptor-backed Lua binding (ADR-0026): its runtime
// table, generated Teal stub, and hex(3) section all derive from one New call.
// Install the module into a bdd/lua suite with WithModules or WithSetup, or
// into any hex/lua Environment directly:
//
//	local webtest = require("webtest")
//
//	local page, err = webtest.page("/widgets", "main.widgets-page")
//	if err != nil then
//	  error(err)
//	end
//
//	page:visit()
//	page:fill("name", "Gear"):submit_form("form.widget-form")
//	page:find(".flash"):has_text("Saved")
//	page:see("Gear"):not_see("error")
//
// Bindings.Driver is the transport seam: *webtest.Client implements
// webtest.Driver for the in-process HTTP tier (webtest.New) and already-running
// servers (webtest.NewURL), preserving the client's cookie jar, default
// request headers, and last-response state across every page action.
// webtest/browser.Driver implements the same seam later for real-browser
// tests.
//
// Pages and elements are plain Lua tables whose built-in methods are ordinary
// Lua functions over webtest.Page and webtest.Element. There is no class
// system: a page module returned from a test-owned features/pages file can add
// custom methods with plain Lua assignment, compose shared features/actions
// modules, and return self for chaining:
//
//	-- features/pages/widgets.lua
//	local webtest = require("webtest")
//	local auth = require("actions.auth")
//
//	local widgets = {}
//
//	function widgets.new()
//	  local page = webtest.page("/widgets", "main.widgets-page")
//
//	  function page:sign_in(token)
//	    auth.sign_in(self, token)
//	    return self:visit()
//	  end
//
//	  function page:create_widget(name)
//	    return self:visit():fill("name", name):submit_form("form.widget-form")
//	  end
//
//	  return page
//	end
//
//	return widgets
//
// The suite loader in hex/bdd/lua owns fs.FS discovery: pages under
// features/pages resolve via require("pages.<name>") and shared actions under
// features/actions resolve via require("actions.<name>"). The framework never
// embeds acceptance assets. Scenario state belongs in the global state table,
// which the suite clears before every scenario.
//
// Browser-only operations (wait_for, click, evaluate, dialogs, screenshots,
// rendered HTML, and bounded diagnostics) are capability-gated. The HTTP tier
// reports them as unsupported capability errors instead of panicking; a
// browser-tier binding supplies a Bindings.Browser implementation
// (CapabilityDriver, plus DiagnosticsDriver for page:dump) so the same page
// objects and feature files run over either transport.
package lua

import (
	"embed"

	hexlua "github.com/jordanbrauer/hex/lua"
	"github.com/jordanbrauer/hex/webtest"
	"github.com/jordanbrauer/hex/webtest/browser"
)

// TypeStub is the Teal .d.tl source describing the `webtest` module. It is
// generated from the New descriptor by `hex gen lua`: edit the descriptor
// below, then run `just lua`, rather than editing the file by hand.
//
//go:embed webtest.d.tl
var TypeStub string

//go:embed module.md
var moduleMD string

//go:embed docs/*.md
var docsFS embed.FS

// CapabilityDriver is the optional browser-capability seam a browser-tier
// binding supplies through Bindings.Browser. Its methods mirror the
// browser-only half of webtest/browser.Driver so a real browser driver or an
// adapter can plug into the same tier-agnostic Lua page API. HTTP-only
// bindings leave Bindings.Browser nil and every browser-only Lua method
// returns an error wrapping browser.ErrUnsupportedCapability.
type CapabilityDriver interface {
	// Capabilities reports the browser-only operations this driver supports.
	Capabilities() browser.Capabilities
	// WaitFor waits until selector exists and is visible.
	WaitFor(selector string) error
	// Click clicks the first element matching selector.
	Click(selector string) error
	// Evaluate runs script in the page and returns its JSON-decoded result.
	Evaluate(script string) (any, error)
	// HandleDialog accepts or dismisses the open JavaScript dialog.
	HandleDialog(accept bool) error
	// Screenshot captures a PNG screenshot of the viewport.
	Screenshot() ([]byte, error)
	// HTML returns the rendered document's outer HTML.
	HTML() (string, error)
}

// DiagnosticsDriver is the optional browser-diagnostics extension a
// CapabilityDriver may implement to expose a bounded failure diagnostic through
// page:dump. browser.Driver satisfies it through Dump() string.
type DiagnosticsDriver interface {
	// Dump returns a bounded diagnostic for the current browser page.
	Dump() string
}

// Bindings configures the `webtest` Lua module. New never dereferences a
// field, so New(Bindings{}) builds the descriptor for stub generation and
// schema inspection without a live driver.
type Bindings struct {
	// Driver is the transport the module and its page/element tables drive.
	// Use *webtest.Client from webtest.New or webtest.NewURL for the HTTP
	// tier; a browser driver satisfies webtest.Driver later. Required at
	// call time, not at descriptor-construction time.
	Driver webtest.Driver

	// Browser is the optional browser-capability binding. When nil the
	// HTTP tier's capability boundary applies: capabilities reports every
	// capability false and browser-only page/element methods return an
	// error wrapping browser.ErrUnsupportedCapability.
	Browser CapabilityDriver
}

// capabilityNames pairs the Lua-visible capability keys with the shared
// browser capability values they report.
var capabilityNames = []struct {
	name string
	cap  browser.Capability
}{
	{name: "wait_for", cap: browser.CapabilityWaitFor},
	{name: "interactions", cap: browser.CapabilityInteractions},
	{name: "javascript", cap: browser.CapabilityJavaScript},
	{name: "dialogs", cap: browser.CapabilityDialogs},
	{name: "screenshot", cap: browser.CapabilityScreenshot},
	{name: "html", cap: browser.CapabilityHTML},
}

// New returns the `webtest` module descriptor. It never dereferences Bindings
// or runs a handler, so New(Bindings{}) is safe and yields the complete module
// tree for schema and stub generation.
func New(b Bindings) *hexlua.Module {
	short, long := hexlua.ParseDoc(moduleMD)

	m := hexlua.NewModule("webtest")
	m.Short = short
	m.Long = long
	m.StubDoc = "Type stub for the `webtest` Lua page-object module installed by hex/webtest/lua."
	m.Stub = TypeStub

	declarePageRecord(m)
	declareElementRecord(m)

	return m.
		Func("page", b.page,
			hexlua.Doc(hexlua.FuncDoc(docsFS, "page")),
			hexlua.Params(
				hexlua.Required("path", "string"),
				hexlua.Optional("root", "string"),
			),
			hexlua.Returns("page", "any"),
		).
		Func("visit", b.visit,
			hexlua.Doc(hexlua.FuncDoc(docsFS, "visit")),
			hexlua.Params(hexlua.Required("path", "string")),
			hexlua.Returns("boolean", "any"),
		).
		Func("current_path", b.currentPath,
			hexlua.Doc(hexlua.FuncDoc(docsFS, "current_path")),
			hexlua.Returns("string", "any"),
		).
		Func("status", b.status,
			hexlua.Doc(hexlua.FuncDoc(docsFS, "status")),
			hexlua.Returns("integer", "any"),
		).
		Func("body", b.body,
			hexlua.Doc(hexlua.FuncDoc(docsFS, "body")),
			hexlua.Returns("string", "any"),
		).
		Func("find", b.find,
			hexlua.Doc(hexlua.FuncDoc(docsFS, "find")),
			hexlua.Params(hexlua.Required("selector", "string")),
			hexlua.Returns("element", "any"),
		).
		Func("see", b.see,
			hexlua.Doc(hexlua.FuncDoc(docsFS, "see")),
			hexlua.Params(hexlua.Required("text", "string")),
			hexlua.Returns("boolean", "any"),
		).
		Func("not_see", b.notSee,
			hexlua.Doc(hexlua.FuncDoc(docsFS, "not_see")),
			hexlua.Params(hexlua.Required("text", "string")),
			hexlua.Returns("boolean", "any"),
		).
		Func("header", b.header,
			hexlua.Doc(hexlua.FuncDoc(docsFS, "header")),
			hexlua.Params(
				hexlua.Required("name", "string"),
				hexlua.Required("value", "string"),
			),
			hexlua.Returns("boolean", "any"),
		).
		Func("capabilities", b.capabilities,
			hexlua.Doc(hexlua.FuncDoc(docsFS, "capabilities")),
			hexlua.Returns("{string:boolean}", "any"),
		)
}

// declarePageRecord registers the Teal record describing page method tables.
func declarePageRecord(m *hexlua.Module) {
	m.Record("page", hexlua.FuncDoc(docsFS, "record_page"),
		hexlua.RecordField{Name: "path", Type: "function(self: page): (string, any)"},
		hexlua.RecordField{Name: "root", Type: "function(self: page): (string, any)"},
		hexlua.RecordField{Name: "visit", Type: "function(self: page): (page, any)"},
		hexlua.RecordField{Name: "component", Type: "function(self: page, root: string): (page, any)"},
		hexlua.RecordField{Name: "find", Type: "function(self: page, selector: string): (element, any)"},
		hexlua.RecordField{Name: "fill", Type: "function(self: page, field: string, value: string): (page, any)"},
		hexlua.RecordField{Name: "submit", Type: "function(self: page): (page, any)"},
		hexlua.RecordField{Name: "submit_form", Type: "function(self: page, selector: string): (page, any)"},
		hexlua.RecordField{Name: "see", Type: "function(self: page, text: string): (page, any)"},
		hexlua.RecordField{Name: "not_see", Type: "function(self: page, text: string): (page, any)"},
		hexlua.RecordField{Name: "current_path", Type: "function(self: page): (string, any)"},
		hexlua.RecordField{Name: "status", Type: "function(self: page): (integer, any)"},
		hexlua.RecordField{Name: "body", Type: "function(self: page): (string, any)"},
		hexlua.RecordField{Name: "header", Type: "function(self: page, name: string, value: string): (page, any)"},
		hexlua.RecordField{Name: "wait_for", Type: "function(self: page, selector: string): (page, any)"},
		hexlua.RecordField{Name: "click", Type: "function(self: page, selector: string): (page, any)"},
		hexlua.RecordField{Name: "evaluate", Type: "function(self: page, script: string): (any, any)"},
		hexlua.RecordField{Name: "handle_dialog", Type: "function(self: page, accept: boolean): (page, any)"},
		hexlua.RecordField{Name: "screenshot", Type: "function(self: page): (string, any)"},
		hexlua.RecordField{Name: "html", Type: "function(self: page): (string, any)"},
		hexlua.RecordField{Name: "dump", Type: "function(self: page): (string, any)"},
	)
}

// declareElementRecord registers the Teal record describing element method
// tables.
func declareElementRecord(m *hexlua.Module) {
	m.Record("element", hexlua.FuncDoc(docsFS, "record_element"),
		hexlua.RecordField{Name: "exists", Type: "function(self: element): (element, any)"},
		hexlua.RecordField{Name: "does_not_exist", Type: "function(self: element): (element, any)"},
		hexlua.RecordField{Name: "count", Type: "function(self: element, n: integer): (element, any)"},
		hexlua.RecordField{Name: "has_text", Type: "function(self: element, substring: string): (element, any)"},
		hexlua.RecordField{Name: "has_exact_text", Type: "function(self: element, want: string): (element, any)"},
		hexlua.RecordField{Name: "has_class", Type: "function(self: element, class: string): (element, any)"},
		hexlua.RecordField{Name: "has_attribute", Type: "function(self: element, name: string): (element, any)"},
		hexlua.RecordField{Name: "has_attribute_value", Type: "function(self: element, name: string, want: string): (element, any)"},
		hexlua.RecordField{Name: "attr", Type: "function(self: element, name: string): (string, any)"},
		hexlua.RecordField{Name: "text", Type: "function(self: element): (string, any)"},
		hexlua.RecordField{Name: "find", Type: "function(self: element, selector: string): (element, any)"},
		hexlua.RecordField{Name: "first", Type: "function(self: element): (element, any)"},
		hexlua.RecordField{Name: "nth", Type: "function(self: element, n: integer): (element, any)"},
		hexlua.RecordField{Name: "wait_for", Type: "function(self: element): (element, any)"},
		hexlua.RecordField{Name: "click", Type: "function(self: element): (element, any)"},
		hexlua.RecordField{Name: "fill", Type: "function(self: element, value: string): (element, any)"},
		hexlua.RecordField{Name: "html", Type: "function(self: element): (string, any)"},
	)
}

// requireDriver returns the bound driver or a descriptive module error.
func (b Bindings) requireDriver(c *hexlua.Call) (webtest.Driver, error) {
	if b.Driver == nil {
		return nil, c.Errorf("no driver configured")
	}

	return b.Driver, nil
}

// page: webtest.page(path, root?) -> (page, err)
func (b Bindings) page(c *hexlua.Call) (hexlua.Value, error) {
	driver, err := b.requireDriver(c)
	if err != nil {
		return nil, err
	}

	path, err := c.String(1)
	if err != nil {
		return nil, err
	}

	root, err := c.OptString(2, "")
	if err != nil {
		return nil, err
	}

	return newPageTable(c.L, b, webtest.NewPage(driver, path, root)), nil
}

// visit: webtest.visit(path) -> (true, err)
func (b Bindings) visit(c *hexlua.Call) (hexlua.Value, error) {
	driver, err := b.requireDriver(c)
	if err != nil {
		return nil, err
	}

	path, err := c.String(1)
	if err != nil {
		return nil, err
	}

	driver.Visit(path)

	return true, nil
}

// currentPath: webtest.current_path() -> (path, err)
func (b Bindings) currentPath(c *hexlua.Call) (hexlua.Value, error) {
	driver, err := b.requireDriver(c)
	if err != nil {
		return nil, err
	}

	return driver.CurrentPath(), nil
}

// status: webtest.status() -> (status, err)
func (b Bindings) status(c *hexlua.Call) (hexlua.Value, error) {
	driver, err := b.requireDriver(c)
	if err != nil {
		return nil, err
	}

	return driver.Status(), nil
}

// body: webtest.body() -> (body, err)
func (b Bindings) body(c *hexlua.Call) (hexlua.Value, error) {
	driver, err := b.requireDriver(c)
	if err != nil {
		return nil, err
	}

	return driver.Body(), nil
}

// find: webtest.find(selector) -> (element, err)
func (b Bindings) find(c *hexlua.Call) (hexlua.Value, error) {
	driver, err := b.requireDriver(c)
	if err != nil {
		return nil, err
	}

	selector, err := c.String(1)
	if err != nil {
		return nil, err
	}

	return newElementTable(c.L, b, driver.Query(selector)), nil
}

// see: webtest.see(text) -> (true, err)
func (b Bindings) see(c *hexlua.Call) (hexlua.Value, error) {
	driver, err := b.requireDriver(c)
	if err != nil {
		return nil, err
	}

	text, err := c.String(1)
	if err != nil {
		return nil, err
	}

	driver.AssertSee(text)

	return true, nil
}

// notSee: webtest.not_see(text) -> (true, err)
func (b Bindings) notSee(c *hexlua.Call) (hexlua.Value, error) {
	driver, err := b.requireDriver(c)
	if err != nil {
		return nil, err
	}

	text, err := c.String(1)
	if err != nil {
		return nil, err
	}

	driver.AssertNotSee(text)

	return true, nil
}

// header: webtest.header(name, value) -> (true, err)
func (b Bindings) header(c *hexlua.Call) (hexlua.Value, error) {
	if _, err := b.requireDriver(c); err != nil {
		return nil, err
	}

	name, err := c.String(1)
	if err != nil {
		return nil, err
	}

	value, err := c.String(2)
	if err != nil {
		return nil, err
	}

	if err := b.setHeader(name, value); err != nil {
		return nil, c.Errorf("%v", err)
	}

	return true, nil
}

// capabilities: webtest.capabilities() -> (map, err)
func (b Bindings) capabilities(c *hexlua.Call) (hexlua.Value, error) {
	if _, err := b.requireDriver(c); err != nil {
		return nil, err
	}

	return b.capabilityMap(), nil
}

// capabilityMap reports every browser capability name keyed to whether the
// configured browser seam supports it. HTTP-tier bindings report all false.
func (b Bindings) capabilityMap() map[string]bool {
	var caps browser.Capabilities
	if b.Browser != nil {
		caps = b.Browser.Capabilities()
	}

	out := make(map[string]bool, len(capabilityNames))

	for _, entry := range capabilityNames {
		out[entry.name] = caps.Supports(entry.cap)
	}

	return out
}

// requireCapability returns an error wrapping browser.ErrUnsupportedCapability
// when the configured browser seam cannot perform capability.
func (b Bindings) requireCapability(capability browser.Capability) error {
	var caps browser.Capabilities
	if b.Browser != nil {
		caps = b.Browser.Capabilities()
	}

	return caps.Require(capability)
}

package lua

import (
	"errors"
	"fmt"
	"strconv"

	glua "github.com/yuin/gopher-lua"

	hexlua "github.com/jordanbrauer/hex/lua"
	"github.com/jordanbrauer/hex/lua/conv"
	"github.com/jordanbrauer/hex/webtest"
	"github.com/jordanbrauer/hex/webtest/browser"
)

// pageHandle binds one Lua page table's methods to its Go webtest.Page and the
// module bindings. The Lua table itself stays a plain table, so page modules
// add custom methods with ordinary assignment and chain by returning self.
type pageHandle struct {
	bindings Bindings
	page     *webtest.Page
}

// elementHandle binds one Lua element table's methods to its Go
// webtest.Element and the module bindings.
type elementHandle struct {
	bindings Bindings
	element  webtest.Element
}

// newPageTable builds the plain Lua page table for p. Every method closure
// returns the same table on success so colon-chained calls stay on the page
// (including custom fields/methods the module added), and returns (nil, err)
// on a driver/capability failure.
func newPageTable(L *glua.LState, b Bindings, p *webtest.Page) *glua.LTable {
	tbl := L.NewTable()
	h := pageHandle{bindings: b, page: p}

	installPageRootMethods(tbl, L, h)
	installPageNavigationMethods(tbl, L, h)
	installPageFormMethods(tbl, L, h)
	installPageReadMethods(tbl, L, h)
	installPageHeaderMethod(tbl, L, h)
	installPageBrowserMethods(tbl, L, h)

	return tbl
}

// installPageRootMethods adds path and root accessors.
func installPageRootMethods(tbl *glua.LTable, L *glua.LState, h pageHandle) {
	tableFunc(tbl, L, "path", func(L *glua.LState) int {
		return pushOK(L, glua.LString(h.page.Path()))
	})
	tableFunc(tbl, L, "root", func(L *glua.LState) int {
		return pushOK(L, glua.LString(h.page.Root()))
	})
}

// installPageNavigationMethods adds visit, component, and find.
func installPageNavigationMethods(tbl *glua.LTable, L *glua.LState, h pageHandle) {
	tableFunc(tbl, L, "visit", func(L *glua.LState) int {
		h.page.Visit()

		return pushOK(L, tbl)
	})
	tableFunc(tbl, L, "component", func(L *glua.LState) int {
		root, msg := argString(L, 2, "webtest.page.component", "root")
		if msg != "" {
			return pushFail(L, msg)
		}

		return pushOK(L, newPageTable(L, h.bindings, h.page.Component(root)))
	})
	tableFunc(tbl, L, "find", func(L *glua.LState) int {
		selector, msg := argString(L, 2, "webtest.page.find", "selector")
		if msg != "" {
			return pushFail(L, msg)
		}

		return pushOK(L, newElementTable(L, h.bindings, h.page.Find(selector)))
	})
}

// installPageFormMethods adds fill, submit, submit_form, see, and not_see.
func installPageFormMethods(tbl *glua.LTable, L *glua.LState, h pageHandle) {
	tableFunc(tbl, L, "fill", func(L *glua.LState) int {
		field, msg := argString(L, 2, "webtest.page.fill", "field")
		if msg != "" {
			return pushFail(L, msg)
		}

		value, msg := argString(L, 3, "webtest.page.fill", "value")
		if msg != "" {
			return pushFail(L, msg)
		}

		h.page.Fill(field, value)

		return pushOK(L, tbl)
	})
	tableFunc(tbl, L, "submit", func(L *glua.LState) int {
		h.page.Submit()

		return pushOK(L, tbl)
	})
	tableFunc(tbl, L, "submit_form", func(L *glua.LState) int {
		selector, msg := optString(L, 2, "webtest.page.submit_form", "selector", "")
		if msg != "" {
			return pushFail(L, msg)
		}

		h.page.SubmitForm(selector)

		return pushOK(L, tbl)
	})
	tableFunc(tbl, L, "see", func(L *glua.LState) int {
		text, msg := argString(L, 2, "webtest.page.see", "text")
		if msg != "" {
			return pushFail(L, msg)
		}

		h.page.See(text)

		return pushOK(L, tbl)
	})
	tableFunc(tbl, L, "not_see", func(L *glua.LState) int {
		text, msg := argString(L, 2, "webtest.page.not_see", "text")
		if msg != "" {
			return pushFail(L, msg)
		}

		h.page.NotSee(text)

		return pushOK(L, tbl)
	})
}

// installPageReadMethods adds current_path, status, and body reads.
func installPageReadMethods(tbl *glua.LTable, L *glua.LState, h pageHandle) {
	tableFunc(tbl, L, "current_path", func(L *glua.LState) int {
		driver, msg := h.driver("current_path")
		if msg != "" {
			return pushFail(L, msg)
		}

		return pushOK(L, glua.LString(driver.CurrentPath()))
	})
	tableFunc(tbl, L, "status", func(L *glua.LState) int {
		driver, msg := h.driver("status")
		if msg != "" {
			return pushFail(L, msg)
		}

		return pushOK(L, glua.LNumber(driver.Status()))
	})
	tableFunc(tbl, L, "body", func(L *glua.LState) int {
		driver, msg := h.driver("body")
		if msg != "" {
			return pushFail(L, msg)
		}

		return pushOK(L, glua.LString(driver.Body()))
	})
}

// installPageHeaderMethod adds the HTTP default-request-header helper.
func installPageHeaderMethod(tbl *glua.LTable, L *glua.LState, h pageHandle) {
	tableFunc(tbl, L, "header", func(L *glua.LState) int {
		name, msg := argString(L, 2, "webtest.page.header", "name")
		if msg != "" {
			return pushFail(L, msg)
		}

		value, msg := argString(L, 3, "webtest.page.header", "value")
		if msg != "" {
			return pushFail(L, msg)
		}

		if _, msg := h.driver("header"); msg != "" {
			return pushFail(L, msg)
		}

		if err := h.bindings.setHeader(name, value); err != nil {
			return pushFail(L, "webtest.page.header: "+err.Error())
		}

		return pushOK(L, tbl)
	})
}

// installPageBrowserMethods adds the capability-gated browser-only operations
// to a page table. On the HTTP tier every one fails with an error wrapping
// browser.ErrUnsupportedCapability instead of panicking.
func installPageBrowserMethods(tbl *glua.LTable, L *glua.LState, h pageHandle) {
	installPageInteractionMethods(tbl, L, h)
	installPageScriptMethods(tbl, L, h)
	installPageDiagnosticsMethod(tbl, L, h)
}

// installPageInteractionMethods adds wait_for and click.
func installPageInteractionMethods(tbl *glua.LTable, L *glua.LState, h pageHandle) {
	tableFunc(tbl, L, "wait_for", func(L *glua.LState) int {
		selector, msg := argString(L, 2, "webtest.page.wait_for", "selector")
		if msg != "" {
			return pushFail(L, msg)
		}

		browserDriver, msg := h.browser("wait_for", browser.CapabilityWaitFor)
		if msg != "" {
			return pushFail(L, msg)
		}

		if err := browserDriver.WaitFor(scopeSelector(h.page.Root(), selector)); err != nil {
			return pushFail(L, "webtest.page.wait_for: "+err.Error())
		}

		return pushOK(L, tbl)
	})
	tableFunc(tbl, L, "click", func(L *glua.LState) int {
		selector, msg := argString(L, 2, "webtest.page.click", "selector")
		if msg != "" {
			return pushFail(L, msg)
		}

		browserDriver, msg := h.browser("click", browser.CapabilityInteractions)
		if msg != "" {
			return pushFail(L, msg)
		}

		if err := browserDriver.Click(scopeSelector(h.page.Root(), selector)); err != nil {
			return pushFail(L, "webtest.page.click: "+err.Error())
		}

		return pushOK(L, tbl)
	})
}

// installPageScriptMethods adds evaluate, handle_dialog, screenshot, and html.
func installPageScriptMethods(tbl *glua.LTable, L *glua.LState, h pageHandle) {
	tableFunc(tbl, L, "evaluate", func(L *glua.LState) int {
		script, msg := argString(L, 2, "webtest.page.evaluate", "script")
		if msg != "" {
			return pushFail(L, msg)
		}

		browserDriver, msg := h.browser("evaluate", browser.CapabilityJavaScript)
		if msg != "" {
			return pushFail(L, msg)
		}

		result, err := browserDriver.Evaluate(script)
		if err != nil {
			return pushFail(L, "webtest.page.evaluate: "+err.Error())
		}

		lv, err := conv.ToLua(L, result)
		if err != nil {
			return pushFail(L, fmt.Sprintf("webtest.page.evaluate: %v", err))
		}

		return pushOK(L, lv)
	})
	tableFunc(tbl, L, "handle_dialog", func(L *glua.LState) int {
		accept, msg := argBool(L, 2, "webtest.page.handle_dialog", "accept")
		if msg != "" {
			return pushFail(L, msg)
		}

		browserDriver, msg := h.browser("handle_dialog", browser.CapabilityDialogs)
		if msg != "" {
			return pushFail(L, msg)
		}

		if err := browserDriver.HandleDialog(accept); err != nil {
			return pushFail(L, "webtest.page.handle_dialog: "+err.Error())
		}

		return pushOK(L, tbl)
	})
	tableFunc(tbl, L, "screenshot", func(L *glua.LState) int {
		browserDriver, msg := h.browser("screenshot", browser.CapabilityScreenshot)
		if msg != "" {
			return pushFail(L, msg)
		}

		data, err := browserDriver.Screenshot()
		if err != nil {
			return pushFail(L, "webtest.page.screenshot: "+err.Error())
		}

		return pushOK(L, glua.LString(string(data)))
	})
	tableFunc(tbl, L, "html", func(L *glua.LState) int {
		browserDriver, msg := h.browser("html", browser.CapabilityHTML)
		if msg != "" {
			return pushFail(L, msg)
		}

		html, err := browserDriver.HTML()
		if err != nil {
			return pushFail(L, "webtest.page.html: "+err.Error())
		}

		return pushOK(L, glua.LString(html))
	})
}

// installPageDiagnosticsMethod adds the browser-only bounded diagnostic dump.
// The HTTP tier, or a browser seam without Dump, reports an unsupported
// capability error instead of panicking.
func installPageDiagnosticsMethod(tbl *glua.LTable, L *glua.LState, h pageHandle) {
	tableFunc(tbl, L, "dump", func(L *glua.LState) int {
		dumper, ok := h.bindings.Browser.(DiagnosticsDriver)
		if h.bindings.Browser == nil || !ok {
			return pushFail(L, "webtest.page.dump: "+browser.ErrUnsupportedCapability.Error()+": browser diagnostics")
		}

		return pushOK(L, glua.LString(dumper.Dump()))
	})
}

// newElementTable builds the plain Lua element table for el with the portable
// assertion/read vocabulary plus capability-gated browser element operations.
func newElementTable(L *glua.LState, b Bindings, el webtest.Element) *glua.LTable {
	tbl := L.NewTable()
	h := elementHandle{bindings: b, element: el}

	installElementPresenceMethods(tbl, L, h)
	installElementContentMethods(tbl, L, h)
	installElementAttributeMethods(tbl, L, h)
	installElementNavigationMethods(tbl, L, h)
	installElementBrowserMethods(tbl, L, h)

	return tbl
}

// installElementPresenceMethods adds exists, does_not_exist, and count.
func installElementPresenceMethods(tbl *glua.LTable, L *glua.LState, h elementHandle) {
	tableFunc(tbl, L, "exists", func(L *glua.LState) int {
		h.element.Exists()

		return pushOK(L, tbl)
	})
	tableFunc(tbl, L, "does_not_exist", func(L *glua.LState) int {
		h.element.DoesNotExist()

		return pushOK(L, tbl)
	})
	tableFunc(tbl, L, "count", func(L *glua.LState) int {
		n, msg := argInt(L, 2, "webtest.element.count", "n")
		if msg != "" {
			return pushFail(L, msg)
		}

		h.element.Count(n)

		return pushOK(L, tbl)
	})
}

// installElementContentMethods adds has_text, has_exact_text, and has_class.
func installElementContentMethods(tbl *glua.LTable, L *glua.LState, h elementHandle) {
	tableFunc(tbl, L, "has_text", func(L *glua.LState) int {
		substring, msg := argString(L, 2, "webtest.element.has_text", "substring")
		if msg != "" {
			return pushFail(L, msg)
		}

		h.element.HasText(substring)

		return pushOK(L, tbl)
	})
	tableFunc(tbl, L, "has_exact_text", func(L *glua.LState) int {
		want, msg := argString(L, 2, "webtest.element.has_exact_text", "want")
		if msg != "" {
			return pushFail(L, msg)
		}

		h.element.HasExactText(want)

		return pushOK(L, tbl)
	})
	tableFunc(tbl, L, "has_class", func(L *glua.LState) int {
		class, msg := argString(L, 2, "webtest.element.has_class", "class")
		if msg != "" {
			return pushFail(L, msg)
		}

		h.element.HasClass(class)

		return pushOK(L, tbl)
	})
}

// installElementAttributeMethods adds attribute assertions plus attr and text.
func installElementAttributeMethods(tbl *glua.LTable, L *glua.LState, h elementHandle) {
	tableFunc(tbl, L, "has_attribute", func(L *glua.LState) int {
		name, msg := argString(L, 2, "webtest.element.has_attribute", "name")
		if msg != "" {
			return pushFail(L, msg)
		}

		h.element.HasAttribute(name)

		return pushOK(L, tbl)
	})
	tableFunc(tbl, L, "has_attribute_value", func(L *glua.LState) int {
		name, msg := argString(L, 2, "webtest.element.has_attribute_value", "name")
		if msg != "" {
			return pushFail(L, msg)
		}

		want, msg := argString(L, 3, "webtest.element.has_attribute_value", "want")
		if msg != "" {
			return pushFail(L, msg)
		}

		h.element.HasAttributeValue(name, want)

		return pushOK(L, tbl)
	})
	tableFunc(tbl, L, "attr", func(L *glua.LState) int {
		name, msg := argString(L, 2, "webtest.element.attr", "name")
		if msg != "" {
			return pushFail(L, msg)
		}

		return pushOK(L, glua.LString(h.element.Attr(name)))
	})
	tableFunc(tbl, L, "text", func(L *glua.LState) int {
		return pushOK(L, glua.LString(h.element.Text()))
	})
}

// installElementNavigationMethods adds find, first, and nth narrowing.
func installElementNavigationMethods(tbl *glua.LTable, L *glua.LState, h elementHandle) {
	tableFunc(tbl, L, "find", func(L *glua.LState) int {
		selector, msg := argString(L, 2, "webtest.element.find", "selector")
		if msg != "" {
			return pushFail(L, msg)
		}

		return pushOK(L, newElementTable(L, h.bindings, h.element.Find(selector)))
	})
	tableFunc(tbl, L, "first", func(L *glua.LState) int {
		return pushOK(L, newElementTable(L, h.bindings, h.element.First()))
	})
	tableFunc(tbl, L, "nth", func(L *glua.LState) int {
		n, msg := argInt(L, 2, "webtest.element.nth", "n")
		if msg != "" {
			return pushFail(L, msg)
		}

		return pushOK(L, newElementTable(L, h.bindings, h.element.Nth(n)))
	})
}

// installElementBrowserMethods adds browser.Element's capability-gated
// operations to an element table.
func installElementBrowserMethods(tbl *glua.LTable, L *glua.LState, h elementHandle) {
	tableFunc(tbl, L, "wait_for", func(L *glua.LState) int {
		be, msg := h.browser("wait_for", browser.CapabilityWaitFor)
		if msg != "" {
			return pushFail(L, msg)
		}

		if err := be.WaitFor(); err != nil {
			return pushFail(L, "webtest.element.wait_for: "+err.Error())
		}

		return pushOK(L, tbl)
	})
	tableFunc(tbl, L, "click", func(L *glua.LState) int {
		be, msg := h.browser("click", browser.CapabilityInteractions)
		if msg != "" {
			return pushFail(L, msg)
		}

		if err := be.Click(); err != nil {
			return pushFail(L, "webtest.element.click: "+err.Error())
		}

		return pushOK(L, tbl)
	})
	tableFunc(tbl, L, "fill", func(L *glua.LState) int {
		value, msg := argString(L, 2, "webtest.element.fill", "value")
		if msg != "" {
			return pushFail(L, msg)
		}

		be, msg := h.browser("fill", browser.CapabilityInteractions)
		if msg != "" {
			return pushFail(L, msg)
		}

		if err := be.Fill(value); err != nil {
			return pushFail(L, "webtest.element.fill: "+err.Error())
		}

		return pushOK(L, tbl)
	})
	tableFunc(tbl, L, "html", func(L *glua.LState) int {
		be, msg := h.browser("html", browser.CapabilityHTML)
		if msg != "" {
			return pushFail(L, msg)
		}

		html, err := be.HTML()
		if err != nil {
			return pushFail(L, "webtest.element.html: "+err.Error())
		}

		return pushOK(L, glua.LString(html))
	})
}

// driver returns the bound driver or a page-method error.
func (h pageHandle) driver(op string) (webtest.Driver, string) {
	if h.bindings.Driver == nil {
		return nil, "webtest.page." + op + ": no driver configured"
	}

	return h.bindings.Driver, ""
}

// browser returns the browser capability driver when capability is supported,
// or the Lua-visible capability error naming the page method.
func (h pageHandle) browser(op string, capability browser.Capability) (CapabilityDriver, string) {
	if err := h.bindings.requireCapability(capability); err != nil {
		return nil, "webtest.page." + op + ": " + err.Error()
	}

	return h.bindings.Browser, ""
}

// browser returns the browser-capable element when capability is supported, or
// the Lua-visible capability error naming the element method.
func (h elementHandle) browser(op string, capability browser.Capability) (browser.Element, string) {
	if err := h.bindings.requireCapability(capability); err != nil {
		return nil, "webtest.element." + op + ": " + err.Error()
	}

	be, ok := h.element.(browser.Element)
	if !ok {
		return nil, "webtest.element." + op + ": " + browser.ErrUnsupportedCapability.Error() + ": browser element"
	}

	return be, ""
}

// setHeader adds a default request header to the HTTP webtest.Client driver.
// Request headers belong to the HTTP tier; browser drivers do not expose them
// through the portable Driver seam.
func (b Bindings) setHeader(name, value string) error {
	client, ok := b.Driver.(*webtest.Client)
	if !ok {
		return errors.New("request headers require the HTTP webtest.Client driver")
	}

	client.Header(name, value)

	return nil
}

// scopeSelector applies the page's root selector to selector the same way
// webtest.Page.Find scopes queries.
func scopeSelector(root, selector string) string {
	switch {
	case root == "":
		return selector
	case selector == "":
		return root
	default:
		return root + " " + selector
	}
}

// tableFunc installs fn under name on tbl as a plain Lua function field.
func tableFunc(tbl *glua.LTable, L *glua.LState, name string, fn glua.LGFunction) {
	tbl.RawSetString(name, L.NewFunction(fn))
}

// pushOK pushes a successful (value, nil) module-style tuple.
func pushOK(L *glua.LState, value glua.LValue) int {
	L.Push(value)
	L.Push(glua.LNil)

	return 2
}

// pushFail pushes a failed (nil, errTable) module-style tuple using the
// canonical structured Lua error table conversion seam.
func pushFail(L *glua.LState, message string) int {
	L.Push(glua.LNil)
	L.Push(hexlua.ErrorToLua(L, errors.New(message)))

	return 2
}

// argString reads argument n as a string with Lua string/number coercion.
func argString(L *glua.LState, n int, fn, name string) (string, string) {
	v := L.Get(n)
	if v == glua.LNil {
		return "", fmt.Sprintf("%s: %s: expected string, got nothing", fn, name)
	}

	if glua.LVCanConvToString(v) {
		return glua.LVAsString(v), ""
	}

	return "", fmt.Sprintf("%s: %s: expected string, got %s", fn, name, v.Type())
}

// optString reads argument n as a string, returning def when it is absent.
func optString(L *glua.LState, n int, fn, name, def string) (string, string) {
	if L.Get(n) == glua.LNil {
		return def, ""
	}

	return argString(L, n, fn, name)
}

// argInt reads argument n as an integer, accepting Lua numbers and numeric
// strings and truncating fractional parts.
func argInt(L *glua.LState, n int, fn, name string) (int, string) {
	v := L.Get(n)
	if v == glua.LNil {
		return 0, fmt.Sprintf("%s: %s: expected integer, got nothing", fn, name)
	}

	switch x := v.(type) {
	case glua.LNumber:
		return int(x), ""
	case glua.LString:
		if num, err := strconv.ParseFloat(string(x), 64); err == nil {
			return int(num), ""
		}
	}

	return 0, fmt.Sprintf("%s: %s: expected integer, got %s", fn, name, v.Type())
}

// argBool reads argument n as a Lua boolean.
func argBool(L *glua.LState, n int, fn, name string) (bool, string) {
	v := L.Get(n)
	if v == glua.LNil {
		return false, fmt.Sprintf("%s: %s: expected boolean, got nothing", fn, name)
	}

	b, ok := v.(glua.LBool)
	if !ok {
		return false, fmt.Sprintf("%s: %s: expected boolean, got %s", fn, name, v.Type())
	}

	return bool(b), ""
}

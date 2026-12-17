package lua_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	hexlua "github.com/jordanbrauer/hex/lua"
	"github.com/jordanbrauer/hex/webtest"
	"github.com/jordanbrauer/hex/webtest/browser"
	webtestlua "github.com/jordanbrauer/hex/webtest/lua"
)

func newWebtestEnv(t testing.TB, b webtestlua.Bindings) *hexlua.Environment {
	t.Helper()

	env := hexlua.New()
	t.Cleanup(func() { _ = env.Close() })

	if err := webtestlua.New(b).Install(env); err != nil {
		t.Fatalf("install webtest module: %v", err)
	}

	return env
}

func execWebtestScript(t testing.TB, env *hexlua.Environment, script string) {
	t.Helper()

	if err := env.ExecString(script, "webtest_test.lua"); err != nil {
		t.Fatalf("exec Lua script: %v", err)
	}
}

func TestModule_unboundCallsReturnErrorTuple(t *testing.T) {
	env := newWebtestEnv(t, webtestlua.Bindings{})

	execWebtestScript(t, env, `
		local webtest = require("webtest")

		local function expect_error(value, err, label)
			if value ~= nil then error(label .. " returned a value") end
			if type(err) ~= "table" or not string.find(tostring(err), "no driver configured", 1, true) then
				error(label .. " err = " .. tostring(err))
			end
		end

		local v, e = webtest.page("/widgets")
		expect_error(v, e, "page")
		v, e = webtest.visit("/widgets")
		expect_error(v, e, "visit")
		v, e = webtest.current_path()
		expect_error(v, e, "current_path")
		v, e = webtest.status()
		expect_error(v, e, "status")
		v, e = webtest.body()
		expect_error(v, e, "body")
		v, e = webtest.find("h1")
		expect_error(v, e, "find")
		v, e = webtest.see("hi")
		expect_error(v, e, "see")
		v, e = webtest.not_see("hi")
		expect_error(v, e, "not_see")
		v, e = webtest.header("X-Test", "1")
		expect_error(v, e, "header")
		v, e = webtest.capabilities()
		expect_error(v, e, "capabilities")
	`)
}

func TestModule_httpPageElementVocabularyAndCustomMethods(t *testing.T) {
	ts := newWidgetsServer(t)
	client := webtest.NewURL(t, ts.URL)
	env := newWebtestEnv(t, webtestlua.Bindings{Driver: client})

	execWebtestScript(t, env, `
		local webtest = require("webtest")

		local ok, err = webtest.header("X-Token", "abc")
		assert(ok == true and err == nil, tostring(err))

		local visited, visit_err = webtest.visit("/login")
		assert(visited == true and visit_err == nil, tostring(visit_err))
		assert(webtest.current_path() == "/login")
		assert(webtest.status() == 200)
		assert(webtest.body():find("Signed in", 1, true))
		webtest.see("Signed in")
		webtest.not_see("Unauthorized")

		local el = webtest.find("h1")
		el:exists():has_text("Sign in"):has_class("title")
		assert(el:text() == "Sign in")
		assert(el:attr("class") == "title")
		assert(select("#", el:has_attribute("class")) >= 1)

		-- Session cookie and default header travel with later requests.
		webtest.visit("/whoami")
		assert(webtest.status() == 200)
		webtest.see("token=abc")
		webtest.see("cookie=ok")

		local page, page_err = webtest.page("/widgets", "main.widgets-page")
		assert(page ~= nil and page_err == nil, tostring(page_err))
		assert(page:path() == "/widgets")
		assert(page:root() == "main.widgets-page")

		local page_header_ok, page_header_err = page:header("X-Page", "1")
		assert(page_header_ok == page and page_header_err == nil, tostring(page_header_err))

		local p, visit_page_err = page:visit()
		assert(p == page and visit_page_err == nil, tostring(visit_page_err))
		assert(page:status() == 200)
		assert(page:current_path() == "/widgets")
		assert(page:body():find("Widgets", 1, true))

		page:find("h1"):has_exact_text("Widgets")
		page:find(".widget-card"):count(2)
		page:find(".widget-card"):first():has_class("active"):has_text("Write the guide")
		page:find(".widget-card"):nth(1):find("a"):has_attribute_value("href", "/widgets/2")
		page:find(".widget-card"):first():find("a"):has_attribute_value("href", "/widgets/1")
		assert(page:find(".widget-card"):first():find("a"):attr("href") == "/widgets/1")
		assert(page:find(".widget-card"):first():find("a"):text() == "Write the guide")
		page:find(".outside-banner"):does_not_exist()
		page:find(".widget-card"):first():find(".missing"):does_not_exist()
		assert(select("#", page:find(".widget-card"):first():find("a"):has_attribute("href")) >= 1)

		local list = page:component("ul.widgets-list")
		assert(list:path() == "/widgets")
		assert(list:root() == "ul.widgets-list")
		list:find("li.widget-card"):count(2)

		-- Custom methods on the plain page table chain and keep state.
		function page:create(name, description)
			return self:visit():fill("name", name):fill("description", description):submit_form("form.widget-form")
		end

		local created = page:create("Gear", "Shiny")
		assert(created == page)
		page:find(".flash"):has_text("Saved Gear")
		page:see("name=Gear"):see("description=Shiny")
		page:see("csrf=token-123"):see("status=published"):see("notify=yes")
		page:not_see("pinned=yes"):not_see("disabled-field=hidden")

		page:visit()
		page:fill("name", "Bolt"):fill("description", "Quick"):submit()
		page:find(".flash"):has_text("Saved Bolt")
		page:see("name=Bolt"):see("description=Quick"):not_see("csrf=token-123")
	`)
}

func TestModule_worksWithInProcessClient(t *testing.T) {
	client := newInProcessClient(t)
	env := newWebtestEnv(t, webtestlua.Bindings{Driver: client})

	execWebtestScript(t, env, `
		local webtest = require("webtest")

		local header_ok, header_err = webtest.header("X-Test", "inprocess")
		assert(header_ok == true and header_err == nil, tostring(header_err))

		webtest.visit("/inprocess")
		assert(webtest.status() == 200)
		webtest.see("Signed in")
		webtest.find("h1"):has_text("Sign in"):has_class("title")

		local page = webtest.page("/inprocess", "main.widgets-page")
		page:visit():find(".flash"):has_exact_text("Signed in")
		assert(page:status() == 200)
		assert(page:current_path() == "/inprocess")
	`)
}

func TestModule_browserCapabilitiesFailClearlyOnHTTP(t *testing.T) {
	client := newInProcessClient(t)
	env := newWebtestEnv(t, webtestlua.Bindings{Driver: client})

	execWebtestScript(t, env, `
		local webtest = require("webtest")

		webtest.visit("/inprocess")

		local caps, err = webtest.capabilities()
		assert(caps ~= nil and err == nil, tostring(err))
		for _, name in ipairs({"wait_for", "interactions", "javascript", "dialogs", "screenshot", "html"}) do
			assert(caps[name] == false, name .. " unexpectedly true on HTTP")
		end

		local function expect_unsupported(value, err, label, capability)
			assert(value == nil, label .. " returned a value")
			assert(type(err) == "table", label .. " returned no error table")
			assert(string.find(tostring(err), "unsupported capability", 1, true), label .. " err = " .. tostring(err))
			assert(string.find(tostring(err), capability, 1, true), label .. " err missing " .. capability .. ": " .. tostring(err))
		end

		local page = webtest.page("/inprocess", "main.widgets-page")
		local v, e = page:wait_for("h1")
		expect_unsupported(v, e, "page.wait_for", "wait_for")
		v, e = page:click("button")
		expect_unsupported(v, e, "page.click", "interactions")
		v, e = page:evaluate("1 + 1")
		expect_unsupported(v, e, "page.evaluate", "javascript")
		v, e = page:handle_dialog(true)
		expect_unsupported(v, e, "page.handle_dialog", "dialogs")
		v, e = page:screenshot()
		expect_unsupported(v, e, "page.screenshot", "screenshot")
		v, e = page:html()
		expect_unsupported(v, e, "page.html", "html")
		v, e = page:dump()
		expect_unsupported(v, e, "page.dump", "browser diagnostics")

		local el = page:find("h1")
		v, e = el:wait_for()
		expect_unsupported(v, e, "element.wait_for", "wait_for")
		v, e = el:click()
		expect_unsupported(v, e, "element.click", "interactions")
		v, e = el:fill("value")
		expect_unsupported(v, e, "element.fill", "interactions")
		v, e = el:html()
		expect_unsupported(v, e, "element.html", "html")
	`)
}

func TestModule_capabilitySeamDrivesBrowserOperations(t *testing.T) {
	driver := &capabilityTestDriver{}
	env := newWebtestEnv(t, webtestlua.Bindings{Driver: driver, Browser: driver})

	execWebtestScript(t, env, `
		local webtest = require("webtest")

		local caps, err = webtest.capabilities()
		assert(err == nil)
		for _, name in ipairs({"wait_for", "interactions", "javascript", "dialogs", "screenshot", "html"}) do
			assert(caps[name] == true, name .. " not reported supported")
		end

		local page = webtest.page("/widgets", "main")
		local p, err = page:wait_for("button")
		assert(p == page and err == nil, tostring(err))
		p, err = page:click("button")
		assert(p == page and err == nil, tostring(err))
		local value, eval_err = page:evaluate("1 + 1")
		assert(value == "result" and eval_err == nil, tostring(eval_err))
		p, err = page:handle_dialog(true)
		assert(p == page and err == nil, tostring(err))
		local shot, shot_err = page:screenshot()
		assert(shot == "PNG" and shot_err == nil, tostring(shot_err))
		local html, html_err = page:html()
		assert(html == "<html>rendered</html>" and html_err == nil, tostring(html_err))
		local dump, dump_err = page:dump()
		assert(dump == "bounded dump" and dump_err == nil, tostring(dump_err))

		local el = page:find("a")
		local narrowed, wait_err = el:wait_for()
		assert(narrowed == el and wait_err == nil, tostring(wait_err))
		narrowed, err = el:click()
		assert(narrowed == el and err == nil, tostring(err))
		narrowed, err = el:fill("value")
		assert(narrowed == el and err == nil, tostring(err))
		local element_html, element_err = el:html()
		assert(element_html == "<h1>hi</h1>" and element_err == nil, tostring(element_err))
	`)

	want := []string{
		"page wait_for main button",
		"page click main button",
		"page evaluate 1 + 1",
		"page handle_dialog true",
		"page screenshot",
		"page html",
		"page dump",
		"element wait_for main a",
		"element click main a",
		"element fill main a=value",
		"element html main a",
	}

	if len(driver.calls) != len(want) {
		t.Fatalf("capability calls = %v, want %v", driver.calls, want)
	}

	for i := range want {
		if driver.calls[i] != want[i] {
			t.Errorf("call %d = %q, want %q", i+1, driver.calls[i], want[i])
		}
	}
}

func TestModule_errorsAreUsefulForBadArgumentsAndUnsupportedHeaders(t *testing.T) {
	driver := &capabilityTestDriver{}
	env := newWebtestEnv(t, webtestlua.Bindings{Driver: driver, Browser: driver})

	execWebtestScript(t, env, `
		local webtest = require("webtest")

		local page, err = webtest.page({})
		assert(page == nil)
		assert(type(err) == "table" and string.find(tostring(err), "webtest.page: argument #1", 1, true), tostring(err))
		assert(string.find(tostring(err), "expected string, got table", 1, true), tostring(err))

		local p = webtest.page("/widgets", "main")

		local v, e = p:find(true)
		assert(v == nil and type(e) == "table", tostring(e))
		assert(string.find(tostring(e), "webtest.page.find: selector", 1, true), tostring(e))
		assert(string.find(tostring(e), "expected string, got boolean", 1, true), tostring(e))

		v, e = p:handle_dialog("yes")
		assert(v == nil and type(e) == "table", tostring(e))
		assert(string.find(tostring(e), "webtest.page.handle_dialog: accept", 1, true), tostring(e))
		assert(string.find(tostring(e), "expected boolean, got string", 1, true), tostring(e))

		v, e = p:find("a"):count("many")
		assert(v == nil and type(e) == "table", tostring(e))
		assert(string.find(tostring(e), "webtest.element.count: n", 1, true), tostring(e))
		assert(string.find(tostring(e), "expected integer, got string", 1, true), tostring(e))

		v, e = p:header("X-Token", "abc")
		assert(v == nil and type(e) == "table", tostring(e))
		assert(string.find(tostring(e), "request headers require the HTTP webtest.Client driver", 1, true), tostring(e))

		v, e = webtest.header("X-Token", "abc")
		assert(v == nil and type(e) == "table", tostring(e))
		assert(string.find(tostring(e), "request headers require the HTTP webtest.Client driver", 1, true), tostring(e))
	`)
}

func TestModule_assertionFailuresIncludeBoundedDiagnostics(t *testing.T) {
	bigPage := strings.Repeat(readSiteFile(t, "widgets.html"), 80)

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("X-Response-Secret", "response-secret")
		_, _ = io.WriteString(w, bigPage)
	}))
	t.Cleanup(ts.Close)

	fake := &captureT{}
	client := webtest.NewURL(fake, ts.URL)
	client.Header("X-Request-Secret", "request-secret")

	env := newWebtestEnv(t, webtestlua.Bindings{Driver: client})

	execWebtestScript(t, env, `
		local webtest = require("webtest")
		webtest.visit("/big")
		webtest.see("definitely missing")
	`)

	if len(fake.errors) != 1 {
		t.Fatalf("captured %d assertion errors, want 1: %v", len(fake.errors), fake.errors)
	}

	message := fake.errors[0]
	for _, want := range []string{
		`GET /big: body missing "definitely missing"`,
		"last response: GET /big -> 200",
		"body:",
		"... (truncated, ",
	} {
		if !strings.Contains(message, want) {
			t.Errorf("assertion diagnostic missing %q:\n%s", want, message)
		}
	}

	for _, secret := range []string{"request-secret", "response-secret"} {
		if strings.Contains(message, secret) {
			t.Errorf("assertion diagnostic leaked %q:\n%s", secret, message)
		}
	}
}

type capabilityTestDriver struct {
	calls []string
}

var _ webtestlua.CapabilityDriver = (*capabilityTestDriver)(nil)

func (d *capabilityTestDriver) Visit(string)                  {}
func (d *capabilityTestDriver) CurrentPath() string           { return "/widgets" }
func (d *capabilityTestDriver) Status() int                   { return 200 }
func (d *capabilityTestDriver) Body() string                  { return "<html>body</html>" }
func (d *capabilityTestDriver) AssertSee(string)              {}
func (d *capabilityTestDriver) AssertNotSee(string)           {}
func (d *capabilityTestDriver) SubmitForm(string, url.Values) {}

func (d *capabilityTestDriver) Query(selector string) webtest.Element {
	return &capabilityTestElement{driver: d, selector: selector}
}

func (d *capabilityTestDriver) Capabilities() browser.Capabilities {
	return browser.Capabilities{
		WaitFor:      true,
		Interactions: true,
		JavaScript:   true,
		Dialogs:      true,
		Screenshot:   true,
		HTML:         true,
	}
}

func (d *capabilityTestDriver) WaitFor(selector string) error {
	d.calls = append(d.calls, "page wait_for "+selector)

	return nil
}

func (d *capabilityTestDriver) Click(selector string) error {
	d.calls = append(d.calls, "page click "+selector)

	return nil
}

func (d *capabilityTestDriver) Evaluate(script string) (any, error) {
	d.calls = append(d.calls, "page evaluate "+script)

	return "result", nil
}

func (d *capabilityTestDriver) HandleDialog(accept bool) error {
	if accept {
		d.calls = append(d.calls, "page handle_dialog true")
	} else {
		d.calls = append(d.calls, "page handle_dialog false")
	}

	return nil
}

func (d *capabilityTestDriver) Screenshot() ([]byte, error) {
	d.calls = append(d.calls, "page screenshot")

	return []byte("PNG"), nil
}

func (d *capabilityTestDriver) HTML() (string, error) {
	d.calls = append(d.calls, "page html")

	return "<html>rendered</html>", nil
}

func (d *capabilityTestDriver) Dump() string {
	d.calls = append(d.calls, "page dump")

	return "bounded dump"
}

type capabilityTestElement struct {
	driver   *capabilityTestDriver
	selector string
}

var _ interface {
	webtest.Element
	browser.Element
} = (*capabilityTestElement)(nil)

func (e *capabilityTestElement) Exists() webtest.Element             { return e }
func (e *capabilityTestElement) DoesNotExist() webtest.Element       { return e }
func (e *capabilityTestElement) Count(int) webtest.Element           { return e }
func (e *capabilityTestElement) HasText(string) webtest.Element      { return e }
func (e *capabilityTestElement) HasExactText(string) webtest.Element { return e }
func (e *capabilityTestElement) HasClass(string) webtest.Element     { return e }
func (e *capabilityTestElement) HasAttribute(string) webtest.Element { return e }
func (e *capabilityTestElement) HasAttributeValue(string, string) webtest.Element {
	return e
}
func (e *capabilityTestElement) Attr(string) string          { return "" }
func (e *capabilityTestElement) Text() string                { return "" }
func (e *capabilityTestElement) Find(string) webtest.Element { return e }
func (e *capabilityTestElement) First() webtest.Element      { return e }
func (e *capabilityTestElement) Nth(int) webtest.Element     { return e }
func (e *capabilityTestElement) WaitFor() error              { return e.driver.waitElement("wait_for", e.selector) }
func (e *capabilityTestElement) Click() error                { return e.driver.waitElement("click", e.selector) }
func (e *capabilityTestElement) HTML() (string, error) {
	_ = e.driver.waitElement("html", e.selector)
	return "<h1>hi</h1>", nil
}

func (e *capabilityTestElement) Fill(value string) error {
	e.driver.calls = append(e.driver.calls, "element fill "+e.selector+"="+value)

	return nil
}

func (d *capabilityTestDriver) waitElement(op, selector string) error {
	d.calls = append(d.calls, "element "+op+" "+selector)

	return nil
}

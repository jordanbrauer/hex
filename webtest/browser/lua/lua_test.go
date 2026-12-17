package lua_test

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jordanbrauer/hex/webtest"
	"github.com/jordanbrauer/hex/webtest/browser"
	"github.com/jordanbrauer/hex/webtest/browser/chromedp"
	browserlua "github.com/jordanbrauer/hex/webtest/browser/lua"
	webtestlua "github.com/jordanbrauer/hex/webtest/lua"
)

func TestModule_sharedPortablePageScriptRunsOverHTTPAndBrowser(t *testing.T) {
	ts := newTierServer(t)

	script := `
		local webtest = require("webtest")

		local page, page_err = webtest.page("/notes", "main.notes-page")
		assert(page ~= nil and page_err == nil, tostring(page_err))

		local visited, visit_err = page:visit()
		assert(visited == page and visit_err == nil, tostring(visit_err))
		assert(page:status() == 200)
		assert(page:current_path() == "/notes")
		page:find("h1"):has_text("Notes")
		page:find(".note-card"):count(2)
		page:not_see("Saved")

		function page:create(title, body)
			return self:visit():fill("title", title):fill("body", body):submit_form("form.note-form")
		end

		page:create(tier_title, "Shared body")
		assert(page:status() == 200)
		assert(page:current_path() == "/notes/create")
		page:find(".flash"):has_text("Created")
		page:find(".note-card"):count(3)
		page:see("title=" .. tier_title)
		page:see("body=Shared body")
		page:see("csrf=token-123")
		page:see("status=published")
		page:see("notify=yes")
		page:not_see("pinned=yes")
	`

	t.Run("http", func(t *testing.T) {
		client := webtest.NewURL(t, ts.URL)
		env := newLuaEnv(t, webtestlua.New(webtestlua.Bindings{Driver: client}))
		if err := env.SetGlobal("tier_title", "From HTTP"); err != nil {
			t.Fatal(err)
		}

		execScript(t, env, script)
	})

	t.Run("browser", func(t *testing.T) {
		driver := newRealBrowser(t, ts.URL)
		adapter := browserlua.NewAdapter(driver)
		t.Cleanup(func() { _ = adapter.Close() })

		env := newLuaEnv(t, adapter.Module())
		if err := env.SetGlobal("tier_title", "From browser"); err != nil {
			t.Fatal(err)
		}

		execScript(t, env, script)
	})
}

func TestModule_httpTierGatesBrowserOnlyMethodsForCustomPageActions(t *testing.T) {
	ts := newTierServer(t)
	client := webtest.NewURL(t, ts.URL)
	env := newLuaEnv(t, webtestlua.New(webtestlua.Bindings{Driver: client}))

	execScript(t, env, `
		local webtest = require("webtest")

		webtest.visit("/notes")

		local caps, caps_err = webtest.capabilities()
		assert(caps ~= nil and caps_err == nil, tostring(caps_err))
		for _, name in ipairs({"wait_for", "interactions", "javascript", "dialogs", "screenshot", "html"}) do
			assert(caps[name] == false, name .. " unexpectedly true on HTTP")
		end

		local page = webtest.page("/notes", "main.notes-page")

		function page:toggle()
			return self:find("#toggle"):click()
		end

		local function expect_unsupported(value, err, label, capability)
			assert(value == nil, label .. " returned a value")
			assert(type(err) == "table", label .. " returned no error table")
			assert(string.find(tostring(err), "unsupported capability", 1, true), label .. " err = " .. tostring(err))
			assert(string.find(tostring(err), capability, 1, true), label .. " err missing " .. capability .. ": " .. tostring(err))
		end

		local v, e = page:toggle()
		expect_unsupported(v, e, "custom page action", "interactions")

		v, e = page:wait_for(".ready")
		expect_unsupported(v, e, "page.wait_for", "wait_for")
		v, e = page:click("#toggle")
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

		local el = page:find(".note-card")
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

func TestModule_browserTierRunsBrowserOnlyFlows(t *testing.T) {
	ts := newTierServer(t)
	driver := newRealBrowser(t, ts.URL)
	adapter := browserlua.NewAdapter(driver)
	t.Cleanup(func() { _ = adapter.Close() })

	env := newLuaEnv(t, adapter.Module())

	execScript(t, env, `
		local webtest = require("webtest")

		local caps, caps_err = webtest.capabilities()
		assert(caps ~= nil and caps_err == nil, tostring(caps_err))
		for _, name in ipairs({"wait_for", "interactions", "javascript", "dialogs", "screenshot", "html"}) do
			assert(caps[name] == true, name .. " not reported supported")
		end

		local page = webtest.page("/interactions", "main.interactions-page")

		function page:assert_browser_only_flow()
			self:visit()
			self:find("h1"):has_text("Browser Fixture")
			local waited, wait_err = self:wait_for(".delayed-visible")
			assert(waited == self and wait_err == nil, tostring(wait_err))
			self:find(".delayed-visible"):has_text("Ready after wait")
			self:find("#toggle"):has_attribute("data-clicks"):click()
			self:find("#toggle"):has_attribute_value("data-clicks", "1")
			self:find("#panel"):has_class("open")
			self:find("#toggle"):click()
			self:find("#toggle"):has_attribute_value("data-clicks", "2")
			self:find("#name"):fill("Ada")
			self:find("#echo-name"):has_text("Ada")

			local value, eval_err = self:evaluate("1 + 2")
			assert(eval_err == nil and value == 3, tostring(eval_err) .. " value=" .. tostring(value))

			local html, html_err = self:html()
			assert(html_err == nil and string.find(html, "Browser Fixture", 1, true), tostring(html_err))

			local element_html, element_err = self:find("h1"):html()
			assert(element_err == nil and string.find(element_html, "<h1>Browser Fixture</h1>", 1, true), tostring(element_err))

			local shot, shot_err = self:screenshot()
			assert(shot_err == nil and string.sub(shot, 1, 4) == "\137PNG", tostring(shot_err))

			local dump, dump_err = self:dump()
			assert(dump_err == nil and string.find(dump, "/interactions", 1, true), tostring(dump_err))
			assert(#dump <= 4096, "dump is not bounded: " .. #dump)

			return self
		end

		page:assert_browser_only_flow()
	`)
}

func TestModule_browserTierHandlesDialogThroughPageObject(t *testing.T) {
	ts := newTierServer(t)
	driver := newRealBrowser(t, ts.URL)
	adapter := browserlua.NewAdapter(driver)
	t.Cleanup(func() { _ = adapter.Close() })

	env := newLuaEnv(t, adapter.Module())

	execScript(t, env, `
		local webtest = require("webtest")
		local page = webtest.page("/interactions", "main.interactions-page")
		local p, err = page:visit()
		assert(p == page and err == nil, tostring(err))

		local scheduled, eval_err = page:evaluate(
			"setTimeout(function(){ window.__dialogResult = confirm('Proceed?'); " ..
			"document.getElementById('dialog-result').textContent = String(window.__dialogResult); }, 250); 'scheduled'")
		assert(eval_err == nil and scheduled == "scheduled", tostring(eval_err))
	`)

	// HandleDialog acts on an already-open dialog per the TASK-97 contract;
	// retry the Lua page method until the browser timer has opened it.
	deadline := time.Now().Add(10 * time.Second)
	for {
		err := env.ExecString(`
			local webtest = require("webtest")
			local page = webtest.page("/interactions", "main.interactions-page")
			local p, err = page:handle_dialog(true)
			assert(p == page and err == nil, tostring(err))
		`, "handle_dialog.lua")
		if err == nil {
			break
		}

		if time.Now().After(deadline) {
			t.Fatalf("handle_dialog did not observe the browser dialog: %v", err)
		}

		time.Sleep(25 * time.Millisecond)
	}

	execScript(t, env, `
		local webtest = require("webtest")
		local page = webtest.page("/interactions", "main.interactions-page")
		page:find("#dialog-result"):has_text("true")
	`)
}

func TestModule_browserCapabilityGatingMatchesDeclaredCapabilities(t *testing.T) {
	fake := newFakeBrowser(browser.Capabilities{WaitFor: true})
	adapter := browserlua.NewAdapter(fake)
	env := newLuaEnv(t, adapter.Module())

	execScript(t, env, `
		local webtest = require("webtest")

		local caps, err = webtest.capabilities()
		assert(err == nil, tostring(err))
		assert(caps["wait_for"] == true)
		for _, name in ipairs({"interactions", "javascript", "dialogs", "screenshot", "html"}) do
			assert(caps[name] == false, name .. " unexpectedly true")
		end

		local page = webtest.page("/interactions", "main.interactions-page")

		function page:wait_ready()
			return self:wait_for(".ready")
		end

		local waited, wait_err = page:wait_ready()
		assert(waited == page and wait_err == nil, tostring(wait_err))

		local el = page:find("#toggle")
		local narrowed, element_wait_err = el:wait_for()
		assert(narrowed == el and element_wait_err == nil, tostring(element_wait_err))

		local function expect_unsupported(value, err, label, capability)
			assert(value == nil, label .. " returned a value")
			assert(type(err) == "table", label .. " returned no error table")
			assert(string.find(tostring(err), "unsupported capability", 1, true), label .. " err = " .. tostring(err))
			assert(string.find(tostring(err), capability, 1, true), label .. " err missing " .. capability .. ": " .. tostring(err))
		end

		local v, e = page:click("#toggle")
		expect_unsupported(v, e, "page.click", "interactions")
		v, e = el:click()
		expect_unsupported(v, e, "element.click", "interactions")
		v, e = page:evaluate("1 + 1")
		expect_unsupported(v, e, "page.evaluate", "javascript")
		v, e = page:screenshot()
		expect_unsupported(v, e, "page.screenshot", "screenshot")
		v, e = page:html()
		expect_unsupported(v, e, "page.html", "html")
		v, e = page:handle_dialog(true)
		expect_unsupported(v, e, "page.handle_dialog", "dialogs")
	`)

	wantOps := []string{"wait_for main.interactions-page .ready", "element wait_for main.interactions-page #toggle"}
	if !slices.Equal(fake.ops, wantOps) {
		t.Errorf("driver ops = %v, want %v", fake.ops, wantOps)
	}
}

func TestModule_browserDialogScreenshotAndHTMLCapabilitiesDispatch(t *testing.T) {
	fake := newFakeBrowser(allCapabilities())
	adapter := browserlua.NewAdapter(fake)
	env := newLuaEnv(t, adapter.Module())

	execScript(t, env, `
		local webtest = require("webtest")

		local page = webtest.page("/interactions")
		local p, err = page:handle_dialog(true)
		assert(p == page and err == nil, tostring(err))
		p, err = page:handle_dialog(false)
		assert(p == page and err == nil, tostring(err))

		local shot, shot_err = page:screenshot()
		assert(shot_err == nil and string.sub(shot, 1, 4) == "\137PNG", tostring(shot_err))

		local html, html_err = page:html()
		assert(html_err == nil and html == "<html><body>fake</body></html>", tostring(html_err))

		local value, eval_err = page:evaluate("1 + 2")
		assert(eval_err == nil and value == 3, tostring(eval_err))
	`)

	wantOps := []string{"handle_dialog true", "handle_dialog false", "screenshot", "html", "evaluate 1 + 2"}
	if !slices.Equal(fake.ops, wantOps) {
		t.Errorf("driver ops = %v, want %v", fake.ops, wantOps)
	}
}

func TestModule_browserDiagnosticsAreBoundedOnErrorsAndDump(t *testing.T) {
	fake := newFakeBrowser(allCapabilities())
	fake.clickErr = errors.New("click failed")
	fake.dump = "last browser page: /interactions -> 200\nbody:\n" +
		strings.Repeat("padding-visible-page-", 400) + "END_MARKER"

	adapter := browserlua.NewAdapter(fake)
	env := newLuaEnv(t, adapter.Module())

	err := env.ExecString(`
		local webtest = require("webtest")
		local page = webtest.page("/interactions")
		local p, err = page:click("#toggle")
		assert(p == nil and type(err) == "table", tostring(err))
		assert(string.find(tostring(err), "click failed", 1, true), tostring(err))
		assert(string.find(tostring(err), "truncated", 1, true), tostring(err))
		assert(not string.find(tostring(err), "END_MARKER", 1, true), tostring(err))
		assert(#err.message <= 4096, "click error not bounded: " .. #err.message)

		local dump, dump_err = page:dump()
		assert(dump_err == nil, tostring(dump_err))
		assert(string.find(dump, "last browser page: /interactions", 1, true), tostring(dump))
		assert(string.find(dump, "truncated", 1, true), tostring(dump))
		assert(not string.find(dump, "END_MARKER", 1, true), tostring(dump))
		assert(#dump <= 4096, "dump not bounded: " .. #dump)
	`, "diagnostics_test.lua")
	if err != nil {
		t.Fatal(err)
	}

	if len(fake.ops) != 1 || fake.ops[0] != "click #toggle" {
		t.Errorf("driver ops = %v, want one click", fake.ops)
	}
}

func TestAdapter_capabilityErrorsPreserveSentinelWithoutDiagnosticNoise(t *testing.T) {
	fake := newFakeBrowser(browser.Capabilities{})
	adapter := browserlua.NewAdapter(fake)

	err := adapter.WaitFor("#toggle")
	if !errors.Is(err, browser.ErrUnsupportedCapability) {
		t.Fatalf("WaitFor error = %v, want ErrUnsupportedCapability", err)
	}

	if strings.Contains(err.Error(), fake.dump) {
		t.Errorf("unsupported capability error appended a dump: %v", err)
	}

	if len(fake.ops) != 0 {
		t.Errorf("driver ops = %v, want none for unsupported capability", fake.ops)
	}
}

func TestAdapter_closeClosesDriverOnceAndIsIdempotent(t *testing.T) {
	fake := newFakeBrowser(allCapabilities())
	fake.closeErr = errors.New("close failed")

	adapter := browserlua.NewAdapter(fake)
	if adapter.Driver() != fake {
		t.Error("Driver() did not return the wrapped browser driver")
	}

	if got := adapter.Capabilities(); got != fake.Capabilities() {
		t.Errorf("Capabilities() = %+v, want %+v", got, fake.Capabilities())
	}

	if err := adapter.Close(); !errors.Is(err, fake.closeErr) {
		t.Fatalf("first Close() = %v, want close failed", err)
	}

	if err := adapter.Close(); !errors.Is(err, fake.closeErr) {
		t.Fatalf("second Close() = %v, want stable close failed", err)
	}

	if fake.closeCalls != 1 {
		t.Errorf("driver Close calls = %d, want 1", fake.closeCalls)
	}
}

func TestAdapter_emptyModuleReportsNoDriverClearly(t *testing.T) {
	adapter := browserlua.NewAdapter(nil)
	env := newLuaEnv(t, adapter.Module())

	execScript(t, env, `
		local webtest = require("webtest")
		local page, err = webtest.page("/interactions")
		assert(page == nil and type(err) == "table", tostring(err))
		assert(string.find(tostring(err), "no driver configured", 1, true), tostring(err))

		local caps, caps_err = webtest.capabilities()
		assert(caps == nil and type(caps_err) == "table", tostring(caps_err))
		assert(string.find(tostring(caps_err), "no driver configured", 1, true), tostring(caps_err))
	`)

	if err := adapter.Close(); err != nil {
		t.Fatalf("Close on empty adapter: %v", err)
	}
}

func TestBrowserUnavailable_missingExecutableReturnsErrBrowserUnavailable(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "no-such-browser")

	_, err := chromedp.New(t, chromedp.WithExecutablePath(missing))
	if !errors.Is(err, chromedp.ErrBrowserUnavailable) {
		t.Fatalf("error = %v, want ErrBrowserUnavailable", err)
	}
}

func TestBrowserUnavailable_skipConvention(t *testing.T) {
	t.Run("skips when browser is optional", func(t *testing.T) {
		out := runBrowserUnavailableHelper(t, nil)

		for _, want := range []string{"SKIP", "browser unavailable", "configured browser executable"} {
			if !strings.Contains(out, want) {
				t.Errorf("skip output missing %q:\n%s", want, out)
			}
		}
	})

	t.Run("fails when HEX_REQUIRE_BROWSER=1", func(t *testing.T) {
		out := runBrowserUnavailableHelper(t, []string{"HEX_REQUIRE_BROWSER=1"})

		if !strings.Contains(out, "browser required but unavailable") {
			t.Errorf("required-browser output missing failure:\n%s", out)
		}
	})
}

func TestBrowserUnavailable_skipHelper(t *testing.T) {
	if os.Getenv("HEXTEST_BROWSER_UNAVAILABLE_HELPER") != "1" {
		t.Skip("helper process for TestBrowserUnavailable_skipConvention")
	}

	missing := filepath.Join(t.TempDir(), "no-such-browser")
	_ = openBrowser(t, chromedp.WithExecutablePath(missing))
}

func runBrowserUnavailableHelper(t *testing.T, extraEnv []string) string {
	t.Helper()

	//nolint:gosec // G204: os.Args[0] is the test binary itself, not untrusted input.
	cmd := exec.Command(os.Args[0], "-test.run=^TestBrowserUnavailable_skipHelper$", "-test.v")

	env := []string{"HEXTEST_BROWSER_UNAVAILABLE_HELPER=1"}

	for _, entry := range os.Environ() {
		if strings.HasPrefix(entry, "HEX_REQUIRE_BROWSER=") || strings.HasPrefix(entry, "HEXTEST_BROWSER_UNAVAILABLE_HELPER=") {
			continue
		}

		env = append(env, entry)
	}

	env = append(env, extraEnv...)
	cmd.Env = env

	out, err := cmd.CombinedOutput()
	if len(extraEnv) == 0 {
		if err != nil {
			t.Fatalf("skip helper failed: %v\n%s", err, out)
		}

		return string(out)
	}

	if err == nil {
		t.Fatalf("required-browser helper unexpectedly succeeded:\n%s", out)
	}

	return string(out)
}

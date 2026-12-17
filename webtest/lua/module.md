Drive HTTP acceptance tests from Lua and Teal page objects that stay portable across test tiers.

`hex/webtest/lua` installs the descriptor-backed `webtest` module into a
`hex/lua` environment. Bind it to a `*webtest.Client` from `webtest.New` (the
in-process app tier) or `webtest.NewURL` (an already-running server) to keep
the client's cookie jar, default headers, and last-response state across every
call. The same module and page API is the seam the browser tier plugs into
through `Bindings.Browser`.

Every function follows the module-wide `(value, err)` tuple: the result and
`nil` on success, `nil` and a structured error table on failure. Page and element methods are
plain Lua functions installed on plain Lua tables — there is no class system —
so a page module returned from a test-owned `features/pages` file adds custom
methods by assigning them, composes shared `features/actions` modules, and
returns `self` to chain:

```lua
-- features/pages/widgets.lua
local webtest = require("webtest")
local auth = require("actions.auth")

local widgets = {}

function widgets.new()
  local page = webtest.page("/widgets", "main.widgets-page")

  function page:sign_in(token)
    auth.sign_in(self, token)
    return self:visit()
  end

  function page:create_widget(name)
    return self:visit():fill("name", name):submit_form("form.widget-form")
  end

  return page
end

return widgets
```

A `bdd/lua` suite loads pages and actions from the caller-provided `fs.FS`, so
a feature step only requires the module and stores its page in per-scenario
`state`:

```lua
-- features/steps/widgets.lua
local widgets = require("pages.widgets")

Given("^I open the widgets page$", function()
  state.page = widgets.new()
end)

When("^I create a widget named \"([^\"]+)\"$", function(name)
  state.page:create_widget(name):find(".flash"):has_text("Saved " .. name)
end)
```

Install the module in the suite's fresh environment with
`bddlua.WithModules(webtestlua.New(webtestlua.Bindings{Driver: client}))` (or
`WithSetup` when each suite needs its own client). The framework never embeds
acceptance assets: the Go test file embeds `tests/acceptance/features` in
`_test.go`, or roots the suite at a top-level `features/` tree with
`os.DirFS`.

The portable vocabulary is `visit`, `current_path`, `status`, `body`, `find`,
`see`, `not_see`, page `fill`/`submit`/`submit_form`, and element assertions.
Browser-only operations — `wait_for`, `click`, `evaluate`, `handle_dialog`,
`screenshot`, `html`, `dump`, and element interactions — are capability-gated:
on the HTTP tier they return an error naming the missing capability
(`webtest/browser: unsupported capability: <name>`) instead of panicking, and
`capabilities()` reports every name false. A browser-tier binding supplies
`Bindings.Browser` (the `CapabilityDriver` seam, plus `DiagnosticsDriver` for
`page:dump`) to enable them on the same page objects and features. The
browser-tier binding lives in `hex/webtest/browser/lua`.

package lua_test

import (
	"embed"
	"fmt"
	"testing"

	"github.com/jordanbrauer/hex/i18n"
	i18nlua "github.com/jordanbrauer/hex/i18n/lua"
	hexlua "github.com/jordanbrauer/hex/lua"
)

//go:embed testdata/locales
var locales embed.FS

// newTranslator builds the fixture translator: English, Spanish and French
// from testdata/locales, with "messages" as the primary domain and "errors"
// as the secondary one.
func newTranslator(t *testing.T) *i18n.Translator {
	t.Helper()

	tr, err := i18n.NewTranslator(i18n.Options{
		FS:        locales,
		Root:      "testdata/locales",
		Languages: []string{"en", "es", "fr"},
		Domains:   []string{"messages", "errors"},
		Fallback:  "en",
	})
	if err != nil {
		t.Fatalf("NewTranslator: %v", err)
	}

	return tr
}

// newEnv installs the i18n module backed by tr on a fresh Environment.
func newEnv(t *testing.T, tr *i18n.Translator) *hexlua.Environment {
	t.Helper()

	env := hexlua.New()
	t.Cleanup(func() { _ = env.Close() })

	if err := i18nlua.New(i18nlua.Bindings{Translator: tr}).Install(env); err != nil {
		t.Fatalf("Install: %v", err)
	}

	return env
}

// exec runs script on env and fails the test with the Lua error.
func exec(t *testing.T, env *hexlua.Environment, script, name string) {
	t.Helper()

	if err := env.ExecString(script, name); err != nil {
		t.Fatalf("Exec: %v", err)
	}
}

func TestNew_zeroBindingsBuildsSchemaWithoutATranslator(t *testing.T) {
	module := i18nlua.New(i18nlua.Bindings{})

	if module.Name != "i18n" {
		t.Fatalf("Name = %q, want i18n", module.Name)
	}

	if module.Short == "" || module.Long == "" {
		t.Errorf("module docs not populated: short=%q long=%q", module.Short, module.Long)
	}

	if module.Stub != i18nlua.TypeStub {
		t.Errorf("Stub does not match TypeStub")
	}

	want := []string{
		"t", "tn", "tc", "tnc", "td", "tdn",
		"use", "current", "fallback", "languages", "is_translated",
	}

	funcs := module.Functions()
	if len(funcs) != len(want) {
		t.Fatalf("got %d functions, want %d", len(funcs), len(want))
	}

	for i, fn := range funcs {
		if fn.Name != want[i] {
			t.Errorf("function %d = %q, want %q", i, fn.Name, want[i])
		}

		if fn.Doc == "" {
			t.Errorf("%s has no doc", fn.Name)
		}

		if len(fn.Returns) != 2 {
			t.Errorf("%s returns %v, want (value, err)", fn.Name, fn.Returns)
		}
	}

	env := hexlua.New()
	t.Cleanup(func() { _ = env.Close() })

	if err := module.Install(env); err != nil {
		t.Fatalf("Install: %v", err)
	}

	// With no translator, every function reports the missing binding
	// instead of panicking on a nil dereference, before it reads arguments.
	for _, fn := range module.Functions() {
		t.Run(fn.Name, func(t *testing.T) {
			exec(t, env, fmt.Sprintf(`
				local i18n = require("i18n")
				local v, err = i18n.%s()
				if v ~= nil then error("expected nil value") end
				if err == nil then error("expected an error") end
				if not string.find(tostring(err), "no translator configured", 1, true) then
					error("unexpected message: " .. tostring(err))
				end
			`, fn.Name), "i18n_no_translator.lua")
		})
	}
}

func TestInstall_registersTypeStub(t *testing.T) {
	env := newEnv(t, newTranslator(t))

	if got := env.Types()["i18n"]; got != i18nlua.TypeStub {
		t.Errorf(`Types()["i18n"] = %q, want the i18n stub`, got)
	}
}

func TestT_translatesAndFormatsVars(t *testing.T) {
	env := newEnv(t, newTranslator(t))

	exec(t, env, `
		local i18n = require("i18n")

		local ok, err = i18n.use("es")
		if err ~= nil then error(err) end
		if not ok then error("use(es) ok=false") end

		local plain, err = i18n.t("Hello, world")
		if err ~= nil then error(err) end
		if plain ~= "Hola, mundo" then error("t = " .. tostring(plain)) end

		-- The optional trailing table is spread into the fmt call.
		local hello, err = i18n.t("Hello, %s", {"world"})
		if err ~= nil then error(err) end
		if hello ~= "Hola, world" then error("t vars = " .. tostring(hello)) end

		-- Integral Lua numbers arrive as integers, so %d formats.
		local page, err = i18n.t("Page %d", {3})
		if err ~= nil then error(err) end
		if page ~= "Página 3" then error("t numeric vars = " .. tostring(page)) end

		-- A missing msgid passes through unchanged, without an error.
		local missing, err = i18n.t("This key does not exist")
		if err ~= nil then error(err) end
		if missing ~= "This key does not exist" then
			error("missing = " .. tostring(missing))
		end
	`, "i18n_t.lua")
}

func TestTN_selectsPluralByCount(t *testing.T) {
	env := newEnv(t, newTranslator(t))

	exec(t, env, `
		local i18n = require("i18n")
		i18n.use("es")

		local one, err = i18n.tn("%d apple", "%d apples", 1, {1})
		if err ~= nil then error(err) end
		if one ~= "1 manzana" then error("n=1: " .. tostring(one)) end

		local many, err = i18n.tn("%d apple", "%d apples", 3, {3})
		if err ~= nil then error(err) end
		if many ~= "3 manzanas" then error("n=3: " .. tostring(many)) end

		-- Several positional vars are spread in order.
		local placed, err = i18n.tn("%d item in %s", "%d items in %s", 2, {2, "cart"})
		if err ~= nil then error(err) end
		if placed ~= "2 elementos en cart" then
			error("vars = " .. tostring(placed))
		end
	`, "i18n_tn.lua")
}

func TestTC_disambiguatesByContext(t *testing.T) {
	env := newEnv(t, newTranslator(t))

	exec(t, env, `
		local i18n = require("i18n")
		i18n.use("es")

		local menu, err = i18n.tc("File", "menu")
		if err ~= nil then error(err) end
		if menu ~= "Archivo" then error("menu = " .. tostring(menu)) end

		local verb, err = i18n.tc("File", "verb")
		if err ~= nil then error(err) end
		if verb ~= "Archivar este informe" then error("verb = " .. tostring(verb)) end
	`, "i18n_tc.lua")
}

func TestTNC_combinesPluralAndContext(t *testing.T) {
	env := newEnv(t, newTranslator(t))

	exec(t, env, `
		local i18n = require("i18n")
		i18n.use("es")

		local one, err = i18n.tnc("%d item", "%d items", 1, "cart", {1})
		if err ~= nil then error(err) end
		if one ~= "1 artículo" then error("n=1: " .. tostring(one)) end

		local many, err = i18n.tnc("%d item", "%d items", 2, "cart", {2})
		if err ~= nil then error(err) end
		if many ~= "2 artículos" then error("n=2: " .. tostring(many)) end
	`, "i18n_tnc.lua")
}

func TestTD_andTDN_readSecondaryDomain(t *testing.T) {
	env := newEnv(t, newTranslator(t))

	exec(t, env, `
		local i18n = require("i18n")
		i18n.use("es")

		local missing, err = i18n.td("errors", "not found")
		if err ~= nil then error(err) end
		if missing ~= "no encontrado" then error("td = " .. tostring(missing)) end

		local denied, err = i18n.td("errors", "unauthorized")
		if err ~= nil then error(err) end
		if denied ~= "no autorizado" then error("td = " .. tostring(denied)) end

		local many, err = i18n.tdn("errors", "%d error", "%d errors", 2, {2})
		if err ~= nil then error(err) end
		if many ~= "2 errores" then error("tdn = " .. tostring(many)) end
	`, "i18n_td.lua")
}

func TestUse_switchesActiveLanguage(t *testing.T) {
	env := newEnv(t, newTranslator(t))

	exec(t, env, `
		local i18n = require("i18n")

		local start, err = i18n.current()
		if err ~= nil then error(err) end
		if start ~= "en" then error("initial = " .. tostring(start)) end

		local ok, err = i18n.use("es")
		if err ~= nil then error(err) end
		if not ok then error("use(es) ok=false") end

		local es, err = i18n.t("Hello, world")
		if err ~= nil then error(err) end
		if es ~= "Hola, mundo" then error("es = " .. tostring(es)) end

		local ok, err = i18n.use("fr")
		if err ~= nil then error(err) end
		if not ok then error("use(fr) ok=false") end

		local fr, err = i18n.t("Hello, world")
		if err ~= nil then error(err) end
		if fr ~= "Bonjour le monde" then error("fr = " .. tostring(fr)) end
	`, "i18n_use.lua")
}

func TestGetters_reportTranslatorConfiguration(t *testing.T) {
	env := newEnv(t, newTranslator(t))

	exec(t, env, `
		local i18n = require("i18n")

		local fb, err = i18n.fallback()
		if err ~= nil then error(err) end
		if fb ~= "en" then error("fallback = " .. tostring(fb)) end

		local langs, err = i18n.languages()
		if err ~= nil then error(err) end
		if #langs ~= 3 then error("languages = " .. tostring(#langs)) end
		if langs[1] ~= "en" or langs[2] ~= "es" or langs[3] ~= "fr" then
			error("languages not sorted: " .. tostring(langs[1]) .. "," ..
				tostring(langs[2]) .. "," .. tostring(langs[3]))
		end

		-- Switching language changes current only; the rest is fixed.
		i18n.use("es")

		local cur, err = i18n.current()
		if err ~= nil then error(err) end
		if cur ~= "es" then error("current = " .. tostring(cur)) end

		local fb, err = i18n.fallback()
		if err ~= nil then error(err) end
		if fb ~= "en" then error("fallback after use = " .. tostring(fb)) end

		local langs, err = i18n.languages()
		if err ~= nil then error(err) end
		if #langs ~= 3 then error("languages after use = " .. tostring(#langs)) end
	`, "i18n_getters.lua")
}

func TestUse_unknownLanguageIsAnError(t *testing.T) {
	env := newEnv(t, newTranslator(t))

	exec(t, env, `
		local i18n = require("i18n")

		local ok, err = i18n.use("de")
		if ok ~= nil then error("use(de) returned " .. tostring(ok)) end
		if err == nil then error("use(de) did not fail") end
		if not string.find(tostring(err), "not loaded", 1, true) then
			error("unexpected message: " .. tostring(err))
		end

		-- A failed switch leaves the active language untouched.
		local cur, err = i18n.current()
		if err ~= nil then error(err) end
		if cur ~= "en" then error("current after failed use = " .. tostring(cur)) end
	`, "i18n_use_bad_lang.lua")
}

func TestIsTranslated_distinguishesPassthrough(t *testing.T) {
	env := newEnv(t, newTranslator(t))

	exec(t, env, `
		local i18n = require("i18n")
		i18n.use("es")

		local known, err = i18n.is_translated("Hello, world")
		if err ~= nil then error(err) end
		if not known then error("is_translated(known) = false") end

		local missing, err = i18n.is_translated("This key does not exist")
		if err ~= nil then error(err) end
		if missing then error("is_translated(missing) = true") end
	`, "i18n_is_translated.lua")
}

func TestVars_mustBeAnArrayTable(t *testing.T) {
	env := newEnv(t, newTranslator(t))

	exec(t, env, `
		local i18n = require("i18n")

		local s, err = i18n.t("Hello, world", "world")
		if s ~= nil then error("value = " .. tostring(s)) end
		if err == nil then error("non-table vars did not fail") end
		if not string.find(tostring(err), "expected table", 1, true) then
			error("unexpected message: " .. tostring(err))
		end
	`, "i18n_vars_type.lua")
}

func TestTN_rejectsNonIntegralCounts(t *testing.T) {
	env := newEnv(t, newTranslator(t))

	exec(t, env, `
		local i18n = require("i18n")

		local s, err = i18n.tn("%d apple", "%d apples", 2.5, {2.5})
		if s ~= nil then error("value = " .. tostring(s)) end
		if err == nil then error("fractional n did not fail") end
		if not string.find(tostring(err), "expected an integer", 1, true) then
			error("unexpected message: " .. tostring(err))
		end

		local s, err = i18n.tn("%d apple", "%d apples", 0/0, {})
		if s ~= nil then error("value = " .. tostring(s)) end
		if err == nil then error("NaN n did not fail") end
		if not string.find(tostring(err), "expected an integer", 1, true) then
			error("unexpected message: " .. tostring(err))
		end

		local s, err = i18n.tn("%d apple", "%d apples", math.huge, {})
		if s ~= nil then error("value = " .. tostring(s)) end
		if err == nil then error("huge n did not fail") end
		if not string.find(tostring(err), "out of range", 1, true) then
			error("unexpected message: " .. tostring(err))
		end

		local s, err = i18n.tn("%d apple", "%d apples", 3000000000, {})
		if s ~= nil then error("value = " .. tostring(s)) end
		if err == nil then error("out-of-range n did not fail") end
		if not string.find(tostring(err), "out of range", 1, true) then
			error("unexpected message: " .. tostring(err))
		end
	`, "i18n_tn_non_integral.lua")
}

func TestMissingArguments_areErrors(t *testing.T) {
	env := newEnv(t, newTranslator(t))

	exec(t, env, `
		local i18n = require("i18n")

		local s, err = i18n.tn("%d apple")
		if s ~= nil then error("value = " .. tostring(s)) end
		if err == nil then error("missing plural did not fail") end
		if not string.find(tostring(err), "expected string", 1, true) then
			error("unexpected message: " .. tostring(err))
		end

		local s, err = i18n.td("errors")
		if s ~= nil then error("value = " .. tostring(s)) end
		if err == nil then error("missing msgid did not fail") end
		if not string.find(tostring(err), "expected string", 1, true) then
			error("unexpected message: " .. tostring(err))
		end
	`, "i18n_missing_args.lua")
}

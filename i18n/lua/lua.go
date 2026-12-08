// Package lua exposes hex/i18n to Lua scripts as the "i18n" module.
//
//	local i18n = require("i18n")
//
//	local s, err = i18n.t("Hello, %s", {"world"})
//	local s, err = i18n.tn("%d apple", "%d apples", 3, {3})
//	local s, err = i18n.tc("File", "menu")
//	local ok, err = i18n.use("es")
//	local lang, err = i18n.current()
//
// The module wraps the application's *i18n.Translator — the multi-locale
// container hex/i18n/provider builds from the application's gettext tree and
// installs as the package-level default. Scripts switch language with
// `use`; every translation resolves against the active language. A missing
// msgid is returned unchanged — the fallback language is not a second lookup.
//
// gettext messages use Go's fmt verbs, so formatting arguments are
// positional. Lua cannot spread a list into a Go variadic call, so the
// module takes them as an optional trailing array table whose elements are
// spread into the translator in order:
//
//	local s, err = i18n.t("Hello, %s", {"world"})
//	local s, err = i18n.tn("%d apple", "%d apples", 3, {3})
//
// The plural count `n` is separate from `vars`: pass it in `vars` too when
// the message renders it with `%d`.
//
// Every function follows the module-wide (value, err) convention: the result
// and nil on success, nil and a message on failure. A missing translation is
// not an error — gettext returns the msgid unchanged; `is_translated` tells
// the two apart.
package lua

import (
	"embed"
	"math"

	"github.com/jordanbrauer/hex/i18n"
	hexlua "github.com/jordanbrauer/hex/lua"
)

// TypeStub is the Teal .d.tl source describing the `i18n` module. It is
// generated from the New descriptor by `hex gen lua`: edit the descriptor
// below, then run `just lua`, rather than editing the file by hand.
//
//go:embed i18n.d.tl
var TypeStub string

//go:embed module.md
var moduleMD string

//go:embed docs/*.md
var docsFS embed.FS

// Bindings configures the 'i18n' module.
type Bindings struct {
	// Translator is the multi-locale translator the module reads and
	// switches. Required at call time, not at construction time —
	// New(Bindings{}) builds the descriptor for stub generation without a
	// translator. The application owns the translator; the module never
	// closes or replaces it.
	Translator *i18n.Translator
}

// New returns the `i18n` module descriptor. It never dereferences Bindings or
// runs a handler, so New(Bindings{}) is safe and yields the complete module
// tree for schema and stub generation.
func New(b Bindings) *hexlua.Module {
	short, long := hexlua.ParseDoc(moduleMD)

	m := hexlua.NewModule("i18n")
	m.Short = short
	m.Long = long
	m.StubDoc = "Type stub for the `i18n` Lua module installed by hex/i18n/provider."
	m.Stub = TypeStub

	return m.
		Func("t", b.t,
			hexlua.Doc(hexlua.FuncDoc(docsFS, "t")),
			hexlua.Params(hexlua.Required("msgid", "string"), hexlua.Optional("vars", "{any}")),
			hexlua.Returns("string", "string"),
		).
		Func("tn", b.tn,
			hexlua.Doc(hexlua.FuncDoc(docsFS, "tn")),
			hexlua.Params(
				hexlua.Required("singular", "string"),
				hexlua.Required("plural", "string"),
				hexlua.Required("n", "integer"),
				hexlua.Optional("vars", "{any}"),
			),
			hexlua.Returns("string", "string"),
		).
		Func("tc", b.tc,
			hexlua.Doc(hexlua.FuncDoc(docsFS, "tc")),
			hexlua.Params(
				hexlua.Required("msgid", "string"),
				hexlua.Required("ctx", "string"),
				hexlua.Optional("vars", "{any}"),
			),
			hexlua.Returns("string", "string"),
		).
		Func("tnc", b.tnc,
			hexlua.Doc(hexlua.FuncDoc(docsFS, "tnc")),
			hexlua.Params(
				hexlua.Required("singular", "string"),
				hexlua.Required("plural", "string"),
				hexlua.Required("n", "integer"),
				hexlua.Required("ctx", "string"),
				hexlua.Optional("vars", "{any}"),
			),
			hexlua.Returns("string", "string"),
		).
		Func("td", b.td,
			hexlua.Doc(hexlua.FuncDoc(docsFS, "td")),
			hexlua.Params(
				hexlua.Required("domain", "string"),
				hexlua.Required("msgid", "string"),
				hexlua.Optional("vars", "{any}"),
			),
			hexlua.Returns("string", "string"),
		).
		Func("tdn", b.tdn,
			hexlua.Doc(hexlua.FuncDoc(docsFS, "tdn")),
			hexlua.Params(
				hexlua.Required("domain", "string"),
				hexlua.Required("singular", "string"),
				hexlua.Required("plural", "string"),
				hexlua.Required("n", "integer"),
				hexlua.Optional("vars", "{any}"),
			),
			hexlua.Returns("string", "string"),
		).
		Func("use", b.use,
			hexlua.Doc(hexlua.FuncDoc(docsFS, "use")),
			hexlua.Params(hexlua.Required("lang", "string")),
			hexlua.Returns("boolean", "string"),
		).
		Func("current", b.current,
			hexlua.Doc(hexlua.FuncDoc(docsFS, "current")),
			hexlua.Returns("string", "string"),
		).
		Func("fallback", b.fallback,
			hexlua.Doc(hexlua.FuncDoc(docsFS, "fallback")),
			hexlua.Returns("string", "string"),
		).
		Func("languages", b.languages,
			hexlua.Doc(hexlua.FuncDoc(docsFS, "languages")),
			hexlua.Returns("{string}", "string"),
		).
		Func("is_translated", b.isTranslated,
			hexlua.Doc(hexlua.FuncDoc(docsFS, "is_translated")),
			hexlua.Params(hexlua.Required("msgid", "string")),
			hexlua.Returns("boolean", "string"),
		)
}

// t: i18n.t(msgid, vars) -> (string, err)
func (b Bindings) t(c *hexlua.Call) (hexlua.Value, error) {
	tr, err := translator(c, b.Translator)
	if err != nil {
		return nil, err
	}

	msgid, err := c.String(1)
	if err != nil {
		return nil, err
	}

	args, err := vars(c, 2)
	if err != nil {
		return nil, err
	}

	return tr.T(msgid, args...), nil
}

// tn: i18n.tn(singular, plural, n, vars) -> (string, err)
func (b Bindings) tn(c *hexlua.Call) (hexlua.Value, error) {
	tr, err := translator(c, b.Translator)
	if err != nil {
		return nil, err
	}

	singular, err := c.String(1)
	if err != nil {
		return nil, err
	}

	plural, err := c.String(2)
	if err != nil {
		return nil, err
	}

	n, err := count(c, 3)
	if err != nil {
		return nil, err
	}

	args, err := vars(c, 4)
	if err != nil {
		return nil, err
	}

	return tr.TN(singular, plural, n, args...), nil
}

// tc: i18n.tc(msgid, ctx, vars) -> (string, err)
func (b Bindings) tc(c *hexlua.Call) (hexlua.Value, error) {
	tr, err := translator(c, b.Translator)
	if err != nil {
		return nil, err
	}

	msgid, err := c.String(1)
	if err != nil {
		return nil, err
	}

	ctx, err := c.String(2)
	if err != nil {
		return nil, err
	}

	args, err := vars(c, 3)
	if err != nil {
		return nil, err
	}

	return tr.TC(msgid, ctx, args...), nil
}

// tnc: i18n.tnc(singular, plural, n, ctx, vars) -> (string, err)
func (b Bindings) tnc(c *hexlua.Call) (hexlua.Value, error) {
	tr, err := translator(c, b.Translator)
	if err != nil {
		return nil, err
	}

	singular, err := c.String(1)
	if err != nil {
		return nil, err
	}

	plural, err := c.String(2)
	if err != nil {
		return nil, err
	}

	n, err := count(c, 3)
	if err != nil {
		return nil, err
	}

	ctx, err := c.String(4)
	if err != nil {
		return nil, err
	}

	args, err := vars(c, 5)
	if err != nil {
		return nil, err
	}

	return tr.TNC(singular, plural, n, ctx, args...), nil
}

// td: i18n.td(domain, msgid, vars) -> (string, err)
func (b Bindings) td(c *hexlua.Call) (hexlua.Value, error) {
	tr, err := translator(c, b.Translator)
	if err != nil {
		return nil, err
	}

	domain, err := c.String(1)
	if err != nil {
		return nil, err
	}

	msgid, err := c.String(2)
	if err != nil {
		return nil, err
	}

	args, err := vars(c, 3)
	if err != nil {
		return nil, err
	}

	return tr.TD(domain, msgid, args...), nil
}

// tdn: i18n.tdn(domain, singular, plural, n, vars) -> (string, err)
func (b Bindings) tdn(c *hexlua.Call) (hexlua.Value, error) {
	tr, err := translator(c, b.Translator)
	if err != nil {
		return nil, err
	}

	domain, err := c.String(1)
	if err != nil {
		return nil, err
	}

	singular, err := c.String(2)
	if err != nil {
		return nil, err
	}

	plural, err := c.String(3)
	if err != nil {
		return nil, err
	}

	n, err := count(c, 4)
	if err != nil {
		return nil, err
	}

	args, err := vars(c, 5)
	if err != nil {
		return nil, err
	}

	return tr.TDN(domain, singular, plural, n, args...), nil
}

// use: i18n.use(lang) -> (boolean, err)
func (b Bindings) use(c *hexlua.Call) (hexlua.Value, error) {
	tr, err := translator(c, b.Translator)
	if err != nil {
		return nil, err
	}

	lang, err := c.String(1)
	if err != nil {
		return nil, err
	}

	if useErr := tr.Use(lang); useErr != nil {
		return nil, useErr
	}

	return true, nil
}

// current: i18n.current() -> (string, err)
func (b Bindings) current(c *hexlua.Call) (hexlua.Value, error) {
	tr, err := translator(c, b.Translator)
	if err != nil {
		return nil, err
	}

	return tr.Current(), nil
}

// fallback: i18n.fallback() -> (string, err)
func (b Bindings) fallback(c *hexlua.Call) (hexlua.Value, error) {
	tr, err := translator(c, b.Translator)
	if err != nil {
		return nil, err
	}

	return tr.Fallback(), nil
}

// languages: i18n.languages() -> ({string}, err)
func (b Bindings) languages(c *hexlua.Call) (hexlua.Value, error) {
	tr, err := translator(c, b.Translator)
	if err != nil {
		return nil, err
	}

	return tr.Languages(), nil
}

// isTranslated: i18n.is_translated(msgid) -> (boolean, err)
func (b Bindings) isTranslated(c *hexlua.Call) (hexlua.Value, error) {
	tr, err := translator(c, b.Translator)
	if err != nil {
		return nil, err
	}

	msgid, err := c.String(1)
	if err != nil {
		return nil, err
	}

	return tr.IsTranslated(msgid), nil
}

// translator returns the configured translator, or a script error naming the
// missing binding.
func translator(c *hexlua.Call, tr *i18n.Translator) (*i18n.Translator, error) {
	if tr == nil {
		return nil, c.Errorf("no translator configured")
	}

	return tr, nil
}

// vars decodes the optional trailing `vars` array table at argument n and
// returns its elements in order. An absent argument yields nil, so messages
// without verbs need no table.
func vars(c *hexlua.Call, n int) ([]any, error) {
	var out []any

	if err := c.OptDecode(n, &out); err != nil {
		return nil, err
	}

	return out, nil
}

// count reads the plural count from argument n as a native integer. Lua has
// one number type, so a fractional value is a script error rather than a
// silent truncation.
func count(c *hexlua.Call, n int) (int, error) {
	num, err := c.Number(n)
	if err != nil {
		return 0, err
	}

	if math.IsNaN(num) || math.IsInf(num, 0) || num != math.Trunc(num) {
		return 0, c.Errorf("argument #%d: expected an integer, got %v", n, num)
	}

	if num < math.MinInt32 || num > math.MaxInt32 {
		return 0, c.Errorf("argument #%d: integer out of range", n)
	}

	return int(num), nil
}

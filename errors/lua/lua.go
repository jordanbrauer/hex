// Package lua exposes hex/errors to Lua scripts as the "errors" module.
//
// The module is a static, hand-written module descriptor (ADR-0026,
// ADR-0036): its runtime table, generated Teal stub, and hex(3) section all
// derive from one New call. Applications construct error definitions at
// runtime with the snake_case kind helpers — app-specific error codes are
// runtime values, never generated functions per code:
//
//	local errors = require("errors")
//
//	local ErrOutOfStock = errors.conflict(
//		"widget.out_of_stock",
//		"insufficient stock for {sku}"
//	)
//
//	local ok, err = widgets.reserve("A-1", 3)
//	if err ~= nil then
//		return nil, err
//	end
//
//	return ErrOutOfStock:with{
//		sku = "A-1",
//		requested = 3,
//		available = 1,
//	}
//
// Lua error values are immutable structured tables carrying code, kind,
// rendered message, attrs, fields, details, retryability, and visibility, with
// a metatable providing __tostring (the rendered message), :with(attrs), and
// :wrap(cause). Module helpers errors.is(err, definition_or_code) and
// errors.raise(err) inspect and raise them. Go module errors cross the same
// conversion seam (hex/lua ErrorToLua/ErrorFromLua), and the (value, err) tuple
// convention remains: err is a structured error table or nil (the pre-1.0
// string→table ABI change).
//
// The static errors descriptor is deliberately fixed and hand-written, unlike
// model/action Lua modules that are programmatically built from the model
// catalog. hex/lua/provider installs it as a foundational module alongside the
// other framework bindings.
package lua

import (
	"embed"
	"fmt"
	"sort"
	"strings"

	glua "github.com/yuin/gopher-lua"

	"github.com/jordanbrauer/hex/errors"
	hexlua "github.com/jordanbrauer/hex/lua"
)

// TypeStub is the Teal .d.tl source describing the `errors` module. It is
// generated from the New descriptor by `hex gen lua`: edit the descriptor
// below, then run `just lua`, rather than editing the file by hand.
//
//go:embed errors.d.tl
var TypeStub string

//go:embed module.md
var moduleMD string

//go:embed docs/*.md
var docsFS embed.FS

// Bindings configures the `errors` module. It is intentionally empty: the
// module is a static wrapper over hex/errors with no backend or application
// state, so New(Bindings{}) always builds the complete operable module.
type Bindings struct{}

// options is the decoded optional third argument shared by the kind helpers
// and errors.new. Pointer fields distinguish an absent key from an explicit
// zero value for retryability and metadata overrides.
type options struct {
	Kind       *string             `lua:"kind"`
	Fields     []errors.FieldError `lua:"fields"`
	Attrs      map[string]any      `lua:"attrs"`
	Details    map[string]any      `lua:"details"`
	Retryable  *bool               `lua:"retryable"`
	Visibility *string             `lua:"visibility"`
}

// New returns the `errors` module descriptor. It never dereferences Bindings
// or runs a handler, so New(Bindings{}) is safe and yields the complete module
// tree for schema and stub generation.
func New(b Bindings) *hexlua.Module {
	_ = b

	short, long := hexlua.ParseDoc(moduleMD)

	m := hexlua.NewModule("errors")
	m.Short = short
	m.Long = long
	m.StubDoc = "Type stub for the `errors` Lua module installed by hex/lua/provider."
	m.Stub = TypeStub

	return m.
		Record("error", hexlua.FuncDoc(docsFS, "error"),
			hexlua.RecordField{Name: "code", Type: "string"},
			hexlua.RecordField{Name: "kind", Type: "string"},
			hexlua.RecordField{Name: "message", Type: "string"},
			hexlua.RecordField{Name: "attrs", Type: "{string:any}"},
			hexlua.RecordField{Name: "fields", Type: "{field_error}"},
			hexlua.RecordField{Name: "details", Type: "{string:any}"},
			hexlua.RecordField{Name: "retryable", Type: "boolean"},
			hexlua.RecordField{Name: "visibility", Type: "string"},
			hexlua.RecordField{Name: "with", Type: "function(self: error, attrs: {string:any}): error"},
			hexlua.RecordField{Name: "wrap", Type: "function(self: error, cause: any): error"},
		).
		Record("field_error", hexlua.FuncDoc(docsFS, "field_error"),
			hexlua.RecordField{Name: "field", Type: "string"},
			hexlua.RecordField{Name: "path", Type: "{string}"},
			hexlua.RecordField{Name: "code", Type: "string"},
			hexlua.RecordField{Name: "message", Type: "string"},
		).
		Record("options", hexlua.FuncDoc(docsFS, "options"),
			hexlua.RecordField{Name: "kind", Type: "string"},
			hexlua.RecordField{Name: "fields", Type: "{field_error}"},
			hexlua.RecordField{Name: "attrs", Type: "{string:any}"},
			hexlua.RecordField{Name: "details", Type: "{string:any}"},
			hexlua.RecordField{Name: "retryable", Type: "boolean"},
			hexlua.RecordField{Name: "visibility", Type: "string"},
		).
		Func("invalid", kindHandler(errors.KindInvalidArgument),
			hexlua.Doc(hexlua.FuncDoc(docsFS, "invalid")),
			constructorParams(),
			hexlua.Returns("error", "error"),
		).
		Func("unauthorized", kindHandler(errors.KindUnauthorized),
			hexlua.Doc(hexlua.FuncDoc(docsFS, "unauthorized")),
			constructorParams(),
			hexlua.Returns("error", "error"),
		).
		Func("forbidden", kindHandler(errors.KindForbidden),
			hexlua.Doc(hexlua.FuncDoc(docsFS, "forbidden")),
			constructorParams(),
			hexlua.Returns("error", "error"),
		).
		Func("not_found", kindHandler(errors.KindNotFound),
			hexlua.Doc(hexlua.FuncDoc(docsFS, "not_found")),
			constructorParams(),
			hexlua.Returns("error", "error"),
		).
		Func("conflict", kindHandler(errors.KindConflict),
			hexlua.Doc(hexlua.FuncDoc(docsFS, "conflict")),
			constructorParams(),
			hexlua.Returns("error", "error"),
		).
		Func("rate_limited", kindHandler(errors.KindRateLimited),
			hexlua.Doc(hexlua.FuncDoc(docsFS, "rate_limited")),
			constructorParams(),
			hexlua.Returns("error", "error"),
		).
		Func("timeout", kindHandler(errors.KindTimeout),
			hexlua.Doc(hexlua.FuncDoc(docsFS, "timeout")),
			constructorParams(),
			hexlua.Returns("error", "error"),
		).
		Func("unavailable", kindHandler(errors.KindUnavailable),
			hexlua.Doc(hexlua.FuncDoc(docsFS, "unavailable")),
			constructorParams(),
			hexlua.Returns("error", "error"),
		).
		Func("internal", kindHandler(errors.KindInternal),
			hexlua.Doc(hexlua.FuncDoc(docsFS, "internal")),
			constructorParams(),
			hexlua.Returns("error", "error"),
		).
		Func("new", newHandler,
			hexlua.Doc(hexlua.FuncDoc(docsFS, "new")),
			constructorParams(),
			hexlua.Returns("error", "error"),
		).
		Func("is", isHandler,
			hexlua.Doc(hexlua.FuncDoc(docsFS, "is")),
			hexlua.Params(
				hexlua.Required("err", "error"),
				hexlua.Required("target", "any"),
			),
			hexlua.Returns("boolean", "error"),
		).
		Func("raise", nil,
			hexlua.Raw(raiseHandler),
			hexlua.Doc(hexlua.FuncDoc(docsFS, "raise")),
			hexlua.Params(hexlua.Required("err", "error")),
		)
}

// constructorParams is the shared schema for kind helpers and errors.new:
// (code, message, options?).
func constructorParams() hexlua.FuncOption {
	return hexlua.Params(
		hexlua.Required("code", "string"),
		hexlua.Required("message", "string"),
		hexlua.Optional("options", "options"),
	)
}

// kindHandler adapts one fixed kind helper to the module Handler signature.
func kindHandler(kind errors.Kind) hexlua.Handler {
	return func(c *hexlua.Call) (hexlua.Value, error) {
		return constructError(c, kind, true)
	}
}

// newHandler implements errors.new(code, message, options?).
func newHandler(c *hexlua.Call) (hexlua.Value, error) {
	return constructError(c, "", false)
}

// constructError decodes the shared constructor arguments and converts the
// resulting immutable canonical error to a structured Lua error table.
func constructError(c *hexlua.Call, fixed errors.Kind, fixedKind bool) (hexlua.Value, error) {
	code, err := c.String(1)
	if err != nil {
		return nil, err
	}

	message, err := c.String(2)
	if err != nil {
		return nil, err
	}

	opts, err := decodeOptions(c)
	if err != nil {
		return nil, err
	}

	definition, err := buildError(fixed, fixedKind, code, message, opts)
	if err != nil {
		return nil, err
	}

	return hexlua.ErrorToLua(c.L, definition), nil
}

// decodeOptions decodes the optional trailing options table strictly.
func decodeOptions(c *hexlua.Call) (options, error) {
	var opts options

	value := c.Arg(3)
	if value == nil || value == glua.LNil {
		return opts, nil
	}

	if _, ok := value.(*glua.LTable); !ok {
		return opts, fmt.Errorf("%s: argument #3: expected table, got %s", c.Name(), value.Type())
	}

	if err := c.OptDecode(3, &opts); err != nil {
		return opts, err
	}

	return opts, nil
}

// buildError constructs the canonical immutable error with the requested kind,
// fields, attrs, details, retryability, and visibility.
func buildError(fixed errors.Kind, fixedKind bool, code, message string, opts options) (*errors.Error, error) {
	if strings.TrimSpace(code) == "" {
		return nil, errors.Invalid("errors.code", "error code cannot be empty")
	}

	var base *errors.Error

	switch {
	case fixedKind:
		if opts.Kind != nil && *opts.Kind != "" && errors.Kind(*opts.Kind) != fixed {
			return nil, errors.Invalid("errors.options",
				fmt.Sprintf("kind %q cannot override the %s helper", *opts.Kind, fixed))
		}

		base = errorForKind(fixed, errors.Code(code), message)
	case opts.Kind != nil && *opts.Kind != "":
		kind := errors.Kind(*opts.Kind)
		if !knownKind(kind) {
			return nil, errors.Invalid("errors.options", fmt.Sprintf("unknown error kind %q", kind))
		}

		base = errorForKind(kind, errors.Code(code), message)
	default:
		base = errors.New(errors.Code(code), message)
	}

	if len(opts.Fields) > 0 {
		base = base.WithFields(opts.Fields...)
	}

	if len(opts.Attrs) > 0 {
		base = base.With(sortedArgs(opts.Attrs)...)
	}

	if len(opts.Details) > 0 {
		base = base.WithDetails(opts.Details)
	}

	if opts.Retryable != nil {
		base = base.Retryable(*opts.Retryable)
	}

	if opts.Visibility != nil && *opts.Visibility != "" {
		switch visibility := errors.Visibility(*opts.Visibility); visibility {
		case errors.VisibilityPublic, errors.VisibilityInternal:
			base = base.WithVisibility(visibility)
		default:
			return nil, errors.Invalid("errors.options", fmt.Sprintf("unknown error visibility %q", *opts.Visibility))
		}
	}

	return base, nil
}

// sortedArgs flattens attrs into slog-style key/value arguments in sorted key
// order so message templates render deterministically.
func sortedArgs(attrs map[string]any) []any {
	keys := make([]string, 0, len(attrs))
	for key := range attrs {
		keys = append(keys, key)
	}

	sort.Strings(keys)

	args := make([]any, 0, 2*len(keys))
	for _, key := range keys {
		args = append(args, key, attrs[key])
	}

	return args
}

// errorForKind returns a fresh canonical error with the exact kind requested.
func errorForKind(kind errors.Kind, code errors.Code, message string) *errors.Error {
	switch kind {
	case errors.KindInvalidArgument:
		return errors.Invalid(code, message)
	case errors.KindUnauthorized:
		return errors.Unauthorized(code, message)
	case errors.KindForbidden:
		return errors.Forbidden(code, message)
	case errors.KindNotFound:
		return errors.NotFound(code, message)
	case errors.KindConflict:
		return errors.Conflict(code, message)
	case errors.KindRateLimited:
		return errors.RateLimited(code, message)
	case errors.KindTimeout:
		return errors.Timeout(code, message)
	case errors.KindUnavailable:
		return errors.Unavailable(code, message)
	default:
		return errors.Internal(code, message)
	}
}

// knownKind reports whether kind is part of the canonical taxonomy.
func knownKind(kind errors.Kind) bool {
	switch kind {
	case errors.KindInvalidArgument,
		errors.KindUnauthorized,
		errors.KindForbidden,
		errors.KindNotFound,
		errors.KindConflict,
		errors.KindRateLimited,
		errors.KindTimeout,
		errors.KindUnavailable,
		errors.KindInternal:
		return true
	default:
		return false
	}
}

// isHandler implements errors.is(err, definition_or_code): it compares the
// structured error table's code with another error table's code or a literal
// code string.
func isHandler(c *hexlua.Call) (hexlua.Value, error) {
	errValue := c.Arg(1)
	if errValue == nil || errValue == glua.LNil {
		return false, nil
	}

	targetValue := c.Arg(2)

	errCode, ok, err := valueCode(c.Name(), 1, errValue)
	if err != nil {
		return nil, err
	}

	if !ok {
		return false, nil
	}

	targetCode, ok, err := targetCodeOf(c.Name(), targetValue)
	if err != nil {
		return nil, err
	}

	if !ok {
		return false, nil
	}

	return errCode == targetCode, nil
}

// valueCode reads an error table's code field.
func valueCode(label string, position int, value glua.LValue) (string, bool, error) {
	table, ok := value.(*glua.LTable)
	if !ok {
		return "", false, fmt.Errorf("%s: argument #%d: expected error table, got %s", label, position, value.Type())
	}

	code, ok := table.RawGetString("code").(glua.LString)
	if !ok || string(code) == "" {
		return "", false, nil
	}

	return string(code), true, nil
}

// targetCodeOf reads a definition table's code or a code string.
func targetCodeOf(label string, value glua.LValue) (string, bool, error) {
	switch v := value.(type) {
	case glua.LString:
		return string(v), string(v) != "", nil
	case *glua.LTable:
		return valueCode(label, 2, v)
	default:
		if value == nil || value == glua.LNil {
			return "", false, nil
		}

		return "", false, fmt.Errorf("%s: argument #2: expected error table or code string, got %s", label, value.Type())
	}
}

// raiseHandler implements errors.raise(err) as a raw function: it raises the
// structured error table itself so protected-call boundaries extract its
// metadata instead of stringifying it.
func raiseHandler(L *glua.LState) int {
	value := L.Get(1)

	if table, ok := value.(*glua.LTable); ok && isStructuredErrorTable(table) {
		L.Error(table, 1)

		return 0
	}

	err := errors.Invalid("errors.raise", "errors.raise expects a structured error table")
	L.Error(hexlua.ErrorToLua(L, err), 1)

	return 0
}

// isStructuredErrorTable reports whether table carries the full public shape
// errorInfoFromTable recognizes (non-empty code and kind plus a message field).
func isStructuredErrorTable(table *glua.LTable) bool {
	if table == nil {
		return false
	}

	code, codeOK := table.RawGetString("code").(glua.LString)
	kind, kindOK := table.RawGetString("kind").(glua.LString)
	_, messageOK := table.RawGetString("message").(glua.LString)

	return codeOK && kindOK && messageOK && code != "" && kind != ""
}

package lua

import (
	"errors"
	"fmt"
	"strings"

	"github.com/jordanbrauer/hex/lua/conv"

	lua "github.com/yuin/gopher-lua"
)

// Value is the Go value a Handler returns. The builder converts it with
// lua/conv, so scalars, slices and maps are all valid results. Returning
// nil pushes Lua's nil.
type Value = any

// Values is a multi-value result: the builder pushes it as a Lua array
// table, following the module convention that multiple logical return
// values travel in one table.
type Values []any

// Handler is the typed shape of a module function. It receives the call's
// arguments and returns the single value to push plus an error.
//
// The module builder emits Lua's (value, err) tuple for every typed function:
// an error becomes (nil, errTable); success pushes (value, nil). The error is
// converted through the canonical Lua/Go conversion seam (ErrorInfoOf/ErrorToLua)
// into a structured Lua error table carrying code, kind, message, fields,
// attrs, details, retryability, and visibility, so canonical *errors.Error and
// Coded/Kinded/Fielded errors keep their metadata. A panic in a typed handler
// is recovered at the callback boundary and returned as the same canonical
// internal error tuple, never escaping; its local traceback/stack is never
// encoded in the table. Handlers that need full control over the stack use the
// Raw function option instead; raw functions own their stack and error behavior.
//
// Moving err from a plain string to a structured table is the deliberate
// pre-1.0 ABI change recorded in ADR-0036/doc-15: err ~= nil and tostring(err)
// keep working, while code that treated err as a string must use err.message
// or tostring(err).
type Handler func(c *Call) (Value, error)

// Param describes one function argument for schema and stub generation.
type Param struct {
	// Name is the Lua-visible argument name.
	Name string

	// Type is the argument's Teal type, e.g. "string" or "{string:any}".
	Type string

	// Optional marks an argument the function can be called without.
	Optional bool

	// Doc is the argument's prose documentation, when it needs more than
	// the function doc.
	Doc string
}

// Required declares a required function argument.
func Required(name, typ string) Param {
	return Param{Name: name, Type: typ}
}

// Optional declares an optional function argument. Generated Teal stubs
// render it as a plain parameter — Teal function types have no
// optional-argument syntax — but Lua and Teal callers may still omit trailing
// arguments.
func Optional(name, typ string) Param {
	return Param{Name: name, Type: typ, Optional: true}
}

// Function is one function in a Module: its Lua name, documentation,
// schema metadata, and the handler that runs it. The handler is private so
// a Function can only be built through Module.Func, which enforces the
// tuple convention.
type Function struct {
	// Name is the function's key in the module table.
	Name string

	// Doc is the function's markdown documentation.
	Doc string

	// Params describes the function's arguments, in Lua call order.
	Params []Param

	// Returns lists the Teal types of the function's (value, err) tuple.
	Returns []string

	// VariadicType is the Teal type of the function's trailing `...`
	// arguments, e.g. "integer". An empty type means the function takes
	// no trailing arguments. Set it with the Variadic option; a variadic
	// function's generated stub ends its parameter list with
	// `...: <type>` and carries a `---@vararg <type>` tag.
	//
	// VariadicType is a Teal type string, like Param.Type, not a
	// Lua-visible identifier: Module.Validate applies the snake_case rule
	// to names only.
	VariadicType string

	handler Handler
	raw     lua.LGFunction
}

// FuncOption configures one Function added through Module.Func.
type FuncOption func(*Function)

// Doc sets a function's markdown documentation.
func Doc(text string) FuncOption {
	return func(f *Function) { f.Doc = text }
}

// Params sets a function's argument schema.
func Params(params ...Param) FuncOption {
	return func(f *Function) { f.Params = params }
}

// Returns sets the Teal types of a function's (value, err) tuple.
func Returns(types ...string) FuncOption {
	return func(f *Function) { f.Returns = types }
}

// Variadic declares that the function accepts trailing arguments after its
// fixed Params — the Lua `...` tail. The optional type is the Teal type every
// trailing argument must have and defaults to "any":
//
//	lua.Params(lua.Required("sql", "string")), lua.Variadic()
//	lua.Params(lua.Required("base", "integer")), lua.Variadic("integer")
//
// A generated stub renders the tail as `...: <type>` and tags it with
// `---@vararg <type>`. Handlers read the arguments with Call.Args or
// Call.ArgValues. At most one type is read; a blank type falls back to "any".
func Variadic(types ...string) FuncOption {
	return func(f *Function) {
		f.VariadicType = "any"

		if len(types) > 0 && strings.TrimSpace(types[0]) != "" {
			f.VariadicType = types[0]
		}
	}
}

// Raw installs a raw gopher-lua function in place of a typed Handler. Use it
// for functions whose stack behaviour the (value, err) convention cannot
// express; the function owns its own push count, error handling, and panic
// behavior. It is invoked inside the caller's protected Lua call, but bind does
// not add tuple recovery around a raw function, so it must not let a panic or
// stack imbalance escape.
func Raw(fn lua.LGFunction) FuncOption {
	return func(f *Function) { f.raw = fn }
}

// IsRaw reports whether the function was installed with the Raw option rather
// than a typed Handler. A raw function owns its own Lua stack behaviour, so the
// generator can describe it only from explicit descriptor metadata: without
// Params and Returns the generated stub has nothing to render. The framework
// catalogue check uses this to reject such a function (gen/framework), and a
// consumer application's own catalogue check can do the same.
func (f *Function) IsRaw() bool { return f.raw != nil }

// Record declares one auxiliary Teal record: the shape of a table a module
// function accepts or returns, such as a query or a result row. Records are
// declared on the module with Module.Record and rendered by `hex gen lua`
// alongside the module's own record, so function signatures can name them
// (`{document}`, `query`, `results`).
//
// A Record is hand-declared metadata, like Param.Type: deriving records from
// Go structs is deliberately not part of this API.
type Record struct {
	// Name is the Teal record name, e.g. "document".
	Name string

	// Doc is the record's markdown documentation.
	Doc string

	// Fields describes the record's fields, in declaration order.
	Fields []RecordField
}

// Field is a non-function member of a module table: a named value the module
// exposes next to its functions, such as env.name. Type is the field's Teal
// type and Value is the Go value Loader converts with lua/conv.
//
// A Field is static module metadata, not a function: it is declared on the
// descriptor with Module.Field, rendered into the generated stub as
// `name: type`, and set on the module table when the module is required.
// Because Value is descriptor input, a value lua/conv cannot represent is a
// programming error and raises a Lua error at require time.
type Field struct {
	// Name is the field's name in the module table.
	Name string

	// Type is the field's Teal type, e.g. "string".
	Type string

	// Value is the Go value the loader pushes under Name. It is converted
	// with lua/conv, so scalars, slices and maps are all valid.
	Value any
}

// RecordField is one field of an auxiliary Record: its Lua-visible name and
// its Teal type.
type RecordField struct {
	// Name is the field's name.
	Name string

	// Type is the field's Teal type, e.g. "string" or "{string:string}".
	Type string
}

// Module is the descriptor for one Lua module: a name, short and long
// documentation, function metadata, auxiliary records, and the Teal type
// stub describing the Lua-visible surface. Binding packages expose their
// modules as New(bindings) *Module; the descriptor is the single source of
// truth for runtime registration and stub generation.
//
// Constructing a Module never runs a handler or dereferences bindings, so
// New(zeroBindings) is safe — the generator can describe a module from a
// zero value.
type Module struct {
	// Name is the module's name in require(), e.g. "cache".
	Name string

	// Short is a one-line description used in listings and generated docs.
	Short string

	// Long is the full description of the module's behaviour.
	Long string

	// StubDoc is the one-line comment at the top of the module's
	// generated Teal stub, describing what the module is and which
	// provider installs it — e.g. "Type stub for the `cache` Lua module
	// installed by hex/cache/provider." The `hex gen lua` generator
	// emits it and the hex(3) manpage uses it as the module description.
	StubDoc string

	// Stub is the module's Teal .d.tl source. Install registers it with
	// Environment.SetType; an empty Stub registers no type. Generated
	// stubs are rendered from the function metadata by `hex gen lua` and
	// embedded from <pkg>/lua/<module>.d.tl.
	Stub string

	funcs   []*Function
	records []*Record
	fields  []*Field
}

// NewModule returns an empty Module named name. Modules are built with the
// fluent Func helper:
//
//	module := lua.NewModule("cache").
//		Func("get", b.get, lua.Params(lua.Required("key", "string")), lua.Returns("string", "any")).
//		Func("set", b.set)
func NewModule(name string) *Module {
	return &Module{Name: name}
}

// Func adds a function to the module and returns the module for chaining.
// opts attach the function's documentation and schema metadata. Pass a nil
// handler with the Raw option for functions that manage the Lua stack
// themselves; Func panics when neither is supplied or when both are.
func (m *Module) Func(name string, handler Handler, opts ...FuncOption) *Module {
	fn := &Function{Name: name, handler: handler}

	for _, opt := range opts {
		opt(fn)
	}

	if fn.handler == nil && fn.raw == nil {
		panic(fmt.Sprintf("lua: module %q function %q has no handler", m.Name, name))
	}

	if fn.handler != nil && fn.raw != nil {
		panic(fmt.Sprintf("lua: module %q function %q has both a handler and a raw function", m.Name, name))
	}

	m.funcs = append(m.funcs, fn)

	return m
}

// Field declares a non-function module member and returns the module for
// chaining. Fields render before the functions in the generated stub, in
// declaration order, and Loader sets each one on the module table:
//
//	module.Field("name", "string", string(b.Environment)).
//	Func("current", b.current, lua.Returns("string", "any"))
//
// This is how a module exposes a constant next to its functions (env.name) —
// the Lua-visible counterpart of a Go struct field rather than a method.
func (m *Module) Field(name, typ string, value any) *Module {
	m.fields = append(m.fields, &Field{Name: name, Type: typ, Value: value})

	return m
}

// Record declares an auxiliary Teal record on the module and returns the
// module for chaining. Function signatures reference the record by name:
//
//	module.Record("document", doc,
//		lua.RecordField{Name: "id", Type: "string"},
//		lua.RecordField{Name: "fields", Type: "{string:string}"},
//	).
//	Func("add", b.add, lua.Params(lua.Required("documents", "{document}")))
//
// Records render after the module's own record, so the stub's leading doc
// comment stays the module description the manpage renderer reads for hex(3).
func (m *Module) Record(name, doc string, fields ...RecordField) *Module {
	rec := &Record{Name: name, Doc: doc, Fields: make([]RecordField, len(fields))}
	copy(rec.Fields, fields)

	m.records = append(m.records, rec)

	return m
}

// Functions returns a new slice holding the module's function
// descriptors, in registration order. The descriptors themselves are
// owned by the module and must not be mutated.
func (m *Module) Functions() []*Function {
	out := make([]*Function, len(m.funcs))
	copy(out, m.funcs)

	return out
}

// Fields returns a new slice holding the module's non-function member
// descriptors, in declaration order. The descriptors themselves are owned
// by the module and must not be mutated.
func (m *Module) Fields() []*Field {
	out := make([]*Field, len(m.fields))
	copy(out, m.fields)

	return out
}

// Records returns a new slice holding the module's auxiliary record
// descriptors, in declaration order. The descriptors themselves are owned
// by the module and must not be mutated.
func (m *Module) Records() []*Record {
	out := make([]*Record, len(m.records))
	copy(out, m.records)

	return out
}

// Loader returns the preload loader that installs the module table. It is
// the gopher-lua half of Install, exposed for consumers that manage their
// own Environment registration.
//
// The loader sets the module's declared Fields and functions on a fresh
// table. A Field whose Value lua/conv cannot represent raises a Lua error
// naming the module and field, since descriptor metadata is programming
// input rather than script input.
func (m *Module) Loader() lua.LGFunction {
	funcs := make(map[string]lua.LGFunction, len(m.funcs))

	for _, fn := range m.funcs {
		funcs[fn.Name] = m.bind(fn)
	}

	fields := m.Fields()

	return func(L *lua.LState) int {
		mod := L.SetFuncs(L.NewTable(), funcs)

		for _, field := range fields {
			lv, err := conv.ToLua(L, field.Value)
			if err != nil {
				L.RaiseError("lua: module %q field %q: %v", m.Name, field.Name, err)
			}

			L.SetField(mod, field.Name, lv)
		}

		L.Push(mod)

		return 1
	}
}

// Install registers the module's functions under its name and, when the
// module carries a stub, records its Teal type on env. It is the one call
// a provider makes during Register:
//
//	module.Install(env)
//
// Install validates the descriptor first (Module.Validate): a Lua-visible
// name that is not snake_case is a descriptor error and fails installation,
// so the runtime module and its generated stub cannot disagree about the
// surface (ADR-0026).
func (m *Module) Install(env *Environment) error {
	if m == nil {
		return errors.New("lua: install module: nil module")
	}

	if env == nil {
		return fmt.Errorf("lua: install module %q: nil environment", m.Name)
	}

	if err := m.Validate(); err != nil {
		return err
	}

	env.PreloadModule(m.Name, m.Loader())

	if m.Stub != "" {
		env.SetType(m.Name, m.Stub)
	}

	return nil
}

// bind turns a Function descriptor into the gopher-lua function the module
// table holds, applying the (value, err) tuple convention with structured Lua
// error tables on the error branch (ADR-0036).
func (m *Module) bind(fn *Function) lua.LGFunction {
	if fn.raw != nil {
		return fn.raw
	}

	label := m.Name + "." + fn.Name

	return func(L *lua.LState) int {
		value, err := invokeModuleCallback(L, label, fn.handler)
		if err != nil {
			return pushTuple(L, lua.LNil, ErrorToLua(L, err))
		}

		return pushTuple(L, value, lua.LNil)
	}
}

// invokeModuleCallback runs one typed module callback end to end (handler,
// value conversion, and tuple preparation) under a last-resort recover so a Go
// callback panic becomes a canonical internal error in the (nil, err) tuple
// rather than escaping the module boundary. Raw functions do not pass through
// here: they own their stack and error behavior and rely on the outer protected
// VM call.
func invokeModuleCallback(L *lua.LState, label string, handler Handler) (value lua.LValue, err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			value = nil
			err = RecoveredPanicError(label, recovered)
		}
	}()

	result, handlerErr := handler(&Call{L: L, fn: label})
	if handlerErr != nil {
		return nil, handlerErr
	}

	lv, convErr := conv.ToLua(L, result)
	if convErr != nil {
		return nil, fmt.Errorf("%s: %v", label, convErr)
	}

	return lv, nil
}

// pushTuple pushes a module function's (value, err) pair.
func pushTuple(L *lua.LState, value, err lua.LValue) int {
	L.Push(value)
	L.Push(err)

	return 2
}

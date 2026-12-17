package lua

import (
	"fmt"
	"runtime/debug"
	"sort"
	"strings"

	lua "github.com/yuin/gopher-lua"

	"github.com/jordanbrauer/hex/errors"
	"github.com/jordanbrauer/hex/lua/conv"
)

// Canonical error codes attached to failures originating at a Lua boundary.
// Structured Lua error tables keep their own application code; these codes
// classify compiler, VM, and Go-callback failures that have no Lua error value.
const (
	// CodeCompile classifies parse, type-check, and load failures that happen
	// before a script executes.
	CodeCompile errors.Code = "lua.compile"
	// CodeRuntime classifies Lua VM/runtime failures raised as strings.
	CodeRuntime errors.Code = "lua.runtime"
	// CodeRaw classifies an explicit raw Lua error("msg")/returned raw value.
	CodeRaw errors.Code = "lua.raw"
	// CodeCallbackPanic classifies a Go callback panic caught by gopher-lua's
	// protected call.
	CodeCallbackPanic errors.Code = "lua.callback_panic"
	// CodeRecoveredPanic classifies an escaped panic caught by the last-resort
	// recover at a hex Lua boundary.
	CodeRecoveredPanic errors.Code = "lua.recovered_panic"
)

// Internal attribute keys attached to canonical Lua boundary errors. They are
// local reporting metadata and never appear in an ErrorEnvelope or structured
// Lua error table.
const (
	// AttrTraceback is the local Lua traceback, or Go stack for an escaped panic.
	AttrTraceback = "lua.traceback"
	// AttrMessage is the local boundary message without the traceback tail.
	AttrMessage = "lua.message"
	// AttrFailureKind is the FailureKind string for the boundary failure.
	AttrFailureKind = "lua.failure_kind"
	// AttrSource is the script path, chunk name, or callback label.
	AttrSource = "lua.source"
)

// FailureKind classifies where a Lua boundary failure originated. It is kept
// as local metadata; the canonical Go error Code/Kind remain the wire contract.
type FailureKind string

const (
	// FailureCompile is a parse, type-check, or load failure before execution.
	FailureCompile FailureKind = "compile"
	// FailureRuntime is a Lua VM/runtime error raised as a string.
	FailureRuntime FailureKind = "runtime"
	// FailureRaw is an explicit raw Lua error("msg") or returned raw value.
	FailureRaw FailureKind = "raw"
	// FailureStructured is a structured Lua error table converted to Go.
	FailureStructured FailureKind = "structured"
	// FailureCallbackPanic is a Go callback panic caught by a protected call.
	FailureCallbackPanic FailureKind = "callback_panic"
	// FailureRecoveredPanic is an escaped panic caught by a last-resort recover.
	FailureRecoveredPanic FailureKind = "recovered_panic"
)

// ErrorInfo is the structured, transport-neutral representation of an error
// crossing the Go/Lua boundary. It is the conversion seam TASK-220's
// require("errors") module and boundary adapters build on: Go errors project
// to it with ErrorInfoOf, Lua error tables convert back through ErrorFromLua,
// and ErrorInfoToLua renders the wire-safe Lua table shape (code, kind,
// message, fields, attrs, details, retryable, visibility). Traceback is local
// reporting metadata and is never encoded into the Lua table.
type ErrorInfo struct {
	Code       errors.Code
	Kind       errors.Kind
	Message    string
	Template   string
	Fields     []errors.FieldError
	Attrs      map[string]any
	Details    map[string]any
	Retryable  bool
	Visibility errors.Visibility
	Traceback  string
	// Model and Action carry optional model/action context from *model.Error
	// wrappers without importing hex/model into the Lua conversion seam.
	Model  string
	Action string
}

// ErrorInfoOf projects any Go error into the structured Lua conversion seam.
// Canonical and custom Coded/Kinded/Fielded errors keep their metadata through
// errors.EnvelopeOf; plain Go errors normalize to internal keeping their local
// message for trusted in-process Lua callers while their public envelope stays
// generic. The template is preserved only for an exact canonical *errors.Error
// or a structured Lua boundary error so Lua :with can re-render named
// placeholders without discarding contextual wrapper text. Model/action
// wrappers expose Model/Action locally and, for public errors, add model and
// action to the public attrs map so Lua error tables keep the same structured
// context as HTTP/MCP/CLI without changing the fixed error table shape.
func ErrorInfoOf(err error) ErrorInfo {
	if err == nil {
		return ErrorInfo{}
	}

	envelope := errors.EnvelopeOf(err)
	message := envelope.Message
	template := templateOf(err)

	if local, ok := boundaryLocalMessage(err); ok {
		message = local
		if FailureKindOf(err) != FailureStructured {
			template = ""
		}
	} else if !isCanonicalError(err) {
		message = LocalMessage(err)
	}

	visibility := errors.VisibilityOf(err)
	modelName, actionName := modelActionContextOf(err)
	attrs := envelope.Attrs

	if visibility != errors.VisibilityInternal && (modelName != "" || actionName != "") {
		attrs = withModelActionAttrs(attrs, modelName, actionName)
	}

	return ErrorInfo{
		Code:       envelope.Code,
		Kind:       envelope.Kind,
		Message:    message,
		Template:   template,
		Fields:     envelope.Fields,
		Attrs:      attrs,
		Details:    envelope.Details,
		Retryable:  envelope.Retryable,
		Visibility: visibility,
		Traceback:  TracebackOf(err),
		Model:      modelName,
		Action:     actionName,
	}
}

// modelActionContextOf extracts optional model/action context from wrappers
// such as *model.Error without importing hex/model into hex/lua.
func modelActionContextOf(err error) (string, string) {
	var carrier interface {
		Model() string
		Action() string
	}

	if !errors.As(err, &carrier) {
		return "", ""
	}

	return carrier.Model(), carrier.Action()
}

// withModelActionAttrs copies attrs and includes public model/action context
// when not already present, so Lua error tables carry the same structured
// context as other projections without changing the fixed error table shape.
func withModelActionAttrs(attrs map[string]any, modelName, actionName string) map[string]any {
	if modelName == "" && actionName == "" {
		return attrs
	}

	out := make(map[string]any, len(attrs)+2)
	for key, value := range attrs {
		out[key] = value
	}

	if modelName != "" {
		if _, exists := out["model"]; !exists {
			out["model"] = modelName
		}
	}

	if actionName != "" {
		if _, exists := out["action"]; !exists {
			out["action"] = actionName
		}
	}

	return out
}

// boundaryLocalMessage returns the local boundary message stored in a Lua
// boundary error's internal AttrMessage metadata. Those errors keep a generic
// public envelope but preserve their local text for trusted Lua scripts and
// local reports.
func boundaryLocalMessage(err error) (string, bool) {
	var canonical *errors.Error
	if !errors.As(err, &canonical) || canonical == nil {
		return "", false
	}

	attrs := canonical.InternalAttrs()
	if attrs == nil {
		return "", false
	}

	message, ok := attrs[AttrMessage].(string)

	return message, ok
}

// templateOf returns err's canonical message template when err is itself a
// canonical *errors.Error. Contextual wrappers such as fmt.Errorf("%w", ...) or
// model.Error carry their own rendered context prefix; keeping their underlying
// template would let :with discard that context, so wrappers yield "".
func templateOf(err error) string {
	var canonical *errors.Error
	if errors.As(err, &canonical) && error(canonical) == err {
		return canonical.Template()
	}

	return ""
}

// GoError rebuilds a canonical *errors.Error from the structured representation.
// Visibility, retryability, fields, public details, attrs, and the local
// traceback metadata are preserved; unknown kinds fall back to errors.New.
func (info ErrorInfo) GoError() *errors.Error {
	code := info.Code
	if code == "" {
		code = errors.CodeInternal
	}

	kind := info.Kind
	if !isKnownKind(kind) {
		kind = errors.KindInternal
		info.Visibility = errors.VisibilityInternal
	}

	message := info.Template
	if message == "" {
		message = info.Message
	}

	base := canonicalErrorForKind(kind, code, message)

	if info.Visibility != "" {
		base = base.WithVisibility(info.Visibility)
	}

	base = base.Retryable(info.Retryable)

	if len(info.Fields) > 0 {
		base = base.WithFields(info.Fields...)
	}

	if len(info.Details) > 0 {
		base = base.WithDetails(info.Details)
	}

	if len(info.Attrs) > 0 {
		keys := make([]string, 0, len(info.Attrs))
		for key := range info.Attrs {
			keys = append(keys, key)
		}

		sort.Strings(keys)

		args := make([]any, 0, 2*len(keys))
		for _, key := range keys {
			args = append(args, key, info.Attrs[key])
		}

		base = base.With(args...)
	}

	if info.Traceback != "" {
		base = base.WithInternal(
			AttrTraceback, info.Traceback,
			AttrFailureKind, string(FailureStructured),
		)
	}

	return base
}

// ErrorInfoToLua renders ErrorInfo as the structured Lua error table shape:
// code, kind, message, fields, attrs, details, retryable, and visibility, with
// an immutable metatable providing __tostring plus :with(attrs) and :wrap(cause)
// that return new error tables rather than mutating the receiver. Traceback,
// cause chains from Go, and internal-only attributes are never encoded.
func ErrorInfoToLua(L *lua.LState, info ErrorInfo) *lua.LTable {
	if L == nil {
		return nil
	}

	return errorInfoToLuaTable(L, info, nil)
}

// errorInfoToLuaTable builds one structured error table and its metatable.
// cause is stored only in the metatable (never as a table field) so :wrap
// survives Lua-to-Go conversion without leaking into public table fields.
func errorInfoToLuaTable(L *lua.LState, info ErrorInfo, cause lua.LValue) *lua.LTable {
	table := L.NewTable()
	writeErrorScalarFields(table, info)

	visibility := info.Visibility
	if visibility == "" {
		visibility = defaultVisibilityForKind(info.Kind)
	}

	table.RawSetString("visibility", lua.LString(string(visibility)))
	writeErrorCollections(L, table, info, visibility)

	L.SetMetatable(table, newErrorMetatable(L, info, cause))

	return table
}

// writeErrorScalarFields sets the scalar public fields on a structured table.
func writeErrorScalarFields(table *lua.LTable, info ErrorInfo) {
	table.RawSetString("code", lua.LString(string(info.Code)))
	table.RawSetString("kind", lua.LString(string(info.Kind)))
	table.RawSetString("message", lua.LString(info.Message))
	table.RawSetString("retryable", lua.LBool(info.Retryable))
}

// writeErrorCollections sets fields, attrs, and details unless visibility is
// internal (which suppresses all three on the wire-safe table shape).
func writeErrorCollections(L *lua.LState, table *lua.LTable, info ErrorInfo, visibility errors.Visibility) {
	if visibility == errors.VisibilityInternal {
		return
	}

	if len(info.Fields) > 0 {
		fields := L.NewTable()

		for _, field := range info.Fields {
			fields.Append(errorFieldToLua(L, field))
		}

		table.RawSetString("fields", fields)
	}

	if len(info.Attrs) > 0 {
		if lv, err := conv.ToLua(L, info.Attrs); err == nil {
			table.RawSetString("attrs", lv)
		}
	}

	if len(info.Details) > 0 {
		if lv, err := conv.ToLua(L, info.Details); err == nil {
			table.RawSetString("details", lv)
		}
	}
}

// errorFieldToLua renders one structured FieldError table.
func errorFieldToLua(L *lua.LState, field errors.FieldError) *lua.LTable {
	item := L.NewTable()
	item.RawSetString("field", lua.LString(field.Field))
	item.RawSetString("code", lua.LString(field.Code))
	item.RawSetString("message", lua.LString(field.Message))

	if len(field.Path) > 0 {
		path := L.NewTable()
		for _, segment := range field.Path {
			path.Append(lua.LString(segment))
		}

		item.RawSetString("path", path)
	}

	return item
}

// newErrorMetatable builds the error table metatable with __index pointing at
// itself plus __tostring, :with, and :wrap.
func newErrorMetatable(L *lua.LState, info ErrorInfo, cause lua.LValue) *lua.LTable {
	mt := L.NewTable()
	mt.RawSetString("__index", mt)

	if info.Template != "" && info.Visibility != errors.VisibilityInternal {
		mt.RawSetString(metaTemplateKey, lua.LString(info.Template))
	}

	if cause != nil && cause != lua.LNil {
		mt.RawSetString(metaCauseKey, cause)
	}

	mt.RawSetString("__tostring", L.NewFunction(errorTostringMethod))
	mt.RawSetString("with", L.NewFunction(errorWithMethod(L, info)))
	mt.RawSetString("wrap", L.NewFunction(errorWrapMethod(L, info)))

	return mt
}

// errorTostringMethod renders the table's message field.
func errorTostringMethod(L *lua.LState) int {
	self := L.CheckTable(1)
	message := self.RawGetString("message")
	if message == lua.LNil {
		message = lua.LString("")
	}

	L.Push(message)

	return 1
}

// errorWithMethod returns the :with(attrs) metatable method bound to info.
func errorWithMethod(L *lua.LState, info ErrorInfo) lua.LGFunction {
	return func(L *lua.LState) int {
		self := L.CheckTable(1)

		attrs, decodeErr := errorTableAttrsArg(L.Get(2))
		if decodeErr != nil {
			return raiseLuaArgumentError(L, "errors.with", decodeErr.Error())
		}

		next := info.withAttrs(attrs)
		L.Push(errorInfoToLuaTable(L, next, errorTableCause(self)))

		return 1
	}
}

// errorWrapMethod returns the :wrap(cause) metatable method bound to info.
func errorWrapMethod(L *lua.LState, info ErrorInfo) lua.LGFunction {
	return func(L *lua.LState) int {
		_ = L.CheckTable(1)
		causeValue := L.Get(2)

		var out *lua.LTable
		if causeValue == lua.LNil {
			// wrap(nil) returns an unwrapped copy of self.
			out = errorInfoToLuaTable(L, info, nil)
		} else {
			out = errorInfoToLuaTable(L, info, causeValue)
		}

		L.Push(out)

		return 1
	}
}

// Metatable keys used for local Lua error table metadata that must not appear
// as public table fields.
const (
	metaTemplateKey = "__hex_template"
	metaCauseKey    = "__hex_cause"
)

// errorTableAttrsArg converts the attrs argument of :with into a map. An empty
// table is an empty map; any other non-table is an argument error.
func errorTableAttrsArg(value lua.LValue) (map[string]any, error) {
	if value == nil || value == lua.LNil {
		return nil, nil
	}

	tbl, ok := value.(*lua.LTable)
	if !ok {
		return nil, fmt.Errorf("want table, got %s", value.Type())
	}

	if tableIsEmpty(tbl) {
		return map[string]any{}, nil
	}

	converted, err := conv.ToGo(tbl)
	if err != nil {
		return nil, err
	}

	attrs, ok := converted.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("want a string-keyed attrs table")
	}

	return attrs, nil
}

// tableIsEmpty reports whether tbl has no array or string-key entries.
func tableIsEmpty(tbl *lua.LTable) bool {
	empty := true
	tbl.ForEach(func(_, _ lua.LValue) { empty = false })

	return empty
}

// withAttrs returns a copy of info with attrs merged and the message re-rendered
// from the template. It never mutates info. Internal errors whose table message
// is already the generic internal message stay generic; locally-preserved plain
// error messages keep rendering locally.
func (info ErrorInfo) withAttrs(attrs map[string]any) ErrorInfo {
	next := info

	if len(attrs) > 0 || len(info.Attrs) > 0 {
		merged := make(map[string]any, len(info.Attrs)+len(attrs))
		for key, value := range info.Attrs {
			merged[key] = value
		}

		for key, value := range attrs {
			merged[key] = value
		}

		next.Attrs = merged
	}

	if len(attrs) == 0 {
		return next
	}

	base := info.GoError()
	base = base.With(sortedAttrArgs(attrs)...)

	if info.Visibility == errors.VisibilityInternal && info.Message == errors.DefaultInternalMessage {
		return next
	}

	next.Message = base.Message()

	return next
}

// sortedAttrArgs flattens attrs into slog-style key/value arguments in sorted
// key order for deterministic rendering.
func sortedAttrArgs(attrs map[string]any) []any {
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

// errorTableCause reads the local wrapped cause hidden in a structured error
// table's metatable, if any.
func errorTableCause(table *lua.LTable) lua.LValue {
	if table == nil {
		return nil
	}

	mt, ok := table.Metatable.(*lua.LTable)
	if !ok {
		return nil
	}

	cause := mt.RawGetString(metaCauseKey)
	if cause == lua.LNil {
		return nil
	}

	return cause
}

// raiseLuaArgumentError raises a structured invalid_argument error table from a
// Lua table method, preserving the error contract instead of raising a raw
// string.
func raiseLuaArgumentError(L *lua.LState, code string, message string) int {
	err := errors.Invalid(errors.Code(code), message)
	L.Error(errorInfoToLuaTable(L, ErrorInfoOf(err), nil), 1)

	return 0
}

// ErrorToLua converts any Go error into the structured Lua error value seam
// representation. Nil becomes lua.LNil; every other error becomes a structured
// table (see ErrorInfoToLua). TASK-220 wires this value into the public
// require("errors") module and module bindings.
func ErrorToLua(L *lua.LState, err error) lua.LValue {
	if L == nil || err == nil {
		return lua.LNil
	}

	return ErrorInfoToLua(L, ErrorInfoOf(err))
}

// ErrorFromLua converts a Lua error value into a canonical Go error. A
// structured error table keeps its code/kind/message/fields/attrs/details,
// retryability, and visibility; a plain string or unrecognized value is a raw
// Lua error mapped to canonical internal/lua.raw with its message kept locally.
// Nil values yield nil.
func ErrorFromLua(value lua.LValue) error {
	if value == nil || value == lua.LNil {
		return nil
	}

	if table, ok := value.(*lua.LTable); ok {
		if info, structured := errorInfoFromTable(table); structured {
			base := info.GoError()

			if cause := errorTableCause(table); cause != nil {
				if causeErr := errorFromLuaValue(cause, map[*lua.LTable]bool{table: true}, 1); causeErr != nil {
					base = base.Wrap(causeErr)
				}
			}

			return base
		}
	}

	message := luaValueText(value)

	return errors.Internal(CodeRaw, message).WithInternal(
		AttrMessage, message,
		AttrFailureKind, string(FailureRaw),
	)
}

// errorFromLuaValue converts a wrapped Lua cause recursively, guarding against
// accidental cyclic tables and unreasonable nesting depth.
func errorFromLuaValue(value lua.LValue, seen map[*lua.LTable]bool, depth int) error {
	if value == nil || value == lua.LNil || depth > 32 {
		return nil
	}

	if table, ok := value.(*lua.LTable); ok {
		if seen[table] {
			return nil
		}

		if info, structured := errorInfoFromTable(table); structured {
			seen[table] = true
			base := info.GoError()

			if cause := errorTableCause(table); cause != nil {
				if causeErr := errorFromLuaValue(cause, seen, depth+1); causeErr != nil {
					base = base.Wrap(causeErr)
				}
			}

			delete(seen, table)

			return base
		}
	}

	return ErrorFromLua(value)
}

// TracebackOf returns the local Lua traceback (or Go stack for an escaped
// panic) attached to err, or "" when none was recorded. It works through
// wrapped errors.
func TracebackOf(err error) string {
	if err == nil {
		return ""
	}

	var canonical *errors.Error
	if errors.As(err, &canonical) && canonical != nil {
		if attrs := canonical.InternalAttrs(); attrs != nil {
			if traceback, ok := attrs[AttrTraceback].(string); ok {
				return traceback
			}
		}
	}

	return ""
}

// FailureKindOf returns the local FailureKind attached to err, or "" when err
// did not originate at a classified Lua boundary.
func FailureKindOf(err error) FailureKind {
	if err == nil {
		return ""
	}

	var canonical *errors.Error
	if errors.As(err, &canonical) && canonical != nil {
		if attrs := canonical.InternalAttrs(); attrs != nil {
			if kind, ok := attrs[AttrFailureKind].(string); ok {
				return FailureKind(kind)
			}
		}
	}

	return ""
}

// LocalMessage returns the boundary-local message of err without the Lua or Go
// traceback tail. Structured Lua errors return their rendered message; raw and
// runtime errors return the Lua error object text; non-Lua errors fall back to
// err.Error().
func LocalMessage(err error) string {
	if err == nil {
		return ""
	}

	var canonical *errors.Error
	if errors.As(err, &canonical) && canonical != nil {
		if attrs := canonical.InternalAttrs(); attrs != nil {
			if message, ok := attrs[AttrMessage].(string); ok {
				return message
			}
		}
	}

	return err.Error()
}

// Report renders err for a local failure report: the error text plus the local
// traceback when the traceback is not already part of the rendered error. It
// is intended for logs, BDD failures, and build diagnostics; public payloads
// must use errors.EnvelopeOf instead.
func Report(err error) string {
	if err == nil {
		return ""
	}

	text := err.Error()
	traceback := TracebackOf(err)
	if traceback == "" || strings.Contains(text, traceback) {
		return text
	}

	return text + "\n" + traceback
}

// SummaryError returns a local error view whose Error() omits the traceback
// tail while the canonical error (and TracebackOf) remains reachable through
// Unwrap. It is how REPL-style transcripts keep one-line errors without
// discarding the traceback needed for logs.
func SummaryError(err error) error {
	if err == nil {
		return nil
	}

	if TracebackOf(err) == "" {
		return err
	}

	return summaryError{err: err}
}

type summaryError struct {
	err error
}

func (e summaryError) Error() string { return LocalMessage(e.err) }

func (e summaryError) Unwrap() error { return e.err }

// Protect runs fn at a Lua boundary with a last-resort recover. A returned
// canonical or gopher-lua error is mapped into a canonical error; a plain error
// is normalized; an escaped panic becomes a canonical internal error carrying
// the Go stack locally. Protect never panics.
func Protect(source string, fn func() error) (err error) {
	if fn == nil {
		return errors.Internal(CodeRuntime, "lua: nil protected function").WithInternal(
			AttrSource, source,
			AttrFailureKind, string(FailureRuntime),
			AttrMessage, "lua: nil protected function",
		)
	}

	defer func() {
		if recovered := recover(); recovered != nil {
			err = RecoveredPanicError(source, recovered)
		}
	}()

	if callErr := fn(); callErr != nil {
		return normalizeBoundaryError(source, callErr)
	}

	return nil
}

// CallProtected invokes fn under gopher-lua's protected call plus a
// last-resort recover, so no Go panic or VM panic escapes the boundary. On
// success the call's return values remain on the stack (matching
// L.CallByParam with NRet); on failure the stack is restored to its height
// before the call and a canonical error is returned. source names the script
// or callback for local metadata and error context.
func CallProtected(L *lua.LState, fn *lua.LFunction, nret int, source string, args ...lua.LValue) (err error) {
	if L == nil {
		return errors.Internal(CodeRuntime, "lua: nil state").WithInternal(
			AttrSource, source,
			AttrFailureKind, string(FailureRuntime),
			AttrMessage, "lua: nil state",
		)
	}

	if fn == nil {
		return errors.Internal(CodeRuntime, "lua: nil function").WithInternal(
			AttrSource, source,
			AttrFailureKind, string(FailureRuntime),
			AttrMessage, "lua: nil function",
		)
	}

	base := safeTop(L)

	defer func() {
		if recovered := recover(); recovered != nil {
			restoreTop(L, base)
			err = RecoveredPanicError(source, recovered)
		}
	}()

	if callErr := L.CallByParam(lua.P{Fn: fn, NRet: nret, Protect: true}, args...); callErr != nil {
		restoreTop(L, base)

		return normalizeBoundaryError(source, callErr)
	}

	return nil
}

// RecoveredPanicError converts a recovered panic value into a canonical
// internal error with the Go stack stored locally. It is used by the
// last-resort recover paths at every hex Lua boundary.
func RecoveredPanicError(source string, recovered any) error {
	message := panicMessage(recovered)
	stack := string(debug.Stack())

	causeText := message
	if stack != "" {
		causeText = message + "\n" + stack
	}

	prefix := "lua: panic"
	if source != "" {
		prefix = "lua: " + source + " panic"
	}

	err := errors.Wrap(fmt.Errorf("%s", causeText), errors.Internal(CodeRecoveredPanic, ""), "%s", prefix)

	return err.WithInternal(
		AttrMessage, message,
		AttrFailureKind, string(FailureRecoveredPanic),
		AttrSource, source,
		AttrTraceback, stack,
	)
}

// panicMessage formats a recovered panic value without letting a hostile or
// buggy String/Error method panic the recover path again.
func panicMessage(recovered any) (message string) {
	defer func() {
		if nested := recover(); nested != nil {
			message = fmt.Sprintf("panic value %T could not be formatted", recovered)
		}
	}()

	return fmt.Sprint(recovered)
}

// boundaryInternalError builds a canonical internal error with its message
// preserved locally and its failure kind recorded for reporting.
func boundaryInternalError(source string, code errors.Code, failure FailureKind, message string) error {
	return errors.Internal(code, message).WithInternal(
		AttrSource, source,
		AttrFailureKind, string(failure),
		AttrMessage, message,
	)
}

// compileError builds a canonical compile/load/validation error with the
// message preserved verbatim. source is recorded as local metadata only.
func compileError(source, message string) error {
	return errors.Invalid(CodeCompile, message).WithInternal(
		AttrSource, source,
		AttrFailureKind, string(FailureCompile),
		AttrMessage, message,
	)
}

// compileCauseError builds a canonical compile/load error with prefix as the
// message root and cause attached locally, preserving the rendered text
// "<prefix>: <cause>" and the errors.Is/As cause chain. An empty prefix keeps
// the cause's own message verbatim without wrapping.
func compileCauseError(source, prefix string, cause error) error {
	if cause == nil {
		return compileError(source, prefix)
	}

	if prefix == "" {
		return compileError(source, cause.Error())
	}

	err := errors.Wrap(cause, errors.Invalid(CodeCompile, ""), "%s", prefix)

	return err.WithInternal(
		AttrSource, source,
		AttrFailureKind, string(FailureCompile),
		AttrMessage, prefix+": "+cause.Error(),
	)
}

// normalizeBoundaryError maps any error returned from a Lua boundary into a
// canonical error without parsing its text.
func normalizeBoundaryError(source string, err error) error {
	if err == nil {
		return nil
	}

	var apiErr *lua.ApiError
	if errors.As(err, &apiErr) {
		return apiErrorToCanonical(apiErr, source)
	}

	var canonical *errors.Error
	if errors.As(err, &canonical) {
		return err
	}

	normalized := errors.Normalize(err)
	if source == "" {
		return normalized
	}

	return normalized.WithInternal(AttrSource, source)
}

// apiErrorToCanonical classifies a gopher-lua protected-call error into the
// canonical error contract, distinguishing compile, raw, runtime, structured,
// and Go callback panic failures.
func apiErrorToCanonical(apiErr *lua.ApiError, source string) error {
	if apiErr == nil {
		return errors.Internal(CodeRuntime, "lua: unknown runtime error").WithInternal(
			AttrSource, source,
			AttrMessage, "lua: unknown runtime error",
		)
	}

	stack := apiErr.StackTrace

	switch apiErr.Type {
	case lua.ApiErrorSyntax, lua.ApiErrorFile:
		message := apiErr.Error()

		return compileError(source, message)

	case lua.ApiErrorPanic:
		message := luaValueText(apiErr.Object)
		causeText := message
		if stack != "" {
			causeText = message + "\n" + stack
		}

		prefix := "lua: exec"
		if source != "" {
			prefix = "lua: exec " + source
		}

		err := errors.Wrap(
			fmt.Errorf("%s", causeText),
			errors.Internal(CodeCallbackPanic, ""),
			"%s",
			prefix,
		)

		return err.WithInternal(
			AttrMessage, message,
			AttrFailureKind, string(FailureCallbackPanic),
			AttrSource, source,
			AttrTraceback, stack,
		)
	}

	if table, ok := apiErr.Object.(*lua.LTable); ok {
		if info, structured := errorInfoFromTable(table); structured {
			base := info.GoError()

			if cause := errorTableCause(table); cause != nil {
				if causeErr := errorFromLuaValue(cause, map[*lua.LTable]bool{table: true}, 1); causeErr != nil {
					base = base.Wrap(causeErr)
				}
			}

			return base.WithInternal(
				AttrTraceback, stack,
				AttrSource, source,
				AttrFailureKind, string(FailureStructured),
				AttrMessage, info.Message,
			)
		}
	}

	message := luaValueText(apiErr.Object)
	failure := classifyRawFailure(apiErr)
	code := CodeRuntime
	if failure == FailureRaw {
		code = CodeRaw
	}

	causeText := message
	if stack != "" {
		causeText = message + "\n" + stack
	}

	prefix := "lua: exec"
	if source != "" {
		prefix = "lua: exec " + source
	}

	err := errors.Wrap(
		fmt.Errorf("%s", causeText),
		errors.Internal(code, ""),
		"%s",
		prefix,
	)

	return err.WithInternal(
		AttrMessage, message,
		AttrFailureKind, string(failure),
		AttrSource, source,
		AttrTraceback, stack,
	)
}

// classifyRawFailure separates an explicit Lua error("msg")/assert failure from
// a VM runtime error. gopher-lua reports both as ApiErrorRun with a string
// object; the protected stack frame names the builtin error/assert function
// when the script raised the value explicitly.
func classifyRawFailure(apiErr *lua.ApiError) FailureKind {
	if apiErr == nil {
		return FailureRuntime
	}

	if apiErr.Type != lua.ApiErrorRun && apiErr.Type != lua.ApiErrorError {
		return FailureRuntime
	}

	stack := apiErr.StackTrace
	if strings.Contains(stack, "[G]: in function 'error'") ||
		strings.Contains(stack, "[G]: in function 'assert'") {
		return FailureRaw
	}

	return FailureRuntime
}

// luaValueText renders a Lua error object for local messages.
func luaValueText(value lua.LValue) string {
	if value == nil || value == lua.LNil {
		return "nil"
	}

	if str, ok := value.(lua.LString); ok {
		return string(str)
	}

	return value.String()
}

// errorInfoFromTable parses the structured Lua error table shape. It returns
// ok=false for ordinary Lua tables so they remain raw errors.
func errorInfoFromTable(table *lua.LTable) (ErrorInfo, bool) {
	codeVal, codeOK := table.RawGetString("code").(lua.LString)
	kindVal, kindOK := table.RawGetString("kind").(lua.LString)
	messageVal, messageOK := table.RawGetString("message").(lua.LString)

	if !codeOK || !kindOK || !messageOK || string(codeVal) == "" || string(kindVal) == "" {
		return ErrorInfo{}, false
	}

	info := ErrorInfo{
		Code:    errors.Code(codeVal),
		Kind:    errors.Kind(kindVal),
		Message: string(messageVal),
	}

	if mt, ok := table.Metatable.(*lua.LTable); ok {
		if template, ok := mt.RawGetString(metaTemplateKey).(lua.LString); ok {
			info.Template = string(template)
		}
	}

	if retryable, ok := table.RawGetString("retryable").(lua.LBool); ok {
		info.Retryable = bool(retryable)
	} else {
		info.Retryable = canonicalErrorForKind(info.Kind, info.Code, info.Message).IsRetryable()
	}

	if visibility, ok := table.RawGetString("visibility").(lua.LString); ok {
		info.Visibility = errors.Visibility(visibility)
	} else {
		info.Visibility = defaultVisibilityForKind(info.Kind)
	}

	if fieldsVal := table.RawGetString("fields"); fieldsVal != lua.LNil {
		fields, ok := fieldsFromTable(fieldsVal)
		if !ok {
			return ErrorInfo{}, false
		}

		info.Fields = fields
	}

	if attrsVal := table.RawGetString("attrs"); attrsVal != lua.LNil {
		attrs, ok := mapFromLuaValue(attrsVal)
		if !ok {
			return ErrorInfo{}, false
		}

		info.Attrs = attrs
	}

	if detailsVal := table.RawGetString("details"); detailsVal != lua.LNil {
		details, ok := mapFromLuaValue(detailsVal)
		if !ok {
			return ErrorInfo{}, false
		}

		info.Details = details
	}

	return info, true
}

// fieldsFromTable converts a Lua array of field_error tables to FieldError
// values.
func fieldsFromTable(value lua.LValue) ([]errors.FieldError, bool) {
	table, ok := value.(*lua.LTable)
	if !ok {
		return nil, false
	}

	fields := make([]errors.FieldError, 0, table.Len())

	for i := 1; i <= table.Len(); i++ {
		item, ok := table.RawGetInt(i).(*lua.LTable)
		if !ok {
			return nil, false
		}

		field, ok := fieldFromTable(item)
		if !ok {
			return nil, false
		}

		fields = append(fields, field)
	}

	return fields, true
}

// fieldFromTable converts one Lua field_error table, rejecting wrong types.
func fieldFromTable(item *lua.LTable) (errors.FieldError, bool) {
	var field errors.FieldError

	var ok bool
	if field.Field, ok = optionalLuaString(item, "field"); !ok {
		return errors.FieldError{}, false
	}

	if field.Code, ok = optionalLuaString(item, "code"); !ok {
		return errors.FieldError{}, false
	}

	if field.Message, ok = optionalLuaString(item, "message"); !ok {
		return errors.FieldError{}, false
	}

	pathVal := item.RawGetString("path")
	if pathVal != lua.LNil {
		path, ok := stringPathFromValue(pathVal)
		if !ok {
			return errors.FieldError{}, false
		}

		field.Path = path
	}

	return field, true
}

// optionalLuaString reads an optional string field from a Lua table.
func optionalLuaString(table *lua.LTable, key string) (string, bool) {
	value := table.RawGetString(key)
	if value == lua.LNil {
		return "", true
	}

	str, ok := value.(lua.LString)
	if !ok {
		return "", false
	}

	return string(str), true
}

// stringPathFromValue converts a Lua array of strings to a Go slice.
func stringPathFromValue(value lua.LValue) ([]string, bool) {
	table, ok := value.(*lua.LTable)
	if !ok {
		return nil, false
	}

	path := make([]string, 0, table.Len())

	for i := 1; i <= table.Len(); i++ {
		segment, ok := table.RawGetInt(i).(lua.LString)
		if !ok {
			return nil, false
		}

		path = append(path, string(segment))
	}

	return path, true
}

// mapFromLuaValue converts a Lua table value to map[string]any when possible.
func mapFromLuaValue(value lua.LValue) (map[string]any, bool) {
	if value == nil || value == lua.LNil {
		return nil, true
	}

	if _, ok := value.(*lua.LTable); !ok {
		return nil, false
	}

	converted, err := conv.ToGo(value)
	if err != nil {
		return nil, false
	}

	out, ok := converted.(map[string]any)
	if !ok {
		return nil, false
	}

	return out, true
}

// isCanonicalError reports whether err is itself a canonical *errors.Error
// value rather than a plain error or a contextual wrapper type such as
// model.Error. Wrappers keep their local contextual message in the trusted Lua
// table while preserving canonical code/kind/fields from the envelope.
func isCanonicalError(err error) bool {
	if err == nil {
		return false
	}

	var canonical *errors.Error

	return errors.As(err, &canonical) && error(canonical) == err
}

// isKnownKind reports whether kind belongs to the canonical hex/errors
// taxonomy. Unknown values are treated as internal for safety.
func isKnownKind(kind errors.Kind) bool {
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

// canonicalErrorForKind builds a canonical error with the exact kind requested.
func canonicalErrorForKind(kind errors.Kind, code errors.Code, message string) *errors.Error {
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
	case errors.KindInternal:
		return errors.Internal(code, message)
	default:
		return errors.Internal(code, message)
	}
}

// defaultVisibilityForKind mirrors hex/errors' kind-default visibility and
// treats unknown kinds as internal rather than public.
func defaultVisibilityForKind(kind errors.Kind) errors.Visibility {
	switch kind {
	case errors.KindInvalidArgument,
		errors.KindUnauthorized,
		errors.KindForbidden,
		errors.KindNotFound,
		errors.KindConflict,
		errors.KindRateLimited,
		errors.KindTimeout,
		errors.KindUnavailable:
		return errors.VisibilityPublic
	default:
		return errors.VisibilityInternal
	}
}

// safeTop returns the current stack top without panicking on a closed state.
func safeTop(L *lua.LState) (top int) {
	defer func() {
		if recover() != nil {
			top = 0
		}
	}()

	return L.GetTop()
}

// restoreTop resets the Lua stack top without letting a corrupted state panic
// the boundary.
func restoreTop(L *lua.LState, top int) {
	defer func() { _ = recover() }()

	if L.GetTop() > top {
		L.SetTop(top)
	}
}

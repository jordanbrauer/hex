package lua

import (
	"encoding/json"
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
	Fields     []errors.FieldError
	Attrs      map[string]any
	Details    map[string]any
	Retryable  bool
	Visibility errors.Visibility
	Traceback  string
}

// ErrorInfoOf projects any Go error into the structured Lua conversion seam.
// Canonical and custom Coded/Kinded/Fielded errors keep their metadata through
// errors.EnvelopeOf; plain Go errors normalize to internal with the generic
// public message while their local rendering remains on the original error.
func ErrorInfoOf(err error) ErrorInfo {
	if err == nil {
		return ErrorInfo{}
	}

	envelope := errors.EnvelopeOf(err)

	return ErrorInfo{
		Code:       envelope.Code,
		Kind:       envelope.Kind,
		Message:    envelope.Message,
		Fields:     envelope.Fields,
		Attrs:      envelope.Attrs,
		Details:    envelope.Details,
		Retryable:  envelope.Retryable,
		Visibility: errors.VisibilityOf(err),
		Traceback:  TracebackOf(err),
	}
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

	message := info.Message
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
// an immutable __tostring metatable returning the rendered message. Traceback
// and local-only metadata are never encoded.
func ErrorInfoToLua(L *lua.LState, info ErrorInfo) *lua.LTable {
	if L == nil {
		return nil
	}

	table := L.NewTable()

	table.RawSetString("code", lua.LString(string(info.Code)))
	table.RawSetString("kind", lua.LString(string(info.Kind)))
	table.RawSetString("message", lua.LString(info.Message))
	table.RawSetString("retryable", lua.LBool(info.Retryable))

	visibility := info.Visibility
	if visibility == "" {
		visibility = defaultVisibilityForKind(info.Kind)
	}

	table.RawSetString("visibility", lua.LString(string(visibility)))

	if len(info.Fields) > 0 {
		fields := L.NewTable()

		for _, field := range info.Fields {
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

			fields.Append(item)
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

	mt := L.NewTable()
	mt.RawSetString("__tostring", L.NewFunction(func(L *lua.LState) int {
		L.Push(table.RawGetString("message"))

		return 1
	}))
	L.SetMetatable(table, mt)

	return table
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
			return info.GoError()
		}
	}

	message := luaValueText(value)

	return errors.Internal(CodeRaw, message).WithInternal(
		AttrMessage, message,
		AttrFailureKind, string(FailureRaw),
	)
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

// legacyModuleError renders a module handler error for the current pre-1.0
// string (value, err) ABI. Plain errors keep their exact rendering; canonical
// and custom Coded/Kinded/Fielded errors route through the structured seam,
// keep only the local message (never a Go stack/traceback), and serialize their
// canonical metadata in a deterministic suffix until TASK-220 switches module
// bindings to structured error tables.
func legacyModuleError(err error) string {
	if err == nil {
		return ""
	}

	text := LocalMessage(err)
	if !hasCanonicalMetadata(err) {
		return text
	}

	info := ErrorInfoOf(err)

	var b strings.Builder

	fmt.Fprintf(&b, "%s [code=%s kind=%s visibility=%s retryable=%t",
		text, info.Code, info.Kind, info.Visibility, info.Retryable)

	appendLegacyJSON(&b, "fields", info.Fields)
	appendLegacyJSON(&b, "attrs", info.Attrs)
	appendLegacyJSON(&b, "details", info.Details)

	b.WriteString("]")

	return b.String()
}

// appendLegacyJSON appends one deterministic JSON metadata field to the legacy
// module error rendering. Empty values are omitted.
func appendLegacyJSON(b *strings.Builder, key string, value any) {
	if isEmptyMetadata(value) {
		return
	}

	data, err := json.Marshal(value)
	if err != nil {
		return
	}

	b.WriteString(" ")
	b.WriteString(key)
	b.WriteString("=")
	b.Write(data)
}

// isEmptyMetadata reports whether a legacy metadata value has no content.
func isEmptyMetadata(value any) bool {
	switch v := value.(type) {
	case nil:
		return true
	case []errors.FieldError:
		return len(v) == 0
	case map[string]any:
		return len(v) == 0
	default:
		return false
	}
}

// hasCanonicalMetadata reports whether err participates in the canonical error
// contract (a *errors.Error or a custom Coded/Kinded/Fielded error).
func hasCanonicalMetadata(err error) bool {
	if err == nil {
		return false
	}

	var canonical *errors.Error
	if errors.As(err, &canonical) {
		return true
	}

	var coded errors.Coded
	if errors.As(err, &coded) {
		return true
	}

	var kinded errors.Kinded
	if errors.As(err, &kinded) {
		return true
	}

	var fielded errors.Fielded

	return errors.As(err, &fielded)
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

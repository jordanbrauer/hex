package lua_test

import (
	"fmt"
	"strings"
	"testing"

	gopherlua "github.com/yuin/gopher-lua"

	"github.com/jordanbrauer/hex/errors"
	errorslua "github.com/jordanbrauer/hex/errors/lua"
	hexlua "github.com/jordanbrauer/hex/lua"
)

func newErrorsEnv(t *testing.T) *hexlua.Environment {
	t.Helper()

	env := hexlua.New()
	t.Cleanup(func() { _ = env.Close() })

	if err := errorslua.New(errorslua.Bindings{}).Install(env); err != nil {
		t.Fatalf("Install: %v", err)
	}

	return env
}

func TestNew_descriptorExposesStaticErrorsSurface(t *testing.T) {
	module := errorslua.New(errorslua.Bindings{})

	if module.Name != "errors" {
		t.Fatalf("Name = %q, want errors", module.Name)
	}

	if module.Short == "" || module.Long == "" || module.StubDoc == "" || module.Stub == "" {
		t.Errorf("module docs/stub metadata not populated: %+v", module)
	}

	if module.Stub != errorslua.TypeStub {
		t.Error("Stub does not match TypeStub")
	}

	if err := module.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}

	wantFuncs := []string{
		"invalid", "unauthorized", "forbidden", "not_found", "conflict",
		"rate_limited", "timeout", "unavailable", "internal", "new", "is", "raise",
	}

	funcs := module.Functions()
	if len(funcs) != len(wantFuncs) {
		t.Fatalf("got %d functions, want %d", len(funcs), len(wantFuncs))
	}

	for i, fn := range funcs {
		if fn.Name != wantFuncs[i] {
			t.Errorf("function %d = %q, want %q", i, fn.Name, wantFuncs[i])
		}

		if fn.Doc == "" {
			t.Errorf("%s has no doc", fn.Name)
		}
	}

	raise := funcs[len(funcs)-1]
	if !raise.IsRaw() {
		t.Error("errors.raise should be a raw handler so it raises the table itself")
	}

	if len(raise.Params) == 0 {
		t.Error("errors.raise has no params metadata")
	}

	wantRecords := []string{"error", "field_error", "options"}
	records := module.Records()
	if len(records) != len(wantRecords) {
		t.Fatalf("got %d records, want %d", len(records), len(wantRecords))
	}

	for i, rec := range records {
		if rec.Name != wantRecords[i] {
			t.Errorf("record %d = %q, want %q", i, rec.Name, wantRecords[i])
		}

		if rec.Doc == "" {
			t.Errorf("record %s has no doc", rec.Name)
		}
	}

	if got := len(records[0].Fields); got != 10 {
		t.Errorf("error record has %d fields, want 10", got)
	}
}

func TestKindHelpers_constructStructuredErrors(t *testing.T) {
	env := newErrorsEnv(t)

	err := env.ExecString(`
		local errors = require("errors")

		local function check(def, err, code, kind, message, retryable, visibility)
			assert(err == nil, "unexpected err: " .. tostring(err))
			assert(type(def) == "table", "def is not a table")
			assert(type(def) == "table" and def.with ~= nil and def.wrap ~= nil)
			assert(def.code == code, "code=" .. tostring(def.code))
			assert(def.kind == kind, "kind=" .. tostring(def.kind))
			assert(def.message == message, "message=" .. tostring(def.message))
			assert(tostring(def) == message, "tostring=" .. tostring(def))
			assert(def.retryable == retryable, "retryable=" .. tostring(def.retryable))
			assert(def.visibility == visibility, "visibility=" .. tostring(def.visibility))
			assert(def.attrs == nil and def.fields == nil and def.details == nil)
			assert(def.traceback == nil and def.cause == nil)
		end

		local d, err
		d, err = errors.invalid("app.invalid", "app.invalid failed")
		check(d, err, "app.invalid", "invalid_argument", "app.invalid failed", false, "public")

		d, err = errors.unauthorized("app.unauthorized", "app.unauthorized failed")
		check(d, err, "app.unauthorized", "unauthorized", "app.unauthorized failed", false, "public")

		d, err = errors.forbidden("app.forbidden", "app.forbidden failed")
		check(d, err, "app.forbidden", "forbidden", "app.forbidden failed", false, "public")

		d, err = errors.not_found("app.not_found", "app.not_found failed")
		check(d, err, "app.not_found", "not_found", "app.not_found failed", false, "public")

		d, err = errors.conflict("app.conflict", "app.conflict failed")
		check(d, err, "app.conflict", "conflict", "app.conflict failed", false, "public")

		d, err = errors.rate_limited("app.rate_limited", "app.rate_limited failed")
		check(d, err, "app.rate_limited", "rate_limited", "app.rate_limited failed", true, "public")

		d, err = errors.timeout("app.timeout", "app.timeout failed")
		check(d, err, "app.timeout", "timeout", "app.timeout failed", true, "public")

		d, err = errors.unavailable("app.unavailable", "app.unavailable failed")
		check(d, err, "app.unavailable", "unavailable", "app.unavailable failed", true, "public")

		d, err = errors.internal("app.internal", "secret detail")
		check(d, err, "app.internal", "internal", "internal error", false, "internal")

		d, err = errors.new("conflict", "new conflict failed")
		check(d, err, "conflict", "conflict", "new conflict failed", false, "public")

		d, err = errors.new("app.custom", "custom failed")
		check(d, err, "app.custom", "internal", "internal error", false, "internal")

		d, err = errors.new("app.custom", "custom failed", { visibility = "public" })
		check(d, err, "app.custom", "internal", "custom failed", false, "public")
	`, "errors_kinds.lua")
	if err != nil {
		t.Fatalf("Exec: %v", err)
	}
}

func TestConstructors_optionsTemplatesAndValidation(t *testing.T) {
	env := newErrorsEnv(t)

	err := env.ExecString(`
		local errors = require("errors")

		local def, err = errors.conflict(
			"widget.out_of_stock",
			"insufficient stock for {sku}",
			{
				fields = {
					{ field = "sku", path = { "items", "sku" }, code = "min", message = "must order at least one" },
				},
				attrs = { sku = "A-1", requested = 3 },
				details = { hint = "retry later" },
				retryable = false,
				visibility = "public",
			}
		)
		assert(err == nil)
		assert(def.message == "insufficient stock for A-1", "message=" .. tostring(def.message))
		assert(def.fields[1].field == "sku" and def.fields[1].path[2] == "sku")
		assert(def.fields[1].code == "min" and def.fields[1].message == "must order at least one")
		assert(def.attrs.sku == "A-1" and def.attrs.requested == 3)
		assert(def.details.hint == "retry later")
		assert(def.retryable == false)
		assert(def.visibility == "public")

		local limited, lerr = errors.rate_limited("app.throttled", "slow down", { retryable = false })
		assert(lerr == nil and limited.retryable == false)

		local timeout, terr = errors.timeout("app.timeout", "slow", { attrs = { seconds = 5 } })
		assert(terr == nil and timeout.retryable == true and timeout.attrs.seconds == 5)

		local internal, ierr = errors.internal("app.internal", "secret {token}", {
			attrs = { token = "hunter2" },
			details = { hint = "hidden" },
		})
		assert(ierr == nil)
		assert(internal.visibility == "internal")
		assert(internal.message == "internal error")
		assert(internal.attrs == nil and internal.details == nil)

		local chosen, cerr = errors.new("app.custom", "custom {id}", {
			kind = "not_found",
			attrs = { id = "w1" },
		})
		assert(cerr == nil)
		assert(chosen.kind == "not_found" and chosen.message == "custom w1")

		local badKind, bkErr = errors.conflict("app.code", "message", { kind = "not_found" })
		assert(badKind == nil and bkErr ~= nil)
		assert(bkErr.code == "errors.options" and bkErr.kind == "invalid_argument")
		assert(string.find(tostring(bkErr), "cannot override", 1, true))

		local badNewKind, bnkErr = errors.new("app.code", "message", { kind = "bogus" })
		assert(badNewKind == nil and bnkErr ~= nil and bnkErr.code == "errors.options")
		assert(string.find(tostring(bnkErr), "unknown error kind", 1, true))

		local badVisibility, bvErr = errors.new("app.code", "message", { visibility = "secret" })
		assert(badVisibility == nil and bvErr ~= nil and bvErr.code == "errors.options")
		assert(string.find(tostring(bvErr), "unknown error visibility", 1, true))

		local badOptions, bfErr = errors.conflict("app.code", "message", { surprise = 1 })
		assert(badOptions == nil and bfErr ~= nil)
		assert(string.find(tostring(bfErr), "unknown field", 1, true))

		local badPath, bpErr = errors.conflict("app.code", "message", {
			fields = { { field = "x", path = "not-a-list" } },
		})
		assert(badPath == nil and bpErr ~= nil)
		assert(string.find(tostring(bpErr), "path", 1, true))

		local empty, emptyErr = errors.conflict("   ", "message")
		assert(empty == nil and emptyErr ~= nil and emptyErr.code == "errors.code")
	`, "errors_options.lua")
	if err != nil {
		t.Fatalf("Exec: %v", err)
	}
}

func TestWithAndWrap_areImmutable(t *testing.T) {
	env := newErrorsEnv(t)

	err := env.ExecString(`
		local errors = require("errors")

		local def = errors.conflict("widget.out_of_stock", "insufficient stock for {sku}")
		assert(def.message == "insufficient stock for {sku}")
		assert(def.attrs == nil)

		local attrs = { sku = "A-1" }
		local a = def:with(attrs)
		assert(a ~= def, "with returned the same table")
		assert(a.message == "insufficient stock for A-1", "message=" .. tostring(a.message))
		assert(a.code == def.code and a.kind == def.kind and a.visibility == def.visibility)
		assert(def.message == "insufficient stock for {sku}", "with mutated the definition")
		assert(def.attrs == nil, "with mutated definition attrs")

		attrs.sku = "MUTATED"
		assert(a.attrs.sku == "A-1", "with kept a mutable attrs reference")

		local b = a:with{ requested = 3 }
		assert(b ~= a)
		assert(b.message == "insufficient stock for A-1")
		assert(b.attrs.sku == "A-1" and b.attrs.requested == 3, "with did not merge attrs")
		assert(a.attrs.requested == nil, "second with mutated the first copy")

		local rich = errors.conflict(
			"widget.out_of_stock",
			"insufficient stock for {sku}",
			{
				fields = { { field = "sku", path = { "items", "sku" }, code = "min", message = "too few" } },
				attrs = { sku = "A-1" },
				details = { hint = "retry" },
				retryable = false,
			}
		)
		local richNext = rich:with{ requested = 3 }
		assert(richNext.fields[1].field == "sku" and richNext.fields[1].path[2] == "sku")
		assert(richNext.details.hint == "retry" and richNext.retryable == false and richNext.visibility == "public")
		assert(richNext.attrs.requested == 3)

		local wrapped = b:wrap("disk failure")
		assert(wrapped ~= b, "wrap returned the same table")
		assert(wrapped.message == b.message, "wrap changed the rendered message")
		assert(wrapped.code == b.code and wrapped.kind == b.kind)
		assert(wrapped.attrs.sku == "A-1" and wrapped.attrs.requested == 3)
		assert(wrapped.cause == nil, "wrap leaked cause as a public field")
		assert(wrapped.traceback == nil)
		assert(b.cause == nil)

		local unwrapped = wrapped:wrap(nil)
		assert(unwrapped ~= wrapped and unwrapped.message == wrapped.message)
	`, "errors_immutable.lua")
	if err != nil {
		t.Fatalf("Exec: %v", err)
	}
}

func TestWith_rejectsNonTableAttrs(t *testing.T) {
	env := newErrorsEnv(t)

	err := env.ExecString(`
		local errors = require("errors")
		local def = errors.conflict("app.conflict", "failed")
		local ok, raised = pcall(function()
			return def:with("not-a-table")
		end)
		assert(not ok, "with accepted a non-table")
		assert(type(raised) == "table")
		assert(raised.code == "errors.with" and raised.kind == "invalid_argument")
		assert(string.find(tostring(raised), "want table", 1, true), tostring(raised))
	`, "errors_with_bad_attrs.lua")
	if err != nil {
		t.Fatalf("Exec: %v", err)
	}
}

func TestErrorsIs_matchesDefinitionsAndCodes(t *testing.T) {
	env := newErrorsEnv(t)

	err := env.ExecString(`
		local errors = require("errors")

		local def = errors.conflict("widget.out_of_stock", "insufficient stock for {sku}")
		local sameCode = errors.conflict("widget.out_of_stock", "different message")
		local other = errors.not_found("widget.missing", "missing")
		local updated = def:with{ sku = "A-1" }

		local ok, err = errors.is(updated, def)
		assert(ok == true and err == nil, "definition match failed")

		ok, err = errors.is(updated, sameCode)
		assert(ok == true and err == nil, "same-code match failed")

		ok, err = errors.is(updated, "widget.out_of_stock")
		assert(ok == true and err == nil, "code match failed")

		ok, err = errors.is(updated, other)
		assert(ok == false and err == nil, "unrelated definition matched")

		ok, err = errors.is(updated, "widget.missing")
		assert(ok == false and err == nil)

		ok, err = errors.is(nil, def)
		assert(ok == false and err == nil)

		ok, err = errors.is(updated, nil)
		assert(ok == false and err == nil)

		local value, badErr = errors.is(updated, 42)
		assert(value == nil and badErr ~= nil)
		assert(badErr.code == "internal" and badErr.kind == "internal")
		assert(string.find(tostring(badErr), "argument #2", 1, true), tostring(badErr))

		value, badErr = errors.is(42, def)
		assert(value == nil and badErr ~= nil)
		assert(string.find(tostring(badErr), "argument #1", 1, true), tostring(badErr))
	`, "errors_is.lua")
	if err != nil {
		t.Fatalf("Exec: %v", err)
	}
}

func TestErrorsRaise_raisesTable(t *testing.T) {
	env := newErrorsEnv(t)

	err := env.ExecString(`
		local errors = require("errors")

		local def = errors.conflict(
			"widget.out_of_stock",
			"insufficient stock for {sku}",
			{
				fields = {
					{ field = "sku", path = { "items", "sku" }, code = "min", message = "too few" },
				},
				attrs = { sku = "A-1", requested = 3 },
				details = { hint = "retry later" },
				retryable = false,
			}
		)

		local ok, raised = pcall(function()
			errors.raise(def)
		end)
		assert(not ok, "errors.raise did not raise")
		assert(type(raised) == "table")
		assert(raised.code == "widget.out_of_stock")
		assert(raised.kind == "conflict")
		assert(raised.message == "insufficient stock for A-1")
		assert(raised.attrs.sku == "A-1" and raised.details.hint == "retry later")
		assert(raised.fields[1].field == "sku" and raised.fields[1].path[2] == "sku")
		assert(raised.retryable == false and raised.visibility == "public")
		assert(raised.traceback == nil and raised.cause == nil)

		local badOK, badRaised = pcall(function()
			errors.raise("not-an-error-table")
		end)
		assert(not badOK and type(badRaised) == "table")
		assert(badRaised.code == "errors.raise" and badRaised.kind == "invalid_argument")
		assert(string.find(tostring(badRaised), "expects a structured error table", 1, true))
	`, "errors_raise_pcall.lua")
	if err != nil {
		t.Fatalf("Exec pcall: %v", err)
	}
}

func TestErrorsRaise_boundaryPreservesMetadataAndCause(t *testing.T) {
	env := newErrorsEnv(t)

	err := env.ExecString(`
		local errors = require("errors")
		local def = errors.conflict(
			"widget.out_of_stock",
			"insufficient stock for {sku}",
			{
				fields = { { field = "sku", code = "min", message = "too few" } },
				attrs = { sku = "A-1" },
				details = { hint = "retry later" },
				retryable = false,
			}
		):with{ requested = 3 }
		local wrapped = def:wrap("root cause")
		return errors.raise(wrapped)
	`, "errors_raise_boundary.lua")
	if err == nil {
		t.Fatal("uncaught errors.raise returned nil")
	}

	if got := errors.CodeOf(err); got != "widget.out_of_stock" {
		t.Errorf("CodeOf = %q", got)
	}

	if got := errors.KindOf(err); got != errors.KindConflict {
		t.Errorf("KindOf = %q", got)
	}

	if got := errors.EnvelopeOf(err).Message; got != "insufficient stock for A-1" {
		t.Errorf("envelope message = %q", got)
	}

	if got := errors.FieldsOf(err); len(got) != 1 || got[0].Field != "sku" {
		t.Errorf("fields = %+v", got)
	}

	if got := errors.AttrsOf(err); got["sku"] != "A-1" || got["requested"] != int64(3) {
		t.Errorf("attrs = %+v", got)
	}

	if got := errors.DetailsOf(err); got["hint"] != "retry later" {
		t.Errorf("details = %+v", got)
	}

	if errors.RetryableOf(err) {
		t.Error("retryable = true, want false")
	}

	if !strings.Contains(hexlua.TracebackOf(err), "stack traceback") {
		t.Errorf("TracebackOf missing local Lua traceback: %q", hexlua.TracebackOf(err))
	}

	if got := hexlua.FailureKindOf(err); got != hexlua.FailureStructured {
		t.Errorf("FailureKindOf = %q, want structured", got)
	}

	cause := errors.Unwrap(err)
	if cause == nil || !strings.Contains(cause.Error(), "root cause") {
		t.Errorf("wrapped Lua cause = %v, want root cause", cause)
	}
}

func TestErrorsRaise_reemittedTableKeepsTemplateForWith(t *testing.T) {
	env := newErrorsEnv(t)

	err := env.ExecString(`
		local errors = require("errors")
		local def = errors.conflict("widget.out_of_stock", "stock {sku}"):with{ sku = "A-1" }
		return errors.raise(def)
	`, "errors_raise_reemit.lua")
	if err == nil {
		t.Fatal("expected raised structured error")
	}

	value := hexlua.ErrorToLua(env.L, err)
	table, ok := value.(*gopherlua.LTable)
	if !ok {
		t.Fatalf("ErrorToLua = %T, want table", value)
	}

	if got := table.RawGetString("message").String(); got != "stock A-1" {
		t.Errorf("re-emitted message = %q, want stock A-1", got)
	}

	if err := env.SetGlobal("reemitted", value); err != nil {
		t.Fatalf("SetGlobal: %v", err)
	}

	if err := env.ExecString(`
		assert(reemitted.message == "stock A-1")
		local updated = reemitted:with{ sku = "B-2" }
		assert(updated.message == "stock B-2", "updated message=" .. tostring(updated.message))
		assert(updated.attrs.sku == "B-2")
	`, "errors_raise_reemit_with.lua"); err != nil {
		t.Fatalf("Exec: %v", err)
	}
}

func newConversionEnv(t *testing.T) (*hexlua.Environment, *error) {
	t.Helper()

	env := hexlua.New()
	t.Cleanup(func() { _ = env.Close() })

	if err := errorslua.New(errorslua.Bindings{}).Install(env); err != nil {
		t.Fatalf("Install errors: %v", err)
	}

	var captured error

	probe := hexlua.NewModule("probe").
		Func("conflict_from_go", func(*hexlua.Call) (hexlua.Value, error) {
			return nil, errors.Conflict("widget.out_of_stock", "insufficient stock for {sku}").
				With("sku", "A-1", "requested", int64(3)).
				WithFields(errors.FieldError{
					Field:   "sku",
					Path:    []string{"items", "sku"},
					Code:    "min",
					Message: "must order at least one",
				}).
				WithDetail("hint", "retry later").
				Retryable(false)
		}).
		Func("wrapped_from_go", func(*hexlua.Call) (hexlua.Value, error) {
			return nil, fmt.Errorf("ctx: %w", errors.Conflict("widget.out_of_stock", "stock {sku}").
				With("sku", "A-1"))
		}).
		Func("capture", func(c *hexlua.Call) (hexlua.Value, error) {
			captured = hexlua.ErrorFromLua(c.Arg(1))

			return true, nil
		})

	if err := probe.Install(env); err != nil {
		t.Fatalf("Install probe: %v", err)
	}

	return env, &captured
}

func TestConversion_goErrorsBecomeStructuredLuaTables(t *testing.T) {
	env, _ := newConversionEnv(t)

	err := env.ExecString(`
		local errors = require("errors")
		local probe = require("probe")

		local value, err = probe.conflict_from_go()
		assert(value == nil and type(err) == "table")
		assert(err.code == "widget.out_of_stock", "code=" .. tostring(err.code))
		assert(err.kind == "conflict")
		assert(err.message == "insufficient stock for A-1")
		assert(tostring(err) == "insufficient stock for A-1")
		assert(err.visibility == "public")
		assert(err.retryable == false)
		assert(err.attrs.sku == "A-1" and err.attrs.requested == 3)
		assert(err.fields[1].field == "sku" and err.fields[1].path[2] == "sku")
		assert(err.fields[1].code == "min" and err.fields[1].message == "must order at least one")
		assert(err.details.hint == "retry later")
		assert(err.traceback == nil and err.cause == nil)

		local updated = err:with{ sku = "B-2" }
		assert(updated.message == "insufficient stock for B-2", "message=" .. tostring(updated.message))
		assert(updated.attrs.sku == "B-2" and updated.attrs.requested == 3)
		assert(err.message == "insufficient stock for A-1", "with mutated Go error table")

		local wv, werr = probe.wrapped_from_go()
		assert(wv == nil and type(werr) == "table")
		assert(werr.message == "ctx: stock A-1", "wrapped message=" .. tostring(werr.message))
		local wupdated = werr:with{ sku = "B-2" }
		assert(wupdated.message == "ctx: stock A-1", "with lost wrapper context: " .. tostring(wupdated.message))
		assert(wupdated.attrs.sku == "B-2")
	`, "errors_conversion_go_to_lua.lua")
	if err != nil {
		t.Fatalf("Exec: %v", err)
	}
}

func TestConversion_luaErrorTablesBecomeCanonicalGoErrors(t *testing.T) {
	env, capturedPtr := newConversionEnv(t)

	err := env.ExecString(`
		local errors = require("errors")
		local probe = require("probe")

		local def = errors.conflict(
			"widget.out_of_stock",
			"insufficient stock for {sku}",
			{
				fields = { { field = "sku", code = "min", message = "too few" } },
				attrs = { sku = "C-3" },
				details = { hint = "retry" },
				retryable = false,
			}
		)
		local wrapped = def:wrap("disk failure")
		local ok, capErr = probe.capture(wrapped)
		assert(ok == true and capErr == nil, "capture failed: " .. tostring(capErr))
	`, "errors_conversion_lua_to_go.lua")
	if err != nil {
		t.Fatalf("Exec: %v", err)
	}

	captured := *capturedPtr
	if captured == nil {
		t.Fatal("captured error is nil")
	}

	if got := errors.CodeOf(captured); got != "widget.out_of_stock" {
		t.Errorf("captured code = %q", got)
	}

	if got := errors.KindOf(captured); got != errors.KindConflict {
		t.Errorf("captured kind = %q", got)
	}

	if got := errors.EnvelopeOf(captured).Message; got != "insufficient stock for C-3" {
		t.Errorf("captured message = %q", got)
	}

	if got := errors.AttrsOf(captured); got["sku"] != "C-3" {
		t.Errorf("captured attrs = %+v", got)
	}

	if got := errors.FieldsOf(captured); len(got) != 1 || got[0].Field != "sku" {
		t.Errorf("captured fields = %+v", got)
	}

	if got := errors.DetailsOf(captured); got["hint"] != "retry" {
		t.Errorf("captured details = %+v", got)
	}

	if errors.RetryableOf(captured) {
		t.Error("captured retryable = true, want false")
	}

	if got := errors.VisibilityOf(captured); got != errors.VisibilityPublic {
		t.Errorf("captured visibility = %q", got)
	}

	cause := errors.Unwrap(captured)
	if cause == nil {
		t.Fatal("captured error lost its wrapped Lua cause")
	}

	if !strings.Contains(cause.Error(), "disk failure") {
		t.Errorf("captured cause = %q, want disk failure", cause.Error())
	}

	if !strings.Contains(captured.Error(), "disk failure") {
		t.Errorf("captured Error() = %q, want wrapped cause", captured.Error())
	}
}

func TestRawLuaErrors_mapCanonicalWithLocalTraceback(t *testing.T) {
	env := newErrorsEnv(t)

	err := env.ExecString(`error("boom")`, "raw.lua")
	if err == nil {
		t.Fatal("expected raw Lua error")
	}

	if got := errors.CodeOf(err); got != hexlua.CodeRaw {
		t.Errorf("CodeOf = %q, want %q", got, hexlua.CodeRaw)
	}

	if got := errors.KindOf(err); got != errors.KindInternal {
		t.Errorf("KindOf = %q, want internal", got)
	}

	if got := errors.EnvelopeOf(err).Message; got != errors.DefaultInternalMessage {
		t.Errorf("envelope message = %q, want generic internal", got)
	}

	if !strings.Contains(hexlua.TracebackOf(err), "stack traceback") {
		t.Errorf("TracebackOf missing local traceback: %q", hexlua.TracebackOf(err))
	}

	value := hexlua.ErrorToLua(env.L, err)
	table, ok := value.(*gopherlua.LTable)
	if !ok {
		t.Fatalf("ErrorToLua(raw error) = %T, want structured table", value)
	}

	if table.RawGetString("traceback") != gopherlua.LNil {
		t.Errorf("raw error table leaked traceback: %v", table.RawGetString("traceback"))
	}

	if table.RawGetString("cause") != gopherlua.LNil {
		t.Errorf("raw error table leaked cause: %v", table.RawGetString("cause"))
	}

	if back := hexlua.ErrorFromLua(table); errors.CodeOf(back) != hexlua.CodeRaw {
		t.Errorf("ErrorFromLua(raw table) code = %q, want %q", errors.CodeOf(back), hexlua.CodeRaw)
	}
}

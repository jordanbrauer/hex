package lua_test

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	gopherlua "github.com/yuin/gopher-lua"

	"github.com/jordanbrauer/hex/errors"
	"github.com/jordanbrauer/hex/lua"
)

type explodingPanic struct{}

func (explodingPanic) String() string { panic(explodingPanic{}) }

func TestCompileAndCheck_errorsAreCanonical(t *testing.T) {
	env := lua.New()
	t.Cleanup(func() { _ = env.Close() })

	cases := []struct {
		name string
		run  func() error
	}{
		{"compile syntax", func() error {
			_, err := lua.Compile("if end", "bad.lua")

			return err
		}},
		{"teal compile", func() error {
			_, err := env.LoadString(`local x: number = "no"`, "bad.tl", lua.Teal)

			return err
		}},
		{"teal check", func() error {
			return env.CheckString(`local x: number = "no"`, "check.tl", lua.Teal)
		}},
		{"fennel compile", func() error {
			_, err := env.LoadString(`(`, "bad.fnl", lua.Fennel)

			return err
		}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.run()
			if err == nil {
				t.Fatal("expected compile error, got nil")
			}

			if got := errors.CodeOf(err); got != lua.CodeCompile {
				t.Errorf("CodeOf = %q, want %q", got, lua.CodeCompile)
			}

			if got := errors.KindOf(err); got != errors.KindInvalidArgument {
				t.Errorf("KindOf = %q, want invalid_argument", got)
			}

			if got := lua.FailureKindOf(err); got != lua.FailureCompile {
				t.Errorf("FailureKindOf = %q, want compile", got)
			}

			if got := lua.TracebackOf(err); got != "" {
				t.Errorf("compile error carried traceback %q", got)
			}

			if message := errors.EnvelopeOf(err).Message; message == "" {
				t.Error("compile error envelope message is empty")
			}
		})
	}
}

func TestCompileLoadCheck_filesPreserveCauseAndCanonicalCode(t *testing.T) {
	env := lua.New()
	t.Cleanup(func() { _ = env.Close() })

	missing := filepath.Join(t.TempDir(), "missing.lua")

	cases := []struct {
		name string
		run  func() error
	}{
		{"CompileFile missing", func() error {
			_, err := lua.CompileFile(missing)

			return err
		}},
		{"LoadFile missing", func() error {
			_, err := env.LoadFile(missing)

			return err
		}},
		{"CheckFile missing", func() error {
			return env.CheckFile(missing)
		}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.run()
			if err == nil {
				t.Fatal("expected error")
			}

			if !errors.Is(err, fs.ErrNotExist) {
				t.Errorf("errors.Is(err, fs.ErrNotExist) = false: %v", err)
			}

			if got := errors.CodeOf(err); got != lua.CodeCompile {
				t.Errorf("CodeOf = %q, want %q", got, lua.CodeCompile)
			}

			if got := lua.FailureKindOf(err); got != lua.FailureCompile {
				t.Errorf("FailureKindOf = %q, want compile", got)
			}
		})
	}

	bad := filepath.Join(t.TempDir(), "bad.lua")
	if err := os.WriteFile(bad, []byte("if end"), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := env.CheckFile(bad); err == nil || errors.CodeOf(err) != lua.CodeCompile {
		t.Errorf("CheckFile bad = %v, want canonical compile error", err)
	}

	script, err := env.LoadFile(bad)
	if err == nil || script != nil || errors.CodeOf(err) != lua.CodeCompile {
		t.Errorf("LoadFile bad = (%v, %v), want canonical compile error", script, err)
	}
}

func TestReportAndSummaryError_splitTracebackFromMessage(t *testing.T) {
	env := lua.New()
	t.Cleanup(func() { _ = env.Close() })

	err := env.ExecString(`error("boom")`, "summary.lua")
	if err == nil {
		t.Fatal("expected error")
	}

	if report := lua.Report(err); !strings.Contains(report, "boom") || !strings.Contains(report, "stack traceback") {
		t.Errorf("Report = %q, want message and traceback", report)
	}

	summary := lua.SummaryError(err)
	if summary == nil {
		t.Fatal("SummaryError returned nil")
	}

	if strings.Contains(summary.Error(), "stack traceback") || !strings.Contains(summary.Error(), "boom") {
		t.Errorf("SummaryError = %q, want compact message only", summary.Error())
	}

	if got := errors.CodeOf(summary); got != lua.CodeRaw {
		t.Errorf("CodeOf(SummaryError) = %q, want %q", got, lua.CodeRaw)
	}

	if lua.TracebackOf(summary) == "" {
		t.Error("TracebackOf(SummaryError) lost the traceback")
	}

	emptyErr := env.ExecString(`error("", 0)`, "summary-empty.lua")
	if emptyErr == nil {
		t.Fatal("expected empty-message error")
	}

	if summary := lua.SummaryError(emptyErr); strings.Contains(summary.Error(), "stack traceback") {
		t.Errorf("SummaryError leaked traceback for empty message: %q", summary.Error())
	}

	if lua.TracebackOf(emptyErr) == "" {
		t.Error("empty-message error lost its local traceback")
	}
}

//nolint:gocognit,funlen // subtests share one fixture pattern while asserting distinct failure classes.
func TestExecString_classifiesRawRuntimeCallbackAndEscapedFailures(t *testing.T) {
	t.Run("raw error", func(t *testing.T) {
		env := lua.New()
		t.Cleanup(func() { _ = env.Close() })

		err := env.ExecString(`error("boom")`, "raw.lua")
		if err == nil {
			t.Fatal("expected error")
		}

		if got := errors.CodeOf(err); got != lua.CodeRaw {
			t.Errorf("CodeOf = %q, want %q", got, lua.CodeRaw)
		}

		if got := lua.FailureKindOf(err); got != lua.FailureRaw {
			t.Errorf("FailureKindOf = %q, want raw", got)
		}

		if got := errors.KindOf(err); got != errors.KindInternal {
			t.Errorf("KindOf = %q, want internal", got)
		}

		if !strings.Contains(lua.TracebackOf(err), "stack traceback") {
			t.Errorf("TracebackOf missing Lua traceback: %q", lua.TracebackOf(err))
		}

		if !strings.Contains(err.Error(), "boom") {
			t.Errorf("Error() = %q, want boom", err.Error())
		}

		if envelope := errors.EnvelopeOf(err); envelope.Message != errors.DefaultInternalMessage {
			t.Errorf("envelope message = %q, want generic internal message", envelope.Message)
		}

		if strings.Contains(errors.EnvelopeOf(err).Message, "stack traceback") {
			t.Error("traceback leaked into ErrorEnvelope")
		}
	})

	t.Run("runtime error", func(t *testing.T) {
		env := lua.New()
		t.Cleanup(func() { _ = env.Close() })

		err := env.ExecString(`local x = nil; return x + 1`, "runtime.lua")
		if err == nil {
			t.Fatal("expected error")
		}

		if got := errors.CodeOf(err); got != lua.CodeRuntime {
			t.Errorf("CodeOf = %q, want %q", got, lua.CodeRuntime)
		}

		if got := lua.FailureKindOf(err); got != lua.FailureRuntime {
			t.Errorf("FailureKindOf = %q, want runtime", got)
		}

		if !strings.Contains(lua.TracebackOf(err), "stack traceback") {
			t.Errorf("TracebackOf missing Lua traceback: %q", lua.TracebackOf(err))
		}
	})

	t.Run("go callback panic", func(t *testing.T) {
		env := lua.New()
		t.Cleanup(func() { _ = env.Close() })

		env.L.SetGlobal("explode", env.L.NewFunction(func(*gopherlua.LState) int {
			panic("go boom")
		}))

		err := env.ExecString(`explode()`, "callback.lua")
		if err == nil {
			t.Fatal("expected error")
		}

		if got := errors.CodeOf(err); got != lua.CodeCallbackPanic {
			t.Errorf("CodeOf = %q, want %q", got, lua.CodeCallbackPanic)
		}

		if got := lua.FailureKindOf(err); got != lua.FailureCallbackPanic {
			t.Errorf("FailureKindOf = %q, want callback_panic", got)
		}

		if got := errors.KindOf(err); got != errors.KindInternal {
			t.Errorf("KindOf = %q, want internal", got)
		}

		if !strings.Contains(err.Error(), "go boom") {
			t.Errorf("Error() = %q, want go boom", err.Error())
		}

		if !strings.Contains(lua.TracebackOf(err), "stack traceback") {
			t.Errorf("TracebackOf missing Lua traceback: %q", lua.TracebackOf(err))
		}
	})

	t.Run("escaped panic recovered", func(t *testing.T) {
		env := lua.New()
		t.Cleanup(func() { _ = env.Close() })

		env.L.SetGlobal("explode", env.L.NewFunction(func(*gopherlua.LState) int {
			panic(explodingPanic{})
		}))

		err := env.ExecString(`explode()`, "escaped.lua")
		if err == nil {
			t.Fatal("expected error")
		}

		if got := errors.CodeOf(err); got != lua.CodeRecoveredPanic {
			t.Errorf("CodeOf = %q, want %q", got, lua.CodeRecoveredPanic)
		}

		if got := lua.FailureKindOf(err); got != lua.FailureRecoveredPanic {
			t.Errorf("FailureKindOf = %q, want recovered_panic", got)
		}

		if got := errors.KindOf(err); got != errors.KindInternal {
			t.Errorf("KindOf = %q, want internal", got)
		}

		if !strings.Contains(err.Error(), "panic") {
			t.Errorf("Error() = %q, want recovered panic context", err.Error())
		}

		if !strings.Contains(lua.TracebackOf(err), "goroutine") {
			t.Errorf("TracebackOf missing Go stack: %q", lua.TracebackOf(err))
		}
	})
}

func TestExec_failureResetsStackAndEnvironmentStaysUsable(t *testing.T) {
	env := lua.New()
	t.Cleanup(func() { _ = env.Close() })

	if err := env.ExecString(`error("boom")`, "fail.lua"); err == nil {
		t.Fatal("expected error")
	}

	if top := env.L.GetTop(); top != 0 {
		t.Errorf("stack top after failure = %d, want 0", top)
	}

	if err := env.ExecString(`after = 42`, "after.lua"); err != nil {
		t.Fatalf("ExecString after failure: %v", err)
	}

	if got := env.GetGlobal("after"); got.String() != "42" {
		t.Errorf("after = %v, want 42", got)
	}
}

func TestProtect_recoversEscapedPanic(t *testing.T) {
	err := lua.Protect("boundary", func() error {
		panic("escaped")
	})
	if err == nil {
		t.Fatal("expected error")
	}

	if got := errors.CodeOf(err); got != lua.CodeRecoveredPanic {
		t.Errorf("CodeOf = %q, want %q", got, lua.CodeRecoveredPanic)
	}

	if got := lua.FailureKindOf(err); got != lua.FailureRecoveredPanic {
		t.Errorf("FailureKindOf = %q, want recovered_panic", got)
	}

	if !strings.Contains(err.Error(), "escaped") {
		t.Errorf("Error() = %q, want escaped", err.Error())
	}

	if lua.TracebackOf(err) == "" {
		t.Error("TracebackOf is empty")
	}
}

//nolint:gocognit,funlen,maintidx // one table-driven seam contract with nested edge-case subtests.
func TestErrorConversionSeam_roundTripsStructuredErrors(t *testing.T) {
	env := lua.New()
	t.Cleanup(func() { _ = env.Close() })

	definition := errors.Conflict("widget.out_of_stock", "insufficient stock for {sku}").
		With("sku", "A-1", "requested", int64(3)).
		WithFields(errors.FieldError{
			Field:   "sku",
			Path:    []string{"items", "sku"},
			Code:    "min",
			Message: "must order at least one",
		}).
		WithDetail("hint", "retry later").
		Retryable(false)

	value := lua.ErrorToLua(env.L, definition)
	table, ok := value.(*gopherlua.LTable)
	if !ok {
		t.Fatalf("ErrorToLua returned %T, want table", value)
	}

	if got := table.RawGetString("code"); got.String() != "widget.out_of_stock" {
		t.Errorf("code = %q", got.String())
	}

	if got := table.RawGetString("kind"); got.String() != "conflict" {
		t.Errorf("kind = %q", got.String())
	}

	if got := table.RawGetString("message"); got.String() != "insufficient stock for A-1" {
		t.Errorf("message = %q", got.String())
	}

	if got := table.RawGetString("visibility"); got.String() != "public" {
		t.Errorf("visibility = %q", got.String())
	}

	if got := table.RawGetString("retryable"); got != gopherlua.LFalse {
		t.Errorf("retryable = %v, want false", got)
	}

	if got := table.RawGetString("traceback"); got != gopherlua.LNil {
		t.Errorf("structured table leaked traceback: %v", got)
	}

	if got := table.RawGetString("cause"); got != gopherlua.LNil {
		t.Errorf("structured table leaked cause: %v", got)
	}

	if err := env.SetGlobal("errv", value); err != nil {
		t.Fatalf("SetGlobal: %v", err)
	}

	if err := env.ExecString(`
		assert(type(errv) == "table")
		assert(tostring(errv) == "insufficient stock for A-1")
		assert(errv.attrs.sku == "A-1")
		assert(errv.fields[1].field == "sku")
		assert(errv.fields[1].path[2] == "sku")
		assert(errv.details.hint == "retry later")
	`, "structured_error.lua"); err != nil {
		t.Fatalf("ExecString: %v", err)
	}

	back := lua.ErrorFromLua(value)
	if back == nil {
		t.Fatal("ErrorFromLua returned nil")
	}

	if got := errors.CodeOf(back); got != "widget.out_of_stock" {
		t.Errorf("round-trip code = %q", got)
	}

	if got := errors.KindOf(back); got != errors.KindConflict {
		t.Errorf("round-trip kind = %q", got)
	}

	if !errors.Is(back, definition) {
		t.Error("round-trip error does not match definition by code")
	}

	if got := errors.FieldsOf(back); len(got) != 1 || got[0].Field != "sku" {
		t.Errorf("round-trip fields = %+v", got)
	}

	if got := errors.AttrsOf(back); got["sku"] != "A-1" {
		t.Errorf("round-trip attrs = %+v", got)
	}

	if got := errors.DetailsOf(back); got["hint"] != "retry later" {
		t.Errorf("round-trip details = %+v", got)
	}

	if got := errors.VisibilityOf(back); got != errors.VisibilityPublic {
		t.Errorf("round-trip visibility = %q", got)
	}

	if errors.RetryableOf(back) {
		t.Error("round-trip retryable = true, want false")
	}

	t.Run("internal errors project generic message", func(t *testing.T) {
		internal := errors.Internal("db.failure", "password hunter2").
			With("secret", "value")

		table, ok := lua.ErrorToLua(env.L, internal).(*gopherlua.LTable)
		if !ok {
			t.Fatal("ErrorToLua did not return a table")
		}

		if got := table.RawGetString("message").String(); got != errors.DefaultInternalMessage {
			t.Errorf("internal message = %q, want generic internal message", got)
		}

		if got := table.RawGetString("visibility").String(); got != string(errors.VisibilityInternal) {
			t.Errorf("internal visibility = %q", got)
		}

		if got := table.RawGetString("attrs"); got != gopherlua.LNil {
			t.Errorf("internal attrs leaked: %v", got)
		}

		back := lua.ErrorFromLua(table)
		if got := errors.VisibilityOf(back); got != errors.VisibilityInternal {
			t.Errorf("round-trip internal visibility = %q", got)
		}
	})

	t.Run("raw values map to canonical raw errors", func(t *testing.T) {
		raw := lua.ErrorFromLua(gopherlua.LString("plain failure"))
		if raw == nil {
			t.Fatal("ErrorFromLua(raw string) returned nil")
		}

		if got := errors.CodeOf(raw); got != lua.CodeRaw {
			t.Errorf("raw code = %q, want %q", got, lua.CodeRaw)
		}

		if got := lua.FailureKindOf(raw); got != lua.FailureRaw {
			t.Errorf("raw failure kind = %q, want raw", got)
		}

		if got := lua.LocalMessage(raw); got != "plain failure" {
			t.Errorf("raw local message = %q", got)
		}

		unstructured := env.L.NewTable()
		unstructured.RawSetString("code", gopherlua.LString("x"))

		if got := errors.CodeOf(lua.ErrorFromLua(unstructured)); got != lua.CodeRaw {
			t.Errorf("unstructured table code = %q, want %q", got, lua.CodeRaw)
		}

		if lua.ErrorFromLua(gopherlua.LNil) != nil {
			t.Error("ErrorFromLua(LNil) should be nil")
		}

		unknown := env.L.NewTable()
		unknown.RawSetString("code", gopherlua.LString("app.unknown"))
		unknown.RawSetString("kind", gopherlua.LString("not_a_kind"))
		unknown.RawSetString("message", gopherlua.LString("odd"))
		unknown.RawSetString("visibility", gopherlua.LString("public"))

		converted := lua.ErrorFromLua(unknown)
		if got := errors.KindOf(converted); got != errors.KindInternal {
			t.Errorf("unknown kind converted to %q, want internal", got)
		}

		if got := errors.VisibilityOf(converted); got != errors.VisibilityInternal {
			t.Errorf("unknown kind visibility = %q, want internal", got)
		}
	})

	t.Run("raised structured table keeps metadata and traceback", func(t *testing.T) {
		if err := env.SetGlobal("errv", value); err != nil {
			t.Fatalf("SetGlobal: %v", err)
		}

		err := env.ExecString(`error(errv)`, "raise_structured.lua")
		if err == nil {
			t.Fatal("expected error")
		}

		if got := errors.CodeOf(err); got != "widget.out_of_stock" {
			t.Errorf("raised code = %q", got)
		}

		if got := errors.KindOf(err); got != errors.KindConflict {
			t.Errorf("raised kind = %q", got)
		}

		if got := lua.FailureKindOf(err); got != lua.FailureStructured {
			t.Errorf("raised failure kind = %q, want structured", got)
		}

		if got := lua.LocalMessage(err); got != "insufficient stock for A-1" {
			t.Errorf("raised local message = %q", got)
		}

		if !strings.Contains(lua.TracebackOf(err), "stack traceback") {
			t.Errorf("raised structured error lost traceback: %q", lua.TracebackOf(err))
		}

		if got := errors.AttrsOf(err); got["sku"] != "A-1" {
			t.Errorf("raised attrs = %+v", got)
		}
	})
}

func TestModule_bindPreservesCanonicalErrorsAndRecoversHandlerPanic(t *testing.T) {
	env := lua.New()
	t.Cleanup(func() { _ = env.Close() })

	module := lua.NewModule("probe").
		Func("conflict", func(*lua.Call) (lua.Value, error) {
			return nil, errors.Conflict("widget.out_of_stock", "insufficient stock for {sku}").
				With("sku", "A-1").
				WithFields(errors.FieldError{Field: "sku", Code: "min", Message: "too few"}).
				WithDetail("hint", "retry")
		}).
		Func("panic_handler", func(*lua.Call) (lua.Value, error) {
			panic("handler exploded")
		}).
		Func("panic_empty", func(*lua.Call) (lua.Value, error) {
			panic("")
		}).
		Func("plain", func(*lua.Call) (lua.Value, error) {
			return nil, fmt.Errorf("plain boom")
		})

	if err := module.Install(env); err != nil {
		t.Fatalf("Install: %v", err)
	}

	err := env.ExecString(`
		local probe = require("probe")

		local v, err = probe.conflict()
		assert(v == nil)
		assert(type(err) == "table", "module error must be a structured table")
		assert(err.code == "widget.out_of_stock", "code=" .. tostring(err.code))
		assert(err.kind == "conflict", "kind=" .. tostring(err.kind))
		assert(err.message == "insufficient stock for A-1", "message=" .. tostring(err.message))
		assert(tostring(err) == "insufficient stock for A-1")
		assert(err.visibility == "public")
		assert(err.retryable == false)
		assert(err.fields[1].field == "sku" and err.fields[1].code == "min")
		assert(err.attrs.sku == "A-1")
		assert(err.details.hint == "retry")
		assert(err.traceback == nil, "table leaked traceback")
		assert(err.cause == nil, "table leaked cause")

		local pv, perr = probe.panic_handler()
		assert(pv == nil)
		assert(type(perr) == "table")
		assert(perr.code == "lua.recovered_panic", "code=" .. tostring(perr.code))
		assert(perr.kind == "internal")
		assert(perr.visibility == "internal")
		assert(perr.message == "handler exploded", "message=" .. tostring(perr.message))
		assert(tostring(perr) == "handler exploded")
		assert(not string.find(tostring(perr), "stack traceback", 1, true), "panic tuple leaked traceback")
		assert(not string.find(tostring(perr), "goroutine", 1, true), "panic tuple leaked Go stack")
		assert(perr.traceback == nil and perr.cause == nil and perr.attrs == nil)

		local ev, eerr = probe.panic_empty()
		assert(ev == nil)
		assert(type(eerr) == "table")
		assert(eerr.code == "lua.recovered_panic", "code=" .. tostring(eerr.code))
		assert(eerr.kind == "internal")
		assert(eerr.visibility == "internal")
		assert(eerr.message == "")
		assert(not string.find(tostring(eerr), "stack traceback", 1, true), "empty panic tuple leaked traceback")
		assert(not string.find(tostring(eerr), "goroutine", 1, true), "empty panic tuple leaked Go stack")
		assert(eerr.traceback == nil and eerr.cause == nil and eerr.attrs == nil)

		local plainv, plainerr = probe.plain()
		assert(plainv == nil)
		assert(type(plainerr) == "table")
		assert(plainerr.code == "internal")
		assert(plainerr.kind == "internal")
		assert(plainerr.visibility == "internal")
		assert(plainerr.message == "plain boom")
		assert(tostring(plainerr) == "plain boom")
		assert(plainerr.traceback == nil and plainerr.cause == nil)
	`, "module_errors.lua")
	if err != nil {
		t.Fatalf("ExecString: %v", err)
	}
}

func TestCanonicalLuaErrors_areConcurrentSafeAcrossEnvironments(t *testing.T) {
	script, err := lua.Compile(`error("boom")`, "concurrent.lua")
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}

	var wg sync.WaitGroup

	errs := make(chan error, 16)

	for range 16 {
		wg.Add(1)

		go func() {
			defer wg.Done()

			env := lua.New()
			defer func() { _ = env.Close() }()

			runErr := env.Exec(script)
			if runErr == nil || errors.CodeOf(runErr) != lua.CodeRaw {
				errs <- runErr
				return
			}

			definition := errors.Conflict("widget.out_of_stock", "insufficient stock for {sku}").
				With("sku", "A-1")

			back := lua.ErrorFromLua(lua.ErrorToLua(env.L, definition))
			if back == nil || errors.CodeOf(back) != "widget.out_of_stock" {
				errs <- back
			}
		}()
	}

	wg.Wait()
	close(errs)

	for err := range errs {
		t.Errorf("concurrent conversion failed: %v", err)
	}
}

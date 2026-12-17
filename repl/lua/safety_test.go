package lua_test

import (
	"bytes"
	"log/slog"
	"os"
	"strings"
	"sync"
	"testing"

	glua "github.com/yuin/gopher-lua"

	"github.com/jordanbrauer/hex/errors"
	hexlog "github.com/jordanbrauer/hex/log"
	hexlua "github.com/jordanbrauer/hex/lua"
	"github.com/jordanbrauer/hex/repl"
	repllua "github.com/jordanbrauer/hex/repl/lua"
)

func captureSlog(t *testing.T) *bytes.Buffer {
	t.Helper()

	var buf bytes.Buffer

	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, nil)))
	t.Cleanup(func() { slog.SetDefault(prev) })

	return &buf
}

func TestCallbacks_logTracebackAndKeepTranscriptCompact(t *testing.T) {
	logs := captureSlog(t)

	f := newUIFixture(t)
	f.env.L.SetGlobal("go_boom", f.env.L.NewFunction(func(*glua.LState) int {
		panic("go callback exploded")
	}))

	err := f.env.ExecString(`
		local repl = require("repl")

		repl.command("badcmd", "Fails", function(ctx, args)
			error("cmd boom")
		end)
		repl.command("paniccmd", "Panics", function(ctx, args)
			go_boom()
		end)
		repl.command("structured", "Structured", function(ctx, args)
			return nil, {
				code = "widget.out_of_stock",
				kind = "conflict",
				message = "insufficient stock",
				visibility = "public",
				retryable = false,
				attrs = { sku = "A-1" },
				fields = { { field = "sku", code = "min", message = "too few" } },
			}
		end)
	`, "bad_hooks.lua")
	if err != nil {
		t.Fatalf("Exec: %v", err)
	}

	m := f.model(repl.Options{
		AppName:  "shop",
		ViewMode: repl.ViewFull,
		Width:    100,
		Height:   10,
	})

	m = submitLine(t, m, ":badcmd")
	if view := plainView(m); !strings.Contains(view, "cmd boom") || strings.Contains(view, "stack traceback") {
		t.Errorf("command error surface leaked traceback or lost message:\n%s", view)
	}

	m = submitLine(t, m, ":paniccmd")
	if view := plainView(m); !strings.Contains(view, "go callback exploded") || strings.Contains(view, "stack traceback") {
		t.Errorf("panic callback surface leaked traceback or lost message:\n%s", view)
	}

	m = submitLine(t, m, ":structured")
	if view := plainView(m); !strings.Contains(view, "insufficient stock") || strings.Contains(view, "stack traceback") ||
		!strings.Contains(view, "code=widget.out_of_stock") || !strings.Contains(view, "kind=conflict") ||
		!strings.Contains(view, "fields: sku(min): too few") || !strings.Contains(view, "attrs: sku=A-1") {
		t.Errorf("structured callback surface lost metadata or leaked traceback:\n%s", view)
	}

	logged := logs.String()
	for _, want := range []string{"cmd boom", "stack traceback", "go callback exploded"} {
		if !strings.Contains(logged, want) {
			t.Errorf("callback logs missing %q:\n%s", want, logged)
		}
	}
}

func TestEvaluator_logsTracebackWithoutLeakingIntoTranscript(t *testing.T) {
	prevLevel := hexlog.GetLevel()
	hexlog.Init(hexlog.WithLevel(hexlog.InfoLevel))
	t.Cleanup(func() {
		hexlog.Init(hexlog.WithLevel(prevLevel))
		hexlog.SetOutput(os.Stderr)
	})

	logs := captureSlog(t)
	adapter, _ := newTestAdapter(t, repllua.AdapterOptions{})

	result := adapter.Evaluate("lua", `error("eval boom")`)
	if result.Err == "" || !strings.Contains(result.Err, "eval boom") {
		t.Fatalf("Evaluate result = %+v, want error with eval boom", result)
	}

	if strings.Contains(result.Err, "stack traceback") || strings.Contains(result.Output, "stack traceback") {
		t.Errorf("evaluation traceback leaked into transcript: %+v", result)
	}

	if logged := logs.String(); !strings.Contains(logged, "evaluation failed") || !strings.Contains(logged, "stack traceback") {
		t.Errorf("evaluation traceback not logged:\n%s", logged)
	}
}

func TestEvaluator_structuredErrorsRenderMetadataAndLogLocalReport(t *testing.T) {
	prevLevel := hexlog.GetLevel()
	hexlog.Init(hexlog.WithLevel(hexlog.InfoLevel))
	t.Cleanup(func() {
		hexlog.Init(hexlog.WithLevel(prevLevel))
		hexlog.SetOutput(os.Stderr)
	})

	logs := captureSlog(t)
	adapter, env := newTestAdapter(t, repllua.AdapterOptions{})

	probe := hexlua.NewModule("probe").Func("fail", func(*hexlua.Call) (hexlua.Value, error) {
		return nil, errors.Conflict("widget.out_of_stock", "insufficient stock for {sku}").
			With("sku", "A-1").
			WithFields(errors.FieldError{Field: "sku", Code: "min", Message: "too few"}).
			WithDetail("warehouse", "west")
	})
	if err := probe.Install(env); err != nil {
		t.Fatalf("Install probe: %v", err)
	}

	result := adapter.Evaluate("lua", `local probe = require("probe"); local value, err = probe.fail(); if err ~= nil then error(err) end`)
	if result.Error == nil {
		t.Fatalf("Evaluate result missing structured Error: %+v", result)
	}

	if result.Error.Code != "widget.out_of_stock" || result.Error.Kind != errors.KindConflict {
		t.Errorf("Error code/kind = %q/%q", result.Error.Code, result.Error.Kind)
	}

	if len(result.Error.Fields) != 1 || result.Error.Fields[0].Field != "sku" {
		t.Errorf("Error fields = %+v", result.Error.Fields)
	}

	if result.Error.Attrs["sku"] != "A-1" || result.Error.Details["warehouse"] != "west" {
		t.Errorf("Error attrs/details = %#v/%#v", result.Error.Attrs, result.Error.Details)
	}

	for _, want := range []string{
		"code=widget.out_of_stock", `kind=conflict`, "fields: sku(min): too few",
		"attrs: sku=A-1", "details: warehouse=west",
	} {
		if !strings.Contains(result.Err, want) {
			t.Errorf("result.Err missing %q: %q", want, result.Err)
		}
	}

	if strings.Contains(result.Err, "stack traceback") {
		t.Errorf("result.Err leaked traceback: %q", result.Err)
	}

	logged := logs.String()
	for _, want := range []string{"evaluation failed", "widget.out_of_stock", "stack traceback", "sku", "warehouse"} {
		if !strings.Contains(logged, want) {
			t.Errorf("evaluation logs missing %q:\n%s", want, logged)
		}
	}
}

func TestCallbacks_serializeConcurrentLuaExecution(t *testing.T) {
	f := newUIFixture(t)

	err := f.env.ExecString(`
		local repl = require("repl")

		counter = 0
		repl.command("inc", "Increment", function(ctx, args)
			counter = counter + 1
			return tostring(counter)
		end)
	`, "concurrent_hooks.lua")
	if err != nil {
		t.Fatalf("Exec: %v", err)
	}

	const workers = 32

	var wg sync.WaitGroup

	failures := make(chan string, workers)

	for range workers {
		wg.Add(1)

		go func() {
			defer wg.Done()

			result := f.commands.Execute(repl.CommandContext{AppName: "shop", Mode: "lua"}, ":inc")
			if result.Err != "" || result.Output == "" {
				failures <- result.Err + result.Output
			}
		}()
	}

	wg.Wait()
	close(failures)

	for failure := range failures {
		t.Errorf("concurrent callback failed: %q", failure)
	}

	if got := f.env.GetGlobal("counter").String(); got != "32" {
		t.Errorf("counter = %q, want 32 (callbacks must serialize on the shared LState)", got)
	}
}

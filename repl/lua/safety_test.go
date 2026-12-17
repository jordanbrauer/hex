package lua_test

import (
	"bytes"
	"log/slog"
	"os"
	"strings"
	"sync"
	"testing"

	glua "github.com/yuin/gopher-lua"

	hexlog "github.com/jordanbrauer/hex/log"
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
	if view := plainView(m); !strings.Contains(view, "insufficient stock") || strings.Contains(view, "stack traceback") {
		t.Errorf("structured callback surface lost message or leaked traceback:\n%s", view)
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

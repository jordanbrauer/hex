package repl_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"testing"

	"github.com/jordanbrauer/hex/lua/repl"
)

func TestRun_evaluationFailureLogsCanonicalFieldsOnce(t *testing.T) {
	var logs bytes.Buffer

	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(previous) })

	var outBuf, errBuf bytes.Buffer

	err := repl.Run(repl.Options{
		Mode:    repl.ModeLua,
		In:      strings.NewReader("error(\"boom\")\n"),
		Out:     &outBuf,
		ErrOut:  &errBuf,
		AppName: "test",
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}

	if !strings.Contains(errBuf.String(), "boom") || strings.Contains(errBuf.String(), "stack traceback") {
		t.Errorf("stderr = %q, want compact error without traceback", errBuf.String())
	}

	lines := strings.Split(strings.TrimSpace(logs.String()), "\n")
	if len(lines) != 1 {
		t.Fatalf("log records = %d, want 1:\n%s", len(lines), logs.String())
	}

	var record map[string]any
	if err := json.Unmarshal([]byte(lines[0]), &record); err != nil {
		t.Fatalf("decode log record: %v\n%s", err, lines[0])
	}

	if record["level"] != "ERROR" || record["msg"] != "repl: lua evaluation failed" {
		t.Errorf("level/msg = %v/%v", record["level"], record["msg"])
	}

	if record["error.code"] != "lua.raw" || record["error.kind"] != "internal" ||
		record["error.message"] != "internal error" || record["error.operation"] != "repl.evaluate" {
		t.Errorf("error fields = %v/%v/%v/%v", record["error.code"], record["error.kind"], record["error.message"], record["error.operation"])
	}

	if !strings.Contains(fmt.Sprint(record["error.stack"]), "stack traceback") {
		t.Errorf("error.stack = %v, want local traceback", record["error.stack"])
	}

	if !strings.Contains(fmt.Sprint(record["error.cause"]), "boom") {
		t.Errorf("error.cause = %v, want local message", record["error.cause"])
	}
}

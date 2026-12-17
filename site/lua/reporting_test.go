package lua_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"testing"
)

func captureSiteJSONLog(t *testing.T) *bytes.Buffer {
	t.Helper()

	var buf bytes.Buffer

	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug})))

	t.Cleanup(func() { slog.SetDefault(previous) })

	return &buf
}

func TestAction_failureReportsCanonicalFieldsOnce(t *testing.T) {
	logs := captureSiteJSONLog(t)

	built, env, _, err := buildHooksSetup(t, "content", "failing-action", nil)
	if err != nil {
		t.Fatalf("build with failing action: %v", err)
	}

	defer func() { _ = built.Close() }()

	if got := global(t, env, "hook_log"); got != "ran;" {
		t.Errorf("later action did not run: hook_log = %q", got)
	}

	lines := strings.Split(strings.TrimSpace(logs.String()), "\n")
	if len(lines) != 1 {
		t.Fatalf("log records = %d, want 1:\n%s", len(lines), logs.String())
	}

	var record map[string]any
	if err := json.Unmarshal([]byte(lines[0]), &record); err != nil {
		t.Fatalf("decode log record: %v\n%s", err, lines[0])
	}

	if record["msg"] != "site hooks: action failed" || record["error.operation"] != "site.hook" {
		t.Errorf("msg/operation = %v/%v", record["msg"], record["error.operation"])
	}

	if record["hook"] != "build.before" || record["error.code"] != "lua.raw" || record["error.kind"] != "internal" {
		t.Errorf("hook/code/kind = %v/%v/%v", record["hook"], record["error.code"], record["error.kind"])
	}

	if record["error.message"] != "internal error" {
		t.Errorf("error.message = %v, want generic internal message", record["error.message"])
	}

	cause := fmt.Sprint(record["error.cause"])
	for _, want := range []string{"action boom", "stack traceback"} {
		if !strings.Contains(cause, want) {
			t.Errorf("error.cause missing %q: %q", want, cause)
		}
	}
}

func TestFilter_failureReturnsCanonicalErrorWithoutAdapterLogging(t *testing.T) {
	logs := captureSiteJSONLog(t)

	built, _, _, err := buildHooksSetup(t, "content", "failing", nil)
	if built != nil {
		_ = built.Close()
	}

	if err == nil {
		t.Fatal("build succeeded with a failing Lua filter")
	}

	if strings.TrimSpace(logs.String()) != "" {
		t.Errorf("site/lua filter adapter logged independently of its caller: %s", logs.String())
	}
}

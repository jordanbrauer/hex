package repl_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	hexlua "github.com/jordanbrauer/hex/lua"
	"github.com/jordanbrauer/hex/lua/repl"
)

var ansiEscape = regexp.MustCompile("\x1b\\[[0-9;?]*[a-zA-Z]")

func stripANSI(s string) string { return ansiEscape.ReplaceAllString(s, "") }

// withConfigDir points os.UserConfigDir at a temp dir for the
// duration of the test, so history persistence tests don't touch the
// user's real config directory.
func withConfigDir(t *testing.T) string {
	t.Helper()

	dir := t.TempDir()

	// os.UserConfigDir reads XDG_CONFIG_HOME on Linux and
	// HOME/Library/Application Support on macOS. Set both so tests
	// work regardless of platform.
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("HOME", dir)

	return dir
}

func TestSaveLoadHistory_roundtrip(t *testing.T) {
	withConfigDir(t)

	want := []string{"print(1)", "global x = 2", "db.query('...')"}

	if err := repl.SaveHistory("myapp", want); err != nil {
		t.Fatalf("SaveHistory: %v", err)
	}

	got := repl.LoadHistory("myapp")
	if !reflect.DeepEqual(got, want) {
		t.Errorf("round-trip mismatch:\n got: %v\nwant: %v", got, want)
	}
}

func TestLoadHistory_missingReturnsNil(t *testing.T) {
	withConfigDir(t)

	if got := repl.LoadHistory("never-existed"); got != nil {
		t.Errorf("missing file should load as nil, got %v", got)
	}
}

func TestSaveHistory_atomicRenameLeavesNoTemp(t *testing.T) {
	dir := withConfigDir(t)

	if err := repl.SaveHistory("myapp", []string{"one", "two"}); err != nil {
		t.Fatalf("SaveHistory: %v", err)
	}

	// Writes go temp-file-then-rename, so no ".tmp" scratch file may
	// survive anywhere under the config dir.
	err := filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}

		if !d.IsDir() && strings.HasSuffix(path, ".tmp") {
			t.Errorf("temp file should have been renamed, still present at %s", path)
		}

		return nil
	})
	if err != nil {
		t.Fatalf("walk config dir: %v", err)
	}
}

func TestSaveHistory_createsParentDir(t *testing.T) {
	withConfigDir(t)

	if err := repl.SaveHistory("deeply/nested/appname", []string{"x"}); err != nil {
		t.Fatalf("SaveHistory should create parent dirs: %v", err)
	}

	if got := repl.LoadHistory("deeply/nested/appname"); len(got) != 1 || got[0] != "x" {
		t.Errorf("got %v, want [x]", got)
	}
}

func TestSaveHistory_emptyAppNameErrors(t *testing.T) {
	withConfigDir(t)

	if err := repl.SaveHistory("", []string{"x"}); err == nil {
		t.Errorf("SaveHistory with empty appName should error")
	}
}

// TestEval_reportsIncompleteInput proves Eval's incomplete signal, the
// public window onto the REPL's continuation detection, distinguishes
// syntactically unfinished input from finished chunks and real errors.
func TestEval_reportsIncompleteInput(t *testing.T) {
	cases := []struct {
		name       string
		src        string
		incomplete bool
		wantErr    bool
	}{
		{"unclosed function", "function foo()", true, false},
		{"unclosed table", "local x = {1,", true, false},
		{"unclosed if", "if true then", true, false},
		{"unclosed call", "foo(", true, false},
		{"complete function", "function foo() end", false, false},
		{"real syntax error", "function foo() end end", false, true},
		{"empty input", "", false, false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			env := hexlua.New()
			t.Cleanup(func() { _ = env.Close() })

			_, incomplete, err := repl.Eval(env, repl.ModeLua, tc.src)

			if incomplete != tc.incomplete {
				t.Errorf("incomplete = %v, want %v (err=%v)", incomplete, tc.incomplete, err)
			}

			if (err != nil) != tc.wantErr {
				t.Errorf("err = %v, wantErr %v", err, tc.wantErr)
			}
		})
	}
}

// run is a tiny helper that wires stdin/stdout/stderr buffers and
// runs the REPL in the requested mode against a bare environment.
func run(t *testing.T, in string, mode repl.Mode) (out, errOut string) {
	t.Helper()

	var outBuf, errBuf bytes.Buffer

	err := repl.Run(repl.Options{
		Mode:    mode,
		In:      strings.NewReader(in),
		Out:     &outBuf,
		ErrOut:  &errBuf,
		AppName: "test",
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}

	return outBuf.String(), errBuf.String()
}

func TestRun_expressionsPrintValues(t *testing.T) {
	out, _ := run(t, "1 + 2\n\"hello\"\nexit\n", repl.ModeLua)

	if !strings.Contains(out, "3") {
		t.Errorf("expected 3 in output, got:\n%s", out)
	}

	if !strings.Contains(out, "hello") {
		t.Errorf("expected hello in output, got:\n%s", out)
	}
}

func TestRun_statementsPersistGlobalsInLua(t *testing.T) {
	// Lua REPL: implicit globals persist across chunks.
	out, _ := run(t, "counter = 41\ncounter + 1\nexit\n", repl.ModeLua)

	if !strings.Contains(out, "42") {
		t.Errorf("expected 42, got:\n%s", out)
	}
}

func TestRun_tealSessionPersistsGlobals(t *testing.T) {
	// Teal REPL: `global x: T = v` persists both type + value.
	out, errOut := run(t, "global bar: number = 12\nbar * bar\nexit\n", repl.ModeTeal)

	if !strings.Contains(out, "144") {
		t.Errorf("expected 144, got:\n%s", out)
	}

	if errOut != "" {
		t.Errorf("stderr should be empty on happy path, got:\n%s", errOut)
	}
}

func TestRun_tealImplicitGlobalHint(t *testing.T) {
	// Teal REPL: `bar = 12` without prior `global` errors + hints.
	_, errOut := run(t, "bar = 12\nexit\n", repl.ModeTeal)

	if !strings.Contains(errOut, "unknown variable") {
		t.Errorf("expected 'unknown variable' error, got:\n%s", errOut)
	}

	if !strings.Contains(errOut, "global") {
		t.Errorf("expected `global` hint, got:\n%s", errOut)
	}
}

func TestRun_errorDoesNotAbort(t *testing.T) {
	out, errOut := run(t, "error(\"boom\")\n\"still alive\"\nexit\n", repl.ModeLua)

	if !strings.Contains(errOut, "boom") {
		t.Errorf("expected 'boom' on stderr, got:\n%s", errOut)
	}

	if strings.Contains(errOut, "stack traceback") {
		t.Errorf("stderr should not include stack traceback:\n%s", errOut)
	}

	if !strings.Contains(out, "still alive") {
		t.Errorf("REPL didn't continue after error:\n%s", out)
	}
}

func TestRun_exitDirectives(t *testing.T) {
	for _, kw := range []string{"exit", "quit", ".exit", ".quit"} {
		t.Run(kw, func(t *testing.T) {
			out, _ := run(t, "1\n"+kw+"\n2\n", repl.ModeLua)

			if !strings.Contains(out, "1") {
				t.Errorf("REPL exited before evaluating first line")
			}

			if strings.Contains(out, "2") {
				t.Errorf("REPL evaluated line after %q; should have exited", kw)
			}
		})
	}
}

func TestRun_eofExits(t *testing.T) {
	out, _ := run(t, "42\n", repl.ModeLua)

	if !strings.Contains(out, "42") {
		t.Errorf("expected 42 in output before EOF:\n%s", out)
	}
}

func TestRun_appNameInPrompt(t *testing.T) {
	var outBuf, errBuf bytes.Buffer

	err := repl.Run(repl.Options{
		Mode:    repl.ModeLua,
		In:      strings.NewReader("exit\n"),
		Out:     &outBuf,
		ErrOut:  &errBuf,
		AppName: "myapp",
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}

	if !strings.Contains(outBuf.String(), "myapp") {
		t.Errorf("prompt did not include AppName, got:\n%s", outBuf.String())
	}
}

func TestRun_bannerLineIsPrinted(t *testing.T) {
	var outBuf, errBuf bytes.Buffer

	err := repl.Run(repl.Options{
		Mode:    repl.ModeLua,
		In:      strings.NewReader("exit\n"),
		Out:     &outBuf,
		ErrOut:  &errBuf,
		AppName: "myapp",
		Banner:  "⚠  connected to PRODUCTION",
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}

	if !strings.Contains(outBuf.String(), "PRODUCTION") {
		t.Errorf("banner missing, got:\n%s", outBuf.String())
	}
}

func TestRun_interactiveSetupDefaultsAndPromptStyling(t *testing.T) {
	for _, tc := range []struct {
		name       string
		mode       repl.Mode
		bannerMode string
		prompt     string
	}{
		{"teal", repl.ModeTeal, "teal mode", "test(tl)> "},
		{"lua", repl.ModeLua, "lua mode", "test(lua)> "},
		{"fennel", repl.ModeFennel, "fennel mode", "test(fnl)> "},
	} {
		t.Run(tc.name, func(t *testing.T) {
			withConfigDir(t)

			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()

			var out bytes.Buffer

			err := repl.Run(repl.Options{
				Mode:        tc.mode,
				AppName:     "test",
				Interactive: true,
			}, interactiveTestOptions(ctx, &out, "exit\r")...)
			if err != nil {
				t.Fatalf("Run: %v", err)
			}

			rendered := stripANSI(out.String())
			if !strings.Contains(rendered, tc.bannerMode) {
				t.Errorf("banner missing %q:\n%s", tc.bannerMode, rendered)
			}

			if !strings.Contains(rendered, tc.prompt) {
				t.Errorf("initial prompt missing %q:\n%s", tc.prompt, rendered)
			}
		})
	}
}

func TestRun_interactiveModeCommandsSwitchAndPreserveAliases(t *testing.T) {
	withConfigDir(t)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	var out bytes.Buffer

	err := repl.Run(repl.Options{
		Mode:        repl.ModeTeal,
		AppName:     "test",
		Interactive: true,
	}, interactiveTestOptions(ctx, &out, ":mode fnl\r(+ 1 2)\r:mode tl\r(print \"teal-ok\")\rexit\r")...)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}

	rendered := stripANSI(out.String())
	for _, want := range []string{"test(fnl)> ", "test(tl)> ", "3", "teal-ok"} {
		if !strings.Contains(rendered, want) {
			t.Errorf("interactive output missing %q:\n%s", want, rendered)
		}
	}
}

func TestRun_interactiveTypedRunesDoNotSwitchModes(t *testing.T) {
	withConfigDir(t)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	var out bytes.Buffer

	err := repl.Run(repl.Options{
		Mode:        repl.ModeTeal,
		AppName:     "test",
		Interactive: true,
	}, interactiveTestOptions(ctx, &out, "l\rexit\r")...)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}

	rendered := stripANSI(out.String())
	if strings.Contains(rendered, "test(lua)> ") {
		t.Errorf("typing 'l' at an empty prompt should not switch to lua:\n%s", rendered)
	}

	if !strings.Contains(rendered, "test(tl)> ") {
		t.Errorf("teal prompt missing after typed rune:\n%s", rendered)
	}
}

func interactiveTestOptions(ctx context.Context, out *bytes.Buffer, input string) []tea.ProgramOption {
	return []tea.ProgramOption{
		tea.WithContext(ctx),
		tea.WithInput(strings.NewReader(input)),
		tea.WithOutput(out),
		tea.WithoutSignalHandler(),
	}
}

func TestRun_reusesCallerEnv(t *testing.T) {
	// Caller creates and owns the env: registered modules should be
	// available in the REPL, and the env stays open after Run
	// returns.
	env := hexlua.New()
	defer func() { _ = env.Close() }()

	// Register a trivial global to prove the caller-scoped env is
	// what the REPL sees.
	if err := env.L.DoString(`hello_from_caller = "yes"`); err != nil {
		t.Fatalf("DoString: %v", err)
	}

	var outBuf, errBuf bytes.Buffer

	err := repl.Run(repl.Options{
		Mode:    repl.ModeLua,
		In:      strings.NewReader("hello_from_caller\nexit\n"),
		Out:     &outBuf,
		ErrOut:  &errBuf,
		AppName: "test",
		Env:     env,
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}

	if !strings.Contains(outBuf.String(), "yes") {
		t.Errorf("REPL did not see caller-registered global, got:\n%s", outBuf.String())
	}

	// Env should still be usable after Run returns.
	if err := env.L.DoString(`assert(hello_from_caller == "yes")`); err != nil {
		t.Errorf("env unusable after Run: %v", err)
	}
}

// TestEval_trimsTraceback proves Eval strips gopher-lua's stack
// traceback tail from errors, keeping the REPL's errors one-liners.
func TestEval_trimsTraceback(t *testing.T) {
	env := hexlua.New()
	t.Cleanup(func() { _ = env.Close() })

	_, _, err := repl.Eval(env, repl.ModeLua, `error("some error")`)
	if err == nil {
		t.Fatal("expected an error")
	}

	if strings.Contains(err.Error(), "traceback") {
		t.Errorf("traceback not trimmed: %q", err)
	}

	if !strings.Contains(err.Error(), "some error") {
		t.Errorf("original message dropped: %q", err)
	}
}

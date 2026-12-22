package sqlite_test

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	hexsqlite "github.com/jordanbrauer/hex/db/sqlite"
)

func TestDefaultPath_followsPlatformStateDirectory(t *testing.T) {
	base := t.TempDir()
	const name = "demo"

	var want string

	switch runtime.GOOS {
	case "darwin":
		t.Setenv("HOME", base)
		want = filepath.Join(base, "Library", "Application Support", name, name+".db")
	case "windows":
		t.Setenv("LOCALAPPDATA", base)
		want = filepath.Join(base, name, name+".db")
	default:
		t.Setenv("XDG_STATE_HOME", base)
		want = filepath.Join(base, name, name+".db")
	}

	got, err := hexsqlite.DefaultPath(name)
	if err != nil {
		t.Fatalf("DefaultPath: %v", err)
	}

	if got != want {
		t.Fatalf("DefaultPath = %q, want %q", got, want)
	}

	info, err := os.Stat(filepath.Dir(got))
	if err != nil {
		t.Fatalf("state directory was not created: %v", err)
	}

	if !info.IsDir() {
		t.Fatalf("state path parent is not a directory: %v", info.Mode())
	}

	if _, err := os.Stat(got); !os.IsNotExist(err) {
		t.Fatalf("DefaultPath should not create the database file, stat err = %v", err)
	}
}

func TestDefaultPath_xdgFallbacks(t *testing.T) {
	if runtime.GOOS == "darwin" || runtime.GOOS == "windows" {
		t.Skip("XDG state directory is Unix-specific")
	}

	home := t.TempDir()
	t.Setenv("HOME", home)

	for _, xdg := range []string{"", "relative/state"} {
		t.Run("XDG_STATE_HOME="+xdg, func(t *testing.T) {
			t.Setenv("XDG_STATE_HOME", xdg)

			got, err := hexsqlite.DefaultPath("demo")
			if err != nil {
				t.Fatalf("DefaultPath: %v", err)
			}

			want := filepath.Join(home, ".local", "state", "demo", "demo.db")
			if got != want {
				t.Fatalf("DefaultPath = %q, want %q", got, want)
			}
		})
	}
}

func TestDefaultPath_rejectsInvalidNames(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	t.Setenv("HOME", t.TempDir())
	t.Setenv("LOCALAPPDATA", t.TempDir())

	for _, name := range []string{"", ".", "..", "a/b", `a\b`} {
		t.Run(name, func(t *testing.T) {
			if _, err := hexsqlite.DefaultPath(name); err == nil {
				t.Fatalf("DefaultPath(%q) succeeded, want error", name)
			}
		})
	}
}

package sqlite

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// DefaultPath returns the per-user path for an application's SQLite database,
// following platform state-directory conventions:
//
//   - Linux and other Unixes: $XDG_STATE_HOME/<app>/<app>.db, falling back to
//     ~/.local/state/<app>/<app>.db when XDG_STATE_HOME is unset or relative.
//   - macOS: ~/Library/Application Support/<app>/<app>.db.
//   - Windows: %LOCALAPPDATA%\<app>\<app>.db.
//
// It creates the parent directory (mode 0700) so SQLite can open the file.
// appName must be a single path segment.
func DefaultPath(appName string) (string, error) {
	if appName == "" {
		return "", errors.New("sqlite: empty app name")
	}

	if appName == "." || appName == ".." || strings.ContainsAny(appName, `/\`) {
		return "", fmt.Errorf("sqlite: invalid app name %q", appName)
	}

	dir, err := stateDir()
	if err != nil {
		return "", err
	}

	path := filepath.Join(dir, appName, appName+".db")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return "", fmt.Errorf("sqlite: create state directory: %w", err)
	}

	return path, nil
}

// stateDir resolves the platform's per-user state directory.
func stateDir() (string, error) {
	switch runtime.GOOS {
	case "windows":
		if dir := os.Getenv("LOCALAPPDATA"); dir != "" {
			return dir, nil
		}

		dir, err := os.UserCacheDir()
		if err != nil {
			return "", fmt.Errorf("sqlite: resolve local app data: %w", err)
		}

		return dir, nil
	case "darwin":
		dir, err := os.UserConfigDir()
		if err != nil {
			return "", fmt.Errorf("sqlite: resolve application support directory: %w", err)
		}

		return dir, nil
	default:
		if dir := os.Getenv("XDG_STATE_HOME"); filepath.IsAbs(dir) {
			return dir, nil
		}

		home, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("sqlite: resolve home directory: %w", err)
		}

		return filepath.Join(home, ".local", "state"), nil
	}
}

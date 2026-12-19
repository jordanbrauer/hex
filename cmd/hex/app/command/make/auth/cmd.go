// Package auth implements `hex make auth` and exports the shared auth
// scaffolding used by `hex init --auth`.
package auth

import (
	"crypto/rand"
	_ "embed"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/jordanbrauer/hex"
	"github.com/jordanbrauer/hex/cmd/hex/domain/generator"
	"github.com/jordanbrauer/hex/hash"
)

//go:embed long.md
var longFile string

//go:embed example.sh
var exampleFile string

var (
	long    = strings.TrimRight(longFile, "\n")
	example = strings.TrimRight(exampleFile, "\n")
)

// Options selects the auth scaffold shape.
type Options struct {
	// Dir is the project root to write into.
	Dir string

	// ModulePath is the go.mod module path.
	ModulePath string

	// Dialect is the SQL dialect for the generated repository and migrations:
	// sqlite or postgres.
	Dialect string

	// HasDatabase reports whether the app has a database provider. Session and
	// basic guards require one; the file guard can run without a database
	// (using the file session store).
	HasDatabase bool

	// Guard selects session (default), basic, or file authentication.
	Guard string

	// RBAC generates managed RBAC: neutral authz_rules migration, the
	// auth/rbac/provider wiring, RBAC Option A Authorizer examples, and the
	// app rbac management CLI.
	RBAC bool

	// Init marks scaffolding that is part of a fresh `hex init` run, where the
	// core files are being rendered in the same pass.
	Init bool

	// HtpasswdUser is the initial username written to config/users.htpasswd in
	// file guard mode. Defaults to "admin".
	HtpasswdUser string

	// Generator carries --dry-run/--force.
	Generator generator.Options
}

// Result reports the actions taken plus the generated htpasswd credential when
// file mode created a new file.
type Result struct {
	Actions          []generator.Action
	HtpasswdUser     string
	HtpasswdPassword string
	HtpasswdCreated  bool
}

// New builds the `hex make auth` command.
func New(app *hex.App) *cobra.Command {
	var (
		guard   string
		rbac    bool
		dialect string
		flags   generator.Flags
	)

	cmd := &cobra.Command{
		Use:     "auth",
		Short:   "Add session/basic/file authentication, a safe User model, and user CLI",
		Long:    long,
		Example: example,
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			root, modulePath, err := generator.ProjectRoot()
			if err != nil {
				return err
			}

			detectedDialect, hasDB, err := detectProject(root)
			if err != nil {
				return err
			}

			if strings.TrimSpace(dialect) != "" {
				detectedDialect = strings.ToLower(strings.TrimSpace(dialect))
			}

			genOpts, err := flags.Options()
			if err != nil {
				return err
			}

			svc, err := generator.Resolve(app)
			if err != nil {
				return err
			}

			result, err := Generate(cmd.Context(), svc, Options{
				Dir:         root,
				ModulePath:  modulePath,
				Dialect:     detectedDialect,
				HasDatabase: hasDB,
				Guard:       guard,
				RBAC:        rbac,
				Generator:   genOpts,
			})
			if err != nil {
				return err
			}

			if err := generator.Report(cmd.OutOrStdout(), result.Actions, genOpts.DryRun, flags.Format); err != nil {
				return err
			}

			if flags.Format != "json" && !genOpts.DryRun {
				PrintHtpasswdNotice(cmd.OutOrStdout(), result)
			}

			return nil
		},
	}

	cmd.Flags().StringVar(&guard, "guard", "session", "auth guard: session, basic, or file")
	cmd.Flags().BoolVar(&rbac, "rbac", false, "add managed RBAC (authz_rules migration, rbac provider, Authorizer helpers, rbac CLI)")
	cmd.Flags().StringVar(&dialect, "dialect", "", "SQL dialect override: sqlite or postgres (default: read from app config)")
	generator.AddFlags(cmd, &flags)

	return cmd
}

// PrintHtpasswdNotice prints the one-time initial htpasswd credential when a
// new file was created. The password is never printed for dry-runs or when an
// existing file was kept.
func PrintHtpasswdNotice(w io.Writer, result Result) {
	if !result.HtpasswdCreated || result.HtpasswdUser == "" || result.HtpasswdPassword == "" {
		return
	}

	_, _ = fmt.Fprintf(w, "wrote config/users.htpasswd for user %q with generated password: %s (store it now)\n", result.HtpasswdUser, result.HtpasswdPassword)
}

func detectProject(root string) (dialect string, hasDB bool, err error) {
	dialect = "sqlite"

	if data, readErr := os.ReadFile(filepath.Join(root, "config", "database.toml")); readErr == nil { //nolint:gosec // G304: path is inside the project being scaffolded
		if driver := parseTOMLString(data, "driver"); driver != "" {
			switch driver {
			case "sqlite", "sqlite3":
				return "sqlite", true, nil
			case "postgres", "postgresql", "pgx":
				return "postgres", true, nil
			}
		}
	} else if !errors.Is(readErr, os.ErrNotExist) {
		return "", false, fmt.Errorf("read config/database.toml: %w", readErr)
	}

	if data, readErr := os.ReadFile(filepath.Join(root, "app", "boot.go")); readErr == nil { //nolint:gosec // G304: path is inside the project being scaffolded
		if strings.Contains(string(data), "provider.Database()") {
			return dialect, true, nil
		}
	}

	return dialect, false, nil
}

func parseTOMLString(data []byte, key string) string {
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "#") {
			continue
		}

		name, value, ok := strings.Cut(line, "=")
		if !ok || strings.TrimSpace(name) != key {
			continue
		}

		value = strings.TrimSpace(value)
		if rest, _, ok := strings.Cut(value, "#"); ok {
			value = strings.TrimSpace(rest)
		}

		return strings.Trim(value, `"`)
	}

	return ""
}

func normalizeGuard(guard string) (string, error) {
	guard = strings.ToLower(strings.TrimSpace(guard))
	if guard == "" {
		guard = "session"
	}

	switch guard {
	case "session", "basic", "file":
		return guard, nil
	default:
		return "", fmt.Errorf("unsupported --guard %q (want session, basic, or file)", guard)
	}
}

func generateFilePassword() (string, error) {
	buf := make([]byte, 18)

	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("generate initial htpasswd password: %w", err)
	}

	return base64.RawURLEncoding.EncodeToString(buf), nil
}

// nextMigrationVersion returns a unique 14-digit migration version at or after
// now, skipping versions already used under root/database/migrations.
func nextMigrationVersion(root string, bump time.Duration) string {
	dir := filepath.Join(root, "database", "migrations")
	ts := time.Now().UTC().Add(bump)

	for {
		candidate := ts.Format("20060102150405")
		if !migrationVersionTaken(dir, candidate) {
			return candidate
		}

		ts = ts.Add(time.Second)
	}
}

func migrationVersionTaken(dir, version string) bool {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false
	}

	prefix := version + "_"
	for _, entry := range entries {
		if !entry.IsDir() && strings.HasPrefix(entry.Name(), prefix) {
			return true
		}
	}

	return false
}

func migrationExists(root, name string) bool {
	dir := filepath.Join(root, "database", "migrations")
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false
	}

	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}

		if strings.HasSuffix(entry.Name(), "_"+name+".up.sql") || strings.HasSuffix(entry.Name(), "_"+name+".down.sql") {
			return true
		}
	}

	return false
}

func hashPassword(password string) (string, error) {
	return hash.HashPassword(password)
}

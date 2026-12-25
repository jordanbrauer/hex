package init_test

import (
	"bytes"
	"context"
	"go/format"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/jordanbrauer/hex/build"
	"github.com/jordanbrauer/hex/hextest"

	initcmd "github.com/jordanbrauer/hex/cmd/hex/app/command/init"
	makeseeder "github.com/jordanbrauer/hex/cmd/hex/app/command/make/seeder"
	"github.com/jordanbrauer/hex/cmd/hex/app/provider"
)

// runInit executes the real `hex init` command in a fresh temp directory
// and returns the scaffolded project's directory. The generator provider is
// the CLI's own, so the command resolves the real Service from the
// container exactly as it does in production.
func runInit(t *testing.T, args ...string) string {
	t.Helper()

	dir := t.TempDir()
	t.Chdir(dir)

	app := hextest.NewApp(t, provider.Generator())

	cmd := initcmd.New(app)
	cmd.SetOut(io.Discard)
	cmd.SetErr(io.Discard)
	cmd.SilenceErrors = true
	cmd.SilenceUsage = true
	cmd.SetArgs(args)

	if err := cmd.ExecuteContext(context.Background()); err != nil {
		t.Fatalf("hex init %v: %v", args, err)
	}

	return filepath.Join(dir, "example")
}

// mustRead returns path's contents, failing the test when it is absent.
func mustRead(t *testing.T, path string) string {
	t.Helper()

	data, err := os.ReadFile(path) //nolint:gosec // G304: path is built by the test itself (scratch dir or checked-in fixture)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}

	return string(data)
}

// TestInit_authDryRunAndFlagValidation proves --auth participates in dry-run
// without writing files, and invalid flag combinations fail before scaffold.
func TestInit_authDryRunAndFlagValidation(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)

	app := hextest.NewApp(t, provider.Generator())
	cmd := initcmd.New(app)
	var out strings.Builder
	cmd.SetOut(&out)
	cmd.SetErr(io.Discard)
	cmd.SilenceErrors = true
	cmd.SilenceUsage = true
	cmd.SetArgs([]string{"example", "--yes", "--module", "example.com/demo", "--auth", "--rbac", "--dry-run"})

	if err := cmd.ExecuteContext(context.Background()); err != nil {
		t.Fatalf("dry-run init --auth: %v", err)
	}

	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 0 {
		t.Fatalf("dry-run wrote files: entries=%v err=%v", entries, err)
	}

	if strings.Contains(out.String(), "generated password") {
		t.Errorf("dry-run printed a file-mode password:\n%s", out.String())
	}

	if !strings.Contains(out.String(), "domain/user/user.go") || !strings.Contains(out.String(), "config/auth.toml") ||
		!strings.Contains(out.String(), "app/provider/rbac.go") || !strings.Contains(out.String(), "app/command/rbac/root.go") {
		t.Errorf("dry-run report missing auth/RBAC paths:\n%s", out.String())
	}

	for name, args := range map[string][]string{
		"roles flag removed":      {"example", "--yes", "--roles", "--dry-run"},
		"rbac without auth":       {"example", "--yes", "--rbac", "--dry-run"},
		"rbac without database":   {"example", "--yes", "--auth", "--rbac", "--db", "none", "--dry-run"},
		"guard without auth":      {"example", "--yes", "--guard", "basic", "--dry-run"},
		"session auth without db": {"example", "--yes", "--auth", "--db", "none", "--dry-run"},
	} {
		t.Run(name, func(t *testing.T) {
			sub := t.TempDir()
			t.Chdir(sub)
			cmd := initcmd.New(hextest.NewApp(t, provider.Generator()))
			cmd.SetOut(io.Discard)
			cmd.SetErr(io.Discard)
			cmd.SilenceErrors = true
			cmd.SilenceUsage = true
			cmd.SetArgs(args)

			if err := cmd.ExecuteContext(context.Background()); err == nil {
				t.Fatalf("init %v succeeded, want validation error", args)
			}
		})
	}
}

// answerReader returns one prompt answer per Read call so huh's accessible
// scanner consumes exactly one line per field instead of buffering ahead.
type answerReader struct {
	lines []string
}

func (r *answerReader) Read(p []byte) (int, error) {
	if len(r.lines) == 0 {
		return 0, io.EOF
	}

	line := r.lines[0] + "\n"
	r.lines = r.lines[1:]

	return copy(p, line), nil
}

// TestInit_binFlagSetsBinaryNameIndependentlyOfDirectory proves --bin names the
// compiled binary but leaves the project directory and project name alone.
func TestInit_binFlagSetsBinaryNameIndependentlyOfDirectory(t *testing.T) {
	project := runInit(t, "example", "--yes", "--module", "example.com/demo", "--bin", "mycli")

	if filepath.Base(project) != "example" {
		t.Fatalf("project directory = %s, want example", project)
	}

	root := mustRead(t, filepath.Join(project, "app", "command", "root.go"))
	if !strings.Contains(root, `Name:  "mycli"`) {
		t.Errorf("root.go does not use --bin name:\n%s", root)
	}

	if !strings.Contains(root, `Short: "example"`) {
		t.Errorf("root.go project name changed:\n%s", root)
	}

	for rel, want := range map[string]string{
		"justfile":                 "bin/mycli",
		".goreleaser.yaml":         "binary: mycli",
		"app/provider/database.go": `sqlite.DefaultPath("mycli")`,
		"README.md":                "bin/mycli",
	} {
		if got := mustRead(t, filepath.Join(project, rel)); !strings.Contains(got, want) {
			t.Errorf("%s missing %q:\n%s", rel, want, got)
		}
	}
}

// TestInit_binFlagDefaultsToProjectDirectory proves omitting --bin keeps the
// project directory name as the compiled binary name.
func TestInit_binFlagDefaultsToProjectDirectory(t *testing.T) {
	project := runInit(t, "example", "--yes", "--module", "example.com/demo")

	root := mustRead(t, filepath.Join(project, "app", "command", "root.go"))
	if !strings.Contains(root, `Name:  "example"`) {
		t.Errorf("root.go default binary name is not the project name:\n%s", root)
	}

	if justfile := mustRead(t, filepath.Join(project, "justfile")); !strings.Contains(justfile, "bin/example") {
		t.Errorf("justfile default binary name is not example:\n%s", justfile)
	}
}

// TestInit_binFlagPromptPrecedence proves --bin pre-fills the interactive
// binary-name prompt and that the prompt answer wins over the flag.
func TestInit_binFlagPromptPrecedence(t *testing.T) {
	t.Setenv("TERM", "dumb")

	for name, tc := range map[string]struct {
		binaryAnswer string
		want         string
	}{
		"prompt answer overrides flag": {binaryAnswer: "prompted", want: "prompted"},
		"empty answer keeps flag":      {binaryAnswer: "", want: "flagged"},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			t.Chdir(dir)
			cmd := initcmd.New(hextest.NewApp(t, provider.Generator()))
			cmd.SetOut(io.Discard)
			cmd.SetErr(io.Discard)
			cmd.SilenceErrors = true
			cmd.SilenceUsage = true
			cmd.SetIn(&answerReader{lines: []string{
				"example.com/demo",
				tc.binaryAnswer,
				"1", // database dialect: sqlite
				"0", // framework components: none
				"1", // auth guard: session
				"1", // frontend styling: tailwind
				"1", // frontend interactivity: alpine-htmx
				"1", // frontend templating: gohtml
				"1", // frontend testing: vitest
				"0", // developer tooling: none
			}})
			cmd.SetArgs([]string{"example", "--module", "example.com/demo", "--bin", "flagged"})

			if err := cmd.ExecuteContext(context.Background()); err != nil {
				t.Fatalf("interactive init: %v", err)
			}

			root := mustRead(t, filepath.Join(dir, "example", "app", "command", "root.go"))
			if !strings.Contains(root, `Name:  "`+tc.want+`"`) {
				t.Errorf("root.go binary name = want %q:\n%s", tc.want, root)
			}
		})
	}
}

// TestInit_helpDocumentsBinFlag proves the command help advertises --bin.
func TestInit_helpDocumentsBinFlag(t *testing.T) {
	app := hextest.NewApp(t, provider.Generator())
	cmd := initcmd.New(app)
	var out strings.Builder
	cmd.SetOut(&out)
	cmd.SetErr(io.Discard)
	cmd.SilenceErrors = true
	cmd.SilenceUsage = true
	cmd.SetArgs([]string{"--help"})

	if err := cmd.ExecuteContext(context.Background()); err != nil {
		t.Fatalf("init --help: %v", err)
	}

	if !strings.Contains(out.String(), "--bin") {
		t.Errorf("init help missing --bin:\n%s", out.String())
	}
}

// TestInit_helpDocumentsReplFlag proves the command help advertises --repl
// and the opt-out.
func TestInit_helpDocumentsReplFlag(t *testing.T) {
	app := hextest.NewApp(t, provider.Generator())
	cmd := initcmd.New(app)
	var out strings.Builder
	cmd.SetOut(&out)
	cmd.SetErr(io.Discard)
	cmd.SilenceErrors = true
	cmd.SilenceUsage = true
	cmd.SetArgs([]string{"--help"})

	if err := cmd.ExecuteContext(context.Background()); err != nil {
		t.Fatalf("init --help: %v", err)
	}

	for _, want := range []string{"--repl", "--repl=false"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("init help missing %q:\n%s", want, out.String())
		}
	}
}

// TestInit_ldflagsTargetHexBuildMetadata proves the scaffold's justfile and
// goreleaser config stamp build metadata on the hex/build package path the
// framework reads, and that the generated app/build wrapper declares no
// inert ldflags variables of its own.
func TestInit_ldflagsTargetHexBuildMetadata(t *testing.T) {
	project := runInit(t, "example", "--yes", "--module", "example.com/demo")

	justfile := mustRead(t, filepath.Join(project, "justfile"))
	goreleaser := mustRead(t, filepath.Join(project, ".goreleaser.yaml"))

	for _, variable := range []string{"version", "commit", "branch", "date"} {
		target := "-X github.com/jordanbrauer/hex/build." + variable + "="

		if !strings.Contains(justfile, target) {
			t.Errorf("justfile missing ldflags target %q:\n%s", target, justfile)
		}

		if !strings.Contains(goreleaser, target) {
			t.Errorf(".goreleaser.yaml missing ldflags target %q:\n%s", target, goreleaser)
		}
	}

	if !strings.Contains(justfile, "BRANCH=$(git rev-parse --abbrev-ref HEAD") ||
		!strings.Contains(justfile, "github.com/jordanbrauer/hex/build.branch=$BRANCH") {
		t.Errorf("justfile does not derive and stamp the branch for ldflags:\n%s", justfile)
	}

	for name, content := range map[string]string{"justfile": justfile, ".goreleaser.yaml": goreleaser} {
		if strings.Contains(content, "/app/build.") {
			t.Errorf("%s still targets inert app/build ldflags variables:\n%s", name, content)
		}
	}

	wrapper := mustRead(t, filepath.Join(project, "app", "build", "build.go"))
	if strings.Contains(wrapper, "/app/build.") {
		t.Errorf("app/build/build.go still documents inert ldflags targets:\n%s", wrapper)
	}
}

// TestInit_justBuildReportsStampedMetadata proves a fresh scaffold's just
// build recipe injects version, commit, branch, and date into the variables
// hex/build reads. Git state lives in a temp repo and date is stubbed so the
// test does not depend on the enclosing checkout.
func TestInit_justBuildReportsStampedMetadata(t *testing.T) {
	project := runInit(t, "example", "--yes", "--module", "example.com/demo")
	env := buildGeneratedApp(t, project)
	env, _, _ = isolateGeneratedRuntimeEnv(t, env, "example")

	if err := os.Remove(filepath.Join(project, "example")); err != nil {
		t.Fatalf("remove test binary: %v", err)
	}

	mustOutput(t, project, env, "git", "init", "-q")
	mustOutput(t, project, env, "git", "checkout", "-q", "-b", "release-test")
	mustOutput(t, project, env, "git", "add", "-A")
	mustOutput(t, project, env, "git", "-c", "user.name=Hex Tests", "-c", "user.email=hex@example.invalid",
		"commit", "-q", "-m", "scaffold")
	mustOutput(t, project, env, "git", "tag", "v1.2.3")

	commit := strings.TrimSpace(string(mustOutput(t, project, env, "git", "rev-parse", "HEAD")))

	stubDir := t.TempDir()
	dateStub := filepath.Join(stubDir, "date")
	if err := os.WriteFile(dateStub, []byte("#!/bin/sh\nprintf '%s\\n' '2026-12-08T00:00:00Z'\n"), 0o755); err != nil { //nolint:gosec // G302: test stub must be executable
		t.Fatalf("write date stub: %v", err)
	}

	env = setEnvValue(env, "PATH", stubDir+string(os.PathListSeparator)+os.Getenv("PATH"))

	script := justRecipeBody(t, mustRead(t, filepath.Join(project, "justfile")), "build")
	mustOutput(t, project, env, "bash", "-c", script)

	versionOutput := string(mustOutput(t, project, env, "./bin/example", "version", "--long"))
	for _, want := range []string{
		"version:  v1.2.3\n",
		"commit:   " + commit + "\n",
		"branch:   release-test\n",
		"built:    2026-12-08T00:00:00Z\n",
	} {
		if !strings.Contains(versionOutput, want) {
			t.Errorf("version --long missing %q:\n%s", want, versionOutput)
		}
	}

	if strings.Contains(versionOutput, "mode:     debug") {
		t.Errorf("version --long reports debug mode after ldflags build:\n%s", versionOutput)
	}
}

// justRecipeBody returns the indented body of a recipe in justfile so tests can
// execute it without requiring the just binary.
func justRecipeBody(t *testing.T, justfile, recipe string) string {
	t.Helper()

	lines := strings.Split(justfile, "\n")
	for i, line := range lines {
		if line != recipe+":" {
			continue
		}

		var body []string

		for _, bodyLine := range lines[i+1:] {
			if !strings.HasPrefix(bodyLine, "    ") {
				break
			}

			body = append(body, strings.TrimPrefix(bodyLine, "    "))
		}

		if len(body) == 0 {
			t.Fatalf("justfile recipe %q has no body", recipe)
		}

		return strings.Join(body, "\n")
	}

	t.Fatalf("justfile has no %q recipe", recipe)

	return ""
}

// TestInit_goModRequiresBinaryHexVersion proves the scaffolded go.mod
// requires the hex version this binary was built with, so a project
// generated by a release tracks that release.
func TestInit_goModRequiresBinaryHexVersion(t *testing.T) {
	project := runInit(t, "example", "--yes", "--module", "example.com/demo")

	gomod := mustRead(t, filepath.Join(project, "go.mod"))

	wantVersion := "v" + strings.TrimPrefix(build.Version(), "v")
	wantLine := "github.com/jordanbrauer/hex " + wantVersion

	if !strings.Contains(gomod, wantLine) {
		t.Errorf("go.mod missing %q:\n%s", wantLine, gomod)
	}
}

// TestInit_goModHexVersionHasSingleVPrefix proves the go.mod require
// directive is v-prefixed exactly once for whatever version this binary
// was built with. A `go test` build always reports the unprefixed "dev"
// placeholder, so only the add-prefix branch is reachable here; the
// already-prefixed branch is covered by the TrimPrefix-derived expectation
// in TestInit_goModRequiresBinaryHexVersion.
func TestInit_goModHexVersionHasSingleVPrefix(t *testing.T) {
	project := runInit(t, "example", "--yes", "--module", "example.com/demo")

	gomod := mustRead(t, filepath.Join(project, "go.mod"))

	var version string

	for _, line := range strings.Split(gomod, "\n") {
		if rest, ok := strings.CutPrefix(strings.TrimSpace(line), "github.com/jordanbrauer/hex "); ok {
			version = strings.TrimSpace(rest)
		}
	}

	if version == "" {
		t.Fatalf("go.mod has no hex require directive:\n%s", gomod)
	}

	if !strings.HasPrefix(version, "v") {
		t.Errorf("hex version %q has no leading v", version)
	}

	if strings.HasPrefix(version, "vv") {
		t.Errorf("hex version %q has a doubled v prefix", version)
	}
}

// TestInit_providerLuaFileHasPackageDocumentation proves the scaffolded
// app/provider/lua.go carries the package doc comment that every hex
// package is expected to have.
func TestInit_providerLuaFileHasPackageDocumentation(t *testing.T) {
	project := runInit(t, "example", "--yes")

	src := mustRead(t, filepath.Join(project, "app", "provider", "lua.go"))

	want := "// Package provider defines the application-specific Hex service providers."
	if !strings.Contains(src, want) {
		t.Errorf("app/provider/lua.go missing package documentation %q:\n%s", want, src)
	}
}

// TestInit_webProviderPointsRoutesAtRoutesFile proves a --web scaffold has
// one route story: app/provider/web.go configures the server only and points
// at app/provider/routes.go, which owns registration above the // hex:routes
// marker that `hex make controller` writes to.
func TestInit_webProviderPointsRoutesAtRoutesFile(t *testing.T) {
	project := runInit(t, "example", "--yes", "--web")

	web := mustRead(t, filepath.Join(project, "app", "provider", "web.go"))

	for _, absent := range []string{"TODO: register routes", "Configure:"} {
		if strings.Contains(web, absent) {
			t.Errorf("app/provider/web.go should not carry its own route story, found %q:\n%s", absent, web)
		}
	}

	for _, want := range []string{"app/provider/routes.go", "hex:routes"} {
		if !strings.Contains(web, want) {
			t.Errorf("app/provider/web.go should point at %q:\n%s", want, web)
		}
	}

	routes := mustRead(t, filepath.Join(project, "app", "provider", "routes.go"))

	// The marker must be a bare line: a mention in prose does not count,
	// and hex make controller will not find it.
	found := false

	for _, line := range strings.Split(routes, "\n") {
		if strings.TrimSpace(line) == "// hex:routes" {
			found = true

			break
		}
	}

	if !found {
		t.Errorf("app/provider/routes.go must keep a bare // hex:routes marker line:\n%s", routes)
	}
}

// TestInit_agentsMdReflectsChosenComponents proves the AGENTS.md a project
// gets only advertises the generators and markers its chosen components
// actually provide, while always mentioning the always-available ones.
func TestInit_agentsMdReflectsChosenComponents(t *testing.T) {
	t.Run("web and database", func(t *testing.T) {
		project := runInit(t, "example", "--yes", "--web")

		agents := mustRead(t, filepath.Join(project, "AGENTS.md"))

		for _, want := range []string{"make controller", "hex:routes", "make migration", "go run . serve"} {
			if !strings.Contains(agents, want) {
				t.Errorf("web+db AGENTS.md should mention %q:\n%s", want, agents)
			}
		}
	})

	t.Run("no web and no database", func(t *testing.T) {
		project := runInit(t, "example", "--yes", "--db", "none")

		agents := mustRead(t, filepath.Join(project, "AGENTS.md"))

		for _, absent := range []string{"make controller", "hex:routes", "make migration", "go run . serve"} {
			if strings.Contains(agents, absent) {
				t.Errorf("no-web/no-db AGENTS.md should omit %q:\n%s", absent, agents)
			}
		}

		if !strings.Contains(agents, "make provider") {
			t.Error("every AGENTS.md should mention make provider")
		}
	})
}

// TestInit_frontendReadmeDocumentsPNPM proves a scaffolded frontend project
// documents the pnpm install path (corepack-provisioned and pinned in
// package.json) and no longer documents the npm commands it replaced. A
// frontend-less project should not mention pnpm at all.
func TestInit_frontendReadmeDocumentsPNPM(t *testing.T) {
	t.Run("frontend", func(t *testing.T) {
		project := runInit(t, "example", "--yes", "--web", "--frontend", "ts")

		readme := mustRead(t, filepath.Join(project, "README.md"))
		for _, want := range []string{"pnpm install", "pnpm-lock.yaml", "corepack"} {
			if !strings.Contains(readme, want) {
				t.Errorf("frontend README should mention %q:\n%s", want, readme)
			}
		}

		for _, line := range strings.Split(readme, "\n") {
			if strings.HasPrefix(strings.TrimSpace(line), "npm ") {
				t.Errorf("frontend README should not document npm commands: %q", line)
			}
		}

		pkg := mustRead(t, filepath.Join(project, "web", "package.json"))
		if !strings.Contains(pkg, `"packageManager": "pnpm@9.15.0"`) {
			t.Errorf("web/package.json should pin pnpm via packageManager:\n%s", pkg)
		}
	})

	t.Run("no frontend", func(t *testing.T) {
		project := runInit(t, "example", "--yes", "--web")

		if readme := mustRead(t, filepath.Join(project, "README.md")); strings.Contains(readme, "pnpm") {
			t.Errorf("no-frontend README should not mention pnpm:\n%s", readme)
		}
	})
}

// TestInit_sqliteDefaultsToPerUserStatePath proves a default scaffold no longer
// creates repo-local data/ or points database.dsn at it: the generated provider
// leaves dsn empty and resolves it through sqlite.DefaultPath at Boot.
func TestInit_sqliteDefaultsToPerUserStatePath(t *testing.T) {
	project := runInit(t, "example", "--yes", "--module", "example.com/demo")

	if _, err := os.Stat(filepath.Join(project, "data")); err == nil {
		t.Error("sqlite scaffold should not create a repo-local data/ directory")
	}

	gitignore := mustRead(t, filepath.Join(project, ".gitignore"))
	for _, unwanted := range []string{"/data/*", "!/data/.gitkeep"} {
		if strings.Contains(gitignore, unwanted) {
			t.Errorf(".gitignore still contains %q:\n%s", unwanted, gitignore)
		}
	}

	databaseToml := mustRead(t, filepath.Join(project, "config", "database.toml"))
	for _, want := range []string{"driver = \"sqlite\"", `dsn    = ""`} {
		if !strings.Contains(databaseToml, want) {
			t.Errorf("config/database.toml missing %q:\n%s", want, databaseToml)
		}
	}

	if strings.Contains(databaseToml, "./data/") {
		t.Errorf("config/database.toml still defaulting to ./data/:\n%s", databaseToml)
	}

	providerGo := mustRead(t, filepath.Join(project, "app", "provider", "database.go"))
	for _, want := range []string{"DefaultDSN:", `sqlite.DefaultPath("example")`} {
		if !strings.Contains(providerGo, want) {
			t.Errorf("app/provider/database.go missing %q:\n%s", want, providerGo)
		}
	}
}

// TestInit_nonSqliteScaffoldHasNoDataDirectory proves the postgres and none
// scaffolds also create no repo-local data directory.
func TestInit_nonSqliteScaffoldHasNoDataDirectory(t *testing.T) {
	for _, dialect := range []string{"postgres", "none"} {
		t.Run(dialect, func(t *testing.T) {
			project := runInit(t, "example", "--yes", "--db", dialect)

			if _, err := os.Stat(filepath.Join(project, "data")); err == nil {
				t.Errorf("--db %s scaffold should not create data/", dialect)
			}
		})
	}
}

// TestInit_nonSqliteDatabaseDialectsKeepTheirPaths proves --db postgres keeps
// its server DSN without a runtime resolver and --db none omits the database
// provider entirely.
func TestInit_nonSqliteDatabaseDialectsKeepTheirPaths(t *testing.T) {
	postgres := runInit(t, "example", "--yes", "--db", "postgres")

	postgresToml := mustRead(t, filepath.Join(postgres, "config", "database.toml"))
	if !strings.Contains(postgresToml, "postgres://localhost:5432/example?sslmode=disable") {
		t.Errorf("postgres config/database.toml lost its DSN:\n%s", postgresToml)
	}

	postgresProvider := mustRead(t, filepath.Join(postgres, "app", "provider", "database.go"))
	if strings.Contains(postgresProvider, "DefaultDSN") {
		t.Errorf("postgres provider should not resolve a per-user DSN:\n%s", postgresProvider)
	}

	none := runInit(t, "example", "--yes", "--db", "none")

	for _, rel := range []string{"app/provider/database.go", "config/database.toml"} {
		if _, err := os.Stat(filepath.Join(none, rel)); !os.IsNotExist(err) {
			t.Errorf("--db none scaffold should omit %s, stat err = %v", rel, err)
		}
	}
}

// TestInit_mainShutsTheKernelDownOnExit proves the scaffolded entrypoint
// returns an exit code from run() and defers Shutdown inside it. A deferred
// Shutdown in main followed by os.Exit never runs, so provider cleanup would be
// skipped on every command.
func TestInit_mainShutsTheKernelDownOnExit(t *testing.T) {
	project := runInit(t, "example", "--yes")

	src := mustRead(t, filepath.Join(project, "main.go"))

	for _, want := range []string{
		"func main() {\n\tos.Exit(run())\n}",
		"defer func() {",
		"kernel.Shutdown(ctx)",
		"return command.Execute(kernel)",
	} {
		if !strings.Contains(src, want) {
			t.Errorf("main.go missing %q:\n%s", want, src)
		}
	}

	for _, unwanted := range []string{"defer kernel.Shutdown(ctx)", "os.Exit(command.Execute(kernel))"} {
		if strings.Contains(src, unwanted) {
			t.Errorf("main.go still has the exit path that skips Shutdown (%q):\n%s", unwanted, src)
		}
	}
}

// TestInit_frontendCollocatesItsWebSourceTree proves the scaffold keeps one web
// source tree: views, resources, public, and the package/build config all live
// under web/, and no root resources/ or public/ output directory exists.
func TestInit_frontendCollocatesItsWebSourceTree(t *testing.T) {
	project := runInit(t, "example", "--yes", "--web", "--frontend", "ts")

	for _, rel := range []string{
		"web/package.json",
		"web/biome.json",
		"web/vitest.config.js",
		"web/tsconfig.json",
		"web/vite.config.js",
		"web/resources/css/app.css",
		"web/resources/js/app.ts",
		"web/views/views.go",
		"web/views/layouts/main.gotmpl",
		"web/views/pages/home.gotmpl",
		"web/public/.gitkeep",
		"config/disk.toml",
		"app/provider/disk.go",
		"app/provider/frontend.go",
	} {
		if _, err := os.Stat(filepath.Join(project, rel)); err != nil {
			t.Errorf("scaffold missing %s: %v", rel, err)
		}
	}

	for _, stale := range []string{"resources", "public", "package.json", "vite.config.js", "tsconfig.json"} {
		if _, err := os.Stat(filepath.Join(project, stale)); err == nil {
			t.Errorf("%s must not exist at the project root; the frontend lives under web/", stale)
		}
	}

	// The Vite build writes dist/web, and the project never serves web/public
	// as build output: it is hand-authored source mounted at /.
	vite := mustRead(t, filepath.Join(project, "web", "vite.config.js"))
	for _, want := range []string{`outDir: "../dist/web"`, "publicDir: false"} {
		if !strings.Contains(vite, want) {
			t.Errorf("web/vite.config.js missing %q:\n%s", want, vite)
		}
	}

	web := mustRead(t, filepath.Join(project, "app", "provider", "web.go"))
	for _, want := range []string{"AssetsFrom: assetsFromDisk,", "Configure:  publicFiles,"} {
		if !strings.Contains(web, want) {
			t.Errorf("app/provider/web.go missing %q:\n%s", want, web)
		}
	}

	frontend := mustRead(t, filepath.Join(project, "app", "provider", "frontend.go"))
	for _, want := range []string{`container.Make[disk.Disk](app, "disk.web")`, `os.DirFS("web/public")`} {
		if !strings.Contains(frontend, want) {
			t.Errorf("app/provider/frontend.go missing %q:\n%s", want, frontend)
		}
	}

	if strings.Contains(web, `os.DirFS("public")`) || strings.Contains(frontend, `os.DirFS("public")`) || strings.Contains(frontend, "PublicDir") {
		t.Error("generated wiring still reads a root public/ directory or PublicDir")
	}

	views := mustRead(t, filepath.Join(project, "web", "views", "views.go"))
	if !strings.Contains(views, "//go:embed all:*") {
		t.Errorf("web/views/views.go must embed all files at any depth:\n%s", views)
	}

	if strings.Contains(views, "//go:embed layouts pages") {
		t.Errorf("web/views/views.go still only embeds layouts and pages:\n%s", views)
	}
}

// TestInit_jadeOptionScaffoldsPugViews proves --templating jade swaps the
// starter templates for Pug files and wires the FS-aware jade preprocessors
// into the generated view provider, while keeping gohtml as the default.
func TestInit_jadeOptionScaffoldsPugViews(t *testing.T) {
	project := runInit(t, "example", "--yes", "--web", "--frontend", "ts", "--templating", "jade")

	for _, rel := range []string{
		"web/views/layouts/main.pug",
		"web/views/pages/home.pug",
		"web/views/partials/greeting.pug",
		"web/views/views.go",
	} {
		if _, err := os.Stat(filepath.Join(project, rel)); err != nil {
			t.Errorf("jade scaffold missing %s: %v", rel, err)
		}
	}

	for _, rel := range []string{
		"web/views/layouts/main.gotmpl",
		"web/views/pages/home.gotmpl",
	} {
		if _, err := os.Stat(filepath.Join(project, rel)); err == nil {
			t.Errorf("jade scaffold must not emit %s", rel)
		}
	}

	provider := mustRead(t, filepath.Join(project, "app", "provider", "view.go"))
	for _, want := range []string{
		"jade.New(views.Files)",
		`view.WithPreprocessor(".pug", compiler.Preprocess)`,
		`view.WithPreprocessor(".jade", compiler.Preprocess)`,
	} {
		if !strings.Contains(provider, want) {
			t.Errorf("app/provider/view.go missing %q:\n%s", want, provider)
		}
	}

	controller := mustRead(t, filepath.Join(project, "app", "controller", "home.go"))
	for _, want := range []string{"web/views/pages/home.pug", "web/views/partials/greeting.pug"} {
		if !strings.Contains(controller, want) {
			t.Errorf("app/controller/home.go missing %q:\n%s", want, controller)
		}
	}

	layout := mustRead(t, filepath.Join(project, "web", "views", "layouts", "main.pug"))
	for _, want := range []string{`asset("css/app.css")`, `asset("js/app.js")`, `block content`} {
		if !strings.Contains(layout, want) {
			t.Errorf("web/views/layouts/main.pug missing %q:\n%s", want, layout)
		}
	}
}

func TestInit_authFrontendEmitsCSRFMetaFormsAndHelpers(t *testing.T) {
	for _, tc := range []struct {
		name   string
		flags  []string
		home   string
		layout string
		helper string
		field  string
		meta   string
	}{
		{
			name:   "gotmpl ts",
			flags:  []string{"--auth", "--frontend", "ts"},
			home:   "web/views/pages/home.gotmpl",
			layout: "web/views/layouts/main.gotmpl",
			helper: "web/resources/js/csrf.ts",
			field:  "{{ csrfField }}",
			meta:   `<meta name="csrf-token" content="{{ csrfToken }}">`,
		},
		{
			name:   "pug js",
			flags:  []string{"--auth", "--frontend", "js", "--templating", "jade"},
			home:   "web/views/pages/home.pug",
			layout: "web/views/layouts/main.pug",
			helper: "web/resources/js/csrf.js",
			field:  "!= csrfField()",
			meta:   `meta(name="csrf-token" content=csrfToken())`,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			args := append([]string{"example", "--yes", "--module", "example.com/demo"}, tc.flags...)
			project := runInit(t, args...)

			layout := mustRead(t, filepath.Join(project, tc.layout))
			if !strings.Contains(layout, tc.meta) {
				t.Errorf("%s missing CSRF meta %q:\n%s", tc.layout, tc.meta, layout)
			}

			home := mustRead(t, filepath.Join(project, tc.home))
			for _, want := range []string{`action="/login"`, `action="/logout"`, `name="identifier"`, `name="password"`, "hex:auth-forms"} {
				if !strings.Contains(home, want) {
					t.Errorf("%s missing %q:\n%s", tc.home, want, home)
				}
			}

			if got := strings.Count(home, tc.field); got != 2 {
				t.Errorf("%s csrf field count = %d, want 2:\n%s", tc.home, got, home)
			}

			helper := mustRead(t, filepath.Join(project, tc.helper))
			for _, want := range []string{"X-CSRF-Token", "X-XSRF-TOKEN", "__Host-XSRF-TOKEN", "htmx:configRequest", "csrfFetch"} {
				if !strings.Contains(helper, want) {
					t.Errorf("%s missing %q:\n%s", tc.helper, want, helper)
				}
			}
		})
	}
}

func TestInit_noAuthFrontendCSRFWiringIsInert(t *testing.T) {
	project := runInit(t, "example", "--yes", "--module", "example.com/demo", "--web", "--frontend", "ts")

	layout := mustRead(t, filepath.Join(project, "web", "views", "layouts", "main.gotmpl"))
	if !strings.Contains(layout, `<meta name="csrf-token" content="{{ csrfToken }}">`) {
		t.Errorf("layout missing inert CSRF meta:\n%s", layout)
	}

	home := mustRead(t, filepath.Join(project, "web", "views", "pages", "home.gotmpl"))
	for _, unwanted := range []string{`action="/login"`, `action="/logout"`, `name="_csrf"`} {
		if strings.Contains(home, unwanted) {
			t.Errorf("no-auth home unexpectedly contains %q:\n%s", unwanted, home)
		}
	}

	if !strings.Contains(home, "hex:auth-forms") {
		t.Errorf("no-auth home lost the auth-forms marker:\n%s", home)
	}

	for _, rel := range []string{
		"web/resources/js/csrf.ts",
		"web/resources/js/app.ts",
	} {
		if _, err := os.Stat(filepath.Join(project, rel)); err != nil {
			t.Errorf("no-auth frontend missing %s: %v", rel, err)
		}
	}

	helper := mustRead(t, filepath.Join(project, "web", "resources", "js", "csrf.ts"))
	for _, want := range []string{"X-CSRF-Token", "__Host-XSRF-TOKEN", "htmx:configRequest"} {
		if !strings.Contains(helper, want) {
			t.Errorf("csrf.ts missing inert helper piece %q:\n%s", want, helper)
		}
	}

	if _, err := os.Stat(filepath.Join(project, "config", "auth.toml")); !os.IsNotExist(err) {
		t.Errorf("no-auth init generated config/auth.toml (err=%v)", err)
	}
}

func TestInit_rejectsUnsupportedTemplating(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)

	app := hextest.NewApp(t, provider.Generator())
	cmd := initcmd.New(app)
	cmd.SetOut(io.Discard)
	cmd.SetErr(io.Discard)
	cmd.SilenceErrors = true
	cmd.SilenceUsage = true
	cmd.SetArgs([]string{"example", "--yes", "--web", "--frontend", "ts", "--templating", "pug"})

	err := cmd.ExecuteContext(context.Background())
	if err == nil || !strings.Contains(err.Error(), "templating") {
		t.Fatalf("init --templating pug = %v, want unsupported templating error", err)
	}
}

// TestInit_frontendRegistersTheDiskBeforeTheWebProvider proves the frontend's
// boot order: the disk that serves dist/web resolves during the web provider's
// Register, so it must be registered before it, and no registration is
// duplicated.
func TestInit_frontendRegistersTheDiskBeforeTheWebProvider(t *testing.T) {
	project := runInit(t, "example", "--yes", "--web", "--frontend", "ts")

	boot := mustRead(t, filepath.Join(project, "app", "boot.go"))

	diskAt := strings.Index(boot, "provider.Disk(),")
	if diskAt < 0 {
		t.Fatalf("app/boot.go does not register provider.Disk():\n%s", boot)
	}

	if webAt := strings.Index(boot, "provider.Web(),"); diskAt > webAt {
		t.Errorf("provider.Disk() must register before provider.Web():\n%s", boot)
	}

	viewAt := strings.Index(boot, "provider.View(),")
	if viewAt < diskAt {
		t.Errorf("app/boot.go does not register provider.View() after provider.Disk():\n%s", boot)
	}

	for _, registration := range []string{"provider.Disk(),", "provider.View(),"} {
		if got := strings.Count(boot, registration); got != 1 {
			t.Errorf("%q registered %d times, want 1:\n%s", registration, got, boot)
		}
	}

	if !strings.Contains(boot, "// hex:providers") {
		t.Errorf("app/boot.go lost the providers marker:\n%s", boot)
	}
}

// TestInit_frontendTemplatesUseTheAssetContract proves the generated views reach
// assets through asset() under /assets instead of the retired /css, /js and
// /vendor URLs.
func TestInit_frontendTemplatesUseTheAssetContract(t *testing.T) {
	for _, flavour := range []string{"js", "ts"} {
		t.Run(flavour, func(t *testing.T) {
			project := runInit(t, "example", "--yes", "--web", "--frontend", flavour)

			layout := mustRead(t, filepath.Join(project, "web", "views", "layouts", "main.gotmpl"))

			if !strings.Contains(layout, `asset "css/app.css"`) {
				t.Errorf("layout does not reference its stylesheet through asset():\n%s", layout)
			}

			if flavour == "ts" && !strings.Contains(layout, `asset "js/app.js"`) {
				t.Errorf("ts layout does not reference its bundle through asset():\n%s", layout)
			}

			if flavour == "js" && !strings.Contains(layout, `asset "vendor/htmx.min.js"`) {
				t.Errorf("js layout does not reference vendored htmx through asset():\n%s", layout)
			}

			for _, hardcoded := range []string{`href="/css/`, `src="/js/`, `src="/vendor/`} {
				if strings.Contains(layout, hardcoded) {
					t.Errorf("layout hard-codes %q instead of using asset():\n%s", hardcoded, layout)
				}
			}
		})
	}
}

// TestInit_frontendGitignoreIgnoresOnlyGeneratedOutput proves the scaffold's
// .gitignore ignores the generated dist/ tree — the frontend build and
// goreleaser both write there — and tracks the hand-authored web/ sources.
func TestInit_frontendGitignoreIgnoresOnlyGeneratedOutput(t *testing.T) {
	for _, flavour := range []string{"js", "ts"} {
		t.Run(flavour, func(t *testing.T) {
			project := runInit(t, "example", "--yes", "--web", "--frontend", flavour)

			gitignore := mustRead(t, filepath.Join(project, ".gitignore"))
			for _, want := range []string{"/dist/", "node_modules/"} {
				if !strings.Contains(gitignore, want) {
					t.Errorf(".gitignore missing %q:\n%s", want, gitignore)
				}
			}

			for _, unwanted := range []string{"public/", "resources/", "web/"} {
				if strings.Contains(gitignore, unwanted) {
					t.Errorf(".gitignore ignores %q, which is hand-authored source:\n%s", unwanted, gitignore)
				}
			}
		})
	}
}

// TestInit_frontendJustfileBuildsDistWeb proves both flavours' build-fe recipe
// writes dist/web only — the Tailwind CLI and the cpy copies in the no-build
// variant included — and that dev/clean follow the collocated layout.
func TestInit_frontendJustfileBuildsDistWeb(t *testing.T) {
	js := mustRead(t, filepath.Join(runInit(t, "example", "--yes", "--web", "--frontend", "js"), "justfile"))
	for _, want := range []string{
		"rm -rf dist/web",
		"cd web && pnpm exec tailwindcss -i ./resources/css/app.css -o ../dist/web/css/app.css",
		"cd web && pnpm exec cpy 'resources/js/*.js' ../dist/web/js/ --flat",
		"../dist/web/vendor/",
		"[ -d web/node_modules ]",
	} {
		if !strings.Contains(js, want) {
			t.Errorf("js justfile missing %q:\n%s", want, js)
		}
	}

	ts := mustRead(t, filepath.Join(runInit(t, "example", "--yes", "--web", "--frontend", "ts"), "justfile"))
	for _, want := range []string{"cd web && pnpm exec vite build", "cd web && pnpm install", "cd web && pnpm exec biome check ."} {
		if !strings.Contains(ts, want) {
			t.Errorf("ts justfile missing %q:\n%s", want, ts)
		}
	}

	for name, justfile := range map[string]string{"js": js, "ts": ts} {
		if strings.Contains(justfile, "./public/") || strings.Contains(justfile, "public/vendor") {
			t.Errorf("%s justfile still builds into public/", name)
		}

		if !strings.Contains(justfile, "rm -rf bin/ tmp/ dist/") {
			t.Errorf("%s justfile clean does not remove dist/", name)
		}
	}
}

// TestInit_replConfigShipsFennelDefault proves the published repl.toml keeps the
// provider's "fennel" mode, the mode `--mode` help and the REPL docs name as a
// scaffold's default.
func TestInit_replConfigShipsFennelDefault(t *testing.T) {
	project := runInit(t, "example", "--yes")

	repl := mustRead(t, filepath.Join(project, "config", "repl.toml"))
	if !strings.Contains(repl, `mode = "fennel"`) {
		t.Errorf("config/repl.toml does not ship the fennel default:\n%s", repl)
	}
}

// TestInit_registersReplProviderAndMountsCommand proves generated apps use the
// first-class hex/repl/provider lifecycle wiring: provider.Repl() boots last in
// app/boot.go, the command mounts explicitly in app/command/root.go, the old
// luaprovider.ReplCommand wiring is gone, the // hex:repl Go binding seam stays,
// and no app/repl script files are generated.
func TestInit_registersReplProviderAndMountsCommand(t *testing.T) {
	for name, flags := range map[string][]string{
		"minimal": {"--db", "none"},
		"maximal": {"--web", "--frontend", "ts", "--cache", "--cron"},
	} {
		t.Run(name, func(t *testing.T) {
			project := runInit(t, append([]string{"example", "--yes"}, flags...)...)

			assertScaffoldBootReplOrdering(t, project)
			assertScaffoldReplProviderFile(t, project)
			assertScaffoldRootReplWiring(t, project)

			if _, err := os.Stat(filepath.Join(project, "app", "repl")); !os.IsNotExist(err) {
				t.Errorf("scaffold generated app/repl hook scripts or directory (err=%v)", err)
			}
		})
	}
}

func assertScaffoldBootReplOrdering(t *testing.T, project string) {
	t.Helper()

	boot := mustRead(t, filepath.Join(project, "app", "boot.go"))
	for _, want := range []string{"provider.Lua(),", "provider.ReplBindings(),", "provider.Repl(),", "// hex:providers"} {
		if !strings.Contains(boot, want) {
			t.Errorf("app/boot.go missing %q:\n%s", want, boot)
		}
	}

	luaAt := strings.Index(boot, "provider.Lua(),")
	replAt := strings.Index(boot, "provider.Repl(),")
	markerAt := strings.Index(boot, "// hex:providers")
	if luaAt < 0 || replAt < 0 || markerAt < 0 || replAt < luaAt || replAt < markerAt {
		t.Errorf("provider.Repl() must boot after provider.Lua() and generated providers above the marker:\n%s", boot)
	}
}

func assertScaffoldReplProviderFile(t *testing.T, project string) {
	t.Helper()

	replProvider := mustRead(t, filepath.Join(project, "app", "provider", "repl.go"))
	for _, want := range []string{"func Repl() *provider.Provider", "return provider.Repl()"} {
		if !strings.Contains(replProvider, want) {
			t.Errorf("app/provider/repl.go missing %q:\n%s", want, replProvider)
		}
	}

	bindings := mustRead(t, filepath.Join(project, "app", "provider", "repl_bindings.go"))
	if !strings.Contains(bindings, "// hex:repl") {
		t.Errorf("app/provider/repl_bindings.go lost the // hex:repl marker:\n%s", bindings)
	}
}

// TestInit_replFlagOptOut proves --repl=false removes the REPL/run surface:
// root commands + imports, boot registrations, repl provider/bindings files,
// repl config, and the luaprovider config source, while keeping the provider
// marker and the Lua provider.
func TestInit_replFlagOptOut(t *testing.T) {
	project := runInit(t, "example", "--yes", "--repl=false")

	root := mustRead(t, filepath.Join(project, "app", "command", "root.go"))
	for _, absent := range []string{
		`replprovider "github.com/jordanbrauer/hex/repl/provider"`,
		`luaprovider "github.com/jordanbrauer/hex/lua/provider"`,
		"replprovider.Command(",
		"luaprovider.RunCommand(",
	} {
		if strings.Contains(root, absent) {
			t.Errorf("app/command/root.go still contains %q with --repl=false:\n%s", absent, root)
		}
	}

	if !strings.Contains(root, "// hex:commands") {
		t.Errorf("app/command/root.go lost the // hex:commands marker:\n%s", root)
	}

	boot := mustRead(t, filepath.Join(project, "app", "boot.go"))
	for _, absent := range []string{"provider.ReplBindings(", "provider.Repl("} {
		if strings.Contains(boot, absent) {
			t.Errorf("app/boot.go still contains %q with --repl=false:\n%s", absent, boot)
		}
	}

	for _, want := range []string{"provider.Lua(),", "// hex:providers"} {
		if !strings.Contains(boot, want) {
			t.Errorf("app/boot.go missing %q with --repl=false:\n%s", want, boot)
		}
	}

	for _, rel := range []string{
		filepath.Join("app", "provider", "repl.go"),
		filepath.Join("app", "provider", "repl_bindings.go"),
		filepath.Join("config", "repl.toml"),
	} {
		if _, err := os.Stat(filepath.Join(project, rel)); !os.IsNotExist(err) {
			t.Errorf("--repl=false scaffold generated %s (err=%v)", rel, err)
		}
	}

	config := mustRead(t, filepath.Join(project, "app", "provider", "config.go"))
	if strings.Contains(config, "luaprovider") {
		t.Errorf("app/provider/config.go still imports/sources luaprovider with --repl=false:\n%s", config)
	}

	for _, want := range []string{"logprovider.Configs()", "config.Files"} {
		if !strings.Contains(config, want) {
			t.Errorf("app/provider/config.go missing %q:\n%s", want, config)
		}
	}

	for _, rel := range []string{"README.md", "AGENTS.md"} {
		doc := mustRead(t, filepath.Join(project, rel))
		for _, absent := range []string{"repl_bindings.go", "replprovider.Command"} {
			if strings.Contains(doc, absent) {
				t.Errorf("%s still references %q with --repl=false:\n%s", rel, absent, doc)
			}
		}
	}
}

func assertScaffoldRootReplWiring(t *testing.T, project string) {
	t.Helper()

	root := mustRead(t, filepath.Join(project, "app", "command", "root.go"))
	for _, want := range []string{
		`replprovider "github.com/jordanbrauer/hex/repl/provider"`,
		"replprovider.Command(app)",
		"luaprovider.RunCommand(app)",
	} {
		if !strings.Contains(root, want) {
			t.Errorf("app/command/root.go missing %q:\n%s", want, root)
		}
	}

	if strings.Contains(root, "luaprovider.ReplCommand") {
		t.Errorf("app/command/root.go still mounts retired luaprovider.ReplCommand:\n%s", root)
	}
}

// TestInit_generatedAppCompilesAndBoots proves a fresh scaffold builds and its
// command tree boots far enough to serve help and the mounted repl command,
// with the module replace pointing at this checkout so the test stays hermetic.
func TestInit_generatedAppCompilesAndBoots(t *testing.T) {
	project := runInit(t, "example", "--yes", "--module", "example.com/demo")
	env := buildGeneratedApp(t, project)
	env, dbPath, _ := isolateGeneratedRuntimeEnv(t, env, "example")

	helpOutput := mustOutput(t, project, env, "./example", "--help")
	for _, want := range []string{"repl", "run", "seed"} {
		if !strings.Contains(string(helpOutput), want) {
			t.Errorf("generated app help missing %q", want)
		}
	}

	if _, err := os.Stat(dbPath); err != nil {
		t.Errorf("generated app did not create its default SQLite database at %s: %v", dbPath, err)
	}

	if _, err := os.Stat(filepath.Join(project, "data")); err == nil {
		t.Error("generated app created a repo-local data/ directory")
	}

	replCmd := exec.Command("./example", "repl", "--mode", "lua")
	replCmd.Dir = project
	replCmd.Env = env
	replCmd.Stdin = strings.NewReader(`print("generated-boot-ok")` + "\nexit\n")
	output, err := replCmd.CombinedOutput()
	if err != nil {
		t.Fatalf("generated app repl: %v\n%s", err, output)
	}

	if !strings.Contains(string(output), "generated-boot-ok") {
		t.Errorf("generated app repl output = %q, want generated-boot-ok", output)
	}
}

// TestInit_scaffoldsSeederAndSeedCommand proves a fresh scaffold carries the
// app-owned DatabaseSeeder marker and mounts the seed command above
// // hex:commands.
func TestInit_scaffoldsSeederAndSeedCommand(t *testing.T) {
	project := runInit(t, "example", "--yes", "--module", "example.com/demo")

	dbSeeder := mustRead(t, filepath.Join(project, "database", "seeders", "database_seeder.go"))
	for _, want := range []string{
		"package seeders",
		"type Deps struct{}",
		"type DatabaseSeeder struct{}",
		"func (DatabaseSeeder) Run(ctx context.Context, deps Deps) error",
		"// hex:seeders",
	} {
		if !strings.Contains(dbSeeder, want) {
			t.Errorf("database_seeder.go missing %q:\n%s", want, dbSeeder)
		}
	}

	seedCmd := mustRead(t, filepath.Join(project, "app", "command", "seed.go"))
	for _, want := range []string{
		"func Seed(app *hex.App) *cobra.Command",
		`Use:   "seed"`,
		"seeders.DatabaseSeeder{}",
		"seeders.Deps{}",
	} {
		if !strings.Contains(seedCmd, want) {
			t.Errorf("seed.go missing %q:\n%s", want, seedCmd)
		}
	}

	root := mustRead(t, filepath.Join(project, "app", "command", "root.go"))
	if !strings.Contains(root, "Seed(app),") {
		t.Errorf("root.go missing Seed(app):\n%s", root)
	}

	if strings.Index(root, "Seed(app),") > strings.LastIndex(root, "// hex:commands") {
		t.Errorf("Seed(app) must be wired above // hex:commands:\n%s", root)
	}
}

// TestInit_makeSeederCompilesGeneratedApp proves the init scaffold plus
// `hex make seeder` compiles as one module: DatabaseSeeder accepts the wiring
// call, the generated seeder joins the package, and `go test ./...` passes.
func TestInit_makeSeederCompilesGeneratedApp(t *testing.T) {
	project := runInit(t, "example", "--yes", "--module", "example.com/demo")
	t.Chdir(project)

	app := hextest.NewApp(t, provider.Generator())
	cmd := makeseeder.New(app)
	cmd.SetOut(io.Discard)
	cmd.SetErr(io.Discard)
	cmd.SilenceErrors = true
	cmd.SilenceUsage = true
	cmd.SetArgs([]string{"widget"})

	if err := cmd.ExecuteContext(context.Background()); err != nil {
		t.Fatalf("hex make seeder widget: %v", err)
	}

	dbSeeder := mustRead(t, filepath.Join(project, "database", "seeders", "database_seeder.go"))
	mustContain := func(want string) {
		t.Helper()
		if !strings.Contains(dbSeeder, want) {
			t.Errorf("database_seeder.go missing %q:\n%s", want, dbSeeder)
		}
	}
	mustContain("(WidgetSeeder{}).Run(ctx, deps)")

	env := buildGeneratedApp(t, project)
	testCmd := exec.Command("go", "test", "./...")
	testCmd.Dir = project
	testCmd.Env = env
	if output, err := testCmd.CombinedOutput(); err != nil {
		t.Fatalf("generated module go test ./...: %v\n%s", err, output)
	}
}

// TestInit_replDisabledGeneratedAppCompiles proves a --repl=false scaffold
// still tidies, builds, and serves help without the repl/run commands, both
// with and without --web.
func TestInit_replDisabledGeneratedAppCompiles(t *testing.T) {
	for name, flags := range map[string][]string{
		"no web": {"--repl=false"},
		"web":    {"--repl=false", "--web"},
	} {
		t.Run(name, func(t *testing.T) {
			project := runInit(t, append([]string{"example", "--yes", "--module", "example.com/demo"}, flags...)...)
			env := buildGeneratedApp(t, project)
			env, _, _ = isolateGeneratedRuntimeEnv(t, env, "example")

			helpOutput := mustOutput(t, project, env, "./example", "--help")
			for _, absent := range []string{"\n  repl ", "\n  run "} {
				if strings.Contains(string(helpOutput), absent) {
					t.Errorf("generated app help still lists %q with --repl=false:\n%s", absent, helpOutput)
				}
			}

			if name == "web" && !strings.Contains(string(helpOutput), "\n  serve ") {
				t.Errorf("generated app help missing serve with --web:\n%s", helpOutput)
			}
		})
	}
}

// buildGeneratedApp rewrites the scaffold's go.mod to replace hex with this
// checkout, runs go mod tidy, and builds ./example, returning the env used.
func buildGeneratedApp(t *testing.T, project string) []string {
	t.Helper()

	_, thisFile, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}

	repo := filepath.Clean(filepath.Join(filepath.Dir(thisFile), "..", "..", "..", "..", ".."))

	gomod := mustRead(t, filepath.Join(project, "go.mod"))
	lines := strings.Split(gomod, "\n")
	for i, line := range lines {
		if strings.Contains(line, "github.com/jordanbrauer/hex ") {
			lines[i] = "\tgithub.com/jordanbrauer/hex v0.0.0"
		}
	}

	gomod = strings.Join(lines, "\n") + "\nreplace github.com/jordanbrauer/hex => " + repo + "\n"
	if err := os.WriteFile(filepath.Join(project, "go.mod"), []byte(gomod), 0o600); err != nil {
		t.Fatalf("rewrite go.mod: %v", err)
	}

	if err := os.WriteFile(filepath.Join(project, "go.sum"), []byte(mustRead(t, filepath.Join(repo, "go.sum"))), 0o600); err != nil {
		t.Fatalf("copy go.sum: %v", err)
	}

	env := append(os.Environ(), "GOWORK=off")

	tidy := exec.Command("go", "mod", "tidy")
	tidy.Dir = project
	tidy.Env = env
	if output, err := tidy.CombinedOutput(); err != nil {
		t.Fatalf("go mod tidy: %v\n%s", err, output)
	}

	build := exec.Command("go", "build", "-o", "example", ".")
	build.Dir = project
	build.Env = env
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, output)
	}

	return env
}

// isolateGeneratedRuntimeEnv points the generated app's per-user state and
// config directories at temporary directories so tests never read developer
// files or write outside their scratch tree. It returns the env, the expected
// default SQLite path, and the app's resolved user config directory.
func isolateGeneratedRuntimeEnv(t *testing.T, env []string, binary string) ([]string, string, string) {
	t.Helper()

	env = preserveGoToolchainPaths(t, env)
	base := t.TempDir()

	switch runtime.GOOS {
	case "darwin":
		support := filepath.Join(base, "Library", "Application Support")
		env = setEnvValue(env, "HOME", base)

		return env, filepath.Join(support, binary, binary+".db"), filepath.Join(support, binary)
	case "windows":
		env = setEnvValue(env, "LOCALAPPDATA", base)
		env = setEnvValue(env, "AppData", base)
		env = setEnvValue(env, "APPDATA", base)

		return env, filepath.Join(base, binary, binary+".db"), filepath.Join(base, binary)
	default:
		configBase := filepath.Join(base, "config")
		env = setEnvValue(env, "XDG_STATE_HOME", base)
		env = setEnvValue(env, "XDG_CONFIG_HOME", configBase)

		return env, filepath.Join(base, binary, binary+".db"), filepath.Join(configBase, binary)
	}
}

// preserveGoToolchainPaths pins GOPATH, GOMODCACHE, and GOCACHE to the parent
// environment's values before runtime isolation overrides HOME. Otherwise an
// unset GOPATH resolves to $HOME/go under t.TempDir, and Go's read-only module
// cache trees make macOS TempDir cleanup fail.
func preserveGoToolchainPaths(t *testing.T, env []string) []string {
	t.Helper()

	cmd := exec.Command("go", "env", "GOPATH", "GOMODCACHE", "GOCACHE")
	cmd.Env = env
	output, err := cmd.Output()
	if err != nil {
		t.Fatalf("go env toolchain paths: %v", err)
	}

	lines := strings.Split(strings.TrimSpace(string(output)), "\n")
	if len(lines) != 3 {
		t.Fatalf("go env toolchain paths returned %d lines, want 3:\n%s", len(lines), output)
	}

	env = setEnvValue(env, "GOPATH", lines[0])
	env = setEnvValue(env, "GOMODCACHE", lines[1])
	env = setEnvValue(env, "GOCACHE", lines[2])

	return env
}

// TestInit_isolatedRuntimeEnvKeepsGoToolchainPathsOutsideTempDir proves the
// isolated generated-app environment carries stable Go toolchain paths even
// when GOPATH, GOMODCACHE, and GOCACHE are unset, so the module cache cannot
// land under the macOS temp HOME and break t.TempDir cleanup.
func TestInit_isolatedRuntimeEnvKeepsGoToolchainPathsOutsideTempDir(t *testing.T) {
	tempRoot := t.TempDir()
	t.Setenv("TMPDIR", tempRoot)
	t.Setenv("TMP", tempRoot)
	t.Setenv("TEMP", tempRoot)

	parent := os.Environ()
	parent = removeEnvValue(parent, "GOPATH")
	parent = removeEnvValue(parent, "GOMODCACHE")
	parent = removeEnvValue(parent, "GOCACHE")

	env, _, _ := isolateGeneratedRuntimeEnv(t, parent, "example")

	for _, key := range []string{"GOPATH", "GOMODCACHE", "GOCACHE"} {
		value, ok := envValue(env, key)
		if !ok || value == "" {
			t.Errorf("%s missing from isolated env", key)

			continue
		}

		rel, err := filepath.Rel(tempRoot, value)
		if err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			t.Errorf("%s=%q points under temp dir %s", key, value, tempRoot)
		}
	}
}

// TestInit_generatedConfigProviderEnablesUserConfig proves the generated config
// provider enables the per-user override layer at os.UserConfigDir()/<binary>
// without a commented placeholder or scaffold-host absolute path.
func TestInit_generatedConfigProviderEnablesUserConfig(t *testing.T) {
	for name, args := range map[string]struct {
		flags  []string
		binary string
	}{
		"default binary": {binary: "example"},
		"bin flag":       {flags: []string{"--bin", "mycli"}, binary: "mycli"},
	} {
		t.Run(name, func(t *testing.T) {
			project := runInit(t, append([]string{"example", "--yes", "--module", "example.com/demo"}, args.flags...)...)
			providerGo := mustRead(t, filepath.Join(project, "app", "provider", "config.go"))

			for _, want := range []string{
				"UserDir:    userConfigDir(),",
				"func userConfigDir() string",
				"os.UserConfigDir()",
				`filepath.Join(dir, "` + args.binary + `")`,
			} {
				if !strings.Contains(providerGo, want) {
					t.Errorf("app/provider/config.go missing %q:\n%s", want, providerGo)
				}
			}

			for _, unwanted := range []string{"// UserDir:", "/Users/", "/home/"} {
				if strings.Contains(providerGo, unwanted) {
					t.Errorf("app/provider/config.go contains %q:\n%s", unwanted, providerGo)
				}
			}
		})
	}
}

// TestInit_generatedAppLoadsUserConfigOverride proves a generated app resolves
// its user config directory at boot and layers it over project config without
// template hand-editing: defaults < project config < user file, and malformed
// or unreadable user files fail boot with the offending path.
func TestInit_generatedAppLoadsUserConfigOverride(t *testing.T) {
	project := runInit(t, "example", "--yes", "--module", "example.com/demo")
	env := buildGeneratedApp(t, project)
	env, _, userConfigDir := isolateGeneratedRuntimeEnv(t, env, "example")

	probe := `local c = require("config"); local v = c.string("log.level"); print("level=" .. v)`
	readLevel := func() string {
		t.Helper()

		output := string(mustOutput(t, project, env, "./example", "run", "-c", probe))
		for _, line := range strings.Split(output, "\n") {
			if strings.HasPrefix(line, "level=") {
				return strings.TrimPrefix(strings.TrimSpace(line), "level=")
			}
		}

		t.Fatalf("generated app output missing level= line:\n%s", output)

		return ""
	}

	if got := readLevel(); got != "info" {
		t.Errorf("default log.level = %q, want info", got)
	}

	projectLog := filepath.Join(project, "config", "log.toml")
	if err := os.WriteFile(projectLog, []byte("level = \"warn\"\n"), 0o600); err != nil {
		t.Fatalf("write project config: %v", err)
	}

	mustOutput(t, project, env, "go", "build", "-o", "example", ".")

	if got := readLevel(); got != "warn" {
		t.Errorf("project config log.level = %q, want warn", got)
	}

	if err := os.MkdirAll(userConfigDir, 0o700); err != nil {
		t.Fatalf("mkdir user config: %v", err)
	}

	userLog := filepath.Join(userConfigDir, "log.toml")
	if err := os.WriteFile(userLog, []byte("level = \"error\"\n"), 0o600); err != nil {
		t.Fatalf("write user config: %v", err)
	}

	if got := readLevel(); got != "error" {
		t.Errorf("user config log.level = %q, want error", got)
	}

	if err := os.WriteFile(userLog, []byte("level = [broken"), 0o600); err != nil {
		t.Fatalf("write malformed user config: %v", err)
	}

	output, err := runGenerated(project, env, "run", "-c", probe)
	if err == nil {
		t.Fatalf("generated app accepted malformed user config:\n%s", output)
	}

	for _, want := range []string{"merge user file", userLog} {
		if !strings.Contains(string(output), want) {
			t.Errorf("malformed user config error missing %q:\n%s", want, output)
		}
	}

	if err := os.Remove(userLog); err != nil {
		t.Fatalf("remove malformed user config: %v", err)
	}

	if err := os.Mkdir(userLog, 0o700); err != nil {
		t.Fatalf("replace user config with directory: %v", err)
	}

	output, err = runGenerated(project, env, "run", "-c", probe)
	if err == nil {
		t.Fatalf("generated app accepted unreadable user config:\n%s", output)
	}

	for _, want := range []string{"read user file", userLog} {
		if !strings.Contains(string(output), want) {
			t.Errorf("unreadable user config error missing %q:\n%s", want, output)
		}
	}
}

// runGenerated execs the scaffolded binary and returns its combined output.
func runGenerated(dir string, env []string, args ...string) ([]byte, error) {
	cmd := exec.Command("./example", args...) //nolint:gosec // G204: test helper runs the generated binary with fixed test-controlled args
	cmd.Dir = dir
	cmd.Env = env

	return cmd.CombinedOutput()
}

func setEnvValue(env []string, key, value string) []string {
	prefix := key + "="
	out := make([]string, 0, len(env)+1)

	for _, entry := range env {
		if !strings.HasPrefix(entry, prefix) {
			out = append(out, entry)
		}
	}

	return append(out, prefix+value)
}

func removeEnvValue(env []string, key string) []string {
	prefix := key + "="
	out := make([]string, 0, len(env))

	for _, entry := range env {
		if !strings.HasPrefix(entry, prefix) {
			out = append(out, entry)
		}
	}

	return out
}

func envValue(env []string, key string) (string, bool) {
	prefix := key + "="

	for _, entry := range env {
		if strings.HasPrefix(entry, prefix) {
			return strings.TrimPrefix(entry, prefix), true
		}
	}

	return "", false
}

func mustOutput(t *testing.T, dir string, env []string, name string, args ...string) []byte {
	t.Helper()

	cmd := exec.Command(name, args...) //nolint:gosec // G204: test helper runs the generated binary or go with fixed test-controlled args
	cmd.Dir = dir
	cmd.Env = env

	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%s %v: %v\n%s", name, args, err, output)
	}

	return output
}

// TestInit_generatedGoIsFormatted proves every Go file a scaffold writes is
// gofmt-clean, so the generated project's `just fmt-check` passes from the
// first commit. The variants cover the conditional import groups and the
// frontend/no-frontend branches.
func TestInit_generatedGoIsFormatted(t *testing.T) {
	variants := map[string][]string{
		"maximal": {
			"--web", "--frontend", "ts", "--cache", "--cron",
			"--queue", "memory", "--telemetry", "stdout", "--policy",
			"--i18n", "--featureflag", "--ai", "openai",
		},
		"minimal postgres": {"--db", "postgres", "--goreleaser=false"},
		"no database":      {"--db", "none", "--web", "--frontend", "js"},
		"no repl":          {"--repl=false"},
		"no repl no web":   {"--repl=false", "--web"},
	}

	for name, flags := range variants {
		t.Run(name, func(t *testing.T) {
			project := runInit(t, append([]string{"example", "--yes"}, flags...)...)

			assertGoFormatted(t, project)
		})
	}
}

// assertGoFormatted fails the test when any .go file under dir differs from its
// gofmt output.
func assertGoFormatted(t *testing.T, dir string) {
	t.Helper()

	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}

		if d.IsDir() || filepath.Ext(path) != ".go" {
			return nil
		}

		src, err := os.ReadFile(path) //nolint:gosec // G304: path is built by the test itself (scratch dir or checked-in fixture)
		if err != nil {
			return err
		}

		formatted, err := format.Source(src)
		if err != nil {
			return err
		}

		if !bytes.Equal(src, formatted) {
			rel, _ := filepath.Rel(dir, path)
			t.Errorf("%s is not gofmt-formatted", rel)
		}

		return nil
	})
	if err != nil {
		t.Fatalf("walk %s: %v", dir, err)
	}
}

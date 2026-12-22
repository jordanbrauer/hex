// Package init implements `hex init`. It is imported aliased (e.g.
// initcmd) at call sites to avoid confusion with Go's package-level
// init() function, which this package does not define.
package init

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"io"
	"os"
	"os/user"
	"path/filepath"
	"strings"

	"github.com/charmbracelet/huh"
	"github.com/spf13/cobra"

	cacheprovider "github.com/jordanbrauer/hex/cache/provider"
	logprovider "github.com/jordanbrauer/hex/log/provider"
	luaprovider "github.com/jordanbrauer/hex/lua/provider"
	webprovider "github.com/jordanbrauer/hex/web/provider"

	"github.com/jordanbrauer/hex"
	"github.com/jordanbrauer/hex/build"
	makeauth "github.com/jordanbrauer/hex/cmd/hex/app/command/make/auth"
	makefrontend "github.com/jordanbrauer/hex/cmd/hex/app/command/make/frontend"
	"github.com/jordanbrauer/hex/cmd/hex/domain/generator"
)

//go:embed long.md
var longFile string

//go:embed example.sh
var exampleFile string

var (
	long    = strings.TrimRight(longFile, "\n")
	example = strings.TrimRight(exampleFile, "\n")
)

// initConfig is populated from flags + prompts and threaded into the
// init templates.
type initConfig struct {
	// Name is the project name (also the binary name unless BinaryName
	// overrides it).
	Name string

	// Directory is the absolute path the project scaffolds into.
	Directory string

	// ModulePath is the go.mod module path (e.g. github.com/you/name).
	ModulePath string

	// BinaryName is the compiled binary name; defaults to Name.
	BinaryName string

	// Dialect is "sqlite", "postgres", or "none" for the database.
	Dialect string

	// Optional framework components.
	Cache       bool // memory backend, default off
	Cron        bool
	Web         bool
	Queue       string // "memory" | "sqlite" | "none"
	Telemetry   string // "stdout" | "otlp" | "none"
	Policy      bool
	I18n        bool
	Featureflag bool
	AI          string // "openai" | "anthropic" | "none"
	Frontend    string // "js" | "ts" | "none"

	// Frontend stack selections (ADR-0023), applied when Frontend is
	// set. Defaults: tailwind, alpine-htmx, gohtml, vitest.
	Styling       string
	Interactivity string
	Templating    string
	Testing       string

	// Auth enables the generated authentication scaffold (ADR-0037):
	// auth-safe User model, SQL auth repository, session/basic/file wiring,
	// login/logout/me routes, and the app user create CLI.
	Auth      bool
	AuthGuard string // "session" | "basic" | "file"
	AuthRBAC  bool   // optional managed RBAC scaffold

	// Repl scaffolds the REPL (`<app> repl`) and Lua runner (`<app> run`)
	// commands, the repl provider and Lua bindings, and config/repl.toml.
	// On by default; pass --repl=false to opt out.
	Repl bool

	// Developer tooling. On by default; pass the matching --no-x style
	// flag (e.g. --editorconfig=false) to opt out.
	Editorconfig  bool
	Lint          bool // .golangci.yml
	Goreleaser    bool // .goreleaser.yaml
	GithubActions bool // .github/workflows/release.yml; requires Goreleaser

	// GoVersion is the Go directive (e.g. "1.26"). Defaults to the
	// running toolchain.
	GoVersion string

	// HexVersion is the hex library version to require. Empty means the
	// tool copies its own build info.
	HexVersion string
}

// HasDatabase reports whether the database provider should be scaffolded.
func (c initConfig) HasDatabase() bool { return c.Dialect != "" && c.Dialect != "none" }

// HasQueue reports whether the queue provider should be scaffolded.
func (c initConfig) HasQueue() bool { return c.Queue != "" && c.Queue != "none" }

// HasTelemetry reports whether the telemetry provider should be scaffolded.
func (c initConfig) HasTelemetry() bool { return c.Telemetry != "" && c.Telemetry != "none" }

// HasAI reports whether the ai provider should be scaffolded.
func (c initConfig) HasAI() bool { return c.AI != "" && c.AI != "none" }

// HasFrontend reports whether frontend assets should be scaffolded.
// Frontend is only meaningful when Web is enabled.
func (c initConfig) HasFrontend() bool {
	return c.Web && c.Frontend != "" && c.Frontend != "none"
}

// HasAuth reports whether the auth scaffold should be generated.
func (c initConfig) HasAuth() bool { return c.Auth }

// FrontendTS reports whether the TypeScript-with-build variant is
// scaffolded (vs the no-build JS variant).
func (c initConfig) FrontendTS() bool { return c.Frontend == "ts" }

// frontendOptions maps the config onto the shared frontend generator options.
func (c initConfig) frontendOptions() makefrontend.Options {
	return makefrontend.Options{
		Dir:           c.Directory,
		Styling:       c.Styling,
		Interactivity: c.Interactivity,
		Templating:    c.Templating,
		Testing:       c.Testing,
		TS:            c.FrontendTS(),
	}
}

// HasGithubActions reports whether the release workflow should be
// scaffolded. GithubActions implies Goreleaser (see applyExtras).
func (c initConfig) HasGithubActions() bool { return c.GithubActions && c.Goreleaser }

// ProviderConfigImports returns app/provider/config.go's framework import
// specs, aliases included, in the order gofmt sorts them. The template cannot
// order them itself: which component's import comes first depends on the flags,
// and gofmt requires the group to stay sorted.
func (c initConfig) ProviderConfigImports() []string {
	imports := []struct {
		enabled bool
		alias   string
		path    string
	}{
		{c.HasAI(), "aiprovider", "github.com/jordanbrauer/hex/ai/provider"},
		{c.Cache, "cacheprovider", "github.com/jordanbrauer/hex/cache/provider"},
		{true, "", "github.com/jordanbrauer/hex/config/provider"},
		{c.HasDatabase(), "dbprovider", "github.com/jordanbrauer/hex/db/provider"},
		{true, "logprovider", "github.com/jordanbrauer/hex/log/provider"},
		{c.Repl, "luaprovider", "github.com/jordanbrauer/hex/lua/provider"},
		{c.HasTelemetry(), "telemetryprovider", "github.com/jordanbrauer/hex/telemetry/provider"},
		{c.Web, "webprovider", "github.com/jordanbrauer/hex/web/provider"},
	}

	out := make([]string, 0, len(imports))

	for _, imp := range imports {
		if !imp.enabled {
			continue
		}

		if imp.alias == "" {
			out = append(out, fmt.Sprintf("%q", imp.path))
			continue
		}

		out = append(out, fmt.Sprintf("%s %q", imp.alias, imp.path))
	}

	return out
}

// GitHubOwner returns the GitHub org/user segment of ModulePath when it
// points at github.com, or a placeholder otherwise.
func (c initConfig) GitHubOwner() string {
	owner, _, ok := githubSlug(c.ModulePath)
	if !ok {
		return "your-org"
	}

	return owner
}

// GitHubRepo returns the GitHub repository segment of ModulePath when it
// points at github.com, or the project name otherwise.
func (c initConfig) GitHubRepo() string {
	_, repo, ok := githubSlug(c.ModulePath)
	if !ok {
		return c.Name
	}

	return repo
}

// githubSlug extracts owner/repo from a github.com/owner/repo[/...]
// module path.
func githubSlug(modulePath string) (owner, repo string, ok bool) {
	const prefix = "github.com/"
	if !strings.HasPrefix(modulePath, prefix) {
		return "", "", false
	}

	rest := strings.TrimPrefix(modulePath, prefix)
	parts := strings.SplitN(rest, "/", 3)
	if len(parts) < 2 || parts[0] == "" || parts[1] == "" {
		return "", "", false
	}

	return parts[0], parts[1], true
}

// New builds the `hex init [name]` command.
func New(app *hex.App) *cobra.Command {
	f := &resolveFlags{}

	var flags generator.Flags

	cmd := &cobra.Command{
		Use:     "init [name]",
		Short:   "Scaffold a new hex project",
		Long:    long,
		Example: example,
		Args:    cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runInit(cmd, args, app, *f, &flags)
		},
	}

	bindInitFlags(cmd, f, &flags)

	return cmd
}

// runInit resolves the flag values and interactive prompts into an initConfig,
// scaffolds the tree, and reports the actions taken.
func runInit(cmd *cobra.Command, args []string, app *hex.App, f resolveFlags, flags *generator.Flags) error {
	cfg, err := resolveInitConfig(args, f, cmd.InOrStdin(), cmd.ErrOrStderr())
	if err != nil {
		return err
	}

	opts, err := flags.Options()
	if err != nil {
		return err
	}

	svc, err := generator.Resolve(app)
	if err != nil {
		return err
	}

	actions, authResult, err := scaffold(cmd.Context(), svc, cfg, opts)
	if err != nil {
		return err
	}

	if err := generator.Report(cmd.OutOrStdout(), actions, opts.DryRun, flags.Format); err != nil {
		return err
	}

	if flags.Format != "json" && !opts.DryRun {
		if authResult != nil {
			makeauth.PrintHtpasswdNotice(cmd.OutOrStdout(), *authResult)
		}

		printInitSuccess(cmd, cfg)
	}

	return nil
}

// bindInitFlags registers the init command's flags against f.
func bindInitFlags(cmd *cobra.Command, f *resolveFlags, flags *generator.Flags) {
	cmd.Flags().StringVar(&f.module, "module", "", "Go module path (default: github.com/<user>/<name>)")
	cmd.Flags().StringVar(&f.bin, "bin", "", "compiled binary name (default: project name)")
	cmd.Flags().StringVar(&f.dialect, "db", "sqlite", "database dialect: sqlite, postgres, none")
	cmd.Flags().BoolVar(&f.cache, "cache", false, "scaffold a cache provider (memory backend)")
	cmd.Flags().BoolVar(&f.cron, "cron", false, "scaffold a cron scheduler provider")
	cmd.Flags().BoolVar(&f.web, "web", false, "scaffold a web (echo) server provider")
	cmd.Flags().StringVar(&f.queue, "queue", "none", "queue backend: memory or none")
	cmd.Flags().StringVar(&f.telemetry, "telemetry", "none", "telemetry exporter: stdout, otlp, none")
	cmd.Flags().BoolVar(&f.policy, "policy", false, "scaffold a policy (Casbin) provider")
	cmd.Flags().BoolVar(&f.i18n, "i18n", false, "scaffold an i18n (gotext) provider")
	cmd.Flags().BoolVar(&f.featureflag, "featureflag", false, "scaffold a featureflag (GOFF) provider")
	cmd.Flags().StringVar(&f.ai, "ai", "none", "AI provider: openai, anthropic, none")
	cmd.Flags().StringVar(&f.frontend, "frontend", "none", "frontend stack: js (no build), ts (Vite), none (default)")
	cmd.Flags().StringVar(&f.styling, "styling", "tailwind", "frontend styling: tailwind")
	cmd.Flags().StringVar(&f.interactivity, "interactivity", "alpine-htmx", "frontend interactivity: alpine-htmx")
	cmd.Flags().StringVar(&f.templating, "templating", "gohtml", "frontend templating: gohtml, jade")
	cmd.Flags().StringVar(&f.testing, "testing", "vitest", "frontend testing: vitest")
	cmd.Flags().BoolVar(&f.auth, "auth", false, "scaffold authentication (auth-safe User model, session login/logout/me, user create CLI)")
	cmd.Flags().StringVar(&f.authGuard, "guard", "session", "auth guard: session, basic, or file (used with --auth)")
	cmd.Flags().BoolVar(&f.authRBAC, "rbac", false, "add managed RBAC to the auth scaffold (authz_rules migration, rbac provider, rbac CLI; used with --auth)")
	cmd.Flags().BoolVar(&f.repl, "repl", true, "scaffold the REPL and run commands with their provider and Lua bindings")
	cmd.Flags().BoolVar(&f.editorconfig, "editorconfig", true, "scaffold an .editorconfig")
	cmd.Flags().BoolVar(&f.lint, "lint", true, "scaffold a .golangci.yml lint config")
	cmd.Flags().BoolVar(&f.goreleaser, "goreleaser", true, "scaffold a .goreleaser.yaml release config")
	cmd.Flags().BoolVar(&f.githubActions, "github", false, "scaffold a GitHub Actions release workflow (implies --goreleaser)")
	cmd.Flags().BoolVar(&f.yes, "yes", false, "skip interactive prompts, use flag defaults")
	generator.AddFlags(cmd, flags)
}

// resolveFlags carries flag values from New into resolveInitConfig
// without expanding the argument list.
type resolveFlags struct {
	module        string
	bin           string
	dialect       string
	cache         bool
	cron          bool
	web           bool
	queue         string
	telemetry     string
	policy        bool
	i18n          bool
	featureflag   bool
	ai            string
	frontend      string
	styling       string
	interactivity string
	templating    string
	testing       string
	auth          bool
	authGuard     string
	authRBAC      bool
	repl          bool
	editorconfig  bool
	lint          bool
	goreleaser    bool
	githubActions bool
	yes           bool
}

// resolveInitConfig combines CLI args, flags, and interactive prompts
// into a fully-populated initConfig.
func resolveInitConfig(args []string, f resolveFlags, promptIn io.Reader, promptOut io.Writer) (initConfig, error) {
	cfg := initConfig{
		BinaryName:    f.bin,
		Dialect:       f.dialect,
		ModulePath:    f.module,
		Cache:         f.cache,
		Cron:          f.cron,
		Web:           f.web,
		Queue:         f.queue,
		Telemetry:     f.telemetry,
		Policy:        f.policy,
		I18n:          f.i18n,
		Featureflag:   f.featureflag,
		AI:            f.ai,
		Frontend:      f.frontend,
		Styling:       f.styling,
		Interactivity: f.interactivity,
		Templating:    f.templating,
		Testing:       f.testing,
		Auth:          f.auth,
		AuthGuard:     f.authGuard,
		AuthRBAC:      f.authRBAC,
		Repl:          f.repl,
		Editorconfig:  f.editorconfig,
		Lint:          f.lint,
		Goreleaser:    f.goreleaser,
		GithubActions: f.githubActions,
	}

	// Resolve the target directory + project name.
	cwd, err := os.Getwd()
	if err != nil {
		return cfg, err
	}

	if len(args) == 0 || args[0] == "." {
		cfg.Directory = cwd
		cfg.Name = filepath.Base(cwd)
	} else {
		name := args[0]
		if strings.ContainsAny(name, `/\`) {
			return cfg, errors.New("project name may not contain path separators")
		}

		cfg.Name = name
		cfg.Directory = filepath.Join(cwd, name)
	}

	if cfg.BinaryName == "" {
		cfg.BinaryName = cfg.Name
	}

	// Default module path.
	if cfg.ModulePath == "" {
		cfg.ModulePath = defaultModulePath(cfg.Name)
	}

	cfg.GoVersion = runningGoVersion()

	// The hex library and cmd/hex share one module, so whatever version
	// built this binary is the version a scaffolded app should require.
	// Go module versions require a leading "v"; release builds may inject
	// the version without it.
	if cfg.HexVersion == "" {
		cfg.HexVersion = goModuleVersion(build.Version())
	}

	if cfg.Auth {
		cfg.Web = true
	}

	cfg.applyToolingDefaults()

	if f.yes {
		return cfg, cfg.validate()
	}

	if err := runInitPrompts(&cfg, promptIn, promptOut); err != nil {
		return cfg, err
	}

	return cfg, cfg.validate()
}

// runInitPrompts asks the user to confirm the module path, binary name,
// and which components to enable via huh.
func runInitPrompts(cfg *initConfig, in io.Reader, out io.Writer) error {
	// Multi-selects start with whatever the flags already enabled
	// pre-selected.
	extras := cfg.preselectedExtras()
	tooling := cfg.preselectedTooling()

	form := huh.NewForm(
		huh.NewGroup(
			huh.NewInput().
				Title("Go module path").
				Description("used by go.mod and import paths").
				Value(&cfg.ModulePath),
			huh.NewInput().
				Title("Binary name").
				Description("compiled binary; defaults to project name").
				Value(&cfg.BinaryName),
			huh.NewSelect[string]().
				Title("Database dialect").
				Options(
					huh.NewOption("SQLite (embedded, no infra)", "sqlite"),
					huh.NewOption("Postgres", "postgres"),
					huh.NewOption("None (skip db setup)", "none"),
				).
				Value(&cfg.Dialect),
			huh.NewMultiSelect[string]().
				Title("Framework components").
				Description("space to toggle; enter to confirm").
				Options(
					huh.NewOption("cache      (in-memory KV)", "cache"),
					huh.NewOption("cron       (job scheduler)", "cron"),
					huh.NewOption("web        (echo HTTP server)", "web"),
					huh.NewOption("queue      (message queue)", "queue"),
					huh.NewOption("telemetry  (OpenTelemetry tracing + metrics)", "telemetry"),
					huh.NewOption("policy     (Casbin authorization)", "policy"),
					huh.NewOption("i18n       (gotext translations)", "i18n"),
					huh.NewOption("featureflag (GOFF)", "featureflag"),
					huh.NewOption("ai         (charm/fantasy LLM agent)", "ai"),
					huh.NewOption("auth       (generated User model + sessions + login/logout/me)", "auth"),
					huh.NewOption("frontend-js  (htmx + alpine + tailwind, no build)", "frontend-js"),
					huh.NewOption("frontend-ts  (htmx + alpine + tailwind + Vite TS build)", "frontend-ts"),
				).
				Value(&extras),
			huh.NewSelect[string]().
				Title("Auth guard").
				Description("applied when auth is selected above").
				Options(
					huh.NewOption("session (cookie sessions + password login)", "session"),
					huh.NewOption("basic   (HTTP Basic over the SQL user store)", "basic"),
					huh.NewOption("file    (HTTP Basic backed by users.htpasswd)", "file"),
				).
				Value(&cfg.AuthGuard),
			huh.NewSelect[string]().
				Title("Frontend: styling").
				Description("applied when a frontend option is selected above").
				Options(huh.NewOption("tailwind", "tailwind")).
				Value(&cfg.Styling),
			huh.NewSelect[string]().
				Title("Frontend: interactivity").
				Options(huh.NewOption("alpine + htmx", "alpine-htmx")).
				Value(&cfg.Interactivity),
			huh.NewSelect[string]().
				Title("Frontend: templating").
				Options(
					huh.NewOption("Go html/template", "gohtml"),
					huh.NewOption("Pug/Jade", "jade"),
				).
				Value(&cfg.Templating),
			huh.NewSelect[string]().
				Title("Frontend: testing").
				Options(huh.NewOption("vitest", "vitest")).
				Value(&cfg.Testing),
			huh.NewMultiSelect[string]().
				Title("Developer tooling").
				Description("space to toggle; enter to confirm").
				Options(
					huh.NewOption("editorconfig (.editorconfig)", "editorconfig"),
					huh.NewOption("lint         (.golangci.yml)", "lint"),
					huh.NewOption("goreleaser   (.goreleaser.yaml)", "goreleaser"),
					huh.NewOption("github       (release workflow; implies goreleaser)", "github"),
				).
				Value(&tooling),
		),
	).WithInput(in).WithOutput(out)

	if err := form.Run(); err != nil {
		return err
	}

	applyExtras(cfg, extras)
	applyTooling(cfg, tooling)

	return nil
}

// preselectedExtras lists the framework components the flags enabled, in
// multi-select order.
func (c initConfig) preselectedExtras() []string {
	var extras []string

	for _, extra := range []struct {
		enabled bool
		name    string
	}{
		{c.Cache, "cache"},
		{c.Cron, "cron"},
		{c.Web, "web"},
		{c.HasQueue(), "queue"},
		{c.HasTelemetry(), "telemetry"},
		{c.Policy, "policy"},
		{c.I18n, "i18n"},
		{c.Featureflag, "featureflag"},
		{c.HasAI(), "ai"},
		{c.Auth, "auth"},
	} {
		if extra.enabled {
			extras = append(extras, extra.name)
		}
	}

	if !c.HasFrontend() {
		return extras
	}

	if c.FrontendTS() {
		return append(extras, "frontend-ts")
	}

	return append(extras, "frontend-js")
}

// preselectedTooling lists the developer-tooling files the flags enabled.
// Defaults come from the flag defaults: editorconfig, lint and goreleaser on;
// github actions off.
func (c initConfig) preselectedTooling() []string {
	var tooling []string

	for _, tool := range []struct {
		enabled bool
		name    string
	}{
		{c.Editorconfig, "editorconfig"},
		{c.Lint, "lint"},
		{c.Goreleaser, "goreleaser"},
		{c.GithubActions, "github"},
	} {
		if tool.enabled {
			tooling = append(tooling, tool.name)
		}
	}

	return tooling
}

// applyExtras flips the cfg booleans / strings based on the multi-select
// result. Driver-selecting components get their default backend.
func applyExtras(cfg *initConfig, extras []string) {
	set := make(map[string]bool, len(extras))
	for _, e := range extras {
		set[e] = true
	}

	cfg.Cache = set["cache"]
	cfg.Cron = set["cron"]
	cfg.Web = set["web"]
	cfg.Policy = set["policy"]
	cfg.I18n = set["i18n"]
	cfg.Featureflag = set["featureflag"]
	cfg.Auth = set["auth"]
	// Auth routes and middleware need the HTTP server.
	if cfg.Auth {
		cfg.Web = true
	}

	if set["queue"] {
		if cfg.Queue == "" || cfg.Queue == "none" {
			cfg.Queue = "memory"
		}
	} else {
		cfg.Queue = "none"
	}

	if set["telemetry"] {
		if cfg.Telemetry == "" || cfg.Telemetry == "none" {
			cfg.Telemetry = "stdout"
		}
	} else {
		cfg.Telemetry = "none"
	}

	if set["ai"] {
		if cfg.AI == "" || cfg.AI == "none" {
			cfg.AI = "openai"
		}
	} else {
		cfg.AI = "none"
	}

	switch {
	case set["frontend-ts"]:
		cfg.Frontend = "ts"
	case set["frontend-js"]:
		cfg.Frontend = "js"
	default:
		cfg.Frontend = "none"
	}

	// Frontend requires web. Auto-enable web if the user picked a
	// frontend but forgot the web option.
	if cfg.Frontend != "" && cfg.Frontend != "none" {
		cfg.Web = true
	}

}

// applyTooling flips the cfg dev-tooling booleans based on the
// multi-select result. GithubActions requires Goreleaser — auto-enable
// it if the user picked github but forgot goreleaser.
func applyTooling(cfg *initConfig, tooling []string) {
	set := make(map[string]bool, len(tooling))
	for _, t := range tooling {
		set[t] = true
	}

	cfg.Editorconfig = set["editorconfig"]
	cfg.Lint = set["lint"]
	cfg.Goreleaser = set["goreleaser"]
	cfg.GithubActions = set["github"]

	if cfg.GithubActions {
		cfg.Goreleaser = true
	}
}

// validate rejects an initConfig with obviously bad inputs.
func (c initConfig) validate() error {
	if c.Name == "" {
		return errors.New("project name is empty")
	}

	if c.ModulePath == "" {
		return errors.New("module path is empty")
	}

	if c.BinaryName == "" {
		return errors.New("binary name is empty")
	}

	switch c.Dialect {
	case "sqlite", "postgres", "none", "":
	default:
		return fmt.Errorf("unknown --db value %q (want sqlite, postgres, or none)", c.Dialect)
	}

	switch c.Queue {
	case "", "none", "memory":
	default:
		return fmt.Errorf("unknown --queue value %q (want memory or none)", c.Queue)
	}

	switch c.Telemetry {
	case "", "none", "stdout", "otlp":
	default:
		return fmt.Errorf("unknown --telemetry value %q (want stdout, otlp, or none)", c.Telemetry)
	}

	switch c.AI {
	case "", "none", "openai", "anthropic":
	default:
		return fmt.Errorf("unknown --ai value %q (want openai, anthropic, or none)", c.AI)
	}

	switch c.Frontend {
	case "", "none", "js", "ts":
	default:
		return fmt.Errorf("unknown --frontend value %q (want js, ts, or none)", c.Frontend)
	}

	if c.Frontend != "" && c.Frontend != "none" && !c.Web {
		return fmt.Errorf("--frontend %q requires --web", c.Frontend)
	}

	switch c.Templating {
	case "", "gohtml", "jade":
	default:
		return fmt.Errorf("unknown --templating value %q (want gohtml or jade)", c.Templating)
	}

	switch c.AuthGuard {
	case "", "session", "basic", "file":
	default:
		return fmt.Errorf("unknown --guard value %q (want session, basic, or file)", c.AuthGuard)
	}

	if c.AuthRBAC && !c.Auth {
		return errors.New("--rbac requires --auth")
	}

	if !c.Auth && c.AuthGuard != "" && c.AuthGuard != "session" {
		return fmt.Errorf("--guard %q requires --auth", c.AuthGuard)
	}

	if c.Auth && c.AuthGuard != "file" && !c.HasDatabase() {
		return fmt.Errorf("--auth with --guard %s requires a database (use --db sqlite, --db postgres, or --guard file)", c.AuthGuard)
	}

	if c.Auth && c.AuthRBAC && !c.HasDatabase() {
		return errors.New("--auth --rbac requires a database for the authz_rules table (use --db sqlite or --db postgres)")
	}

	return nil
}

// applyToolingDefaults auto-enables Goreleaser when GithubActions is
// requested via flags (the --yes / non-interactive path doesn't go
// through applyTooling).
func (c *initConfig) applyToolingDefaults() {
	if c.GithubActions {
		c.Goreleaser = true
	}
}

// scaffold materialises the project files at cfg.Directory using svc,
// honouring opts (dry-run / force / output format).
func scaffold(ctx context.Context, svc *generator.Service, cfg initConfig, opts generator.Options) ([]generator.Action, *makeauth.Result, error) {
	var actions []generator.Action
	var authResult *makeauth.Result

	if !opts.Force {
		if _, err := os.Stat(filepath.Join(cfg.Directory, "go.mod")); err == nil {
			return actions, nil, fmt.Errorf("%s already contains a go.mod (use --force to overwrite)", cfg.Directory)
		}
	}

	if act, err := svc.Mkdirp(cfg.Directory, opts); err != nil {
		return actions, nil, err
	} else if act != nil {
		actions = append(actions, *act)
	}

	files := scaffoldFileSpecs(cfg)

	for _, f := range files {
		act, err := svc.RenderFile(ctx, f.template, f.target, cfg, opts)
		if err != nil {
			return actions, nil, err
		}

		actions = append(actions, act)
	}

	// The frontend ignore rules and the provider wiring live in one place,
	// shared with `hex make frontend`, so a scaffold and a later adoption of
	// the frontend stack cannot drift apart. Wire registers the disk provider
	// ahead of the web provider that resolves it.
	if cfg.HasFrontend() {
		if err := makefrontend.AppendGitignore(cfg.Directory, opts); err != nil {
			return actions, nil, err
		}

		if err := makefrontend.Wire(svc, cfg.Directory, opts); err != nil {
			return actions, nil, err
		}
	}

	publishActions, err := publishFrameworkConfigs(svc, cfg, opts)
	actions = append(actions, publishActions...)

	if err != nil {
		return actions, nil, err
	}

	dirActions, err := ensureEmptyDirs(svc, cfg.Directory, scaffoldDirs(), opts)
	actions = append(actions, dirActions...)

	if err != nil {
		return actions, nil, err
	}

	if cfg.HasAuth() {
		authActions, result, authErr := scaffoldAuth(ctx, svc, cfg, opts)
		actions = append(actions, authActions...)

		if authErr != nil {
			return actions, nil, authErr
		}

		authResult = &result
	}

	return actions, authResult, nil
}

// scaffoldFileSpecs assembles the template render jobs for a scaffold from the
// selected components, frontend, and tooling flags.
func scaffoldFileSpecs(cfg initConfig) []fileSpec {
	files := coreFiles(cfg)

	if cfg.HasDatabase() {
		files = append(files, databaseFiles(cfg)...)
	}

	for _, component := range []struct {
		enabled bool
		name    string
	}{
		{cfg.Cache, "cache"},
		{cfg.Cron, "cron"},
		{cfg.Web, "web"},
		{cfg.HasQueue(), "queue"},
		{cfg.HasTelemetry(), "telemetry"},
		{cfg.Policy, "policy"},
		{cfg.I18n, "i18n"},
		{cfg.Featureflag, "featureflag"},
		{cfg.HasAI(), "ai"},
	} {
		if component.enabled {
			files = append(files, componentFiles(component.name, cfg)...)
		}
	}

	if cfg.HasFrontend() {
		files = append(files, frontendFiles(cfg)...)
	}

	for _, tool := range []struct {
		enabled  bool
		template string
		target   string
	}{
		{cfg.Editorconfig, "templates/init/editorconfig.tmpl", ".editorconfig"},
		{cfg.Lint, "templates/init/golangci.yml.tmpl", ".golangci.yml"},
		{cfg.Goreleaser, "templates/init/goreleaser.yaml.tmpl", ".goreleaser.yaml"},
		{
			cfg.HasGithubActions(),
			"templates/init/github/release.yml.tmpl",
			filepath.Join(".github", "workflows", "release.yml"),
		},
	} {
		if tool.enabled {
			files = append(files, fileSpec{tool.template, filepath.Join(cfg.Directory, tool.target)})
		}
	}

	return files
}

func scaffoldAuth(ctx context.Context, svc *generator.Service, cfg initConfig, opts generator.Options) ([]generator.Action, makeauth.Result, error) {
	guard := cfg.AuthGuard
	if guard == "" {
		guard = "session"
	}

	result, err := makeauth.Generate(ctx, svc, makeauth.Options{
		Dir:         cfg.Directory,
		ModulePath:  cfg.ModulePath,
		Dialect:     cfg.Dialect,
		HasDatabase: cfg.HasDatabase(),
		Guard:       guard,
		RBAC:        cfg.AuthRBAC,
		Init:        true,
		Generator:   opts,
	})
	if err != nil {
		return result.Actions, makeauth.Result{}, err
	}

	return result.Actions, result, nil
}

// scaffoldDirs lists the empty directories worth committing, each created with
// a .gitkeep. SQLite's database lives in the per-user state directory, so no
// repo-local data/ directory is scaffolded.
func scaffoldDirs() []string {
	return []string{"domain", "infrastructure", "lib"}
}

// ensureEmptyDirs creates the empty scaffold directories worth committing,
// each with a .gitkeep file unless one already exists.
func ensureEmptyDirs(svc *generator.Service, root string, names []string, opts generator.Options) ([]generator.Action, error) {
	var actions []generator.Action

	for _, name := range names {
		dir := filepath.Join(root, name)

		act, err := svc.Mkdirp(dir, opts)
		if err != nil {
			return actions, err
		}

		if act != nil {
			actions = append(actions, *act)
		}

		keep := filepath.Join(dir, ".gitkeep")
		if _, err := os.Stat(keep); err == nil {
			continue
		}

		entry, err := svc.WriteRaw(keep, []byte{}, opts)
		if err != nil {
			return actions, err
		}

		actions = append(actions, entry)
	}

	return actions, nil
}

// fileSpec is a template→target rendering job.
type fileSpec struct {
	template, target string
}

// coreFiles is the always-generated set. Log config is not templated;
// it's published verbatim from hex/log/provider.Configs() by
// publishFrameworkConfigs.
func coreFiles(cfg initConfig) []fileSpec {
	files := []fileSpec{
		{"templates/init/main.go.tmpl", filepath.Join(cfg.Directory, "main.go")},
		{"templates/init/boot.go.tmpl", filepath.Join(cfg.Directory, "app", "boot.go")},
		{"templates/init/root.go.tmpl", filepath.Join(cfg.Directory, "app", "command", "root.go")},
		{"templates/init/build.go.tmpl", filepath.Join(cfg.Directory, "app", "build", "build.go")},
		{"templates/init/config.toml.tmpl", filepath.Join(cfg.Directory, "config", "app.toml")},
		{"templates/init/schema.cue.tmpl", filepath.Join(cfg.Directory, "config", "schema.cue")},
		{"templates/init/config_embed.go.tmpl", filepath.Join(cfg.Directory, "config", "config.go")},
		{"templates/init/provider_config.go.tmpl", filepath.Join(cfg.Directory, "app", "provider", "config.go")},
		{"templates/init/provider_log.go.tmpl", filepath.Join(cfg.Directory, "app", "provider", "log.go")},
		{"templates/init/provider_lua.go.tmpl", filepath.Join(cfg.Directory, "app", "provider", "lua.go")},
	}

	if cfg.Repl {
		files = append(files,
			fileSpec{"templates/init/provider_repl.go.tmpl", filepath.Join(cfg.Directory, "app", "provider", "repl.go")},
			fileSpec{"templates/init/provider_repl_bindings.go.tmpl", filepath.Join(cfg.Directory, "app", "provider", "repl_bindings.go")},
		)
	}

	return append(files, []fileSpec{
		{"templates/init/justfile.tmpl", filepath.Join(cfg.Directory, "justfile")},
		{"templates/init/gitignore.tmpl", filepath.Join(cfg.Directory, ".gitignore")},
		{"templates/init/env.dist.tmpl", filepath.Join(cfg.Directory, ".env.dist")},
		{"templates/init/README.md.tmpl", filepath.Join(cfg.Directory, "README.md")},
		{"templates/init/AGENTS.md.tmpl", filepath.Join(cfg.Directory, "AGENTS.md")},
		{"templates/init/go.mod.tmpl", filepath.Join(cfg.Directory, "go.mod")},
		{"templates/init/database_seeder.go.tmpl", filepath.Join(cfg.Directory, "database", "seeders", "database_seeder.go")},
		{"templates/init/seed.go.tmpl", filepath.Join(cfg.Directory, "app", "command", "seed.go")},
		{"templates/init/air.toml.tmpl", filepath.Join(cfg.Directory, ".air.toml")},
	}...)
}

// publishFrameworkConfigs copies the config files that each enabled
// framework provider ships (via its Configs() fs.FS) into the
// consumer's config/ directory. Files with per-app content — the
// database dsn, the telemetry service_name — are still emitted from
// templates because they need per-app substitution; publish covers
// the universal-defaults cases.
func publishFrameworkConfigs(svc *generator.Service, cfg initConfig, opts generator.Options) ([]generator.Action, error) {
	var actions []generator.Action

	confDir := filepath.Join(cfg.Directory, "config")

	// Log always publishes (log provider is always registered).
	acts, err := svc.PublishAll(logprovider.Configs(), ".toml", confDir, opts)
	actions = append(actions, acts...)

	if err != nil {
		return actions, err
	}

	// Lua publishes the REPL config when the REPL surface is enabled.
	if cfg.Repl {
		acts, err = svc.PublishAll(luaprovider.Configs(), ".toml", confDir, opts)
		actions = append(actions, acts...)

		if err != nil {
			return actions, err
		}
	}

	// Cache: universal defaults, no per-app content.
	if cfg.Cache {
		acts, err = svc.PublishAll(cacheprovider.Configs(), ".toml", confDir, opts)
		actions = append(actions, acts...)

		if err != nil {
			return actions, err
		}
	}

	// Web: universal defaults, no per-app content.
	if cfg.Web {
		acts, err = svc.PublishAll(webprovider.Configs(), ".toml", confDir, opts)
		actions = append(actions, acts...)

		if err != nil {
			return actions, err
		}
	}

	// AI: nothing published — the consumer's ai.toml is
	// template-generated with per-app provider + model. The framework's
	// ai.toml stays as a fallback via Config Sources.

	// CUE schemas are NOT published — they stay in the framework
	// module's Configs() and are read at runtime via Sources. Consumer
	// adds their own per-namespace constraints in config/schema.cue.

	return actions, nil
}

func databaseFiles(cfg initConfig) []fileSpec {
	return []fileSpec{
		{"templates/init/database_provider.go.tmpl", filepath.Join(cfg.Directory, "app", "provider", "database.go")},
		{"templates/init/database.toml.tmpl", filepath.Join(cfg.Directory, "config", "database.toml")},
		{"templates/init/db_migrations.go.tmpl", filepath.Join(cfg.Directory, "database", "migrations.go")},
		{"templates/init/initial_migration.up.sql.tmpl", filepath.Join(cfg.Directory, "database", "migrations", "00000000000000_init.up.sql")},
		{"templates/init/initial_migration.down.sql.tmpl", filepath.Join(cfg.Directory, "database", "migrations", "00000000000000_init.down.sql")},
	}
}

// frontendFiles emits the frontend source tree under web/ plus the provider
// wiring that mounts its dist/web build. Shared between js and ts modes; the
// TS-only files are gated inside the templates via .FrontendTS.
func frontendFiles(cfg initConfig) []fileSpec {
	specs := make([]fileSpec, 0, 16)

	for _, spec := range makefrontend.FileSpecs(cfg.frontendOptions()) {
		specs = append(specs, fileSpec{spec.Template, spec.Target})
	}

	return specs
}

// componentFiles returns the templates for an opt-in component. Config
// TOMLs for cache/web are NOT emitted here — they're published from
// each framework provider's Configs() in publishFrameworkConfigs.
// Telemetry and queue keep templated TOMLs because they carry per-app
// values (service_name / driver choice).
func componentFiles(name string, cfg initConfig) []fileSpec {
	base := "templates/init/components/" + name
	provDir := filepath.Join(cfg.Directory, "app", "provider")
	confDir := filepath.Join(cfg.Directory, "config")

	specs := []fileSpec{
		{base + "/provider.go.tmpl", filepath.Join(provDir, name+".go")},
	}

	// Config file per namespace read by the provider. Filename matches
	// the namespace hex/config parses out (namespace = filename minus
	// .toml).
	switch name {
	case "queue":
		specs = append(specs, fileSpec{base + "/config.toml.tmpl", filepath.Join(confDir, "queue.toml")})
	case "telemetry":
		specs = append(specs, fileSpec{base + "/config.toml.tmpl", filepath.Join(confDir, "telemetry.toml")})
	case "web":
		// Routes provider for app-owned HTTP routes; controllers live
		// in app/controller/ and are wired via hex make controller.
		specs = append(specs,
			fileSpec{base + "/routes.go.tmpl", filepath.Join(provDir, "routes.go")},
			fileSpec{"templates/init/controller.go.tmpl", filepath.Join(cfg.Directory, "app", "controller", "controller.go")},
		)
	case "ai":
		specs = append(specs, fileSpec{base + "/config.toml.tmpl", filepath.Join(confDir, "ai.toml")})
	}

	// Extra assets per component.
	switch name {
	case "policy":
		specs = append(specs,
			fileSpec{base + "/rbac_model.conf.tmpl", filepath.Join(cfg.Directory, "policy", "rbac_model.conf")},
			fileSpec{base + "/rbac_policy.csv.tmpl", filepath.Join(cfg.Directory, "policy", "rbac_policy.csv")},
			fileSpec{base + "/policy.go.tmpl", filepath.Join(cfg.Directory, "policy", "policy.go")},
		)
	case "i18n":
		specs = append(specs,
			fileSpec{base + "/messages_en.po.tmpl", filepath.Join(cfg.Directory, "locales", "en", "LC_MESSAGES", "messages.po")},
			fileSpec{base + "/locales.go.tmpl", filepath.Join(cfg.Directory, "locales", "locales.go")},
		)
	case "featureflag":
		specs = append(specs,
			fileSpec{base + "/flags.yaml.tmpl", filepath.Join(cfg.Directory, "flags", "flags.yaml")},
			fileSpec{base + "/flags.go.tmpl", filepath.Join(cfg.Directory, "flags", "flags.go")},
		)
	}

	return specs
}

func printInitSuccess(cmd *cobra.Command, cfg initConfig) {
	rel := cfg.Directory
	if cwd, err := os.Getwd(); err == nil {
		if r, rerr := filepath.Rel(cwd, cfg.Directory); rerr == nil {
			rel = r
		}
	}

	out := cmd.OutOrStdout()

	// The success banner is best-effort: cobra owns the writer and
	// there is no error channel back to RunE from here.
	_, _ = fmt.Fprintln(out)
	_, _ = fmt.Fprintln(out, "hex project created at", rel)
	_, _ = fmt.Fprintln(out)
	_, _ = fmt.Fprintln(out, "Next steps:")

	if rel != "." {
		_, _ = fmt.Fprintln(out, "  cd", rel)
	}

	_, _ = fmt.Fprintln(out, "  go mod tidy")
	_, _ = fmt.Fprintln(out, "  go run .")
	_, _ = fmt.Fprintln(out)
}

// -- default helpers -----------------------------------------------------

func defaultModulePath(name string) string {
	u, err := user.Current()
	if err != nil || u.Username == "" {
		return "example.com/" + name
	}

	return "github.com/" + u.Username + "/" + name
}

// goModuleVersion formats a Hex release version for a go.mod require
// directive. build.Version may be supplied with or without the leading "v".
func goModuleVersion(version string) string {
	return "v" + strings.TrimPrefix(version, "v")
}

func runningGoVersion() string {
	return "1.26"
}

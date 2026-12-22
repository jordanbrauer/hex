package make_test

import (
	"bytes"
	_ "embed"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/jordanbrauer/hex/crypt"
	"github.com/jordanbrauer/hex/hextest"

	initcmd "github.com/jordanbrauer/hex/cmd/hex/app/command/init"
	makeauth "github.com/jordanbrauer/hex/cmd/hex/app/command/make/auth"
	cliappprovider "github.com/jordanbrauer/hex/cmd/hex/app/provider"
	"github.com/jordanbrauer/hex/cmd/hex/domain/generator"
)

//go:embed testdata/auth/generated_auth_test.go
var generatedAuthTest string

//go:embed testdata/auth/generated_frontend_csrf_test.go
var generatedFrontendCSRFTest string

//go:embed testdata/auth/generated_rbac_test.go
var generatedRBACTest string

func runInitForAuth(t *testing.T, flags ...string) string {
	t.Helper()

	dir := t.TempDir()
	t.Chdir(dir)

	app := hextest.NewApp(t, cliappprovider.Generator())
	cmd := initcmd.New(app)
	cmd.SetOut(io.Discard)
	cmd.SetErr(io.Discard)
	cmd.SilenceErrors = true
	cmd.SilenceUsage = true
	cmd.SetArgs(append([]string{"demo", "--yes", "--module", "example.com/demo"}, flags...))

	if err := cmd.ExecuteContext(t.Context()); err != nil {
		t.Fatalf("hex init %v: %v", flags, err)
	}

	project := filepath.Join(dir, "demo")
	t.Chdir(project)

	return project
}

func runAuthCmd(t *testing.T, args ...string) (string, error) {
	t.Helper()

	cmd := makeauth.New(newApp(t))

	var out strings.Builder

	cmd.SetOut(&out)
	cmd.SetErr(io.Discard)
	cmd.SilenceErrors = true
	cmd.SilenceUsage = true
	cmd.SetArgs(args)

	err := cmd.ExecuteContext(t.Context())

	return out.String(), err
}

func TestMakeAuth_scaffoldsSafeSessionAuthAndWiresMarkers(t *testing.T) {
	project := runInitForAuth(t, "--web")
	before := tree(t, project)

	out, err := runAuthCmd(t)
	if err != nil {
		t.Fatalf("make auth: %v", err)
	}

	assertAuthFilesCreated(t, project, before)
	mustContain(t, "report", out, "domain/user/user.go", "app/provider/auth.go", "registered auth providers")

	userSrc := mustRead(t, project, "domain/user/user.go")
	mustContain(t, "user model", userSrc,
		`PasswordHash string`,
		`httpx:"-" lua:"-" cli:"-" db:"password_hash" json:"-" yaml:"-" toml:"-"`,
		`Email`,
		`validate:"required,email"`,
	)
	mustNotContain(t, "no roles by default", userSrc, "Roles string", `db:"roles"`)

	modelsSrc := mustRead(t, project, "app/provider/models.go")
	mustContain(t, "catalog", modelsSrc,
		`"example.com/demo/domain/user"`,
		`model.Define[user.User](model.WithoutDefaultActions())`,
		"// hex:models",
	)

	boot := mustRead(t, project, "app/boot.go")
	mustContain(t, "boot", boot, "provider.Models(),", "provider.Session(),", "provider.Crypt(),", "provider.Auth(),", "provider.AuthRoutes(),")
	mustWireAbove(t, "app/boot.go", boot, "provider.Auth(),", "// hex:providers")

	configSrc := mustRead(t, project, "app/provider/config.go")
	mustContain(t, "config sources", configSrc, "authprovider.Configs(),", "sessionprovider.Configs(),", "cryptprovider.Configs(),")

	authConfig := mustRead(t, project, "config/auth.toml")
	mustContain(t, "auth config", authConfig, `guard = "session"`, `provider = "custom"`)

	authProvider := mustRead(t, project, "app/provider/auth.go")
	mustContain(t, "auth provider", authProvider,
		"func Session()", "func Crypt()", "func Auth()", "func AuthRoutes()", "func Authorizer()",
		"auth.UserProvider[user.User]", "auth.PasswordProvider[user.User]",
		"Factory:", "Custom apps can replace this",
		`e.POST("/login"`, `e.POST("/logout"`, `e.GET("/me"`,
		"csrf.New", "services.Require()", "services.Optional()",
	)
	mustNotContain(t, "no UI endpoints", authProvider, "/register", "/reset", "/change-password")

	controllerSrc := mustRead(t, project, "app/controller/auth.go")
	mustContain(t, "controller", controllerSrc, "func (a *Auth) Login", "func (a *Auth) Logout", "func (a *Auth) Me", "auth.CheckNamed")

	adapter := mustRead(t, project, "infrastructure/sqlite/user_auth_repository.go")
	mustContain(t, "adapter", adapter,
		"func (r *UserAuthRepository) FindByID",
		"func (r *UserAuthRepository) Authenticate",
		"func (r *UserAuthRepository) SetPasswordHash",
		"hash.VerifyPassword",
		"auth.UserProvider[user.User]",
		"auth.PasswordProvider[user.User]",
	)

	root := mustRead(t, project, "app/command/root.go")
	mustContain(t, "root", root, "cryptprovider.KeyCommand(),", "user.Root(app),")
	mustWireAbove(t, "app/command/root.go", root, "cryptprovider.KeyCommand(),", "// hex:commands")

	createCmd := mustRead(t, project, "app/command/user/create.go")
	mustContain(t, "user create", createCmd, `Use:   "create"`, "--password-stdin", "hash.HashPassword", "readPassword")
	mustNotContain(t, "no password flag", createCmd, `"password"`)
	mustNotContain(t, "no roles claim in user create", createCmd, "roles []string", "var roles", "repo.Create(ctx, email, encoded, roles)")
	mustNotContain(t, "no roles claim in auth repository", adapter, "roles []string", "_ = roles")

	up := mustGlob(t, project, "database/migrations/*_create_users.up.sql")
	down := mustGlob(t, project, "database/migrations/*_create_users.down.sql")
	if len(up) != 1 || len(down) != 1 {
		t.Fatalf("users migrations = %v/%v, want one up/down pair", up, down)
	}

	upSrc := mustRead(t, project, filepath.Join("database/migrations", up[0]))
	mustContain(t, "users migration", upSrc,
		"CREATE TABLE IF NOT EXISTS users (",
		"id TEXT PRIMARY KEY NOT NULL",
		"email TEXT NOT NULL UNIQUE",
		"password_hash TEXT NOT NULL",
		"created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP",
	)
	mustNotContain(t, "no normalized RBAC", upSrc, "user_roles", "role_user")

	sessionsUp := mustGlob(t, project, "database/migrations/*_create_sessions.up.sql")
	if len(sessionsUp) != 1 {
		t.Fatalf("sessions migrations = %v, want one", sessionsUp)
	}

	if _, err := os.Stat(filepath.Join(project, "app", "repl")); !os.IsNotExist(err) {
		t.Errorf("auth scaffold generated app/repl scripts: %v", err)
	}

	assertNoRBACArtifacts(t, project, up[0])

	assertGoFormatted(t, project)
}

func assertNoRBACArtifacts(t *testing.T, project, usersUp string) {
	t.Helper()

	for _, rel := range []string{
		"app/provider/rbac.go",
		"app/command/rbac/root.go",
	} {
		if _, err := os.Stat(filepath.Join(project, rel)); !os.IsNotExist(err) {
			t.Errorf("default auth generated %s (err=%v)", rel, err)
		}
	}

	if rbacMigrations, err := filepath.Glob(filepath.Join(project, "database/migrations/*_create_authz_rules.up.sql")); err != nil {
		t.Fatalf("glob authz migrations: %v", err)
	} else if len(rbacMigrations) != 0 {
		t.Errorf("default auth generated authz_rules migration: %v", rbacMigrations)
	}

	for rel, unwanted := range map[string][]string{
		"app/boot.go":                                   {"provider.RBAC(),"},
		"app/command/root.go":                           {"rbac.Root(app),", "app/command/rbac", "hex/auth/rbac"},
		"app/provider/config.go":                        {"rbacprovider.Configs(),", "hex/auth/rbac/provider"},
		"config/auth.toml":                              {"[rbac]"},
		"app/provider/auth.go":                          {"hex/auth/rbac", "rbac.Named", "rbac.Collection", "rbac.Authorize", "rbac.Require"},
		"infrastructure/sqlite/user_auth_repository.go": {"hex/policy/sql", "auth/rbac"},
		filepath.Join("database/migrations", usersUp):   {"roles", "user_roles"},
	} {
		mustNotContain(t, "no-RBAC scaffold "+rel, mustRead(t, project, rel), unwanted...)
	}
}

func assertAuthFilesCreated(t *testing.T, project string, before map[string]string) {
	t.Helper()

	for _, rel := range []string{
		"domain/user/user.go",
		"infrastructure/sqlite/user_auth_repository.go",
		"app/provider/auth.go",
		"app/controller/auth.go",
		"config/auth.toml",
		"app/command/user/root.go",
		"app/command/user/create.go",
		"app/provider/models.go",
	} {
		if _, err := os.Stat(filepath.Join(project, rel)); err != nil {
			t.Errorf("missing generated %s: %v", rel, err)
		}

		if bytes.Equal([]byte(mustRead(t, project, rel)), []byte(before[rel])) {
			t.Errorf("%s unchanged from before", rel)
		}
	}
}

func assertRBACWiring(t *testing.T, project, usersUp, authzUp string) {
	t.Helper()

	authConfig := mustRead(t, project, "config/auth.toml")
	mustContain(t, "rbac config section", authConfig, "[rbac]", "enabled = true")

	rbacProvider := mustRead(t, project, "app/provider/rbac.go")
	mustContain(t, "rbac provider wiring", rbacProvider,
		"func RBAC()",
		`"github.com/jordanbrauer/hex/auth/rbac/provider"`,
		`Namespace: "auth.rbac"`,
	)

	authProvider := mustRead(t, project, "app/provider/auth.go")
	mustContain(t, "rbac authorizer helpers", authProvider,
		`"github.com/jordanbrauer/hex/auth/rbac"`,
		"func Authorizer()",
		"rbac.Named(\"users\", \"manage\")",
		"rbac.Collection(\"users\", \"view\")",
		"rbac.Authorize(ctx, principal, \"users\", \"view\")",
		"rbac.Require(ctx, principal, \"users\", \"delete\")",
		"principal.ID == u.ID",
	)
	mustNotContain(t, "rbac authorizer keeps typed spine", authProvider, "AnyRole(\"admin\")")

	rbacCmd := mustRead(t, project, "app/command/rbac/root.go")
	mustContain(t, "rbac CLI", rbacCmd,
		"func Root(app *hex.App)",
		`Use:   "assign <subject> <role>"`,
		`Use:   "remove <subject> <role>"`,
		`Use:   "grant <subject> <resource> <action>"`,
		`Use:   "revoke <subject> <resource> <action>"`,
		`Use:   "list <subject>"`,
		"AssignRole",
		"RemoveRole",
		"Grant",
		"Revoke",
		"Roles",
		"Permissions",
		"provider.DefaultServiceBinding",
	)

	boot := mustRead(t, project, "app/boot.go")
	mustContain(t, "boot rbac", boot,
		"provider.Models(),",
		"provider.Session(),",
		"provider.Crypt(),",
		"provider.RBAC(),",
		"provider.Auth(),",
		"provider.AuthRoutes(),",
	)
	if rbacAt, authAt := strings.Index(boot, "provider.RBAC(),"), strings.Index(boot, "provider.Auth(),"); rbacAt < 0 || authAt < 0 || rbacAt > authAt {
		t.Errorf("boot must register provider.RBAC() before provider.Auth():\n%s", boot)
	}
	mustWireAbove(t, "app/boot.go", boot, "provider.Auth(),", "// hex:providers")

	configSrc := mustRead(t, project, "app/provider/config.go")
	mustContain(t, "rbac config sources", configSrc,
		"rbacprovider.Configs(),",
		`rbacprovider "github.com/jordanbrauer/hex/auth/rbac/provider"`,
	)

	root := mustRead(t, project, "app/command/root.go")
	mustContain(t, "root rbac", root,
		"rbac.Root(app),",
		`"example.com/demo/app/command/rbac"`,
	)
	mustWireAbove(t, "app/command/root.go", root, "rbac.Root(app),", "// hex:commands")

	for _, rel := range []string{
		"domain/user/user.go",
		"infrastructure/sqlite/user_auth_repository.go",
		"app/provider/auth.go",
		"app/provider/rbac.go",
		"app/controller/auth.go",
		"config/auth.toml",
		"app/command/user/root.go",
		"app/command/user/create.go",
		"app/command/rbac/root.go",
		filepath.Join("database/migrations", usersUp),
		filepath.Join("database/migrations", authzUp),
	} {
		src := mustRead(t, project, rel)
		mustNotContain(t, "no forbidden RBAC/roles artifacts in "+rel, src,
			"user_roles", "casbin_rule", `db:"roles"`,
		)
	}

}

func TestMakeAuth_rbacScaffoldsManagedRBACAndWiresMarkers(t *testing.T) {
	project := runInitForAuth(t, "--web")

	out, err := runAuthCmd(t, "--rbac")
	if err != nil {
		t.Fatalf("make auth --rbac: %v", err)
	}

	mustContain(t, "rbac report", out,
		"app/provider/rbac.go",
		"app/command/rbac/root.go",
		"create_authz_rules",
		"registered auth and RBAC providers",
	)

	userSrc := mustRead(t, project, "domain/user/user.go")
	mustNotContain(t, "no roles column", userSrc, "Roles string", "db:\"roles\"")

	up := mustGlob(t, project, "database/migrations/*_create_users.up.sql")
	mustNotContain(t, "no roles in users migration", mustRead(t, project, filepath.Join("database/migrations", up[0])), "roles")

	authzUp := mustGlob(t, project, "database/migrations/*_create_authz_rules.up.sql")
	authzDown := mustGlob(t, project, "database/migrations/*_create_authz_rules.down.sql")
	if len(authzUp) != 1 || len(authzDown) != 1 {
		t.Fatalf("authz_rules migrations = %v/%v, want one up/down pair", authzUp, authzDown)
	}

	authzUpSrc := mustRead(t, project, filepath.Join("database/migrations", authzUp[0]))
	mustContain(t, "authz_rules migration", authzUpSrc,
		"CREATE TABLE IF NOT EXISTS authz_rules",
		"kind",
		"subject",
		"object",
		"action",
		"effect",
	)
	mustNotContain(t, "neutral authz schema", authzUpSrc, "casbin_rule", "ptype", " v0", "user_roles")
	mustContain(t, "authz_rules down migration", mustRead(t, project, filepath.Join("database/migrations", authzDown[0])), "DROP TABLE IF EXISTS authz_rules")

	assertRBACWiring(t, project, up[0], authzUp[0])

	assertGoFormatted(t, project)
}

func TestMakeAuth_rbacForcedRerunIsIdempotent(t *testing.T) {
	project := runInitForAuth(t, "--web")

	if _, err := runAuthCmd(t, "--rbac"); err != nil {
		t.Fatalf("first make auth --rbac: %v", err)
	}

	if _, err := runAuthCmd(t, "--rbac", "--force"); err != nil {
		t.Fatalf("forced rbac rerun: %v", err)
	}

	for rel, lines := range map[string][]string{
		"app/boot.go":            {"provider.RBAC(),", "provider.Auth(),", "provider.AuthRoutes(),"},
		"app/command/root.go":    {"rbac.Root(app),", "user.Root(app),", "cryptprovider.KeyCommand(),"},
		"app/provider/config.go": {"rbacprovider.Configs(),", `"github.com/jordanbrauer/hex/auth/rbac/provider"`},
		"app/provider/auth.go":   {`"github.com/jordanbrauer/hex/auth/rbac"`},
	} {
		src := mustRead(t, project, rel)
		for _, line := range lines {
			if got := strings.Count(src, line); got != 1 {
				t.Errorf("%s contains %d %q after forced rerun, want 1", rel, got, line)
			}
		}
	}

	if got := mustGlob(t, project, "database/migrations/*_create_authz_rules.up.sql"); len(got) != 1 {
		t.Errorf("authz_rules up migrations after rerun = %v, want 1", got)
	}

	assertGoFormatted(t, project)
}

func TestMakeAuth_rbacUpgradesExistingAuthBeforeAuthProvider(t *testing.T) {
	project := runInitForAuth(t, "--web")

	if _, err := runAuthCmd(t); err != nil {
		t.Fatalf("initial make auth: %v", err)
	}

	if _, err := runAuthCmd(t, "--rbac", "--force"); err != nil {
		t.Fatalf("make auth --rbac --force: %v", err)
	}

	boot := mustRead(t, project, "app/boot.go")
	for _, line := range []string{"provider.RBAC(),", "provider.Auth()", "provider.AuthRoutes(),"} {
		if got := strings.Count(boot, line); got != 1 {
			t.Errorf("boot contains %d %q after RBAC upgrade, want 1", got, line)
		}
	}

	if rbacAt, authAt := strings.Index(boot, "provider.RBAC(),"), strings.Index(boot, "provider.Auth(),"); rbacAt < 0 || authAt < 0 || rbacAt > authAt {
		t.Errorf("boot must place provider.RBAC() before provider.Auth():\n%s", boot)
	}

	configSrc := mustRead(t, project, "app/provider/config.go")
	if got := strings.Count(configSrc, "rbacprovider.Configs(),"); got != 1 {
		t.Errorf("config contains %d rbacprovider.Configs(), want 1", got)
	}

	root := mustRead(t, project, "app/command/root.go")
	if got := strings.Count(root, "rbac.Root(app),"); got != 1 {
		t.Errorf("root contains %d rbac.Root(app), want 1", got)
	}

	mustContain(t, "upgraded rbac config", mustRead(t, project, "config/auth.toml"), "[rbac]", "enabled = true")
	mustContain(t, "upgraded rbac authorizer", mustRead(t, project, "app/provider/auth.go"), "rbac.Named", "rbac.Collection", "rbac.Authorize")

	if got := mustGlob(t, project, "database/migrations/*_create_authz_rules.up.sql"); len(got) != 1 {
		t.Errorf("authz_rules migrations = %v, want 1", got)
	}

	if got := mustGlob(t, project, "database/migrations/*_create_users.up.sql"); len(got) != 1 {
		t.Errorf("users migrations = %v, want 1", got)
	}

	assertGoFormatted(t, project)
}

func TestMakeAuth_rbacDryRunPreflightAndDatabaseRequirement(t *testing.T) {
	t.Run("dry run reports rbac and leaves tree untouched", func(t *testing.T) {
		project := runInitForAuth(t, "--web")
		before := tree(t, project)

		out, err := runAuthCmd(t, "--rbac", "--dry-run")
		if err != nil {
			t.Fatalf("rbac dry-run: %v", err)
		}

		assertTreeUnchanged(t, project, before)
		mustContain(t, "rbac dry-run", out,
			"app/provider/rbac.go",
			"app/command/rbac/root.go",
			"create_authz_rules",
			"would wire",
		)
	})

	t.Run("missing marker fails before writing", func(t *testing.T) {
		project := runInitForAuth(t, "--web")
		rootPath := filepath.Join(project, "app", "command", "root.go")
		root := strings.ReplaceAll(mustRead(t, project, "app/command/root.go"), "// hex:commands", "")
		if err := os.WriteFile(rootPath, []byte(root), 0o600); err != nil {
			t.Fatalf("write root: %v", err)
		}

		before := tree(t, project)
		_, err := runAuthCmd(t, "--rbac")
		if err == nil || !strings.Contains(err.Error(), "hex:commands") {
			t.Fatalf("make auth --rbac without commands marker = %v, want hex:commands error", err)
		}

		assertTreeUnchanged(t, project, before)
	})

	t.Run("requires a database", func(t *testing.T) {
		project := runInitForAuth(t, "--web", "--db", "none")
		before := tree(t, project)

		_, err := runAuthCmd(t, "--guard", "file", "--rbac")
		if err == nil || !strings.Contains(err.Error(), "database") {
			t.Fatalf("make auth --rbac without database = %v, want database error", err)
		}

		assertTreeUnchanged(t, project, before)
	})

	t.Run("roles flag removed", func(t *testing.T) {
		project := runInitForAuth(t, "--web")
		before := tree(t, project)

		_, err := runAuthCmd(t, "--roles")
		if err == nil || !strings.Contains(err.Error(), "unknown flag") {
			t.Fatalf("make auth --roles = %v, want unknown flag error", err)
		}

		assertTreeUnchanged(t, project, before)
	})
}

func TestMakeAuth_fileGuardWithoutDatabase(t *testing.T) {
	project := runInitForAuth(t, "--web", "--db", "none")

	out, err := runAuthCmd(t, "--guard", "file")
	if err != nil {
		t.Fatalf("make auth --guard file: %v", err)
	}

	authConfig := mustRead(t, project, "config/auth.toml")
	mustContain(t, "file config", authConfig, `guard = "file"`, `provider = "file"`)

	htpasswd := filepath.Join(project, "config", "users.htpasswd")
	info, err := os.Stat(htpasswd)
	if err != nil {
		t.Fatalf("stat htpasswd: %v", err)
	}

	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Errorf("htpasswd mode = %o, want 600", perm)
	}

	data := mustRead(t, project, "config/users.htpasswd")
	mustContain(t, "htpasswd", data, ":$argon2id$")
	mustContain(t, "htpasswd notice", out, "generated password")
	mustContain(t, "gitignore", mustRead(t, project, ".gitignore"), "/config/users.htpasswd")

	if sessions, err := filepath.Glob(filepath.Join(project, "database/migrations/*_create_sessions.up.sql")); err != nil {
		t.Fatalf("glob sessions: %v", err)
	} else if len(sessions) != 0 {
		t.Errorf("no-database scaffold generated sessions migration: %v", sessions)
	}
}

func TestMakeAuth_basicGuardConfig(t *testing.T) {
	project := runInitForAuth(t, "--web")

	if _, err := runAuthCmd(t, "--guard", "basic"); err != nil {
		t.Fatalf("make auth --guard basic: %v", err)
	}

	mustContain(t, "basic config", mustRead(t, project, "config/auth.toml"), `guard = "basic"`, `provider = "custom"`)
	if _, err := os.Stat(filepath.Join(project, "config", "users.htpasswd")); !os.IsNotExist(err) {
		t.Errorf("basic guard emitted users.htpasswd (err=%v)", err)
	}
}

func TestMakeAuth_dryRunAndPreflightLeaveTreeUntouched(t *testing.T) {
	project := runInitForAuth(t, "--web")
	before := tree(t, project)

	out, err := runAuthCmd(t, "--dry-run")
	if err != nil {
		t.Fatalf("dry-run: %v", err)
	}

	assertTreeUnchanged(t, project, before)
	mustContain(t, "dry-run", out, "would create", "domain/user/user.go", "would wire", "app/boot.go")

	boot := strings.ReplaceAll(mustRead(t, project, "app/boot.go"), "// hex:providers", "")
	writeFiles(t, project, map[string]string{"app/boot.go": boot})
	broken := tree(t, project)

	_, err = runAuthCmd(t)
	if err == nil || !strings.Contains(err.Error(), "hex:providers") {
		t.Fatalf("broken marker run = %v, want marker error", err)
	}

	assertTreeUnchanged(t, project, broken)
}

func TestMakeAuth_withFrontendInjectsCSRFMetaFormsAndHelpers(t *testing.T) {
	for _, tc := range []struct {
		name       string
		flags      []string
		home       string
		layout     string
		csrfSource string
		field      string
	}{
		{
			name:       "gotmpl ts",
			flags:      []string{"--web", "--frontend", "ts"},
			home:       "web/views/pages/home.gotmpl",
			layout:     "web/views/layouts/main.gotmpl",
			csrfSource: "web/resources/js/csrf.ts",
			field:      "{{ csrfField }}",
		},
		{
			name:       "pug js",
			flags:      []string{"--web", "--frontend", "js", "--templating", "jade"},
			home:       "web/views/pages/home.pug",
			layout:     "web/views/layouts/main.pug",
			csrfSource: "web/resources/js/csrf.js",
			field:      "!= csrfField()",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			project := runInitForAuth(t, tc.flags...)
			if _, err := runAuthCmd(t); err != nil {
				t.Fatalf("make auth: %v", err)
			}

			home := mustRead(t, project, tc.home)
			mustContain(t, tc.home, home,
				`action="/login"`, `action="/logout"`, `name="identifier"`, `name="password"`, "hex:auth-forms")
			if got := strings.Count(home, tc.field); got != 2 {
				t.Errorf("%s csrf field count = %d, want 2:\n%s", tc.home, got, home)
			}

			layout := mustRead(t, project, tc.layout)
			if strings.Contains(tc.layout, ".pug") {
				mustContain(t, tc.layout, layout, `meta(name="csrf-token" content=csrfToken())`)
			} else {
				mustContain(t, tc.layout, layout, `<meta name="csrf-token" content="{{ csrfToken }}">`)
			}

			helper := mustRead(t, project, tc.csrfSource)
			mustContain(t, tc.csrfSource, helper,
				"X-CSRF-Token", "X-XSRF-TOKEN", "__Host-XSRF-TOKEN", "htmx:configRequest", "csrfFetch")

			// Forced rerun stays idempotent: forms are not duplicated.
			if _, err := runAuthCmd(t, "--force"); err != nil {
				t.Fatalf("forced rerun: %v", err)
			}

			if got := strings.Count(mustRead(t, project, tc.home), `action="/login"`); got != 1 {
				t.Errorf("%s login forms after rerun = %d, want 1", tc.home, got)
			}
		})
	}
}

func TestMakeAuth_frontendWithoutMarkerFailsBeforeWriting(t *testing.T) {
	project := runInitForAuth(t, "--web", "--frontend", "ts")

	homePath := filepath.Join(project, "web", "views", "pages", "home.gotmpl")
	home := strings.ReplaceAll(mustRead(t, project, "web/views/pages/home.gotmpl"), "<!-- hex:auth-forms -->", "")
	if err := os.WriteFile(homePath, []byte(home), 0o600); err != nil {
		t.Fatalf("write home: %v", err)
	}

	before := tree(t, project)
	_, err := runAuthCmd(t)
	if err == nil || !strings.Contains(err.Error(), "hex:auth-forms") {
		t.Fatalf("make auth without frontend marker = %v, want hex:auth-forms error", err)
	}

	assertTreeUnchanged(t, project, before)
}

func TestMakeAuth_forcedRerunIsIdempotentAndKeepsMigrations(t *testing.T) {
	project := runInitForAuth(t, "--web")

	if _, err := runAuthCmd(t); err != nil {
		t.Fatalf("first make auth: %v", err)
	}

	upsBefore := mustGlob(t, project, "database/migrations/*_create_users.up.sql")

	// Unforced rerun fails cleanly without writing.
	before := tree(t, project)
	if _, err := runAuthCmd(t); !errors.Is(err, generator.ErrTargetExists) {
		t.Fatalf("unforced rerun = %v, want ErrTargetExists", err)
	}

	assertTreeUnchanged(t, project, before)

	if _, err := runAuthCmd(t, "--force"); err != nil {
		t.Fatalf("forced rerun: %v", err)
	}

	boot := mustRead(t, project, "app/boot.go")
	for _, line := range []string{"provider.Models(),", "provider.Session(),", "provider.Crypt(),", "provider.Auth(),", "provider.AuthRoutes(),"} {
		if got := strings.Count(boot, line); got != 1 {
			t.Errorf("boot contains %d %q after forced rerun, want 1", got, line)
		}
	}

	root := mustRead(t, project, "app/command/root.go")
	if got := strings.Count(root, "cryptprovider.KeyCommand(),"); got != 1 {
		t.Errorf("root contains %d key commands, want 1", got)
	}

	if got := strings.Count(root, "user.Root(app),"); got != 1 {
		t.Errorf("root contains %d user commands, want 1", got)
	}

	configSrc := mustRead(t, project, "app/provider/config.go")
	for _, importPath := range []string{`"github.com/jordanbrauer/hex/auth/provider"`, `"github.com/jordanbrauer/hex/session/provider"`, `"github.com/jordanbrauer/hex/crypt/provider"`} {
		if got := strings.Count(configSrc, importPath); got != 1 {
			t.Errorf("config contains %d imports of %s, want 1", got, importPath)
		}
	}

	modelsSrc := mustRead(t, project, "app/provider/models.go")
	if got := strings.Count(modelsSrc, "model.Define[user.User](model.WithoutDefaultActions())"); got != 1 {
		t.Errorf("models contains %d user definitions, want 1", got)
	}

	upsAfter := mustGlob(t, project, "database/migrations/*_create_users.up.sql")
	if len(upsAfter) != len(upsBefore) {
		t.Errorf("users migrations = %v after rerun, want %v", upsAfter, upsBefore)
	}
}

func TestMakeAuth_generatedAppsCompileBootAndRunFlows(t *testing.T) {
	variants := []struct {
		name     string
		scaffold func(*testing.T) string
		frontend bool
		rbac     bool
	}{
		{
			name:     "session init auth",
			scaffold: func(t *testing.T) string { return runInitForAuth(t, "--auth") },
		},
		{
			name:     "session auth with gotmpl frontend",
			scaffold: func(t *testing.T) string { return runInitForAuth(t, "--auth", "--frontend", "ts") },
			frontend: true,
		},
		{
			name: "session auth with pug frontend",
			scaffold: func(t *testing.T) string {
				return runInitForAuth(t, "--auth", "--frontend", "js", "--templating", "jade")
			},
			frontend: true,
		},
		{
			name:     "session auth rbac",
			scaffold: func(t *testing.T) string { return runInitForAuth(t, "--auth", "--rbac") },
			rbac:     true,
		},
		{
			name:     "file guard no database",
			scaffold: func(t *testing.T) string { return runInitForAuth(t, "--auth", "--guard", "file", "--db", "none") },
		},
		{
			name:     "file guard rbac with database",
			scaffold: func(t *testing.T) string { return runInitForAuth(t, "--auth", "--rbac", "--guard", "file") },
			rbac:     true,
		},
		{
			name: "basic guard via make auth",
			scaffold: func(t *testing.T) string {
				project := runInitForAuth(t, "--web")
				if _, err := runAuthCmd(t, "--guard", "basic"); err != nil {
					t.Fatalf("make auth --guard basic: %v", err)
				}

				return project
			},
		},
		{
			name: "basic guard rbac via make auth",
			scaffold: func(t *testing.T) string {
				project := runInitForAuth(t, "--web")
				if _, err := runAuthCmd(t, "--guard", "basic", "--rbac"); err != nil {
					t.Fatalf("make auth --guard basic --rbac: %v", err)
				}

				return project
			},
			rbac: true,
		},
	}

	for _, variant := range variants {
		t.Run(variant.name, func(t *testing.T) {
			project := variant.scaffold(t)
			prepareGeneratedAuthProject(t, project)
			runGoOnline(t, project, "mod", "tidy")
			runGo(t, project, "build", "-o", "demo", ".")

			assertGeneratedKeyGenerate(t, project)

			createUserWithCLI(t, project, "alice@example.com", "secret123")

			extra := map[string]string{
				"app/generated_auth_test.go": generatedAuthTest,
			}
			if variant.frontend {
				extra["app/generated_frontend_csrf_test.go"] = generatedFrontendCSRFTest
			}
			if variant.rbac {
				extra["app/generated_rbac_test.go"] = generatedRBACTest
			}

			writeFiles(t, project, extra)

			runGo(t, project, "test", "./...")
		})
	}
}

// TestRunGoOnline_preservesModuleProxyForTidy proves the generated-app auth
// harness runs go mod tidy with the caller's module proxy while workspace mode
// stays off, and that runGo keeps GOPROXY disabled for offline build/test.
func TestRunGoOnline_preservesModuleProxyForTidy(t *testing.T) {
	t.Setenv("GOPROXY", "https://proxy.example.invalid")
	t.Setenv("GOWORK", "")
	t.Setenv("GOFLAGS", "-tags=fixture")

	dir := t.TempDir()

	online := strings.Split(strings.TrimSpace(runGoOnline(t, dir, "env", "GOPROXY", "GOWORK", "GOFLAGS")), "\n")
	if len(online) != 3 {
		t.Fatalf("runGoOnline go env output = %q, want 3 lines", online)
	}

	if online[0] != "https://proxy.example.invalid" {
		t.Errorf("runGoOnline GOPROXY = %q, want preserved proxy", online[0])
	}

	if online[1] != "off" {
		t.Errorf("runGoOnline GOWORK = %q, want off", online[1])
	}

	if online[2] != "-mod=mod" {
		t.Errorf("runGoOnline GOFLAGS = %q, want -mod=mod", online[2])
	}

	offline := strings.Split(strings.TrimSpace(runGo(t, dir, "env", "GOPROXY", "GOFLAGS")), "\n")
	if len(offline) != 2 {
		t.Fatalf("runGo go env output = %q, want 2 lines", offline)
	}

	if offline[0] != "off" {
		t.Errorf("runGo GOPROXY = %q, want off", offline[0])
	}

	if offline[1] != "-mod=mod" {
		t.Errorf("runGo GOFLAGS = %q, want -mod=mod", offline[1])
	}
}

func prepareGeneratedAuthProject(t *testing.T, project string) {
	t.Helper()

	_, thisFile, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}

	repo := filepath.Clean(filepath.Join(filepath.Dir(thisFile), "..", "..", "..", "..", ".."))

	gomod := mustRead(t, project, "go.mod")
	lines := strings.Split(gomod, "\n")
	for i, line := range lines {
		if strings.Contains(line, "github.com/jordanbrauer/hex ") {
			lines[i] = "\tgithub.com/jordanbrauer/hex v0.0.0"
		}
	}

	gomod = strings.Join(lines, "\n") + "\nreplace github.com/jordanbrauer/hex => " + repo + "\n"
	writeFiles(t, project, map[string]string{
		"go.mod": gomod,
		"go.sum": mustRead(t, repo, "go.sum"),
	})

	serverToml := mustRead(t, project, "config/server.toml")
	serverToml = strings.Replace(serverToml, `address = ":8080"`, `address = "127.0.0.1:0"`, 1)
	writeFiles(t, project, map[string]string{"config/server.toml": serverToml})

	// Give each generated project its own SQLite file instead of the shared
	// per-user default, so variants cannot observe each other's rows or schema.
	if _, err := os.Stat(filepath.Join(project, "config", "database.toml")); err == nil {
		dbToml := mustRead(t, project, "config/database.toml")
		dbPath := filepath.Join(t.TempDir(), "auth.db")
		dbToml = strings.Replace(dbToml, `dsn    = ""`, fmt.Sprintf("dsn    = %q", dbPath), 1)
		writeFiles(t, project, map[string]string{"config/database.toml": dbToml})
	}
}

func runGeneratedBinary(t *testing.T, project, stdin string, args ...string) (stdout, stderr string, err error) {
	t.Helper()

	cmd := exec.Command(filepath.Join(project, "demo"), args...) //nolint:gosec // G204: fixed generated binary path and test args
	cmd.Dir = project
	cmd.Env = append(os.Environ(), "GOWORK=off")
	cmd.Stdin = strings.NewReader(stdin)

	var out, errOut bytes.Buffer

	cmd.Stdout = &out
	cmd.Stderr = &errOut

	err = cmd.Run()

	return out.String(), errOut.String(), err
}

func assertGeneratedKeyGenerate(t *testing.T, project string) {
	t.Helper()

	stdout, stderr, err := runGeneratedBinary(t, project, "", "key", "generate")
	if err != nil {
		t.Fatalf("key generate: %v\nstderr: %s", err, stderr)
	}

	key := strings.TrimSpace(stdout)
	if _, err := crypt.ParseKey(key); err != nil {
		t.Fatalf("key generate output %q did not parse: %v", key, err)
	}

	if strings.Contains(stderr, key) {
		t.Error("key generate logged the generated key material")
	}
}

func createUserWithCLI(t *testing.T, project, email, password string) {
	t.Helper()
	createUserWithCLIArgs(t, project, password, "user", "create", "--email", email)
}

func createUserWithCLIArgs(t *testing.T, project, password string, args ...string) {
	t.Helper()

	stdout, stderr, err := runGeneratedBinary(t, project, password+"\n", append(args, "--password-stdin")...)
	if err != nil {
		t.Fatalf("%v: %v\nstdout: %s\nstderr: %s", args, err, stdout, stderr)
	}

	if !strings.Contains(stdout, "created user") {
		t.Errorf("%v stdout = %q, want created user", args, stdout)
	}

	for _, out := range []string{stdout, stderr} {
		if strings.Contains(out, password) || strings.Contains(out, "$argon2id$") {
			t.Errorf("%v leaked password/hash in output:\n%s", args, out)
		}
	}
}

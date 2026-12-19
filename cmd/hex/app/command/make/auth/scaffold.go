package auth

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/jordanbrauer/hex/cmd/hex/app/command/make/frontend"
	"github.com/jordanbrauer/hex/cmd/hex/domain/generator"
	hexerrors "github.com/jordanbrauer/hex/errors"
	policysql "github.com/jordanbrauer/hex/policy/sql"
	sessionsql "github.com/jordanbrauer/hex/session/sql"
)

const (
	providersMarker = "// hex:providers"
	commandsMarker  = "// hex:commands"
	modelsMarker    = "// hex:models"
	configAnchor    = "config.Files,"
)

type authData struct {
	ModulePath        string
	Dialect           string
	Guard             string
	Provider          string
	RBAC              bool
	SessionGuard      bool
	HasDatabase       bool
	HtpasswdUser      string
	HtpasswdHash      string
	DomainImportAlias string
	DomainImportPath  string
	ModelDefine       string
}

type migrationColumn struct {
	MigrationColumn string
	Last            bool
}

type migrationSpec struct {
	Timestamp     string
	MigrationName string
	Name          string
	Table         string
	Persisted     []migrationColumn
	Pivots        []migrationColumn
}

type resolvedOptions struct {
	Options
	data          authData
	usersVersion  string
	sesVersion    string
	authzVersion  string
	usersExists   bool
	sessionsExist bool
	authzExists   bool
	htpasswdHash  string
	htpasswdPass  string
	htpasswdUser  string
}

// Generate scaffolds auth into opts.Dir. It preflights every target and marker
// before writing anything: a conflict or unwireable file leaves the tree
// untouched.
func Generate(ctx context.Context, svc *generator.Service, opts Options) (Result, error) {
	resolved, err := resolve(opts)
	if err != nil {
		return Result{}, err
	}

	gopts := opts.Generator
	initDryRun := resolved.Init && gopts.DryRun

	if !initDryRun {
		if err := preflight(svc, resolved); err != nil {
			return Result{}, err
		}
	}

	var actions []generator.Action

	// Reuse the registered auth blueprint for the common app-owned files.
	core, err := svc.Run(ctx, "auth", resolved.Dir, resolved.data, gopts)
	actions = append(actions, core...)

	if err != nil {
		return Result{Actions: actions}, err
	}

	if resolved.RBAC {
		rbacActions, rbacErr := svc.Run(ctx, "auth-rbac", resolved.Dir, resolved.data, gopts)
		actions = append(actions, rbacActions...)

		if rbacErr != nil {
			return Result{Actions: actions}, rbacErr
		}
	}

	// Models catalog: create it when absent, otherwise wire the User define
	// into an existing catalog above // hex:models.
	modelActions, err := scaffoldModels(ctx, svc, resolved, initDryRun, gopts)
	actions = append(actions, modelActions...)

	if err != nil {
		return Result{Actions: actions}, err
	}

	migrationActions, err := scaffoldMigrations(ctx, svc, resolved, initDryRun, gopts)
	actions = append(actions, migrationActions...)

	if err != nil {
		return Result{Actions: actions}, err
	}

	htpasswdActions, created, err := scaffoldHtpasswd(ctx, svc, resolved, initDryRun, gopts)
	actions = append(actions, htpasswdActions...)

	if err != nil {
		return Result{Actions: actions}, err
	}

	ignoreActions, err := ignoreHtpasswd(resolved, gopts)
	actions = append(actions, ignoreActions...)

	if err != nil {
		return Result{Actions: actions}, err
	}

	wiringActions, err := wireProject(svc, resolved, initDryRun, gopts)
	actions = append(actions, wiringActions...)

	if err != nil {
		return Result{Actions: actions}, err
	}

	result := Result{Actions: actions}

	if created && !gopts.DryRun {
		result.HtpasswdUser = resolved.htpasswdUser
		result.HtpasswdPassword = resolved.htpasswdPass
		result.HtpasswdCreated = true
	}

	return result, nil
}

func resolve(opts Options) (resolvedOptions, error) {
	if strings.TrimSpace(opts.Dir) == "" {
		return resolvedOptions{}, errors.New("auth: a target directory is required")
	}

	if strings.TrimSpace(opts.ModulePath) == "" {
		return resolvedOptions{}, errors.New("auth: module path is required")
	}

	guard, err := normalizeGuard(opts.Guard)
	if err != nil {
		return resolvedOptions{}, err
	}

	dialect := strings.ToLower(strings.TrimSpace(opts.Dialect))
	switch dialect {
	case "", "none":
		dialect = "sqlite"
	case "sqlite", "postgres":
	default:
		return resolvedOptions{}, fmt.Errorf("unsupported dialect %q (want sqlite or postgres)", opts.Dialect)
	}

	if !opts.HasDatabase && guard != "file" {
		return resolvedOptions{}, fmt.Errorf("auth: --guard %s requires a configured database (use --guard file or add a database provider)", guard)
	}

	if opts.RBAC && !opts.HasDatabase {
		return resolvedOptions{}, errors.New("auth: --rbac requires a configured database for the authz_rules table")
	}

	providerName := "custom"
	if guard == "file" {
		providerName = "file"
	}

	resolved := resolvedOptions{
		Options:       opts,
		usersExists:   migrationExists(opts.Dir, "create_users"),
		sessionsExist: migrationExists(opts.Dir, "create_sessions"),
		authzExists:   migrationExists(opts.Dir, "create_authz_rules"),
		htpasswdUser:  strings.TrimSpace(opts.HtpasswdUser),
	}
	resolved.Guard = guard
	resolved.Dialect = dialect

	if resolved.htpasswdUser == "" {
		resolved.htpasswdUser = "admin"
	}

	if resolved.Init {
		resolved.usersVersion = "00000000000001"
		resolved.sesVersion = "00000000000002"
		resolved.authzVersion = "00000000000003"
	} else {
		resolved.usersVersion = nextMigrationVersion(opts.Dir, 0)
		resolved.sesVersion = nextMigrationVersion(opts.Dir, time.Second)
		if resolved.sesVersion == resolved.usersVersion {
			resolved.sesVersion = nextMigrationVersionFrom(opts.Dir, resolved.usersVersion)
		}

		if opts.RBAC {
			resolved.authzVersion = nextMigrationVersionFrom(opts.Dir, resolved.sesVersion)
		}
	}

	if guard == "file" {
		password, err := generateFilePassword()
		if err != nil {
			return resolvedOptions{}, err
		}

		hashed, err := hashPassword(password)
		if err != nil {
			return resolvedOptions{}, err
		}

		resolved.htpasswdPass = password
		resolved.htpasswdHash = hashed
	}

	resolved.data = authData{
		ModulePath:        opts.ModulePath,
		Dialect:           dialect,
		Guard:             guard,
		Provider:          providerName,
		RBAC:              opts.RBAC,
		SessionGuard:      guard == "session",
		HasDatabase:       opts.HasDatabase,
		HtpasswdUser:      resolved.htpasswdUser,
		HtpasswdHash:      resolved.htpasswdHash,
		DomainImportPath:  opts.ModulePath + "/domain/user",
		ModelDefine:       "model.Define[user.User](model.WithoutDefaultActions())",
		DomainImportAlias: "",
	}

	return resolved, nil
}

func nextMigrationVersionFrom(root, after string) string {
	dir := filepath.Join(root, "database", "migrations")
	base, err := time.Parse("20060102150405", after)
	if err != nil {
		return nextMigrationVersion(root, 2*time.Second)
	}

	ts := base.UTC().Add(time.Second)
	for {
		candidate := ts.Format("20060102150405")
		if !migrationVersionTaken(dir, candidate) {
			return candidate
		}

		ts = ts.Add(time.Second)
	}
}

func userMigrationSpec(res resolvedOptions) migrationSpec {
	columns := []migrationColumn{
		{MigrationColumn: "id TEXT PRIMARY KEY NOT NULL"},
		{MigrationColumn: "email TEXT NOT NULL UNIQUE"},
		{MigrationColumn: "password_hash TEXT NOT NULL"},
	}

	timestampType := "TIMESTAMP"
	if res.Dialect == "postgres" {
		timestampType = "TIMESTAMPTZ"
	}

	columns = append(columns,
		migrationColumn{MigrationColumn: "created_at " + timestampType + " NOT NULL DEFAULT CURRENT_TIMESTAMP"},
		migrationColumn{MigrationColumn: "updated_at " + timestampType + " NOT NULL DEFAULT CURRENT_TIMESTAMP"},
	)

	for i := range columns {
		columns[i].Last = i == len(columns)-1
	}

	return migrationSpec{
		Timestamp:     res.usersVersion,
		MigrationName: "create_users",
		Name:          "User",
		Table:         "users",
		Persisted:     columns,
	}
}

// preflight proves the run will not overwrite existing generated files without
// --force, that every required marker/anchor exists, and that all wiring will
// parse before any file is written.
func preflight(svc *generator.Service, res resolvedOptions) error {
	targets := blueprintTargets(res)

	if !res.Generator.DryRun && !res.Generator.Force {
		for _, target := range targets {
			if _, err := os.Stat(target); err == nil {
				return hexerrors.Wrap(nil, generator.ErrTargetExists, "refusing to overwrite %s (use --force)", target)
			} else if !errors.Is(err, os.ErrNotExist) {
				return fmt.Errorf("stat %s: %w", target, err)
			}
		}
	}

	bootFile := filepath.Join(res.Dir, "app", "boot.go")
	bootSource, err := os.ReadFile(bootFile) //nolint:gosec // G304: path is inside the project being scaffolded
	if err != nil {
		return fmt.Errorf("read %s: %w", bootFile, err)
	}

	if res.HasDatabase && !strings.Contains(string(bootSource), "provider.Database()") {
		return errors.New("auth: app/boot.go does not register provider.Database(); add the database provider before auth")
	}

	if !strings.Contains(string(bootSource), "provider.Web()") && !strings.Contains(string(bootSource), "&provider.Routes{}") {
		return errors.New("auth: app/boot.go does not register the web provider; scaffold a web app before adding auth")
	}

	if !hasMarker(bootSource, providersMarker) {
		return fmt.Errorf("auth: %s has no bare %s marker", bootFile, providersMarker)
	}

	if err := preflightBoot(svc, res, bootFile, bootSource); err != nil {
		return err
	}

	if err := preflightModels(svc, res); err != nil {
		return err
	}

	if err := preflightRoot(svc, res); err != nil {
		return err
	}

	if err := preflightConfig(svc, res); err != nil {
		return err
	}

	if res.Guard == "session" {
		return frontend.PreflightAuthForms(res.Dir)
	}

	return nil
}

func preflightBoot(svc *generator.Service, res resolvedOptions, bootFile string, bootSource []byte) error {
	bootBlock := strings.Join(missingBootProviders(string(bootSource), res.RBAC), "\n")
	if bootBlock != "" {
		if err := svc.PreflightWire(bootFile, providersMarker, "", "", bootBlock); err != nil {
			return fmt.Errorf("%w; no files were written", err)
		}
	}

	if res.RBAC && sourceHasLine(string(bootSource), "provider.Auth(),") && !sourceHasLine(string(bootSource), "provider.RBAC(),") {
		if err := svc.PreflightWire(bootFile, "provider.Auth(),", "", "", "provider.RBAC(),"); err != nil {
			return fmt.Errorf("%w; no files were written", err)
		}
	}

	return nil
}

func blueprintTargets(res resolvedOptions) []string {
	targets := []string{
		filepath.Join(res.Dir, "domain", "user", "user.go"),
		filepath.Join(res.Dir, "infrastructure", res.Dialect, "user_auth_repository.go"),
		filepath.Join(res.Dir, "app", "provider", "auth.go"),
		filepath.Join(res.Dir, "app", "controller", "auth.go"),
		filepath.Join(res.Dir, "config", "auth.toml"),
		filepath.Join(res.Dir, "app", "command", "user", "root.go"),
		filepath.Join(res.Dir, "app", "command", "user", "create.go"),
	}

	if res.RBAC {
		targets = append(targets,
			filepath.Join(res.Dir, "app", "provider", "rbac.go"),
			filepath.Join(res.Dir, "app", "command", "rbac", "root.go"),
		)
	}

	return targets
}

func missingBootProviders(source string, rbac bool) []string {
	wanted := []string{
		"provider.Models(),",
		"provider.Session(),",
		"provider.Crypt(),",
	}

	if rbac && !sourceHasLine(source, "provider.Auth(),") && !sourceHasLine(source, "provider.RBAC(),") {
		wanted = append(wanted, "provider.RBAC(),")
	}

	wanted = append(wanted,
		"provider.Auth(),",
		"provider.AuthRoutes(),",
	)

	var missing []string

	for _, line := range wanted {
		if !sourceHasLine(source, line) {
			missing = append(missing, line)
		}
	}

	return missing
}

func sourceHasLine(source, line string) bool {
	for _, candidate := range strings.Split(source, "\n") {
		if strings.TrimSpace(candidate) == line {
			return true
		}
	}

	return false
}

func hasMarker(source []byte, marker string) bool {
	for _, line := range strings.Split(string(source), "\n") {
		if strings.TrimSpace(line) == marker {
			return true
		}
	}

	return false
}

func preflightModels(svc *generator.Service, res resolvedOptions) error {
	modelsFile := filepath.Join(res.Dir, "app", "provider", "models.go")
	_, statErr := os.Stat(modelsFile)
	if errors.Is(statErr, os.ErrNotExist) {
		return nil
	}

	if statErr != nil {
		return fmt.Errorf("stat %s: %w", modelsFile, statErr)
	}

	source, err := os.ReadFile(modelsFile) //nolint:gosec // G304: path is inside the project being scaffolded
	if err != nil {
		return fmt.Errorf("read %s: %w", modelsFile, err)
	}

	if !hasMarker(source, modelsMarker) {
		return fmt.Errorf("auth: %s has no bare %s marker", modelsFile, modelsMarker)
	}

	insertion := res.data.ModelDefine + ","
	if containsLine(string(source), insertion) {
		return nil
	}

	if err := svc.PreflightWire(modelsFile, modelsMarker, "", res.data.DomainImportPath, insertion); err != nil {
		return fmt.Errorf("%w; no files were written", err)
	}

	return nil
}

func containsLine(source, line string) bool {
	for _, candidate := range strings.Split(source, "\n") {
		if strings.TrimSpace(candidate) == line {
			return true
		}
	}

	return false
}

func preflightRoot(svc *generator.Service, res resolvedOptions) error {
	rootFile := filepath.Join(res.Dir, "app", "command", "root.go")
	source, err := os.ReadFile(rootFile) //nolint:gosec // G304: path is inside the project being scaffolded
	if err != nil {
		return fmt.Errorf("read %s: %w", rootFile, err)
	}

	if !hasMarker(source, commandsMarker) {
		return fmt.Errorf("auth: %s has no bare %s marker", rootFile, commandsMarker)
	}

	cryptPath := "github.com/jordanbrauer/hex/crypt/provider"
	userPath := res.ModulePath + "/app/command/user"
	block := strings.Join(missingRootCommands(string(source), res.RBAC), "\n")

	if err := svc.PreflightWire(rootFile, commandsMarker, "cryptprovider", cryptPath, block); err != nil {
		return fmt.Errorf("%w; no files were written", err)
	}

	if err := svc.PreflightWire(rootFile, commandsMarker, "", userPath, block); err != nil {
		return fmt.Errorf("%w; no files were written", err)
	}

	if res.RBAC {
		rbacPath := res.ModulePath + "/app/command/rbac"
		if err := svc.PreflightWire(rootFile, commandsMarker, "", rbacPath, block); err != nil {
			return fmt.Errorf("%w; no files were written", err)
		}
	}

	return nil
}

func missingRootCommands(source string, rbac bool) []string {
	wanted := []string{
		"cryptprovider.KeyCommand(),",
		"user.Root(app),",
	}

	if rbac {
		wanted = append(wanted, "rbac.Root(app),")
	}

	var missing []string

	for _, line := range wanted {
		if !sourceHasLine(source, line) {
			missing = append(missing, line)
		}
	}

	return missing
}

func preflightConfig(svc *generator.Service, res resolvedOptions) error {
	configFile := filepath.Join(res.Dir, "app", "provider", "config.go")
	source, err := os.ReadFile(configFile) //nolint:gosec // G304: path is inside the project being scaffolded
	if err != nil {
		return fmt.Errorf("read %s: %w", configFile, err)
	}

	if !containsLine(string(source), configAnchor) {
		return fmt.Errorf("auth: %s has no %s entry to wire config defaults before", configFile, configAnchor)
	}

	block := strings.Join(missingConfigSources(string(source), res.RBAC), "\n")

	imports := []struct {
		alias string
		path  string
	}{
		{"authprovider", "github.com/jordanbrauer/hex/auth/provider"},
		{"sessionprovider", "github.com/jordanbrauer/hex/session/provider"},
		{"cryptprovider", "github.com/jordanbrauer/hex/crypt/provider"},
	}

	if res.RBAC {
		imports = append(imports, struct {
			alias string
			path  string
		}{"rbacprovider", "github.com/jordanbrauer/hex/auth/rbac/provider"})
	}

	for _, imp := range imports {
		if err := svc.PreflightWire(configFile, configAnchor, imp.alias, imp.path, block); err != nil {
			return fmt.Errorf("%w; no files were written", err)
		}
	}

	return nil
}

func missingConfigSources(source string, rbac bool) []string {
	wanted := []string{
		"authprovider.Configs(),",
		"sessionprovider.Configs(),",
		"cryptprovider.Configs(),",
	}

	if rbac {
		wanted = append(wanted, "rbacprovider.Configs(),")
	}

	var missing []string

	for _, line := range wanted {
		if !sourceHasLine(source, line) {
			missing = append(missing, line)
		}
	}

	return missing
}

const fileGuardIgnoreEntry = "/config/users.htpasswd"

// ignoreHtpasswd keeps the credential-bearing htpasswd file out of version
// control when the file guard is selected. Appending is idempotent and
// preserves every existing ignore rule.
func ignoreHtpasswd(res resolvedOptions, gopts generator.Options) ([]generator.Action, error) {
	if res.Guard != "file" {
		return nil, nil
	}

	path := filepath.Join(res.Dir, ".gitignore")
	existing, err := os.ReadFile(path) //nolint:gosec // G304: path is inside the project being scaffolded
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}

	for _, line := range strings.Split(string(existing), "\n") {
		if strings.TrimSpace(line) == fileGuardIgnoreEntry {
			return nil, nil
		}
	}

	if gopts.DryRun {
		return []generator.Action{{Kind: "wire", Path: path, Detail: "ignore config/users.htpasswd"}}, nil
	}

	content := strings.TrimRight(string(existing), "\n")
	if content != "" {
		content += "\n"
	}

	content += "# Generated auth credentials (file guard)\n" + fileGuardIgnoreEntry + "\n"
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil { //nolint:gosec // G306: .gitignore is a user-editable tracked file
		return nil, fmt.Errorf("write %s: %w", path, err)
	}

	return []generator.Action{{Kind: "wire", Path: path, Detail: "ignore config/users.htpasswd"}}, nil
}

func scaffoldModels(
	ctx context.Context,
	svc *generator.Service,
	res resolvedOptions,
	initDryRun bool,
	gopts generator.Options,
) ([]generator.Action, error) {
	modelsFile := filepath.Join(res.Dir, "app", "provider", "models.go")
	_, statErr := os.Stat(modelsFile)

	if errors.Is(statErr, os.ErrNotExist) {
		act, err := svc.RenderFile(ctx, "templates/model/models.go.tmpl", modelsFile, res.data, gopts)
		if err != nil {
			return nil, err
		}

		return []generator.Action{act}, nil
	}

	if statErr != nil {
		return nil, fmt.Errorf("stat %s: %w", modelsFile, statErr)
	}

	if initDryRun {
		return []generator.Action{{Kind: "wire", Path: modelsFile, Detail: "added user.User"}}, nil
	}

	var actions []generator.Action

	act, err := svc.WireImport(modelsFile, res.data.DomainImportPath, gopts)
	if err != nil {
		return actions, err
	}

	if act != nil {
		actions = append(actions, *act)
	}

	act, err = svc.WireMarker(modelsFile, modelsMarker, res.data.ModelDefine+",", "added user.User", gopts)
	if err != nil {
		return actions, err
	}

	if act != nil {
		actions = append(actions, *act)
	}

	return actions, nil
}

func scaffoldMigrations(
	ctx context.Context,
	svc *generator.Service,
	res resolvedOptions,
	initDryRun bool,
	gopts generator.Options,
) ([]generator.Action, error) {
	var actions []generator.Action

	if !res.usersExists || initDryRun {
		spec := userMigrationSpec(res)
		upTarget := filepath.Join(res.Dir, "database", "migrations", spec.Timestamp+"_"+spec.MigrationName+".up.sql")
		downTarget := filepath.Join(res.Dir, "database", "migrations", spec.Timestamp+"_"+spec.MigrationName+".down.sql")

		upAct, err := svc.RenderFile(ctx, "templates/model/migration.up.sql.tmpl", upTarget, spec, gopts)
		if err != nil {
			return actions, err
		}

		downAct, err := svc.RenderFile(ctx, "templates/model/migration.down.sql.tmpl", downTarget, spec, gopts)
		if err != nil {
			return actions, err
		}

		actions = append(actions, upAct, downAct)
	} else {
		actions = append(actions, generator.Action{
			Kind:   "skip",
			Path:   filepath.Join(res.Dir, "database", "migrations"),
			Detail: "create_users migration already exists",
		})
	}

	if res.HasDatabase && (!res.sessionsExist || initDryRun) {
		up, down, err := sessionsql.MigrationSQL(sessionsql.Dialect(res.Dialect))
		if err != nil {
			return actions, err
		}

		upTarget := filepath.Join(res.Dir, "database", "migrations", res.sesVersion+"_create_sessions.up.sql")
		downTarget := filepath.Join(res.Dir, "database", "migrations", res.sesVersion+"_create_sessions.down.sql")

		upAct, err := svc.WriteRaw(upTarget, []byte(up), gopts)
		if err != nil {
			return actions, err
		}

		downAct, err := svc.WriteRaw(downTarget, []byte(down), gopts)
		if err != nil {
			return actions, err
		}

		actions = append(actions, upAct, downAct)
	} else if res.HasDatabase {
		actions = append(actions, generator.Action{
			Kind:   "skip",
			Path:   filepath.Join(res.Dir, "database", "migrations"),
			Detail: "create_sessions migration already exists",
		})
	}

	authzActions, err := scaffoldAuthzMigration(svc, res, initDryRun, gopts)
	actions = append(actions, authzActions...)

	return actions, err
}

func scaffoldAuthzMigration(
	svc *generator.Service,
	res resolvedOptions,
	initDryRun bool,
	gopts generator.Options,
) ([]generator.Action, error) {
	if !res.RBAC {
		return nil, nil
	}

	migrationsDir := filepath.Join(res.Dir, "database", "migrations")
	if res.authzExists && !initDryRun {
		return []generator.Action{{
			Kind:   "skip",
			Path:   migrationsDir,
			Detail: "create_authz_rules migration already exists",
		}}, nil
	}

	up, down, err := policysql.MigrationSQL(policysql.Dialect(res.Dialect))
	if err != nil {
		return nil, err
	}

	upTarget := filepath.Join(migrationsDir, res.authzVersion+"_create_authz_rules.up.sql")
	downTarget := filepath.Join(migrationsDir, res.authzVersion+"_create_authz_rules.down.sql")

	upAct, err := svc.WriteRaw(upTarget, []byte(up), gopts)
	if err != nil {
		return nil, err
	}

	downAct, err := svc.WriteRaw(downTarget, []byte(down), gopts)
	if err != nil {
		return nil, err
	}

	return []generator.Action{upAct, downAct}, nil
}

func scaffoldHtpasswd(
	ctx context.Context,
	svc *generator.Service,
	res resolvedOptions,
	initDryRun bool,
	gopts generator.Options,
) ([]generator.Action, bool, error) {
	if res.Guard != "file" {
		return nil, false, nil
	}

	target := filepath.Join(res.Dir, "config", "users.htpasswd")
	if !initDryRun {
		if _, err := os.Stat(target); err == nil {
			return []generator.Action{{Kind: "skip", Path: target, Detail: "existing htpasswd kept"}}, false, nil
		} else if !errors.Is(err, os.ErrNotExist) {
			return nil, false, fmt.Errorf("stat %s: %w", target, err)
		}
	}

	act, err := svc.RenderFileMode(ctx, "templates/auth/users_htpasswd.tmpl", target, res.data, 0o600, gopts)
	if err != nil {
		return nil, false, err
	}

	return []generator.Action{act}, act.Kind == "create", nil
}

func wireProject(
	svc *generator.Service,
	res resolvedOptions,
	initDryRun bool,
	gopts generator.Options,
) ([]generator.Action, error) {
	if initDryRun {
		bootDetail := "registered auth providers"
		commandDetail := "mounted user and key commands"
		configDetail := "wired auth config sources"

		if res.RBAC {
			bootDetail = "registered auth and RBAC providers"
			commandDetail = "mounted user, rbac, and key commands"
			configDetail = "wired auth and RBAC config sources"
		}

		return []generator.Action{
			{Kind: "wire", Path: filepath.Join(res.Dir, "app", "boot.go"), Detail: bootDetail},
			{Kind: "wire", Path: filepath.Join(res.Dir, "app", "command", "root.go"), Detail: commandDetail},
			{Kind: "wire", Path: filepath.Join(res.Dir, "app", "provider", "config.go"), Detail: configDetail},
		}, nil
	}

	var actions []generator.Action

	bootFile := filepath.Join(res.Dir, "app", "boot.go")
	bootSource, err := os.ReadFile(bootFile) //nolint:gosec // G304: path is inside the project being scaffolded
	if err != nil {
		return actions, err
	}

	hadAuth := sourceHasLine(string(bootSource), "provider.Auth(),")
	missingProviders := missingBootProviders(string(bootSource), res.RBAC)
	providerDetail := "registered auth providers"
	if res.RBAC {
		providerDetail = "registered auth and RBAC providers"
	}

	if block := strings.Join(missingProviders, "\n"); block != "" {
		act, err := svc.WireMarker(bootFile, providersMarker, block, providerDetail, gopts)
		if err != nil {
			return actions, err
		}

		if act != nil {
			actions = append(actions, *act)
		}
	}

	if res.RBAC && hadAuth && !sourceHasLine(string(bootSource), "provider.RBAC(),") {
		act, err := svc.WireBefore(bootFile, "provider.Auth(),", "provider.RBAC(),", "registered RBAC provider before auth", gopts)
		if err != nil {
			return actions, err
		}

		if act != nil {
			actions = append(actions, *act)
		}
	}

	rootActions, err := wireRoot(svc, res, gopts)
	actions = append(actions, rootActions...)

	if err != nil {
		return actions, err
	}

	configActions, err := wireConfig(svc, res, gopts)
	actions = append(actions, configActions...)

	if err != nil {
		return actions, err
	}

	if res.Guard == "session" {
		formActions, formErr := frontend.InjectAuthForms(svc, res.Dir, gopts)
		actions = append(actions, formActions...)

		if formErr != nil {
			return actions, formErr
		}
	}

	return actions, nil
}

func wireRoot(svc *generator.Service, res resolvedOptions, gopts generator.Options) ([]generator.Action, error) {
	rootFile := filepath.Join(res.Dir, "app", "command", "root.go")

	var actions []generator.Action

	act, err := svc.WireImportAlias(rootFile, "cryptprovider", "github.com/jordanbrauer/hex/crypt/provider", gopts)
	if err != nil {
		return actions, err
	}

	if act != nil {
		actions = append(actions, *act)
	}

	act, err = svc.WireImport(rootFile, res.ModulePath+"/app/command/user", gopts)
	if err != nil {
		return actions, err
	}

	if act != nil {
		actions = append(actions, *act)
	}

	if res.RBAC {
		act, err = svc.WireImport(rootFile, res.ModulePath+"/app/command/rbac", gopts)
		if err != nil {
			return actions, err
		}

		if act != nil {
			actions = append(actions, *act)
		}
	}

	source, err := os.ReadFile(rootFile) //nolint:gosec // G304: path is inside the project being scaffolded
	if err != nil {
		return actions, err
	}

	commandDetail := "mounted user and key commands"
	if res.RBAC {
		commandDetail = "mounted user, rbac, and key commands"
	}

	if block := strings.Join(missingRootCommands(string(source), res.RBAC), "\n"); block != "" {
		act, err := svc.WireMarker(rootFile, commandsMarker, block, commandDetail, gopts)
		if err != nil {
			return actions, err
		}

		if act != nil {
			actions = append(actions, *act)
		}
	}

	return actions, nil
}

func wireConfig(svc *generator.Service, res resolvedOptions, gopts generator.Options) ([]generator.Action, error) {
	configFile := filepath.Join(res.Dir, "app", "provider", "config.go")

	var actions []generator.Action

	imports := []struct {
		alias string
		path  string
	}{
		{"authprovider", "github.com/jordanbrauer/hex/auth/provider"},
		{"sessionprovider", "github.com/jordanbrauer/hex/session/provider"},
		{"cryptprovider", "github.com/jordanbrauer/hex/crypt/provider"},
	}

	if res.RBAC {
		imports = append(imports, struct {
			alias string
			path  string
		}{"rbacprovider", "github.com/jordanbrauer/hex/auth/rbac/provider"})
	}

	for _, imp := range imports {
		act, err := svc.WireImportAlias(configFile, imp.alias, imp.path, gopts)
		if err != nil {
			return actions, err
		}

		if act != nil {
			actions = append(actions, *act)
		}
	}

	source, err := os.ReadFile(configFile) //nolint:gosec // G304: path is inside the project being scaffolded
	if err != nil {
		return actions, err
	}

	configDetail := "wired auth config sources"
	if res.RBAC {
		configDetail = "wired auth and RBAC config sources"
	}

	if block := strings.Join(missingConfigSources(string(source), res.RBAC), "\n"); block != "" {
		act, err := svc.WireBefore(configFile, configAnchor, block, configDetail, gopts)
		if err != nil {
			return actions, err
		}

		if act != nil {
			actions = append(actions, *act)
		}
	}

	return actions, nil
}

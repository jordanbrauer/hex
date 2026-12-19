package provider_test

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/jordanbrauer/hex"
	"github.com/jordanbrauer/hex/auth"
	"github.com/jordanbrauer/hex/auth/rbac"
	rbacprovider "github.com/jordanbrauer/hex/auth/rbac/provider"
	"github.com/jordanbrauer/hex/container"
	hexdb "github.com/jordanbrauer/hex/db"
	hexerrors "github.com/jordanbrauer/hex/errors"
	policysql "github.com/jordanbrauer/hex/policy/sql"
)

func TestProvider_sqliteAdapterEnforcerServiceAndEnricherWorkTogether(t *testing.T) {
	clearEnv(t)

	ctx := context.Background()
	conn := openSQLite(t)

	kernel := hex.New()
	p := &rbacprovider.Provider{}

	if err := kernel.Register(
		configProvider(rbacprovider.Configs()),
		&dbProvider{db: conn},
		p,
	); err != nil {
		t.Fatalf("Register: %v", err)
	}

	bootstrap(t, kernel)

	services := makeServices(t, kernel)
	if got := makeEnforcer(t, kernel); got != services.Enforcer {
		t.Fatal("bound enforcer is not the Services enforcer")
	}

	if err := services.Service.AssignRole(ctx, "u-1", "role:editor"); err != nil {
		t.Fatalf("AssignRole: %v", err)
	}

	if err := services.Service.Grant(ctx, "role:editor", "widget", "publish", rbac.EffectAllow); err != nil {
		t.Fatalf("Grant: %v", err)
	}

	principal := auth.NewUserPrincipal("u-1", []string{"legacy-claim"}, map[string]any{"email": "alice@example.com"})
	enriched, err := services.Enricher.Enrich(ctx, principal)
	if err != nil {
		t.Fatalf("Enrich: %v", err)
	}

	if len(enriched.Roles) != 1 || enriched.Roles[0] != "role:editor" {
		t.Fatalf("enriched roles = %v, want [role:editor]", enriched.Roles)
	}

	if err := services.Service.Authorize(ctx, enriched, "widget", "publish"); err != nil {
		t.Fatalf("Authorize allowed = %v", err)
	}

	err = services.Service.Authorize(ctx, enriched, "widget", "delete")
	if !errors.Is(err, auth.ErrForbidden) {
		t.Fatalf("Authorize denied = %v, want ErrForbidden", err)
	}

	if attrs := hexerrors.AttrsOf(err); attrs[auth.AttrAction] != "delete" || attrs[rbac.AttrResource] != "widget" {
		t.Errorf("deny attrs = %v, want safe action/resource only", attrs)
	}

	// The neutral authz_rules table persists Casbin p/g rows through the
	// policy/sql adapter, not a Casbin-shaped schema.
	store, err := policysql.New(conn, policysql.Options{Dialect: policysql.SQLite})
	if err != nil {
		t.Fatalf("policysql.New: %v", err)
	}

	records, err := store.List(ctx, policysql.Filter{})
	if err != nil {
		t.Fatalf("store.List: %v", err)
	}

	if len(records) != 2 {
		t.Fatalf("authz_rules rows = %d, want 2: %+v", len(records), records)
	}

	var grants, roles int
	for _, record := range records {
		switch record.Kind {
		case policysql.KindGrant:
			grants++
		case policysql.KindRole:
			roles++
		}
	}

	if grants != 1 || roles != 1 {
		t.Fatalf("authz_rules kinds = grants:%d roles:%d, want 1 each", grants, roles)
	}
}

func TestProvider_reloadRefreshesStoredRulesWithoutReplacingEnforcer(t *testing.T) {
	clearEnv(t)

	ctx := context.Background()
	conn := openSQLite(t)
	kernel := hex.New()
	p := &rbacprovider.Provider{}

	if err := kernel.Register(
		configProvider(rbacprovider.Configs()),
		&dbProvider{db: conn},
		p,
	); err != nil {
		t.Fatalf("Register: %v", err)
	}

	bootstrap(t, kernel)

	before := makeServices(t, kernel)
	principal := auth.NewUserPrincipal("u-1", []string{"legacy"}, nil)

	// Insert rules outside the running enforcer, then reload from authz_rules.
	if _, err := conn.ExecContext(ctx,
		"INSERT INTO authz_rules (kind, subject, object, action, effect) VALUES (?, ?, ?, ?, ?)",
		"role", "u-1", "role:external", "", "",
	); err != nil {
		t.Fatalf("insert role row: %v", err)
	}

	if _, err := conn.ExecContext(ctx,
		"INSERT INTO authz_rules (kind, subject, object, action, effect) VALUES (?, ?, ?, ?, ?)",
		"grant", "role:external", "widget", "archive", "allow",
	); err != nil {
		t.Fatalf("insert grant row: %v", err)
	}

	if allowed, err := before.Service.Allows(ctx, principal, "widget", "archive"); err != nil || allowed {
		t.Fatalf("Allows before reload = %v, %v; want false", allowed, err)
	}

	if err := p.Reload(ctx, kernel); err != nil {
		t.Fatalf("Reload: %v", err)
	}

	after := makeServices(t, kernel)
	if after.Enforcer != before.Enforcer || after.Service != before.Service || after.Enricher != before.Enricher {
		t.Fatal("Reload replaced enforcer/service/enricher with unchanged database and dialect")
	}

	enriched, err := after.Enricher.Enrich(ctx, principal)
	if err != nil {
		t.Fatalf("Enrich after reload: %v", err)
	}

	if len(enriched.Roles) != 1 || enriched.Roles[0] != "role:external" {
		t.Fatalf("roles after reload = %v, want [role:external]", enriched.Roles)
	}

	if err := after.Service.Authorize(ctx, enriched, "widget", "archive"); err != nil {
		t.Fatalf("Authorize after reload = %v", err)
	}

	// Removing stored rows is reflected by a reload on the same enforcer.
	if _, err := conn.ExecContext(ctx, "DELETE FROM authz_rules"); err != nil {
		t.Fatalf("delete rows: %v", err)
	}

	if err := p.Reload(ctx, kernel); err != nil {
		t.Fatalf("Reload after delete: %v", err)
	}

	if allowed, err := after.Service.Allows(ctx, principal, "widget", "archive"); err != nil || allowed {
		t.Fatalf("Allows after delete reload = %v, %v; want false", allowed, err)
	}

	roles, err := after.Service.Roles(ctx, "u-1")
	if err != nil {
		t.Fatalf("Roles after delete reload: %v", err)
	}

	if len(roles) != 0 {
		t.Fatalf("Roles after delete reload = %v, want empty", roles)
	}
}

func TestProvider_reloadFailurePreservesActiveServicesAndShutdownClearsBindings(t *testing.T) {
	clearEnv(t)

	ctx := context.Background()
	conn := openSQLite(t)
	kernel := hex.New()
	p := &rbacprovider.Provider{}

	if err := kernel.Register(
		configProvider(rbacprovider.Configs()),
		&dbProvider{db: conn},
		p,
	); err != nil {
		t.Fatalf("Register: %v", err)
	}

	bootstrap(t, kernel)

	services := makeServices(t, kernel)
	if err := services.Service.AssignRole(ctx, "u-1", "role:editor"); err != nil {
		t.Fatalf("AssignRole: %v", err)
	}

	if err := services.Service.Grant(ctx, "role:editor", "widget", "publish", rbac.EffectAllow); err != nil {
		t.Fatalf("Grant: %v", err)
	}

	// A corrupt stored row makes Casbin LoadPolicy fail; the previously
	// active service/enricher must remain intact.
	if _, err := conn.ExecContext(ctx,
		"INSERT INTO authz_rules (kind, subject, object, action, effect) VALUES (?, ?, ?, ?, ?)",
		"grant", "u-1", "widget", "publish", "bogus",
	); err != nil {
		t.Fatalf("insert corrupt row: %v", err)
	}

	err := p.Reload(ctx, kernel)
	if !errors.Is(err, policysql.ErrCorrupt) {
		t.Fatalf("Reload(corrupt) = %v, want ErrCorrupt", err)
	}

	still := makeServices(t, kernel)
	if still != services || still.Enricher != services.Enricher || still.Service != services.Service {
		t.Fatal("failed Reload replaced previously active services")
	}

	principal := auth.NewUserPrincipal("u-1", nil, nil)
	if role, err := still.Enricher.Enrich(ctx, principal); err != nil || len(role.Roles) != 1 || role.Roles[0] != "role:editor" {
		t.Fatalf("Enrich after failed reload = %+v, %v", role, err)
	}

	if _, err := conn.ExecContext(ctx, "DELETE FROM authz_rules WHERE effect = ?", "bogus"); err != nil {
		t.Fatalf("delete corrupt row: %v", err)
	}

	if err := p.Reload(ctx, kernel); err != nil {
		t.Fatalf("Reload after fixing corrupt row: %v", err)
	}

	if err := kernel.Shutdown(ctx); err != nil {
		t.Fatalf("Shutdown: %v", err)
	}

	for _, name := range []string{
		rbacprovider.DefaultBinding,
		rbacprovider.DefaultConfigBinding,
		rbacprovider.DefaultServiceBinding,
		rbacprovider.DefaultEnricherBinding,
		rbacprovider.DefaultEnforcerBinding,
	} {
		if _, err := kernel.Make(name); !errors.Is(err, rbacprovider.ErrNotInitialized) {
			t.Errorf("Make(%s) after Shutdown = %v, want ErrNotInitialized", name, err)
		}
	}

	// The provider does not own the database connection.
	if err := conn.PingContext(ctx); err != nil {
		t.Fatalf("database closed by provider shutdown: %v", err)
	}
}

func TestProvider_bootFailureLeavesNoPartialState(t *testing.T) {
	clearEnv(t)

	ctx := context.Background()
	path := t.TempDir() + "/missing-table.db"

	conn, err := hexdb.Open(ctx, hexdb.Config{Driver: "sqlite", DSN: "file:" + path})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}

	t.Cleanup(func() { _ = conn.Close() })

	kernel := hex.New()
	p := &rbacprovider.Provider{}

	if err := kernel.Register(
		configProvider(rbacprovider.Configs()),
		&dbProvider{db: conn},
		p,
	); err != nil {
		t.Fatalf("Register: %v", err)
	}

	err = kernel.Bootstrap(ctx)
	if err == nil {
		t.Fatal("Bootstrap succeeded without authz_rules table")
	}

	if !errors.Is(err, rbac.ErrPolicy) {
		t.Fatalf("Bootstrap(error) = %v, want rbac.ErrPolicy", err)
	}

	for _, name := range []string{
		rbacprovider.DefaultBinding,
		rbacprovider.DefaultConfigBinding,
		rbacprovider.DefaultServiceBinding,
		rbacprovider.DefaultEnricherBinding,
		rbacprovider.DefaultEnforcerBinding,
	} {
		if _, err := kernel.Make(name); !errors.Is(err, rbacprovider.ErrNotInitialized) {
			t.Errorf("Make(%s) after failed Boot = %v, want ErrNotInitialized", name, err)
		}
	}

	if err := p.Shutdown(ctx, kernel); err != nil {
		t.Fatalf("Shutdown after failed Boot: %v", err)
	}
}

//nolint:gocognit // concurrency scenario coordinates enrichment, checks, and reload workers.
func TestProvider_concurrentEnrichmentChecksAndReload(t *testing.T) {
	clearEnv(t)

	ctx := context.Background()
	conn := openSQLite(t)
	kernel := hex.New()
	p := &rbacprovider.Provider{}

	if err := kernel.Register(
		configProvider(rbacprovider.Configs()),
		&dbProvider{db: conn},
		p,
	); err != nil {
		t.Fatalf("Register: %v", err)
	}

	bootstrap(t, kernel)

	services := makeServices(t, kernel)
	if err := services.Service.AssignRole(ctx, "u-1", "role:editor"); err != nil {
		t.Fatalf("AssignRole: %v", err)
	}

	if err := services.Service.Grant(ctx, "role:editor", "widget", "publish", rbac.EffectAllow); err != nil {
		t.Fatalf("Grant: %v", err)
	}

	principal := auth.NewUserPrincipal("u-1", nil, nil)

	var wg sync.WaitGroup

	errs := make(chan error, 64)

	for i := 0; i < 8; i++ {
		wg.Add(1)

		go func() {
			defer wg.Done()

			for j := 0; j < 50; j++ {
				enriched, err := services.Enricher.Enrich(ctx, principal)
				if err != nil {
					errs <- err
					return
				}

				if err := services.Service.Authorize(ctx, enriched, "widget", "publish"); err != nil {
					errs <- err
					return
				}

				if _, err := container.Make[*rbacprovider.Services](kernel, rbacprovider.DefaultBinding); err != nil {
					errs <- err
					return
				}
			}
		}()
	}

	for i := 0; i < 4; i++ {
		wg.Add(1)

		go func() {
			defer wg.Done()

			for j := 0; j < 20; j++ {
				if err := p.Reload(ctx, kernel); err != nil {
					errs <- err
					return
				}
			}
		}()
	}

	wg.Wait()
	close(errs)

	for err := range errs {
		t.Fatalf("concurrent operation: %v", err)
	}
}

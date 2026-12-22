package sql_test

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	_ "modernc.org/sqlite"

	"github.com/jordanbrauer/hex/db"
	"github.com/jordanbrauer/hex/policy"
	"github.com/jordanbrauer/hex/policy/policytest"
	policysql "github.com/jordanbrauer/hex/policy/sql"
)

func TestSQLStore_satisfiesSharedContract(t *testing.T) {
	policytest.Run(t, func(t *testing.T, rows [][]string) policy.Adapter {
		store, _ := openStore(t)

		for _, row := range rows {
			if err := store.AddPolicy(row[0], row[0], row[1:]); err != nil {
				t.Fatalf("seed AddPolicy(%v): %v", row, err)
			}
		}

		return store
	}, policytest.Options{})
}

//go:embed testdata/*
var fixtures embed.FS

func openSQLiteDB(t *testing.T) *sql.DB {
	t.Helper()

	path := filepath.Join(t.TempDir(), "policy.db")
	dsn := "file:" + path + "?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)"

	conn, err := db.Open(context.Background(), db.Config{
		Driver:       "sqlite",
		DSN:          dsn,
		MaxOpenConns: 4,
	})
	if err != nil {
		t.Fatalf("db.Open(sqlite): %v", err)
	}

	t.Cleanup(func() { _ = conn.Close() })

	if err := policysql.Migrate(context.Background(), conn, policysql.SQLite); err != nil {
		t.Fatalf("policy/sql.Migrate: %v", err)
	}

	return conn
}

func openStore(t *testing.T) (*policysql.Store, *sql.DB) {
	t.Helper()

	conn := openSQLiteDB(t)

	store, err := policysql.New(conn, policysql.Options{Dialect: policysql.SQLite})
	if err != nil {
		t.Fatalf("policy/sql.New: %v", err)
	}

	return store, conn
}

func readModel(t *testing.T, name string) string {
	t.Helper()

	data, err := fixtures.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatalf("read model %s: %v", name, err)
	}

	return string(data)
}

//nolint:gocognit // migration assertions cover both dialects and multiple error paths.
func TestMigrationSQL_neutralSchemaAndDialectPaths(t *testing.T) {
	sqliteUp, sqliteDown, err := policysql.MigrationSQL(policysql.SQLite)
	if err != nil {
		t.Fatalf("MigrationSQL(sqlite): %v", err)
	}

	postgresUp, postgresDown, err := policysql.MigrationSQL(policysql.Postgres)
	if err != nil {
		t.Fatalf("MigrationSQL(postgres): %v", err)
	}

	for name, up := range map[string]string{"sqlite": sqliteUp, "postgres": postgresUp} {
		for _, want := range []string{
			"CREATE TABLE IF NOT EXISTS authz_rules",
			"kind", "subject", "object", "action", "effect",
			"CHECK (kind IN ('grant', 'role'))",
			"UNIQUE (kind, subject, object, action, effect)",
		} {
			if !strings.Contains(up, want) {
				t.Errorf("%s up migration missing %q", name, want)
			}
		}

		lower := strings.ToLower(up)
		for _, forbidden := range []string{"casbin", "ptype", "v0", "v1", "v2", "v3", "v4", "v5"} {
			if strings.Contains(lower, forbidden) {
				t.Errorf("%s up migration leaks vendor schema token %q", name, forbidden)
			}
		}
	}

	if !strings.Contains(sqliteUp, "SQLite") || !strings.Contains(postgresUp, "PostgreSQL") {
		t.Errorf("dialect migrations are not dialect-labelled")
	}

	for name, down := range map[string]string{"sqlite": sqliteDown, "postgres": postgresDown} {
		if !strings.Contains(down, "DROP TABLE IF EXISTS authz_rules") {
			t.Errorf("%s down migration = %q, want DROP TABLE", name, down)
		}
	}

	if _, _, err := policysql.MigrationSQL(policysql.Dialect("mysql")); !errors.Is(err, policysql.ErrInvalidConfig) {
		t.Errorf("MigrationSQL(mysql) = %v, want ErrInvalidConfig", err)
	}

	for raw, want := range map[string]policysql.Dialect{
		"":         policysql.SQLite,
		"sqlite":   policysql.SQLite,
		"postgres": policysql.Postgres,
	} {
		got, err := policysql.ParseDialect(raw)
		if err != nil || got != want {
			t.Errorf("ParseDialect(%q) = %q, %v; want %q", raw, got, err, want)
		}
	}

	if _, err := policysql.New(nil, policysql.Options{}); !errors.Is(err, policysql.ErrInvalidConfig) {
		t.Errorf("New(nil) = %v, want ErrInvalidConfig", err)
	}

	if _, err := policysql.New(&sql.DB{}, policysql.Options{Dialect: "mysql"}); !errors.Is(err, policysql.ErrInvalidConfig) {
		t.Errorf("New(mysql) = %v, want ErrInvalidConfig", err)
	}

	if err := policysql.Migrate(context.Background(), nil, policysql.SQLite); !errors.Is(err, policysql.ErrInvalidConfig) {
		t.Errorf("Migrate(nil) = %v, want ErrInvalidConfig", err)
	}
}

func TestMigrate_sqliteUpDownAndIdempotence(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "policy.db")
	dsn := "file:" + path + "?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)"

	conn, err := db.Open(ctx, db.Config{Driver: "sqlite", DSN: dsn})
	if err != nil {
		t.Fatalf("db.Open(sqlite): %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })

	tableExists := func() bool {
		t.Helper()

		var count int
		if err := conn.QueryRowContext(ctx, "SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = 'authz_rules'").Scan(&count); err != nil {
			t.Fatalf("query sqlite_master: %v", err)
		}

		return count == 1
	}

	if tableExists() {
		t.Fatal("authz_rules existed before migration")
	}

	if err := policysql.Migrate(ctx, conn, policysql.SQLite); err != nil {
		t.Fatalf("Migrate: %v", err)
	}

	if !tableExists() {
		t.Fatal("authz_rules missing after Migrate")
	}

	if err := policysql.Migrate(ctx, conn, policysql.SQLite); err != nil {
		t.Fatalf("second Migrate = %v, want nil (idempotent)", err)
	}

	_, down, err := policysql.MigrationSQL(policysql.SQLite)
	if err != nil {
		t.Fatalf("MigrationSQL: %v", err)
	}

	if _, err := conn.ExecContext(ctx, down); err != nil {
		t.Fatalf("apply down migration: %v", err)
	}

	if tableExists() {
		t.Fatal("authz_rules still exists after down migration")
	}

	if _, err := conn.ExecContext(ctx, down); err != nil {
		t.Fatalf("second down migration = %v, want nil (idempotent)", err)
	}

	if err := policysql.Migrate(ctx, conn, policysql.SQLite); err != nil {
		t.Fatalf("Migrate after down: %v", err)
	}

	if !tableExists() {
		t.Fatal("authz_rules missing after re-Migrate")
	}
}

//nolint:gocognit,funlen // round-trip scenario asserts grants, roles, enforcement, and reload in sequence.
func TestStore_roundTripsGrantsRolesWildcardsAndReload(t *testing.T) {
	ctx := context.Background()
	store, _ := openStore(t)

	enf, err := policy.NewFromString(readModel(t, "rbac_model.conf"), store)
	if err != nil {
		t.Fatalf("policy.NewFromString: %v", err)
	}

	mustAdd := func(sec, ptype string, rule ...string) {
		t.Helper()

		if err := store.AddPolicy(sec, ptype, rule); err != nil {
			t.Fatalf("store.AddPolicy(%s,%s,%v): %v", sec, ptype, rule, err)
		}
	}

	mustAdd("p", "p", "admin", "/data", "read")
	mustAdd("p", "p", "admin", "/data", "write")
	mustAdd("p", "p", "viewer", "/data", "read")
	mustAdd("g", "g", "alice", "admin")
	mustAdd("g", "g", "bob", "viewer")

	if err := enf.LoadPolicy(); err != nil {
		t.Fatalf("Enforcer.LoadPolicy: %v", err)
	}

	tests := []struct {
		sub, obj, act string
		want          bool
	}{
		{"alice", "/data", "read", true},
		{"alice", "/data", "write", true},
		{"bob", "/data", "read", true},
		{"bob", "/data", "write", false},
		{"eve", "/data", "read", false},
	}

	for _, tt := range tests {
		got, err := enf.Enforce(tt.sub, tt.obj, tt.act)
		if err != nil {
			t.Fatalf("Enforce(%s,%s,%s): %v", tt.sub, tt.obj, tt.act, err)
		}

		if got != tt.want {
			t.Errorf("Enforce(%s,%s,%s) = %v, want %v", tt.sub, tt.obj, tt.act, got, tt.want)
		}
	}

	records, err := store.List(ctx, policysql.Filter{})
	if err != nil {
		t.Fatalf("List: %v", err)
	}

	if len(records) != 5 {
		t.Fatalf("List len = %d, want 5: %+v", len(records), records)
	}

	for _, record := range records {
		switch record.Kind {
		case policysql.KindGrant:
			if record.Effect != policysql.EffectAllow {
				t.Errorf("grant effect = %q, want allow", record.Effect)
			}
		case policysql.KindRole:
			if record.Action != "" || record.Effect != "" {
				t.Errorf("role record = %+v, want empty action and effect", record)
			}
		default:
			t.Errorf("unexpected kind %q", record.Kind)
		}
	}

	// External adapter writes become visible after reload.
	mustAdd("p", "p", "carol", "/data", "read")
	mustAdd("g", "g", "dave", "admin")

	allowed, err := enf.Enforce("carol", "/data", "read")
	if err != nil {
		t.Fatalf("Enforce(carol): %v", err)
	}

	if allowed {
		t.Error("carol allowed before reload")
	}

	if err := enf.LoadPolicy(); err != nil {
		t.Fatalf("reload: %v", err)
	}

	for _, subject := range []string{"carol", "dave"} {
		allowed, err := enf.Enforce(subject, "/data", "read")
		if err != nil {
			t.Fatalf("Enforce(%s): %v", subject, err)
		}

		if !allowed {
			t.Errorf("%s denied after reload", subject)
		}
	}

	if _, err := enf.RemoveGroupingPolicy("alice", "admin"); err != nil {
		t.Fatalf("RemoveGroupingPolicy: %v", err)
	}

	allowed, err = enf.Enforce("alice", "/data", "read")
	if err != nil {
		t.Fatalf("Enforce(alice): %v", err)
	}

	if allowed {
		t.Error("alice still allowed after role removal")
	}

	roles, err := store.List(ctx, policysql.Filter{Kind: policysql.KindRole, Subject: "alice"})
	if err != nil {
		t.Fatalf("List(alice roles): %v", err)
	}

	if len(roles) != 0 {
		t.Errorf("alice role rows = %+v, want none", roles)
	}
}

func TestStore_roundTripsWildcardRules(t *testing.T) {
	store, _ := openStore(t)

	enf, err := policy.NewFromString(readModel(t, "wildcard_model.conf"), store)
	if err != nil {
		t.Fatalf("policy.NewFromString: %v", err)
	}

	if _, err := enf.AddPolicy("editor", "*", "read"); err != nil {
		t.Fatalf("AddPolicy wildcard grant: %v", err)
	}

	if _, err := enf.AddGroupingPolicy("alice", "editor"); err != nil {
		t.Fatalf("AddGroupingPolicy: %v", err)
	}

	allowed, err := enf.Enforce("alice", "/anything", "read")
	if err != nil || !allowed {
		t.Fatalf("Enforce wildcard read = %v, %v; want true, nil", allowed, err)
	}

	allowed, err = enf.Enforce("alice", "/anything", "write")
	if err != nil || allowed {
		t.Fatalf("Enforce wildcard write = %v, %v; want false, nil", allowed, err)
	}

	reloaded, err := policy.NewFromString(readModel(t, "wildcard_model.conf"), store)
	if err != nil {
		t.Fatalf("reload enforcer: %v", err)
	}

	allowed, err = reloaded.Enforce("alice", "/reloaded", "read")
	if err != nil || !allowed {
		t.Fatalf("Enforce reloaded wildcard = %v, %v; want true, nil", allowed, err)
	}
}

func TestStore_roundTripsEffects(t *testing.T) {
	ctx := context.Background()
	store, _ := openStore(t)

	enf, err := policy.NewFromString(readModel(t, "effect_model.conf"), store)
	if err != nil {
		t.Fatalf("policy.NewFromString: %v", err)
	}

	if _, err := enf.AddPolicy("alice", "*", "read", "allow"); err != nil {
		t.Fatalf("AddPolicy allow: %v", err)
	}

	if _, err := enf.AddPolicy("alice", "/secrets", "read", "deny"); err != nil {
		t.Fatalf("AddPolicy deny: %v", err)
	}

	if _, err := enf.AddGroupingPolicy("alice", "reader"); err != nil {
		t.Fatalf("AddGroupingPolicy: %v", err)
	}

	if _, err := enf.AddPolicy("reader", "*", "read", "allow"); err != nil {
		t.Fatalf("AddPolicy role allow: %v", err)
	}

	allowed, err := enf.Enforce("alice", "/docs", "read")
	if err != nil || !allowed {
		t.Fatalf("Enforce(/docs) = %v, %v; want true, nil", allowed, err)
	}

	allowed, err = enf.Enforce("alice", "/secrets", "read")
	if err != nil || allowed {
		t.Fatalf("Enforce(/secrets) = %v, %v; want false, nil", allowed, err)
	}

	records, err := store.List(ctx, policysql.Filter{Kind: policysql.KindGrant, Subject: "alice"})
	if err != nil {
		t.Fatalf("List(alice grants): %v", err)
	}

	effects := map[string]string{}
	for _, record := range records {
		effects[record.Object] = record.Effect
	}

	if effects["*"] != policysql.EffectAllow || effects["/secrets"] != policysql.EffectDeny {
		t.Errorf("stored effects = %+v, want * allow and /secrets deny", effects)
	}

	reloaded, err := policy.NewFromString(readModel(t, "effect_model.conf"), store)
	if err != nil {
		t.Fatalf("reload enforcer: %v", err)
	}

	allowed, err = reloaded.Enforce("alice", "/secrets", "read")
	if err != nil || allowed {
		t.Fatalf("reloaded Enforce(/secrets) = %v, %v; want false, nil", allowed, err)
	}
}

func TestStore_savePolicyReplacesRowsAndPreservesEffects(t *testing.T) {
	ctx := context.Background()
	store, _ := openStore(t)

	if err := store.AddPolicy("p", "p", []string{"stale", "/old", "read"}); err != nil {
		t.Fatalf("seed stale AddPolicy: %v", err)
	}

	model := readModel(t, "effect_model.conf")

	enf, err := policy.NewFromString(model, policy.NewMemoryAdapterWithPolicies([][]string{
		{"p", "alice", "*", "read", "allow"},
		{"p", "alice", "/secrets", "read", "deny"},
		{"g", "alice", "reader"},
		{"p", "reader", "*", "read", "allow"},
	}))
	if err != nil {
		t.Fatalf("policy.NewFromString: %v", err)
	}

	if err := store.SavePolicy(enf.GetModel()); err != nil {
		t.Fatalf("SavePolicy: %v", err)
	}

	records, err := store.List(ctx, policysql.Filter{})
	if err != nil {
		t.Fatalf("List after SavePolicy: %v", err)
	}

	if len(records) != 4 {
		t.Fatalf("List after SavePolicy len = %d, want 4: %+v", len(records), records)
	}

	got := map[string]string{}
	for _, record := range records {
		if record.Subject == "stale" {
			t.Errorf("stale row survived SavePolicy: %+v", record)
		}

		key := fmt.Sprintf("%s/%s/%s/%s/%s", record.Kind, record.Subject, record.Object, record.Action, record.Effect)
		got[key] = record.Effect
	}

	if _, ok := got["grant/alice/*/read/allow"]; !ok {
		t.Errorf("allow grant missing after SavePolicy: %+v", records)
	}

	if _, ok := got["grant/alice//secrets/read/deny"]; !ok {
		t.Errorf("deny grant missing after SavePolicy: %+v", records)
	}

	if _, ok := got["role/alice/reader//"]; !ok {
		t.Errorf("role assignment missing after SavePolicy: %+v", records)
	}

	reloaded, err := policy.NewFromString(model, store)
	if err != nil {
		t.Fatalf("policy.NewFromString reload: %v", err)
	}

	allowed, err := reloaded.Enforce("alice", "/docs", "read")
	if err != nil || !allowed {
		t.Fatalf("Enforce(/docs) = %v, %v; want true, nil", allowed, err)
	}

	allowed, err = reloaded.Enforce("alice", "/secrets", "read")
	if err != nil || allowed {
		t.Fatalf("Enforce(/secrets) = %v, %v; want false, nil", allowed, err)
	}
}

func TestStore_validatesRuleAndFilterInput(t *testing.T) {
	ctx := context.Background()
	store, _ := openStore(t)

	unsupported := []struct {
		sec, ptype string
		rule       []string
	}{
		{"p", "p2", []string{"alice", "/a", "read"}},
		{"p", "g", []string{"alice", "admin"}},
		{"g", "p", []string{"alice", "admin"}},
		{"g", "g2", []string{"alice", "admin"}},
	}

	for _, tt := range unsupported {
		if err := store.AddPolicy(tt.sec, tt.ptype, tt.rule); !errors.Is(err, policysql.ErrUnsupportedPolicy) {
			t.Errorf("AddPolicy(%s,%s,%v) = %v, want ErrUnsupportedPolicy", tt.sec, tt.ptype, tt.rule, err)
		}
	}

	malformed := []struct {
		sec, ptype string
		rule       []string
	}{
		{"p", "p", []string{"alice", "/a"}},
		{"p", "p", []string{"alice", "/a", "read", "allow", "extra"}},
		{"p", "p", []string{"", "/a", "read"}},
		{"p", "p", []string{"alice", "", "read"}},
		{"p", "p", []string{"alice", "/a", ""}},
		{"p", "p", []string{"alice", "/a", "read", "maybe"}},
		{"g", "g", []string{"alice"}},
		{"g", "g", []string{"alice", "admin", "extra"}},
		{"g", "g", []string{"", "admin"}},
		{"g", "g", []string{"alice", ""}},
	}

	for _, tt := range malformed {
		if err := store.AddPolicy(tt.sec, tt.ptype, tt.rule); !errors.Is(err, policysql.ErrInvalidRule) {
			t.Errorf("AddPolicy(%s,%s,%v) = %v, want ErrInvalidRule", tt.sec, tt.ptype, tt.rule, err)
		}

		if err := store.RemovePolicy(tt.sec, tt.ptype, tt.rule); !errors.Is(err, policysql.ErrInvalidRule) {
			t.Errorf("RemovePolicy(%s,%s,%v) = %v, want ErrInvalidRule", tt.sec, tt.ptype, tt.rule, err)
		}
	}

	if _, err := store.List(ctx, policysql.Filter{Kind: "other"}); !errors.Is(err, policysql.ErrInvalidRule) {
		t.Errorf("List(other kind) = %v, want ErrInvalidRule", err)
	}

	if err := store.RemoveFilteredPolicy("p", "p2", 0, "alice"); !errors.Is(err, policysql.ErrUnsupportedPolicy) {
		t.Errorf("RemoveFilteredPolicy(p2) = %v, want ErrUnsupportedPolicy", err)
	}

	if err := store.RemoveFilteredPolicy("p", "p", -1, "alice"); !errors.Is(err, policysql.ErrInvalidRule) {
		t.Errorf("RemoveFilteredPolicy(-1) = %v, want ErrInvalidRule", err)
	}

	if err := store.RemoveFilteredPolicy("p", "p", 3, "allow", "extra"); !errors.Is(err, policysql.ErrInvalidRule) {
		t.Errorf("RemoveFilteredPolicy(out of range grant) = %v, want ErrInvalidRule", err)
	}

	if err := store.RemoveFilteredPolicy("g", "g", 2, "admin"); !errors.Is(err, policysql.ErrInvalidRule) {
		t.Errorf("RemoveFilteredPolicy(out of range role) = %v, want ErrInvalidRule", err)
	}

	if err := store.SavePolicy(nil); !errors.Is(err, policysql.ErrInvalidConfig) {
		t.Errorf("SavePolicy(nil) = %v, want ErrInvalidConfig", err)
	}
}

func TestStore_savePolicyIsAtomicOnInvalidAndDuplicateRows(t *testing.T) {
	ctx := context.Background()
	store, _ := openStore(t)

	if err := store.AddPolicy("p", "p", []string{"bob", "/data", "read"}); err != nil {
		t.Fatalf("seed AddPolicy: %v", err)
	}

	enf, err := policy.NewFromString(readModel(t, "rbac_model.conf"), store)
	if err != nil {
		t.Fatalf("policy.NewFromString: %v", err)
	}

	invalidModel := enf.GetModel()
	if err := invalidModel.AddPolicy("p", "p", []string{"", "/bad", "read"}); err != nil {
		t.Fatalf("inject malformed model rule: %v", err)
	}

	if err := store.SavePolicy(invalidModel); !errors.Is(err, policysql.ErrInvalidRule) {
		t.Errorf("SavePolicy(invalid) = %v, want ErrInvalidRule", err)
	}

	records, err := store.List(ctx, policysql.Filter{})
	if err != nil {
		t.Fatalf("List after invalid SavePolicy: %v", err)
	}

	if len(records) != 1 || records[0].Subject != "bob" {
		t.Fatalf("store mutated by invalid SavePolicy: %+v", records)
	}

	duplicateEnforcer, err := policy.NewFromString(readModel(t, "rbac_model.conf"), store)
	if err != nil {
		t.Fatalf("policy.NewFromString(duplicate): %v", err)
	}

	duplicateModel := duplicateEnforcer.GetModel()
	if err := duplicateModel.AddPolicy("p", "p", []string{"alice", "/a", "read"}); err != nil {
		t.Fatalf("inject first duplicate model rule: %v", err)
	}

	if err := duplicateModel.AddPolicy("p", "p", []string{"alice", "/a", "read"}); err != nil {
		t.Fatalf("inject second duplicate model rule: %v", err)
	}

	if err := store.SavePolicy(duplicateModel); !errors.Is(err, policysql.ErrExists) {
		t.Errorf("SavePolicy(duplicate) = %v, want ErrExists", err)
	}

	records, err = store.List(ctx, policysql.Filter{})
	if err != nil {
		t.Fatalf("List after duplicate SavePolicy: %v", err)
	}

	if len(records) != 1 || records[0].Subject != "bob" {
		t.Fatalf("store mutated by failed transaction: %+v", records)
	}
}

func TestStore_handlesDuplicatesAndUniqueConstraint(t *testing.T) {
	ctx := context.Background()
	store, conn := openStore(t)

	grant := []string{"alice", "/data", "read"}
	if err := store.AddPolicy("p", "p", grant); err != nil {
		t.Fatalf("first AddPolicy: %v", err)
	}

	if err := store.AddPolicy("p", "p", grant); !errors.Is(err, policysql.ErrExists) {
		t.Errorf("duplicate AddPolicy = %v, want ErrExists", err)
	}

	role := []string{"alice", "admin"}
	if err := store.AddPolicy("g", "g", role); err != nil {
		t.Fatalf("first role AddPolicy: %v", err)
	}

	if err := store.AddPolicy("g", "g", role); !errors.Is(err, policysql.ErrExists) {
		t.Errorf("duplicate role AddPolicy = %v, want ErrExists", err)
	}

	if err := store.AddPolicy("p", "p", []string{"alice", "/data", "read", "deny"}); err != nil {
		t.Fatalf("different-effect grant: %v", err)
	}

	if _, err := conn.ExecContext(
		ctx,
		"INSERT INTO authz_rules (kind, subject, object, action, effect) VALUES (?, ?, ?, ?, ?)",
		"grant", "alice", "/data", "read", "allow",
	); err == nil {
		t.Error("direct duplicate INSERT succeeded, want unique constraint violation")
	}

	records, err := store.List(ctx, policysql.Filter{Subject: "alice"})
	if err != nil {
		t.Fatalf("List: %v", err)
	}

	if len(records) != 3 {
		t.Errorf("List(alice) len = %d, want 3: %+v", len(records), records)
	}
}

func TestStore_rejectsMalformedStoredRows(t *testing.T) {
	ctx := context.Background()
	store, conn := openStore(t)

	enf, err := policy.NewFromString(readModel(t, "rbac_model.conf"), store)
	if err != nil {
		t.Fatalf("policy.NewFromString: %v", err)
	}

	insertRaw := func(kind, subject, object, action, effect string) error {
		t.Helper()

		_, err := conn.ExecContext(
			ctx,
			"INSERT INTO authz_rules (kind, subject, object, action, effect) VALUES (?, ?, ?, ?, ?)",
			kind, subject, object, action, effect,
		)

		return err
	}

	clearRaw := func() {
		t.Helper()

		if _, err := conn.ExecContext(ctx, "DELETE FROM authz_rules"); err != nil {
			t.Fatalf("clear authz_rules: %v", err)
		}
	}

	if err := insertRaw("other", "alice", "/a", "read", "allow"); err == nil {
		t.Error("INSERT with invalid kind succeeded, want CHECK constraint violation")
	}

	corruptRows := []struct {
		name                            string
		kind, subject, object, act, eft string
	}{
		{"grant missing action", "grant", "alice", "/a", "", "allow"},
		{"grant bad effect", "grant", "alice", "/a", "read", "bogus"},
		{"grant empty subject", "grant", "", "/a", "read", "allow"},
		{"role with action", "role", "alice", "admin", "read", ""},
		{"role with effect", "role", "alice", "admin", "", "allow"},
		{"role empty object", "role", "alice", "", "", ""},
	}

	for _, tt := range corruptRows {
		clearRaw()

		if err := insertRaw(tt.kind, tt.subject, tt.object, tt.act, tt.eft); err != nil {
			t.Fatalf("%s: raw insert: %v", tt.name, err)
		}

		if _, err := store.List(ctx, policysql.Filter{}); !errors.Is(err, policysql.ErrCorrupt) {
			t.Errorf("%s: List = %v, want ErrCorrupt", tt.name, err)
		}

		if err := enf.LoadPolicy(); !errors.Is(err, policysql.ErrCorrupt) {
			t.Errorf("%s: LoadPolicy = %v, want ErrCorrupt", tt.name, err)
		}
	}

	clearRaw()

	if err := insertRaw("grant", "alice", "/a", "read", "deny"); err != nil {
		t.Fatalf("insert valid deny row: %v", err)
	}

	if err := enf.LoadPolicy(); !errors.Is(err, policysql.ErrCorrupt) {
		t.Errorf("LoadPolicy(deny into 3-token model) = %v, want ErrCorrupt", err)
	}
}

func TestStore_removeFilteredPolicyScopesByKindAndFields(t *testing.T) {
	ctx := context.Background()
	store, _ := openStore(t)

	seed := []struct {
		sec, ptype string
		rule       []string
	}{
		{"p", "p", []string{"alice", "/a", "read"}},
		{"p", "p", []string{"alice", "/b", "write"}},
		{"p", "p", []string{"bob", "/a", "read"}},
		{"p", "p", []string{"bob", "/b", "write", "deny"}},
		{"g", "g", []string{"alice", "admin"}},
		{"g", "g", []string{"bob", "admin"}},
		{"g", "g", []string{"alice", "viewer"}},
	}

	for _, tt := range seed {
		if err := store.AddPolicy(tt.sec, tt.ptype, tt.rule); err != nil {
			t.Fatalf("seed AddPolicy(%s,%v): %v", tt.ptype, tt.rule, err)
		}
	}

	if err := store.RemoveFilteredPolicy("p", "p", 0, "alice"); err != nil {
		t.Fatalf("RemoveFilteredPolicy(alice grants): %v", err)
	}

	records, err := store.List(ctx, policysql.Filter{Kind: policysql.KindGrant})
	if err != nil {
		t.Fatalf("List grants: %v", err)
	}

	if len(records) != 2 {
		t.Fatalf("grants after alice remove = %+v, want 2 bob rows", records)
	}

	for _, record := range records {
		if record.Subject != "bob" {
			t.Errorf("unexpected surviving grant %+v", record)
		}
	}

	if err := store.RemoveFilteredPolicy("p", "p", 1, "/a"); err != nil {
		t.Fatalf("RemoveFilteredPolicy(/a): %v", err)
	}

	if err := store.RemoveFilteredPolicy("g", "g", 1, "admin"); err != nil {
		t.Fatalf("RemoveFilteredPolicy(admin role): %v", err)
	}

	records, err = store.List(ctx, policysql.Filter{Kind: policysql.KindRole})
	if err != nil {
		t.Fatalf("List roles: %v", err)
	}

	if len(records) != 1 || records[0].Subject != "alice" || records[0].Object != "viewer" {
		t.Fatalf("roles after admin remove = %+v, want alice viewer", records)
	}

	if err := store.RemoveFilteredPolicy("p", "p", 0, "", "/b", "write"); err != nil {
		t.Fatalf("RemoveFilteredPolicy(wildcard subject): %v", err)
	}

	records, err = store.List(ctx, policysql.Filter{Kind: policysql.KindGrant})
	if err != nil {
		t.Fatalf("List grants: %v", err)
	}

	if len(records) != 0 {
		t.Errorf("grants after wildcard filter = %+v, want none", records)
	}

	if err := store.RemoveFilteredPolicy("g", "g", 0, "alice"); err != nil {
		t.Fatalf("RemoveFilteredPolicy(alice roles): %v", err)
	}

	records, err = store.List(ctx, policysql.Filter{})
	if err != nil {
		t.Fatalf("List all: %v", err)
	}

	if len(records) != 0 {
		t.Errorf("records after filtering all = %+v, want none", records)
	}
}

//nolint:gocognit // concurrent worker orchestration asserts each independent failure path.
func TestStore_concurrentReadsAndWritesAreSafe(t *testing.T) {
	ctx := context.Background()
	store, _ := openStore(t)

	enf, err := policy.NewFromString(readModel(t, "rbac_model.conf"), store)
	if err != nil {
		t.Fatalf("policy.NewFromString: %v", err)
	}

	const workers = 10

	var wg sync.WaitGroup

	errs := make(chan error, workers*8)

	for worker := 0; worker < workers; worker++ {
		wg.Add(1)

		go func(n int) {
			defer wg.Done()

			for step := 0; step < 4; step++ {
				subject := fmt.Sprintf("user-%d-%d", n, step)
				grant := []string{subject, "/resource", "read"}
				role := []string{subject, fmt.Sprintf("role-%d", n)}

				if err := store.AddPolicy("p", "p", grant); err != nil {
					errs <- fmt.Errorf("add grant %s: %w", subject, err)

					return
				}

				if err := store.AddPolicy("g", "g", role); err != nil {
					errs <- fmt.Errorf("add role %s: %w", subject, err)

					return
				}

				records, err := store.List(ctx, policysql.Filter{Subject: subject})
				if err != nil {
					errs <- fmt.Errorf("list %s: %w", subject, err)

					return
				}

				if len(records) != 2 {
					errs <- fmt.Errorf("list %s len = %d, want 2", subject, len(records))

					return
				}

				if err := enf.LoadPolicy(); err != nil {
					errs <- fmt.Errorf("reload after add %s: %w", subject, err)

					return
				}

				if err := store.RemovePolicy("p", "p", grant); err != nil {
					errs <- fmt.Errorf("remove grant %s: %w", subject, err)

					return
				}

				if err := store.RemovePolicy("g", "g", role); err != nil {
					errs <- fmt.Errorf("remove role %s: %w", subject, err)

					return
				}

				records, err = store.List(ctx, policysql.Filter{Subject: subject})
				if err != nil {
					errs <- fmt.Errorf("list after remove %s: %w", subject, err)

					return
				}

				if len(records) != 0 {
					errs <- fmt.Errorf("list after remove %s = %+v, want none", subject, records)

					return
				}
			}
		}(worker)
	}

	wg.Wait()
	close(errs)

	for err := range errs {
		t.Error(err)
	}
}

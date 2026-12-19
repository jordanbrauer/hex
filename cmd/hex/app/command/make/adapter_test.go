package make_test

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jordanbrauer/hex/cmd/hex/app/command/make/adapter"
	"github.com/jordanbrauer/hex/cmd/hex/domain/generator"
)

// TestMakeAdapter_defaultsToSQLite proves the default --dialect lands the
// adapter under infrastructure/sqlite with the module-scoped domain import.
func TestMakeAdapter_defaultsToSQLite(t *testing.T) {
	dir := seedProject(t)
	before := tree(t, dir)

	if _, err := runCmd(t, adapter.New(newApp(t)), "user"); err != nil {
		t.Fatalf("execute: %v", err)
	}

	assertAdded(t, dir, before, "infrastructure/sqlite/user_repository.go")

	src := mustRead(t, dir, "infrastructure/sqlite/user_repository.go")
	mustContain(t, "infrastructure/sqlite/user_repository.go", src,
		"package sqlite",
		"type UserRepository struct",
		`"example.com/demo/domain/user"`,
		"var _ user.Repository = (*UserRepository)(nil)",
		`goqu.Dialect(config.String("database.driver"))`,
	)
}

// TestMakeAdapter_dialectSelectsTheTargetDirectory proves --dialect postgres
// changes both the package and the emitted path.
func TestMakeAdapter_dialectSelectsTheTargetDirectory(t *testing.T) {
	dir := seedProject(t)
	before := tree(t, dir)

	if _, err := runCmd(t, adapter.New(newApp(t)), "order", "--dialect", "postgres"); err != nil {
		t.Fatalf("execute: %v", err)
	}

	assertAdded(t, dir, before, "infrastructure/postgres/order_repository.go")

	mustContain(t, "infrastructure/postgres/order_repository.go", mustRead(t, dir, "infrastructure/postgres/order_repository.go"),
		"package postgres",
		"type OrderRepository struct",
		`"example.com/demo/domain/order"`,
	)
}

// TestMakeAdapter_rejectsUnsupportedDialect proves the dialect flag is
// validated before generation, leaving no partial tree.
func TestMakeAdapter_rejectsUnsupportedDialect(t *testing.T) {
	dir := seedProject(t)
	before := tree(t, dir)

	_, err := runCmd(t, adapter.New(newApp(t)), "user", "--dialect", "mysql")
	if err == nil || !strings.Contains(err.Error(), `unsupported dialect "mysql"`) {
		t.Fatalf("execute = %v, want an unsupported-dialect error", err)
	}

	assertTreeUnchanged(t, dir, before)
}

// TestMakeAdapter_refusesToOverwriteWithoutForce proves an existing adapter is
// kept unless --force is passed.
func TestMakeAdapter_refusesToOverwriteWithoutForce(t *testing.T) {
	dir := seedProject(t)

	if _, err := runCmd(t, adapter.New(newApp(t)), "user"); err != nil {
		t.Fatalf("first run: %v", err)
	}

	const edit = "// edited by the developer\n"
	appendFile(t, filepath.Join(dir, "infrastructure/sqlite/user_repository.go"), edit)

	before := tree(t, dir)

	_, err := runCmd(t, adapter.New(newApp(t)), "user")
	if !errors.Is(err, generator.ErrTargetExists) {
		t.Fatalf("unforced rerun = %v, want generator.ErrTargetExists", err)
	}

	assertTreeUnchanged(t, dir, before)

	if _, err := runCmd(t, adapter.New(newApp(t)), "user", "--force"); err != nil {
		t.Fatalf("forced rerun: %v", err)
	}

	mustNotContain(t, "infrastructure/sqlite/user_repository.go", mustRead(t, dir, "infrastructure/sqlite/user_repository.go"), edit)
}

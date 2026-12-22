package make_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/jordanbrauer/hex/cmd/hex/app/command/make/seeder"
	"github.com/jordanbrauer/hex/cmd/hex/domain/generator"
)

func TestMakeSeeder_writesAndWiresDatabaseSeeder(t *testing.T) {
	dir := seedProject(t)
	before := tree(t, dir)

	out, err := runCmd(t, seeder.New(newApp(t)), "widget")
	if err != nil {
		t.Fatalf("execute: %v", err)
	}

	assertCreated(t, dir, before, "database/seeders/database_seeder.go", "database/seeders/widget_seeder.go")

	src := mustRead(t, dir, "database/seeders/widget_seeder.go")
	mustContain(t, "seeder", src,
		"package seeders",
		"type WidgetSeeder struct{}",
		"func (WidgetSeeder) Run(_ context.Context, _ Deps) error",
	)

	dbSrc := mustRead(t, dir, "database/seeders/database_seeder.go")
	mustContain(t, "database seeder", dbSrc,
		"package seeders",
		"type Deps struct{}",
		"type DatabaseSeeder struct{}",
		"// hex:seeders",
		"(WidgetSeeder{}).Run(ctx, deps)",
	)
	mustWireAbove(t, "database seeder", dbSrc, "(WidgetSeeder{}).Run(ctx, deps)", "// hex:seeders")
	mustContain(t, "report", out, "added WidgetSeeder")
	assertGoFormatted(t, dir)
}

func TestMakeSeeder_accumulatesAndIsIdempotent(t *testing.T) {
	dir := seedProject(t)

	if _, err := runCmd(t, seeder.New(newApp(t)), "widget"); err != nil {
		t.Fatalf("widget seeder: %v", err)
	}
	if _, err := runCmd(t, seeder.New(newApp(t)), "post"); err != nil {
		t.Fatalf("post seeder: %v", err)
	}

	dbSrc := mustRead(t, dir, "database/seeders/database_seeder.go")
	mustContain(t, "database seeder", dbSrc,
		"(WidgetSeeder{}).Run(ctx, deps)",
		"(PostSeeder{}).Run(ctx, deps)",
	)
	mustWireAbove(t, "widget", dbSrc, "(WidgetSeeder{}).Run(ctx, deps)", "// hex:seeders")
	mustWireAbove(t, "post", dbSrc, "(PostSeeder{}).Run(ctx, deps)", "// hex:seeders")

	if strings.Count(dbSrc, "// hex:seeders") != 1 {
		t.Errorf("database seeder marker duplicated:\n%s", dbSrc)
	}

	before := tree(t, dir)
	if _, err := runCmd(t, seeder.New(newApp(t)), "post", "--force"); err != nil {
		t.Fatalf("forced post seeder: %v", err)
	}
	after := tree(t, dir)
	if strings.Count(after["database/seeders/database_seeder.go"], "(PostSeeder{}).Run(ctx, deps)") != 1 {
		t.Errorf("forced rerun duplicated call:\n%s", after["database/seeders/database_seeder.go"])
	}
	if before["database/seeders/widget_seeder.go"] != after["database/seeders/widget_seeder.go"] {
		t.Error("forced rerun rewrote another seeder")
	}
}

func TestMakeSeeder_refusesOverwriteUnlessForced(t *testing.T) {
	dir := seedProject(t)

	if _, err := runCmd(t, seeder.New(newApp(t)), "widget"); err != nil {
		t.Fatalf("first execute: %v", err)
	}

	before := tree(t, dir)
	_, err := runCmd(t, seeder.New(newApp(t)), "widget")
	if !errors.Is(err, generator.ErrTargetExists) {
		t.Fatalf("second execute = %v, want ErrTargetExists", err)
	}

	assertTreeUnchanged(t, dir, before)
}

func TestMakeSeeder_refusesMissingMarkerBeforeWriting(t *testing.T) {
	dir := seedProject(t)
	custom := "package seeders\n\ntype DatabaseSeeder struct{}\n"
	writeFiles(t, dir, map[string]string{
		"database/seeders/database_seeder.go": custom,
	})
	before := tree(t, dir)

	_, err := runCmd(t, seeder.New(newApp(t)), "widget")
	if err == nil || !strings.Contains(err.Error(), "no // hex:seeders marker") {
		t.Fatalf("execute = %v, want missing-marker error", err)
	}

	assertTreeUnchanged(t, dir, before)
	if got := mustRead(t, dir, "database/seeders/database_seeder.go"); got != custom {
		t.Errorf("unmarked DatabaseSeeder was rewritten:\n%s", got)
	}
}

func TestMakeSeeder_dryRunReportsDatabaseSeederCreationAndWiring(t *testing.T) {
	dir := seedProject(t)
	before := tree(t, dir)

	out, err := runCmd(t, seeder.New(newApp(t)), "widget", "--dry-run")
	if err != nil {
		t.Fatalf("execute: %v", err)
	}

	mustContain(t, "dry-run report", out,
		"would create",
		"database_seeder.go",
		"would wire",
		"add WidgetSeeder above // hex:seeders",
	)
	assertTreeUnchanged(t, dir, before)
}

func TestMakeSeeder_preservesDatabaseSeederEdits(t *testing.T) {
	dir := seedProject(t)
	custom := `package seeders

import "context"

type Deps struct{}

type DatabaseSeeder struct{}

// Run invokes each child seeder in order.
func (DatabaseSeeder) Run(_ context.Context, _ Deps) error {
	// custom note
	// hex:seeders
	return nil
}
`
	writeFiles(t, dir, map[string]string{
		"database/seeders/database_seeder.go": custom,
	})

	if _, err := runCmd(t, seeder.New(newApp(t)), "widget"); err != nil {
		t.Fatalf("execute: %v", err)
	}

	dbSrc := mustRead(t, dir, "database/seeders/database_seeder.go")
	mustContain(t, "database seeder", dbSrc, "// custom note", "(WidgetSeeder{}).Run(ctx, deps)", "// hex:seeders")
	assertGoFormatted(t, dir)
}

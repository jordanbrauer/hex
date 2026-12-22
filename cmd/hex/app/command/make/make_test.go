package make_test

import (
	"errors"
	"go/format"
	"slices"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/jordanbrauer/hex"

	"github.com/jordanbrauer/hex/cmd/hex/app/command/make/adapter"
	"github.com/jordanbrauer/hex/cmd/hex/app/command/make/command"
	"github.com/jordanbrauer/hex/cmd/hex/app/command/make/controller"
	"github.com/jordanbrauer/hex/cmd/hex/app/command/make/domain"
	"github.com/jordanbrauer/hex/cmd/hex/app/command/make/event"
	"github.com/jordanbrauer/hex/cmd/hex/app/command/make/factory"
	"github.com/jordanbrauer/hex/cmd/hex/app/command/make/job"
	"github.com/jordanbrauer/hex/cmd/hex/app/command/make/listener"
	"github.com/jordanbrauer/hex/cmd/hex/app/command/make/lua"
	"github.com/jordanbrauer/hex/cmd/hex/app/command/make/middleware"
	"github.com/jordanbrauer/hex/cmd/hex/app/command/make/migration"
	"github.com/jordanbrauer/hex/cmd/hex/app/command/make/model"
	"github.com/jordanbrauer/hex/cmd/hex/app/command/make/policy"
	"github.com/jordanbrauer/hex/cmd/hex/app/command/make/provider"
	"github.com/jordanbrauer/hex/cmd/hex/app/command/make/request"
	"github.com/jordanbrauer/hex/cmd/hex/app/command/make/seeder"
	maketest "github.com/jordanbrauer/hex/cmd/hex/app/command/make/test"
	"github.com/jordanbrauer/hex/cmd/hex/domain/generator"
)

// generatorCommand names one `hex make` subcommand and the arguments a minimal
// happy-path invocation needs, so cross-cutting behaviour (argument validation,
// project-root detection, --format, --dry-run) can be asserted for every
// generator without duplicating the same test six times.
type generatorCommand struct {
	name  string
	args  []string
	build func(*hex.App) *cobra.Command
	// freeform marks generators whose argument is a label rather than a Go
	// identifier (migrations), so an unfamiliar spelling is the user's choice.
	freeform bool
	// prepare seeds input a generator needs from the project before it runs
	// (a factory needs a domain model to inspect).
	prepare func(*testing.T, string)
}

func generatorCommands() []generatorCommand {
	return []generatorCommand{
		{name: "adapter", args: []string{"user"}, build: adapter.New},
		{name: "command", args: []string{"greet"}, build: command.New},
		{name: "controller", args: []string{"users"}, build: controller.New},
		{name: "domain", args: []string{"user"}, build: domain.New},
		{name: "event", args: []string{"order-placed"}, build: event.New},
		{name: "factory", args: []string{"widget"}, build: factory.New, prepare: seedWidgetModel},
		{name: "job", args: []string{"send-email"}, build: job.New},
		{name: "listener", args: []string{"order-placed"}, build: listener.New},
		{name: "lua", args: []string{"payment"}, build: lua.New},
		{name: "middleware", args: []string{"request-context"}, build: middleware.New},
		{name: "migration", args: []string{"create_users_table"}, build: migration.New, freeform: true},
		{name: "model", args: []string{"widget"}, build: model.New},
		{name: "policy", args: []string{"project"}, build: policy.New},
		{name: "provider", args: []string{"payments"}, build: provider.New},
		{name: "request", args: []string{"create-user"}, build: request.New},
		{name: "seeder", args: []string{"widget"}, build: seeder.New},
		{name: "test", args: []string{"smoke"}, build: maketest.New},
	}
}

func prepareGenerator(t *testing.T, gen generatorCommand, dir string) {
	t.Helper()

	if gen.prepare != nil {
		gen.prepare(t, dir)
	}
}

// seedWidgetModel writes the domain model and repository port a factory
// generator inspects.
func seedWidgetModel(t *testing.T, dir string) {
	t.Helper()

	src := `package widget

import "time"

type Widget struct {
	ID string ` + "`model:\"primary\" db:\"id\"`" + `
	Name string ` + "`db:\"name\" validate:\"required\"`" + `
	Status string ` + "`db:\"status\" validate:\"oneof=draft published\"`" + `
	CreatedAt time.Time ` + "`model:\"readonly\" db:\"created_at\"`" + `
	UpdatedAt time.Time ` + "`model:\"readonly\" db:\"updated_at\"`" + `
}
`

	formatted, err := format.Source([]byte(src))
	if err != nil {
		t.Fatalf("format widget model: %v", err)
	}

	writeFiles(t, dir, map[string]string{
		"domain/widget/widget.go":     string(formatted),
		"domain/widget/repository.go": "package widget\n\nimport \"context\"\n\ntype Repository interface {\n\tCreate(ctx context.Context, input Widget) (Widget, error)\n}\n",
	})
}

// TestMakeCommands_requireExactlyOneName proves every generator goes through
// cobra's argument validation before touching the project.

func TestMakeCommands_requireExactlyOneName(t *testing.T) {
	for _, gen := range generatorCommands() {
		t.Run(gen.name, func(t *testing.T) {
			dir := seedProject(t)
			prepareGenerator(t, gen, dir)

			for _, args := range [][]string{{}, append(slices.Clone(gen.args), "extra")} {
				before := tree(t, dir)

				_, err := runCmd(t, gen.build(newApp(t)), args...)
				if err == nil || !strings.Contains(err.Error(), "accepts 1 arg(s)") {
					t.Fatalf("execute(%v) = %v, want an accepts-1-arg error", args, err)
				}

				assertTreeUnchanged(t, dir, before)
			}
		})
	}
}

// TestMakeCommands_requireAHexProject proves every generator fails fast with
// the project-root error and writes nothing when there is no go.mod.
func TestMakeCommands_requireAHexProject(t *testing.T) {
	for _, gen := range generatorCommands() {
		t.Run(gen.name, func(t *testing.T) {
			dir := projectlessDir(t)
			before := tree(t, dir)

			_, err := runCmd(t, gen.build(newApp(t)), gen.args...)
			if err == nil || !strings.Contains(err.Error(), "go.mod not found") {
				t.Fatalf("execute = %v, want a go.mod-not-found error", err)
			}

			assertTreeUnchanged(t, dir, before)
		})
	}
}

// TestMakeCommands_rejectInvalidNames proves a name the case helpers cannot
// turn into a Go identifier or portable path (the `user:list` a user reaches for
// when they mean `--group user`) fails before any file lands, so a project is
// never left with unparseable code or a partially written generator run.
func TestMakeCommands_rejectInvalidNames(t *testing.T) {
	for _, gen := range generatorCommands() {
		if gen.freeform {
			continue
		}

		t.Run(gen.name, func(t *testing.T) {
			dir := seedProject(t)
			prepareGenerator(t, gen, dir)
			before := tree(t, dir)

			_, err := runCmd(t, gen.build(newApp(t)), "user:list")
			if !errors.Is(err, generator.ErrInvalidName) {
				t.Fatalf("execute = %v, want generator.ErrInvalidName", err)
			}

			if !strings.Contains(err.Error(), "user:list") {
				t.Errorf("error %q should name the rejected argument", err)
			}

			assertTreeUnchanged(t, dir, before)
		})
	}
}

// TestMakeCommands_rejectUnknownFormat proves the shared --format flag is
// validated before any file is written.
func TestMakeCommands_rejectUnknownFormat(t *testing.T) {
	for _, gen := range generatorCommands() {
		t.Run(gen.name, func(t *testing.T) {
			dir := seedProject(t)
			prepareGenerator(t, gen, dir)
			before := tree(t, dir)

			args := append(slices.Clone(gen.args), "--format", "yaml")

			_, err := runCmd(t, gen.build(newApp(t)), args...)
			if err == nil || !strings.Contains(err.Error(), `unknown --format "yaml"`) {
				t.Fatalf("execute = %v, want an unknown-format error", err)
			}

			assertTreeUnchanged(t, dir, before)
		})
	}
}

// TestMakeCommands_writeFormattedGo proves each generator's output is
// gofmt-clean, including the marker wiring it leaves behind, so a freshly
// generated project passes its own `just fmt-check`.
func TestMakeCommands_writeFormattedGo(t *testing.T) {
	for _, gen := range generatorCommands() {
		t.Run(gen.name, func(t *testing.T) {
			dir := seedProject(t)
			prepareGenerator(t, gen, dir)

			if _, err := runCmd(t, gen.build(newApp(t)), gen.args...); err != nil {
				t.Fatalf("execute: %v", err)
			}

			assertGoFormatted(t, dir)
		})
	}
}

// TestMakeCommands_dryRunWritesNothing proves every generator honours
// --dry-run: nothing on disk changes, the report says "would", and the
// projected files are not created.
func TestMakeCommands_dryRunWritesNothing(t *testing.T) {
	for _, gen := range generatorCommands() {
		t.Run(gen.name, func(t *testing.T) {
			dir := seedProject(t)
			prepareGenerator(t, gen, dir)
			before := tree(t, dir)

			args := append(slices.Clone(gen.args), "--dry-run")

			out, err := runCmd(t, gen.build(newApp(t)), args...)
			if err != nil {
				t.Fatalf("execute: %v", err)
			}

			assertTreeUnchanged(t, dir, before)

			if !strings.Contains(out, "would") {
				t.Errorf("dry-run report missing projected actions:\n%s", out)
			}
		})
	}
}

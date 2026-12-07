package make_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/jordanbrauer/hex"

	"github.com/jordanbrauer/hex/cmd/hex/app/command/make/adapter"
	"github.com/jordanbrauer/hex/cmd/hex/app/command/make/command"
	"github.com/jordanbrauer/hex/cmd/hex/app/command/make/controller"
	"github.com/jordanbrauer/hex/cmd/hex/app/command/make/domain"
	"github.com/jordanbrauer/hex/cmd/hex/app/command/make/lua"
	"github.com/jordanbrauer/hex/cmd/hex/app/command/make/migration"
	"github.com/jordanbrauer/hex/cmd/hex/app/command/make/provider"
)

// generatorCommand names one `hex make` subcommand and the arguments a minimal
// happy-path invocation needs, so cross-cutting behaviour (argument validation,
// project-root detection, --format, --dry-run) can be asserted for every
// generator without duplicating the same test six times.
type generatorCommand struct {
	name  string
	args  []string
	build func(*hex.App) *cobra.Command
}

func generatorCommands() []generatorCommand {
	return []generatorCommand{
		{name: "adapter", args: []string{"user"}, build: adapter.New},
		{name: "command", args: []string{"greet"}, build: command.New},
		{name: "controller", args: []string{"users"}, build: controller.New},
		{name: "domain", args: []string{"user"}, build: domain.New},
		{name: "lua", args: []string{"payment"}, build: lua.New},
		{name: "migration", args: []string{"create_users_table"}, build: migration.New},
		{name: "provider", args: []string{"payments"}, build: provider.New},
	}
}

// TestMakeCommands_requireExactlyOneName proves every generator goes through
// cobra's argument validation before touching the project.
func TestMakeCommands_requireExactlyOneName(t *testing.T) {
	for _, gen := range generatorCommands() {
		t.Run(gen.name, func(t *testing.T) {
			dir := seedProject(t)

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

// TestMakeCommands_rejectUnknownFormat proves the shared --format flag is
// validated before any file is written.
func TestMakeCommands_rejectUnknownFormat(t *testing.T) {
	for _, gen := range generatorCommands() {
		t.Run(gen.name, func(t *testing.T) {
			dir := seedProject(t)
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

// TestMakeCommands_dryRunWritesNothing proves every generator honours
// --dry-run: nothing on disk changes, the report says "would", and the
// projected files are not created.
func TestMakeCommands_dryRunWritesNothing(t *testing.T) {
	for _, gen := range generatorCommands() {
		t.Run(gen.name, func(t *testing.T) {
			dir := seedProject(t)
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

package make_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jordanbrauer/hex/cmd/hex/app/command/make/command"
	"github.com/jordanbrauer/hex/cmd/hex/domain/generator"
)

// TestMakeCommand_writesCommandAndWiresRoot proves a top-level command is
// rendered and registered above // hex:commands in app/command/root.go.
func TestMakeCommand_writesCommandAndWiresRoot(t *testing.T) {
	dir := seedProject(t)
	before := tree(t, dir)

	if _, err := runCmd(t, command.New(newApp(t)), "greet"); err != nil {
		t.Fatalf("execute: %v", err)
	}

	assertCreated(t, dir, before, "app/command/greet.go")

	src := mustRead(t, dir, "app/command/greet.go")
	mustContain(t, "app/command/greet.go", src,
		"package command",
		"func Greet(app *hex.App) *cobra.Command",
		`Use:   "greet"`,
	)

	mustWireAbove(t, "app/command/root.go", mustRead(t, dir, "app/command/root.go"), "Greet(app),", "// hex:commands")
}

// TestMakeCommand_rejectsInvalidNamesBeforeWriting proves a colon-style name
// (`user:list`, meaning a `list` command in the `user` group) is rejected before
// any file is written, and points the caller at --group instead of emitting Go
// that does not parse.
func TestMakeCommand_rejectsInvalidNamesBeforeWriting(t *testing.T) {
	cases := map[string][]string{
		"command name": {"user:list"},
		"group name":   {"create", "--group", "user:list"},
	}

	for label, args := range cases {
		t.Run(label, func(t *testing.T) {
			dir := seedProject(t)
			before := tree(t, dir)

			_, err := runCmd(t, command.New(newApp(t)), args...)
			if !errors.Is(err, generator.ErrInvalidName) {
				t.Fatalf("execute(%v) = %v, want generator.ErrInvalidName", args, err)
			}

			assertTreeUnchanged(t, dir, before)
		})
	}
}

// TestMakeCommand_groupCreatesGroupRootAndWiresBothLevels proves --group
// scaffolds the group root, registers it at the top level, and wires the
// subcommand into the group's own // hex:commands:<group> marker.
func TestMakeCommand_groupCreatesGroupRootAndWiresBothLevels(t *testing.T) {
	dir := seedProject(t)
	before := tree(t, dir)

	if _, err := runCmd(t, command.New(newApp(t)), "login", "--group", "auth"); err != nil {
		t.Fatalf("execute: %v", err)
	}

	assertCreated(t, dir, before,
		"app/command/auth/root.go",
		"app/command/auth/login.go",
	)

	groupRoot := mustRead(t, dir, "app/command/auth/root.go")
	mustContain(t, "app/command/auth/root.go", groupRoot,
		"package auth",
		"func Root(app *hex.App) *cobra.Command",
		"// Root returns the `auth` command group.",
	)
	mustWireAbove(t, "app/command/auth/root.go", groupRoot, "Login(app),", "// hex:commands:auth")

	mustContain(t, "app/command/auth/login.go", mustRead(t, dir, "app/command/auth/login.go"),
		"package auth",
		"func Login(app *hex.App) *cobra.Command",
		`Use:   "login"`,
		"// Login returns the `auth login` command.",
	)

	topRoot := mustRead(t, dir, "app/command/root.go")
	mustWireAbove(t, "app/command/root.go", topRoot, "auth.Root(app),", "// hex:commands")
	mustContain(t, "app/command/root.go", topRoot, `"example.com/demo/app/command/auth"`)
}

// TestMakeCommand_existingGroupIsNotRegenerated proves a second subcommand in
// an existing group only wires into that group's root, leaving its contents
// (and the top-level root) untouched.
func TestMakeCommand_existingGroupIsNotRegenerated(t *testing.T) {
	dir := seedProject(t)

	if _, err := runCmd(t, command.New(newApp(t)), "login", "--group", "auth"); err != nil {
		t.Fatalf("first run: %v", err)
	}

	topRoot := mustRead(t, dir, "app/command/root.go")

	if _, err := runCmd(t, command.New(newApp(t)), "logout", "--group", "auth"); err != nil {
		t.Fatalf("second run: %v", err)
	}

	updated := mustRead(t, dir, "app/command/auth/root.go")
	mustWireAbove(t, "app/command/auth/root.go", updated, "Login(app),", "// hex:commands:auth")
	mustWireAbove(t, "app/command/auth/root.go", updated, "Logout(app),", "// hex:commands:auth")

	if got := strings.Count(updated, "func Root(app *hex.App) *cobra.Command"); got != 1 {
		t.Errorf("group root rendered %d times, want 1:\n%s", got, updated)
	}

	if got := mustRead(t, dir, "app/command/root.go"); got != topRoot {
		t.Errorf("existing group rewrote the top-level root.go:\n%s", got)
	}
}

// TestMakeCommand_groupDryRunProjectsGroupRootAndWiring proves the first
// command in a new group can be previewed: the projected group root is wired
// in memory, every action is reported, and no files or directories are written.
func TestMakeCommand_groupDryRunProjectsGroupRootAndWiring(t *testing.T) {
	dir := seedProject(t)
	before := tree(t, dir)

	out, err := runCmd(t, command.New(newApp(t)), "create", "--group", "user", "--dry-run")
	if err != nil {
		t.Fatalf("execute: %v", err)
	}

	groupDir := filepath.Join(dir, "app", "command", "user")
	groupRoot := filepath.Join(groupDir, "root.go")
	topRoot := filepath.Join(dir, "app", "command", "root.go")

	mustContain(t, "dry-run output", out,
		"would mkdir "+groupDir+string(os.PathSeparator),
		"would create "+groupRoot,
		"would wire "+topRoot+" (added user.Root)",
		"would wire "+topRoot+" (import example.com/demo/app/command/user)",
		"would create "+filepath.Join(groupDir, "create.go"),
		"would wire "+groupRoot+" (added Create)",
	)

	assertTreeUnchanged(t, dir, before)

	if _, err := os.Stat(groupDir); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("dry-run created %s (stat err = %v)", groupDir, err)
	}
}

// TestMakeCommand_existingGroupWithoutMarkerStillErrors proves projected
// dry-run wiring does not weaken validation of an existing group root.
func TestMakeCommand_existingGroupWithoutMarkerStillErrors(t *testing.T) {
	dir := seedProject(t)
	writeFiles(t, dir, map[string]string{
		"app/command/auth/root.go": "package auth\n\nfunc Root() {}\n",
	})
	before := tree(t, dir)

	_, err := runCmd(t, command.New(newApp(t)), "logout", "--group", "auth", "--dry-run")
	if err == nil || !strings.Contains(err.Error(), "// hex:commands:auth") {
		t.Fatalf("execute = %v, want missing-marker error", err)
	}

	assertTreeUnchanged(t, dir, before)
}

// TestMakeCommand_refusesToOverwriteWithoutForce proves an existing command is
// kept (root.go untouched) unless --force is passed.
func TestMakeCommand_refusesToOverwriteWithoutForce(t *testing.T) {
	dir := seedProject(t)

	if _, err := runCmd(t, command.New(newApp(t)), "greet"); err != nil {
		t.Fatalf("first run: %v", err)
	}

	const edit = "// edited by the developer\n"
	appendFile(t, filepath.Join(dir, "app/command/greet.go"), edit)

	before := tree(t, dir)

	_, err := runCmd(t, command.New(newApp(t)), "greet")
	if !errors.Is(err, generator.ErrTargetExists) {
		t.Fatalf("unforced rerun = %v, want generator.ErrTargetExists", err)
	}

	assertTreeUnchanged(t, dir, before)

	if _, err := runCmd(t, command.New(newApp(t)), "greet", "--force"); err != nil {
		t.Fatalf("forced rerun: %v", err)
	}

	mustNotContain(t, "app/command/greet.go", mustRead(t, dir, "app/command/greet.go"), edit)
}

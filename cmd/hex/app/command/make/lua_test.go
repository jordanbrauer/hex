package make_test

import (
	"context"
	"encoding/json"
	"go/format"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jordanbrauer/hex/cmd/hex/app/command/make/lua"
	"github.com/jordanbrauer/hex/cmd/hex/domain/generator"
)

// runLuaCmd executes the lua command with stderr captured as well, so a test
// can assert the manual install snippet printed when app/boot.go carries no
// provider marker.
func runLuaCmd(t *testing.T, args ...string) (stdout, stderr string, err error) {
	t.Helper()

	cmd := lua.New(newApp(t))

	var out, errOut strings.Builder

	cmd.SetOut(&out)
	cmd.SetErr(&errOut)
	cmd.SilenceErrors = true
	cmd.SilenceUsage = true
	cmd.SetArgs(args)

	err = cmd.ExecuteContext(context.Background())

	return out.String(), errOut.String(), err
}

// assertGofmt proves each file parses and is already gofmt-formatted, the
// promise the scaffolder makes about every file it emits.
func assertGofmt(t *testing.T, dir string, files ...string) {
	t.Helper()

	for _, rel := range files {
		src := []byte(mustRead(t, dir, rel))

		formatted, err := format.Source(src)
		if err != nil {
			t.Errorf("%s does not parse: %v", rel, err)

			continue
		}

		if string(formatted) != string(src) {
			t.Errorf("%s is not gofmt-clean:\n%s\nwant:\n%s", rel, src, formatted)
		}
	}
}

// TestMakeLua_writesTheBindingPackage proves one invocation emits the whole
// decision-18 package: a Cobra-shaped descriptor, embedded docs, a placeholder
// stub, and a black-box test, with --provider left opt-in.
func TestMakeLua_writesTheBindingPackage(t *testing.T) {
	dir := seedProject(t)
	before := tree(t, dir)

	out, err := runCmd(t, lua.New(newApp(t)), "payment")
	if err != nil {
		t.Fatalf("execute: %v", err)
	}

	assertCreated(t, dir, before,
		"payment/lua/module.go",
		"payment/lua/module.md",
		"payment/lua/docs/greet.md",
		"payment/lua/payment.d.tl",
		"payment/lua/lua_test.go",
	)

	mustContain(t, "payment/lua/module.go", mustRead(t, dir, "payment/lua/module.go"),
		"package lua",
		"func New(b Bindings) *lua.Module",
		`lua.NewModule("payment")`,
		`lua.FuncDoc(docsFS, "greet")`,
		`lua.Returns("string", "string")`,
		"func (b Bindings) greet(c *lua.Call) (lua.Value, error)",
		"c.OptDecode(2, &opts)",
		"//go:embed payment.d.tl",
		"//go:embed module.md",
		"//go:embed docs/*.md",
	)

	mustContain(t, "payment/lua/module.md", mustRead(t, dir, "payment/lua/module.md"),
		"`payment` is the Lua surface of example.com/demo/payment",
		"`(value, err)` tuple",
	)

	mustContain(t, "payment/lua/docs/greet.md", mustRead(t, dir, "payment/lua/docs/greet.md"),
		"`options` is an optional table",
		"`Call.OptDecode`",
		"`(greeting, nil)`",
	)

	mustContain(t, "payment/lua/payment.d.tl", mustRead(t, dir, "payment/lua/payment.d.tl"),
		"Placeholder type stub for the `payment` Lua module",
		"local record payment",
		"greet: function(name: string, options: {string:any}): (string, string)",
		"return payment",
	)

	mustContain(t, "payment/lua/lua_test.go", mustRead(t, dir, "payment/lua/lua_test.go"),
		"package lua_test",
		`"example.com/demo/payment/lua"`,
		"func TestGreet_returnsTheValueAndErrorTuple",
		"typed options",
	)

	assertGofmt(t, dir,
		"payment/lua/module.go",
		"payment/lua/lua_test.go",
	)

	if _, ok := tree(t, dir)["payment/lua/provider/provider.go"]; ok {
		t.Error("provider was scaffolded without --provider")
	}

	if !strings.Contains(out, "payment/lua/module.go") {
		t.Errorf("report missing created file:\n%s", out)
	}
}

// TestMakeLua_providerWiresTheBootFile proves --provider emits the module
// installer and registers it above // hex:providers with an aliased import
// that compiles next to the app's own app/provider package.
func TestMakeLua_providerWiresTheBootFile(t *testing.T) {
	dir := seedProject(t)
	before := tree(t, dir)

	out, err := runCmd(t, lua.New(newApp(t)), "payment", "--provider")
	if err != nil {
		t.Fatalf("execute: %v", err)
	}

	assertCreated(t, dir, before,
		"payment/lua/module.go",
		"payment/lua/module.md",
		"payment/lua/docs/greet.md",
		"payment/lua/payment.d.tl",
		"payment/lua/lua_test.go",
		"payment/lua/provider/provider.go",
	)

	mustContain(t, "payment/lua/provider/provider.go", mustRead(t, dir, "payment/lua/provider/provider.go"),
		"package provider",
		"type Provider struct",
		"provider.Base",
		`container.Make[*hexlua.Environment](app, "lua")`,
		"lua.New(lua.Bindings{}).Install(env)",
	)

	boot := mustRead(t, dir, "app/boot.go")
	mustContain(t, "app/boot.go", boot,
		`paymentluaprovider "example.com/demo/payment/lua/provider"`,
	)
	mustWireAbove(t, "app/boot.go", boot, "&paymentluaprovider.Provider{},", "// hex:providers")
	assertGofmt(t, dir, "payment/lua/provider/provider.go", "app/boot.go")

	if !strings.Contains(out, "added paymentluaprovider.Provider") {
		t.Errorf("report missing the provider wire action:\n%s", out)
	}
}

// TestMakeLua_providerWithoutMarkerPrintsSnippet proves a boot file with no
// marker is left byte-for-byte alone and the install snippet goes to stderr
// instead of the generator patching arbitrary Go.
func TestMakeLua_providerWithoutMarkerPrintsSnippet(t *testing.T) {
	dir := seedProject(t)

	const noMarker = `package app

import "github.com/jordanbrauer/hex"

// Boot registers providers.
func Boot(kernel *hex.App) error {
	return kernel.Register()
}
`

	writeFiles(t, dir, map[string]string{"app/boot.go": noMarker})

	stdout, stderr, err := runLuaCmd(t, "payment", "--provider")
	if err != nil {
		t.Fatalf("execute: %v", err)
	}

	if got := mustRead(t, dir, "app/boot.go"); got != noMarker {
		t.Errorf("boot file was patched despite the missing marker:\n%s", got)
	}

	mustContain(t, "stderr", stderr,
		"app/boot.go has no // hex:providers marker",
		`import paymentluaprovider "example.com/demo/payment/lua/provider"`,
		"&paymentluaprovider.Provider{},",
	)

	mustNotContain(t, "stdout", stdout, "wire app/boot.go")
	mustContain(t, "stdout", stdout, "register paymentluaprovider.Provider{} manually")
}

// TestMakeLua_dryRunJSONReportsFilesAndWiring proves --dry-run --format json
// projects every file plus the marker wiring while writing nothing.
func TestMakeLua_dryRunJSONReportsFilesAndWiring(t *testing.T) {
	dir := seedProject(t)
	before := tree(t, dir)

	out, err := runCmd(t, lua.New(newApp(t)), "payment", "--provider", "--dry-run", "--format", "json")
	if err != nil {
		t.Fatalf("execute: %v", err)
	}

	assertTreeUnchanged(t, dir, before)

	var report struct {
		DryRun  bool               `json:"dry_run"`
		Actions []generator.Action `json:"actions"`
	}

	if err := json.Unmarshal([]byte(out), &report); err != nil {
		t.Fatalf("output is not JSON: %v\n%s", err, out)
	}

	if !report.DryRun {
		t.Error("dry_run = false, want true")
	}

	kinds := map[string]bool{}
	paths := map[string]bool{}

	for _, a := range report.Actions {
		kinds[a.Kind] = true
		paths[a.Path] = true
	}

	if !kinds["create"] || !kinds["wire"] {
		t.Errorf("actions missing create/wire: %+v", report.Actions)
	}

	if !paths[filepath.Join(dir, "payment", "lua", "module.go")] {
		t.Errorf("report missing the module file: %+v", report.Actions)
	}
}

// TestMakeLua_normalisesThePackageName proves the argument reaches the
// directory, module name, import alias, and generated test.
func TestMakeLua_normalisesThePackageName(t *testing.T) {
	dir := seedProject(t)

	if _, err := runCmd(t, lua.New(newApp(t)), "audit-log"); err != nil {
		t.Fatalf("execute: %v", err)
	}

	mustContain(t, "auditlog/lua/module.go", mustRead(t, dir, "auditlog/lua/module.go"),
		`lua.NewModule("auditlog")`,
	)
	mustContain(t, "auditlog/lua/lua_test.go", mustRead(t, dir, "auditlog/lua/lua_test.go"),
		`"example.com/demo/auditlog/lua"`,
		"func TestGreet_returnsTheValueAndErrorTuple",
	)
}

// TestMakeLua_rejectsNamesThatCannotFormAnIdentifier proves a name whose
// normal form cannot start a Go identifier fails before writing anything.
func TestMakeLua_rejectsNamesThatCannotFormAnIdentifier(t *testing.T) {
	dir := seedProject(t)
	before := tree(t, dir)

	_, err := runCmd(t, lua.New(newApp(t)), "2fa")
	if err == nil || !strings.Contains(err.Error(), "must start with a letter") {
		t.Fatalf("execute = %v, want a must-start-with-a-letter error", err)
	}

	assertTreeUnchanged(t, dir, before)
}

// TestMakeLua_providerRerunIsIdempotent proves a forced second run does not
// duplicate the import or the registration.
func TestMakeLua_providerRerunIsIdempotent(t *testing.T) {
	dir := seedProject(t)

	if _, err := runCmd(t, lua.New(newApp(t)), "payment", "--provider", "--force"); err != nil {
		t.Fatalf("first run: %v", err)
	}

	first := mustRead(t, dir, "app/boot.go")

	if _, err := runCmd(t, lua.New(newApp(t)), "payment", "--provider", "--force"); err != nil {
		t.Fatalf("second run: %v", err)
	}

	second := mustRead(t, dir, "app/boot.go")
	if first != second {
		t.Errorf("rerun changed app/boot.go:\n%s\nwant:\n%s", second, first)
	}

	if got := strings.Count(second, `paymentluaprovider "example.com/demo/payment/lua/provider"`); got != 1 {
		t.Errorf("import appears %d times, want 1:\n%s", got, second)
	}

	if got := strings.Count(second, "&paymentluaprovider.Provider{},"); got != 1 {
		t.Errorf("registration appears %d times, want 1:\n%s", got, second)
	}
}

// TestMakeLua_providerIgnoresProseMarkerMention proves a line that starts with
// the marker text but is prose (a Go doc comment) is not an insertion point:
// wiring there would splice code into a comment and break the build.
func TestMakeLua_providerIgnoresProseMarkerMention(t *testing.T) {
	dir := seedProject(t)

	const prose = `package app

import "github.com/jordanbrauer/hex"

// hex:providers live above; nothing to do here.
func Boot(kernel *hex.App) error {
	return kernel.Register()
}
`

	writeFiles(t, dir, map[string]string{"app/boot.go": prose})

	_, stderr, err := runLuaCmd(t, "payment", "--provider")
	if err != nil {
		t.Fatalf("execute: %v", err)
	}

	if got := mustRead(t, dir, "app/boot.go"); got != prose {
		t.Errorf("boot file was patched despite the prose-only marker mention:\n%s", got)
	}

	mustContain(t, "stderr", stderr, "app/boot.go has no // hex:providers marker")
}

// TestMakeLua_providerWithoutBootFilePrintsSnippet proves a project with no
// app/boot.go is treated exactly like one with no marker: the package files are
// scaffolded, the file is not invented, and the install snippet is printed.
func TestMakeLua_providerWithoutBootFilePrintsSnippet(t *testing.T) {
	dir := seedProject(t)

	if err := os.Remove(filepath.Join(dir, "app", "boot.go")); err != nil {
		t.Fatalf("remove app/boot.go: %v", err)
	}

	stdout, stderr, err := runLuaCmd(t, "payment", "--provider")
	if err != nil {
		t.Fatalf("execute: %v", err)
	}

	mustContain(t, "stderr", stderr, "app/boot.go has no // hex:providers marker")
	mustContain(t, "stdout", stdout, "register paymentluaprovider.Provider{} manually")
	mustContain(t, "payment/lua/provider/provider.go", mustRead(t, dir, "payment/lua/provider/provider.go"),
		"func (p *Provider) Register(app provider.Application) error",
	)
}

// singleLineImportBoot uses the one-line import form, so there is no import
// block for the provider import to land in.
const singleLineImportBoot = `package app

import "github.com/jordanbrauer/hex"

// Boot registers every provider.
func Boot(kernel *hex.App) error { return kernel.Register(
	// hex:providers
) }
`

// fileScopeMarkerBoot puts // hex:providers above a one-line Boot, so a
// registration inserted there would sit at file scope.
const fileScopeMarkerBoot = `package app

import (
	"github.com/jordanbrauer/hex"
)

// hex:providers
func Boot(kernel *hex.App) error { return kernel.Register() }
`

// singleLineCallBoot keeps Boot's signature and body on one line but leaves
// the marker inside its multi-line Register call, a shape that can be wired.
const singleLineCallBoot = `package app

import (
	"github.com/jordanbrauer/hex"
)

// Boot registers every provider.
func Boot(kernel *hex.App) error { return kernel.Register(
	// hex:providers
) }
`

// TestMakeLua_providerRejectsUnwireableBootBeforeWriting proves --provider
// preflights app/boot.go: a single-line shape that cannot take the marker
// wiring is rejected before the module or provider files are written, so no
// partial scaffold is left behind.
func TestMakeLua_providerRejectsUnwireableBootBeforeWriting(t *testing.T) {
	shapes := map[string]string{
		"single-line import":              singleLineImportBoot,
		"marker above a single-line Boot": fileScopeMarkerBoot,
	}

	for name, boot := range shapes {
		t.Run(name, func(t *testing.T) {
			dir := seedProject(t)

			writeFiles(t, dir, map[string]string{"app/boot.go": boot})

			before := tree(t, dir)

			_, err := runCmd(t, lua.New(newApp(t)), "payment", "--provider")
			if err == nil {
				t.Fatal("execute = nil, want the boot.go preflight to reject the shape")
			}

			mustContain(t, "error", err.Error(),
				"app/boot.go",
				"no files were written",
				"paymentluaprovider.Provider{}",
			)

			assertTreeUnchanged(t, dir, before)

			if _, statErr := os.Stat(filepath.Join(dir, "payment")); !os.IsNotExist(statErr) {
				t.Errorf("partial scaffold left at payment/: %v", statErr)
			}
		})
	}
}

// TestMakeLua_providerDryRunReportsTheSamePreflightRejection proves --dry-run
// runs the same preflight as a real run and writes nothing while doing it.
func TestMakeLua_providerDryRunReportsTheSamePreflightRejection(t *testing.T) {
	dir := seedProject(t)

	writeFiles(t, dir, map[string]string{"app/boot.go": singleLineImportBoot})

	before := tree(t, dir)

	dryOut, dryErr := runCmd(t, lua.New(newApp(t)), "payment", "--provider", "--dry-run", "--format", "json")
	if dryErr == nil {
		t.Fatal("dry run = nil, want the boot.go preflight to reject the shape")
	}

	if dryOut != "" {
		t.Errorf("dry run reported actions despite the rejection:\n%s", dryOut)
	}

	assertTreeUnchanged(t, dir, before)

	realOut, realErr := runCmd(t, lua.New(newApp(t)), "payment", "--provider")
	if realErr == nil {
		t.Fatal("execute = nil, want the boot.go preflight to reject the shape")
	}

	if dryErr.Error() != realErr.Error() {
		t.Errorf("dry-run error = %q, want the real-run error %q", dryErr, realErr)
	}

	if realOut != "" {
		t.Errorf("real run reported actions despite the rejection:\n%s", realOut)
	}

	assertTreeUnchanged(t, dir, before)
}

// TestMakeLua_providerWiresSingleLineCallBoot proves the preflight is not a
// blanket ban on single-line Boot functions: when the marker sits inside a
// multi-line Register call the wiring is valid, so the run proceeds and wires
// it above the marker like the multi-line shape.
func TestMakeLua_providerWiresSingleLineCallBoot(t *testing.T) {
	dir := seedProject(t)

	writeFiles(t, dir, map[string]string{"app/boot.go": singleLineCallBoot})

	before := tree(t, dir)

	out, err := runCmd(t, lua.New(newApp(t)), "payment", "--provider")
	if err != nil {
		t.Fatalf("execute: %v", err)
	}

	assertCreated(t, dir, before,
		"payment/lua/module.go",
		"payment/lua/module.md",
		"payment/lua/docs/greet.md",
		"payment/lua/payment.d.tl",
		"payment/lua/lua_test.go",
		"payment/lua/provider/provider.go",
	)

	boot := mustRead(t, dir, "app/boot.go")
	mustContain(t, "app/boot.go", boot,
		`paymentluaprovider "example.com/demo/payment/lua/provider"`,
		"&paymentluaprovider.Provider{},",
	)
	mustWireAbove(t, "app/boot.go", boot, "&paymentluaprovider.Provider{},", "// hex:providers")

	// The seeded one-line Boot is not gofmt-canonical to begin with, so the
	// wired file only has to parse: the import wiring gofmt-formats the file,
	// but the marker insertion keeps the marker's indentation rather than
	// reformatting everything.
	if _, parseErr := format.Source([]byte(boot)); parseErr != nil {
		t.Errorf("wired app/boot.go does not parse: %v\n%s", parseErr, boot)
	}

	assertGofmt(t, dir, "payment/lua/provider/provider.go")

	if !strings.Contains(out, "added paymentluaprovider.Provider") {
		t.Errorf("report missing the provider wire action:\n%s", out)
	}
}

package generator_test

import (
	"bytes"
	"context"
	"embed"
	"encoding/json"
	"errors"
	"go/format"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jordanbrauer/hex/cmd/hex/domain/generator"
)

// newService builds a Service with no blueprint repository. Every case
// here drives the filesystem-facing methods (WriteRaw, WireMarker), which
// never consult the repository.
func newService() *generator.Service { return generator.NewService(nil) }

// -- WireMarker: marker insertion ----------------------------------------

// TestWireMarker_insertsBeforeMarker proves a non-dry-run wire lands the
// insertion on its own line above the marker.
func TestWireMarker_insertsBeforeMarker(t *testing.T) {
	src := `package provider

func Boot(app *hex.App) error {
	return app.Register(
		&Database{},
		// hex:providers
	)
}
`

	dir := t.TempDir()
	path := filepath.Join(dir, "boot.go")

	if err := os.WriteFile(path, []byte(src), 0o600); err != nil {
		t.Fatal(err)
	}

	act, err := newService().WireMarker(path, "// hex:providers", "&Payments{},", "added Payments", generator.Options{})
	if err != nil {
		t.Fatalf("WireMarker: %v", err)
	}

	if act == nil || act.Kind != "wire" {
		t.Errorf("expected a wire action, got %+v", act)
	}

	got, _ := os.ReadFile(path) //nolint:gosec // G304: path is built by the test itself (scratch dir or checked-in fixture)

	wantContains := "&Payments{},"
	if !strings.Contains(string(got), wantContains) {
		t.Errorf("file missing %q\n---\n%s", wantContains, got)
	}

	// The insertion must appear above the marker.
	idxIns := strings.Index(string(got), "&Payments{},")
	idxMk := strings.Index(string(got), "// hex:providers")

	if idxIns >= idxMk {
		t.Errorf("insertion at %d not before marker at %d", idxIns, idxMk)
	}
}

// TestWireMarker_idempotent proves re-running a wire that already applied
// records a skip and does not duplicate the insertion.
func TestWireMarker_idempotent(t *testing.T) {
	src := `x
&Payments{},
// hex:providers
y
`
	dir := t.TempDir()
	path := filepath.Join(dir, "f.go")
	_ = os.WriteFile(path, []byte(src), 0o600)

	act, err := newService().WireMarker(path, "// hex:providers", "&Payments{},", "added Payments", generator.Options{})
	if err != nil {
		t.Fatalf("WireMarker: %v", err)
	}

	if act == nil || act.Kind != "skip" {
		t.Errorf("expected a skip action, got %+v", act)
	}

	got, _ := os.ReadFile(path) //nolint:gosec // G304: path is built by the test itself (scratch dir or checked-in fixture)
	if strings.Count(string(got), "&Payments{},") != 1 {
		t.Errorf("insertion duplicated:\n%s", got)
	}
}

// TestWireMarker_missingMarkerErrors proves wiring into a file without the
// marker fails loudly in a real run.
func TestWireMarker_missingMarkerErrors(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "f.go")
	_ = os.WriteFile(path, []byte("nothing here\n"), 0o600)

	if _, err := newService().WireMarker(path, "// hex:providers", "&X{},", "", generator.Options{}); err == nil {
		t.Errorf("expected error for missing marker")
	}
}

// TestWireMarker_missingMarkerErrorsInDryRun proves the dry-run path
// validates the marker's presence without touching disk.
func TestWireMarker_missingMarkerErrorsInDryRun(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "f.go")
	_ = os.WriteFile(path, []byte("no marker here\n"), 0o600)

	if _, err := newService().WireMarker(path, "// hex:providers", "&X{},", "", generator.Options{DryRun: true}); err == nil {
		t.Errorf("expected an error for a missing marker in dry-run")
	}
}

// TestWireMarker_formatsGoTargets proves a Go target comes back gofmt-clean
// after wiring, so a project's own fmt-check does not fail on an inserted field
// or registration.
func TestWireMarker_formatsGoTargets(t *testing.T) {
	src := `package provider

func Web() *provider.Provider {
	return &provider.Provider{
		Namespace: "server",
		// hex:web-provider
	}
}
`

	dir := t.TempDir()
	path := filepath.Join(dir, "web.go")

	if err := os.WriteFile(path, []byte(src), 0o600); err != nil {
		t.Fatal(err)
	}

	// The insertion's spacing is deliberately wrong; gofmt must align it with
	// the existing field.
	if _, err := newService().WireMarker(path, "// hex:web-provider", "AssetsFrom: assetsFromDisk,", "", generator.Options{}); err != nil {
		t.Fatalf("WireMarker: %v", err)
	}

	wired, err := os.ReadFile(path) //nolint:gosec // G304: path is built by the test itself (scratch dir or checked-in fixture)
	if err != nil {
		t.Fatalf("read: %v", err)
	}

	formatted, err := format.Source(wired)
	if err != nil {
		t.Fatalf("wired file does not parse: %v\n%s", err, wired)
	}

	if !bytes.Equal(wired, formatted) {
		t.Errorf("wired file is not gofmt-formatted:\n%s", wired)
	}
}

// TestWireMarker_idempotentAcrossFormatting proves a wired struct field is not
// inserted twice when gofmt has re-aligned the literal's value column between
// runs — the spacing is not a stable identity for the insertion.
func TestWireMarker_idempotentAcrossFormatting(t *testing.T) {
	src := `package provider

func Web() *provider.Provider {
	return &provider.Provider{
		Namespace:  "server",
		AssetsFrom: assetsFromDisk,
		// hex:web-provider
	}
}
`
	dir := t.TempDir()
	path := filepath.Join(dir, "web.go")

	if err := os.WriteFile(path, []byte(src), 0o600); err != nil {
		t.Fatal(err)
	}

	if _, err := newService().WireMarker(path, "// hex:web-provider", "Configure: publicFiles,", "", generator.Options{}); err != nil {
		t.Fatalf("WireMarker: %v", err)
	}

	act, err := newService().WireMarker(path, "// hex:web-provider", "Configure: publicFiles,", "", generator.Options{})
	if err != nil {
		t.Fatalf("second WireMarker: %v", err)
	}

	if act == nil || act.Kind != "skip" {
		t.Errorf("expected a skip on the second run, got %+v", act)
	}

	wired, _ := os.ReadFile(path) //nolint:gosec // G304: path is built by the test itself (scratch dir or checked-in fixture)
	if got := strings.Count(string(wired), "Configure:"); got != 1 {
		t.Errorf("field inserted %d times, want 1:\n%s", got, wired)
	}
}

// -- WireBefore: ordered insertion ---------------------------------------

// TestWireBefore_insertsAboveTheAnchor proves an order-sensitive registration
// lands above a bare code line rather than above the providers marker at the
// end of the list.
func TestWireBefore_insertsAboveTheAnchor(t *testing.T) {
	src := `package app

func Boot() error {
	return kernel.Register(
		provider.Log(),
		provider.Web(),
		// hex:providers
	)
}
`

	dir := t.TempDir()
	path := filepath.Join(dir, "boot.go")

	if err := os.WriteFile(path, []byte(src), 0o600); err != nil {
		t.Fatal(err)
	}

	act, err := newService().WireBefore(path, "provider.Web(),", "provider.Disk(),", "registered the disk", generator.Options{})
	if err != nil {
		t.Fatalf("WireBefore: %v", err)
	}

	if act == nil || act.Kind != "wire" {
		t.Errorf("expected a wire action, got %+v", act)
	}

	wired, err := os.ReadFile(path) //nolint:gosec // G304: path is built by the test itself (scratch dir or checked-in fixture)
	if err != nil {
		t.Fatalf("read: %v", err)
	}

	if diskAt, webAt := strings.Index(string(wired), "provider.Disk(),"), strings.Index(string(wired), "provider.Web(),"); diskAt < 0 || diskAt > webAt {
		t.Errorf("provider.Disk() at %d is not before provider.Web() at %d:\n%s", diskAt, webAt, wired)
	}
}

// TestWireBefore_idempotent proves a second ordered wire records a skip and
// keeps one registration.
func TestWireBefore_idempotent(t *testing.T) {
	src := `package app

func Boot() error {
	return kernel.Register(
		provider.Disk(),
		provider.Web(),
	)
}
`

	dir := t.TempDir()
	path := filepath.Join(dir, "boot.go")

	if err := os.WriteFile(path, []byte(src), 0o600); err != nil {
		t.Fatal(err)
	}

	act, err := newService().WireBefore(path, "provider.Web(),", "provider.Disk(),", "", generator.Options{})
	if err != nil {
		t.Fatalf("WireBefore: %v", err)
	}

	if act == nil || act.Kind != "skip" {
		t.Errorf("expected a skip action, got %+v", act)
	}

	wired, _ := os.ReadFile(path) //nolint:gosec // G304: path is built by the test itself (scratch dir or checked-in fixture)
	if got := strings.Count(string(wired), "provider.Disk(),"); got != 1 {
		t.Errorf("registration duplicated (%d):\n%s", got, wired)
	}
}

// TestWireBefore_missingAnchorErrors proves an ordered wire into a file without
// the anchor fails loudly, naming an anchor rather than a marker.
func TestWireBefore_missingAnchorErrors(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "boot.go")
	_ = os.WriteFile(path, []byte("package app\n"), 0o600)

	_, err := newService().WireBefore(path, "provider.Web(),", "provider.Disk(),", "", generator.Options{})
	if err == nil || !strings.Contains(err.Error(), `anchor "provider.Web()," not found`) {
		t.Errorf("WireBefore error = %v, want a missing-anchor error", err)
	}
}

// TestWireMarkerSource_wiresProjectedContentWithoutWriting proves content
// rendered in memory can be wired under dry-run before its file exists, with
// the same marker validation and go formatting as a disk-backed wire.
func TestWireMarkerSource_wiresProjectedContentWithoutWriting(t *testing.T) {
	svc := generator.NewService(templateRepo{
		"group.go.tmpl": `package user

func Root() {
	commands := []string{
		// hex:commands:user
	}
	_ = commands
}
`,
	})

	dir := t.TempDir()
	path := filepath.Join(dir, "root.go")

	source, err := svc.RenderTemplate(context.Background(), "group.go.tmpl", path, nil)
	if err != nil {
		t.Fatalf("RenderTemplate: %v", err)
	}

	act, err := svc.WireMarkerSource(path, source, "// hex:commands:user", "\t\tCreate(app),", "added Create", generator.Options{DryRun: true})
	if err != nil {
		t.Fatalf("WireMarkerSource: %v", err)
	}

	if act == nil || act.Kind != "wire" || act.Path != path {
		t.Fatalf("action = %+v, want wire for %s", act, path)
	}

	if _, err := os.Stat(path); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("dry-run wrote %s (stat err = %v)", path, err)
	}
}

// TestWireMarkerSource_missingMarkerErrors proves projected wiring keeps the
// same marker validation as WireMarker.
func TestWireMarkerSource_missingMarkerErrors(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "root.go")

	act, err := newService().WireMarkerSource(path, []byte("package user\n"), "// hex:commands:user",
		"Create(app),", "added Create", generator.Options{DryRun: true})
	if err == nil || !strings.Contains(err.Error(), "not found") {
		t.Fatalf("WireMarkerSource = %+v, %v, want a marker-not-found error", act, err)
	}
}

// -- WriteRaw: file writing ----------------------------------------------

func TestWriteRaw_refusesOverwriteWithoutForce(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "existing.txt")
	_ = os.WriteFile(target, []byte("original"), 0o600)

	_, err := newService().WriteRaw(target, []byte("new"), generator.Options{})
	if err == nil {
		t.Errorf("write should refuse to overwrite without Force")
	}

	got, _ := os.ReadFile(target) //nolint:gosec // G304: path is built by the test itself (scratch dir or checked-in fixture)
	if string(got) != "original" {
		t.Errorf("file was overwritten: %q", got)
	}
}

func TestWriteRaw_forceOverwrites(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "existing.txt")
	_ = os.WriteFile(target, []byte("original"), 0o600)

	if _, err := newService().WriteRaw(target, []byte("new"), generator.Options{Force: true}); err != nil {
		t.Fatalf("write: %v", err)
	}

	got, _ := os.ReadFile(target) //nolint:gosec // G304: path is built by the test itself (scratch dir or checked-in fixture)
	if string(got) != "new" {
		t.Errorf("file not overwritten: %q", got)
	}
}

func TestWriteRaw_dryRunRecordsWithoutWriting(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "new.txt")

	act, err := newService().WriteRaw(target, []byte("hi"), generator.Options{DryRun: true})
	if err != nil {
		t.Fatalf("write: %v", err)
	}

	if _, err := os.Stat(target); err == nil {
		t.Errorf("dry-run wrote the file to disk")
	}

	if act.Kind != "create" {
		t.Errorf("expected a create action, got %+v", act)
	}
}

func TestWriteRaw_recordsCreateThenOverwrite(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "f.txt")

	act1, err := newService().WriteRaw(target, []byte("a"), generator.Options{Force: true})
	if err != nil {
		t.Fatalf("first write: %v", err)
	}

	act2, err := newService().WriteRaw(target, []byte("b"), generator.Options{Force: true})
	if err != nil {
		t.Fatalf("second write: %v", err)
	}

	if act1.Kind != "create" || act2.Kind != "overwrite" {
		t.Errorf("want create then overwrite, got %q, %q", act1.Kind, act2.Kind)
	}
}

// -- Service.WireMarker: dry-run + recording ------------------------------

func TestServiceWireMarker_dryRunDoesNotModify(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "boot.go")
	src := "x\n\t// hex:providers\ny\n"

	if err := os.WriteFile(path, []byte(src), 0o600); err != nil {
		t.Fatal(err)
	}

	act, err := newService().WireMarker(path, "// hex:providers", "&Payments{},", "added Payments", generator.Options{DryRun: true})
	if err != nil {
		t.Fatalf("WireMarker: %v", err)
	}

	got, _ := os.ReadFile(path) //nolint:gosec // G304: path is built by the test itself (scratch dir or checked-in fixture)
	if string(got) != src {
		t.Errorf("dry-run modified the file:\n%s", got)
	}

	if act == nil || act.Kind != "wire" {
		t.Errorf("expected a wire action, got %+v", act)
	}
}

func TestServiceWireMarker_recordsSkipWhenAlreadyWired(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "boot.go")
	_ = os.WriteFile(path, []byte("&Payments{},\n// hex:providers\n"), 0o600)

	act, err := newService().WireMarker(path, "// hex:providers", "&Payments{},", "added Payments", generator.Options{})
	if err != nil {
		t.Fatalf("WireMarker: %v", err)
	}

	if act == nil || act.Kind != "skip" {
		t.Errorf("expected a skip action, got %+v", act)
	}
}

// -- Report: json output --------------------------------------------------

func TestReport_json(t *testing.T) {
	out, err := os.CreateTemp(t.TempDir(), "report-*.json")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = out.Close() }()

	actions := []generator.Action{
		{Kind: "create", Path: "a.go"},
		{Kind: "wire", Path: "boot.go", Detail: "added A"},
	}

	if err := generator.Report(out, actions, true, "json"); err != nil {
		t.Fatalf("Report: %v", err)
	}

	data, _ := os.ReadFile(out.Name())

	var got struct {
		DryRun  bool               `json:"dry_run"`
		Actions []generator.Action `json:"actions"`
	}

	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatalf("Report output is not valid JSON: %v\n%s", err, data)
	}

	if !got.DryRun || len(got.Actions) != 2 {
		t.Errorf("unexpected report payload: %+v", got)
	}

	if got.Actions[1].Kind != "wire" || got.Actions[1].Detail != "added A" {
		t.Errorf("wire action not preserved: %+v", got.Actions[1])
	}
}

// -- Report: writer failures ----------------------------------------------

type failingWriter struct{ err error }

func (w failingWriter) Write([]byte) (int, error) { return 0, w.err }

// TestReport_returnsWriterErrors proves the human-readable report path
// surfaces a write failure instead of silently truncating output.
func TestReport_returnsWriterErrors(t *testing.T) {
	want := errors.New("write failed")
	actions := []generator.Action{{Kind: "create", Path: "a.go"}, {Kind: "skip", Path: "b.go", Detail: "already wired"}}

	for _, dryRun := range []bool{false, true} {
		if err := generator.Report(failingWriter{want}, actions, dryRun, "text"); !errors.Is(err, want) {
			t.Errorf("Report(dryRun=%v) error = %v, want %v", dryRun, err, want)
		}
	}
}

// -- WireImportAlias: aliased import insertion -----------------------------

// importFixture is a boot-like file whose import block already holds a
// same-named package, the situation an aliased import exists to resolve.
const importFixture = `package app

import (
	"example.com/demo/app/provider"
)

// Boot registers providers.
func Boot() {}
`

// writeFixture writes src to a fresh temp file and returns its path.
func writeFixture(t *testing.T, src string) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), "boot.go")
	if err := os.WriteFile(path, []byte(src), 0o600); err != nil {
		t.Fatal(err)
	}

	return path
}

// TestWireImportAlias_insertsSortedAliasedImport proves the alias form lands
// in the import block and that the rewritten file is gofmt-clean (the
// insertion is sorted, not appended out of order).
func TestWireImportAlias_insertsSortedAliasedImport(t *testing.T) {
	path := writeFixture(t, importFixture)

	act, err := newService().WireImportAlias(path, "paymentluaprovider",
		"example.com/demo/aaa/lua/provider", generator.Options{})
	if err != nil {
		t.Fatalf("WireImportAlias: %v", err)
	}

	if act == nil || act.Kind != "wire" {
		t.Fatalf("expected a wire action, got %+v", act)
	}

	got, err := os.ReadFile(path) //nolint:gosec // G304: path is built by the test itself
	if err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(string(got), `paymentluaprovider "example.com/demo/aaa/lua/provider"`) {
		t.Errorf("wired file missing the aliased import:\n%s", got)
	}

	formatted, err := format.Source(got)
	if err != nil {
		t.Fatalf("wired file does not parse: %v", err)
	}

	if string(formatted) != string(got) {
		t.Errorf("wired file is not gofmt-clean:\n%s\nwant:\n%s", got, formatted)
	}
}

// TestWireImportAlias_idempotent proves re-running the same wiring is a
// silent no-op rather than a duplicate import.
func TestWireImportAlias_idempotent(t *testing.T) {
	path := writeFixture(t, importFixture)
	svc := newService()

	if _, err := svc.WireImportAlias(path, "payments", "example.com/demo/payments/lua/provider", generator.Options{}); err != nil {
		t.Fatalf("first WireImportAlias: %v", err)
	}

	first, _ := os.ReadFile(path) //nolint:gosec // G304: path is built by the test itself

	act, err := svc.WireImportAlias(path, "payments", "example.com/demo/payments/lua/provider", generator.Options{})
	if err != nil {
		t.Fatalf("second WireImportAlias: %v", err)
	}

	if act != nil {
		t.Errorf("second run action = %+v, want nil", act)
	}

	second, _ := os.ReadFile(path) //nolint:gosec // G304: path is built by the test itself
	if string(first) != string(second) {
		t.Errorf("second run rewrote the file:\n%s\nwant:\n%s", second, first)
	}
}

// TestWireImportAlias_dryRunWritesNothing proves the dry-run path reports the
// projected wiring without touching disk.
func TestWireImportAlias_dryRunWritesNothing(t *testing.T) {
	path := writeFixture(t, importFixture)

	act, err := newService().WireImportAlias(path, "payments",
		"example.com/demo/payments/lua/provider", generator.Options{DryRun: true})
	if err != nil {
		t.Fatalf("WireImportAlias: %v", err)
	}

	if act == nil || act.Kind != "wire" {
		t.Fatalf("expected a wire action, got %+v", act)
	}

	got, _ := os.ReadFile(path) //nolint:gosec // G304: path is built by the test itself
	if string(got) != importFixture {
		t.Errorf("dry run rewrote the file:\n%s", got)
	}
}

// -- WireMarker: bare-line contract ---------------------------------------

// TestWireMarker_ignoresProseMarkerMention proves marker matching is
// whole-line: a doc comment that starts with the marker text is prose, not an
// insertion point, so wiring cannot splice code into a comment.
func TestWireMarker_ignoresProseMarkerMention(t *testing.T) {
	path := writeFixture(t, `package app

// hex:providers live above; nothing to do here.
func Boot() {}
`)

	_, err := newService().WireMarker(path, "// hex:providers", "&Payments{},", "added Payments", generator.Options{})
	if err == nil || !strings.Contains(err.Error(), "not found") {
		t.Fatalf("WireMarker = %v, want a marker-not-found error", err)
	}
}

// TestWireMarker_matchesIndentedBareMarker proves leading indentation does not
// stop a bare marker line from matching, and that the insertion keeps that
// indentation.
func TestWireMarker_matchesIndentedBareMarker(t *testing.T) {
	path := writeFixture(t, `package app

func Boot() error {
	return register(
		// hex:providers
	)
}
`)

	if _, err := newService().WireMarker(path, "// hex:providers", "&Payments{},", "added Payments", generator.Options{}); err != nil {
		t.Fatalf("WireMarker: %v", err)
	}

	got, err := os.ReadFile(path) //nolint:gosec // G304: path is built by the test itself
	if err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(string(got), "\t\t&Payments{},\n\t\t// hex:providers") {
		t.Errorf("insertion did not keep the marker's indentation:\n%s", got)
	}
}

// -- PreflightWire: reject unwireable targets before anything is written ----

// preflightFixture is the multi-line shape `hex init` scaffolds: an import
// block and a marker inside a Register call, which can take both wirings.
const preflightFixture = `package app

import (
	"github.com/jordanbrauer/hex"
)

// Boot registers providers.
func Boot(kernel *hex.App) error {
	return kernel.Register(
		// hex:providers
	)
}
`

// TestPreflightWire_acceptsTheMultiLineMarkerShape proves the shape `hex init`
// scaffolds passes and that the check writes nothing.
func TestPreflightWire_acceptsTheMultiLineMarkerShape(t *testing.T) {
	path := writeFixture(t, preflightFixture)

	err := newService().PreflightWire(path, "// hex:providers", "payments",
		"example.com/demo/payments/lua/provider", "&payments.Provider{},")
	if err != nil {
		t.Fatalf("PreflightWire = %v, want nil", err)
	}

	got, readErr := os.ReadFile(path) //nolint:gosec // G304: path is built by the test itself
	if readErr != nil {
		t.Fatal(readErr)
	}

	if string(got) != preflightFixture {
		t.Errorf("preflight rewrote the file:\n%s", got)
	}
}

// TestPreflightWire_acceptsAnAlreadyWiredFile proves the preflight short-circuits
// a file that already carries the import and registration, so a forced rerun is
// not rejected for a change it would not make.
func TestPreflightWire_acceptsAnAlreadyWiredFile(t *testing.T) {
	path := writeFixture(t, `package app

import (
	payments "example.com/demo/payments/lua/provider"
)

// Boot registers providers.
func Boot() error {
	return register(
		&payments.Provider{},
		// hex:providers
	)
}
`)

	err := newService().PreflightWire(path, "// hex:providers", "payments",
		"example.com/demo/payments/lua/provider", "&payments.Provider{},")
	if err != nil {
		t.Fatalf("PreflightWire = %v, want nil for an already wired file", err)
	}
}

// TestPreflightWire_rejectsSingleLineImport proves a file whose import is the
// one-line form has nowhere to add the provider import, so the preflight fails
// instead of letting a generator write files before discovering it.
func TestPreflightWire_rejectsSingleLineImport(t *testing.T) {
	path := writeFixture(t, `package app

import "github.com/jordanbrauer/hex"

// Boot registers providers.
func Boot(kernel *hex.App) error { return kernel.Register(
	// hex:providers
) }
`)

	err := newService().PreflightWire(path, "// hex:providers", "payments",
		"example.com/demo/payments/lua/provider", "&payments.Provider{},")
	if err == nil || !strings.Contains(err.Error(), "import block not found") {
		t.Fatalf("PreflightWire = %v, want an import-block-not-found error", err)
	}
}

// TestPreflightWire_rejectsFileScopeMarker proves a marker outside any
// declaration is rejected: inserting a registration there would not compile.
func TestPreflightWire_rejectsFileScopeMarker(t *testing.T) {
	path := writeFixture(t, `package app

import (
	"github.com/jordanbrauer/hex"
)

// hex:providers
func Boot(kernel *hex.App) error { return kernel.Register() }
`)

	err := newService().PreflightWire(path, "// hex:providers", "payments",
		"example.com/demo/payments/lua/provider", "&payments.Provider{},")
	if err == nil || !strings.Contains(err.Error(), "would not parse") {
		t.Fatalf("PreflightWire = %v, want a would-not-parse error", err)
	}
}

// TestPreflightWire_rejectsMissingMarker proves the preflight fails like
// WireMarker when the bare marker line is absent, without touching disk.
func TestPreflightWire_rejectsMissingMarker(t *testing.T) {
	path := writeFixture(t, "package app\n\n// Boot does nothing.\nfunc Boot() error { return nil }\n")

	err := newService().PreflightWire(path, "// hex:providers", "payments",
		"example.com/demo/payments/lua/provider", "&payments.Provider{},")
	if err == nil || !strings.Contains(err.Error(), "not found") {
		t.Fatalf("PreflightWire = %v, want a marker-not-found error", err)
	}
}

// -- writeFile: rendered Go is formatted before it lands -----------------

//go:embed testdata/*.go.tmpl
var templateFixtures embed.FS

// templateRepo is a Repository over an in-memory template map, enough to
// exercise RenderFile without the embedded template tree.
type templateRepo map[string]string

// Get reports ErrBlueprintNotFound: these cases render templates directly.
func (r templateRepo) Get(context.Context, string) (*generator.Blueprint, error) {
	return nil, generator.ErrBlueprintNotFound
}

// List returns no blueprints.
func (r templateRepo) List(context.Context) ([]*generator.Blueprint, error) { return nil, nil }

// Store is a no-op; the fake repository is immutable.
func (r templateRepo) Store(context.Context, *generator.Blueprint) error { return nil }

// Delete is a no-op; the fake repository is immutable.
func (r templateRepo) Delete(context.Context, string) error { return nil }

// Read returns the named template body.
func (r templateRepo) Read(_ context.Context, path string) ([]byte, error) {
	body, ok := r[path]
	if !ok {
		return nil, fs.ErrNotExist
	}

	return []byte(body), nil
}

// fixtureRepo returns a Repository serving the named testdata template under
// the same base name.
func fixtureRepo(t *testing.T, name string) generator.Repository {
	t.Helper()

	body, err := fs.ReadFile(templateFixtures, "testdata/"+name)
	if err != nil {
		t.Fatalf("read fixture %s: %v", name, err)
	}

	return templateRepo{name: string(body)}
}

// TestRenderFile_formatsGoTargets proves a rendered .go target lands
// gofmt-formatted, so a template with a stray blank line or an unsorted import
// group cannot leave a scaffold failing its own fmt-check.
func TestRenderFile_formatsGoTargets(t *testing.T) {
	svc := generator.NewService(fixtureRepo(t, "unformatted.go.tmpl"))

	target := filepath.Join(t.TempDir(), "demo.go")

	if _, err := svc.RenderFile(context.Background(), "unformatted.go.tmpl", target, nil, generator.Options{}); err != nil {
		t.Fatalf("RenderFile: %v", err)
	}

	got, err := os.ReadFile(target) //nolint:gosec // G304: path is built by the test itself (scratch dir or checked-in fixture)
	if err != nil {
		t.Fatalf("read target: %v", err)
	}

	formatted, err := format.Source(got)
	if err != nil {
		t.Fatalf("generated Go does not parse: %v\n%s", err, got)
	}

	if string(formatted) != string(got) {
		t.Errorf("generated Go is not gofmt-formatted:\n--- got ---\n%s\n--- want ---\n%s", got, formatted)
	}

	if strings.Contains(string(got), "func Foo( )") {
		t.Errorf("unformatted function signature survived:\n%s", got)
	}
}

// TestRenderFile_rejectsUnparseableGoBeforeWriting proves a template that does
// not render valid Go fails before the target exists, so a broken generator
// cannot leave unparseable code in a project.
func TestRenderFile_rejectsUnparseableGoBeforeWriting(t *testing.T) {
	svc := generator.NewService(fixtureRepo(t, "broken.go.tmpl"))

	target := filepath.Join(t.TempDir(), "broken.go")

	_, err := svc.RenderFile(context.Background(), "broken.go.tmpl", target, nil, generator.Options{})
	if err == nil {
		t.Fatal("RenderFile = nil, want a format error")
	}

	if !strings.Contains(err.Error(), "format") {
		t.Errorf("RenderFile error %q should name the formatting step", err)
	}

	if _, statErr := os.Stat(target); !errors.Is(statErr, fs.ErrNotExist) {
		t.Errorf("target written despite the format error: %v", statErr)
	}
}

// TestCopy_writesTheTemplateVerbatim proves Copy is the scaffold-asset path:
// a file that is itself a template for another engine keeps its actions and is
// never evaluated against the generator's data.
func TestCopy_writesTheTemplateVerbatim(t *testing.T) {
	const body = `{{define "index"}}{{.Site.Title}}{{end}}`

	svc := generator.NewService(templateRepo{"theme/index.html": body})
	target := filepath.Join(t.TempDir(), "index.html")

	act, err := svc.Copy(context.Background(), "theme/index.html", target, generator.Options{})
	if err != nil {
		t.Fatalf("Copy: %v", err)
	}

	if act.Kind != "create" {
		t.Errorf("action = %+v, want create", act)
	}

	got, err := os.ReadFile(target) //nolint:gosec // G304: path is built by the test itself (scratch dir or checked-in fixture)
	if err != nil {
		t.Fatalf("read target: %v", err)
	}

	if string(got) != body {
		t.Errorf("copied body = %q, want %q", got, body)
	}
}

// TestCopy_refusesAnExistingTargetWithoutForce proves the copied asset keeps
// writeFile's refusal semantics.
func TestCopy_refusesAnExistingTargetWithoutForce(t *testing.T) {
	svc := generator.NewService(templateRepo{"theme/index.html": "new"})

	target := filepath.Join(t.TempDir(), "index.html")
	if err := os.WriteFile(target, []byte("old"), 0o600); err != nil {
		t.Fatalf("seed target: %v", err)
	}

	if _, err := svc.Copy(context.Background(), "theme/index.html", target, generator.Options{}); err == nil {
		t.Fatal("Copy = nil, want a refusing-to-overwrite error")
	}
}

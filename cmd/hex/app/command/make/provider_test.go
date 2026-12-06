package make_test

import (
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jordanbrauer/hex/cmd/hex/app/command/make/provider"
	"github.com/jordanbrauer/hex/cmd/hex/domain/generator"
)

// TestMakeProvider_writesProviderAndWiresBoot proves the command renders the
// provider file and registers it above // hex:providers.
func TestMakeProvider_writesProviderAndWiresBoot(t *testing.T) {
	dir := seedProject(t)
	before := tree(t, dir)

	out, err := runCmd(t, provider.New(newApp(t)), "payments")
	if err != nil {
		t.Fatalf("execute: %v", err)
	}

	assertCreated(t, dir, before, "app/provider/payments.go")

	src := mustRead(t, dir, "app/provider/payments.go")
	mustContain(t, "app/provider/payments.go", src,
		"package provider",
		"type Payments struct",
		"provider.Base",
		"func (p *Payments) Register(app provider.Application) error",
		"func (p *Payments) Boot(ctx context.Context, app provider.Application) error",
	)

	mustWireAbove(t, "app/boot.go", mustRead(t, dir, "app/boot.go"), "&provider.Payments{},", "// hex:providers")

	if !strings.Contains(out, "app/provider/payments.go") || !strings.Contains(out, "added Payments") {
		t.Errorf("report missing created/wired actions:\n%s", out)
	}
}

// TestMakeProvider_normalisesTheName proves the command layer's name
// conversion reaches the emitted file, its type, and the wiring.
func TestMakeProvider_normalisesTheName(t *testing.T) {
	dir := seedProject(t)

	if _, err := runCmd(t, provider.New(newApp(t)), "audit-log"); err != nil {
		t.Fatalf("execute: %v", err)
	}

	mustContain(t, "app/provider/audit_log.go", mustRead(t, dir, "app/provider/audit_log.go"),
		"type AuditLog struct",
	)
	mustWireAbove(t, "app/boot.go", mustRead(t, dir, "app/boot.go"), "&provider.AuditLog{},", "// hex:providers")
}

// TestMakeProvider_refusesToOverwriteWithoutForce proves an existing provider
// is left intact (and boot.go untouched) unless --force is passed.
func TestMakeProvider_refusesToOverwriteWithoutForce(t *testing.T) {
	dir := seedProject(t)

	if _, err := runCmd(t, provider.New(newApp(t)), "payments"); err != nil {
		t.Fatalf("first run: %v", err)
	}

	const edit = "// edited by the developer\n"
	appendFile(t, filepath.Join(dir, "app/provider/payments.go"), edit)

	before := tree(t, dir)

	_, err := runCmd(t, provider.New(newApp(t)), "payments")
	if !errors.Is(err, generator.ErrTargetExists) {
		t.Fatalf("unforced rerun = %v, want generator.ErrTargetExists", err)
	}

	assertTreeUnchanged(t, dir, before)
	mustContain(t, "app/provider/payments.go", mustRead(t, dir, "app/provider/payments.go"), edit)

	if _, err := runCmd(t, provider.New(newApp(t)), "payments", "--force"); err != nil {
		t.Fatalf("forced rerun: %v", err)
	}

	mustNotContain(t, "app/provider/payments.go", mustRead(t, dir, "app/provider/payments.go"), edit)
}

// TestMakeProvider_jsonFormatReportsEveryAction proves --format json is
// honoured by the command layer.
func TestMakeProvider_jsonFormatReportsEveryAction(t *testing.T) {
	seedProject(t)

	out, err := runCmd(t, provider.New(newApp(t)), "payments", "--format", "json")
	if err != nil {
		t.Fatalf("execute: %v", err)
	}

	var report struct {
		DryRun  bool               `json:"dry_run"`
		Actions []generator.Action `json:"actions"`
	}

	if err := json.Unmarshal([]byte(out), &report); err != nil {
		t.Fatalf("output is not JSON: %v\n%s", err, out)
	}

	if report.DryRun {
		t.Error("dry_run = true, want false")
	}

	kinds := map[string]bool{}
	for _, a := range report.Actions {
		kinds[a.Kind] = true
	}

	if !kinds["create"] || !kinds["wire"] {
		t.Errorf("actions missing create/wire: %+v", report.Actions)
	}
}

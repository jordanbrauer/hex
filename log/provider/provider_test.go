package provider_test

import (
	"bytes"
	"context"
	"embed"
	"io/fs"
	"regexp"
	"strings"
	"testing"

	"github.com/jordanbrauer/hex"
	configprovider "github.com/jordanbrauer/hex/config/provider"
	hexlog "github.com/jordanbrauer/hex/log"
	logprovider "github.com/jordanbrauer/hex/log/provider"
	"github.com/jordanbrauer/hex/provider"
)

//go:embed testdata
var testdataFS embed.FS

func scenarioFS(t *testing.T, dir string) fs.FS {
	t.Helper()

	sub, err := fs.Sub(testdataFS, "testdata/"+dir)
	if err != nil {
		t.Fatalf("fs.Sub(testdata/%s): %v", dir, err)
	}

	return sub
}

func resetLog(t *testing.T) {
	t.Helper()

	hexlog.Init()
	t.Cleanup(func() { hexlog.Init() })
}

func bootstrap(t *testing.T, p *logprovider.Provider, sources ...fs.FS) *hex.App {
	t.Helper()

	kernel := hex.New()

	if err := kernel.Register(&configprovider.Provider{Sources: sources}, p); err != nil {
		t.Fatalf("Register: %v", err)
	}

	if err := kernel.Bootstrap(context.Background()); err != nil {
		t.Fatalf("Bootstrap: %v", err)
	}

	t.Cleanup(func() { _ = kernel.Shutdown(context.Background()) })

	return kernel
}

type levelSpy struct {
	provider.Base

	registerLevel hexlog.Level
	bootLevel     hexlog.Level
	booted        bool
}

func (s *levelSpy) Register(provider.Application) error {
	s.registerLevel = hexlog.GetLevel()

	return nil
}

func (s *levelSpy) Boot(context.Context, provider.Application) error {
	s.booted = true
	s.bootLevel = hexlog.GetLevel()

	return nil
}

func TestConfigs_exposeEmbeddedLogDefaults(t *testing.T) {
	configs := logprovider.Configs()

	for _, name := range []string{"log.toml", "log.cue"} {
		data, err := fs.ReadFile(configs, name)
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}

		if len(data) == 0 {
			t.Errorf("%s is empty", name)
		}
	}
}

func TestProvider_registerAppliesConfigBeforeBoot(t *testing.T) {
	resetLog(t)

	spy := &levelSpy{}
	kernel := hex.New()

	err := kernel.Register(
		&configprovider.Provider{
			Sources: []fs.FS{logprovider.Configs(), scenarioFS(t, "configured")},
		},
		&logprovider.Provider{},
		spy,
	)
	if err != nil {
		t.Fatalf("Register: %v", err)
	}

	if err := kernel.Bootstrap(context.Background()); err != nil {
		t.Fatalf("Bootstrap: %v", err)
	}

	if !spy.booted {
		t.Fatal("spy Boot did not run")
	}

	if spy.registerLevel != hexlog.DebugLevel {
		t.Errorf("level during later provider's Register = %v, want %v", spy.registerLevel, hexlog.DebugLevel)
	}

	if spy.bootLevel != hexlog.DebugLevel {
		t.Errorf("level during Boot = %v, want %v", spy.bootLevel, hexlog.DebugLevel)
	}

	if got := hexlog.GetLevel(); got != hexlog.DebugLevel {
		t.Errorf("GetLevel() = %v, want %v", got, hexlog.DebugLevel)
	}

	var buf bytes.Buffer
	hexlog.SetOutput(&buf)
	hexlog.Info("probe")

	out := buf.String()
	if !strings.Contains(out, "log/log.go:") {
		t.Errorf("caller=true output = %q, want a caller location", out)
	}

	if regexp.MustCompile(`\d{4}/\d{2}/\d{2}`).MatchString(out) {
		t.Errorf("timestamp=false output = %q, want no timestamp", out)
	}
}

func TestProvider_invalidLevelFallsBackToDefaultLevel(t *testing.T) {
	resetLog(t)

	bootstrap(t, &logprovider.Provider{DefaultLevel: hexlog.WarnLevel}, scenarioFS(t, "invalid"))

	if got := hexlog.GetLevel(); got != hexlog.WarnLevel {
		t.Errorf("GetLevel() = %v, want fallback %v", got, hexlog.WarnLevel)
	}
}

func TestProvider_invalidLevelDefaultsToInfo(t *testing.T) {
	resetLog(t)

	bootstrap(t, &logprovider.Provider{}, scenarioFS(t, "invalid"))

	if got := hexlog.GetLevel(); got != hexlog.InfoLevel {
		t.Errorf("GetLevel() = %v, want %v", got, hexlog.InfoLevel)
	}
}

func TestProvider_readsCustomNamespace(t *testing.T) {
	resetLog(t)

	bootstrap(t, &logprovider.Provider{Namespace: "mylog"}, scenarioFS(t, "custom"))

	if got := hexlog.GetLevel(); got != hexlog.WarnLevel {
		t.Errorf("GetLevel() = %v, want %v", got, hexlog.WarnLevel)
	}
}

func TestProvider_unsetLevelUsesDefaultLevel(t *testing.T) {
	resetLog(t)

	bootstrap(t, &logprovider.Provider{Namespace: "mylog", DefaultLevel: hexlog.ErrorLevel}, scenarioFS(t, "nolevel"))

	if got := hexlog.GetLevel(); got != hexlog.ErrorLevel {
		t.Errorf("GetLevel() = %v, want %v", got, hexlog.ErrorLevel)
	}
}

func TestProvider_registerRequiresConfigBinding(t *testing.T) {
	kernel := hex.New()

	err := (&logprovider.Provider{}).Register(kernel)
	if err == nil || !strings.Contains(err.Error(), "resolve config") {
		t.Fatalf("Register without config = %v, want resolve-config error", err)
	}
}

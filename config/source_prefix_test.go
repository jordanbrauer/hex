package config_test

import (
	"embed"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jordanbrauer/hex/config"
)

//go:embed testdata/sources
var sourcesTree embed.FS

const (
	hexDSN     = "hex://framework:5432/hex"
	appDSN     = "postgres://app@localhost:5432/app"
	overlayDSN = "mysql://overlay:3306/overlay"
)

func sourceFS(t *testing.T, dir string) fs.FS {
	t.Helper()

	sub, err := fs.Sub(sourcesTree, "testdata/sources/"+dir)
	if err != nil {
		t.Fatalf("fs.Sub(%s): %v", dir, err)
	}

	return sub
}

func loadSourceStore(t *testing.T, cfg config.Config) *config.Store {
	t.Helper()

	s, err := config.Load(cfg)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	return s
}

func requireString(t *testing.T, label, got, want string) {
	t.Helper()

	if got != want {
		t.Errorf("%s = %q, want %q", label, got, want)
	}
}

func requireInt(t *testing.T, label string, got, want int) {
	t.Helper()

	if got != want {
		t.Errorf("%s = %d, want %d", label, got, want)
	}
}

func requireBool(t *testing.T, label string, got, want bool) {
	t.Helper()

	if got != want {
		t.Errorf("%s = %v, want %v", label, got, want)
	}
}

func requireNoError(t *testing.T, label string, err error) {
	t.Helper()

	if err != nil {
		t.Fatalf("%s error = %v, want nil", label, err)
	}
}

func requireError(t *testing.T, label string, err error, fragments ...string) {
	t.Helper()

	if err == nil {
		t.Errorf("%s error = nil, want error containing %q", label, fragments)

		return
	}

	for _, fragment := range fragments {
		if !strings.Contains(err.Error(), fragment) {
			t.Errorf("%s error = %v, want it to contain %q", label, err, fragment)
		}
	}
}

func TestSourcePrefix_readsNamedSourceLayers(t *testing.T) {
	s := loadSourceStore(t, config.Config{
		Sources: []fs.FS{
			config.Source{Name: "hex", FS: sourceFS(t, "hex")},
			config.Source{Name: "app", FS: sourceFS(t, "app")},
			config.Source{Name: "stripe", FS: sourceFS(t, "stripe")},
		},
	})

	requireString(t, "merged database.dsn", s.String("database.dsn"), appDSN)
	requireString(t, "hex:database.dsn", s.String("hex:database.dsn"), hexDSN)
	requireString(t, "app:database.dsn", s.String("app:database.dsn"), appDSN)
	requireInt(t, "merged max_open_conns", s.Int("database.pool.max_open_conns"), 25)
	requireInt(t, "hex max_open_conns", s.Int("hex:database.pool.max_open_conns"), 10)
	requireInt(t, "app max_open_conns", s.Int("app:database.pool.max_open_conns"), 25)
	requireString(t, "stripe:payments.key", s.String("stripe:payments.key"), "sk_live:colon:value")
	requireString(t, "stripe webhook endpoint", s.String("stripe:payments.webhook.endpoint"), "https://example.com/hook:8443/cb")
	requireString(t, "merged payments.key", s.String("payments.key"), "sk_live:colon:value")
	requireBool(t, "Has(hex:database.dsn)", s.Has("hex:database.dsn"), true)
	requireBool(t, "Has(hex:database.missing)", s.Has("hex:database.missing"), false)

	value, err := s.Lookup("hex:database.dsn")
	requireNoError(t, "Lookup(hex:database.dsn)", err)
	requireString(t, "Lookup(hex:database.dsn)", value.(string), hexDSN)

	value, err = s.Lookup("hex:database.missing")
	requireNoError(t, "Lookup(hex:database.missing)", err)

	if value != nil {
		t.Errorf("Lookup(hex:database.missing) = %v, want nil", value)
	}

	type databaseCfg struct {
		Driver string `mapstructure:"driver"`
		DSN    string `mapstructure:"dsn"`
	}

	var db databaseCfg
	requireNoError(t, "Unmarshal(hex:database)", s.Unmarshal("hex:database", &db))
	requireString(t, "Unmarshal(hex:database) driver", db.Driver, "sqlite")
	requireString(t, "Unmarshal(hex:database) dsn", db.DSN, hexDSN)

	gotString, err := s.GetString("hex:database.dsn")
	requireNoError(t, "GetString(hex:database.dsn)", err)
	requireString(t, "GetString(hex:database.dsn)", gotString, hexDSN)

	gotInt, err := s.GetInt("hex:database.pool.max_open_conns")
	requireNoError(t, "GetInt(hex max_open_conns)", err)
	requireInt(t, "GetInt(hex max_open_conns)", gotInt, 10)

	gotString, err = s.GetString("hex:database.missing")
	requireNoError(t, "GetString(hex:database.missing)", err)
	requireString(t, "GetString(hex:database.missing)", gotString, "")

	gotInt, err = s.GetInt("hex:database.missing")
	requireNoError(t, "GetInt(hex:database.missing)", err)
	requireInt(t, "GetInt(hex:database.missing)", gotInt, 0)

	gotBool, err := s.GetBool("hex:database.missing")
	requireNoError(t, "GetBool(hex:database.missing)", err)
	requireBool(t, "GetBool(hex:database.missing)", gotBool, false)

	gotFloat, err := s.GetFloat64("hex:database.missing")
	requireNoError(t, "GetFloat64(hex:database.missing)", err)

	if gotFloat != 0 {
		t.Errorf("GetFloat64(hex:database.missing) = %v, want 0", gotFloat)
	}

	gotDuration, err := s.GetDuration("hex:database.missing")
	requireNoError(t, "GetDuration(hex:database.missing)", err)

	if gotDuration != 0 {
		t.Errorf("GetDuration(hex:database.missing) = %v, want 0", gotDuration)
	}

	gotSlice, err := s.GetStringSlice("hex:database.missing")
	requireNoError(t, "GetStringSlice(hex:database.missing)", err)

	if gotSlice != nil {
		t.Errorf("GetStringSlice(hex:database.missing) = %v, want nil", gotSlice)
	}
}

func TestPackageLevel_sourcePrefixReads(t *testing.T) {
	config.SetDefault(nil)

	_, err := config.Lookup("hex:database.dsn")
	requireError(t, "config.Lookup without default", err)

	_, err = config.GetString("hex:database.dsn")
	requireError(t, "config.GetString without default", err)

	s := loadSourceStore(t, config.Config{
		Sources: []fs.FS{
			config.Source{Name: "hex", FS: sourceFS(t, "hex")},
			config.Source{Name: "app", FS: sourceFS(t, "app")},
		},
	})

	config.SetDefault(s)
	t.Cleanup(func() { config.SetDefault(nil) })

	requireString(t, "config.String(hex:database.dsn)", config.String("hex:database.dsn"), hexDSN)

	value, err := config.Lookup("app:database.dsn")
	requireNoError(t, "config.Lookup(app:database.dsn)", err)
	requireString(t, "config.Lookup(app:database.dsn)", value.(string), appDSN)

	configGot, err := config.GetString("hex:database.dsn")
	requireNoError(t, "config.GetString(hex:database.dsn)", err)
	requireString(t, "config.GetString(hex:database.dsn)", configGot, hexDSN)

	_, err = config.GetString("typo:database.dsn")
	requireError(t, "config.GetString(typo:database.dsn)", err, "unknown source prefix")
}

func TestSourcePrefix_unnamedSourcesStayMergedOnly(t *testing.T) {
	s := loadSourceStore(t, config.Config{
		Sources: []fs.FS{
			config.Source{Name: "hex", FS: sourceFS(t, "hex")},
			sourceFS(t, "app"),
		},
	})

	requireString(t, "merged database.dsn", s.String("database.dsn"), appDSN)
	requireString(t, "hex:database.dsn", s.String("hex:database.dsn"), hexDSN)
	requireInt(t, "merged max_open_conns", s.Int("database.pool.max_open_conns"), 25)
	requireString(t, "app:database.dsn", s.String("app:database.dsn"), "")
	requireBool(t, "Has(app:database.dsn)", s.Has("app:database.dsn"), false)

	_, err := s.Lookup("app:database.dsn")
	requireError(t, "Lookup(app:database.dsn)", err, "unknown source prefix")
}

func TestSourcePrefix_sourceReadsBypassEnvUserAndMergedOverrides(t *testing.T) {
	t.Setenv("TEST_DATABASE_DSN", "env://override")

	userDir := t.TempDir()
	if err := os.WriteFile(
		filepath.Join(userDir, "database.toml"),
		[]byte("dsn = \"user://override\"\n"),
		0o600,
	); err != nil {
		t.Fatal(err)
	}

	s := loadSourceStore(t, config.Config{
		Sources: []fs.FS{
			config.Source{Name: "hex", FS: sourceFS(t, "hex")},
			config.Source{Name: "app", FS: sourceFS(t, "app")},
		},
		UserDir:    userDir,
		EnvMap:     testFS,
		EnvMapFile: "testdata/env.yaml",
	})

	requireString(t, "merged database.dsn", s.String("database.dsn"), "env://override")
	requireString(t, "hex:database.dsn", s.String("hex:database.dsn"), hexDSN)
	requireString(t, "app:database.dsn", s.String("app:database.dsn"), appDSN)

	requireNoError(t, "Set(database.dsn)", s.Set("database.dsn", "runtime://override"))
	requireString(t, "merged database.dsn after Set", s.String("database.dsn"), "runtime://override")
	requireString(t, "hex:database.dsn after merged Set", s.String("hex:database.dsn"), hexDSN)

	requireNoError(t, "Set(hex:database.dsn)", s.Set("hex:database.dsn", "hex://runtime"))
	requireString(t, "hex:database.dsn after source Set", s.String("hex:database.dsn"), "hex://runtime")
	requireString(t, "app:database.dsn after hex Set", s.String("app:database.dsn"), appDSN)
}

func assertPrefixValidationError(t *testing.T, s *config.Store, path, want string) {
	t.Helper()

	_, err := s.Lookup(path)
	requireError(t, "Lookup("+path+")", err, "validation", want)
	requireError(t, "Set("+path+")", s.Set(path, "x"), want)

	var target struct{}
	requireError(t, "Unmarshal("+path+")", s.Unmarshal(path, &target), want)

	checks := []struct {
		name string
		err  error
	}{
		{"GetString", func() error { _, err := s.GetString(path); return err }()},
		{"GetInt", func() error { _, err := s.GetInt(path); return err }()},
		{"GetBool", func() error { _, err := s.GetBool(path); return err }()},
		{"GetFloat64", func() error { _, err := s.GetFloat64(path); return err }()},
		{"GetDuration", func() error { _, err := s.GetDuration(path); return err }()},
		{"GetStringSlice", func() error { _, err := s.GetStringSlice(path); return err }()},
	}

	for _, check := range checks {
		requireError(t, check.name+"("+path+")", check.err, "validation", want)
	}

	requireString(t, "String("+path+")", s.String(path), "")
	requireBool(t, "Has("+path+")", s.Has(path), false)
}

func TestSourcePrefix_unknownAndMalformedPrefixErrors(t *testing.T) {
	s := loadSourceStore(t, config.Config{
		Sources: []fs.FS{
			config.Source{Name: "hex", FS: sourceFS(t, "hex")},
			config.Source{Name: "app", FS: sourceFS(t, "app")},
		},
	})

	cases := []struct {
		name string
		path string
		want string
	}{
		{name: "unknown source", path: "typo:database.dsn", want: "unknown source prefix"},
		{name: "empty source", path: ":database.dsn", want: "empty source prefix"},
		{name: "missing path", path: "hex:", want: "missing path after source prefix"},
		{name: "double colon", path: "hex::database.dsn", want: "malformed source prefix"},
		{name: "whitespace in name", path: "bad name:database.dsn", want: "malformed source prefix"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assertPrefixValidationError(t, s, tc.path, tc.want)
		})
	}
}

func TestSourcePrefix_knownSourceMissingNamespaceErrors(t *testing.T) {
	s := loadSourceStore(t, config.Config{
		Sources: []fs.FS{
			config.Source{Name: "stripe", FS: sourceFS(t, "stripe")},
		},
	})

	_, err := s.Lookup("stripe:database.dsn")
	requireError(t, "Lookup(stripe:database.dsn)", err, "unknown namespace")
	requireString(t, "String(stripe:database.dsn)", s.String("stripe:database.dsn"), "")

	_, err = s.GetString("stripe:database.dsn")
	requireError(t, "GetString(stripe:database.dsn)", err, "unknown namespace")
}

func TestSourcePrefix_sourceOrderAndSameNameCollision(t *testing.T) {
	s := loadSourceStore(t, config.Config{
		Sources: []fs.FS{
			config.Source{Name: "hex", FS: sourceFS(t, "hex")},
			config.Source{Name: "app", FS: sourceFS(t, "app")},
			config.Source{Name: "app", FS: sourceFS(t, "overlay")},
		},
	})

	requireString(t, "merged database.dsn", s.String("database.dsn"), overlayDSN)
	requireString(t, "merged database.driver", s.String("database.driver"), "mysql")
	requireString(t, "app:database.dsn", s.String("app:database.dsn"), overlayDSN)
	requireString(t, "app:database.driver", s.String("app:database.driver"), "mysql")
	requireInt(t, "app max_open_conns", s.Int("app:database.pool.max_open_conns"), 25)
	requireString(t, "hex:database.dsn", s.String("hex:database.dsn"), hexDSN)
	requireInt(t, "hex max_open_conns", s.Int("hex:database.pool.max_open_conns"), 10)

	reversed := loadSourceStore(t, config.Config{
		Sources: []fs.FS{
			config.Source{Name: "app", FS: sourceFS(t, "overlay")},
			config.Source{Name: "app", FS: sourceFS(t, "app")},
		},
	})

	requireString(t, "reversed app:database.dsn", reversed.String("app:database.dsn"), appDSN)
	requireString(t, "reversed merged database.dsn", reversed.String("database.dsn"), appDSN)
}

func TestSourceRegistration_validatesNameAndFS(t *testing.T) {
	cases := []struct {
		name string
		src  fs.FS
		want string
	}{
		{name: "colon in name", src: config.Source{Name: "bad:name", FS: sourceFS(t, "hex")}, want: "invalid source name"},
		{name: "whitespace in name", src: config.Source{Name: "bad name", FS: sourceFS(t, "hex")}, want: "invalid source name"},
		{name: "nil FS", src: config.Source{Name: "hex"}, want: "nil FS"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := config.Load(config.Config{Sources: []fs.FS{tc.src}})
			requireError(t, "Load", err, tc.want)
		})
	}

	unnamed := loadSourceStore(t, config.Config{
		Sources: []fs.FS{
			config.Source{FS: sourceFS(t, "hex")},
		},
	})

	requireString(t, "empty-name Source merged database.dsn", unnamed.String("database.dsn"), hexDSN)
}

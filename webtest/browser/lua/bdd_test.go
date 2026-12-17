package lua_test

import (
	"io/fs"
	"os"
	"testing"

	"github.com/jordanbrauer/hex/bdd"
	bddlua "github.com/jordanbrauer/hex/bdd/lua"
	hexlua "github.com/jordanbrauer/hex/lua"
	"github.com/jordanbrauer/hex/webtest"
	browserlua "github.com/jordanbrauer/hex/webtest/browser/lua"
	webtestlua "github.com/jordanbrauer/hex/webtest/lua"
)

func runSharedSuites(t *testing.T, fsys fs.FS, opts ...bddlua.Option) int {
	t.Helper()

	scenarios := 0
	opts = append(opts, bddlua.WithBeforeScenario(func(bdd.Context) { scenarios++ }))

	suites, err := bddlua.LoadFS(t, fsys, opts...)
	if err != nil {
		t.Fatalf("LoadFS: %v", err)
	}

	if len(suites) == 0 {
		t.Fatal("LoadFS returned no suites")
	}

	for _, suite := range suites {
		suite.Run()
	}

	return scenarios
}

func TestBDD_sameFeaturesPagesAndActionsRunOverHTTPAndBrowser(t *testing.T) {
	ts := newTierServer(t)

	sub, err := fs.Sub(acceptanceFS, "testdata/acceptance")
	if err != nil {
		t.Fatal(err)
	}

	t.Run("http", func(t *testing.T) {
		client := webtest.NewURL(t, ts.URL)

		scenarios := runSharedSuites(t, sub,
			bddlua.WithModules(webtestlua.New(webtestlua.Bindings{Driver: client})),
			bddlua.WithIgnoredTags("@browser"),
		)
		if scenarios != 2 {
			t.Errorf("HTTP scenarios run = %d, want 2", scenarios)
		}
	})

	t.Run("browser", func(t *testing.T) {
		driver := newRealBrowser(t, ts.URL)
		adapter := browserlua.NewAdapter(driver)
		t.Cleanup(func() { _ = adapter.Close() })

		scenarios := runSharedSuites(t, sub,
			bddlua.WithModules(adapter.Module()),
		)
		if scenarios != 4 {
			t.Errorf("browser scenarios run = %d, want 4", scenarios)
		}
	})
}

func TestBDD_sharedFixtureLoadsFromOSDirFSWithSetup(t *testing.T) {
	ts := newTierServer(t)
	client := webtest.NewURL(t, ts.URL)

	scenarios := runSharedSuites(t, os.DirFS("testdata/acceptance"),
		bddlua.WithSetup(func(env *hexlua.Environment) error {
			return webtestlua.New(webtestlua.Bindings{Driver: client}).Install(env)
		}),
		bddlua.WithIgnoredTags("@browser"),
	)
	if scenarios != 2 {
		t.Errorf("os.DirFS HTTP scenarios run = %d, want 2", scenarios)
	}
}

func TestBDD_browserFixtureCleanupClosesAdapterAndSuite(t *testing.T) {
	ts := newTierServer(t)
	driver := newRealBrowser(t, ts.URL)
	adapter := browserlua.NewAdapter(driver)

	sub, err := fs.Sub(acceptanceFS, "testdata/acceptance/features")
	if err != nil {
		t.Fatal(err)
	}

	suite, err := bddlua.NewSuiteFS(t, sub,
		bddlua.WithModules(adapter.Module()),
		bddlua.WithIgnoredTags("@browser"),
	)
	if err != nil {
		t.Fatalf("NewSuiteFS: %v", err)
	}

	if err := suite.Close(); err != nil {
		t.Errorf("suite.Close: %v", err)
	}

	if err := suite.Close(); err != nil {
		t.Errorf("second suite.Close: %v", err)
	}

	if err := adapter.Close(); err != nil {
		t.Errorf("adapter.Close: %v", err)
	}

	if err := adapter.Close(); err != nil {
		t.Errorf("second adapter.Close: %v", err)
	}
}

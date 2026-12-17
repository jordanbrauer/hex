package lua_test

import (
	"embed"
	"io/fs"
	"os"
	"testing"

	"github.com/jordanbrauer/hex/bdd"
	bddlua "github.com/jordanbrauer/hex/bdd/lua"
	hexlua "github.com/jordanbrauer/hex/lua"
	"github.com/jordanbrauer/hex/webtest"
	webtestlua "github.com/jordanbrauer/hex/webtest/lua"
)

//go:embed testdata/acceptance
var acceptanceFS embed.FS

func runWebtestSuites(t *testing.T, suites []*bddlua.Suite) {
	t.Helper()

	if len(suites) == 0 {
		t.Fatal("LoadFS returned no suites")
	}

	recorded := 0

	for _, suite := range suites {
		suite.AddStep(`^the Go step records (\d+)$`, func(_ bdd.StepTest, _ bdd.Context, n int) {
			recorded = n
		})
		suite.Run()
	}

	if recorded != 2 {
		t.Errorf("Go step recorded %d, want 2", recorded)
	}
}

func TestBDD_loadsPageAndActionModulesFromTestOwnedEmbeddedFS(t *testing.T) {
	ts := newWidgetsServer(t)
	client := webtest.NewURL(t, ts.URL)

	sub, err := fs.Sub(acceptanceFS, "testdata/acceptance")
	if err != nil {
		t.Fatal(err)
	}

	suites, err := bddlua.LoadFS(t, sub,
		bddlua.WithModules(webtestlua.New(webtestlua.Bindings{Driver: client})),
	)
	if err != nil {
		t.Fatalf("LoadFS: %v", err)
	}

	runWebtestSuites(t, suites)
}

func TestBDD_loadsPageAndActionModulesFromOSDirFSWithSetup(t *testing.T) {
	ts := newWidgetsServer(t)
	client := webtest.NewURL(t, ts.URL)

	suites, err := bddlua.LoadFS(t, os.DirFS("testdata/acceptance"),
		bddlua.WithSetup(func(env *hexlua.Environment) error {
			return webtestlua.New(webtestlua.Bindings{Driver: client}).Install(env)
		}),
	)
	if err != nil {
		t.Fatalf("LoadFS: %v", err)
	}

	runWebtestSuites(t, suites)
}

func TestBDD_suiteCleanupClosesEnvironmentWithWebtestModule(t *testing.T) {
	fake := &captureT{}
	sub, err := fs.Sub(acceptanceFS, "testdata/acceptance/features")
	if err != nil {
		t.Fatal(err)
	}

	suite, err := bddlua.NewSuiteFS(fake, sub,
		bddlua.WithModules(webtestlua.New(webtestlua.Bindings{})),
	)
	if err != nil {
		t.Fatalf("NewSuiteFS: %v", err)
	}

	if len(fake.cleanups) == 0 {
		t.Fatal("NewSuiteFS registered no t.Cleanup")
	}

	fake.cleanup()

	if err := suite.Close(); err != nil {
		t.Errorf("Close after cleanup: %v", err)
	}

	if err := suite.Close(); err != nil {
		t.Errorf("second Close: %v", err)
	}
}

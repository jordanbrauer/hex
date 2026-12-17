package lua_test

import (
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/jordanbrauer/hex/bdd"
	bddlua "github.com/jordanbrauer/hex/bdd/lua"
	"github.com/jordanbrauer/hex/webtest"
	webtestbdd "github.com/jordanbrauer/hex/webtest/bdd"
)

type captureT struct {
	testing.TB

	fatal    bool
	fatalMsg string
	errors   []string
	runCalls int
	cleanups []func()
}

func (c *captureT) Helper() {}

func (c *captureT) Cleanup(fn func()) {
	c.cleanups = append(c.cleanups, fn)
}

func (c *captureT) Fatalf(format string, args ...any) {
	c.fatal = true
	c.fatalMsg = fmt.Sprintf(format, args...)
}

func (c *captureT) Errorf(format string, args ...any) {
	c.errors = append(c.errors, fmt.Sprintf(format, args...))
}

func (c *captureT) Fail()               {}
func (c *captureT) FailNow()            {}
func (c *captureT) Log(...any)          {}
func (c *captureT) Logf(string, ...any) {}
func (c *captureT) Parallel()           {}

func (c *captureT) Run(string, func(*testing.T)) bool {
	c.runCalls++

	return true
}

func (c *captureT) cleanup() {
	for i := len(c.cleanups) - 1; i >= 0; i-- {
		c.cleanups[i]()
	}
}

func loadAcceptance(t *testing.T, fsys fs.FS, opts ...bddlua.Option) ([]*bddlua.Suite, *[]int) {
	t.Helper()

	records := &[]int{}

	suites, err := bddlua.LoadFS(t, fsys, opts...)
	if err != nil {
		t.Fatalf("LoadFS: %v", err)
	}

	for _, suite := range suites {
		suite.AddStep(`^the Go step records (\d+)$`, newGoStepFunc(records))
	}

	return suites, records
}

func TestLoadFS_runsEmbeddedAcceptanceTree(t *testing.T) {
	sub, err := fs.Sub(acceptanceFS, "testdata/acceptance")
	if err != nil {
		t.Fatal(err)
	}

	scenarios := 0

	suites, records := loadAcceptance(t, sub,
		bddlua.WithBeforeScenario(func(bdd.Context) { scenarios++ }),
	)

	names := make([]string, 0, len(suites))
	for _, suite := range suites {
		names = append(names, suite.Name())
	}

	wantNames := []string{"", "alpha", "beta", "nested/gamma"}
	if !slices.Equal(names, wantNames) {
		t.Errorf("suite names = %v, want %v", names, wantNames)
	}

	// Identical "the suite identifies itself" expressions are registered in
	// each nested suite; every suite must run its own definition in its own
	// fresh environment.
	for _, suite := range suites {
		suite.Run()
	}

	if scenarios != 16 {
		t.Errorf("ran %d scenarios, want 16", scenarios)
	}

	if !slices.Equal(*records, []int{7}) {
		t.Errorf("Go step records = %v, want [7]", *records)
	}
}

func TestLoadFS_acceptsOSDirFS(t *testing.T) {
	scenarios := 0

	suites, records := loadAcceptance(t, os.DirFS("testdata/acceptance"),
		bddlua.WithBeforeScenario(func(bdd.Context) { scenarios++ }),
	)

	for _, suite := range suites {
		suite.Run()
	}

	if scenarios != 16 {
		t.Errorf("ran %d scenarios, want 16", scenarios)
	}

	if !slices.Equal(*records, []int{7}) {
		t.Errorf("Go step records = %v, want [7]", *records)
	}
}

func TestNewSuiteFS_runsExplicitRootSuite(t *testing.T) {
	features, err := fs.Sub(acceptanceFS, "testdata/acceptance/features")
	if err != nil {
		t.Fatal(err)
	}

	scenarios := 0
	records := &[]int{}

	suite, err := bddlua.NewSuiteFS(t, features,
		bddlua.WithBeforeScenario(func(bdd.Context) { scenarios++ }),
	)
	if err != nil {
		t.Fatalf("NewSuiteFS: %v", err)
	}

	if suite.Name() != "" {
		t.Errorf("root suite Name() = %q, want empty", suite.Name())
	}

	suite.AddStep(`^the Go step records (\d+)$`, newGoStepFunc(records))
	suite.Run()

	if scenarios != 13 {
		t.Errorf("ran %d scenarios, want 13", scenarios)
	}

	if !slices.Equal(*records, []int{7}) {
		t.Errorf("Go step records = %v, want [7]", *records)
	}
}

func TestNewSuiteFS_selectsNestedSuiteAndOverrides(t *testing.T) {
	features, err := fs.Sub(acceptanceFS, "testdata/acceptance/features")
	if err != nil {
		t.Fatal(err)
	}

	scenarios := 0

	suite, err := bddlua.NewSuiteFS(t, features,
		bddlua.WithSuite("alpha"),
		bddlua.WithFeatures("alpha/suite.feature"),
		bddlua.WithSteps("steps/*.lua", "alpha/steps/*.lua"),
		bddlua.WithBeforeScenario(func(bdd.Context) { scenarios++ }),
	)
	if err != nil {
		t.Fatalf("NewSuiteFS: %v", err)
	}

	if suite.Name() != "alpha" {
		t.Errorf("suite Name() = %q, want alpha", suite.Name())
	}

	suite.Run()

	if scenarios != 1 {
		t.Errorf("ran %d scenarios, want 1", scenarios)
	}
}

func TestNewSuiteFS_usesExplicitRootAndPatterns(t *testing.T) {
	scenarios := 0
	records := &[]int{}

	suite, err := bddlua.NewSuiteFS(t, acceptanceFS,
		bddlua.WithRoot("testdata/acceptance/features"),
		bddlua.WithFeatures("testdata/acceptance/features/core.feature"),
		bddlua.WithSteps("testdata/acceptance/features/steps/*"),
		bddlua.WithBeforeScenario(func(bdd.Context) { scenarios++ }),
	)
	if err != nil {
		t.Fatalf("NewSuiteFS: %v", err)
	}

	suite.AddStep(`^the Go step records (\d+)$`, newGoStepFunc(records))
	suite.Run()

	if scenarios != 13 {
		t.Errorf("ran %d scenarios, want 13", scenarios)
	}

	if !slices.Equal(*records, []int{7}) {
		t.Errorf("Go step records = %v, want [7]", *records)
	}
}

func TestNewSuiteFS_typeErrorInTealStepFailsLoad(t *testing.T) {
	sub, err := fs.Sub(typeErrorFS, "testdata/typeerror")
	if err != nil {
		t.Fatal(err)
	}

	for name, load := range map[string]func() error{
		"NewSuiteFS": func() error {
			_, err := bddlua.NewSuiteFS(t, sub)
			return err
		},
		"LoadFS": func() error {
			_, err := bddlua.LoadFS(t, sub)
			return err
		},
	} {
		t.Run(name, func(t *testing.T) {
			err := load()
			if err == nil {
				t.Fatal("expected a Teal type error, got nil")
			}

			for _, want := range []string{"bad.tl", "type error"} {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("error = %v, want mention of %q", err, want)
				}
			}
		})
	}
}

func TestNewSuiteFS_registersCleanupAndCloseIsIdempotent(t *testing.T) {
	features, err := fs.Sub(acceptanceFS, "testdata/acceptance/features")
	if err != nil {
		t.Fatal(err)
	}

	fake := &captureT{}

	suite, err := bddlua.NewSuiteFS(fake, features)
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

func TestNewSuiteFS_preflightHonorsTagSkipping(t *testing.T) {
	sub, err := fs.Sub(tagsFS, "testdata/tags")
	if err != nil {
		t.Fatal(err)
	}

	for name, opts := range map[string][]bddlua.Option{
		"ignored tag":  {bddlua.WithIgnoredTags("@skip")},
		"included tag": {bddlua.WithTags("@active")},
	} {
		t.Run(name, func(t *testing.T) {
			scenarios := 0
			opts := append(append([]bddlua.Option(nil), opts...),
				bddlua.WithBeforeScenario(func(bdd.Context) { scenarios++ }),
			)

			suite, err := bddlua.NewSuiteFS(t, sub, opts...)
			if err != nil {
				t.Fatalf("NewSuiteFS: %v", err)
			}

			suite.Run()

			if scenarios != 1 {
				t.Errorf("ran %d scenarios, want 1", scenarios)
			}
		})
	}
}

func TestNewSuiteFS_supportsGoRegexAndParameterTypeSteps(t *testing.T) {
	sub, err := fs.Sub(goAPIFS, "testdata/goapi")
	if err != nil {
		t.Fatal(err)
	}

	suite, err := bddlua.NewSuiteFS(t, sub)
	if err != nil {
		t.Fatalf("NewSuiteFS: %v", err)
	}

	var count int

	var color string

	suite.AddRegexStep(regexp.MustCompile(`^I have (\d+) items via regex$`),
		func(_ bdd.StepTest, _ bdd.Context, n int) {
			// StepTest/Context remain the standard Go signature.
			count = n
		})

	suite.AddParameterTypes("{color}", []string{`"(red|blue)"`})
	suite.AddStep(`^a custom color {color} is chosen$`,
		func(_ bdd.StepTest, _ bdd.Context, got string) {
			color = got
		})

	suite.Run()

	if count != 3 {
		t.Errorf("regex step count = %d, want 3", count)
	}

	if color != "blue" {
		t.Errorf("parameter-type color = %q, want blue", color)
	}
}

func TestNewSuiteFS_webtestBDDStepsParticipateInPreflight(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = io.WriteString(w, `<h1>hello from web helper</h1>`)
	}))
	t.Cleanup(ts.Close)

	sub, err := fs.Sub(webBDDFS, "testdata/webtest")
	if err != nil {
		t.Fatal(err)
	}

	suite, err := bddlua.NewSuiteFS(t, sub)
	if err != nil {
		t.Fatalf("NewSuiteFS: %v", err)
	}

	client := webtest.NewURL(t, ts.URL)
	webtestbdd.Register(suite, func() *webtest.Client { return client })

	suite.Run()
}

func TestSuite_rejectsNilAndBadConfiguration(t *testing.T) {
	if _, err := bddlua.NewSuiteFS(t, nil); err == nil {
		t.Error("NewSuiteFS accepted a nil filesystem")
	}

	if _, err := bddlua.LoadFS(t, nil); err == nil {
		t.Error("LoadFS accepted a nil filesystem")
	}

	sub, err := fs.Sub(acceptanceFS, "testdata/acceptance")
	if err != nil {
		t.Fatal(err)
	}

	if _, err := bddlua.LoadFS(t, sub, bddlua.WithSuite("alpha")); err == nil {
		t.Error("LoadFS accepted WithSuite; it only discovers the tree")
	}

	if _, err := bddlua.NewSuiteFS(t, sub, bddlua.WithRoot("../escape")); err == nil {
		t.Error("NewSuiteFS accepted a root escaping the filesystem")
	}

	if _, err := bddlua.NewSuiteFS(t, sub, bddlua.WithSuite("missing")); err == nil {
		t.Error("NewSuiteFS accepted a missing suite directory")
	}

	if _, err := bddlua.NewSuiteFS(t, sub, bddlua.WithFeatures()); err == nil {
		t.Error("NewSuiteFS accepted an empty WithFeatures pattern list")
	}

	if _, err := bddlua.NewSuiteFS(t, sub, bddlua.WithRunInParallel()); err == nil {
		t.Error("NewSuiteFS accepted WithRunInParallel for Lua steps")
	}
}

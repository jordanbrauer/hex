package bdd_test

import (
	"embed"
	"fmt"
	"io/fs"
	"strings"
	"testing"

	"github.com/jordanbrauer/hex/bdd"
)

//go:embed testdata/features/*.feature testdata/features/nested/*/*.feature
var featuresFS embed.FS

// -- shared step definitions ---------------------------------------------

const counterKey = "counter"

func startCounter(t bdd.StepTest, ctx bdd.Context, initial int) {
	ctx.Set(counterKey, initial)
}

func addToCounter(t bdd.StepTest, ctx bdd.Context, delta int) {
	current, err := ctx.GetInt(counterKey)
	if err != nil {
		t.Fatalf("counter: %v", err)
	}

	ctx.Set(counterKey, current+delta)
}

func subtractFromCounter(t bdd.StepTest, ctx bdd.Context, delta int) {
	current, err := ctx.GetInt(counterKey)
	if err != nil {
		t.Fatalf("counter: %v", err)
	}

	ctx.Set(counterKey, current-delta)
}

func assertCounter(t bdd.StepTest, ctx bdd.Context, expected int) {
	got, err := ctx.GetInt(counterKey)
	if err != nil {
		t.Fatalf("counter: %v", err)
	}

	if got != expected {
		t.Fatalf("counter = %d, want %d", got, expected)
	}
}

func registerCounterSteps(suite *bdd.Suite) {
	suite.AddStep(`a counter starting at (\d+)`, startCounter)
	suite.AddStep(`I add (\d+)`, addToCounter)
	suite.AddStep(`I subtract (\d+)`, subtractFromCounter)
	suite.AddStep(`the counter is (\d+)`, assertCounter)
}

// -- tests ----------------------------------------------------------------

func TestNewSuiteFS_runsScenariosFromEmbed(t *testing.T) {
	scenarios := 0

	suite := bdd.NewSuiteFS(t, featuresFS, "testdata/features/*.feature",
		bdd.WithBeforeScenario(func(bdd.Context) { scenarios++ }))

	registerCounterSteps(suite)

	suite.Run()

	if scenarios != 3 {
		t.Errorf("ran %d scenarios, want 3", scenarios)
	}
}

func TestNewSuiteFS_defaultGlob(t *testing.T) {
	// The default glob is "features/*.feature". fs.Sub rebases the
	// embedded FS so that glob hits our fixture directory.
	sub, err := fs.Sub(featuresFS, "testdata")
	if err != nil {
		t.Fatal(err)
	}

	scenarios := 0
	suite := bdd.NewSuiteFS(t, sub, "",
		bdd.WithBeforeScenario(func(bdd.Context) { scenarios++ }))
	registerCounterSteps(suite)

	suite.Run()

	if scenarios != 3 {
		t.Errorf("ran %d scenarios, want 3", scenarios)
	}
}

func TestNewSuiteFS_nestedGlobRunsCollidingLeafNames(t *testing.T) {
	// Both fixtures are named counter.feature in different directories.
	// Reading directly from the fs.FS preserves their paths, so neither
	// overwrites the other.
	ran := map[string]int{}

	suite := bdd.NewSuiteFS(t, featuresFS, "testdata/features/nested/*/counter.feature")
	suite.AddStep(`a counter starting at (\d+)`, startCounter)
	suite.AddStep(`I mark "([^"]+)" as run`, func(t bdd.StepTest, ctx bdd.Context, name string) {
		ran[name]++
	})
	suite.AddStep(`the counter is (\d+)`, assertCounter)

	suite.Run()

	for _, name := range []string{"alpha", "beta"} {
		if ran[name] != 1 {
			t.Errorf("scenario %q ran %d times, want 1", name, ran[name])
		}
	}
}

func TestWithFeaturesFS_standardConstructorReadsFromFS(t *testing.T) {
	scenarios := 0

	suite := bdd.NewSuite(t,
		bdd.WithFeaturesFS(featuresFS, "testdata/features/*.feature"),
		bdd.WithBeforeScenario(func(bdd.Context) { scenarios++ }),
	)

	registerCounterSteps(suite)

	suite.Run()

	if scenarios != 3 {
		t.Errorf("ran %d scenarios, want 3", scenarios)
	}
}

func TestNewSuiteFS_noMatchesFails(t *testing.T) {
	fake := &captureT{TB: t}

	_ = bdd.NewSuiteFS(fake, featuresFS, "testdata/features/*.nomatch")

	if !fake.fatal {
		t.Errorf("expected Fatalf when no features matched")
	}

	if !strings.Contains(fake.fatalMsg, "no feature files matched glob") {
		t.Errorf("Fatalf message = %q, want mention of unmatched glob", fake.fatalMsg)
	}
}

func TestWithTags_filtersScenarios(t *testing.T) {
	// The counter feature has no tags, so a tag filter should include
	// nothing and the suite should still run cleanly (0 scenarios).
	suite := bdd.NewSuiteFS(t, featuresFS, "testdata/features/*.feature",
		bdd.WithTags("nonexistent-tag"))

	registerCounterSteps(suite)

	suite.Run()
}

// -- helpers --------------------------------------------------------------

// captureT is a minimal *testing.T stand-in that records Fatalf calls
// without terminating the outer test. Used to assert error paths.
type captureT struct {
	testing.TB

	fatal    bool
	fatalMsg string
}

func (c *captureT) Helper() {}

func (c *captureT) Fatalf(format string, args ...any) {
	c.fatal = true
	c.fatalMsg = fmt.Sprintf(format, args...)
}

func (c *captureT) Errorf(format string, args ...any)          {}
func (c *captureT) Fail()                                      {}
func (c *captureT) FailNow()                                   {}
func (c *captureT) Log(args ...any)                            {}
func (c *captureT) Logf(format string, args ...any)            {}
func (c *captureT) Parallel()                                  {}
func (c *captureT) Run(name string, f func(t *testing.T)) bool { return true }

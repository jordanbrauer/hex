// Package bdd wraps github.com/go-bdd/gobdd so hex applications can write
// behavior-driven tests with standard Gherkin `.feature` files.
//
// The wrapper adds:
//
//   - Type aliases so consumers get the full gobdd API through hex.
//   - Option re-exports for common configuration, including WithFeaturesFS
//     for reading features from an fs.FS through the standard constructor.
//   - NewSuite for the typical on-disk feature-file setup.
//   - NewSuiteFS which reads feature files directly from an fs.FS such as
//     an `//go:embed` filesystem.
//
// See ADR-0015.
//
// Example (embed.FS):
//
//	//go:embed features/*.feature
//	var featuresFS embed.FS
//
//	func TestFeatures(t *testing.T) {
//	    suite := bdd.NewSuiteFS(t, featuresFS, "features/*.feature")
//	    suite.AddStep(`I have (\d+) items`, hasItems)
//	    suite.AddStep(`I remove (\d+) items`, removeItems)
//	    suite.Run()
//	}
package bdd

import (
	"io/fs"

	"github.com/go-bdd/gobdd"
)

// Suite is the type alias for gobdd's test suite.
type Suite = gobdd.Suite

// SuiteOptions is the type alias for gobdd's option bag.
type SuiteOptions = gobdd.SuiteOptions

// Context is the type alias for the per-scenario Context passed to step
// functions and lifecycle hooks.
type Context = gobdd.Context

// TestingT is the *testing.T subset gobdd requires. hex re-exports it so
// consumers can accept it in their own helpers without importing gobdd.
type TestingT = gobdd.TestingT

// StepTest is the interface for gobdd's step-level assertions.
type StepTest = gobdd.StepTest

// StepRegistrar is the AddStep surface shared by bdd.Suite and higher-level
// suites such as hex/bdd/lua.Suite. Step-registering helpers accept it so they
// can install Go steps on either suite while keeping Lua-suite pre-flight
// validation aware of every expression.
type StepRegistrar interface {
	AddStep(expr string, step any)
}

// Option is a functional option for the suite.
type Option = func(*gobdd.SuiteOptions)

// -- Re-exported options --------------------------------------------------

// RunInParallel enables parallel scenario execution.
func RunInParallel() Option { return gobdd.RunInParallel() }

// WithFeaturesPath overrides the default `features/*.feature` glob with
// path. Useful when features live outside the conventional directory.
func WithFeaturesPath(path string) Option { return gobdd.WithFeaturesPath(path) }

// WithFeaturesFS makes the suite read features from f using the given
// fs.Glob patterns relative to f's root. Use it with NewSuite when features
// live in an fs.FS such as an `//go:embed` filesystem; NewSuiteFS is the
// shorthand for that case.
//
// gobdd's fs source yields zero features when no pattern matches, so callers
// that need an unmatched glob to fail the test must check fs.Glob themselves
// (NewSuiteFS does).
func WithFeaturesFS(f fs.FS, patterns ...string) Option {
	return gobdd.WithFeaturesFS(f, patterns...)
}

// WithTags restricts execution to scenarios carrying any of the given tags.
func WithTags(tags ...string) Option { return gobdd.WithTags(tags...) }

// WithIgnoredTags skips scenarios carrying any of the given tags.
func WithIgnoredTags(tags ...string) Option { return gobdd.WithIgnoredTags(tags...) }

// WithBeforeScenario registers a hook run before each scenario.
func WithBeforeScenario(fn func(Context)) Option { return gobdd.WithBeforeScenario(fn) }

// WithAfterScenario registers a hook run after each scenario.
func WithAfterScenario(fn func(Context)) Option { return gobdd.WithAfterScenario(fn) }

// WithBeforeStep registers a hook run before each step.
func WithBeforeStep(fn func(Context)) Option { return gobdd.WithBeforeStep(fn) }

// WithAfterStep registers a hook run after each step.
func WithAfterStep(fn func(Context)) Option { return gobdd.WithAfterStep(fn) }

// -- Constructors ---------------------------------------------------------

// NewSuite is a passthrough constructor for the on-disk case. Equivalent
// to gobdd.NewSuite but returns the hex-aliased type.
func NewSuite(t TestingT, opts ...Option) *Suite {
	return gobdd.NewSuite(t, opts...)
}

// NewSuiteFS returns a Suite that reads feature files matching glob directly
// from f. No files are copied or written to disk.
//
// Use this when feature files are embedded via //go:embed so the tests can
// run against a fully compiled binary without carrying the feature files on
// disk at runtime.
//
// glob is an fs.Glob pattern relative to f's root. Passing "" defaults to
// "features/*.feature". NewSuiteFS fails the test when glob is invalid or
// matches nothing, because gobdd's fs source silently yields zero features in
// those cases.
func NewSuiteFS(t TestingT, f fs.FS, glob string, opts ...Option) *Suite {
	t.Helper()

	if glob == "" {
		glob = "features/*.feature"
	}

	matches, err := fs.Glob(f, glob)
	if err != nil {
		t.Fatalf("bdd: invalid feature glob %q: %v", glob, err)
	}

	if len(matches) == 0 {
		t.Fatalf("bdd: no feature files matched glob %q", glob)
	}

	opts = append([]Option{WithFeaturesFS(f, glob)}, opts...)

	return gobdd.NewSuite(t, opts...)
}

// TestingTB is an alias for gobdd.TestingT, kept for callers that refer to
// the name. NewSuiteFS no longer needs TempDir now that features are read
// directly from an fs.FS.
type TestingTB = gobdd.TestingT

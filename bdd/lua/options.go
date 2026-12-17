package lua

import (
	"github.com/jordanbrauer/hex/bdd"
	"github.com/jordanbrauer/hex/log"
	hexlua "github.com/jordanbrauer/hex/lua"
)

// Option configures a Lua BDD suite or suite-tree load.
type Option func(*config)

// config is the resolved option bag shared by NewSuiteFS and LoadFS.
type config struct {
	root          string
	suite         string
	features      []string
	featuresSet   bool
	steps         []string
	stepsSet      bool
	tags          []string
	ignoredTags   []string
	runInParallel bool

	envOptions []hexlua.Option
	modules    []*hexlua.Module
	setup      []func(*hexlua.Environment) error
	bddOptions []bdd.Option
	reporter   log.ErrorReporter
}

// WithRoot sets the features tree root inside the caller-provided fs.FS.
// When omitted, a top-level "features" directory is used if present and the
// filesystem root is treated as the features tree otherwise. This makes both
// `//go:embed features` (FS root contains features/) and os.DirFS("features")
// (FS root is the tree) work without an option.
func WithRoot(root string) Option {
	return func(c *config) { c.root = root }
}

// WithSuite selects one nested suite directory, relative to the features
// root, for NewSuiteFS. An empty name (the default) selects the root suite.
// LoadFS discovers every suite in the tree and ignores this option.
func WithSuite(name string) Option {
	return func(c *config) { c.suite = name }
}

// WithFeatures overrides the feature glob patterns for NewSuiteFS. Patterns
// are relative to the caller-provided fs.FS root, matching bdd.NewSuiteFS.
func WithFeatures(patterns ...string) Option {
	return func(c *config) {
		c.features = append([]string(nil), patterns...)
		c.featuresSet = true
	}
}

// WithSteps overrides the automatically discovered Lua/Teal/Fennel step file
// glob patterns for NewSuiteFS. Patterns are relative to the fs.FS root.
func WithSteps(patterns ...string) Option {
	return func(c *config) {
		c.steps = append([]string(nil), patterns...)
		c.stepsSet = true
	}
}

// WithEnvOptions passes hex/lua environment options to every suite's fresh
// Environment.
func WithEnvOptions(opts ...hexlua.Option) Option {
	return func(c *config) { c.envOptions = append(c.envOptions, opts...) }
}

// WithModules installs descriptor-backed Lua modules into every suite's fresh
// Environment before step files load, after the bdd and log modules. It is the
// shorthand for WithSetup when no other setup is needed.
func WithModules(modules ...*hexlua.Module) Option {
	return func(c *config) { c.modules = append(c.modules, modules...) }
}

// WithSetup runs fn on each suite's fresh Environment before step files load.
// Use it to install application modules (such as webtest/lua), expose globals,
// or seed fixtures. A returned error fails suite creation.
func WithSetup(fn func(*hexlua.Environment) error) Option {
	return func(c *config) {
		if fn != nil {
			c.setup = append(c.setup, fn)
		}
	}
}

// WithBeforeScenario registers a Go before-scenario hook in addition to the
// suite's own Lua state reset, which always runs first.
func WithBeforeScenario(fn func(bdd.Context)) Option {
	return func(c *config) { c.bddOptions = append(c.bddOptions, bdd.WithBeforeScenario(fn)) }
}

// WithAfterScenario registers a Go after-scenario hook.
func WithAfterScenario(fn func(bdd.Context)) Option {
	return func(c *config) { c.bddOptions = append(c.bddOptions, bdd.WithAfterScenario(fn)) }
}

// WithBeforeStep registers a Go before-step hook.
func WithBeforeStep(fn func(bdd.Context)) Option {
	return func(c *config) { c.bddOptions = append(c.bddOptions, bdd.WithBeforeStep(fn)) }
}

// WithAfterStep registers a Go after-step hook.
func WithAfterStep(fn func(bdd.Context)) Option {
	return func(c *config) { c.bddOptions = append(c.bddOptions, bdd.WithAfterStep(fn)) }
}

// WithTags restricts execution to scenarios carrying any of the given tags.
func WithTags(tags ...string) Option {
	return func(c *config) {
		c.tags = append(c.tags, tags...)
		c.bddOptions = append(c.bddOptions, bdd.WithTags(tags...))
	}
}

// WithIgnoredTags skips scenarios carrying any of the given tags.
func WithIgnoredTags(tags ...string) Option {
	return func(c *config) {
		c.ignoredTags = append(c.ignoredTags, tags...)
		c.bddOptions = append(c.bddOptions, bdd.WithIgnoredTags(tags...))
	}
}

// WithRunInParallel mirrors bdd.RunInParallel but is rejected by NewSuiteFS
// and LoadFS: a Lua suite's steps share one gopher-lua state and its print/log
// capture uses per-step output redirection, so scenarios cannot run in
// parallel safely.
func WithRunInParallel() Option {
	return func(c *config) {
		c.runInParallel = true
		c.bddOptions = append(c.bddOptions, bdd.RunInParallel())
	}
}

// WithBDDOptions forwards raw bdd options. The suite's Lua state reset hook is
// always registered before these options. Prefer WithTags/WithIgnoredTags so
// pre-flight validation can honour the same skip rules; parallel execution is
// unsupported for Lua suites.
func WithBDDOptions(opts ...bdd.Option) Option {
	return func(c *config) { c.bddOptions = append(c.bddOptions, opts...) }
}

// WithErrorReporter replaces the reporter called once for every failed Lua
// step or suite validation. Nil keeps the default hex/log + hex/telemetry
// reporter (log.ReportError); a custom reporter replaces the default so each
// failure is reported exactly once.
func WithErrorReporter(reporter log.ErrorReporter) Option {
	return func(c *config) { c.reporter = reporter }
}

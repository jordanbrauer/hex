package lua

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"reflect"
	"regexp"
	"sort"
	"strings"
	"testing"

	glua "github.com/yuin/gopher-lua"

	"github.com/jordanbrauer/hex/bdd"
	errorslua "github.com/jordanbrauer/hex/errors/lua"
	"github.com/jordanbrauer/hex/log"
	loglua "github.com/jordanbrauer/hex/log/lua"
	hexlua "github.com/jordanbrauer/hex/lua"
	"github.com/jordanbrauer/hex/lua/fennel"
	"github.com/jordanbrauer/hex/lua/teal"
)

// Suite is one Lua-backed Gherkin suite over a caller-provided fs.FS.
//
// It embeds *bdd.Suite so Go steps (AddStep, AddRegexStep,
// AddParameterTypes) and every hex/bdd method remain usable unchanged,
// alongside Lua/Teal/Fennel steps loaded from the features tree. Run
// validates every feature step against the registered expressions before
// delegating to gobdd.
type Suite struct {
	*bdd.Suite

	t      bdd.TestingT
	name   string
	fsys   fs.FS
	closed bool

	env       *hexlua.Environment
	tealDir   string
	tealReady bool

	featurePatterns []string
	featureFiles    []string
	stepFiles       []string

	modules     map[string]fsModule
	moduleStubs map[string]fsModuleStub

	paramTypes  map[string][]string
	patterns    []stepPattern
	tags        []string
	ignoredTags []string
	reporter    log.ErrorReporter
}

// namedTestingT prefixes gobdd's feature-level subtests with the suite's
// slash-separated path inside the features tree, so nested suites with
// colliding feature names still report distinct subtest paths.
type namedTestingT struct {
	bdd.TestingT
	prefix string
}

func (n namedTestingT) Run(name string, f func(*testing.T)) bool {
	return n.TestingT.Run(n.prefix+"/"+name, f)
}

// NewSuiteFS builds one explicit Lua-backed suite from fsys.
//
// fsys is the caller's filesystem — never a framework-owned embed. With no
// options, a top-level features directory is used if present (so
// `//go:embed features` works directly), otherwise fsys is treated as the
// features tree (so os.DirFS("features") works). The root suite runs
// <root>/*.feature against shared <root>/steps scripts; WithSuite selects a
// nested suite directory, and WithFeatures/WithSteps override the automatic
// patterns.
//
// Each suite gets a fresh hex/lua Environment closed via t.Cleanup. The
// returned error reports configuration, Teal typecheck, load, or bytecode
// errors; validation of feature steps happens in Run, or explicitly via
// Validate.
func NewSuiteFS(t bdd.TestingT, fsys fs.FS, opts ...Option) (*Suite, error) {
	if t == nil {
		return nil, errors.New("bdd/lua: nil testing target")
	}

	cfg := config{}

	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}

	root, err := resolveRoot(fsys, cfg.root)
	if err != nil {
		return nil, err
	}

	cfg.root = root

	spec, err := buildExplicitSpec(fsys, root, cfg)
	if err != nil {
		return nil, err
	}

	return newSuite(t, fsys, cfg, spec)
}

// buildExplicitSpec resolves the suite directory, feature patterns, step
// files, and require modules for NewSuiteFS.
func buildExplicitSpec(fsys fs.FS, root string, cfg config) (suiteSpec, error) {
	suiteDir, name, err := resolveExplicitSuiteDir(fsys, root, cfg.suite)
	if err != nil {
		return suiteSpec{}, err
	}

	featurePatterns, featureFiles, err := resolveExplicitFeatures(fsys, suiteDir, cfg)
	if err != nil {
		return suiteSpec{}, err
	}

	stepFiles, err := resolveExplicitSteps(fsys, root, suiteDir, cfg)
	if err != nil {
		return suiteSpec{}, err
	}

	modules, stubs, err := discoverModules(fsys, root, suiteDir)
	if err != nil {
		return suiteSpec{}, err
	}

	return suiteSpec{
		name:            name,
		featurePatterns: featurePatterns,
		featureFiles:    featureFiles,
		stepFiles:       stepFiles,
		modules:         modules,
		moduleStubs:     stubs,
	}, nil
}

// resolveExplicitSuiteDir selects the root suite or one nested suite
// directory under root.
func resolveExplicitSuiteDir(fsys fs.FS, root, requested string) (string, string, error) {
	if requested == "" {
		return root, "", nil
	}

	clean := path.Clean(strings.TrimSpace(requested))
	if clean == ".." || strings.HasPrefix(clean, "../") || path.IsAbs(clean) {
		return "", "", fmt.Errorf("bdd/lua: suite %q must be relative to the features root", requested)
	}

	suiteDir := root
	if clean != "." {
		suiteDir = joinRoot(root, clean)
	}

	info, err := fs.Stat(fsys, suiteDir)
	if err != nil {
		return "", "", fmt.Errorf("bdd/lua: suite %q: %w", requested, err)
	}

	if !info.IsDir() {
		return "", "", fmt.Errorf("bdd/lua: suite %q is not a directory", requested)
	}

	return suiteDir, relFromRoot(root, suiteDir), nil
}

// resolveExplicitFeatures resolves explicit WithFeatures patterns or the
// default <suiteDir>/*.feature set.
func resolveExplicitFeatures(fsys fs.FS, suiteDir string, cfg config) ([]string, []string, error) {
	if !cfg.featuresSet {
		files, err := listFeatureFiles(fsys, suiteDir)
		if err != nil {
			return nil, nil, err
		}

		if len(files) == 0 {
			return nil, nil, fmt.Errorf("bdd/lua: no .feature files in %q", suiteDir)
		}

		return []string{path.Join(suiteDir, "*.feature")}, files, nil
	}

	if len(cfg.features) == 0 {
		return nil, nil, errors.New("bdd/lua: WithFeatures needs at least one pattern")
	}

	files, err := globFiles(fsys, cfg.features, isFeatureFile)
	if err != nil {
		return nil, nil, err
	}

	if len(files) == 0 {
		return nil, nil, fmt.Errorf("bdd/lua: no feature files matched patterns %v", cfg.features)
	}

	return append([]string(nil), cfg.features...), files, nil
}

// resolveExplicitSteps resolves explicit WithSteps patterns or the automatic
// shared plus ancestor/suite steps discovery.
func resolveExplicitSteps(fsys fs.FS, root, suiteDir string, cfg config) ([]string, error) {
	if !cfg.stepsSet {
		return discoverStepFiles(fsys, root, suiteDir)
	}

	if len(cfg.steps) == 0 {
		return nil, errors.New("bdd/lua: WithSteps needs at least one pattern")
	}

	return globFiles(fsys, cfg.steps, isScriptFile)
}

// LoadFS discovers and builds every suite in the caller-provided fs.FS.
//
// A directory that directly contains .feature files is one suite; suites are
// returned in lexical path order, with nested suite paths preserved in Suite.
// Name and in gobdd's subtest names. Shared <root>/steps scripts load into every
// suite; each suite also loads its own and its ancestors' steps/ scripts.
// Modules under pages/ and actions/ resolve through require("pages.<name>")
// and require("actions.<name>") (with suite-local aliases shadowing root
// ones). Identical expressions in different suites never collide because each
// suite has its own gobdd suite and fresh Lua Environment.
func LoadFS(t bdd.TestingT, fsys fs.FS, opts ...Option) ([]*Suite, error) {
	if t == nil {
		return nil, errors.New("bdd/lua: nil testing target")
	}

	cfg := config{}

	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}

	if cfg.suite != "" || cfg.featuresSet || cfg.stepsSet {
		return nil, errors.New("bdd/lua: LoadFS discovers the suite tree; WithSuite, WithFeatures, and WithSteps apply to NewSuiteFS")
	}

	root, err := resolveRoot(fsys, cfg.root)
	if err != nil {
		return nil, err
	}

	cfg.root = root

	specs, err := discoverSuites(fsys, root)
	if err != nil {
		return nil, err
	}

	suites := make([]*Suite, 0, len(specs))

	for _, spec := range specs {
		suite, err := newSuite(t, fsys, cfg, spec)
		if err != nil {
			for _, created := range suites {
				_ = created.Close()
			}

			return nil, err
		}

		suites = append(suites, suite)
	}

	return suites, nil
}

// newSuite wires one suite's fresh Environment, modules, gobdd suite, and
// step files.
func newSuite(t bdd.TestingT, fsys fs.FS, cfg config, spec suiteSpec) (*Suite, error) {
	if cfg.runInParallel {
		return nil, errors.New("bdd/lua: WithRunInParallel is not supported: Lua steps share one environment and log capture state")
	}

	reporter := cfg.reporter
	if reporter == nil {
		reporter = log.ReportError
	}

	s := &Suite{
		t:               t,
		name:            spec.name,
		fsys:            fsys,
		featurePatterns: append([]string(nil), spec.featurePatterns...),
		featureFiles:    append([]string(nil), spec.featureFiles...),
		stepFiles:       append([]string(nil), spec.stepFiles...),
		modules:         spec.modules,
		moduleStubs:     spec.moduleStubs,
		paramTypes:      defaultParamTypes(),
		tags:            append([]string(nil), cfg.tags...),
		ignoredTags:     append([]string(nil), cfg.ignoredTags...),
		reporter:        reporter,
	}

	s.env = hexlua.New(cfg.envOptions...)
	s.env.L.Options.IncludeGoStackTrace = true
	t.Cleanup(func() { _ = s.Close() })

	bindings := Bindings{suite: s}

	if err := New(bindings).Install(s.env); err != nil {
		_ = s.Close()

		return nil, fmt.Errorf("bdd/lua: install bdd module: %w", err)
	}

	if err := bindings.InstallGlobals(s.env); err != nil {
		_ = s.Close()

		return nil, fmt.Errorf("bdd/lua: install step globals: %w", err)
	}

	if err := loglua.New(loglua.Bindings{}).Install(s.env); err != nil {
		_ = s.Close()

		return nil, fmt.Errorf("bdd/lua: install log module: %w", err)
	}

	if err := errorslua.New(errorslua.Bindings{}).Install(s.env); err != nil {
		_ = s.Close()

		return nil, fmt.Errorf("bdd/lua: install errors module: %w", err)
	}

	s.registerModulePreloads()

	for _, module := range cfg.modules {
		if module == nil {
			continue
		}

		if err := module.Install(s.env); err != nil {
			_ = s.Close()

			return nil, fmt.Errorf("bdd/lua: install module %q: %w", module.Name, err)
		}
	}

	for _, setup := range cfg.setup {
		if err := setup(s.env); err != nil {
			_ = s.Close()

			return nil, fmt.Errorf("bdd/lua: setup: %w", err)
		}
	}

	s.resetState()

	bddOpts := []bdd.Option{
		bdd.WithFeaturesFS(fsys, s.featurePatterns...),
		bdd.WithBeforeScenario(func(bdd.Context) { s.resetState() }),
	}
	bddOpts = append(bddOpts, cfg.bddOptions...)

	target := bdd.TestingT(t)
	if spec.name != "" {
		target = namedTestingT{TestingT: t, prefix: spec.name}
	}

	s.Suite = bdd.NewSuite(target, bddOpts...)

	if err := s.loadStepFiles(); err != nil {
		_ = s.Close()

		return nil, err
	}

	return s, nil
}

// Name returns the suite's slash-separated path relative to the features
// root, or "" for the root suite. Nested suite paths are preserved.
func (s *Suite) Name() string {
	if s == nil {
		return ""
	}

	return s.name
}

// Close closes the suite's fresh Lua environment and removes its Teal
// type-resolution directory. It is idempotent and is also registered in
// t.Cleanup by NewSuiteFS/LoadFS.
func (s *Suite) Close() error {
	if s == nil || s.closed {
		return nil
	}

	s.closed = true

	var errs []error

	if s.env != nil {
		if err := s.env.Close(); err != nil {
			errs = append(errs, err)
		}
	}

	if s.tealDir != "" {
		if err := os.RemoveAll(s.tealDir); err != nil {
			errs = append(errs, err)
		}

		s.tealDir = ""
	}

	return errors.Join(errs...)
}

// Run validates every feature step against the registered Go and Lua
// expressions, then executes the suite. Validation failures (unknown steps,
// undeclared doc strings/data tables, arity mismatches) are reported together
// through t.Fatalf before gobdd runs any scenario.
func (s *Suite) Run() {
	if err := s.Validate(); err != nil {
		report := log.NewErrorReport(context.Background(), err)
		report.LogMessage = "bdd/lua: suite validation failed"
		report.Operation = "bdd.validate"
		report.Cause = err
		s.reporter(context.Background(), report)
		s.t.Fatalf("%v", err)

		return
	}

	s.Suite.Run()
}

// AddStep forwards a Go step definition to the embedded gobdd suite and
// records its expression for pre-flight validation. Go and Lua steps coexist.
func (s *Suite) AddStep(expr string, fn any) {
	_ = s.recordPatterns(expr, goStepMeta(fn))
	s.Suite.AddStep(expr, fn)
}

// AddRegexStep forwards a pre-compiled Go step expression and records it for
// pre-flight validation.
func (s *Suite) AddRegexStep(expr *regexp.Regexp, fn any) {
	if expr != nil {
		s.patterns = append(s.patterns, stepPattern{
			re:    expr,
			expr:  expr.String(),
			arity: goStepArity(fn),
		})
	}

	s.Suite.AddRegexStep(expr, fn)
}

// AddParameterTypes forwards a Cucumber-expression parameter type to gobdd
// and records it so pre-flight validation expands the same patterns.
func (s *Suite) AddParameterTypes(from string, to []string) {
	if s.paramTypes == nil {
		s.paramTypes = defaultParamTypes()
	}

	s.paramTypes[from] = append(s.paramTypes[from], to...)
	s.Suite.AddParameterTypes(from, to)
}

// registerLuaStep validates one Lua registration, binds its arity shim, and
// adds it to the embedded gobdd suite.
func (s *Suite) registerLuaStep(expr string, fn *glua.LFunction, opts stepOptions) error {
	captures, err := s.captureCount(expr)
	if err != nil {
		return err
	}

	step := &luaStep{
		env:       s.env,
		expr:      expr,
		fn:        fn,
		captures:  captures,
		docstring: opts.DocString,
		table:     opts.Table,
		reporter:  s.reporter,
	}

	shim, err := step.shim()
	if err != nil {
		return err
	}

	if err := s.recordPatterns(expr, stepMeta{
		lua:       true,
		docstring: opts.DocString,
		table:     opts.Table,
	}); err != nil {
		return err
	}

	s.Suite.AddStep(expr, shim)

	return nil
}

// stepPattern is one registered gobdd expression together with the metadata
// pre-flight validation needs.
type stepPattern struct {
	re        *regexp.Regexp
	expr      string
	lua       bool
	docstring bool
	table     bool
	arity     int // Go step total parameters; -1 when unknown
}

// stepMeta is the registration metadata recorded alongside patterns.
type stepMeta struct {
	lua       bool
	docstring bool
	table     bool
	arity     int
}

// goStepMeta infers a Go step's total argument count (minus StepTest and
// Context) for pre-flight arity checks.
func goStepMeta(fn any) stepMeta {
	return stepMeta{arity: goStepArity(fn)}
}

func goStepArity(fn any) int {
	t := reflect.TypeOf(fn)
	if t == nil || t.Kind() != reflect.Func {
		return -1
	}

	return t.NumIn() - 2
}

// defaultParamTypes mirrors gobdd's built-in Cucumber-expression parameter
// types so arity derivation and pre-flight validation expand placeholders the
// same way gobdd does.
func defaultParamTypes() map[string][]string {
	return map[string][]string{
		"{int}":   {`(-?\d+)`},
		"{float}": {`([-+]?\d*\.?\d+)`},
		"{word}":  {`([^\s]+)`},
		"{text}":  {`"([^"\\]*(?:\\.[^"\\]*)*)"`, `'([^'\\]*(?:\\.[^'\\]*)*)'`},
	}
}

// expandExprs mirrors gobdd's parameter-type expansion so our capture count
// and pre-flight patterns match what gobdd compiles.
func (s *Suite) expandExprs(expr string) []string {
	exprs := []string{expr}

	for from, tos := range s.paramTypes {
		for _, to := range tos {
			if strings.Contains(expr, from) {
				exprs = append(exprs, s.expandExprs(strings.ReplaceAll(expr, from, to))...)
			}
		}
	}

	return exprs
}

// captureCount derives the Lua shim arity from the expression's capture
// groups. Explicit regex groups give one consistent count; built-in parameter
// placeholders ({int}, {text}, ...) expand to their gobdd capture shape; the
// widest expansion wins.
func (s *Suite) captureCount(expr string) (int, error) {
	expanded := s.expandExprs(expr)

	counts := make([]int, 0, len(expanded))

	for _, candidate := range expanded {
		re, err := regexp.Compile(candidate)
		if err != nil {
			return 0, fmt.Errorf("bdd/lua: invalid step expression %q: %w", expr, err)
		}

		counts = append(counts, re.NumSubexp())
	}

	if len(counts) == 1 {
		return counts[0], nil
	}

	// Parameter-type expansion keeps the raw expression (a literal placeholder
	// with no captures) plus its substituted alternatives. Every substituted
	// alternative must agree on arity so one shim works for all of them.
	var want = -1

	for _, count := range counts[1:] {
		if want == -1 {
			want = count

			continue
		}

		if count != want {
			return 0, fmt.Errorf(
				"bdd/lua: step expression %q expands to alternatives with different capture counts (%v); use explicit capture groups",
				expr, counts)
		}
	}

	if want < 0 {
		want = counts[0]
	}

	return want, nil
}

// recordPatterns compiles and stores every expansion gobdd will register for
// pre-flight validation.
func (s *Suite) recordPatterns(expr string, meta stepMeta) error {
	for _, expanded := range s.expandExprs(expr) {
		re, err := regexp.Compile(expanded)
		if err != nil {
			return fmt.Errorf("bdd/lua: invalid step expression %q: %w", expr, err)
		}

		s.patterns = append(s.patterns, stepPattern{
			re:        re,
			lua:       meta.lua,
			docstring: meta.docstring,
			table:     meta.table,
			arity:     meta.arity,
		})
	}

	return nil
}

// resetState clears the per-scenario Lua state table. The suite's step
// closures and required modules stay loaded; only `state` is replaced.
func (s *Suite) resetState() {
	if s == nil || s.env == nil || s.env.L == nil {
		return
	}

	s.env.L.SetGlobal("state", s.env.L.NewTable())
}

// loadStepFiles executes every discovered step file in lexical path order.
func (s *Suite) loadStepFiles() error {
	paths := append([]string(nil), s.stepFiles...)
	sort.Strings(paths)

	for _, p := range paths {
		data, err := fs.ReadFile(s.fsys, p)
		if err != nil {
			return fmt.Errorf("bdd/lua: read step file %s: %w", p, err)
		}

		luaSource, err := s.compileSource(p, string(data))
		if err != nil {
			return err
		}

		script, err := s.env.LoadString(luaSource, p, hexlua.Lua)
		if err != nil {
			return fmt.Errorf("bdd/lua: compile step file %s: %w", p, err)
		}

		top := s.env.L.GetTop()
		if err := s.env.Exec(script); err != nil {
			return fmt.Errorf("bdd/lua: exec step file %s: %w", p, err)
		}

		s.env.L.SetTop(top)
	}

	return nil
}

// compileSource transpiles a .tl or .fnl source to Lua source (plain .lua
// passes through). Teal files type-check against the ambient global step
// declarations, the suite environment's registered type stubs (including bdd
// and log), and the features tree's own modules.
func (s *Suite) compileSource(name, source string) (string, error) {
	switch hexlua.LanguageFor(name) {
	case hexlua.Teal:
		if err := s.ensureTeal(); err != nil {
			return "", err
		}

		luaSource, err := s.compileTeal(name, source)
		if err != nil {
			return "", fmt.Errorf("bdd/lua: typecheck %s: %w", name, err)
		}

		return luaSource, nil
	case hexlua.Fennel:
		luaSource, err := fennel.Compile(s.env.L, source, name)
		if err != nil {
			return "", fmt.Errorf("bdd/lua: compile %s: %w", name, err)
		}

		return luaSource, nil
	default:
		return source, nil
	}
}

// compileTeal transpiles one Teal source file against the ambient global
// step declarations plus the suite's module stubs. Each file type-checks in a
// fresh Teal environment seeded by the GlobalTypeStub prelude, so globals are
// always visible without require("bdd") and per-file global declarations such
// as `global state` do not collide across step files.
func (s *Suite) compileTeal(name, source string) (string, error) {
	L := s.env.L

	L.SetGlobal("_hex_bdd_teal_src", glua.LString(source))
	L.SetGlobal("_hex_bdd_teal_name", glua.LString(name))
	L.SetGlobal("_hex_bdd_teal_prelude", glua.LString(GlobalTypeStub))

	defer func() {
		L.SetGlobal("_hex_bdd_teal_src", glua.LNil)
		L.SetGlobal("_hex_bdd_teal_name", glua.LNil)
		L.SetGlobal("_hex_bdd_teal_prelude", glua.LNil)
	}()

	err := L.DoString(`
		local env = tl.init_env(false, "optional", "5.1")
		local prelude, perr = tl.process_string(_hex_bdd_teal_prelude, false, env, "bdd_globals.d.tl")
		if perr ~= nil then
			error("bdd_globals.d.tl: teal process: " .. tostring(perr), 0)
		end
		if prelude.syntax_errors and #prelude.syntax_errors > 0 then
			local e = prelude.syntax_errors[1]
			error("bdd_globals.d.tl:" .. tostring(e.y) .. ": " .. tostring(e.msg), 0)
		end
		if prelude.type_errors and #prelude.type_errors > 0 then
			local e = prelude.type_errors[1]
			error("bdd_globals.d.tl:" .. tostring(e.y) .. ": type error: " .. tostring(e.msg), 0)
		end

		local src = _hex_bdd_teal_src
		local name = _hex_bdd_teal_name
		local result, processErr = tl.process_string(src, false, env, name)
		if processErr ~= nil then
			error(name .. ': teal process: ' .. tostring(processErr), 0)
		end
		if result.syntax_errors and #result.syntax_errors > 0 then
			local e = result.syntax_errors[1]
			error((e.filename or name) .. ':' .. tostring(e.y) .. ': ' .. tostring(e.msg), 0)
		end
		if result.type_errors and #result.type_errors > 0 then
			local e = result.type_errors[1]
			error((e.filename or name) .. ':' .. tostring(e.y) .. ': type error: ' .. tostring(e.msg), 0)
		end
		local code, genErr = tl.pretty_print_ast(result.ast, "5.1")
		if genErr ~= nil then
			error(name .. ': teal codegen: ' .. tostring(genErr), 0)
		end
		_hex_bdd_teal_out = code
	`)
	if err != nil {
		return "", err
	}

	out := L.GetGlobal("_hex_bdd_teal_out")
	L.SetGlobal("_hex_bdd_teal_out", glua.LNil)

	if out.Type() != glua.LTString {
		return "", errors.New("teal: no output produced")
	}

	return out.String(), nil
}

// registerModulePreloads exposes the features tree's modules to require()
// under their dotted names. The loaders compile lazily on first require, so
// an unused page/action never runs.
func (s *Suite) registerModulePreloads() {
	names := make([]string, 0, len(s.modules))
	for name := range s.modules {
		names = append(names, name)
	}

	sort.Strings(names)

	for _, name := range names {
		mod := s.modules[name]
		s.env.PreloadModule(name, s.moduleLoader(mod))
	}
}

// moduleLoader returns the gopher-lua preload function for mod. It executes
// the module chunk and returns its single result table.
func (s *Suite) moduleLoader(mod fsModule) glua.LGFunction {
	return func(L *glua.LState) int {
		luaSource, err := s.compileSource(mod.path, mod.source)
		if err != nil {
			L.RaiseError("bdd/lua: load module %q: %v", mod.name, err)

			return 0
		}

		fn, err := L.Load(strings.NewReader(luaSource), mod.path)
		if err != nil {
			L.RaiseError("bdd/lua: load module %q: %v", mod.name, err)

			return 0
		}

		if err := hexlua.CallProtected(L, fn, 1, mod.path); err != nil {
			L.RaiseError("bdd/lua: module %q: %s", mod.name, hexlua.Report(err))

			return 0
		}

		return 1
	}
}

// ensureTeal loads Teal into the fresh environment and writes the
// environment's type stubs plus the features tree's Teal module sources and
// .d.tl stubs into a private temp directory on package.path, so
// require("bdd"), require("log"), and require("pages.x") type-check in Teal
// step files. The directory is removed on Close.
func (s *Suite) ensureTeal() error {
	if s.tealReady {
		return nil
	}

	if err := teal.Load(s.env.L); err != nil {
		return fmt.Errorf("bdd/lua: load teal: %w", err)
	}

	dir, err := os.MkdirTemp("", "hex-bdd-lua-teal-*")
	if err != nil {
		return fmt.Errorf("bdd/lua: create teal type directory: %w", err)
	}

	s.tealDir = dir

	types := s.env.Types()
	typeNames := make([]string, 0, len(types))

	for name := range types {
		typeNames = append(typeNames, name)
	}

	sort.Strings(typeNames)

	for _, name := range typeNames {
		if err := writeTealFile(dir, name, ".d.tl", types[name]); err != nil {
			return err
		}
	}

	moduleNames := make([]string, 0, len(s.modules))
	for name := range s.modules {
		moduleNames = append(moduleNames, name)
	}

	sort.Strings(moduleNames)

	for _, name := range moduleNames {
		mod := s.modules[name]

		switch mod.lang {
		case hexlua.Teal:
			if err := writeTealFile(dir, name, ".tl", mod.source); err != nil {
				return err
			}
		case hexlua.Lua:
			if err := writeTealFile(dir, name, ".lua", mod.source); err != nil {
				return err
			}
		case hexlua.Fennel:
			// Fennel has no Teal type information; runtime require still works.
		}
	}

	stubNames := make([]string, 0, len(s.moduleStubs))
	for name := range s.moduleStubs {
		stubNames = append(stubNames, name)
	}

	sort.Strings(stubNames)

	for _, name := range stubNames {
		if err := writeTealFile(dir, name, ".d.tl", s.moduleStubs[name].source); err != nil {
			return err
		}
	}

	s.env.L.SetGlobal("_hex_bdd_teal_dir", glua.LString(dir))

	if err := s.env.L.DoString(`
		package.path = _hex_bdd_teal_dir .. "/?.d.tl;" ..
		               _hex_bdd_teal_dir .. "/?.tl;" ..
		               _hex_bdd_teal_dir .. "/?.lua;" ..
		               package.path
		_hex_bdd_teal_dir = nil
	`); err != nil {
		return fmt.Errorf("bdd/lua: prepare teal package.path: %w", err)
	}

	s.tealReady = true

	return nil
}

// writeTealFile writes one module type or source file into dir, mapping the
// dotted module name to nested directories so Teal's require() lookup finds
// it (pages.widgets -> pages/widgets.tl).
func writeTealFile(dir, moduleName, ext, source string) error {
	rel := strings.ReplaceAll(moduleName, ".", "/") + ext
	target := filepath.Join(dir, filepath.FromSlash(rel))

	if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
		return fmt.Errorf("bdd/lua: create teal type path for %q: %w", moduleName, err)
	}

	if err := os.WriteFile(target, []byte(source), 0o600); err != nil {
		return fmt.Errorf("bdd/lua: write teal type for %q: %w", moduleName, err)
	}

	return nil
}

// isFeatureFile reports whether p has the .feature extension.
func isFeatureFile(p string) bool {
	return strings.EqualFold(path.Ext(p), ".feature")
}

// isScriptFile reports whether p is a loadable Lua/Teal/Fennel script (not a
// Teal declaration stub).
func isScriptFile(p string) bool {
	_, ok := scriptLang(p)
	return ok
}

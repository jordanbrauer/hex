// Package lua discovers and loads Lua, Teal, and Fennel template scripts for
// hex/view. It walks a template filesystem, executes each directory's scripts
// in a shared scope environment, and feeds their top-level globals into a
// view.ScopeTree: functions become template funcs and non-function values
// become map-root data defaults. local definitions stay private to a script,
// parent scopes are inherited, child scopes shadow parent names, siblings stay
// isolated, and same-scope duplicate globals fail loading naming both scripts.
//
// Scripts are compiled and cached once when Load runs, before templates are
// parsed. Exported Lua functions are bridged into template FuncMap entries:
// arguments and results convert through hex/lua/conv, two returned values
// follow the documented (value, err) convention (Lua nil means success and a
// non-nil second value is propagated as an error), and SafeHTML(...) returns
// template.HTML while ordinary strings stay escaped by html/template. Runtime
// and conversion errors name the defining script path and Lua function.
//
// Build the view engine through view.NewBundle (or view.WithScopes) with
// Loader.Scopes() so .gotmpl, Markdown, and preprocessed templates share the
// same scope funcs and data. Renders are safe to run concurrently: each
// directory scope pools Lua states and borrows one per function call, so no
// gopher-lua LState is shared across goroutines. Close the loader when the
// engine is no longer used.
//
// Runtime, conversion, and returned errors from a script cross a protected
// call plus a last-resort recover and surface as canonical errors: raw Lua
// errors and Go binding panics become internal canonical errors with local
// tracebacks, while a structured Lua error table in the (value, err) second
// slot keeps its code/kind/fields/attrs. Scripts are trusted server-side app
// code, not a sandbox (decision-6); recover cannot catch infinite loops, OOM,
// or fatal runtime errors, and asynchronous event/actor handlers must not call
// a pooled state directly without an owner loop.
package lua

import (
	"errors"
	"fmt"
	"html/template"
	"io/fs"
	"maps"
	"path"
	"sort"
	"strings"
	"sync"

	glua "github.com/yuin/gopher-lua"

	hexlua "github.com/jordanbrauer/hex/lua"
	"github.com/jordanbrauer/hex/view"
)

// Loader holds the scope tree and Lua environments backed by one set of loaded
// template scripts. Use Scopes with view.Bundle.Scopes or view.WithScopes and
// Close when rendering is done.
type Loader struct {
	tree *view.ScopeTree
	envs []*scopeEnv

	closeOnce sync.Once
	closeErr  error
}

// LoadDir is Load over the template root dir within fsys. Scope directories
// are relative to dir, matching view.WithDir and view.Bundle.Dir, so scripts
// under a scan subdirectory participate in the same directory scopes as the
// templates beside them. Empty or "." loads from the FS root.
func LoadDir(fsys fs.FS, dir string) (*Loader, error) {
	if fsys == nil {
		return nil, errors.New("view/lua: fs.FS is nil")
	}

	dir = strings.TrimSpace(strings.ReplaceAll(dir, "\\", "/"))
	if dir == "" {
		return Load(fsys)
	}

	clean := path.Clean(dir)
	if clean == "." {
		return Load(fsys)
	}

	if path.IsAbs(clean) || clean == ".." || strings.HasPrefix(clean, "../") {
		return nil, fmt.Errorf("view/lua: script directory %q must be relative to the template filesystem", dir)
	}

	sub, err := fs.Sub(fsys, clean)
	if err != nil {
		return nil, fmt.Errorf("view/lua: script directory %q: %w", clean, err)
	}

	return Load(sub)
}

// Load discovers every .lua, .tl, and .fnl file under fsys, executes each
// directory's scripts in a shared scope environment (inheriting parent
// directory scopes), and returns a Loader whose Scopes tree carries the
// exports. Scripts load once here, before template parsing. Errors name the
// script path, and a same-scope duplicate global names both scripts.
func Load(fsys fs.FS) (*Loader, error) {
	if fsys == nil {
		return nil, errors.New("view/lua: fs.FS is nil")
	}

	byDir := map[string][]string{}

	err := fs.WalkDir(fsys, ".", func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}

		if d.IsDir() {
			return nil
		}

		switch strings.ToLower(path.Ext(p)) {
		case ".lua", ".tl", ".fnl":
			dir := normalizeDir(path.Dir(p))
			byDir[dir] = append(byDir[dir], p)
		default:
			return nil
		}

		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("view/lua: discover scripts: %w", err)
	}

	dirs := make([]string, 0, len(byDir))
	for dir := range byDir {
		sort.Strings(byDir[dir])
		dirs = append(dirs, dir)
	}

	sort.Slice(dirs, func(i, j int) bool {
		di, dj := dirDepth(dirs[i]), dirDepth(dirs[j])
		if di != dj {
			return di < dj
		}

		return dirs[i] < dirs[j]
	})

	loader := &Loader{tree: view.NewScopeTree()}
	nodes := map[string]*scopeEnv{}

	for _, dir := range dirs {
		scope, loadErr := loader.loadScope(fsys, dir, byDir[dir], findParentScope(nodes, dir))
		if loadErr != nil {
			_ = loader.Close()
			return nil, loadErr
		}

		nodes[dir] = scope
	}

	return loader, nil
}

// Scopes returns the directory scope tree carrying the scripts' exported funcs
// and data defaults. Pass it to view.Bundle.Scopes or view.WithScopes.
func (l *Loader) Scopes() *view.ScopeTree {
	if l == nil {
		return nil
	}

	return l.tree
}

// Close releases every pooled Lua environment owned by the loader. It is safe
// to call more than once; render through the engine before closing.
func (l *Loader) Close() error {
	if l == nil {
		return nil
	}

	l.closeOnce.Do(func() {
		var errs []error

		for _, scope := range l.envs {
			if scope == nil || scope.pool == nil {
				continue
			}

			if err := scope.pool.close(); err != nil {
				errs = append(errs, err)
			}
		}

		l.closeErr = errors.Join(errs...)
	})

	return l.closeErr
}

type bindingKind int

const (
	bindingFunc bindingKind = iota
	bindingData
)

type binding struct {
	kind   bindingKind
	source string
	value  any
	owner  *scopeEnv
}

type scopeEnv struct {
	dir       string
	parent    *scopeEnv
	scripts   []compiledScript
	effective map[string]binding
	pool      *statePool
}

type compiledScript struct {
	path   string
	script *hexlua.Script
}

type scriptContribution struct {
	funcs template.FuncMap
	data  map[string]any
}

func (l *Loader) loadScope(fsys fs.FS, dir string, scripts []string, parent *scopeEnv) (*scopeEnv, error) {
	env := hexlua.New()
	seeded := false

	defer func() {
		if !seeded {
			_ = env.Close()
		}
	}()

	compiled, err := compileScripts(env, fsys, scripts)
	if err != nil {
		return nil, err
	}

	restrictEnvironment(env)
	installSafeHTML(env.L)

	scope := &scopeEnv{
		dir:       dir,
		parent:    parent,
		scripts:   compiled,
		effective: map[string]binding{},
	}

	inherited, err := inheritScope(env, dir, parent)
	if err != nil {
		return nil, err
	}

	owners, err := runScripts(env, compiled, dir, inherited)
	if err != nil {
		return nil, err
	}

	own, contributions, err := buildScopeExports(env, scope, compiled, owners)
	if err != nil {
		return nil, err
	}

	if err := addScopeContributions(l.tree, dir, compiled, contributions); err != nil {
		return nil, err
	}

	if parent != nil {
		maps.Copy(scope.effective, parent.effective)
	}

	maps.Copy(scope.effective, own)

	scope.pool = newStatePool(scope.newState)
	scope.pool.seed(env)
	seeded = true
	l.envs = append(l.envs, scope)

	return scope, nil
}

func compileScripts(env *hexlua.Environment, fsys fs.FS, scripts []string) ([]compiledScript, error) {
	compiled := make([]compiledScript, 0, len(scripts))

	for _, scriptPath := range scripts {
		data, err := fs.ReadFile(fsys, scriptPath)
		if err != nil {
			return nil, fmt.Errorf("view/lua: read %s: %w", scriptPath, err)
		}

		script, err := env.LoadString(string(data), scriptPath, hexlua.LanguageFor(scriptPath))
		if err != nil {
			return nil, fmt.Errorf("view/lua: load %s: %w", scriptPath, err)
		}

		compiled = append(compiled, compiledScript{path: scriptPath, script: script})
	}

	return compiled, nil
}

func inheritScope(env *hexlua.Environment, dir string, parent *scopeEnv) (map[string]struct{}, error) {
	inherited := map[string]struct{}{}
	if parent == nil {
		return inherited, nil
	}

	names := make([]string, 0, len(parent.effective))
	for name := range parent.effective {
		names = append(names, name)
	}

	sort.Strings(names)

	for _, name := range names {
		b := parent.effective[name]
		if err := installInheritedGlobal(env, name, b); err != nil {
			return nil, fmt.Errorf("view/lua: %s: inherit %q from %s: %w", dirLabel(dir), name, b.source, err)
		}

		inherited[name] = struct{}{}
	}

	return inherited, nil
}

func runScripts(env *hexlua.Environment, compiled []compiledScript, dir string, inherited map[string]struct{}) (map[string]string, error) {
	owners := map[string]string{}

	for _, cs := range compiled {
		pre := snapshotGlobals(env.L)

		written, err := execScript(env, cs.script)
		if err != nil {
			return nil, fmt.Errorf("view/lua: load %s: %w", cs.path, err)
		}

		post := snapshotGlobals(env.L)

		if err := noteWrites(written, pre, inherited, owners, dir, cs.path); err != nil {
			return nil, err
		}

		if err := noteChanges(post, written, pre, inherited, owners, dir, cs.path); err != nil {
			return nil, err
		}
	}

	return owners, nil
}

func noteWrites(written map[string]struct{}, pre map[string]glua.LValue, inherited map[string]struct{}, owners map[string]string, dir, scriptPath string) error {
	for name := range written {
		if first, own := owners[name]; own {
			return duplicateGlobalError(name, dir, first, scriptPath)
		}

		if _, existed := pre[name]; existed {
			if _, ok := inherited[name]; !ok {
				// Redefining a stdlib/internal global is not an export.
				continue
			}
		}

		owners[name] = scriptPath
	}

	return nil
}

func noteChanges(post map[string]glua.LValue, written map[string]struct{}, pre map[string]glua.LValue, inherited map[string]struct{}, owners map[string]string, dir, scriptPath string) error {
	for name, after := range post {
		if _, ok := written[name]; ok {
			continue
		}

		before, existed := pre[name]
		if !existed {
			owners[name] = scriptPath

			continue
		}

		if sameGlobal(before, after) {
			continue
		}

		if first, own := owners[name]; own {
			return duplicateGlobalError(name, dir, first, scriptPath)
		}

		if _, ok := inherited[name]; ok {
			owners[name] = scriptPath
		}

		// Changes to a pre-existing stdlib/internal global are not exports.
	}

	return nil
}

func buildScopeExports(env *hexlua.Environment, scope *scopeEnv, compiled []compiledScript, owners map[string]string) (map[string]binding, map[string]*scriptContribution, error) {
	own := map[string]binding{}
	contributions := make(map[string]*scriptContribution, len(compiled))

	for _, cs := range compiled {
		contributions[cs.path] = &scriptContribution{}
	}

	for name, source := range owners {
		lv := env.L.GetGlobal(name)
		if lv == glua.LNil {
			continue
		}

		contribution := contributions[source]
		if contribution == nil {
			contribution = &scriptContribution{}
			contributions[source] = contribution
		}

		if _, ok := lv.(*glua.LFunction); ok {
			own[name] = binding{kind: bindingFunc, source: source, owner: scope}

			if contribution.funcs == nil {
				contribution.funcs = template.FuncMap{}
			}

			contribution.funcs[name] = wrapTemplateFunc(scope, source, name)

			continue
		}

		value, err := toGoValue(lv)
		if err != nil {
			return nil, nil, fmt.Errorf("view/lua: %s: export %q: %w", source, name, err)
		}

		own[name] = binding{kind: bindingData, source: source, value: value}

		if contribution.data == nil {
			contribution.data = map[string]any{}
		}

		contribution.data[name] = value
	}

	return own, contributions, nil
}

func addScopeContributions(tree *view.ScopeTree, dir string, compiled []compiledScript, contributions map[string]*scriptContribution) error {
	for _, cs := range compiled {
		contribution := contributions[cs.path]
		if err := tree.Add(dir, cs.path, contribution.funcs, contribution.data); err != nil {
			return fmt.Errorf("view/lua: load %s: %w", cs.path, err)
		}
	}

	return nil
}

// newState builds a fresh Lua state for a scope pool by reusing the cached
// compiled script chunks and installing inherited parent bindings first. It is
// called when concurrent calls outgrow the idle states; scripts are not
// compiled or executed per render once a state is warm.
func (s *scopeEnv) newState() (*hexlua.Environment, error) {
	env := hexlua.New()
	ok := false

	defer func() {
		if !ok {
			_ = env.Close()
		}
	}()

	restrictEnvironment(env)
	installSafeHTML(env.L)

	if s.parent != nil {
		names := make([]string, 0, len(s.parent.effective))
		for name := range s.parent.effective {
			names = append(names, name)
		}

		sort.Strings(names)

		for _, name := range names {
			b := s.parent.effective[name]
			if err := installInheritedGlobal(env, name, b); err != nil {
				return nil, fmt.Errorf("inherit %q from %s: %w", name, b.source, err)
			}
		}
	}

	for _, cs := range s.scripts {
		if err := env.Exec(cs.script); err != nil {
			return nil, fmt.Errorf("exec %s: %w", cs.path, err)
		}
	}

	ok = true

	return env, nil
}

// execScript executes one compiled script with a proxy global table that
// records every global assignment, including assignments of an unchanged value.
// Reads fall through to the shared scope table and writes land there too, so
// functions created by the script keep sharing the directory scope. The
// before/after snapshot still catches assignments made directly through _G.
func execScript(env *hexlua.Environment, script *hexlua.Script) (map[string]struct{}, error) {
	backing := env.L.Env
	written := map[string]struct{}{}

	proxy := env.L.NewTable()
	mt := env.L.NewTable()
	mt.RawSetString("__index", backing)
	mt.RawSetString("__newindex", env.L.NewFunction(func(L *glua.LState) int {
		name := L.CheckString(2)
		backing.RawSetString(name, L.Get(3))
		written[name] = struct{}{}

		return 0
	}))
	env.L.SetMetatable(proxy, mt)
	env.L.Env = proxy
	defer func() { env.L.Env = backing }()

	return written, env.Exec(script)
}

// restrictEnvironment removes OS, IO, module-loading, and compiler-internal
// globals after all scripts for a scope have been compiled, leaving the safe
// standard libraries for execution. Standard and internal globals are also
// excluded from exports by the before/after snapshots.
func restrictEnvironment(env *hexlua.Environment) {
	for _, name := range []string{
		"os",
		"io",
		"debug",
		"channel",
		"package",
		"dofile",
		"loadfile",
		"require",
		"module",
		"tl",
		"fennel",
		"compat52",
		"bit",
		"bit32",
		"_printregs",
		"newproxy",
	} {
		env.L.SetGlobal(name, glua.LNil)
	}
}

func snapshotGlobals(L *glua.LState) map[string]glua.LValue {
	out := map[string]glua.LValue{}

	global, ok := L.Get(glua.GlobalsIndex).(*glua.LTable)
	if !ok {
		return out
	}

	global.ForEach(func(key, value glua.LValue) {
		out[key.String()] = value
	})

	return out
}

func sameGlobal(a, b glua.LValue) bool {
	return a == b
}

func duplicateGlobalError(name, dir, first, second string) error {
	return fmt.Errorf("view/lua: duplicate global %q in %q: %q and %q", name, dirLabel(dir), first, second)
}

func normalizeDir(dir string) string {
	dir = strings.TrimSpace(strings.ReplaceAll(dir, "\\", "/"))
	if dir == "" {
		return ""
	}

	clean := path.Clean(dir)
	if clean == "." || clean == "/" {
		return ""
	}

	return clean
}

func dirLabel(dir string) string {
	if dir == "" {
		return "."
	}

	return dir
}

func dirDepth(dir string) int {
	if dir == "" {
		return 0
	}

	return strings.Count(dir, "/") + 1
}

func findParentScope(nodes map[string]*scopeEnv, dir string) *scopeEnv {
	for dir != "" {
		dir = normalizeDir(path.Dir(dir))
		if parent, ok := nodes[dir]; ok {
			return parent
		}
	}

	return nil
}

package lua

import (
	"errors"
	"fmt"
	"io/fs"
	"path"
	"sort"
	"strings"

	hexlua "github.com/jordanbrauer/hex/lua"
)

// fsModule is one Lua/Teal/Fennel module discovered in the features tree and
// exposed to require() under its dotted name (for example pages.widgets).
type fsModule struct {
	name   string
	rel    string
	path   string
	lang   hexlua.Language
	source string
}

// fsModuleStub is an optional hand-written Teal .d.tl file beside a Lua
// module in the features tree.
type fsModuleStub struct {
	rel    string
	source string
}

// suiteSpec is the resolved filesystem view of one suite before its fresh
// Environment is built.
type suiteSpec struct {
	name            string
	featurePatterns []string
	featureFiles    []string
	stepFiles       []string
	modules         map[string]fsModule
	moduleStubs     map[string]fsModuleStub
}

// resolveRoot picks the features tree root inside fsys. WithRoot wins; when
// unset, a top-level features directory is used if present, otherwise fsys is
// already rooted at the features tree.
func resolveRoot(fsys fs.FS, configured string) (string, error) {
	if fsys == nil {
		return "", errors.New("bdd/lua: nil filesystem")
	}

	if configured != "" {
		clean := path.Clean(strings.TrimSpace(configured))
		if clean == ".." || strings.HasPrefix(clean, "../") || path.IsAbs(clean) {
			return "", fmt.Errorf("bdd/lua: features root %q must be relative to the filesystem root", configured)
		}

		info, err := fs.Stat(fsys, clean)
		if err != nil {
			return "", fmt.Errorf("bdd/lua: features root %q: %w", configured, err)
		}

		if !info.IsDir() {
			return "", fmt.Errorf("bdd/lua: features root %q is not a directory", configured)
		}

		return clean, nil
	}

	if info, err := fs.Stat(fsys, "features"); err == nil && info.IsDir() {
		return "features", nil
	}

	return ".", nil
}

// joinRoot joins a relative path under root, collapsing the root suite's "."
// to a clean relative path.
func joinRoot(root, rel string) string {
	if rel == "" || rel == "." {
		return root
	}

	if root == "." || root == "" {
		return path.Clean(rel)
	}

	return path.Join(root, rel)
}

// relFromRoot returns p relative to root using slash separators, or "" for
// root itself.
func relFromRoot(root, p string) string {
	if root == "." || root == "" {
		if p == "." {
			return ""
		}

		return strings.TrimPrefix(p, "./")
	}

	if p == root {
		return ""
	}

	return strings.TrimPrefix(p, root+"/")
}

// scriptLang classifies a step or module file. Teal declaration stubs
// (*.d.tl) are not executable scripts.
func scriptLang(p string) (hexlua.Language, bool) {
	lower := strings.ToLower(p)
	if strings.HasSuffix(lower, ".d.tl") {
		return hexlua.Lua, false
	}

	switch path.Ext(lower) {
	case ".tl":
		return hexlua.Teal, true
	case ".fnl":
		return hexlua.Fennel, true
	case ".lua":
		return hexlua.Lua, true
	default:
		return hexlua.Lua, false
	}
}

// listFeatureFiles returns the direct *.feature files in dir, sorted.
func listFeatureFiles(fsys fs.FS, dir string) ([]string, error) {
	entries, err := fs.ReadDir(fsys, dir)
	if err != nil {
		return nil, fmt.Errorf("bdd/lua: read feature directory %q: %w", dir, err)
	}

	var files []string

	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}

		if strings.EqualFold(path.Ext(entry.Name()), ".feature") {
			files = append(files, path.Join(dir, entry.Name()))
		}
	}

	sort.Strings(files)

	return files, nil
}

// globFiles expands patterns relative to fsys and returns sorted unique paths
// accepted by keep.
func globFiles(fsys fs.FS, patterns []string, keep func(string) bool) ([]string, error) {
	seen := map[string]bool{}
	var out []string

	for _, pattern := range patterns {
		matches, err := fs.Glob(fsys, pattern)
		if err != nil {
			return nil, fmt.Errorf("bdd/lua: invalid glob %q: %w", pattern, err)
		}

		for _, match := range matches {
			if seen[match] || !keep(match) {
				continue
			}

			seen[match] = true
			out = append(out, match)
		}
	}

	sort.Strings(out)

	return out, nil
}

// discoverStepFiles finds the shared <root>/steps scripts and any ancestor
// suite steps directories for suiteDir, in lexical order and without
// duplicates. The root shared steps load into every suite; a nested suite's
// own steps/ directory loads only into it and its descendants.
func discoverStepFiles(fsys fs.FS, root, suiteDir string) ([]string, error) {
	seen := map[string]bool{}
	out := []string{}

	if err := collectStepDir(fsys, joinRoot(root, "steps"), seen, &out); err != nil {
		return nil, fmt.Errorf("bdd/lua: walk shared steps: %w", err)
	}

	if rel := relFromRoot(root, suiteDir); rel != "" {
		parts := strings.Split(rel, "/")

		for i := 1; i <= len(parts); i++ {
			ancestor := joinRoot(root, strings.Join(parts[:i], "/"))
			if ancestor == root {
				continue
			}

			if err := collectStepDir(fsys, joinRoot(ancestor, "steps"), seen, &out); err != nil {
				return nil, fmt.Errorf("bdd/lua: walk suite steps: %w", err)
			}
		}
	}

	sort.Strings(out)

	return out, nil
}

// collectStepDir appends every Lua/Teal/Fennel script under dir to out,
// skipping duplicates already recorded in seen.
func collectStepDir(fsys fs.FS, dir string, seen map[string]bool, out *[]string) error {
	info, err := fs.Stat(fsys, dir)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}

		return err
	}

	if !info.IsDir() {
		return nil
	}

	return fs.WalkDir(fsys, dir, func(p string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}

		if entry.IsDir() {
			return nil
		}

		if _, ok := scriptLang(p); !ok || seen[p] {
			return nil
		}

		seen[p] = true
		*out = append(*out, p)

		return nil
	})
}

// discoverSuites walks root and treats every directory that directly contains
// at least one .feature file as a suite. Reserved steps/pages/actions
// directories are never suites. Nested suite paths are preserved as
// slash-separated names relative to root ("" for root itself).
func discoverSuites(fsys fs.FS, root string) ([]suiteSpec, error) {
	byDir := map[string][]string{}

	err := fs.WalkDir(fsys, root, func(p string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}

		if entry.IsDir() {
			if p != root {
				switch path.Base(p) {
				case "steps", "pages", "actions":
					return fs.SkipDir
				}
			}

			return nil
		}

		if strings.EqualFold(path.Ext(p), ".feature") {
			dir := path.Dir(p)
			byDir[dir] = append(byDir[dir], p)
		}

		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("bdd/lua: walk features tree: %w", err)
	}

	dirs := make([]string, 0, len(byDir))
	for dir := range byDir {
		dirs = append(dirs, dir)
	}

	sort.Slice(dirs, func(i, j int) bool {
		return relFromRoot(root, dirs[i]) < relFromRoot(root, dirs[j])
	})

	specs := make([]suiteSpec, 0, len(dirs))

	for _, dir := range dirs {
		files := byDir[dir]
		sort.Strings(files)

		spec, err := buildSpec(fsys, root, dir, relFromRoot(root, dir), files)
		if err != nil {
			return nil, err
		}

		specs = append(specs, spec)
	}

	if len(specs) == 0 {
		return nil, fmt.Errorf("bdd/lua: no .feature files found under %q", root)
	}

	return specs, nil
}

// buildSpec resolves the feature patterns, step files, and require modules
// for one suite directory.
func buildSpec(fsys fs.FS, root, suiteDir, name string, featureFiles []string) (suiteSpec, error) {
	stepFiles, err := discoverStepFiles(fsys, root, suiteDir)
	if err != nil {
		return suiteSpec{}, err
	}

	modules, stubs, err := discoverModules(fsys, root, suiteDir)
	if err != nil {
		return suiteSpec{}, err
	}

	return suiteSpec{
		name:            name,
		featurePatterns: []string{path.Join(suiteDir, "*.feature")},
		featureFiles:    featureFiles,
		stepFiles:       stepFiles,
		modules:         modules,
		moduleStubs:     stubs,
	}, nil
}

// discoverModules collects every Lua/Teal/Fennel module under root outside
// steps directories, plus optional *.d.tl stubs. Modules are exposed under
// their slash path relative to root converted to dots: features/pages/
// widgets.lua is require("pages.widgets"), features/actions/auth.lua is
// require("actions.auth"). For a nested suite, modules under that suite's
// directory are also aliased without the suite prefix so suite-local pages and
// actions shadow root ones.
func discoverModules(fsys fs.FS, root, suiteDir string) (map[string]fsModule, map[string]fsModuleStub, error) {
	modules := map[string]fsModule{}
	stubs := map[string]fsModuleStub{}

	err := fs.WalkDir(fsys, root, func(p string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}

		if entry.IsDir() {
			if p != root && path.Base(p) == "steps" {
				return fs.SkipDir
			}

			return nil
		}

		rel := relFromRoot(root, p)

		if strings.HasSuffix(strings.ToLower(rel), ".d.tl") {
			data, err := fs.ReadFile(fsys, p)
			if err != nil {
				return err
			}

			name := moduleNameFromRel(rel[:len(rel)-len(".d.tl")])
			stubs[name] = fsModuleStub{rel: rel, source: string(data)}

			return nil
		}

		lang, ok := scriptLang(rel)
		if !ok {
			return nil
		}

		data, err := fs.ReadFile(fsys, p)
		if err != nil {
			return err
		}

		name := moduleNameFromRel(strings.TrimSuffix(rel, path.Ext(rel)))
		modules[name] = fsModule{
			name:   name,
			rel:    rel,
			path:   p,
			lang:   lang,
			source: string(data),
		}

		return nil
	})
	if err != nil {
		return nil, nil, fmt.Errorf("bdd/lua: discover modules: %w", err)
	}

	aliasSuiteModules(modules, stubs, root, suiteDir)

	return modules, stubs, nil
}

// aliasSuiteModules adds un-prefixed require aliases for modules under the
// selected suite directory so a suite-local pages/actions module shadows the
// root one (admin/pages/widgets.lua serves both admin.pages.widgets and
// pages.widgets while admin is the active suite).
func aliasSuiteModules(modules map[string]fsModule, stubs map[string]fsModuleStub, root, suiteDir string) {
	suiteRel := relFromRoot(root, suiteDir)
	if suiteRel == "" {
		return
	}

	mods := make([]fsModule, 0, len(modules))
	for _, mod := range modules {
		mods = append(mods, mod)
	}

	stubList := make([]fsModuleStub, 0, len(stubs))
	for _, stub := range stubs {
		stubList = append(stubList, stub)
	}

	aliasModules := map[string]fsModule{}
	aliasStubs := map[string]fsModuleStub{}

	parts := strings.Split(suiteRel, "/")
	for i := 1; i <= len(parts); i++ {
		prefix := strings.Join(parts[:i], "/") + "/"

		for _, mod := range mods {
			if aliasName := aliasFromRel(mod.rel, prefix, path.Ext(mod.rel)); aliasName != "" {
				mod.name = aliasName
				aliasModules[aliasName] = mod
			}
		}

		for _, stub := range stubList {
			if aliasName := aliasFromRel(stub.rel, prefix, ".d.tl"); aliasName != "" {
				aliasStubs[aliasName] = stub
			}
		}
	}

	for name, mod := range aliasModules {
		modules[name] = mod
	}

	for name, stub := range aliasStubs {
		stubs[name] = stub
	}
}

// aliasFromRel strips prefix and suffix from rel and converts the remainder to
// a require name; it returns "" when rel is outside prefix.
func aliasFromRel(rel, prefix, suffix string) string {
	if !strings.HasPrefix(rel, prefix) {
		return ""
	}

	base := strings.TrimSuffix(strings.TrimPrefix(rel, prefix), suffix)
	return moduleNameFromRel(base)
}

// moduleNameFromRel converts a slash-separated path without extension into a
// Lua require name.
func moduleNameFromRel(rel string) string {
	rel = strings.TrimPrefix(rel, "/")
	return strings.ReplaceAll(rel, "/", ".")
}

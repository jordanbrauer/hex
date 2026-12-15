package view

import (
	"errors"
	"fmt"
	"html/template"
	"io/fs"
	"maps"
	"path"
	"sort"
	"strings"
)

// ScopeTree describes the lexical per-directory template scopes used to build
// an Engine. Directories are identified by their slash-separated path
// relative to the template scan root; "" (or ".") is the root scope. Entries
// added to a directory are inherited by that directory's templates and all
// descendants, while local entries shadow inherited names of the same name.
// Sibling directories never see each other's entries.
//
// A ScopeTree carries Go functions and data defaults. A script loader (for
// example the optional view/lua package) discovers scripts from the template
// filesystem and feeds their exports into Add before building the engine;
// view itself performs no script discovery or execution.
type ScopeTree struct {
	dirs map[string]map[string]scopeEntry
}

type scopeKind int

const (
	scopeFunc scopeKind = iota
	scopeData
)

type scopeEntry struct {
	kind   scopeKind
	source string
	fn     any
	value  any
}

// NewScopeTree returns an empty scope tree with no child scopes.
func NewScopeTree() *ScopeTree {
	return &ScopeTree{dirs: map[string]map[string]scopeEntry{}}
}

// Add records the funcs and data defaults one named source contributes to dir.
// dir is relative to the template scan root; "" or "." is the root. source
// labels the origin (typically a script path) and is used in duplicate errors.
//
// Functions and data share one lexical name space within a directory, so a
// name that appears in both funcs and data, or that was already added to dir
// by another source, is an error naming both sources. Empty contributions are
// a no-op.
func (s *ScopeTree) Add(dir, source string, funcs template.FuncMap, data map[string]any) error {
	if len(funcs) == 0 && len(data) == 0 {
		return nil
	}

	if s == nil {
		return errors.New("view: nil scope tree")
	}

	norm, err := normalizeScopeDir(dir)
	if err != nil {
		return err
	}

	label := source
	if label == "" {
		label = "unnamed source"
	}

	if s.dirs == nil {
		s.dirs = map[string]map[string]scopeEntry{}
	}

	local := s.dirs[norm]
	if local == nil {
		local = map[string]scopeEntry{}
	}

	names := make([]string, 0, len(funcs)+len(data))
	seen := make(map[string]bool, len(funcs)+len(data))

	for name := range funcs {
		if !seen[name] {
			seen[name] = true
			names = append(names, name)
		}
	}

	for name := range data {
		if !seen[name] {
			seen[name] = true
			names = append(names, name)
		}
	}

	sort.Strings(names)

	additions := make(map[string]scopeEntry, len(names))

	for _, name := range names {
		fn, isFunc := funcs[name]
		value, isData := data[name]

		if isFunc && isData {
			return fmt.Errorf("view: duplicate scope name %q in %q: %q defines both a function and data", name, scopeDirLabel(norm), label)
		}

		if old, exists := local[name]; exists {
			return fmt.Errorf("view: duplicate scope name %q in %q: %q and %q", name, scopeDirLabel(norm), old.source, label)
		}

		if isFunc {
			additions[name] = scopeEntry{kind: scopeFunc, source: label, fn: fn}
		} else {
			additions[name] = scopeEntry{kind: scopeData, source: label, value: value}
		}
	}

	for name, entry := range additions {
		local[name] = entry
	}

	s.dirs[norm] = local

	return nil
}

func normalizeScopeDir(dir string) (string, error) {
	dir = strings.TrimSpace(strings.ReplaceAll(dir, "\\", "/"))
	if dir == "" {
		return "", nil
	}

	clean := path.Clean(dir)
	if clean == "." {
		return "", nil
	}

	if path.IsAbs(clean) || clean == ".." || strings.HasPrefix(clean, "../") {
		return "", fmt.Errorf("view: scope directory %q must be relative to the template root", dir)
	}

	return clean, nil
}

func scopeDirLabel(dir string) string {
	if dir == "" {
		return "."
	}

	return dir
}

// dirNode is one directory in the template filesystem's scope tree.
type dirNode struct {
	dir    string
	parent *dirNode
	local  map[string]scopeEntry
	branch *scopeBranch
}

// scopeBranch is a directory that owns a template set: the root, or a
// directory with local scope entries. A branch inherits its parent branch's
// templates and effective scope.
type scopeBranch struct {
	dir       string
	parent    *scopeBranch
	effective map[string]scopeEntry
	funcs     template.FuncMap
	data      map[string]any
	tmpl      *template.Template
}

// engineScopes is the resolved directory scope tree and dispatch table built
// at Engine construction.
type engineScopes struct {
	root   *scopeBranch
	dirs   map[string]*dirNode
	owners map[string]*scopeBranch
}

type templateUnit struct {
	name   string
	path   string
	dir    string
	source string
}

// buildEngineScopes walks the template filesystem, loads template and
// Markdown sources, and builds one template set per directory scope branch.
// A view with no child scopes produces a single template set with the root
// scope, preserving the original engine behavior.
func buildEngineScopes(fsys fs.FS, scanDir string, cfg config) (*engineScopes, map[string]string, error) {
	md := cfg.markdown.Build()
	pages := map[string]string{}
	units := make([]templateUnit, 0)

	err := fs.WalkDir(fsys, scanDir, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}

		if d.IsDir() {
			return nil
		}

		if ext, preprocessor, ok := matchExtension(p, cfg.exts); ok {
			data, err := fs.ReadFile(fsys, p)
			if err != nil {
				return fmt.Errorf("view: read %s: %w", p, err)
			}

			name := templateName(p, scanDir, ext)
			source := string(data)

			if preprocessor != nil {
				converted, ppErr := preprocessor(name, data)
				if ppErr != nil {
					return fmt.Errorf("view: preprocess %s: %w", p, ppErr)
				}

				if converted == "" {
					return nil
				}

				source = converted
			}

			units = append(units, templateUnit{
				name:   name,
				path:   p,
				dir:    templateDir(name),
				source: source,
			})

			return nil
		}

		ext, ok := markdownExtension(p)
		if !ok {
			return nil
		}

		data, err := fs.ReadFile(fsys, p)
		if err != nil {
			return fmt.Errorf("view: read %s: %w", p, err)
		}

		_, _, body, err := ParseFrontmatter(data)
		if err != nil {
			return fmt.Errorf("view: %s: %w", p, err)
		}

		html, _, _, err := renderMarkdownBody(md, p, body)
		if err != nil {
			return err
		}

		name := templateName(p, scanDir, ext)

		if cfg.markdownTemplates {
			units = append(units, templateUnit{
				name:   name,
				path:   p,
				dir:    templateDir(name),
				source: string(html),
			})

			return nil
		}

		pages[name] = string(html)

		return nil
	})
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, nil, err
	}

	sort.SliceStable(units, func(i, j int) bool {
		return units[i].path < units[j].path
	})

	scopes, err := resolveEngineScopes(units, pages, cfg)
	if err != nil {
		return nil, nil, err
	}

	return scopes, pages, nil
}

func templateDir(name string) string {
	dir := path.Dir(name)
	if dir == "." || dir == "/" {
		return ""
	}

	return dir
}

func resolveEngineScopes(units []templateUnit, pages map[string]string, cfg config) (*engineScopes, error) {
	nodes := map[string]*dirNode{}

	var ensure func(dir string) *dirNode

	ensure = func(dir string) *dirNode {
		if n, ok := nodes[dir]; ok {
			return n
		}

		n := &dirNode{
			dir:   dir,
			local: map[string]scopeEntry{},
		}

		if dir != "" {
			parentDir := templateDir(dir)
			n.parent = ensure(parentDir)
		}

		nodes[dir] = n

		return n
	}

	ensure("")

	if cfg.scopes != nil {
		for dir, entries := range cfg.scopes.dirs {
			n := ensure(dir)
			for name, entry := range entries {
				n.local[name] = entry
			}
		}
	}

	for _, unit := range units {
		ensure(unit.dir)
	}

	for name := range pages {
		ensure(templateDir(name))
	}

	ordered := make([]*dirNode, 0, len(nodes))
	for _, n := range nodes {
		ordered = append(ordered, n)
	}

	sort.Slice(ordered, func(i, j int) bool {
		di, dj := dirDepth(ordered[i].dir), dirDepth(ordered[j].dir)
		if di != dj {
			return di < dj
		}

		return ordered[i].dir < ordered[j].dir
	})

	var (
		branches []*scopeBranch
		rootBr   *scopeBranch
	)

	for _, n := range ordered {
		if n.dir == "" {
			effective := cloneEntries(n.local)

			// Bundle/option funcs are the root baseline and override a
			// same-named root scope func; child scopes still shadow them.
			for name, fn := range cfg.funcs {
				effective[name] = scopeEntry{kind: scopeFunc, source: "view funcs", fn: fn}
			}

			br := newScopeBranch(n.dir, nil, effective)
			n.branch = br
			rootBr = br
			branches = append(branches, br)

			continue
		}

		if len(n.local) == 0 {
			n.branch = n.parent.branch
			continue
		}

		effective := cloneEntries(n.parent.branch.effective)
		for name, entry := range n.local {
			effective[name] = entry
		}

		br := newScopeBranch(n.dir, n.parent.branch, effective)
		n.branch = br
		branches = append(branches, br)
	}

	unitsByBranch := map[*scopeBranch][]templateUnit{}

	for _, unit := range units {
		n := ensure(unit.dir)
		unitsByBranch[n.branch] = append(unitsByBranch[n.branch], unit)
	}

	owners := map[string]*scopeBranch{}

	for _, br := range branches {
		tmpl, err := newBranchTemplate(br.funcs)
		if err != nil {
			return nil, err
		}

		if br.parent != nil {
			for _, inherited := range br.parent.tmpl.Templates() {
				name := inherited.Name()
				if name == "" || inherited.Tree == nil {
					continue
				}

				if _, err := tmpl.AddParseTree(name, inherited.Tree.Copy()); err != nil {
					return nil, fmt.Errorf("view: inherit template %q into scope %q: %w", name, scopeDirLabel(br.dir), err)
				}
			}
		}

		for _, unit := range unitsByBranch[br] {
			if err := parseUnitIntoBranch(tmpl, br, unit, owners); err != nil {
				return nil, err
			}
		}

		br.tmpl = tmpl
	}

	if rootBr == nil {
		return nil, errors.New("view: engine has no root template scope")
	}

	return &engineScopes{
		root:   rootBr,
		dirs:   nodes,
		owners: owners,
	}, nil
}

func dirDepth(dir string) int {
	if dir == "" {
		return 0
	}

	return strings.Count(dir, "/") + 1
}

func cloneEntries(src map[string]scopeEntry) map[string]scopeEntry {
	dst := make(map[string]scopeEntry, len(src))
	maps.Copy(dst, src)

	return dst
}

func newScopeBranch(dir string, parent *scopeBranch, effective map[string]scopeEntry) *scopeBranch {
	funcs, data := splitScopeEntries(effective)

	return &scopeBranch{
		dir:       dir,
		parent:    parent,
		effective: effective,
		funcs:     funcs,
		data:      data,
	}
}

func splitScopeEntries(entries map[string]scopeEntry) (template.FuncMap, map[string]any) {
	var (
		funcs template.FuncMap
		data  map[string]any
	)

	for name, entry := range entries {
		if entry.kind == scopeFunc {
			if funcs == nil {
				funcs = template.FuncMap{}
			}

			funcs[name] = entry.fn

			continue
		}

		if data == nil {
			data = map[string]any{}
		}

		data[name] = entry.value
	}

	return funcs, data
}

func newBranchTemplate(funcs template.FuncMap) (tmpl *template.Template, err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			if e, ok := recovered.(error); ok {
				err = fmt.Errorf("view: invalid template func: %w", e)

				return
			}

			panic(recovered)
		}
	}()

	root := template.New("")
	if len(funcs) > 0 {
		root = root.Funcs(funcs)
	}

	return root, nil
}

func parseUnitIntoBranch(tmpl *template.Template, br *scopeBranch, unit templateUnit, owners map[string]*scopeBranch) error {
	tmp := template.New(unit.name)
	if len(br.funcs) > 0 {
		tmp = tmp.Funcs(br.funcs)
	}

	if _, err := tmp.Parse(unit.source); err != nil {
		return fmt.Errorf("view: parse %s: %w", unit.path, err)
	}

	for _, defined := range tmp.Templates() {
		name := defined.Name()
		if name == "" || defined.Tree == nil {
			continue
		}

		if _, err := tmpl.AddParseTree(name, defined.Tree); err != nil {
			return fmt.Errorf("view: parse %s: %w", unit.path, err)
		}

		owners[name] = br
	}

	return nil
}

// branchForName selects the template scope that owns name: a defined
// template's defining file scope when known, otherwise the scope of the
// directory path encoded in the name.
func (s *engineScopes) branchForName(name string) *scopeBranch {
	if s == nil {
		return nil
	}

	if br, ok := s.owners[name]; ok {
		return br
	}

	dir := templateDir(name)
	for {
		if n, ok := s.dirs[dir]; ok {
			return n.branch
		}

		if dir == "" {
			return s.root
		}

		dir = templateDir(dir)
	}
}

func mergeScopeData(defaults map[string]any, data any) any {
	if len(defaults) == 0 {
		return data
	}

	if data == nil {
		merged := make(map[string]any, len(defaults))
		maps.Copy(merged, defaults)

		return merged
	}

	src, ok := data.(map[string]any)
	if !ok {
		return data
	}

	merged := make(map[string]any, len(defaults)+len(src))
	maps.Copy(merged, defaults)
	maps.Copy(merged, src)

	return merged
}

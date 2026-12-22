package framework

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path"
	"slices"
	"sort"
	"strings"

	"github.com/jordanbrauer/hex/gen"
)

// OrphanStubs returns the slash-separated paths of direct <pkg>/lua/*.d.tl
// stubs under fsys that no catalogue entry Target claims, sorted by path.
//
// A stub is an orphan when its package declares the descriptor constructor
// `New`, or when no Go package owns the directory at all. A package that
// declares only a differently named module constructor — such as repl/lua's
// NewModule, whose stub ships outside the framework binding catalogue — owns
// its hand-installed stub and is skipped.
func OrphanStubs(fsys fs.FS, entries []gen.Entry) ([]string, error) {
	targets := make(map[string]struct{}, len(entries))
	for _, entry := range entries {
		if entry.Target != "" {
			targets[path.Clean(entry.Target)] = struct{}{}
		}
	}

	stubs, err := fs.Glob(fsys, "*/lua/*.d.tl")
	if err != nil {
		return nil, err
	}

	var orphans []string

	for _, stub := range stubs {
		if _, ok := targets[stub]; ok {
			continue
		}

		constructors, err := moduleConstructors(fsys, path.Dir(stub))
		if err != nil {
			return nil, err
		}

		if len(constructors) > 0 && !slices.Contains(constructors, "New") {
			continue
		}

		orphans = append(orphans, stub)
	}

	sort.Strings(orphans)

	return orphans, nil
}

// moduleConstructors returns the names of package-level functions in dir whose
// results include a pointer to a type named Module, skipping test files.
func moduleConstructors(fsys fs.FS, dir string) ([]string, error) {
	entries, err := fs.ReadDir(fsys, dir)
	if err != nil {
		return nil, err
	}

	var names []string

	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}

		source := path.Join(dir, name)

		src, err := fs.ReadFile(fsys, source)
		if err != nil {
			return nil, err
		}

		file, err := parser.ParseFile(token.NewFileSet(), source, src, 0)
		if err != nil {
			return nil, err
		}

		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Recv != nil || fn.Type.Results == nil {
				continue
			}

			for _, result := range fn.Type.Results.List {
				if isModulePointer(result.Type) {
					names = append(names, fn.Name.Name)

					break
				}
			}
		}
	}

	return names, nil
}

// isModulePointer reports whether expr is `*<alias>.Module`.
func isModulePointer(expr ast.Expr) bool {
	star, ok := expr.(*ast.StarExpr)
	if !ok {
		return false
	}

	sel, ok := star.X.(*ast.SelectorExpr)

	return ok && sel.Sel.Name == "Module"
}

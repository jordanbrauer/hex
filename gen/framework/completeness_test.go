package framework_test

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	gopherlua "github.com/yuin/gopher-lua"

	"github.com/jordanbrauer/hex/gen"
	"github.com/jordanbrauer/hex/gen/framework"
	"github.com/jordanbrauer/hex/lua"
)

// TestCatalog_coversEveryDescriptorBackedBindingPackage is the catalogue
// half of the completeness check: every top-level <pkg>/lua package that
// declares a descriptor constructor must have a framework catalogue entry, or
// `just lua` silently generates no stub for it. A missing entry is a
// repository-layout decision, so the failure names the package and the file
// to edit.
func TestCatalog_coversEveryDescriptorBackedBindingPackage(t *testing.T) {
	gaps, err := catalogueGaps(os.DirFS(filepath.Join("..", "..")), framework.Catalog())
	if err != nil {
		t.Fatalf("scan binding packages: %v", err)
	}

	for _, pkg := range gaps {
		t.Errorf("%s/lua declares a descriptor constructor but has no gen.Entry in gen/framework/catalog.go, so `just lua` generates no stub for it", pkg)
	}
}

// TestCatalog_rawFunctionsDeclareStubMetadata is the stub-metadata half of the
// completeness check: a raw function owns its Lua stack behaviour, so the
// generator can describe it only from explicit Params and Returns. A raw
// function with neither renders as an argument-less, return-less field —
// silently wrong rather than stale — so the catalogue refuses it.
func TestCatalog_rawFunctionsDeclareStubMetadata(t *testing.T) {
	entries := framework.Catalog()

	modules := make([]*lua.Module, len(entries))
	for i, entry := range entries {
		modules[i] = entry.Module()
	}

	for _, gap := range unannotatedRawFunctions(modules) {
		t.Errorf("%s is a raw function with no Params and no Returns; its generated stub cannot describe the function — declare its schema on the descriptor", gap)
	}
}

// TestOrphanStubs_namesStubsWithNoCatalogueTarget is the failure mode of the
// orphan-stub check: a descriptor-backed package's *.d.tl with no catalogue
// Target, and a stub left in a directory with no owning package, are both
// reported by path; a hand-installed module's stub stays out of scope.
func TestOrphanStubs_namesStubsWithNoCatalogueTarget(t *testing.T) {
	entries := []gen.Entry{
		{Module: func() *lua.Module { return lua.NewModule("alpha") }, Target: "alpha/lua/alpha.d.tl"},
	}

	got, err := framework.OrphanStubs(stubFixtures(t), entries)
	if err != nil {
		t.Fatalf("OrphanStubs: %v", err)
	}

	want := []string{"beta/lua/beta.d.tl", "ownerless/lua/ownerless.d.tl"}
	if !slices.Equal(got, want) {
		t.Errorf("OrphanStubs = %v, want %v", got, want)
	}
}

// TestOrphanStubs_isEmptyForTheExistingCatalogue is the clean case: every
// committed framework stub matches a catalogue Target, so the repo check
// passes and names no file.
func TestOrphanStubs_isEmptyForTheExistingCatalogue(t *testing.T) {
	got, err := framework.OrphanStubs(os.DirFS(filepath.Join("..", "..")), framework.Catalog())
	if err != nil {
		t.Fatalf("OrphanStubs: %v", err)
	}

	if len(got) != 0 {
		t.Errorf("OrphanStubs = %v, want none", got)
	}
}

// stubFixtures copies the stubs testdata tree to a temp dir, renaming each
// *.stub fixture to *.d.tl so the checked-in fixtures do not trip lua-check's
// repository-wide *.d.tl status scan before they are committed.
func stubFixtures(t *testing.T) fs.FS {
	t.Helper()

	src := filepath.Join("testdata", "stubs")
	root := t.TempDir()

	err := filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}

		rel, err := filepath.Rel(src, p)
		if err != nil {
			return err
		}

		if d.IsDir() {
			return os.MkdirAll(filepath.Join(root, rel), 0o750)
		}

		if strings.HasSuffix(rel, ".stub") {
			rel = strings.TrimSuffix(rel, ".stub") + ".d.tl"
		}

		data, err := os.ReadFile(p) //nolint:gosec // G304: p is under testdata
		if err != nil {
			return err
		}

		return os.WriteFile(filepath.Join(root, rel), data, 0o600) //nolint:gosec // G703: rel comes from the fixture tree under testdata
	})
	if err != nil {
		t.Fatalf("copy stub fixtures: %v", err)
	}

	return os.DirFS(root)
}

// TestDescriptorPackages_findsOnlyDescriptorConstructors proves the scan sees
// both constructor spellings the framework uses — an aliased *hexlua.Module and
// a plain *lua.Module — and ignores a package whose New builds something else,
// an unexported constructor, and a different exported constructor.
func TestDescriptorPackages_findsOnlyDescriptorConstructors(t *testing.T) {
	got, err := descriptorPackages(os.DirFS(filepath.Join("testdata", "repo")))
	if err != nil {
		t.Fatalf("descriptorPackages: %v", err)
	}

	want := []string{"alpha", "beta"}
	if !slices.Equal(got, want) {
		t.Errorf("descriptorPackages = %v, want %v", got, want)
	}
}

// TestCatalogueGaps_namesAPackageMissingFromTheCatalogue is the failure mode
// of the catalogue check: a descriptor-backed package with no catalogue entry
// is reported by name, deterministically.
func TestCatalogueGaps_namesAPackageMissingFromTheCatalogue(t *testing.T) {
	entries := []gen.Entry{
		{Module: func() *lua.Module { return lua.NewModule("alpha") }, Target: "alpha/lua/alpha.d.tl"},
	}

	gaps, err := catalogueGaps(os.DirFS(filepath.Join("testdata", "repo")), entries)
	if err != nil {
		t.Fatalf("catalogueGaps: %v", err)
	}

	if want := []string{"beta"}; !slices.Equal(gaps, want) {
		t.Errorf("catalogueGaps = %v, want %v", gaps, want)
	}
}

// TestCatalogueGaps_isEmptyForACompleteCatalogue is the clean case: when every
// descriptor-backed package is catalogued, the check reports nothing — and a
// package whose New is not a descriptor constructor does not count as missing.
func TestCatalogueGaps_isEmptyForACompleteCatalogue(t *testing.T) {
	entries := []gen.Entry{
		{Module: func() *lua.Module { return lua.NewModule("alpha") }, Target: "alpha/lua/alpha.d.tl"},
		{Module: func() *lua.Module { return lua.NewModule("beta") }, Target: "beta/lua/beta.d.tl"},
	}

	gaps, err := catalogueGaps(os.DirFS(filepath.Join("testdata", "repo")), entries)
	if err != nil {
		t.Fatalf("catalogueGaps: %v", err)
	}

	if len(gaps) != 0 {
		t.Errorf("catalogueGaps = %v, want none", gaps)
	}
}

// TestUnannotatedRawFunctions_namesARawFunctionWithoutMetadata is the failure
// mode of the stub-metadata check: a raw function with neither Params nor
// Returns is reported as "<module>.<function>", so the failure names the
// package and the function to annotate.
func TestUnannotatedRawFunctions_namesARawFunctionWithoutMetadata(t *testing.T) {
	module := lua.NewModule("probe").
		Func("noise", nil, lua.Raw(func(*gopherlua.LState) int { return 0 }))

	got := unannotatedRawFunctions([]*lua.Module{module})

	if want := []string{"probe.noise"}; !slices.Equal(got, want) {
		t.Errorf("unannotatedRawFunctions = %v, want %v", got, want)
	}
}

// TestUnannotatedRawFunctions_acceptsTypedAndAnnotatedFunctions is the clean
// case: a typed handler needs no metadata (its signature is not generated from
// the stack), and a raw function that declares either Params or Returns is
// describable.
func TestUnannotatedRawFunctions_acceptsTypedAndAnnotatedFunctions(t *testing.T) {
	module := lua.NewModule("probe").
		Func("typed", noopHandler).
		Func("with_params", nil,
			lua.Raw(func(*gopherlua.LState) int { return 0 }),
			lua.Params(lua.Required("callback", "function(tx: probe): any")),
		).
		Func("with_returns", nil,
			lua.Raw(func(*gopherlua.LState) int { return 0 }),
			lua.Returns("any", "string"),
		)

	if gaps := unannotatedRawFunctions([]*lua.Module{module}); len(gaps) != 0 {
		t.Errorf("unannotatedRawFunctions = %v, want none", gaps)
	}
}

// noopHandler is a valid typed handler for descriptors that only exercise the
// catalogue-completeness check.
func noopHandler(*lua.Call) (lua.Value, error) { return nil, nil }

// catalogueGaps returns the module names of the descriptor-backed binding
// packages under fsys that entries omits, sorted by package name. It is the
// check the repository test runs and the shape the failure-mode tests assert
// on: one name per missing catalogue entry.
func catalogueGaps(fsys fs.FS, entries []gen.Entry) ([]string, error) {
	packages, err := descriptorPackages(fsys)
	if err != nil {
		return nil, err
	}

	catalogued := make(map[string]struct{}, len(entries))

	for _, entry := range entries {
		if entry.Module == nil {
			return nil, fmt.Errorf("catalogue entry %q has no module constructor", entry.Target)
		}

		catalogued[entry.Module().Name] = struct{}{}
	}

	var gaps []string

	for _, pkg := range packages {
		if _, ok := catalogued[pkg]; !ok {
			gaps = append(gaps, pkg)
		}
	}

	return gaps, nil
}

// unannotatedRawFunctions returns "<module>.<function>" for every raw function
// whose descriptor carries neither Params nor Returns: those are the functions
// the generator cannot describe, because a raw handler's signature is not
// derivable from the Lua stack.
func unannotatedRawFunctions(modules []*lua.Module) []string {
	var gaps []string

	for _, module := range modules {
		for _, fn := range module.Functions() {
			if fn.IsRaw() && len(fn.Params) == 0 && len(fn.Returns) == 0 {
				gaps = append(gaps, module.Name+"."+fn.Name)
			}
		}
	}

	return gaps
}

// descriptorPackages returns the module names of the top-level <pkg>/lua
// packages under fsys that declare a descriptor constructor, in directory
// order.
//
// The framework's binding layout is one package per module at <pkg>/lua, and a
// descriptor-backed package declares `func New(...) *<alias>.Module`. Every
// framework binding aliases its hex/lua import as hexlua today, but the scan
// also accepts an unaliased *lua.Module, so the alias is not part of the
// contract. The module's require name is assumed to equal the package
// directory, which holds for every framework binding today; the catalogue's
// Target still pins the committed stub path, so a package that ever diverges in
// name needs its entry's Target (and this assumption) revisited.
//
// A package-level New whose result is not a pointer to a type named Module is a
// constructor for something else, not a descriptor constructor. Test files are
// skipped: a helper in a _test.go file is not part of the package's API.
func descriptorPackages(fsys fs.FS) ([]string, error) {
	dirs, err := fs.Glob(fsys, "*/lua")
	if err != nil {
		return nil, err
	}

	names := make([]string, 0, len(dirs))

	for _, dir := range dirs {
		info, err := fs.Stat(fsys, dir)
		if err != nil {
			return nil, err
		}

		if !info.IsDir() {
			continue
		}

		ok, err := declaresDescriptorConstructor(fsys, dir)
		if err != nil {
			return nil, err
		}

		if ok {
			names = append(names, path.Base(path.Dir(dir)))
		}
	}

	return names, nil
}

// declaresDescriptorConstructor reports whether dir holds a Go file that
// declares `func New(...) *<alias>.Module`, the shape every descriptor-backed
// binding package exposes so a catalogue can construct it with zero bindings.
func declaresDescriptorConstructor(fsys fs.FS, dir string) (bool, error) {
	entries, err := fs.ReadDir(fsys, dir)
	if err != nil {
		return false, err
	}

	for _, entry := range entries {
		name := entry.Name()

		if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}

		source := path.Join(dir, name)

		src, err := fs.ReadFile(fsys, source)
		if err != nil {
			return false, err
		}

		file, err := parser.ParseFile(token.NewFileSet(), source, src, 0)
		if err != nil {
			return false, fmt.Errorf("parse %s: %w", source, err)
		}

		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Recv != nil || fn.Name.Name != "New" || fn.Type.Results == nil {
				continue
			}

			for _, result := range fn.Type.Results.List {
				if isModulePointer(result.Type) {
					return true, nil
				}
			}
		}
	}

	return false, nil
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

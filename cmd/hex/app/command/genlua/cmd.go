// Package genlua implements the hidden `hex gen-lua` command. It renders
// each Lua module descriptor in the catalog to its package's Teal type stub
// (<pkg>/lua/<module>.d.tl), so the descriptor is the single source of
// truth for runtime registration, Teal typing, and the hex(3) manpage.
//
// Each generated record repeats the descriptor metadata as comments — the
// function's markdown doc as `---` prose, then `---@param`/`---@vararg`/
// `---@return` LuaDoc tags. Those tags are documentation only: the Teal
// compiler ignores comments and genman skips them, so the stub's type surface
// is still the record field signatures.
//
// The generated stubs are committed; `just lua-check` regenerates them and
// fails on drift, the same way man-check guards docs/man.
package genlua

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"

	ailua "github.com/jordanbrauer/hex/ai/lua"
	cachelua "github.com/jordanbrauer/hex/cache/lua"
	configlua "github.com/jordanbrauer/hex/config/lua"
	dblua "github.com/jordanbrauer/hex/db/lua"
	disklua "github.com/jordanbrauer/hex/disk/lua"
	envlua "github.com/jordanbrauer/hex/env/lua"
	eventslua "github.com/jordanbrauer/hex/events/lua"
	i18nlua "github.com/jordanbrauer/hex/i18n/lua"
	loglua "github.com/jordanbrauer/hex/log/lua"
	"github.com/jordanbrauer/hex/lua"
	policylua "github.com/jordanbrauer/hex/policy/lua"
	queuelua "github.com/jordanbrauer/hex/queue/lua"
	searchlua "github.com/jordanbrauer/hex/search/lua"
	sitelua "github.com/jordanbrauer/hex/site/lua"
)

// catalog lists every Lua module whose Teal stub is generated from its
// descriptor. It is deliberately explicit and reviewable: adding a
// constructor here opts that module into generation and the lua-check drift
// gate.
//
// Each constructor is called with zero bindings. A descriptor must build its
// full module tree without dereferencing a backend (decision-18), so that is
// safe — and it means generation never needs a live database, cache, or
// application.
var catalog = []func() *lua.Module{
	func() *lua.Module { return ailua.New(ailua.Bindings{}) },
	func() *lua.Module { return cachelua.New(cachelua.Bindings{}) },
	func() *lua.Module { return configlua.New(configlua.Bindings{}) },
	func() *lua.Module { return dblua.New(dblua.Bindings{}) },
	func() *lua.Module { return disklua.New(disklua.Bindings{}) },
	func() *lua.Module { return envlua.New(envlua.Bindings{}) },
	func() *lua.Module { return eventslua.New(eventslua.Bindings{}) },
	func() *lua.Module { return i18nlua.New(i18nlua.Bindings{}) },
	func() *lua.Module { return loglua.New(loglua.Bindings{}) },
	func() *lua.Module { return policylua.New(policylua.Bindings{}) },
	func() *lua.Module { return queuelua.New(queuelua.Bindings{}) },
	func() *lua.Module { return searchlua.New(searchlua.Bindings{}) },
	func() *lua.Module { return sitelua.New(sitelua.Bindings{}) },
}

// New builds the hidden `hex gen-lua` command. It writes one Teal stub per
// cataloged module, relative to the repository root, so `just lua` and the
// lua-check drift gate run exactly the same code.
func New() *cobra.Command {
	var outDir string

	cmd := &cobra.Command{
		Use:    "gen-lua",
		Short:  "Regenerate Lua Teal type stubs from module descriptors (internal)",
		Hidden: true,
		Args:   cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			root := outDir
			if root == "" {
				root = "."
			}

			for _, newModule := range catalog {
				if err := writeStub(cmd, root, newModule()); err != nil {
					return err
				}
			}

			return nil
		},
	}

	cmd.Flags().StringVar(&outDir, "out", "", "root directory for generated stubs (default the current directory)")

	return cmd
}

// writeStub renders module and writes it to <root>/<module>/lua/<module>.d.tl.
// A module's package directory is its name, matching every binding package
// today (cache, db, queue, …); a module whose directory ever diverges gets a
// target on its catalog entry instead of a special case here.
func writeStub(cmd *cobra.Command, root string, module *lua.Module) error {
	source, err := Render(module)
	if err != nil {
		return err
	}

	target := filepath.Join(root, module.Name, "lua", module.Name+".d.tl")

	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil { //nolint:gosec // G301: generated Teal stubs are non-sensitive; 0755 is intended
		return fmt.Errorf("mkdir %s: %w", filepath.Dir(target), err)
	}

	if err := os.WriteFile(target, []byte(source), 0o644); err != nil { //nolint:gosec // G306: generated Teal stubs are non-sensitive; 0644 is intended
		return fmt.Errorf("write %s: %w", target, err)
	}

	_, _ = fmt.Fprintln(cmd.OutOrStdout(), "→", target)

	return nil
}

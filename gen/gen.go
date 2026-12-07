// Package gen renders hex's generated artifacts and mounts the commands that
// regenerate them. It is the reusable half of what used to be two CLI-only
// generators: `gen man` walks a Cobra command tree into manpage markdown and
// `gen lua` renders Lua module descriptors into Teal type stubs, and both take
// explicit inputs — a root command, a catalogue, intro/footer markdown, and an
// output directory — so a consumer app can generate its own reference pages
// and stubs without touching the framework's paths.
//
// The framework's own catalogue lives in hex/gen/framework. It is a separate
// package so importing hex/gen does not pull in every Lua binding; an
// application builds a []Entry from the framework entries it uses plus its
// own, and mounts New(Options{...}).
//
// Generated Teal stubs are committed artifacts: the `lua` command is a
// regenerate-and-diff gate (`just lua-check` in the hex repo), the same way the
// `man` command backs `just man-check`. hex(3) renders from the same
// descriptors, so a stale stub and a stale manpage cannot drift apart.
package gen

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"github.com/jordanbrauer/hex/lua"
)

// Text lazily supplies a hand-authored markdown block, such as an embedded
// intro or footer template. It is a function so a command can be constructed
// without doing I/O while a missing or unreadable template still fails the
// command that needs it, rather than panicking at startup.
type Text func() ([]byte, error)

// Entry is one Lua module in a generation catalogue: the constructor that
// builds its descriptor and the file its Teal stub is written to.
//
// Module is called with zero bindings, so it must build the full descriptor
// without dereferencing a backend (ADR-0026) — that is what lets generation run
// without a live database, cache, or application. Target is a slash-separated
// path relative to the command's output root, e.g. "cache/lua/cache.d.tl"; it
// is explicit rather than derived from the module name so a package whose
// directory diverges from its require name can still be catalogued.
type Entry struct {
	// Module constructs the entry's descriptor, with zero bindings.
	Module func() *lua.Module

	// Target is the stub's path relative to the output root.
	Target string
}

// describe builds the entry's descriptor, reporting an incomplete entry
// instead of panicking.
func (e Entry) describe() (*lua.Module, error) {
	if e.Module == nil {
		return nil, errors.New("entry has no module constructor")
	}

	module := e.Module()
	if module == nil {
		return nil, errors.New("module constructor returned nil")
	}

	return module, nil
}

// target resolves the entry's stub path under root, refusing absolute paths
// and paths that would escape it.
func (e Entry) target(root string) (string, error) {
	if e.Target == "" {
		return "", errors.New("entry has no stub target")
	}

	if filepath.IsAbs(e.Target) {
		return "", fmt.Errorf("stub target %q must be relative to the output root", e.Target)
	}

	clean := filepath.Clean(e.Target)
	if clean == "." || clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("stub target %q escapes the output root", e.Target)
	}

	return filepath.Join(root, clean), nil
}

// ManOptions configures the `man` command: the command-reference page generated
// from a Cobra tree, plus the optional companion Lua API page.
type ManOptions struct {
	// Name is the page base name. Pages are written as <name>.<section>.md,
	// so "hex" with sections 1 and 3 yields hex.1.md and hex.3.md. An empty
	// name falls back to the root command's name.
	Name string

	// Section is the manpage section of the command-reference page; zero
	// means 1. The intro markdown owns the page's pandoc front matter, so
	// this selects the file name only.
	Section int

	// Intro is the hand-authored markdown preamble for the command
	// reference — pandoc front matter plus NAME/SYNOPSIS/DESCRIPTION prose.
	Intro Text

	// Footer is optional markdown appended after the generated command
	// sections, such as a SEE ALSO block.
	Footer Text

	// Lua configures the companion Lua API page rendered from the same
	// catalogue as the `lua` command. A nil value omits that page.
	Lua *LuaManOptions

	// OutDir is the default output directory; empty means the current
	// directory. The --out flag overrides it.
	OutDir string
}

// LuaManOptions configures the companion Lua API manpage: its section and its
// hand-authored intro and footer markdown. Modules come from Options.Lua, so
// both subcommands describe the same catalogue.
type LuaManOptions struct {
	// Section is the manpage section of the Lua API page; zero means 3.
	Section int

	// Intro is the hand-authored markdown preamble.
	Intro Text

	// Footer is optional markdown appended after the generated module
	// sections, such as ENVIRONMENT and SEE ALSO blocks.
	Footer Text
}

// LuaOptions configures the `lua` command: the catalogue of Lua modules whose
// Teal stubs are generated and the output root their targets are relative to.
type LuaOptions struct {
	// Entries is the catalogue. Order does not matter for the generated
	// stubs, and the Lua manpage sorts by module name.
	Entries []Entry

	// OutDir is the default output root; empty means the current
	// directory. The --out flag overrides it.
	OutDir string
}

// Options bundles the configuration for the `gen` command group.
type Options struct {
	// Hidden hides the group and its subcommands from help output and from
	// generated manpages. The hex CLI mounts the group hidden; a consumer
	// app mounts it visible with its own catalogue.
	Hidden bool

	// Root is the assembled top-level command the `man` command walks. It
	// is required by that command and ignored by `lua`.
	Root *cobra.Command

	// Man configures the `man` subcommand.
	Man ManOptions

	// Lua configures the `lua` subcommand and supplies the catalogue the
	// Lua API manpage renders.
	Lua LuaOptions
}

// New builds the `gen` command group with its `man` and `lua` subcommands. Both
// take their inputs from o — no repository layout, working-directory glob, or
// page name is assumed — so the same constructor serves the hex CLI and a
// consumer app.
func New(o Options) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "gen",
		Short: "Regenerate generated sources (internal)",
		Long: "Regenerate sources derived from code: the manpage markdown reference\n" +
			"and the Lua Teal type stubs. Both are committed artifacts guarded by\n" +
			"regenerate-and-diff checks.",
		Hidden: o.Hidden,
		Args:   cobra.NoArgs,
	}

	cmd.AddCommand(newManCommand(o), newLuaCommand(o))

	return cmd
}

// newManCommand builds the `man` subcommand: it renders the command reference
// from o.Root and, when configured, the Lua API page from o.Lua.Entries.
func newManCommand(o Options) *cobra.Command {
	var outDir string

	cmd := &cobra.Command{
		Use:    "man",
		Short:  "Regenerate manpage markdown sources (internal)",
		Hidden: o.Hidden,
		Args:   cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			name := o.Man.Name
			if name == "" && o.Root != nil {
				name = o.Root.Name()
			}

			if name == "" {
				return errors.New("gen man: no page name; set ManOptions.Name or pass a root command")
			}

			out := resolveDir(outDir)

			page, err := RenderManpage(o.Root, o.Man.Intro, o.Man.Footer)
			if err != nil {
				return err
			}

			if err := writePage(cmd, filepath.Join(out, pageFilename(name, o.Man.Section, 1)), page); err != nil {
				return err
			}

			if o.Man.Lua == nil {
				return nil
			}

			luaPage, err := RenderLuaManpage(o.Lua.Entries, o.Man.Lua.Intro, o.Man.Lua.Footer)
			if err != nil {
				return err
			}

			return writePage(cmd, filepath.Join(out, pageFilename(name, o.Man.Lua.Section, 3)), luaPage)
		},
	}

	cmd.Flags().StringVar(&outDir, "out", o.Man.OutDir, "output directory for generated markdown (default the current directory)")

	return cmd
}

// newLuaCommand builds the `lua` subcommand: it writes one Teal stub per
// catalogued module below the output root, at the entry's target path.
func newLuaCommand(o Options) *cobra.Command {
	var outDir string

	cmd := &cobra.Command{
		Use:    "lua",
		Short:  "Regenerate Lua Teal type stubs from module descriptors (internal)",
		Hidden: o.Hidden,
		Args:   cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			root := resolveDir(outDir)

			for i, entry := range o.Lua.Entries {
				module, err := entry.describe()
				if err != nil {
					return fmt.Errorf("gen lua: catalogue entry %d: %w", i+1, err)
				}

				target, err := entry.target(root)
				if err != nil {
					return fmt.Errorf("gen lua: catalogue entry %d (%s): %w", i+1, module.Name, err)
				}

				source, err := RenderStub(module)
				if err != nil {
					return err
				}

				if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil { //nolint:gosec // G301: generated Teal stubs are non-sensitive; 0755 is intended
					return fmt.Errorf("mkdir %s: %w", filepath.Dir(target), err)
				}

				if err := os.WriteFile(target, []byte(source), 0o644); err != nil { //nolint:gosec // G306: generated Teal stubs are non-sensitive; 0644 is intended
					return fmt.Errorf("write %s: %w", target, err)
				}

				_, _ = fmt.Fprintln(cmd.OutOrStdout(), "→", target)
			}

			return nil
		},
	}

	cmd.Flags().StringVar(&outDir, "out", o.Lua.OutDir, "root directory for generated stubs (default the current directory)")

	return cmd
}

// resolveDir returns dir, or the current directory when dir is empty.
func resolveDir(dir string) string {
	if dir == "" {
		return "."
	}

	return dir
}

// pageFilename returns the manpage markdown file name for a page: name plus
// its section, e.g. "hex.1.md".
func pageFilename(name string, section, fallback int) string {
	if section == 0 {
		section = fallback
	}

	return fmt.Sprintf("%s.%d.md", name, section)
}

// writePage writes one generated manpage and reports its path.
func writePage(cmd *cobra.Command, target, content string) error {
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil { //nolint:gosec // G301: generated manpage markdown is non-sensitive; 0755 is intended
		return fmt.Errorf("mkdir %s: %w", filepath.Dir(target), err)
	}

	if err := os.WriteFile(target, []byte(content), 0o644); err != nil { //nolint:gosec // G306: generated manpage markdown is non-sensitive; 0644 is intended
		return fmt.Errorf("write %s: %w", target, err)
	}

	_, _ = fmt.Fprintln(cmd.OutOrStdout(), "→", target)

	return nil
}

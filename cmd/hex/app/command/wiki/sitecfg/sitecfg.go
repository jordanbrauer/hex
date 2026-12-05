// Package sitecfg holds the config generation shared by `hex wiki serve` and
// `hex wiki build`: section discovery from a content tree, the generated
// wiki/server TOML namespaces, and display-name humanization.
package sitecfg

import (
	"fmt"
	"io/fs"
	"strings"

	"github.com/jordanbrauer/hex/wiki"
)

// DiscoverSections derives sections from a content tree's first-level
// directories. Files at the root belong to no section.
func DiscoverSections(source fs.FS) ([]wiki.Section, error) {
	entries, err := fs.ReadDir(source, ".")
	if err != nil {
		return nil, err
	}

	var sections []wiki.Section

	for _, e := range entries {
		if !e.IsDir() || strings.HasPrefix(e.Name(), ".") || strings.HasPrefix(e.Name(), "_") {
			continue
		}

		sections = append(sections, wiki.Section{
			Name:   e.Name(),
			Prefix: "/" + e.Name() + "/",
			Title:  Humanize(e.Name()),
		})
	}

	return sections, nil
}

// SiteConfig renders the generated wiki config namespace.
func SiteConfig(title string, dev bool, sections []wiki.Section) string {
	var b strings.Builder

	b.WriteString("[site]\n")
	fmt.Fprintf(&b, "title = %s\n", TomlString(title))
	b.WriteString("description = \"\"\n\n")
	b.WriteString("[theme]\n")
	fmt.Fprintf(&b, "dev = %t\n", dev)

	for _, s := range sections {
		b.WriteString("\n[[sections]]\n")
		fmt.Fprintf(&b, "name = %s\n", TomlString(s.Name))
		fmt.Fprintf(&b, "prefix = %s\n", TomlString(s.Prefix))
		fmt.Fprintf(&b, "title = %s\n", TomlString(s.Title))
	}

	return b.String()
}

// ServerConfig renders the generated server config namespace.
func ServerConfig(addr string) string {
	return fmt.Sprintf("address = %s\n", TomlString(addr))
}

// TomlString quotes a TOML basic string, stripping characters that would
// need escapes the generator does not emit.
func TomlString(s string) string {
	s = strings.Map(func(r rune) rune {
		if r == '"' || r == '\n' || r == '\r' || r == '\\' || r == '\t' {
			return -1
		}

		return r
	}, s)

	return `"` + s + `"`
}

// acronyms keep their casing when a directory name is humanized, so hex's
// own docs tree reads "ADR", "MCP", and "CLI" rather than "Adr", "Mcp".
var acronyms = map[string]string{
	"adr": "ADR", "api": "API", "cli": "CLI", "http": "HTTP", "id": "ID",
	"json": "JSON", "lua": "Lua", "mcp": "MCP", "sql": "SQL", "tui": "TUI",
	"ui": "UI", "url": "URL", "yml": "YAML", "yaml": "YAML", "toml": "TOML",
}

// Humanize turns a path segment into a display label.
func Humanize(s string) string {
	s = strings.NewReplacer("-", " ", "_", " ").Replace(strings.TrimSpace(s))

	if s == "" {
		return s
	}

	if a, ok := acronyms[strings.ToLower(s)]; ok {
		return a
	}

	r := []rune(s)
	r[0] = []rune(strings.ToUpper(string(r[0])))[0]

	return string(r)
}

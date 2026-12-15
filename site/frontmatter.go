package site

import (
	"fmt"
	"strings"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/jordanbrauer/hex/view"
)

// rawFrontmatter is the YAML decode target. Unknown keys fall into Extra.
type rawFrontmatter struct {
	Title         string         `yaml:"title"`
	Summary       string         `yaml:"summary"`
	Aliases       []string       `yaml:"aliases"`
	RedirectFrom  []string       `yaml:"redirect_from"`
	Tags          []string       `yaml:"tags"`
	Owner         string         `yaml:"owner"`
	VerifiedUntil string         `yaml:"verified_until"`
	Infobox       yaml.Node      `yaml:"infobox"`
	Extra         map[string]any `yaml:",inline"`
}

// decodeFrontmatter decodes a view page's raw frontmatter bytes into a typed
// site.Frontmatter. The ordered Infobox survives because the raw bytes are
// decoded into a yaml.Node rather than a map.
func decodeFrontmatter(p view.Page) (Frontmatter, error) {
	var rf rawFrontmatter

	if len(p.Frontmatter) > 0 {
		if err := yaml.Unmarshal(p.Frontmatter, &rf); err != nil {
			return Frontmatter{}, fmt.Errorf("frontmatter: %w", err)
		}
	}

	out := Frontmatter{
		Title:        strings.TrimSpace(rf.Title),
		Summary:      strings.TrimSpace(rf.Summary),
		Aliases:      rf.Aliases,
		RedirectFrom: rf.RedirectFrom,
		Tags:         rf.Tags,
		Owner:        strings.TrimSpace(rf.Owner),
		Extra:        rf.Extra,
	}

	if s := strings.TrimSpace(rf.VerifiedUntil); s != "" {
		if t, err := time.Parse("2006-01-02", s); err == nil {
			out.VerifiedUntil = t.UTC()
		}
	}

	out.Infobox = infoboxRows(&rf.Infobox)

	return out, nil
}

// infoboxRows converts an ordered YAML mapping into ordered KV rows.
func infoboxRows(n *yaml.Node) []KV {
	if n == nil || n.Kind != yaml.MappingNode {
		return nil
	}

	rows := make([]KV, 0, len(n.Content)/2)

	for i := 0; i+1 < len(n.Content); i += 2 {
		var v any
		_ = n.Content[i+1].Decode(&v)

		rows = append(rows, KV{Key: n.Content[i].Value, Value: v})
	}

	return rows
}

// humanize turns a slug tail or key into a readable label.
func humanize(s string) string {
	s = strings.NewReplacer("-", " ", "_", " ").Replace(strings.TrimSpace(s))
	s = strings.TrimSpace(s)

	if s == "" {
		return s
	}

	r := []rune(s)
	r[0] = []rune(strings.ToUpper(string(r[0])))[0]

	return string(r)
}

// kvString renders a frontmatter value as inline markdown source.
func kvString(v any) string {
	switch t := v.(type) {
	case nil:
		return ""
	case string:
		return t
	case []any:
		parts := make([]string, len(t))
		for i, e := range t {
			parts[i] = kvString(e)
		}

		return strings.Join(parts, ", ")
	default:
		return fmt.Sprint(t)
	}
}

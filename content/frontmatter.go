package content

import (
	"bytes"
	"fmt"

	"gopkg.in/yaml.v3"
)

var fence = []byte("---")

// splitFrontmatter separates a leading YAML frontmatter block from the
// markdown body. It returns the parsed metadata, the raw YAML bytes, and
// the body. Files without a fence yield empty metadata and the source
// unchanged; an opened fence that never closes is an error.
func splitFrontmatter(src []byte) (map[string]any, []byte, []byte, error) {
	s := bytes.TrimLeft(src, "\r\n")
	if !bytes.HasPrefix(s, fence) {
		return map[string]any{}, nil, src, nil
	}

	rest := s[len(fence):]

	// The opening fence must end its line: "---\n" (allow trailing
	// spaces/CR). "---x" is body text, not frontmatter.
	nl := bytes.IndexByte(rest, '\n')
	if nl < 0 || len(bytes.TrimRight(rest[:nl], " \r")) != 0 {
		return map[string]any{}, nil, src, nil
	}

	rest = rest[nl+1:]

	end := bytes.Index(rest, append([]byte("\n"), fence...))
	if end < 0 {
		return nil, nil, nil, fmt.Errorf("unterminated frontmatter fence")
	}

	raw := rest[:end]
	body := rest[end+len(fence)+1:]

	// Skip the remainder of the closing fence line (---\n).
	if i := bytes.IndexByte(body, '\n'); i >= 0 && len(bytes.TrimRight(body[:i], "- \r")) == 0 {
		body = body[i+1:]
	}

	meta := map[string]any{}
	if err := yaml.Unmarshal(raw, &meta); err != nil {
		return nil, nil, nil, fmt.Errorf("frontmatter: %w", err)
	}

	return meta, raw, body, nil
}

// Unmarshal decodes a page's raw frontmatter into v, giving callers
// typed (and, via yaml.Node targets, order-preserving) access without
// content knowing their schema:
//
//	var fm struct {
//	    Title string   `yaml:"title"`
//	    Tags  []string `yaml:"tags"`
//	}
//	if err := content.Unmarshal(page, &fm); err != nil { … }
//
// Pages without frontmatter unmarshal to v's zero value.
func Unmarshal[T any](p Page, v *T) error {
	if len(p.Frontmatter) == 0 {
		return nil
	}

	if err := yaml.Unmarshal(p.Frontmatter, v); err != nil {
		return fmt.Errorf("content: unmarshal frontmatter of %s: %w", p.Path, err)
	}

	return nil
}

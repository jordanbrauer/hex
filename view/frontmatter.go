package view

import (
	"bytes"
	"errors"
	"fmt"

	"gopkg.in/yaml.v3"
)

var frontmatterFence = []byte("---")

// ParseFrontmatter splits an optional leading YAML frontmatter block from a
// page source. It returns the parsed untyped metadata, the raw YAML bytes, and
// the post-frontmatter body.
//
// Frontmatter is optional. When present it is a YAML mapping delimited by a
// --- opening fence at the first non-blank line and a --- closing fence on its
// own line. A file with no frontmatter yields an empty metadata map, nil raw
// bytes, and the source unchanged. An unterminated fence, invalid YAML, or a
// non-mapping root is an error.
func ParseFrontmatter(src []byte) (map[string]any, []byte, []byte, error) {
	pos := 0

	for pos < len(src) {
		line, next := nextLine(src, pos)

		if len(bytes.TrimSpace(line)) > 0 {
			if !isFrontmatterFence(line) {
				return map[string]any{}, nil, src, nil
			}

			return parseFencedFrontmatter(src, next)
		}

		pos = next
	}

	return map[string]any{}, nil, src, nil
}

// parseFencedFrontmatter parses the lines after an opening fence at rawStart.
func parseFencedFrontmatter(src []byte, rawStart int) (map[string]any, []byte, []byte, error) {
	pos := rawStart

	for pos < len(src) {
		line, next := nextLine(src, pos)

		if isFrontmatterFence(line) {
			rawEnd := pos
			if rawEnd > rawStart && src[rawEnd-1] == '\n' {
				rawEnd--
				if rawEnd > rawStart && src[rawEnd-1] == '\r' {
					rawEnd--
				}
			}

			raw := src[rawStart:rawEnd]
			body := src[next:]

			meta, err := decodeFrontmatterMapping(raw)
			if err != nil {
				return nil, nil, nil, err
			}

			return meta, raw, body, nil
		}

		pos = next
	}

	return nil, nil, nil, errors.New("unterminated frontmatter fence")
}

// decodeFrontmatterMapping strictly parses raw YAML and requires a mapping
// root. Empty or comment-only frontmatter yields an empty map. Unknown keys
// stay in the map untouched.
func decodeFrontmatterMapping(raw []byte) (map[string]any, error) {
	var node yaml.Node

	if err := yaml.Unmarshal(raw, &node); err != nil {
		return nil, fmt.Errorf("frontmatter: %w", err)
	}

	if len(node.Content) == 0 {
		return map[string]any{}, nil
	}

	root := node.Content[0]
	if root.Kind != yaml.MappingNode {
		return nil, fmt.Errorf("frontmatter: expected a YAML mapping, got %s", yamlKindName(root.Kind))
	}

	meta := map[string]any{}
	if err := root.Decode(&meta); err != nil {
		return nil, fmt.Errorf("frontmatter: %w", err)
	}

	if meta == nil {
		meta = map[string]any{}
	}

	return meta, nil
}

// yamlKindName names a YAML node kind for frontmatter shape errors.
func yamlKindName(kind yaml.Kind) string {
	switch kind {
	case yaml.DocumentNode:
		return "document"
	case yaml.SequenceNode:
		return "sequence"
	case yaml.MappingNode:
		return "mapping"
	case yaml.ScalarNode:
		return "scalar"
	case yaml.AliasNode:
		return "alias"
	default:
		return "empty document"
	}
}

// nextLine returns the line starting at pos (without its trailing newline) and
// the offset of the following line. The final line without a newline returns
// len(src) as next.
func nextLine(src []byte, pos int) ([]byte, int) {
	nl := bytes.IndexByte(src[pos:], '\n')
	if nl < 0 {
		return src[pos:], len(src)
	}

	return src[pos : pos+nl], pos + nl + 1
}

// isFrontmatterFence reports whether line is a --- fence on its own line,
// allowing trailing spaces, tabs, or a CR from CRLF line endings.
func isFrontmatterFence(line []byte) bool {
	return bytes.Equal(bytes.TrimRight(line, " \t\r"), frontmatterFence)
}

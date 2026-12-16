// Package str provides stateless string utilities: identifier casing, slugs,
// truncation, and English singular/plural forms.
//
// Like other hex utility packages, str has no provider, container binding,
// configuration, or mutable package state. Its English inflection helpers use
// github.com/jinzhu/inflection and are intended for code-level names and
// English fallbacks; user-facing translations belong in hex/i18n.
package str

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/jinzhu/inflection"
)

// PascalCase converts an identifier to UpperCamelCase: "user-account" and
// "user_account" both become "UserAccount". Acronyms are normalized to title
// case ("HTTPServer" becomes "HttpServer").
func PascalCase(s string) string {
	if s == "" {
		return s
	}

	fields := splitIdentifier(s)
	for i, field := range fields {
		fields[i] = strings.ToUpper(field[:1]) + strings.ToLower(field[1:])
	}

	return strings.Join(fields, "")
}

// CamelCase converts an identifier to lowerCamelCase: "user-account" becomes
// "userAccount".
func CamelCase(s string) string {
	if s == "" {
		return s
	}

	p := PascalCase(s)

	return strings.ToLower(p[:1]) + p[1:]
}

// SnakeCase converts an identifier to lower_snake_case: "userAccount" and
// "user-account" both become "user_account".
func SnakeCase(s string) string {
	words := splitIdentifier(s)
	for i, word := range words {
		words[i] = strings.ToLower(word)
	}

	return strings.Join(words, "_")
}

// KebabCase converts an identifier to kebab-case: "userAccount" becomes
// "user-account".
func KebabCase(s string) string {
	words := splitIdentifier(s)
	for i, word := range words {
		words[i] = strings.ToLower(word)
	}

	return strings.Join(words, "-")
}

// TitleCase converts an identifier to space-separated Title Case words:
// "user-account" becomes "User Account". Existing word casing after the first
// rune is preserved.
func TitleCase(s string) string {
	words := strings.FieldsFunc(s, func(r rune) bool {
		return r == '-' || r == '_' || r == '.' || r == ' '
	})

	for i, word := range words {
		r, size := utf8.DecodeRuneInString(word)
		words[i] = string(unicode.ToUpper(r)) + word[size:]
	}

	return strings.Join(words, " ")
}

// Slug converts a string to a lowercase, hyphen-separated URL slug. Runs of
// non-letter/non-digit characters collapse to one hyphen and are trimmed from
// the ends.
func Slug(s string) string {
	var b strings.Builder

	lastHyphen := true // trim leading separators

	for _, r := range strings.ToLower(s) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
			lastHyphen = false

			continue
		}

		if !lastHyphen {
			b.WriteByte('-')
			lastHyphen = true
		}
	}

	return strings.TrimRight(b.String(), "-")
}

// Truncate shortens s to at most limit runes, appending an ellipsis when
// truncated. A non-positive limit returns an empty string; limit == 1 returns
// the ellipsis alone.
func Truncate(s string, limit int) string {
	if limit <= 0 {
		return ""
	}

	runes := []rune(s)
	if len(runes) <= limit {
		return s
	}

	if limit == 1 {
		return "…"
	}

	return string(runes[:limit-1]) + "…"
}

// Singular returns the English singular form of s.
func Singular(s string) string {
	// jinzhu/inflection trims "buzzes" to "buzze" instead of "buzz"; preserve
	// the standard doubled-z singular while deferring everything else to the
	// library.
	if strings.HasSuffix(strings.ToLower(s), "zzes") {
		return s[:len(s)-2]
	}

	return inflection.Singular(s)
}

// Plural returns the English plural form of s.
func Plural(s string) string {
	plural := inflection.Plural(s)

	// jinzhu/inflection produces "buzzs" for a bare -uzz word; add the
	// regular -es suffix so doubled-z nouns behave like other sibilants.
	if strings.HasSuffix(strings.ToLower(s), "z") && plural == s+"s" {
		return s + "es"
	}

	return plural
}

// splitIdentifier breaks a mixed-style identifier into word segments.
func splitIdentifier(s string) []string {
	var (
		out   []string
		start = 0
	)

	// First split on separators.
	for i, r := range s {
		if r == '-' || r == '_' || r == ' ' {
			if i > start {
				out = append(out, s[start:i])
			}

			start = i + 1
		}
	}

	if start < len(s) {
		out = append(out, s[start:])
	}

	// Then further split any camelCase segments.
	var final []string

	for _, seg := range out {
		final = append(final, splitCamel(seg)...)
	}

	filtered := final[:0]
	for _, part := range final {
		if part != "" {
			filtered = append(filtered, part)
		}
	}

	return filtered
}

// splitCamel breaks fooBarBaz into foo, Bar, Baz. Consecutive upper-case
// letters stay grouped with the following segment: HTTPServer -> HTTP, Server.
func splitCamel(s string) []string {
	if s == "" {
		return nil
	}

	var (
		out   []string
		start int
	)

	runes := []rune(s)
	for i := 1; i < len(runes); i++ {
		prev := runes[i-1]
		curr := runes[i]

		if unicode.IsLower(prev) && unicode.IsUpper(curr) {
			out = append(out, string(runes[start:i]))
			start = i
		}

		if i > 1 && unicode.IsUpper(prev) && unicode.IsLower(curr) && unicode.IsUpper(runes[i-2]) {
			out = append(out, string(runes[start:i-1]))
			start = i - 1
		}
	}

	if start < len(runes) {
		out = append(out, string(runes[start:]))
	}

	return out
}

package generator

import (
	"go/token"
	"strings"

	hexerrors "github.com/jordanbrauer/hex/errors"
	"github.com/jordanbrauer/hex/str"
)

// PascalCase converts foo-bar_baz -> FooBarBaz.
func PascalCase(s string) string { return str.PascalCase(s) }

// CamelCase converts foo-bar_baz -> fooBarBaz.
func CamelCase(s string) string { return str.CamelCase(s) }

// SnakeCase converts fooBar / foo-bar -> foo_bar.
func SnakeCase(s string) string { return str.SnakeCase(s) }

// TitleCase converts an identifier to space-separated Title Case words.
func TitleCase(s string) string { return str.TitleCase(s) }

// GoPackageName produces a valid Go package identifier from an arbitrary
// name — lower-cased, non-alphanumeric characters stripped.
func GoPackageName(s string) string {
	var b strings.Builder

	for _, r := range strings.ToLower(s) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		}
	}

	return b.String()
}

// ValidateName reports whether name is a usable generator name: at least one
// character, starting with an ASCII letter, made of ASCII letters, digits, '-'
// and '_', with separators only between words, and not a Go keyword. The case
// helpers in this package understand exactly those characters, so anything else
// (the colon in "user:list", say) would render Go that does not parse or a file
// name that is not portable; a keyword such as "type" would become an illegal
// package name. kind names the generator in the returned ErrInvalidName error
// ("command", "domain", …).
func ValidateName(kind, name string) error {
	if name == "" {
		return hexerrors.Wrap(nil, ErrInvalidName, "invalid %s name: name is empty", kind)
	}

	if !isASCIILetter(name[0]) {
		return hexerrors.Wrap(nil, ErrInvalidName, "invalid %s name %q: must start with a letter", kind, name)
	}

	if token.IsKeyword(strings.ToLower(name)) {
		return hexerrors.Wrap(nil, ErrInvalidName, "invalid %s name %q: it is a Go keyword", kind, name)
	}

	for i := 1; i < len(name); i++ {
		c := name[i]

		switch {
		case isASCIILetter(c) || isASCIIDigit(c):
		case c == '-' || c == '_':
			if i == len(name)-1 || name[i+1] == '-' || name[i+1] == '_' {
				return hexerrors.Wrap(nil, ErrInvalidName,
					"invalid %s name %q: a '-' or '_' must sit between words", kind, name)
			}
		default:
			return hexerrors.Wrap(nil, ErrInvalidName,
				"invalid %s name %q: %q is not a letter, digit, '-' or '_'", kind, name, c)
		}
	}

	return nil
}

// isASCIILetter reports whether c is an ASCII letter.
func isASCIILetter(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}

// isASCIIDigit reports whether c is an ASCII digit.
func isASCIIDigit(c byte) bool { return c >= '0' && c <= '9' }

// Pluralise returns the English plural form used for generator naming.
func Pluralise(s string) string { return str.Plural(s) }

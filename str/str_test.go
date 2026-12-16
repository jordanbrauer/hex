package str_test

import (
	"testing"

	"github.com/jordanbrauer/hex/str"
)

func TestCaseHelpers(t *testing.T) {
	cases := []struct {
		in     string
		pascal string
		camel  string
		snake  string
		kebab  string
		title  string
	}{
		{"user", "User", "user", "user", "user", "User"},
		{"user-account", "UserAccount", "userAccount", "user_account", "user-account", "User Account"},
		{"user_account", "UserAccount", "userAccount", "user_account", "user-account", "User Account"},
		{"userAccount", "UserAccount", "userAccount", "user_account", "user-account", "UserAccount"},
		{"HTTPServer", "HttpServer", "httpServer", "http_server", "http-server", "HTTPServer"},
		{"UserAccountLine", "UserAccountLine", "userAccountLine", "user_account_line", "user-account-line", "UserAccountLine"},
		{"", "", "", "", "", ""},
	}

	for _, tc := range cases {
		t.Run(tc.in, func(t *testing.T) {
			if got := str.PascalCase(tc.in); got != tc.pascal {
				t.Errorf("PascalCase(%q) = %q, want %q", tc.in, got, tc.pascal)
			}

			if got := str.CamelCase(tc.in); got != tc.camel {
				t.Errorf("CamelCase(%q) = %q, want %q", tc.in, got, tc.camel)
			}

			if got := str.SnakeCase(tc.in); got != tc.snake {
				t.Errorf("SnakeCase(%q) = %q, want %q", tc.in, got, tc.snake)
			}

			if got := str.KebabCase(tc.in); got != tc.kebab {
				t.Errorf("KebabCase(%q) = %q, want %q", tc.in, got, tc.kebab)
			}

			if got := str.TitleCase(tc.in); got != tc.title {
				t.Errorf("TitleCase(%q) = %q, want %q", tc.in, got, tc.title)
			}
		})
	}
}

func TestSlug(t *testing.T) {
	cases := map[string]string{
		"Hello, World!":    "hello-world",
		"  User Account  ": "user-account",
		"foo_bar--baz":     "foo-bar-baz",
		"Already-a-slug":   "already-a-slug",
		"":                 "",
		"---":              "",
	}
	for in, want := range cases {
		if got := str.Slug(in); got != want {
			t.Errorf("Slug(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestTruncate(t *testing.T) {
	cases := []struct {
		in    string
		limit int
		want  string
	}{
		{"hello", 10, "hello"},
		{"hello", 5, "hello"},
		{"hello", 4, "hel…"},
		{"hello", 1, "…"},
		{"hello", 0, ""},
		{"héllo", 4, "hél…"},
	}
	for _, tc := range cases {
		if got := str.Truncate(tc.in, tc.limit); got != tc.want {
			t.Errorf("Truncate(%q, %d) = %q, want %q", tc.in, tc.limit, got, tc.want)
		}
	}
}

func TestInflection(t *testing.T) {
	plurals := map[string]string{
		"user":     "users",
		"box":      "boxes",
		"church":   "churches",
		"story":    "stories",
		"key":      "keys",
		"buzz":     "buzzes",
		"policy":   "policies",
		"birthday": "birthdays",
	}
	for singular, plural := range plurals {
		if got := str.Plural(singular); got != plural {
			t.Errorf("Plural(%q) = %q, want %q", singular, got, plural)
		}

		if got := str.Singular(plural); got != singular {
			t.Errorf("Singular(%q) = %q, want %q", plural, got, singular)
		}
	}
}

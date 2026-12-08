package generator_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/jordanbrauer/hex/cmd/hex/domain/generator"
)

func TestPascalCase(t *testing.T) {
	tests := map[string]string{
		"user":         "User",
		"user-account": "UserAccount",
		"user_account": "UserAccount",
		"user account": "UserAccount",
		"USER":         "User",
		"userAccount":  "UserAccount",
		"HTTPServer":   "HttpServer",
		"":             "",
	}

	for in, want := range tests {
		if got := generator.PascalCase(in); got != want {
			t.Errorf("PascalCase(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestCamelCase(t *testing.T) {
	tests := map[string]string{
		"user":         "user",
		"user-account": "userAccount",
		"userAccount":  "userAccount",
	}

	for in, want := range tests {
		if got := generator.CamelCase(in); got != want {
			t.Errorf("CamelCase(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestSnakeCase(t *testing.T) {
	tests := map[string]string{
		"user":            "user",
		"userAccount":     "user_account",
		"user-account":    "user_account",
		"UserAccountLine": "user_account_line",
	}

	for in, want := range tests {
		if got := generator.SnakeCase(in); got != want {
			t.Errorf("SnakeCase(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestPluralise(t *testing.T) {
	tests := map[string]string{
		"user":     "users",
		"box":      "boxes",
		"church":   "churches",
		"story":    "stories",
		"key":      "keys",
		"buzz":     "buzzes",
		"policy":   "policies",
		"birthday": "birthdays",
	}

	for in, want := range tests {
		if got := generator.Pluralise(in); got != want {
			t.Errorf("Pluralise(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestGoPackageName(t *testing.T) {
	tests := map[string]string{
		"user":       "user",
		"User":       "user",
		"user-thing": "userthing",
		"user_thing": "userthing",
		"user thing": "userthing",
		"user123":    "user123",
		"user!!name": "username",
	}

	for in, want := range tests {
		if got := generator.GoPackageName(in); got != want {
			t.Errorf("GoPackageName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestValidateName_acceptsNamesTheCaseHelpersUnderstand(t *testing.T) {
	for _, name := range []string{"user", "User", "user-account", "user_account", "user2", "a"} {
		if err := generator.ValidateName("command", name); err != nil {
			t.Errorf("ValidateName(%q) = %v, want nil", name, err)
		}
	}
}

func TestValidateName_rejectsNamesThatWouldNotRenderGo(t *testing.T) {
	tests := map[string]string{
		"empty":            "",
		"colon":            "user:list",
		"leading digit":    "2user",
		"leading dash":     "-user",
		"trailing dash":    "user-",
		"double separator": "user--list",
		"space":            "user list",
		"dot":              "user.list",
		"non-ascii":        "üsername",
		"keyword":          "type",
		"capitalised":      "Func",
	}

	for label, name := range tests {
		t.Run(label, func(t *testing.T) {
			err := generator.ValidateName("command", name)
			if err == nil {
				t.Fatalf("ValidateName(%q) = nil, want an invalid-name error", name)
			}

			if !errors.Is(err, generator.ErrInvalidName) {
				t.Errorf("ValidateName(%q) = %v, want generator.ErrInvalidName", name, err)
			}

			if !strings.Contains(err.Error(), "command") {
				t.Errorf("ValidateName(%q) error %q should name the generator", name, err)
			}
		})
	}
}

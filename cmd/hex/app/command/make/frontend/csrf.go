package frontend

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/jordanbrauer/hex/cmd/hex/domain/generator"
)

const (
	gotmplAuthFormsMarker = "<!-- hex:auth-forms -->"
	pugAuthFormsMarker    = "// hex:auth-forms"
)

// MarkerWirer is the generator Service subset needed to wire the auth form
// snippets into existing template files.
type MarkerWirer interface {
	WireMarker(path, marker, insertion, detail string, opts generator.Options) (*generator.Action, error)
}

type authFormsTarget struct {
	path   string
	marker string
	block  string
}

// String values are rendered into the generated app's templates: gotmpl needs
// escaped template actions to stay literal until the app renders, while Pug
// calls the same funcs through its expression syntax.
const gotmplAuthFormsBlock = `<section class="mt-8 rounded-lg border border-slate-200 bg-white p-6">
        <h2 class="text-xl font-semibold">Sign in</h2>
        <form method="post" action="/login" class="mt-4 grid gap-3">
            {{ csrfField }}
            <label class="grid gap-1 text-sm font-medium">
                Email
                <input class="rounded border border-slate-300 px-3 py-2" type="email" name="identifier" autocomplete="username" required>
            </label>
            <label class="grid gap-1 text-sm font-medium">
                Password
                <input class="rounded border border-slate-300 px-3 py-2" type="password" name="password" autocomplete="current-password" required>
            </label>
            <button class="justify-self-start rounded-lg bg-slate-900 px-4 py-2 font-medium text-white hover:bg-slate-800" type="submit">Sign in</button>
        </form>
        <form method="post" action="/logout" class="mt-4">
            {{ csrfField }}
            <button class="rounded-lg border border-slate-300 px-4 py-2 font-medium hover:bg-slate-100" type="submit">Log out</button>
        </form>
    </section>`

const pugAuthFormsBlock = `section(class="mt-8 rounded-lg border border-slate-200 bg-white p-6")
      h2(class="text-xl font-semibold") Sign in
      form(method="post" action="/login" class="mt-4 grid gap-3")
        != csrfField()
        label(class="grid gap-1 text-sm font-medium")
          | Email
          input(class="rounded border border-slate-300 px-3 py-2" type="email" name="identifier" autocomplete="username" required)
        label(class="grid gap-1 text-sm font-medium")
          | Password
          input(class="rounded border border-slate-300 px-3 py-2" type="password" name="password" autocomplete="current-password" required)
        button(class="justify-self-start rounded-lg bg-slate-900 px-4 py-2 font-medium text-white hover:bg-slate-800" type="submit") Sign in
      form(method="post" action="/logout" class="mt-4")
        != csrfField()
        button(class="rounded-lg border border-slate-300 px-4 py-2 font-medium hover:bg-slate-100" type="submit") Log out`

func authFormsTargets(dir string) []authFormsTarget {
	views := filepath.Join(dir, "web", "views", "pages")

	return []authFormsTarget{
		{
			path:   filepath.Join(views, "home.gotmpl"),
			marker: gotmplAuthFormsMarker,
			block:  gotmplAuthFormsBlock,
		},
		{
			path:   filepath.Join(views, "home.pug"),
			marker: pugAuthFormsMarker,
			block:  pugAuthFormsBlock,
		},
		{
			path:   filepath.Join(views, "home.jade"),
			marker: pugAuthFormsMarker,
			block:  pugAuthFormsBlock,
		},
	}
}

// SessionCSRFConfigured reports whether dir looks like a generated app with
// session auth and web/csrf wiring enabled. It is how `hex make frontend`
// knows to add the login/logout snippets to a fresh frontend while no-auth
// projects keep only inert empty-token templates.
func SessionCSRFConfigured(dir string) bool {
	if data, err := os.ReadFile(filepath.Join(dir, "config", "auth.toml")); err == nil { //nolint:gosec // G304: path is inside the project being generated
		if tomlString(data, "guard") == "session" {
			return true
		}
	}

	if data, err := os.ReadFile(filepath.Join(dir, "app", "provider", "auth.go")); err == nil { //nolint:gosec // G304: path is inside the project being generated
		return strings.Contains(string(data), "csrf.New(")
	}

	return false
}

func tomlString(data []byte, key string) string {
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "#") {
			continue
		}

		name, value, ok := strings.Cut(line, "=")
		if !ok || strings.TrimSpace(name) != key {
			continue
		}

		value = strings.TrimSpace(value)
		if rest, _, ok := strings.Cut(value, "#"); ok {
			value = strings.TrimSpace(rest)
		}

		return strings.Trim(value, `"`)
	}

	return ""
}

// PreflightAuthForms verifies every existing generated home template carries
// the auth-forms marker before a generator writes anything. Missing markers
// report which file and marker need restoring.
func PreflightAuthForms(dir string) error {
	for _, target := range authFormsTargets(dir) {
		source, err := os.ReadFile(target.path)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}

		if err != nil {
			return fmt.Errorf("read %s: %w", target.path, err)
		}

		if !markerPresent(source, target.marker) {
			return fmt.Errorf("auth: %s has no bare %s marker", target.path, target.marker)
		}
	}

	return nil
}

func markerPresent(source []byte, marker string) bool {
	for _, line := range strings.Split(string(source), "\n") {
		if strings.TrimSpace(line) == marker {
			return true
		}
	}

	return false
}

// InjectAuthForms wires the generated login/logout forms (each with the hidden
// _csrf field) into the project's generated home template above its
// auth-forms marker. Writes are idempotent, so init --auth, make auth, and
// make frontend converge on the same file.
func InjectAuthForms(svc MarkerWirer, dir string, opts generator.Options) ([]generator.Action, error) {
	var actions []generator.Action

	for _, target := range authFormsTargets(dir) {
		if _, err := os.Stat(target.path); errors.Is(err, os.ErrNotExist) {
			continue
		} else if err != nil {
			return actions, fmt.Errorf("stat %s: %w", target.path, err)
		}

		act, err := svc.WireMarker(target.path, target.marker, target.block, "added CSRF login/logout forms", opts)
		if err != nil {
			return actions, err
		}

		if act != nil {
			actions = append(actions, *act)
		}
	}

	return actions, nil
}

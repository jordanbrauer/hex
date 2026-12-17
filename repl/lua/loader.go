package lua

import (
	"errors"
	"fmt"
	"io/fs"
	"path"
	"sort"
	"strings"

	hexlua "github.com/jordanbrauer/hex/lua"
	"github.com/jordanbrauer/hex/lua/teal"
)

// LoadFS executes every *.lua, *.tl, and *.fnl script under fsys in lexical
// path order. When fsys contains an app/repl directory, that directory is the
// script root; otherwise fsys itself is treated as the script root (for
// callers passing an already-rooted fs.Sub of app/repl). Non-script files are
// ignored.
//
// Scripts run in the trusted shared application environment and may require
// modules installed there, including require("repl") when a Scope is installed.
// .tl scripts are compiled through a persistent Teal session seeded with every
// Environment.SetType stub, so they typecheck against the same module surfaces
// the interactive REPL sees. Each script is a separate chunk; a failing script
// returns an error naming its path.
func LoadFS(env *hexlua.Environment, fsys fs.FS) error {
	if env == nil {
		return errors.New("repl/lua: cannot load hook scripts into nil Lua environment")
	}

	if fsys == nil {
		return nil
	}

	root, err := scriptRoot(fsys)
	if err != nil {
		return err
	}

	paths, err := scriptPaths(fsys, root)
	if err != nil {
		return err
	}

	var tealSession *teal.Session

	defer func() {
		if tealSession != nil {
			_ = tealSession.Close()
		}
	}()

	for _, scriptPath := range paths {
		if err := runScriptFile(env, fsys, scriptPath, &tealSession); err != nil {
			return err
		}
	}

	return nil
}

// runScriptFile reads, compiles, and executes one hook script.
func runScriptFile(env *hexlua.Environment, fsys fs.FS, scriptPath string, tealSession **teal.Session) error {
	source, err := fs.ReadFile(fsys, scriptPath)
	if err != nil {
		return fmt.Errorf("repl/lua: read %s: %w", scriptPath, err)
	}

	script, err := compileScript(env, string(source), scriptPath, tealSession)
	if err != nil {
		return err
	}

	if err := env.Exec(script); err != nil {
		return fmt.Errorf("repl/lua: exec %s: %w", scriptPath, err)
	}

	return nil
}

// compileScript compiles one hook script, lazily starting the shared Teal
// session for .tl files so they typecheck against env's registered stubs.
func compileScript(env *hexlua.Environment, source, scriptPath string, tealSession **teal.Session) (*hexlua.Script, error) {
	lang := hexlua.LanguageFor(scriptPath)
	if lang != hexlua.Teal {
		script, err := env.LoadString(source, scriptPath, lang)
		if err != nil {
			return nil, fmt.Errorf("repl/lua: compile %s: %w", scriptPath, err)
		}

		return script, nil
	}

	if *tealSession == nil {
		session, err := newTealSession(env)
		if err != nil {
			return nil, fmt.Errorf("repl/lua: prepare teal for %s: %w", scriptPath, err)
		}

		*tealSession = session
	}

	luaSource, err := (*tealSession).Compile(source, scriptPath)
	if err != nil {
		return nil, fmt.Errorf("repl/lua: compile %s: %w", scriptPath, err)
	}

	script, err := hexlua.Compile(luaSource, scriptPath)
	if err != nil {
		return nil, fmt.Errorf("repl/lua: compile %s: %w", scriptPath, err)
	}

	return script, nil
}

// scriptRoot picks app/repl when fsys has that directory, else fsys's root.
func scriptRoot(fsys fs.FS) (string, error) {
	info, err := fs.Stat(fsys, "app/repl")
	if err == nil && info.IsDir() {
		return "app/repl", nil
	}

	return ".", nil
}

// scriptPaths collects script files under root in lexical path order.
func scriptPaths(fsys fs.FS, root string) ([]string, error) {
	var paths []string

	err := fs.WalkDir(fsys, root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}

		if d.IsDir() {
			return nil
		}

		switch strings.ToLower(path.Ext(p)) {
		case ".lua", ".tl", ".fnl":
			paths = append(paths, p)
		}

		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("repl/lua: walk hook scripts: %w", err)
	}

	sort.Strings(paths)

	return paths, nil
}

// newTealSession loads Teal into env's state, starts a persistent session, and
// registers every Environment type stub so require("repl") and other modules
// typecheck in embedded Teal hook scripts.
func newTealSession(env *hexlua.Environment) (*teal.Session, error) {
	if err := teal.Load(env.L); err != nil {
		return nil, err
	}

	session, err := teal.NewSession(env.L)
	if err != nil {
		return nil, err
	}

	types := env.Types()
	names := make([]string, 0, len(types))

	for name := range types {
		names = append(names, name)
	}

	sort.Strings(names)

	for _, name := range names {
		if err := session.AddTypeStub(name, types[name]); err != nil {
			_ = session.Close()

			return nil, fmt.Errorf("register type %q: %w", name, err)
		}
	}

	return session, nil
}

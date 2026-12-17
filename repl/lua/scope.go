package lua

import (
	"errors"
	"fmt"
	"io/fs"
	"strings"
	"sync"

	glua "github.com/yuin/gopher-lua"

	hexlog "github.com/jordanbrauer/hex/log"
	hexlua "github.com/jordanbrauer/hex/lua"
	"github.com/jordanbrauer/hex/repl"
)

// Target names the core REPL registries a Scope writes into. Each field is
// optional; a require("repl") call for an unconfigured registry returns a
// clear error instead of panicking. A provider typically points Target at the
// component's Commands/HUD/Hooks/Keymaps registries before loading hook
// scripts.
type Target struct {
	// Commands receives colon commands registered by repl.command or Scope.Command.
	Commands *repl.CommandRegistry

	// HUD receives HUD segments registered by repl.hud or Scope.HUD.
	HUD *repl.HUDRegistry

	// Hooks receives lifecycle hooks registered by repl.on or Scope.On.
	Hooks *repl.HookRegistry

	// Keymaps receives keybindings registered by repl.keymap or Scope.Keymap.
	Keymaps *repl.KeymapRegistry
}

// Scope owns one REPL lifecycle's UI hook registrations, bridging the Lua
// require("repl") module and the equivalent Go provider methods into core REPL
// registries. Every successful registration records a cleanup; Close removes
// them in reverse order, marks the scope closed, uninstalls the require("repl")
// preload binding, and leaves the shared Lua environment open.
type Scope struct {
	target Target

	mu        sync.Mutex
	invokeMu  sync.Mutex
	env       *hexlua.Environment
	installed bool
	closed    bool
	cleanups  []func() error
}

// NewScope creates a scope that registers into target. Call Install before
// loading scripts or invoking a UI module.
func NewScope(target Target) *Scope {
	return &Scope{target: target}
}

var errScopeClosed = errors.New("repl/lua: hook scope is closed")

// Install registers require("repl") in env with this scope as its bindings.
// Install is cheap metadata/module registration; it does not execute scripts
// or touch app services. It does not close env.
func (s *Scope) Install(env *hexlua.Environment) error {
	if s == nil {
		return errors.New("repl/lua: nil hook scope")
	}

	if env == nil {
		return errors.New("repl/lua: cannot install hook scope into nil Lua environment")
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if s.closed {
		return errScopeClosed
	}

	if s.installed {
		return errors.New("repl/lua: hook scope is already installed")
	}

	if err := NewModule(Bindings{Scope: s}).Install(env); err != nil {
		return fmt.Errorf("repl/lua: install require(\"repl\"): %w", err)
	}

	s.env = env
	s.installed = true

	return nil
}

// LoadFS loads embedded hook scripts through LoadFS into the installed
// environment. Scripts execute in lexical path order; hook registrations are
// recorded for Close. It requires Install to have run first so require("repl")
// resolves.
func (s *Scope) LoadFS(fsys fs.FS) error {
	if s == nil {
		return errors.New("repl/lua: nil hook scope")
	}

	s.invokeMu.Lock()
	defer s.invokeMu.Unlock()

	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return errScopeClosed
	}

	if !s.installed || s.env == nil {
		s.mu.Unlock()
		return errors.New("repl/lua: hook scope is not installed")
	}

	env := s.env
	s.mu.Unlock()

	return LoadFS(env, fsys)
}

// Command registers a Go colon command and scopes it to this lifecycle. It is
// the Go provider equivalent of require("repl").command.
func (s *Scope) Command(cmd repl.Command) error {
	if s == nil {
		return errors.New("repl/lua: nil hook scope")
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if err := s.readyLocked(); err != nil {
		return err
	}

	if s.target.Commands == nil {
		return errors.New("repl/lua: command registry is not configured")
	}

	if err := s.target.Commands.Register(cmd); err != nil {
		return err
	}

	commands := s.target.Commands
	name := cmd.Name

	s.cleanups = append(s.cleanups, func() error {
		commands.Unregister(name)

		return nil
	})

	return nil
}

// Keymap registers a Go global keybinding and scopes it to this lifecycle. It
// is the Go provider equivalent of require("repl").keymap.
func (s *Scope) Keymap(key string, handler repl.KeymapHandler) error {
	if s == nil {
		return errors.New("repl/lua: nil hook scope")
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if err := s.readyLocked(); err != nil {
		return err
	}

	if s.target.Keymaps == nil {
		return errors.New("repl/lua: keymap registry is not configured")
	}

	if err := s.target.Keymaps.Register(key, handler); err != nil {
		return err
	}

	keymaps := s.target.Keymaps

	s.cleanups = append(s.cleanups, func() error {
		keymaps.Unregister(key)

		return nil
	})

	return nil
}

// HUD registers a Go HUD segment and scopes it to this lifecycle. It is the Go
// provider equivalent of require("repl").hud.
func (s *Scope) HUD(seg repl.HUDSegment) error {
	if s == nil {
		return errors.New("repl/lua: nil hook scope")
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if err := s.readyLocked(); err != nil {
		return err
	}

	if s.target.HUD == nil {
		return errors.New("repl/lua: HUD registry is not configured")
	}

	if err := s.target.HUD.Register(seg); err != nil {
		return err
	}

	hud := s.target.HUD

	s.cleanups = append(s.cleanups, func() error {
		hud.Unregister(seg.Name)

		return nil
	})

	return nil
}

// On registers a Go UI lifecycle hook and scopes it to this lifecycle. It is
// the Go provider equivalent of require("repl").on. event must be one of the
// core REPL lifecycle events (start, submit, mode.change, reset, shutdown).
func (s *Scope) On(event string, hook repl.HookFunc) error {
	if s == nil {
		return errors.New("repl/lua: nil hook scope")
	}

	event, err := validateLifecycleEvent(event)
	if err != nil {
		return err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if err := s.readyLocked(); err != nil {
		return err
	}

	if s.target.Hooks == nil {
		return errors.New("repl/lua: lifecycle hook registry is not configured")
	}

	cancel, err := s.target.Hooks.Subscribe(event, hook)
	if err != nil {
		return err
	}

	s.cleanups = append(s.cleanups, func() error {
		cancel()

		return nil
	})

	return nil
}

// Close removes every registration made by this scope, clears the preloaded
// require("repl") module from env, and marks the scope closed. It is
// idempotent and never closes the shared Lua environment.
func (s *Scope) Close() error {
	if s == nil {
		return nil
	}

	s.invokeMu.Lock()
	defer s.invokeMu.Unlock()

	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()

		return nil
	}

	s.closed = true
	env := s.env
	cleanups := s.cleanups
	s.cleanups = nil
	s.env = nil
	s.installed = false
	s.mu.Unlock()

	var errs []error

	for i := len(cleanups) - 1; i >= 0; i-- {
		if err := cleanups[i](); err != nil {
			errs = append(errs, err)
		}
	}

	if env != nil {
		uninstallModule(env)
	}

	return errors.Join(errs...)
}

// readyLocked checks scope lifecycle state. Callers hold s.mu.
func (s *Scope) readyLocked() error {
	if s.closed {
		return errScopeClosed
	}

	return nil
}

// call invokes one stored Lua callback under the scope's serialization lock,
// builds the callback arguments on the live state, and returns an optional
// string result. The call runs through a protected PCall plus a last-resort
// recover: a Lua error, returned error value, or panic becomes a canonical Go
// error, its traceback is logged locally, and callers surface the compact
// message without crashing the UI.
func (s *Scope) call(source string, fn *glua.LFunction, buildArgs func(*glua.LState) []glua.LValue) (string, error) {
	if s == nil || fn == nil {
		return "", errors.New("repl/lua: nil callback")
	}

	s.invokeMu.Lock()
	defer s.invokeMu.Unlock()

	s.mu.Lock()
	if s.closed || s.env == nil {
		s.mu.Unlock()
		return "", errScopeClosed
	}

	L := s.env.L
	s.mu.Unlock()

	if source == "" {
		source = "repl callback"
	}

	var out string

	err := hexlua.Protect(source, func() error {
		args := buildArgs(L)

		if err := hexlua.CallProtected(L, fn, 2, source, args...); err != nil {
			return err
		}

		reported := L.Get(-1)
		ret := L.Get(-2)
		L.Pop(2)

		if reported != glua.LNil {
			return hexlua.ErrorFromLua(reported)
		}

		if ret == nil || ret == glua.LNil {
			return nil
		}

		str, ok := ret.(glua.LString)
		if !ok {
			return fmt.Errorf("callback returned %s, want string", ret.Type())
		}

		out = string(str)

		return nil
	})
	if err != nil {
		logCallbackFailure(source, err)

		return "", err
	}

	return out, nil
}

// logCallbackFailure sends the full local callback failure, report/cause,
// structured fields/attrs, and traceback to the configured logger. The REPL UI
// receives a compact canonical ErrorView with code/kind/message/fields/attrs
// and never the traceback.
func logCallbackFailure(source string, err error) {
	info := hexlua.ErrorInfoOf(err)
	message := hexlua.SummaryError(err)
	messageText := ""

	if message != nil {
		messageText = message.Error()
	}

	args := []any{
		"source", source,
		"code", string(info.Code),
		"kind", string(info.Kind),
		"error", messageText,
		"report", hexlua.Report(err),
		"traceback", hexlua.TracebackOf(err),
	}

	if info.Model != "" {
		args = append(args, "model", info.Model)
	}

	if info.Action != "" {
		args = append(args, "action", info.Action)
	}

	if len(info.Fields) > 0 {
		args = append(args, "fields", info.Fields)
	}

	if len(info.Attrs) > 0 {
		args = append(args, "attrs", info.Attrs)
	}

	if len(info.Details) > 0 {
		args = append(args, "details", info.Details)
	}

	hexlog.Error("repl/lua: callback failed", args...)
}

// uninstallModule removes the require("repl") preload binding and cached module
// table from env's package tables so a reload gets a fresh scope-backed module.
func uninstallModule(env *hexlua.Environment) {
	if env == nil || env.L == nil {
		return
	}

	pkg, ok := env.L.GetGlobal("package").(*glua.LTable)
	if !ok {
		return
	}

	if preload, ok := pkg.RawGetString("preload").(*glua.LTable); ok {
		preload.RawSetString("repl", glua.LNil)
	}

	if loaded, ok := pkg.RawGetString("loaded").(*glua.LTable); ok {
		loaded.RawSetString("repl", glua.LNil)
	}
}

// validateLifecycleEvent normalizes and validates a REPL UI lifecycle event
// name against the core event surface.
func validateLifecycleEvent(event string) (string, error) {
	event = strings.TrimSpace(event)
	if event == "" {
		return "", errors.New("repl: hook event name cannot be empty")
	}

	switch event {
	case repl.EventStart, repl.EventSubmit, repl.EventModeChange, repl.EventReset, repl.EventShutdown:
		return event, nil
	default:
		return "", fmt.Errorf(
			"repl: unknown lifecycle event %q (expected start, submit, mode.change, reset, shutdown)",
			event,
		)
	}
}

// stringListTable converts values to a Lua array table.
func stringListTable(L *glua.LState, values []string) *glua.LTable {
	table := L.NewTable()

	for _, value := range values {
		table.Append(glua.LString(value))
	}

	return table
}

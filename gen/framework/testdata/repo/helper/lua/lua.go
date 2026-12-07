// Package lua is a catalogue-completeness fixture: a package with a lua
// subdirectory whose constructors do not have the descriptor shape, so the
// catalogue check must not count it as a binding package.
package lua

import "github.com/jordanbrauer/hex/lua"

// Bindings are the runtime dependencies the fixture does not use.
type Bindings struct{}

// New returns a string, not a module descriptor.
func New(Bindings) string { return "helper" }

// NewModule returns a descriptor but is not named New, so it is not the
// constructor a catalogue calls.
func NewModule() *lua.Module { return lua.NewModule("helper") }

// newModule is unexported, so it is not a constructor either.
func newModule() *lua.Module { return lua.NewModule("helper") }

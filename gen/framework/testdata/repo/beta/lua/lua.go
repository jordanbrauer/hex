// Package lua is a catalogue-completeness fixture: a descriptor-backed binding
// package that imports hex/lua unaliased, so its constructor returns
// *lua.Module.
package lua

import "github.com/jordanbrauer/hex/lua"

// Bindings are the runtime dependencies the fixture does not use.
type Bindings struct{}

// New builds the package's module descriptor from zero bindings.
func New(Bindings) *lua.Module { return lua.NewModule("beta") }

// Package lua is a catalogue-completeness fixture: a descriptor-backed binding
// package spelled the way most framework bindings spell it — an aliased
// hexlua import and a New that returns *hexlua.Module.
package lua

import hexlua "github.com/jordanbrauer/hex/lua"

// Bindings are the runtime dependencies the fixture does not use.
type Bindings struct{}

// New builds the package's module descriptor from zero bindings.
func New(Bindings) *hexlua.Module { return hexlua.NewModule("alpha") }

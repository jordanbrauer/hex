// Package lua is an orphan-stub fixture: a descriptor-backed binding package
// whose stub is catalogued in the clean case.
package lua

import "github.com/jordanbrauer/hex/lua"

// New builds the package's module descriptor from zero bindings.
func New() *lua.Module { return lua.NewModule("alpha") }

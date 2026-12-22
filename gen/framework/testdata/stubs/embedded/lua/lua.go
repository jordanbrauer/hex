// Package lua is an orphan-stub fixture: a hand-installed module outside the
// framework binding catalogue, like repl/lua.
package lua

import "github.com/jordanbrauer/hex/lua"

// NewModule returns a descriptor but is not the catalogue constructor New.
func NewModule() *lua.Module { return lua.NewModule("embedded") }

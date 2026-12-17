package lua

import (
	hexlua "github.com/jordanbrauer/hex/lua"
	"github.com/jordanbrauer/hex/repl"
)

// errorView projects a Lua-boundary error into the compact REPL error view,
// preserving local message text, canonical code/kind, fields, public attrs and
// details, retryability, and optional model/action context.
func errorView(prefix string, err error) *repl.ErrorView {
	info := hexlua.ErrorInfoOf(err)
	message := info.Message
	if message == "" {
		message = hexlua.LocalMessage(err)
	}

	return &repl.ErrorView{
		Code:      info.Code,
		Kind:      info.Kind,
		Message:   prefix + message,
		Fields:    info.Fields,
		Attrs:     info.Attrs,
		Details:   info.Details,
		Retryable: info.Retryable,
		Model:     info.Model,
		Action:    info.Action,
	}
}

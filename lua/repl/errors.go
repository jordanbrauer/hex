package repl

import (
	hexlua "github.com/jordanbrauer/hex/lua"
	"github.com/jordanbrauer/hex/repl"
)

// errorView projects a Lua evaluation error into the compact REPL error view
// using the boundary-local message plus canonical code/kind/fields/attrs.
func errorView(err error) *repl.ErrorView {
	info := hexlua.ErrorInfoOf(err)
	message := info.Message
	if message == "" {
		message = hexlua.LocalMessage(err)
	}

	return &repl.ErrorView{
		Code:      info.Code,
		Kind:      info.Kind,
		Message:   message,
		Fields:    info.Fields,
		Attrs:     info.Attrs,
		Details:   info.Details,
		Retryable: info.Retryable,
		Model:     info.Model,
		Action:    info.Action,
	}
}

// errorLogArgs builds the structured local log record for one evaluation
// failure: canonical metadata, full report/cause, and traceback.
func errorLogArgs(err error) []any {
	info := hexlua.ErrorInfoOf(err)
	args := []any{
		"code", string(info.Code),
		"kind", string(info.Kind),
		"error", info.Message,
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

	return args
}

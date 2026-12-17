package repl

import (
	"context"

	"github.com/jordanbrauer/hex/log"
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

// reportEvaluationFailure reports one REPL evaluation failure once through the
// canonical boundary reporter: stable structured error fields, local cause,
// and the Lua traceback stay in logs/telemetry, never in the compact view.
func reportEvaluationFailure(err error) {
	report := log.NewErrorReport(context.Background(), err)
	report.LogMessage = "repl: lua evaluation failed"
	report.Operation = "repl.evaluate"
	report.Cause = err
	report.Stack = []byte(hexlua.TracebackOf(err))
	log.ReportError(context.Background(), report)
}

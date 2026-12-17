package lua

import (
	"context"
	"fmt"
	"log/slog"
	"sort"
	"strings"

	glua "github.com/yuin/gopher-lua"

	"github.com/cucumber/messages/go/v28"

	"github.com/jordanbrauer/hex/bdd"
	"github.com/jordanbrauer/hex/log"
	hexlua "github.com/jordanbrauer/hex/lua"
)

// maxLuaStepCaptures bounds the explicit arity-shim table. gobdd requires a
// concrete function signature per capture count (it rejects any/interface and
// variadic signatures), so the table covers 0..8 captures; a wider expression
// fails registration with a clear message instead of panicking in gobdd.
const maxLuaStepCaptures = 8

// luaStep is one registered Lua step: its expression metadata, the Lua
// function to call, and the environment that owns it.
type luaStep struct {
	env       *hexlua.Environment
	expr      string
	fn        *glua.LFunction
	captures  int
	docstring bool
	table     bool
	reporter  log.ErrorReporter
}

// shim returns the gobdd step function with the exact arity gobdd's runner
// requires: two leading arguments (StepTest, Context) plus one string per
// capture, then a string for a declared doc string, then a messages.DataTable
// for a declared data table. All four flag combinations dispatch through a
// small table of pre-declared method variants.
func (s *luaStep) shim() (any, error) {
	if s.captures < 0 || s.captures > maxLuaStepCaptures {
		return nil, fmt.Errorf(
			"bdd: step expression %q has %d capture groups; at most %d are supported",
			s.expr, s.captures, maxLuaStepCaptures)
	}

	switch {
	case !s.docstring && !s.table:
		return plainShims[s.captures](s), nil
	case s.docstring && !s.table:
		return docShims[s.captures](s), nil
	case !s.docstring && s.table:
		return tableShims[s.captures](s), nil
	default:
		return docTableShims[s.captures](s), nil
	}
}

// The four tables below are the arity-dispatch mechanism ADR-0026 requires:
// each entry binds one concrete Go signature, so gobdd's NumIn/paramType
// checks pass without a generic any/interface shim.
var (
	plainShims = []func(*luaStep) any{
		func(s *luaStep) any { return s.step0 },
		func(s *luaStep) any { return s.step1 },
		func(s *luaStep) any { return s.step2 },
		func(s *luaStep) any { return s.step3 },
		func(s *luaStep) any { return s.step4 },
		func(s *luaStep) any { return s.step5 },
		func(s *luaStep) any { return s.step6 },
		func(s *luaStep) any { return s.step7 },
		func(s *luaStep) any { return s.step8 },
	}
	docShims = []func(*luaStep) any{
		func(s *luaStep) any { return s.step0Doc },
		func(s *luaStep) any { return s.step1Doc },
		func(s *luaStep) any { return s.step2Doc },
		func(s *luaStep) any { return s.step3Doc },
		func(s *luaStep) any { return s.step4Doc },
		func(s *luaStep) any { return s.step5Doc },
		func(s *luaStep) any { return s.step6Doc },
		func(s *luaStep) any { return s.step7Doc },
		func(s *luaStep) any { return s.step8Doc },
	}
	tableShims = []func(*luaStep) any{
		func(s *luaStep) any { return s.step0Table },
		func(s *luaStep) any { return s.step1Table },
		func(s *luaStep) any { return s.step2Table },
		func(s *luaStep) any { return s.step3Table },
		func(s *luaStep) any { return s.step4Table },
		func(s *luaStep) any { return s.step5Table },
		func(s *luaStep) any { return s.step6Table },
		func(s *luaStep) any { return s.step7Table },
		func(s *luaStep) any { return s.step8Table },
	}
	docTableShims = []func(*luaStep) any{
		func(s *luaStep) any { return s.step0DocTable },
		func(s *luaStep) any { return s.step1DocTable },
		func(s *luaStep) any { return s.step2DocTable },
		func(s *luaStep) any { return s.step3DocTable },
		func(s *luaStep) any { return s.step4DocTable },
		func(s *luaStep) any { return s.step5DocTable },
		func(s *luaStep) any { return s.step6DocTable },
		func(s *luaStep) any { return s.step7DocTable },
		func(s *luaStep) any { return s.step8DocTable },
	}
)

// -- capture-only shims ---------------------------------------------------

func (s *luaStep) step0(t bdd.StepTest, _ bdd.Context) { s.invoke(t, nil, nil, nil) }

func (s *luaStep) step1(t bdd.StepTest, _ bdd.Context, a string) {
	s.invoke(t, []string{a}, nil, nil)
}

func (s *luaStep) step2(t bdd.StepTest, _ bdd.Context, a, b string) {
	s.invoke(t, []string{a, b}, nil, nil)
}

func (s *luaStep) step3(t bdd.StepTest, _ bdd.Context, a, b, c string) {
	s.invoke(t, []string{a, b, c}, nil, nil)
}

func (s *luaStep) step4(t bdd.StepTest, _ bdd.Context, a, b, c, d string) {
	s.invoke(t, []string{a, b, c, d}, nil, nil)
}

func (s *luaStep) step5(t bdd.StepTest, _ bdd.Context, a, b, c, d, e string) {
	s.invoke(t, []string{a, b, c, d, e}, nil, nil)
}

func (s *luaStep) step6(t bdd.StepTest, _ bdd.Context, a, b, c, d, e, f string) {
	s.invoke(t, []string{a, b, c, d, e, f}, nil, nil)
}

func (s *luaStep) step7(t bdd.StepTest, _ bdd.Context, a, b, c, d, e, f, g string) {
	s.invoke(t, []string{a, b, c, d, e, f, g}, nil, nil)
}

func (s *luaStep) step8(t bdd.StepTest, _ bdd.Context, a, b, c, d, e, f, g, h string) {
	s.invoke(t, []string{a, b, c, d, e, f, g, h}, nil, nil)
}

// -- doc-string shims -----------------------------------------------------

func (s *luaStep) step0Doc(t bdd.StepTest, _ bdd.Context, doc string) {
	s.invoke(t, nil, &doc, nil)
}

func (s *luaStep) step1Doc(t bdd.StepTest, _ bdd.Context, a string, doc string) {
	s.invoke(t, []string{a}, &doc, nil)
}

func (s *luaStep) step2Doc(t bdd.StepTest, _ bdd.Context, a, b string, doc string) {
	s.invoke(t, []string{a, b}, &doc, nil)
}

func (s *luaStep) step3Doc(t bdd.StepTest, _ bdd.Context, a, b, c string, doc string) {
	s.invoke(t, []string{a, b, c}, &doc, nil)
}

func (s *luaStep) step4Doc(t bdd.StepTest, _ bdd.Context, a, b, c, d string, doc string) {
	s.invoke(t, []string{a, b, c, d}, &doc, nil)
}

func (s *luaStep) step5Doc(t bdd.StepTest, _ bdd.Context, a, b, c, d, e string, doc string) {
	s.invoke(t, []string{a, b, c, d, e}, &doc, nil)
}

func (s *luaStep) step6Doc(t bdd.StepTest, _ bdd.Context, a, b, c, d, e, f string, doc string) {
	s.invoke(t, []string{a, b, c, d, e, f}, &doc, nil)
}

func (s *luaStep) step7Doc(t bdd.StepTest, _ bdd.Context, a, b, c, d, e, f, g string, doc string) {
	s.invoke(t, []string{a, b, c, d, e, f, g}, &doc, nil)
}

func (s *luaStep) step8Doc(t bdd.StepTest, _ bdd.Context, a, b, c, d, e, f, g, h string, doc string) {
	s.invoke(t, []string{a, b, c, d, e, f, g, h}, &doc, nil)
}

// -- data-table shims -----------------------------------------------------

func (s *luaStep) step0Table(t bdd.StepTest, _ bdd.Context, table messages.DataTable) {
	s.invoke(t, nil, nil, &table)
}

func (s *luaStep) step1Table(t bdd.StepTest, _ bdd.Context, a string, table messages.DataTable) {
	s.invoke(t, []string{a}, nil, &table)
}

func (s *luaStep) step2Table(t bdd.StepTest, _ bdd.Context, a, b string, table messages.DataTable) {
	s.invoke(t, []string{a, b}, nil, &table)
}

func (s *luaStep) step3Table(t bdd.StepTest, _ bdd.Context, a, b, c string, table messages.DataTable) {
	s.invoke(t, []string{a, b, c}, nil, &table)
}

func (s *luaStep) step4Table(t bdd.StepTest, _ bdd.Context, a, b, c, d string, table messages.DataTable) {
	s.invoke(t, []string{a, b, c, d}, nil, &table)
}

func (s *luaStep) step5Table(t bdd.StepTest, _ bdd.Context, a, b, c, d, e string, table messages.DataTable) {
	s.invoke(t, []string{a, b, c, d, e}, nil, &table)
}

func (s *luaStep) step6Table(t bdd.StepTest, _ bdd.Context, a, b, c, d, e, f string, table messages.DataTable) {
	s.invoke(t, []string{a, b, c, d, e, f}, nil, &table)
}

func (s *luaStep) step7Table(t bdd.StepTest, _ bdd.Context, a, b, c, d, e, f, g string, table messages.DataTable) {
	s.invoke(t, []string{a, b, c, d, e, f, g}, nil, &table)
}

func (s *luaStep) step8Table(t bdd.StepTest, _ bdd.Context, a, b, c, d, e, f, g, h string, table messages.DataTable) {
	s.invoke(t, []string{a, b, c, d, e, f, g, h}, nil, &table)
}

// -- doc-string + data-table shims ----------------------------------------

func (s *luaStep) step0DocTable(t bdd.StepTest, _ bdd.Context, doc string, table messages.DataTable) {
	s.invoke(t, nil, &doc, &table)
}

func (s *luaStep) step1DocTable(t bdd.StepTest, _ bdd.Context, a string, doc string, table messages.DataTable) {
	s.invoke(t, []string{a}, &doc, &table)
}

func (s *luaStep) step2DocTable(t bdd.StepTest, _ bdd.Context, a, b string, doc string, table messages.DataTable) {
	s.invoke(t, []string{a, b}, &doc, &table)
}

func (s *luaStep) step3DocTable(t bdd.StepTest, _ bdd.Context, a, b, c string, doc string, table messages.DataTable) {
	s.invoke(t, []string{a, b, c}, &doc, &table)
}

func (s *luaStep) step4DocTable(t bdd.StepTest, _ bdd.Context, a, b, c, d string, doc string, table messages.DataTable) {
	s.invoke(t, []string{a, b, c, d}, &doc, &table)
}

func (s *luaStep) step5DocTable(t bdd.StepTest, _ bdd.Context, a, b, c, d, e string, doc string, table messages.DataTable) {
	s.invoke(t, []string{a, b, c, d, e}, &doc, &table)
}

func (s *luaStep) step6DocTable(t bdd.StepTest, _ bdd.Context, a, b, c, d, e, f string, doc string, table messages.DataTable) {
	s.invoke(t, []string{a, b, c, d, e, f}, &doc, &table)
}

func (s *luaStep) step7DocTable(t bdd.StepTest, _ bdd.Context, a, b, c, d, e, f, g string, doc string, table messages.DataTable) {
	s.invoke(t, []string{a, b, c, d, e, f, g}, &doc, &table)
}

func (s *luaStep) step8DocTable(t bdd.StepTest, _ bdd.Context, a, b, c, d, e, f, g, h string, doc string, table messages.DataTable) {
	s.invoke(t, []string{a, b, c, d, e, f, g, h}, &doc, &table)
}

// invoke calls the Lua step function with the captures, optional doc string,
// optional data table, captures print/log output into the step's test log, and
// turns any Lua error or panic into a canonical test failure with the
// traceback and step-expression context.
func (s *luaStep) invoke(t bdd.StepTest, captures []string, doc *string, table *messages.DataTable) {
	if s == nil || s.env == nil || s.fn == nil {
		t.Fatalf("bdd/lua: step %q is not bound to a Lua environment", s.expr)

		return
	}

	L := s.env.L

	prevStdout := s.env.Stdout()
	s.env.SetStdout(testLogWriter{t: t})
	defer s.env.SetStdout(prevStdout)

	prevLogger := slog.Default()
	slog.SetDefault(slog.New(testLogHandler{t: t}))
	defer slog.SetDefault(prevLogger)

	err := hexlua.Protect(s.expr, func() error {
		args := make([]glua.LValue, 0, len(captures)+2)

		for _, capture := range captures {
			args = append(args, glua.LString(capture))
		}

		if doc != nil {
			args = append(args, glua.LString(*doc))
		}

		if table != nil {
			args = append(args, dataTableToLua(L, *table))
		}

		return hexlua.CallProtected(L, s.fn, 0, s.expr, args...)
	})
	if err != nil {
		reporter := s.reporter
		if reporter == nil {
			reporter = log.ReportError
		}

		report := log.NewErrorReport(context.Background(), err)
		report.LogMessage = "bdd/lua: step failed"
		report.Operation = "bdd.step"
		report.Cause = err
		report.Stack = []byte(hexlua.TracebackOf(err))
		report.LocalAttrs = []log.Attr{log.String("bdd.step", s.expr)}
		reporter(context.Background(), report)

		t.Fatalf("bdd/lua: step %q failed: %s", s.expr, stepFailureReport(err))
	}
}

// stepFailureReport renders a canonical step failure with its local traceback
// and stable code/kind/message/fields/attrs context for diagnostics.
func stepFailureReport(err error) string {
	info := hexlua.ErrorInfoOf(err)
	report := hexlua.Report(err)

	if info.Code == "" && info.Kind == "" {
		return report
	}

	var b strings.Builder

	fmt.Fprintf(&b, "%s [code=%s kind=%s]", report, info.Code, info.Kind)

	_, hasModelAttr := info.Attrs["model"]
	_, hasActionAttr := info.Attrs["action"]
	if (info.Model != "" || info.Action != "") && (!hasModelAttr || !hasActionAttr) {
		fmt.Fprintf(&b, "\nmodel: %s action: %s", info.Model, info.Action)
	}

	appendStepFailureFields(&b, info)
	appendStepFailureValues(&b, "attrs", info.Attrs)
	appendStepFailureValues(&b, "details", info.Details)

	return b.String()
}

func appendStepFailureFields(b *strings.Builder, info hexlua.ErrorInfo) {
	if len(info.Fields) == 0 {
		return
	}

	items := make([]string, 0, len(info.Fields))
	for _, field := range info.Fields {
		label := field.Field
		if label == "" && len(field.Path) > 0 {
			label = strings.Join(field.Path, ".")
		}

		if field.Code != "" {
			label += "(" + field.Code + ")"
		}

		if field.Message != "" {
			label += ": " + field.Message
		}

		items = append(items, label)
	}

	b.WriteString("\nfields: ")
	b.WriteString(strings.Join(items, "; "))
}

func appendStepFailureValues(b *strings.Builder, label string, values map[string]any) {
	if len(values) == 0 {
		return
	}

	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}

	sort.Strings(keys)

	parts := make([]string, 0, len(keys))
	for _, key := range keys {
		parts = append(parts, key+"="+fmt.Sprint(values[key]))
	}

	b.WriteString("\n")
	b.WriteString(label)
	b.WriteString(": ")
	b.WriteString(strings.Join(parts, " "))
}

// dataTableToLua converts a Gherkin data table into a Lua array of arrays:
// rows keep document order and each row's cells are strings in cell order.
func dataTableToLua(L *glua.LState, table messages.DataTable) *glua.LTable {
	rows := L.NewTable()

	for _, row := range table.Rows {
		cells := L.NewTable()

		if row != nil {
			for _, cell := range row.Cells {
				value := ""
				if cell != nil {
					value = cell.Value
				}

				cells.Append(glua.LString(value))
			}
		}

		rows.Append(cells)
	}

	return rows
}

// testLogWriter routes Lua print output into the active step's test log.
type testLogWriter struct {
	t bdd.StepTest
}

func (w testLogWriter) Write(p []byte) (int, error) {
	text := strings.TrimSuffix(string(p), "\n")

	for _, line := range strings.Split(text, "\n") {
		w.t.Log(line)
	}

	return len(p), nil
}

// testLogHandler routes hex/log (slog.Default) records from a Lua step into
// the active step's test log while the step runs.
type testLogHandler struct {
	t bdd.StepTest
}

func (h testLogHandler) Enabled(context.Context, slog.Level) bool { return true }

func (h testLogHandler) Handle(_ context.Context, record slog.Record) error {
	var b strings.Builder

	b.WriteString(record.Message)

	record.Attrs(func(attr slog.Attr) bool {
		fmt.Fprintf(&b, " %s=%v", attr.Key, attr.Value.Any())

		return true
	})

	h.t.Log(b.String())

	return nil
}

func (h testLogHandler) WithAttrs([]slog.Attr) slog.Handler { return h }

func (h testLogHandler) WithGroup(string) slog.Handler { return h }

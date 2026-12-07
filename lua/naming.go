package lua

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
)

// luaNamePattern matches the identifiers the Lua-visible surface may use:
// lower-case ASCII, digits allowed after the first letter, and underscores
// only between non-empty segments. It accepts "i18n", "is_test",
// "string_slice" and "query_one"; it rejects "stringSlice", "QueryOne" and
// leading, trailing or doubled underscores.
//
// Go names stay idiomatic ("stringSlice"); the descriptor spells the Lua
// surface in snake_case ("string_slice"). ADR-0026 records the rule.
var luaNamePattern = regexp.MustCompile(`^[a-z][a-z0-9]*(?:_[a-z0-9]+)*$`)

// Validate reports whether every Lua-visible identifier on the module is
// snake_case: the module name, its function names, module field names,
// function parameter names, auxiliary record names and record field names.
//
// The rule is part of the Lua API (ADR-0026): a descriptor that violates it
// would generate a Teal stub and a runtime module whose surface disagrees
// with every other hex module. Render and Install both call Validate, so the
// generator and the runtime reject the same descriptors. All violations are
// reported together, each naming the offending identifier.
//
// Validate checks the Lua-visible names plus the one variadic type rule; the
// generator has separate checks for missing names and types. A function's
// variadic type is a Teal type string rather than a Lua-visible identifier, so
// the snake_case rule does not apply to it; a declared-but-blank type is still
// a descriptor error.
func (m *Module) Validate() error {
	if m == nil {
		return errors.New("lua: validate nil module")
	}

	var errs []error

	check := func(where, name string) {
		if !luaNamePattern.MatchString(name) {
			errs = append(errs, fmt.Errorf("lua: %s %q is not snake_case", where, name))
		}
	}

	if !luaNamePattern.MatchString(m.Name) {
		errs = append(errs, fmt.Errorf("lua: module name %q is not snake_case", m.Name))
	}

	for _, field := range m.fields {
		check(fmt.Sprintf("module %q field", m.Name), field.Name)
	}

	for _, fn := range m.funcs {
		check(fmt.Sprintf("module %q function", m.Name), fn.Name)

		for _, param := range fn.Params {
			check(fmt.Sprintf("module %q function %q parameter", m.Name, fn.Name), param.Name)
		}

		if fn.VariadicType != "" && strings.TrimSpace(fn.VariadicType) == "" {
			errs = append(errs, fmt.Errorf("lua: module %q function %q variadic type is blank", m.Name, fn.Name))
		}
	}

	for _, rec := range m.records {
		check(fmt.Sprintf("module %q record", m.Name), rec.Name)

		for _, field := range rec.Fields {
			check(fmt.Sprintf("module %q record %q field", m.Name, rec.Name), field.Name)
		}
	}

	return errors.Join(errs...)
}

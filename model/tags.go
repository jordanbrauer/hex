package model

import (
	"fmt"
	"reflect"
	"strings"
	"unicode"
)

// modelTag is the parsed content of a field's model struct tag.
type modelTag struct {
	Skip      bool
	Primary   bool
	Readonly  bool
	Transient bool
	Relation  *rawRelation
}

type rawRelation struct {
	kind     RelationKind
	value    string
	hasValue bool
}

// parseModelTag parses the model tag contract. Only the "model" key is
// consulted; generic serialization tags are deliberately never read here.
func parseModelTag(tag reflect.StructTag) (modelTag, error) {
	raw, ok := tag.Lookup("model")
	if !ok || strings.TrimSpace(raw) == "" {
		return modelTag{}, nil
	}

	raw = strings.TrimSpace(raw)
	if raw == "-" {
		return modelTag{Skip: true}, nil
	}

	var (
		parsed modelTag
		seen   = make(map[string]bool)
	)

	for _, part := range strings.Split(raw, ",") {
		if err := applyModelToken(&parsed, seen, raw, strings.TrimSpace(part)); err != nil {
			return modelTag{}, err
		}
	}

	if err := validateModelTagCombination(parsed, raw); err != nil {
		return modelTag{}, err
	}

	return parsed, nil
}

func applyModelToken(parsed *modelTag, seen map[string]bool, raw, token string) error {
	if token == "" {
		return fmt.Errorf("invalid model tag %q: empty directive", raw)
	}

	if token == "-" {
		return fmt.Errorf("invalid model tag %q: '-' must be used alone", raw)
	}

	name, value, hasValue := strings.Cut(token, "=")

	switch {
	case isModelFlag(name):
		return applyModelFlag(parsed, seen, raw, name, hasValue)
	case isRelationDirective(name):
		return applyModelRelation(parsed, seen, raw, name, value, hasValue)
	default:
		return fmt.Errorf("invalid model tag %q: unknown directive %q", raw, token)
	}
}

func isModelFlag(name string) bool {
	switch name {
	case "primary", "readonly", "immutable", "transient":
		return true
	default:
		return false
	}
}

func isRelationDirective(name string) bool {
	switch name {
	case "belongs_to", "has_many", "many_to_many":
		return true
	default:
		return false
	}
}

func applyModelFlag(parsed *modelTag, seen map[string]bool, raw, name string, hasValue bool) error {
	if hasValue {
		return fmt.Errorf("invalid model tag %q: %s does not take a value", raw, name)
	}

	if seen[name] {
		return fmt.Errorf("invalid model tag %q: duplicate %s", raw, name)
	}

	seen[name] = true

	switch name {
	case "primary":
		parsed.Primary = true
	case "transient":
		parsed.Transient = true
	case "readonly", "immutable":
		if parsed.Readonly {
			return fmt.Errorf("invalid model tag %q: duplicate readonly/immutable", raw)
		}

		parsed.Readonly = true
	}

	return nil
}

func applyModelRelation(parsed *modelTag, seen map[string]bool, raw, name, value string, hasValue bool) error {
	if seen[name] {
		return fmt.Errorf("invalid model tag %q: duplicate %s", raw, name)
	}

	if hasValue && strings.TrimSpace(value) == "" {
		return fmt.Errorf("invalid model tag %q: %s requires a non-empty value after '='", raw, name)
	}

	if parsed.Relation != nil {
		return fmt.Errorf("invalid model tag %q: only one relation kind is allowed per field", raw)
	}

	seen[name] = true
	parsed.Relation = &rawRelation{
		kind:     RelationKind(name),
		value:    strings.TrimSpace(value),
		hasValue: hasValue,
	}

	return nil
}

func validateModelTagCombination(parsed modelTag, raw string) error {
	switch {
	case parsed.Primary && parsed.Transient:
		return fmt.Errorf("invalid model tag %q: primary cannot be transient", raw)
	case parsed.Primary && parsed.Relation != nil:
		return fmt.Errorf("invalid model tag %q: primary cannot be a relation", raw)
	case parsed.Readonly && parsed.Transient:
		return fmt.Errorf("invalid model tag %q: readonly cannot be transient", raw)
	case parsed.Readonly && parsed.Relation != nil:
		return fmt.Errorf("invalid model tag %q: readonly cannot be a relation", raw)
	case parsed.Transient && parsed.Relation != nil:
		return fmt.Errorf("invalid model tag %q: transient cannot be a relation", raw)
	default:
		return nil
	}
}

// parseSurface resolves a field's surface name and visibility from one of the
// httpx, lua, cli, or db tags. Missing or empty tags default to defaultName.
func parseSurface(tag reflect.StructTag, key, defaultName string) (Surface, error) {
	raw, ok := tag.Lookup(key)
	if !ok || raw == "" {
		return Surface{Name: defaultName, Visible: true}, nil
	}

	if raw == "-" {
		return Surface{Visible: false}, nil
	}

	if !validSurfaceName(raw) {
		return Surface{}, fmt.Errorf("invalid %s tag %q: expected a name or '-'", key, raw)
	}

	return Surface{Name: raw, Visible: true}, nil
}

// parseQuerySurface resolves the default-deny query tag. A missing or empty
// tag, or "-", hides the field from query allowlisting; any other value must
// be a valid surface name.
func parseQuerySurface(tag reflect.StructTag) (Surface, error) {
	raw, ok := tag.Lookup("query")
	if !ok || raw == "" || raw == "-" {
		return Surface{Visible: false}, nil
	}

	if !validSurfaceName(raw) {
		return Surface{}, fmt.Errorf("invalid query tag %q: expected a name or '-'", raw)
	}

	return Surface{Name: raw, Visible: true}, nil
}

// validSurfaceName accepts non-empty surface identifiers without whitespace,
// commas, or '=', and rejects a leading '-'. Names may use snake_case,
// kebab-case, or simple custom tokens; relation keys are stricter.
func validSurfaceName(name string) bool {
	if name == "" || name[0] == '-' {
		return false
	}

	for _, r := range name {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' || r == '-' {
			continue
		}

		return false
	}

	return true
}

// validSnakeName reports whether name is a lowercase snake_case identifier
// starting with a letter.
func validSnakeName(name string) bool {
	if name == "" || name[0] < 'a' || name[0] > 'z' {
		return false
	}

	for _, r := range name {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '_' {
			continue
		}

		return false
	}

	return true
}

// parseValidateRules parses the validate tag's comma-separated rule syntax
// into ordered ValidationRule values. It checks rule names and argument
// syntax; type compatibility and zog schema construction happen during
// reflection.
func parseValidateRules(tag reflect.StructTag) ([]ValidationRule, error) {
	raw, ok := tag.Lookup("validate")
	if !ok || strings.TrimSpace(raw) == "" {
		return nil, nil
	}

	var rules []ValidationRule

	for _, part := range strings.Split(raw, ",") {
		rule, err := parseValidateRule(raw, strings.TrimSpace(part))
		if err != nil {
			return nil, err
		}

		rules = append(rules, rule)
	}

	return rules, nil
}

func parseValidateRule(raw, token string) (ValidationRule, error) {
	if token == "" {
		return ValidationRule{}, fmt.Errorf("invalid validate tag %q: empty rule", raw)
	}

	name, value, hasValue := strings.Cut(token, "=")
	name = strings.TrimSpace(name)
	value = strings.TrimSpace(value)

	switch name {
	case "required", "email", "url", "uuid":
		if hasValue {
			return ValidationRule{}, fmt.Errorf("invalid validate rule %q: %s does not take a value", token, name)
		}

		return ValidationRule{Name: name}, nil

	case "min", "max", "len", "gte", "gt", "lte", "lt", "eq", "oneof":
		if !hasValue || value == "" {
			return ValidationRule{}, fmt.Errorf("invalid validate rule %q: %s requires a value", token, name)
		}

		return ValidationRule{Name: name, Value: value}, nil

	default:
		return ValidationRule{}, fmt.Errorf("invalid validate rule %q: unknown rule %q", token, name)
	}
}

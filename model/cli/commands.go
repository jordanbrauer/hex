package modelcli

import (
	"fmt"
	"reflect"

	"github.com/spf13/cobra"

	"github.com/jordanbrauer/hex/model"
	"github.com/jordanbrauer/hex/model/internal/clifield"
)

// actionPlan is the immutable command/flag/binding plan for one projected
// model action.
type actionPlan struct {
	schema      *model.ModelSchema
	action      model.Action
	commandName string
	primary     model.Field
	primaryName string
	flags       []flagSpec
	scalarArg   bool
}

func buildActionPlan(
	schema *model.ModelSchema,
	action model.Action,
	commandName string,
) (actionPlan, error) {
	primary, ok := schema.Primary()
	if !ok {
		return actionPlan{}, fmt.Errorf("model %s has no primary field", schema.Name())
	}

	primaryName := primary.Name
	if primary.CLI.Visible && primary.CLI.Name != "" {
		primaryName = primary.CLI.Name
	}

	plan := actionPlan{
		schema:      schema,
		action:      action,
		commandName: commandName,
		primary:     primary,
		primaryName: primaryName,
	}

	switch action.Kind {
	case model.ActionKindIndex:
		flags, err := indexFlagSpecs()
		if err != nil {
			return actionPlan{}, err
		}

		plan.flags = flags
	case model.ActionKindShow:
		flags, err := showFlagSpecs()
		if err != nil {
			return actionPlan{}, err
		}

		plan.flags = flags
	case model.ActionKindDestroy:
	case model.ActionKindStore:
		flags, err := modelFlagSpecs(schema, true)
		if err != nil {
			return actionPlan{}, err
		}

		plan.flags = flags
	case model.ActionKindUpdate:
		flags, err := modelFlagSpecs(schema, false)
		if err != nil {
			return actionPlan{}, err
		}

		plan.flags = flags
	case model.ActionKindCustom:
		scalarArg, flags, err := customInputPlan(schema, action)
		if err != nil {
			return actionPlan{}, err
		}

		plan.scalarArg = scalarArg
		plan.flags = flags
	default:
		return actionPlan{}, fmt.Errorf("unsupported action kind %q", action.Kind)
	}

	if err := validateFlagNames(plan.flags); err != nil {
		return actionPlan{}, err
	}

	return plan, nil
}

func indexFlagSpecs() ([]flagSpec, error) {
	limit, err := newFlagSpec("limit", []int{0}, reflect.TypeFor[int](),
		"Maximum number of records to return.")
	if err != nil {
		return nil, err
	}

	offset, err := newFlagSpec("offset", []int{1}, reflect.TypeFor[int](),
		"Number of records to skip.")
	if err != nil {
		return nil, err
	}

	filter, err := newFlagSpec("filter", []int{2}, reflect.TypeFor[[]string](),
		"Filter by an allowlisted query field as name=value (repeatable).")
	if err != nil {
		return nil, err
	}

	sort, err := newFlagSpec("sort", []int{3}, reflect.TypeFor[[]string](),
		"Sort by an allowlisted query field; prefix with '-' for descending (repeatable).")
	if err != nil {
		return nil, err
	}

	include, err := newFlagSpec("include", []int{4}, reflect.TypeFor[[]string](),
		"Eager-load a declared relation (repeatable).")
	if err != nil {
		return nil, err
	}

	return []flagSpec{limit, offset, filter, sort, include}, nil
}

func showFlagSpecs() ([]flagSpec, error) {
	include, err := newFlagSpec("include", []int{0}, reflect.TypeFor[[]string](),
		"Eager-load a declared relation (repeatable).")
	if err != nil {
		return nil, err
	}

	return []flagSpec{include}, nil
}

func modelFlagSpecs(schema *model.ModelSchema, includePrimary bool) ([]flagSpec, error) {
	fields := schema.Fields()
	specs := make([]flagSpec, 0, len(fields))

	for _, field := range fields {
		if !field.CLI.Visible || field.Readonly || field.Transient || field.Relation != nil {
			continue
		}

		if !includePrimary && field.Primary {
			continue
		}

		name := field.CLI.Name
		if name == "" {
			name = field.Name
		}

		spec, err := newFlagSpec(name, field.Path, field.Type,
			fmt.Sprintf("Set %s on %s.", name, schema.Name()))
		if err != nil {
			return nil, err
		}

		specs = append(specs, spec)
	}

	return specs, nil
}

// customInputPlan classifies a custom action's input as either a single
// positional value (scalar, slice, time, bytes, map, or pointer-to-scalar) or
// a struct expressed as flags.
func customInputPlan(
	schema *model.ModelSchema,
	action model.Action,
) (bool, []flagSpec, error) {
	inputType := action.InputType
	if inputType == nil {
		return false, nil, fmt.Errorf("custom action has no input type")
	}

	base := baseType(inputType)
	if base == nil {
		return false, nil, fmt.Errorf("custom action has no input type")
	}

	if base.Kind() != reflect.Struct || base == timeType {
		return true, nil, nil
	}

	if base.NumField() == 0 {
		return false, nil, nil
	}

	fields, err := clifield.ReflectStruct(base)
	if err != nil {
		return false, nil, err
	}

	specs := make([]flagSpec, 0, len(fields))

	for _, field := range fields {
		spec, err := newFlagSpec(field.Name, field.Path, field.Type,
			fmt.Sprintf("Set %s.", field.Name))
		if err != nil {
			return false, nil, fmt.Errorf("model %s action %s input: %w",
				schema.Name(), action.Name, err)
		}

		specs = append(specs, spec)
	}

	return false, specs, nil
}

func validateFlagNames(specs []flagSpec) error {
	seen := make(map[string]bool, len(specs))
	for _, spec := range specs {
		if seen[spec.name] {
			return fmt.Errorf("duplicate flag name %q", spec.name)
		}

		seen[spec.name] = true
	}

	return nil
}

func (a *Adapter) buildCommand(plan actionPlan) *cobra.Command {
	cmd := &cobra.Command{
		Use:   commandUse(plan),
		Short: actionShort(plan.schema, plan.action),
		Args:  commandArgs(plan),
	}

	registerFlags(cmd.Flags(), plan.flags)

	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		return a.invoke(cmd, plan, args)
	}

	return cmd
}

func commandUse(plan actionPlan) string {
	if plan.scalarArg {
		return plan.commandName + " <value>"
	}

	switch plan.action.Kind {
	case model.ActionKindShow, model.ActionKindUpdate, model.ActionKindDestroy:
		return plan.commandName + " <" + plan.primaryName + ">"
	default:
		return plan.commandName
	}
}

func commandArgs(plan actionPlan) cobra.PositionalArgs {
	switch plan.action.Kind {
	case model.ActionKindShow, model.ActionKindUpdate, model.ActionKindDestroy:
		return exactArgs(plan.schema, plan.action, plan.primaryName)
	case model.ActionKindCustom:
		if plan.scalarArg {
			return exactArgs(plan.schema, plan.action, "value")
		}
	}

	return noArgs(plan.schema, plan.action)
}

func exactArgs(schema *model.ModelSchema, action model.Action, label string) cobra.PositionalArgs {
	return func(_ *cobra.Command, args []string) error {
		switch len(args) {
		case 0:
			return fmt.Errorf("model %s action %s: argument %q is required",
				schema.Name(), action.Name, label)
		case 1:
			return nil
		default:
			return fmt.Errorf("model %s action %s: expected 1 argument, got %d",
				schema.Name(), action.Name, len(args))
		}
	}
}

func noArgs(schema *model.ModelSchema, action model.Action) cobra.PositionalArgs {
	return func(_ *cobra.Command, args []string) error {
		if len(args) > 0 {
			return fmt.Errorf("model %s action %s: unexpected argument %q",
				schema.Name(), action.Name, args[0])
		}

		return nil
	}
}

func actionShort(schema *model.ModelSchema, action model.Action) string {
	if action.Description != "" {
		return action.Description
	}

	switch action.Kind {
	case model.ActionKindIndex:
		return "List " + schema.Collection()
	case model.ActionKindShow:
		return "Get a " + schema.Name()
	case model.ActionKindStore:
		return "Create a " + schema.Name()
	case model.ActionKindUpdate:
		return "Update a " + schema.Name()
	case model.ActionKindDestroy:
		return "Delete a " + schema.Name()
	default:
		return "Run " + action.Name + " on " + schema.Name()
	}
}

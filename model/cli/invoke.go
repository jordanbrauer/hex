package modelcli

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strings"

	"github.com/spf13/cobra"

	"github.com/jordanbrauer/hex/model"
	"github.com/jordanbrauer/hex/model/internal/clifield"
)

func (a *Adapter) invoke(cmd *cobra.Command, plan actionPlan, args []string) error {
	input, err := bindInput(cmd, plan, args)
	if err != nil {
		return actionContextError(plan.schema, plan.action, err)
	}

	output, err := a.dispatcher.Invoke(cmd.Context(), model.Invocation{
		Model:  plan.schema.Name(),
		Action: plan.action.Name,
		Input:  input,
	})
	if err != nil {
		return err
	}

	encoded, err := a.encodeValue(reflect.ValueOf(output))
	if err != nil {
		return actionContextError(plan.schema, plan.action, fmt.Errorf("encode result: %w", err))
	}

	encoder := json.NewEncoder(cmd.OutOrStdout())
	encoder.SetEscapeHTML(false)

	if err := encoder.Encode(encoded); err != nil {
		return actionContextError(plan.schema, plan.action, fmt.Errorf("write result: %w", err))
	}

	return nil
}

func bindInput(cmd *cobra.Command, plan actionPlan, args []string) (any, error) {
	switch plan.action.Kind {
	case model.ActionKindIndex:
		return bindIndex(cmd, plan)
	case model.ActionKindShow:
		return bindShow(cmd, plan, args)
	case model.ActionKindDestroy:
		return bindPrimary(plan, args)
	case model.ActionKindStore:
		return bindModel(cmd, plan, "")
	case model.ActionKindUpdate:
		return bindModel(cmd, plan, args[0])
	case model.ActionKindCustom:
		return bindCustom(cmd, plan, args)
	default:
		return nil, fmt.Errorf("unsupported action kind %q", plan.action.Kind)
	}
}

type indexCLIParams struct {
	Limit   int
	Offset  int
	Filter  []string
	Sort    []string
	Include []string
}

func bindIndex(cmd *cobra.Command, plan actionPlan) (any, error) {
	var params indexCLIParams
	if err := bindFlags(cmd, reflect.ValueOf(&params).Elem(), plan.flags); err != nil {
		return nil, err
	}

	out := map[string]any{"limit": params.Limit, "offset": params.Offset}

	filters, err := bindCLIFilters(params.Filter, plan.schema)
	if err != nil {
		return nil, err
	}
	if len(filters) > 0 {
		out["filters"] = filters
	}

	sorts, err := bindCLISorts(params.Sort, plan.schema)
	if err != nil {
		return nil, err
	}
	if len(sorts) > 0 {
		out["sorts"] = sorts
	}

	includes, err := validateCLIIncludes(params.Include, plan.schema)
	if err != nil {
		return nil, err
	}
	if len(includes) > 0 {
		out["include"] = includes
	}

	return out, nil
}

func bindCLIFilters(values []string, schema *model.ModelSchema) (map[string]any, error) {
	filters := make(map[string]any, len(values))
	for _, raw := range values {
		name, text, ok := strings.Cut(raw, "=")
		if !ok || name == "" {
			return nil, fmt.Errorf("flag %q: expected name=value, got %q", "filter", raw)
		}

		field, ok := schema.QueryField(name)
		if !ok {
			return nil, fmt.Errorf("flag %q: field %q is not allowlisted by a query tag", "filter", name)
		}

		target := reflect.New(field.Type).Elem()
		if err := assignText(target, text); err != nil {
			return nil, fmt.Errorf("flag %q: %s: %w", "filter", name, err)
		}

		filters[field.Name] = target.Interface()
	}

	return filters, nil
}

func bindCLISorts(values []string, schema *model.ModelSchema) ([]string, error) {
	sorts := make([]string, 0, len(values))
	for _, raw := range values {
		descending := strings.HasPrefix(raw, "-")
		name := strings.TrimPrefix(raw, "-")
		if name == "" {
			return nil, fmt.Errorf("flag %q: sort field is empty", "sort")
		}

		field, ok := schema.QueryField(name)
		if !ok {
			return nil, fmt.Errorf("flag %q: field %q is not allowlisted by a query tag", "sort", name)
		}

		if descending {
			sorts = append(sorts, "-"+field.Name)
		} else {
			sorts = append(sorts, field.Name)
		}
	}

	return sorts, nil
}

func validateCLIIncludes(values []string, schema *model.ModelSchema) ([]string, error) {
	includes := make([]string, 0, len(values))
	for _, path := range values {
		if err := schema.ValidateQueryRelation(path); err != nil {
			return nil, fmt.Errorf("flag %q: %w", "include", err)
		}

		includes = append(includes, path)
	}

	return includes, nil
}

func bindShow(cmd *cobra.Command, plan actionPlan, args []string) (any, error) {
	if len(args) != 1 {
		return nil, fmt.Errorf("argument %q is required", plan.primaryName)
	}

	target := reflect.New(plan.primary.Type).Elem()
	if err := assignText(target, args[0]); err != nil {
		return nil, fmt.Errorf("argument %q: %w", plan.primaryName, err)
	}

	var params struct {
		Include []string
	}
	if err := bindFlags(cmd, reflect.ValueOf(&params).Elem(), plan.flags); err != nil {
		return nil, err
	}

	includes, err := validateCLIIncludes(params.Include, plan.schema)
	if err != nil {
		return nil, err
	}

	out := map[string]any{plan.primary.GoName: target.Interface()}
	if len(includes) > 0 {
		out["Include"] = includes
	}

	return out, nil
}

func bindPrimary(plan actionPlan, args []string) (any, error) {
	if len(args) != 1 {
		return nil, fmt.Errorf("argument %q is required", plan.primaryName)
	}

	target := reflect.New(plan.primary.Type).Elem()
	if err := assignText(target, args[0]); err != nil {
		return nil, fmt.Errorf("argument %q: %w", plan.primaryName, err)
	}

	return target.Interface(), nil
}

func bindModel(cmd *cobra.Command, plan actionPlan, primaryArg string) (any, error) {
	target := reflect.New(plan.schema.Type()).Elem()
	if err := bindFlags(cmd, target, plan.flags); err != nil {
		return nil, err
	}

	if plan.action.Kind == model.ActionKindUpdate {
		if err := bindUpdatePrimary(plan, target, primaryArg); err != nil {
			return nil, err
		}
	}

	return target.Interface(), nil
}

func bindUpdatePrimary(plan actionPlan, target reflect.Value, raw string) error {
	dst, err := clifield.SettableAt(target, plan.primary.Path)
	if err != nil {
		return fmt.Errorf("argument %q: %w", plan.primaryName, err)
	}

	if err := assignText(dst, raw); err != nil {
		return fmt.Errorf("argument %q: %w", plan.primaryName, err)
	}

	return nil
}

func bindCustom(cmd *cobra.Command, plan actionPlan, args []string) (any, error) {
	inputType := plan.action.InputType
	if inputType == nil {
		return nil, fmt.Errorf("action %s has no input type", plan.action.Name)
	}

	if plan.scalarArg {
		return bindCustomScalar(inputType, args)
	}

	base := baseType(inputType)
	if inputType.Kind() == reflect.Pointer {
		holder := reflect.New(base)
		if err := bindFlags(cmd, holder.Elem(), plan.flags); err != nil {
			return nil, err
		}

		return holder.Interface(), nil
	}

	target := reflect.New(base).Elem()
	if err := bindFlags(cmd, target, plan.flags); err != nil {
		return nil, err
	}

	return target.Interface(), nil
}

func bindCustomScalar(inputType reflect.Type, args []string) (any, error) {
	if len(args) != 1 {
		return nil, fmt.Errorf("argument %q is required", "value")
	}

	if inputType.Kind() == reflect.Pointer {
		holder := reflect.New(baseType(inputType))
		if err := assignText(holder.Elem(), args[0]); err != nil {
			return nil, fmt.Errorf("argument %q: %w", "value", err)
		}

		return holder.Interface(), nil
	}

	target := reflect.New(inputType).Elem()
	if err := assignText(target, args[0]); err != nil {
		return nil, fmt.Errorf("argument %q: %w", "value", err)
	}

	return target.Interface(), nil
}

func actionContextError(schema *model.ModelSchema, action model.Action, err error) error {
	return fmt.Errorf("model %s action %s: %w", schema.Name(), action.Name, err)
}

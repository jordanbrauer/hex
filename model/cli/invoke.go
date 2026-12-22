package modelcli

import (
	"encoding/json"
	"fmt"
	"reflect"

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
	case model.ActionKindShow, model.ActionKindDestroy:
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

func bindIndex(cmd *cobra.Command, plan actionPlan) (any, error) {
	var params struct {
		Limit  int
		Offset int
	}

	target := reflect.ValueOf(&params).Elem()
	if err := bindFlags(cmd, target, plan.flags); err != nil {
		return nil, err
	}

	return map[string]any{"limit": params.Limit, "offset": params.Offset}, nil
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

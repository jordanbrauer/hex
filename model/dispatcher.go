package model

import (
	"context"
	"reflect"

	"github.com/jordanbrauer/hex/errors"
)

// Invocation identifies one model action call. Model is the registered Go
// model name (ModelSchema.Name), Action is the action name, and Input is the
// typed input value or primary ID value expected by that action.
type Invocation struct {
	Model  string
	Action string
	Input  any
}

// ActionCall is the resolved call passed through dispatcher interceptors and
// into the action handler boundary. Input is already coerced to Action.InputType
// and validated.
type ActionCall struct {
	Model  *ModelSchema
	Action Action
	Input  any
}

// ExecuteFunc is the next stage in an intercepted action execution.
type ExecuteFunc func(ctx context.Context, call ActionCall) (any, error)

// Interceptor wraps action execution after input coercion, validation, and the
// policy check. The built-in lifecycle pipeline (transactions and hooks) runs
// inside the innermost execute boundary, so interceptors wrap the whole
// lifecycle and see its returned output or error.
type Interceptor interface {
	Intercept(ctx context.Context, call ActionCall, next ExecuteFunc) (any, error)
}

// InterceptorFunc adapts a function to the Interceptor interface.
type InterceptorFunc func(ctx context.Context, call ActionCall, next ExecuteFunc) (any, error)

// Intercept calls f.
func (f InterceptorFunc) Intercept(ctx context.Context, call ActionCall, next ExecuteFunc) (any, error) {
	return f(ctx, call, next)
}

// DispatcherOption configures a Dispatcher.
type DispatcherOption func(*Dispatcher)

// WithInterceptor appends an action execution interceptor. Interceptors run in
// registration order around the lifecycle and handler boundary, after
// validation and the policy check.
func WithInterceptor(interceptor Interceptor) DispatcherOption {
	return func(dispatcher *Dispatcher) {
		if interceptor != nil {
			dispatcher.interceptors = append(dispatcher.interceptors, interceptor)
		}
	}
}

// Dispatcher is the transport-neutral action dispatcher every surface adapter
// calls. It resolves model/action metadata from the catalog, coerces and
// validates input, and returns the action's typed output or a structured model
// error with model/action context.
type Dispatcher struct {
	catalog      *Catalog
	interceptors []Interceptor
}

// NewDispatcher builds a dispatcher over a model catalog.
func NewDispatcher(catalog *Catalog, opts ...DispatcherOption) (*Dispatcher, error) {
	if catalog == nil {
		return nil, errors.New(errors.CodeInternal, "model: nil catalog")
	}

	dispatcher := &Dispatcher{catalog: catalog}
	for _, opt := range opts {
		if opt != nil {
			opt(dispatcher)
		}
	}

	return dispatcher, nil
}

// Invoke resolves inv.Model and inv.Action, validates the input, calls the
// model policy when configured, and runs the transaction/hook lifecycle and
// action handler through any configured interceptors. The returned output is
// the action's concrete typed Go value (for example Widget, []Widget, or a
// custom action's Out type).
func (d *Dispatcher) Invoke(ctx context.Context, inv Invocation) (any, error) {
	if d == nil || d.catalog == nil {
		return nil, contextualizeError(inv.Model, inv.Action,
			errors.New(errors.CodeInternal, "model: dispatcher has no catalog"))
	}

	if ctx == nil {
		ctx = context.Background()
	}

	schema, ok := d.catalog.SchemaByName(inv.Model)
	if !ok {
		return nil, contextualizeError(inv.Model, inv.Action,
			errors.Newf(errors.CodeNotFound, "model %q is not registered", inv.Model))
	}

	action, ok := schema.Action(inv.Action)
	if !ok {
		return nil, contextualizeError(schema.Name(), inv.Action,
			errors.Newf(errors.CodeNotFound, "action %q is not defined", inv.Action))
	}

	input, err := coerceInput(schema, action, inv.Input)
	if err != nil {
		return nil, contextualizeError(schema.Name(), action.Name, err)
	}

	if err := validateActionInput(schema, action, input); err != nil {
		return nil, err
	}

	if err := authorizeAction(ctx, schema, action, input); err != nil {
		return nil, contextualizeError(schema.Name(), action.Name, err)
	}

	call := ActionCall{Model: schema, Action: action, Input: input}
	execute := func(ctx context.Context, call ActionCall) (any, error) {
		return runActionLifecycle(ctx, call, func(ctx context.Context, call ActionCall) (any, error) {
			return call.Action.handler(ctx, call.Input)
		})
	}

	next := execute
	for i := len(d.interceptors) - 1; i >= 0; i-- {
		interceptor := d.interceptors[i]
		downstream := next
		next = func(ctx context.Context, call ActionCall) (any, error) {
			return interceptor.Intercept(ctx, call, downstream)
		}
	}

	output, err := next(ctx, call)
	if err != nil {
		return nil, contextualizeError(schema.Name(), action.Name, err)
	}

	return output, nil
}

// InvokeAs invokes an action and asserts its typed output as Out.
func InvokeAs[Out any](ctx context.Context, dispatcher *Dispatcher, inv Invocation) (Out, error) {
	var zero Out

	raw, err := dispatcher.Invoke(ctx, inv)
	if err != nil {
		return zero, err
	}

	output, ok := raw.(Out)
	if !ok {
		return zero, contextualizeError(inv.Model, inv.Action,
			errors.Newf(errors.CodeInternal, "action output has type %T, want %T", raw, zero))
	}

	return output, nil
}

func coerceInput(schema *ModelSchema, action Action, input any) (any, error) {
	target := action.InputType
	if target == nil {
		return nil, errors.Newf(errors.CodeInvalidArgument,
			"action %q has no input type", action.Name)
	}

	if action.Kind == ActionKindIndex {
		if input == nil {
			return indexInput{}, nil
		}

		coerced, err := coerceIndexInput(input)
		if err != nil {
			return nil, errors.Newf(errors.CodeInvalidArgument, "action %q: %v", action.Name, err)
		}

		return coerced, nil
	}

	if action.Kind == ActionKindShow {
		value, err := coerceShowInput(schema, target, input)
		if err != nil {
			return nil, err
		}

		return value.Interface(), nil
	}

	if input == nil {
		if target.Kind() == reflect.Struct && target.NumField() == 0 {
			return reflect.Zero(target).Interface(), nil
		}

		return nil, errors.Newf(errors.CodeInvalidArgument,
			"action %q requires input of type %s", action.Name, typeLabel(target))
	}

	value := reflect.ValueOf(input)
	if converted, ok := convertInputValue(value, target); ok {
		return converted.Interface(), nil
	}

	return nil, errors.Newf(errors.CodeInvalidArgument,
		"action %q input has type %s, want %s", action.Name, value.Type(), typeLabel(target))
}

func convertInputValue(value reflect.Value, target reflect.Type) (reflect.Value, bool) {
	if !value.IsValid() || target == nil {
		return reflect.Value{}, false
	}

	if value.Type().AssignableTo(target) {
		return value, true
	}

	if value.Kind() == reflect.Pointer {
		if value.IsNil() {
			return reflect.Value{}, false
		}

		if value.Type().AssignableTo(target) {
			return value, true
		}

		if converted, ok := convertInputValue(value.Elem(), target); ok {
			return converted, true
		}
	}

	if value.Type().ConvertibleTo(target) &&
		(value.Kind() == target.Kind() || (isNumericKind(value.Kind()) && isNumericKind(target.Kind()))) {
		return value.Convert(target), true
	}

	if target.Kind() == reflect.Pointer && value.Type().AssignableTo(target.Elem()) {
		pointer := reflect.New(target.Elem())
		pointer.Elem().Set(value)

		return pointer, true
	}

	return reflect.Value{}, false
}

func isNumericKind(kind reflect.Kind) bool {
	switch kind {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64,
		reflect.Float32, reflect.Float64:
		return true
	default:
		return false
	}
}

func typeLabel(t reflect.Type) string {
	if t == nil {
		return "<nil>"
	}

	return t.String()
}

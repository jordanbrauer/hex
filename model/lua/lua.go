// Package modellua is the Lua/REPL projection over hex models.
//
// It programmatically builds existing hex/lua Module descriptors from a
// model.Catalog's cached ModelSchema and Action metadata — one module per
// model's collection (for example `widgets`) with snake_case action functions,
// Teal records for model, query, and custom action shapes, and the standard
// `(value, err)` tuple. Every function binds Lua arguments, invokes the shared
// model.Dispatcher directly, and encodes only Lua-visible surface fields, so
// validation, policy, hooks, transactions, and typed model errors stay in
// model core and no action logic is duplicated.
//
// The adapter is package-only and optional: model core never imports Lua.
// Applications install the generated modules on the shared
// *lua.Environment through hex/model/lua/provider during Boot (after the model
// catalog and Lua environment providers have registered), or call
// Adapter.Install themselves. Descriptors also plug into hex/gen's existing
// Entry catalogue to render Teal stubs without opening a database, alongside
// manual framework and application modules.
package modellua

import (
	"context"
	"fmt"
	"reflect"

	"github.com/jordanbrauer/hex/lua"
	"github.com/jordanbrauer/hex/model"
	"github.com/jordanbrauer/hex/str"
)

// Options configures the model Lua projection. The zero value exposes every
// enabled action of every registered model as a module named after the model's
// collection.
type Options struct {
	// Dispatcher is the shared action dispatcher to call. Nil builds a default
	// dispatcher over the catalog.
	Dispatcher *model.Dispatcher

	// Models restricts which registered model names are exposed. Empty exposes
	// every registered model.
	Models []string

	// Actions optionally whitelists action names per model name. A model
	// without an entry exposes every action enabled on its schema.
	Actions map[string][]string

	// Context is the base context passed to model.Dispatcher.Invoke. Nil uses
	// context.Background(). Supply a context carrying an auth.Principal (for
	// example auth.System for REPL/CLI work) and/or auth.Authorizer so model
	// policy checks see the intended identity instead of an anonymous caller.
	Context context.Context
}

// Adapter is the immutable model Lua projection built by New. Its module
// descriptors are safe to install, inspect, and render into Teal stubs.
type Adapter struct {
	catalog    *model.Catalog
	dispatcher *model.Dispatcher
	context    context.Context
	modules    []*lua.Module
	byModel    map[string]*lua.Module
	byModule   map[string]*lua.Module
	schemas    map[reflect.Type]*model.ModelSchema
}

// New builds an Adapter from the catalog and options. Unknown model/action
// selections, duplicate module names, unsupported field types, and invalid Lua
// descriptors fail here at construction.
func New(catalog *model.Catalog, opts Options) (*Adapter, error) {
	if catalog == nil {
		return nil, fmt.Errorf("modellua: nil catalog")
	}

	dispatcher := opts.Dispatcher
	if dispatcher == nil {
		var err error

		dispatcher, err = model.NewDispatcher(catalog)
		if err != nil {
			return nil, fmt.Errorf("modellua: create dispatcher: %w", err)
		}
	}

	if err := validateActionSelections(catalog, opts.Actions); err != nil {
		return nil, err
	}

	models, err := selectModels(catalog, opts.Models)
	if err != nil {
		return nil, err
	}

	baseContext := opts.Context
	if baseContext == nil {
		baseContext = context.Background()
	}

	adapter := &Adapter{
		catalog:    catalog,
		dispatcher: dispatcher,
		context:    baseContext,
		byModel:    make(map[string]*lua.Module, len(models)),
		byModule:   make(map[string]*lua.Module, len(models)),
		schemas:    make(map[reflect.Type]*model.ModelSchema),
	}

	for _, schema := range catalog.Models() {
		adapter.schemas[schema.Type()] = schema
	}

	for _, schema := range models {
		actions, selectErr := selectActions(schema, opts.Actions)
		if selectErr != nil {
			return nil, selectErr
		}

		builder := newModuleBuilder(adapter, schema, actions)

		module, buildErr := builder.build()
		if buildErr != nil {
			return nil, buildErr
		}

		if previous, exists := adapter.byModule[module.Name]; exists {
			return nil, fmt.Errorf("modellua: module name %q is used by both %s and %s",
				module.Name, previous.Name, schema.Name())
		}

		adapter.modules = append(adapter.modules, module)
		adapter.byModel[schema.Name()] = module
		adapter.byModule[module.Name] = module
	}

	return adapter, nil
}

// Modules returns the generated module descriptors in model registration
// order. The slice is a fresh copy; the descriptors are owned by the adapter.
func (a *Adapter) Modules() []*lua.Module {
	if a == nil {
		return nil
	}

	out := make([]*lua.Module, len(a.modules))
	copy(out, a.modules)

	return out
}

// Module returns the generated module for one registered Go model name.
func (a *Adapter) Module(modelName string) (*lua.Module, bool) {
	if a == nil {
		return nil, false
	}

	module, ok := a.byModel[modelName]

	return module, ok
}

// Install validates every generated descriptor and installs its module on env.
// Descriptors that carry a Stub register their Teal type as well; callers that
// render stubs dynamically should set Module.Stub before installing.
func (a *Adapter) Install(env *lua.Environment) error {
	if a == nil {
		return fmt.Errorf("modellua: nil adapter")
	}

	if env == nil {
		return fmt.Errorf("modellua: nil environment")
	}

	for _, module := range a.modules {
		if err := module.Validate(); err != nil {
			return fmt.Errorf("modellua: validate module %q: %w", module.Name, err)
		}
	}

	for _, module := range a.modules {
		if err := module.Install(env); err != nil {
			return fmt.Errorf("modellua: install module %q: %w", module.Name, err)
		}
	}

	return nil
}

func validateActionSelections(catalog *model.Catalog, actions map[string][]string) error {
	for modelName, names := range actions {
		schema, ok := catalog.SchemaByName(modelName)
		if !ok {
			return fmt.Errorf("modellua: Actions references unknown model %q", modelName)
		}

		for _, name := range names {
			if _, ok := schema.Action(name); !ok {
				return fmt.Errorf("modellua: model %s action %q is not enabled", modelName, name)
			}
		}
	}

	return nil
}

func selectModels(catalog *model.Catalog, only []string) ([]*model.ModelSchema, error) {
	models := catalog.Models()
	if len(only) == 0 {
		return models, nil
	}

	wanted := make(map[string]bool, len(only))
	for _, name := range only {
		if _, ok := catalog.SchemaByName(name); !ok {
			return nil, fmt.Errorf("modellua: Models references unknown model %q", name)
		}

		wanted[name] = true
	}

	selected := make([]*model.ModelSchema, 0, len(wanted))
	for _, schema := range models {
		if wanted[schema.Name()] {
			selected = append(selected, schema)
		}
	}

	return selected, nil
}

func selectActions(schema *model.ModelSchema, selections map[string][]string) ([]model.Action, error) {
	names, selected := selections[schema.Name()]
	if !selected {
		return schema.Actions(), nil
	}

	allowed := make(map[string]bool, len(names))
	for _, name := range names {
		if _, ok := schema.Action(name); !ok {
			return nil, fmt.Errorf("modellua: model %s action %q is not enabled", schema.Name(), name)
		}

		allowed[name] = true
	}

	actions := make([]model.Action, 0, len(allowed))
	for _, action := range schema.Actions() {
		if allowed[action.Name] {
			actions = append(actions, action)
		}
	}

	return actions, nil
}

// moduleBuilder compiles one model's module descriptor, its records, and its
// action handlers.
type moduleBuilder struct {
	adapter    *Adapter
	schema     *model.ModelSchema
	actions    []model.Action
	moduleName string
	records    *recordSet
}

func newModuleBuilder(adapter *Adapter, schema *model.ModelSchema, actions []model.Action) *moduleBuilder {
	moduleName := str.SnakeCase(schema.Collection())

	return &moduleBuilder{
		adapter:    adapter,
		schema:     schema,
		actions:    actions,
		moduleName: moduleName,
		records:    newRecordSet(moduleName, adapter),
	}
}

func (b *moduleBuilder) build() (*lua.Module, error) {
	if b.moduleName == "" {
		return nil, fmt.Errorf("modellua: model %s has an empty module name", b.schema.Name())
	}

	module := lua.NewModule(b.moduleName)
	module.Short = fmt.Sprintf("%s model actions.", b.schema.Name())
	module.Long = fmt.Sprintf("Lua projection of the hex/model %s model. Every function "+
		"dispatches through the shared model dispatcher, so validation, policy, hooks, "+
		"and transactions match the Go and HTTP/MCP surfaces.", b.schema.Name())
	module.StubDoc = fmt.Sprintf("Type stub for the `%s` Lua module installed by hex/model/lua/provider.", b.moduleName)

	if _, err := b.ensureModelOutputRecord(b.schema); err != nil {
		return nil, fmt.Errorf("modellua: model %s: %w", b.schema.Name(), err)
	}

	usedFuncs := make(map[string]bool, len(b.actions))

	for _, action := range b.actions {
		fnName := str.SnakeCase(action.Name)
		if fnName == "" {
			return nil, fmt.Errorf("modellua: model %s action %q has an empty Lua name", b.schema.Name(), action.Name)
		}

		if usedFuncs[fnName] {
			return nil, fmt.Errorf("modellua: model %s has duplicate Lua action %q", b.schema.Name(), fnName)
		}

		usedFuncs[fnName] = true

		plan, err := b.planAction(action)
		if err != nil {
			return nil, fmt.Errorf("modellua: model %s action %s: %w", b.schema.Name(), action.Name, err)
		}

		module.Func(fnName, b.handler(plan),
			lua.Doc(actionDoc(b.schema, action)),
			lua.Params(plan.params...),
			lua.Returns(plan.returnType, "any"),
		)
	}

	for _, record := range b.records.ordered() {
		module.Record(record.name, record.doc, record.fields...)
	}

	if err := module.Validate(); err != nil {
		return nil, fmt.Errorf("modellua: model %s: %w", b.schema.Name(), err)
	}

	return module, nil
}

type actionPlan struct {
	schema *model.ModelSchema
	action model.Action

	params     []lua.Param
	returnType string

	bind func(*lua.Call) (any, error)
}

func (b *moduleBuilder) planAction(action model.Action) (actionPlan, error) {
	switch action.Kind {
	case model.ActionKindIndex:
		return b.planIndex(action)
	case model.ActionKindShow:
		return b.planShow(action)
	case model.ActionKindStore:
		return b.planStore(action)
	case model.ActionKindUpdate:
		return b.planUpdate(action)
	case model.ActionKindDestroy:
		return b.planDestroy(action)
	case model.ActionKindCustom:
		return b.planCustom(action)
	default:
		return actionPlan{}, fmt.Errorf("unsupported action kind %q", action.Kind)
	}
}

func (b *moduleBuilder) planIndex(action model.Action) (actionPlan, error) {
	if err := b.ensureQueryRecord(); err != nil {
		return actionPlan{}, err
	}

	pageName, err := b.ensurePageRecord(b.schema)
	if err != nil {
		return actionPlan{}, err
	}

	return actionPlan{
		schema:     b.schema,
		action:     action,
		params:     []lua.Param{lua.Optional("query", "list_query")},
		returnType: pageName,
		bind: func(c *lua.Call) (any, error) {
			return bindIndex(c, b.schema)
		},
	}, nil
}

func (b *moduleBuilder) planShow(action model.Action) (actionPlan, error) {
	primary, primaryName, primaryType, err := b.primaryParam()
	if err != nil {
		return actionPlan{}, err
	}

	outputName, err := b.ensureModelOutputRecord(b.schema)
	if err != nil {
		return actionPlan{}, err
	}

	return actionPlan{
		schema: b.schema,
		action: action,
		params: []lua.Param{
			lua.Required(primaryName, primaryType),
			lua.Optional("include", "{string}"),
		},
		returnType: outputName,
		bind: func(c *lua.Call) (any, error) {
			return bindShow(c, b.schema, primary, primaryName)
		},
	}, nil
}

func (b *moduleBuilder) planStore(action model.Action) (actionPlan, error) {
	inputName, err := b.ensureModelInputRecord(b.schema, true)
	if err != nil {
		return actionPlan{}, err
	}

	outputName, err := b.ensureModelOutputRecord(b.schema)
	if err != nil {
		return actionPlan{}, err
	}

	return actionPlan{
		schema:     b.schema,
		action:     action,
		params:     []lua.Param{lua.Required("input", inputName)},
		returnType: outputName,
		bind: func(c *lua.Call) (any, error) {
			return bindModelInput(c, b.schema, true, 1, "input")
		},
	}, nil
}

func (b *moduleBuilder) planUpdate(action model.Action) (actionPlan, error) {
	primary, primaryName, primaryType, err := b.primaryParam()
	if err != nil {
		return actionPlan{}, err
	}

	inputName, err := b.ensureModelInputRecord(b.schema, false)
	if err != nil {
		return actionPlan{}, err
	}

	outputName, err := b.ensureModelOutputRecord(b.schema)
	if err != nil {
		return actionPlan{}, err
	}

	return actionPlan{
		schema:     b.schema,
		action:     action,
		params:     []lua.Param{lua.Required(primaryName, primaryType), lua.Required("input", inputName)},
		returnType: outputName,
		bind: func(c *lua.Call) (any, error) {
			return bindUpdate(c, b.schema, primary, primaryName)
		},
	}, nil
}

func (b *moduleBuilder) planDestroy(action model.Action) (actionPlan, error) {
	primary, primaryName, primaryType, err := b.primaryParam()
	if err != nil {
		return actionPlan{}, err
	}

	return actionPlan{
		schema:     b.schema,
		action:     action,
		params:     []lua.Param{lua.Required(primaryName, primaryType)},
		returnType: "{string:any}",
		bind: func(c *lua.Call) (any, error) {
			return bindPrimary(c, primary, primaryName)
		},
	}, nil
}

func (b *moduleBuilder) planCustom(action model.Action) (actionPlan, error) {
	fnName := str.SnakeCase(action.Name)

	params, bind, err := b.customInput(action, fnName)
	if err != nil {
		return actionPlan{}, err
	}

	returnType, err := b.customOutput(action, fnName)
	if err != nil {
		return actionPlan{}, err
	}

	return actionPlan{
		schema:     b.schema,
		action:     action,
		params:     params,
		returnType: returnType,
		bind:       bind,
	}, nil
}

func (b *moduleBuilder) primaryParam() (model.Field, string, string, error) {
	primary, ok := b.schema.Primary()
	if !ok {
		return model.Field{}, "", "", fmt.Errorf("model %s has no primary field", b.schema.Name())
	}

	name := primary.Name
	if primary.Lua.Visible && primary.Lua.Name != "" {
		name = primary.Lua.Name
	}

	typ, err := b.recordSet().typeName(primary.Type, typeOutput)
	if err != nil {
		return model.Field{}, "", "", fmt.Errorf("primary field %s: %w", primary.Name, err)
	}

	return primary, name, typ, nil
}

func (b *moduleBuilder) recordSet() *recordSet { return b.records }

func (b *moduleBuilder) customInput(action model.Action, fnName string) ([]lua.Param, func(*lua.Call) (any, error), error) {
	inputType := action.InputType
	if inputType == nil {
		return nil, nil, fmt.Errorf("custom action has no input type")
	}

	base := derefType(inputType)
	if base == nil {
		return nil, nil, fmt.Errorf("custom action has no input type")
	}

	if base.Kind() != reflect.Struct || base == timeType {
		typ, err := b.recordSet().typeName(inputType, typeInput)
		if err != nil {
			return nil, nil, err
		}

		return []lua.Param{lua.Required("value", typ)}, func(c *lua.Call) (any, error) {
			return bindCustomScalar(c, inputType)
		}, nil
	}

	if base.NumField() == 0 {
		return nil, func(*lua.Call) (any, error) {
			return zeroInput(inputType), nil
		}, nil
	}

	if schema, ok := b.adapter.schemas[base]; ok {
		specs := modelFieldSpecs(schema, true)
		if len(specs) == 0 {
			return nil, func(*lua.Call) (any, error) {
				return zeroInput(inputType), nil
			}, nil
		}

		recordName, err := b.ensureModelInputRecord(schema, true)
		if err != nil {
			return nil, nil, err
		}

		return []lua.Param{lua.Required("input", recordName)}, func(c *lua.Call) (any, error) {
			return bindCustomStruct(c, inputType, specs, "input")
		}, nil
	}

	specs, err := b.customInputSpecs(base)
	if err != nil {
		return nil, nil, err
	}

	if len(specs) == 0 {
		return nil, func(*lua.Call) (any, error) {
			return zeroInput(inputType), nil
		}, nil
	}

	recordName, err := b.ensureGenericRecord(base, "struct", customRecordHint(base, fnName+"_input"))
	if err != nil {
		return nil, nil, err
	}

	return []lua.Param{lua.Required("input", recordName)}, func(c *lua.Call) (any, error) {
		return bindCustomStruct(c, inputType, specs, "input")
	}, nil
}

func (b *moduleBuilder) customOutput(action model.Action, fnName string) (string, error) {
	outputType := action.OutputType
	if outputType == nil {
		return "any", nil
	}

	base := derefType(outputType)
	if base != nil && base.Kind() == reflect.Struct && base != timeType && base.NumField() == 0 {
		return "{string:any}", nil
	}

	return b.recordSet().typeName(outputType, typeOutput)
}

func (b *moduleBuilder) customInputSpecs(t reflect.Type) ([]fieldSpec, error) {
	fields, err := luafieldFor(t)
	if err != nil {
		return nil, err
	}

	return fieldSpecsFromLua(fields), nil
}

func (b *moduleBuilder) ensureQueryRecord() error {
	_, err := b.records.ensure(recordKey{shape: "query"}, "list_query",
		"Query parameters for a model index action.",
		func() ([]lua.RecordField, error) {
			return []lua.RecordField{
				{Name: "limit", Type: "integer"},
				{Name: "offset", Type: "integer"},
				{Name: "filters", Type: "{string:any}"},
				{Name: "sorts", Type: "{string}"},
				{Name: "include", Type: "{string}"},
			}, nil
		})

	return err
}

func (b *moduleBuilder) ensurePageRecord(schema *model.ModelSchema) (string, error) {
	outputName, err := b.ensureModelOutputRecord(schema)
	if err != nil {
		return "", err
	}

	return b.records.ensure(recordKey{typ: schema.Type(), shape: "page"},
		modelRecordName(schema)+"_page",
		fmt.Sprintf("Paged index result for %s.", schema.Name()),
		func() ([]lua.RecordField, error) {
			return []lua.RecordField{
				{Name: "items", Type: "{" + outputName + "}"},
				{Name: "total", Type: "integer"},
				{Name: "limit", Type: "integer"},
				{Name: "offset", Type: "integer"},
			}, nil
		})
}

func (b *moduleBuilder) ensureModelOutputRecord(schema *model.ModelSchema) (string, error) {
	return b.records.ensureModelOutput(schema)
}

func (b *moduleBuilder) ensureModelInputRecord(schema *model.ModelSchema, includePrimary bool) (string, error) {
	return b.records.ensureModelInput(schema, includePrimary)
}

func (b *moduleBuilder) ensureGenericRecord(t reflect.Type, shape, hint string) (string, error) {
	return b.records.ensureGeneric(t, shape, hint)
}

func (b *moduleBuilder) handler(plan actionPlan) lua.Handler {
	return func(c *lua.Call) (lua.Value, error) {
		input, err := plan.bind(c)
		if err != nil {
			return nil, fmt.Errorf("model %s action %s: %v", plan.schema.Name(), plan.action.Name, err)
		}

		output, err := b.adapter.dispatcher.Invoke(b.adapter.context, model.Invocation{
			Model:  plan.schema.Name(),
			Action: plan.action.Name,
			Input:  input,
		})
		if err != nil {
			return nil, err
		}

		encoded, err := b.adapter.encodeValue(reflect.ValueOf(output))
		if err != nil {
			return nil, fmt.Errorf("model %s action %s: encode result: %v",
				plan.schema.Name(), plan.action.Name, err)
		}

		return encoded, nil
	}
}

func actionDoc(schema *model.ModelSchema, action model.Action) string {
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

func derefType(t reflect.Type) reflect.Type {
	for t != nil && t.Kind() == reflect.Pointer {
		t = t.Elem()
	}

	return t
}

func customRecordHint(t reflect.Type, fallback string) string {
	if t != nil && t.Name() != "" {
		return str.SnakeCase(t.Name())
	}

	return fallback
}

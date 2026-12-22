// Package modelmcp is the Model Context Protocol projection over hex models
// (ADR-0031).
//
// It registers selected model actions from the cached model/action catalog as
// tools on an existing hex/mcp server, deriving each tool's name, description,
// and JSON input schema from model/action metadata plus the httpx and validate
// tags. Tool calls bind arguments into the action's typed input and invoke the
// shared model.Dispatcher directly, so validation, policy, hooks,
// transactions, and typed model errors stay in model core. There is no
// internal HTTP round trip and no external MCP bridge dependency.
//
// The adapter is package-only and intentionally does not import hex/mcp:
// Adapter.Mount accepts any value with MCP() *server.MCPServer, which
// *mcp.Server satisfies. Applications construct and mount the adapter from
// their own provider after the model and MCP providers have registered, for
// example during Boot. Existing custom and site MCP tools and resources on the
// same server remain untouched.
//
// Tool failures are canonical structured MCP tool errors: IsError is true,
// content carries JSON text, and structuredContent carries the wire-safe
// ErrorEnvelope (code, kind, message, fields, public attrs/details, retryable)
// plus model/action context when available. Bind failures normalize to
// invalid_argument, plain errors and recovered panics to generic internal
// envelopes, and Go causes or stacks are never serialized to clients.
package modelmcp

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"runtime/debug"
	"time"
	"unicode"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"

	"github.com/jordanbrauer/hex/errors"
	"github.com/jordanbrauer/hex/log"
	"github.com/jordanbrauer/hex/model"
	"github.com/jordanbrauer/hex/model/internal/httpfield"
	"github.com/jordanbrauer/hex/str"
)

var timeType = reflect.TypeFor[time.Time]()

// Server is the subset of hex/mcp.Server the adapter needs. *mcp.Server from
// hex/mcp satisfies it without importing hex/mcp into this package.
type Server interface {
	MCP() *server.MCPServer
}

// Options configures the model MCP projection. The zero value exposes every
// enabled action of every registered model as a tool using the default
// <model>_<action> snake_case names.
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

	// ToolNames optionally overrides the MCP tool name for a model action,
	// keyed by model name then action name. The default is
	// str.SnakeCase(modelName) + "_" + actionName.
	ToolNames map[string]map[string]string

	// ErrorReporter receives one canonical report for every failed tool call.
	// Nil uses the default hex/log + hex/telemetry reporter (log.ReportError).
	// A custom reporter replaces the default so each failure is reported once.
	ErrorReporter log.ErrorReporter
}

// Adapter is the immutable model MCP projection built by New. It is safe for
// concurrent tool calls once mounted.
type Adapter struct {
	catalog      *model.Catalog
	dispatcher   *model.Dispatcher
	reporter     log.ErrorReporter
	tools        []toolPlan
	schemas      map[reflect.Type]*model.ModelSchema
	cachedFields map[reflect.Type][]httpfield.Field
}

type toolPlan struct {
	schema      *model.ModelSchema
	action      model.Action
	tool        mcp.Tool
	primary     model.Field
	primaryName string
	inputBase   reflect.Type
	httpFields  []httpfield.Field
}

// New builds an Adapter from the catalog and options. Invalid model/action
// selections, invalid tool-name overrides, and action metadata that cannot be
// projected fail here at startup.
func New(catalog *model.Catalog, opts Options) (*Adapter, error) {
	if catalog == nil {
		return nil, fmt.Errorf("modelmcp: nil catalog")
	}

	dispatcher := opts.Dispatcher
	if dispatcher == nil {
		var err error

		dispatcher, err = model.NewDispatcher(catalog)
		if err != nil {
			return nil, fmt.Errorf("modelmcp: create dispatcher: %w", err)
		}
	}

	if err := validateActionSelections(catalog, opts.Actions); err != nil {
		return nil, err
	}

	if err := validateToolNameSelections(catalog, opts.ToolNames); err != nil {
		return nil, err
	}

	models, err := selectModels(catalog, opts.Models)
	if err != nil {
		return nil, err
	}

	tools, selected, err := buildToolPlans(models, opts)
	if err != nil {
		return nil, err
	}

	if err := validateSelectedToolNameOverrides(opts.ToolNames, selected); err != nil {
		return nil, err
	}

	reporter := opts.ErrorReporter
	if reporter == nil {
		reporter = log.ReportError
	}

	adapter := &Adapter{
		catalog:    catalog,
		dispatcher: dispatcher,
		reporter:   reporter,
		tools:      tools,
	}

	adapter.prepareEncoding()

	return adapter, nil
}

func buildToolPlans(
	models []*model.ModelSchema,
	opts Options,
) ([]toolPlan, map[string]map[string]bool, error) {
	plans := make([]toolPlan, 0)
	selected := make(map[string]map[string]bool)
	usedNames := make(map[string]string)

	for _, schema := range models {
		actions, err := selectActions(schema, opts.Actions)
		if err != nil {
			return nil, nil, err
		}

		selected[schema.Name()] = make(map[string]bool, len(actions))

		for _, action := range actions {
			selected[schema.Name()][action.Name] = true

			plan, err := planTool(schema, action, opts.ToolNames, usedNames)
			if err != nil {
				return nil, nil, err
			}

			plans = append(plans, plan)
		}
	}

	return plans, selected, nil
}

func planTool(
	schema *model.ModelSchema,
	action model.Action,
	overrides map[string]map[string]string,
	usedNames map[string]string,
) (toolPlan, error) {
	name, err := resolveToolName(schema.Name(), action.Name, overrides)
	if err != nil {
		return toolPlan{}, err
	}

	if err := validateToolName(name); err != nil {
		return toolPlan{}, fmt.Errorf("modelmcp: model %s action %s: %w", schema.Name(), action.Name, err)
	}

	owner := schema.Name() + "." + action.Name
	if previous, ok := usedNames[name]; ok {
		return toolPlan{}, fmt.Errorf("modelmcp: tool name %q is used by both %s and %s", name, previous, owner)
	}

	usedNames[name] = owner

	return buildToolPlan(schema, action, name)
}

func validateSelectedToolNameOverrides(
	overrides map[string]map[string]string,
	selected map[string]map[string]bool,
) error {
	for modelName, actions := range overrides {
		for actionName := range actions {
			if !selected[modelName][actionName] {
				return fmt.Errorf("modelmcp: ToolNames references unselected model %s action %q",
					modelName, actionName)
			}
		}
	}

	return nil
}

// Mount registers the adapter's model tools on server's MCP instance. It
// refuses to replace an existing tool with the same name, leaving custom and
// site tools untouched, and registers all model tools atomically only after
// every name check passes.
func (a *Adapter) Mount(server Server) error {
	if server == nil {
		return fmt.Errorf("modelmcp: nil server")
	}

	mcpServer := server.MCP()
	if mcpServer == nil {
		return fmt.Errorf("modelmcp: server has no MCP instance")
	}

	for _, plan := range a.tools {
		if mcpServer.GetTool(plan.tool.Name) != nil {
			return fmt.Errorf("modelmcp: tool %q is already registered on the MCP server", plan.tool.Name)
		}
	}

	for _, plan := range a.tools {
		plan := plan

		mcpServer.AddTool(plan.tool, func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			return a.handle(ctx, plan, request), nil
		})
	}

	return nil
}

func (a *Adapter) handle(ctx context.Context, plan toolPlan, request mcp.CallToolRequest) (result *mcp.CallToolResult) {
	defer func() {
		if recovered := recover(); recovered != nil {
			err := errors.Internal(errors.CodeInternal, "modelmcp: panic recovered").
				Wrap(fmt.Errorf("panic: %v", recovered))

			result = a.toolErrorResult(ctx, err, plan, debug.Stack(), true)
		}
	}()

	input, err := bindArguments(plan, request.GetArguments())
	if err != nil {
		return a.toolErrorResult(ctx, errors.Invalid(errors.CodeInvalidArgument,
			"invalid arguments: "+err.Error()), plan, nil, false)
	}

	output, err := a.dispatcher.Invoke(ctx, model.Invocation{
		Model:  plan.schema.Name(),
		Action: plan.action.Name,
		Input:  input,
	})
	if err != nil {
		return a.toolErrorResult(ctx, err, plan, nil, false)
	}

	encoded, err := a.encodeValue(reflect.ValueOf(output))
	if err != nil {
		return a.toolErrorResult(ctx, errors.Internal(
			errors.Code("model.mcp.encode_response"),
			"modelmcp: encode response: "+err.Error(),
		).Wrap(err), plan, nil, false)
	}

	res, err := mcp.NewToolResultJSON(encoded)
	if err != nil {
		return a.toolErrorResult(ctx, errors.Internal(
			errors.Code("model.mcp.encode_response"),
			"modelmcp: encode response: "+err.Error(),
		).Wrap(err), plan, nil, false)
	}

	return res
}

// toolErrorResult reports err once through the adapter's reporter and renders
// it as a canonical MCP tool error: structured content carries the wire-safe
// ErrorEnvelope plus optional model/action context, the text content is the
// equivalent JSON fallback, and IsError is true so clients treat it as a
// recoverable tool error. Raw Go error strings, causes, and stacks are never
// the primary contract; they stay in local logs.
func (a *Adapter) toolErrorResult(ctx context.Context, err error, plan toolPlan, stack []byte, recovered bool) *mcp.CallToolResult {
	modelName, actionName := toolErrorContext(err, plan)
	a.reportToolError(ctx, err, plan, modelName, actionName, stack, recovered)

	envelope := errors.EnvelopeOf(err)
	payload := envelope.Map()

	if modelName != "" {
		payload["model"] = modelName
	}

	if actionName != "" {
		payload["action"] = actionName
	}

	fallback := envelope.Message
	if data, marshalErr := json.Marshal(payload); marshalErr == nil {
		fallback = string(data)
	}

	result := mcp.NewToolResultStructured(payload, fallback)
	result.IsError = true

	return result
}

func (a *Adapter) reportToolError(
	ctx context.Context,
	err error,
	plan toolPlan,
	modelName, actionName string,
	stack []byte,
	recovered bool,
) {
	if a.reporter == nil {
		return
	}

	report := log.NewErrorReport(ctx, err)
	report.LogMessage = "model/mcp: tool error"
	if recovered {
		report.LogMessage = "model/mcp: tool panic"
	}

	report.Operation = "mcp.tool"
	report.Model = modelName
	report.Action = actionName
	report.Recovered = recovered
	report.Cause = err
	report.Stack = stack

	if plan.tool.Name != "" {
		report.LocalAttrs = []log.Attr{log.String("mcp.tool", plan.tool.Name)}
	}

	a.reporter(ctx, report)
}

// toolErrorContext resolves model/action context from the error chain with the
// tool plan as fallback, matching the structured payload projection.
func toolErrorContext(err error, plan toolPlan) (string, string) {
	var (
		modelName  string
		actionName string
	)

	var context interface {
		Model() string
		Action() string
	}
	if errors.As(err, &context) {
		modelName = context.Model()
		actionName = context.Action()
	}

	if modelName == "" && plan.schema != nil {
		modelName = plan.schema.Name()
	}

	if actionName == "" {
		actionName = plan.action.Name
	}

	return modelName, actionName
}

func buildToolPlan(schema *model.ModelSchema, action model.Action, toolName string) (toolPlan, error) {
	primary, ok := schema.Primary()
	if !ok {
		return toolPlan{}, fmt.Errorf("modelmcp: model %s has no primary field", schema.Name())
	}

	primaryName := primary.Name
	if primary.HTTPX.Visible && primary.HTTPX.Name != "" {
		primaryName = primary.HTTPX.Name
	}

	plan := toolPlan{
		schema:      schema,
		action:      action,
		primary:     primary,
		primaryName: primaryName,
	}

	if action.Kind == model.ActionKindCustom {
		if action.InputType == nil {
			return toolPlan{}, fmt.Errorf("modelmcp: model %s action %s has no input type", schema.Name(), action.Name)
		}

		base := derefType(action.InputType)
		plan.inputBase = base

		if base != nil && base.Kind() == reflect.Struct && base != timeType {
			fields, err := httpfield.ReflectStruct(base)
			if err != nil {
				return toolPlan{}, fmt.Errorf("modelmcp: model %s action %s input: %w", schema.Name(), action.Name, err)
			}

			plan.httpFields = fields
		}
	}

	inputSchema, err := buildInputSchema(plan)
	if err != nil {
		return toolPlan{}, fmt.Errorf("modelmcp: model %s action %s: %w", schema.Name(), action.Name, err)
	}

	options := []mcp.ToolOption{
		mcp.WithDescription(toolDescription(schema, action)),
		mcp.WithOpenWorldHintAnnotation(false),
	}

	outputSchema, err := buildOutputSchema(plan)
	if err != nil {
		return toolPlan{}, fmt.Errorf("modelmcp: model %s action %s: %w", schema.Name(), action.Name, err)
	}
	if len(outputSchema) > 0 {
		options = append(options, mcp.WithRawOutputSchema(outputSchema))
	}

	switch action.Kind {
	case model.ActionKindIndex, model.ActionKindShow:
		options = append(options,
			mcp.WithReadOnlyHintAnnotation(true),
			mcp.WithDestructiveHintAnnotation(false),
			mcp.WithIdempotentHintAnnotation(true),
		)
	case model.ActionKindDestroy:
		options = append(options,
			mcp.WithReadOnlyHintAnnotation(false),
			mcp.WithDestructiveHintAnnotation(true),
			mcp.WithIdempotentHintAnnotation(true),
		)
	default:
		options = append(options,
			mcp.WithReadOnlyHintAnnotation(false),
			mcp.WithDestructiveHintAnnotation(false),
			mcp.WithIdempotentHintAnnotation(false),
		)
	}

	tool := mcp.NewTool(toolName, options...)
	tool.InputSchema = inputSchema

	plan.tool = tool

	return plan, nil
}

func toolDescription(schema *model.ModelSchema, action model.Action) string {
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

func resolveToolName(modelName, actionName string, overrides map[string]map[string]string) (string, error) {
	if actions, ok := overrides[modelName]; ok {
		if name, ok := actions[actionName]; ok {
			return name, nil
		}
	}

	return str.SnakeCase(modelName) + "_" + actionName, nil
}

func validateToolName(name string) error {
	if name == "" {
		return fmt.Errorf("tool name is empty")
	}

	if len(name) > 128 {
		return fmt.Errorf("tool name %q exceeds 128 characters", name)
	}

	for _, r := range name {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' || r == '-' {
			continue
		}

		return fmt.Errorf("tool name %q contains unsupported character %q", name, r)
	}

	return nil
}

func validateActionSelections(catalog *model.Catalog, actions map[string][]string) error {
	for modelName, names := range actions {
		schema, ok := catalog.SchemaByName(modelName)
		if !ok {
			return fmt.Errorf("modelmcp: Actions references unknown model %q", modelName)
		}

		for _, name := range names {
			if _, ok := schema.Action(name); !ok {
				return fmt.Errorf("modelmcp: model %s action %q is not enabled", modelName, name)
			}
		}
	}

	return nil
}

func validateToolNameSelections(catalog *model.Catalog, overrides map[string]map[string]string) error {
	for modelName, actions := range overrides {
		schema, ok := catalog.SchemaByName(modelName)
		if !ok {
			return fmt.Errorf("modelmcp: ToolNames references unknown model %q", modelName)
		}

		for actionName := range actions {
			if _, ok := schema.Action(actionName); !ok {
				return fmt.Errorf("modelmcp: model %s action %q is not enabled", modelName, actionName)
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
			return nil, fmt.Errorf("modelmcp: Models references unknown model %q", name)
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
			return nil, fmt.Errorf("modelmcp: model %s action %q is not enabled", schema.Name(), name)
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

func derefType(t reflect.Type) reflect.Type {
	for t != nil && t.Kind() == reflect.Pointer {
		t = t.Elem()
	}

	return t
}

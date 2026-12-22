// Package modelhttp is the Echo v5 HTTP/OpenAPI projection over hex models.
//
// It registers selected model actions (index, show, store, update, destroy,
// and custom actions) on a hex/web Server's *echo.Echo instance, binds
// path/query/header/body input from cached model metadata and httpx tags,
// validates and executes through the shared model dispatcher, returns typed
// errors to hex/web's shared error boundary (which renders RFC 9457
// application/problem+json through the same normalization, mapping, and
// reporting path as every other route), and programmatically serves an
// OpenAPI 3.1 document at a configurable spec path (default /openapi.json).
//
// The adapter is package-only: mount it from an application provider onto the
// *web.Server resolved from the container. Raw Echo routes and middleware
// remain available and coexist on the same server; middleware passed to Mount
// wraps the adapter's routes (for example authentication). There is no Huma
// dependency, no docs UI, and no generated DTO/Go-codegen component.
package modelhttp

import (
	"encoding/json"
	"fmt"
	"net/http"
	"reflect"
	"strings"
	"time"

	"github.com/labstack/echo/v5"

	"github.com/jordanbrauer/hex/model"
	"github.com/jordanbrauer/hex/model/internal/httpfield"
	"github.com/jordanbrauer/hex/model/openapi"
	"github.com/jordanbrauer/hex/web"
)

// DefaultSpecPath is where the adapter serves its OpenAPI document when
// Options.SpecPath is empty.
const DefaultSpecPath = "/openapi.json"

// Server is the subset of hex/web.Server the adapter needs. *web.Server
// satisfies it, and the adapter reuses hex/web's shared Problem/error boundary
// per ADR-0036.
type Server interface {
	Echo() *echo.Echo
}

// Options configures the model HTTP adapter and its generated OpenAPI 3.1
// document. The zero value exposes every enabled action of every registered
// model at the default routes and serves the spec at /openapi.json.
type Options struct {
	// Dispatcher is the shared action dispatcher to call. Nil builds a
	// default dispatcher over the catalog.
	Dispatcher *model.Dispatcher

	// Prefix is an optional URL prefix prepended to model routes (for
	// example "/api"). The OpenAPI spec path is independent of Prefix.
	Prefix string

	// SpecPath is where the OpenAPI 3.1 document is served. Empty means
	// DefaultSpecPath (/openapi.json); "-" disables the spec route.
	SpecPath string

	// Title, Version, and Description fill the OpenAPI info object.
	Title       string
	Version     string
	Description string

	// Servers lists the OpenAPI server entries.
	Servers []openapi.Server

	// Models restricts which registered model names are exposed. Empty
	// exposes every registered model.
	Models []string

	// Actions optionally whitelists action names per model name. A model
	// without an entry exposes every action enabled on its schema.
	Actions map[string][]string
}

// Adapter is the immutable HTTP/OpenAPI projection built by New. It is safe
// for concurrent request handling once mounted.
type Adapter struct {
	catalog      *model.Catalog
	dispatcher   *model.Dispatcher
	schemas      map[reflect.Type]*model.ModelSchema
	cachedFields map[reflect.Type][]httpfield.Field
	routes       []routePlan
	specPath     string
	specJSON     []byte
}

type routePlan struct {
	method       string
	echoPath     string
	specPath     string
	model        *model.ModelSchema
	action       model.Action
	primary      model.Field
	primaryParam string
	inputBase    reflect.Type
	inputFields  []httpfield.Field
	hasBody      bool
}

var timeType = reflect.TypeFor[time.Time]()

// New builds an Adapter and its OpenAPI 3.1 document from the catalog and
// options. Selection errors, invalid custom action tags, and conflicting
// operations fail here at startup.
func New(catalog *model.Catalog, opts Options) (*Adapter, error) {
	if catalog == nil {
		return nil, fmt.Errorf("modelhttp: nil catalog")
	}

	dispatcher := opts.Dispatcher
	if dispatcher == nil {
		var err error
		dispatcher, err = model.NewDispatcher(catalog)
		if err != nil {
			return nil, fmt.Errorf("modelhttp: create dispatcher: %w", err)
		}
	}

	specPath, err := resolveSpecPath(opts.SpecPath)
	if err != nil {
		return nil, err
	}

	if err := validateActionSelections(catalog, opts.Actions); err != nil {
		return nil, err
	}

	models, err := selectModels(catalog, opts.Models)
	if err != nil {
		return nil, err
	}

	prefix := normalizePrefix(opts.Prefix)
	adapter := &Adapter{
		catalog:    catalog,
		dispatcher: dispatcher,
		specPath:   specPath,
	}

	builder := openapi.NewBuilder(openapi.Options{
		Title:       opts.Title,
		Version:     opts.Version,
		Description: opts.Description,
		Servers:     opts.Servers,
	}, catalog)

	for _, schema := range models {
		actions, err := selectActions(schema, opts.Actions)
		if err != nil {
			return nil, err
		}

		for _, action := range actions {
			plan, err := buildRoutePlan(schema, action, prefix)
			if err != nil {
				return nil, err
			}

			operation, err := adapter.buildOperation(builder, plan)
			if err != nil {
				return nil, fmt.Errorf("modelhttp: %s action %s: %w", schema.Name(), action.Name, err)
			}

			if err := builder.AddOperation(plan.method, plan.specPath, operation); err != nil {
				return nil, fmt.Errorf("modelhttp: %s action %s: %w", schema.Name(), action.Name, err)
			}

			adapter.routes = append(adapter.routes, plan)
		}
	}

	adapter.prepareEncoding()

	document, err := json.Marshal(builder.Document())
	if err != nil {
		return nil, fmt.Errorf("modelhttp: encode OpenAPI document: %w", err)
	}

	adapter.specJSON = document

	return adapter, nil
}

// Spec returns a copy of the generated OpenAPI 3.1 JSON document.
func (a *Adapter) Spec() []byte {
	if a == nil {
		return nil
	}

	return append([]byte(nil), a.specJSON...)
}

// Mount registers the adapter's action routes and OpenAPI spec route on
// server's Echo instance. Middleware applies to every route Mount registers
// and can wrap model routes for auth or other concerns; raw Echo routes and
// middleware registered elsewhere on the server are unaffected.
func (a *Adapter) Mount(server Server, middleware ...echo.MiddlewareFunc) error {
	if server == nil {
		return fmt.Errorf("modelhttp: nil server")
	}

	e := server.Echo()
	if e == nil {
		return fmt.Errorf("modelhttp: server has no Echo instance")
	}

	for _, plan := range a.routes {
		route := echo.Route{
			Method:      plan.method,
			Path:        plan.echoPath,
			Handler:     a.routeHandler(server, plan),
			Middlewares: middleware,
		}

		if _, err := e.AddRoute(route); err != nil {
			return fmt.Errorf("modelhttp: register %s %s: %w", plan.method, plan.echoPath, err)
		}
	}

	if a.specPath != "" {
		route := echo.Route{
			Method:      http.MethodGet,
			Path:        a.specPath,
			Handler:     a.specHandler(),
			Middlewares: middleware,
		}

		if _, err := e.AddRoute(route); err != nil {
			return fmt.Errorf("modelhttp: register spec %s %s: %w", http.MethodGet, a.specPath, err)
		}
	}

	return nil
}

// routeHandler returns the action handler. On a hex/web Server, handler errors
// flow to the Server's shared error boundary (mapping, reporting, renderer, and
// panic-recovery contract) through Echo's HTTPErrorHandler. On any other Server
// implementing Echo() *echo.Echo, the adapter still renders through the shared
// web.WriteError/problem writer so the RFC 9457 shape stays compatible.
func (a *Adapter) routeHandler(server Server, plan routePlan) echo.HandlerFunc {
	handler := a.handler(plan)
	if _, ok := server.(*web.Server); ok {
		return handler
	}

	return func(c *echo.Context) error {
		err := handler(c)
		if err == nil {
			return nil
		}

		return web.WriteError(c, err)
	}
}

func (a *Adapter) specHandler() echo.HandlerFunc {
	return func(c *echo.Context) error {
		if c.Request().Method == http.MethodHead {
			return c.NoContent(http.StatusOK)
		}

		return c.Blob(http.StatusOK, echo.MIMEApplicationJSON, a.specJSON)
	}
}

func resolveSpecPath(raw string) (string, error) {
	switch raw {
	case "":
		return DefaultSpecPath, nil
	case "-":
		return "", nil
	}

	if !strings.HasPrefix(raw, "/") {
		raw = "/" + raw
	}

	if strings.ContainsAny(raw, " :?#") {
		return "", fmt.Errorf("modelhttp: invalid spec path %q", raw)
	}

	return raw, nil
}

func normalizePrefix(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" || raw == "/" {
		return ""
	}

	if !strings.HasPrefix(raw, "/") {
		raw = "/" + raw
	}

	return strings.TrimRight(raw, "/")
}

func validateActionSelections(catalog *model.Catalog, actions map[string][]string) error {
	for modelName, names := range actions {
		schema, ok := catalog.SchemaByName(modelName)
		if !ok {
			return fmt.Errorf("modelhttp: Actions references unknown model %q", modelName)
		}

		for _, name := range names {
			if _, ok := schema.Action(name); !ok {
				return fmt.Errorf("modelhttp: model %s action %q is not enabled", modelName, name)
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
			return nil, fmt.Errorf("modelhttp: Models references unknown model %q", name)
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
			return nil, fmt.Errorf("modelhttp: model %s action %q is not enabled", schema.Name(), name)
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

func buildRoutePlan(schema *model.ModelSchema, action model.Action, prefix string) (routePlan, error) {
	primary, ok := schema.Primary()
	if !ok {
		return routePlan{}, fmt.Errorf("modelhttp: model %s has no primary field", schema.Name())
	}

	primaryParam := primary.Name
	if primary.HTTPX.Visible && primary.HTTPX.Name != "" {
		primaryParam = primary.HTTPX.Name
	}

	base := joinPath(prefix, schema.Collection())
	plan := routePlan{
		model:        schema,
		action:       action,
		primary:      primary,
		primaryParam: primaryParam,
	}

	switch action.Kind {
	case model.ActionKindIndex:
		plan.method = http.MethodGet
		plan.echoPath = base
		plan.specPath = base
	case model.ActionKindShow:
		plan.method = http.MethodGet
		plan.echoPath = joinPath(base, ":"+primaryParam)
		plan.specPath = joinPath(base, "{"+primaryParam+"}")
	case model.ActionKindStore:
		plan.method = http.MethodPost
		plan.echoPath = base
		plan.specPath = base
	case model.ActionKindUpdate:
		plan.method = http.MethodPatch
		plan.echoPath = joinPath(base, ":"+primaryParam)
		plan.specPath = joinPath(base, "{"+primaryParam+"}")
	case model.ActionKindDestroy:
		plan.method = http.MethodDelete
		plan.echoPath = joinPath(base, ":"+primaryParam)
		plan.specPath = joinPath(base, "{"+primaryParam+"}")
	case model.ActionKindCustom:
		return buildCustomRoutePlan(plan, base)
	default:
		return routePlan{}, fmt.Errorf("modelhttp: model %s action %s has unsupported kind %q",
			schema.Name(), action.Name, action.Kind)
	}

	return plan, nil
}

func buildCustomRoutePlan(plan routePlan, base string) (routePlan, error) {
	action := plan.action

	if action.InputType == nil {
		return routePlan{}, fmt.Errorf("modelhttp: custom action %s has no input type", action.Name)
	}

	inputBase := derefType(action.InputType)
	plan.inputBase = inputBase
	plan.method = http.MethodPost
	plan.hasBody = true

	if inputBase.Kind() == reflect.Struct && inputBase != timeType {
		fields, err := httpfield.ReflectStruct(inputBase)
		if err != nil {
			return routePlan{}, fmt.Errorf("modelhttp: model %s action %s input: %w", plan.model.Name(), action.Name, err)
		}

		plan.inputFields = fields
		plan.hasBody = false

		pathSegments := []string{base, action.Name}

		for _, field := range fields {
			switch field.Location {
			case httpfield.Body:
				plan.hasBody = true
			case httpfield.Path:
				pathSegments = append(pathSegments, ":"+field.Name)
			}
		}

		plan.echoPath = joinPath(pathSegments...)

		specSegments := []string{base, action.Name}
		for _, field := range fields {
			if field.Location == httpfield.Path {
				specSegments = append(specSegments, "{"+field.Name+"}")
			}
		}

		plan.specPath = joinPath(specSegments...)

		return plan, nil
	}

	plan.echoPath = joinPath(base, action.Name)
	plan.specPath = plan.echoPath

	return plan, nil
}

func (a *Adapter) buildOperation(builder *openapi.Builder, plan routePlan) (*openapi.Operation, error) {
	operation := &openapi.Operation{
		OperationID: plan.model.Name() + "_" + plan.action.Name,
		Summary:     operationSummary(plan),
		Description: plan.action.Description,
		Tags:        []string{plan.model.Name()},
		Responses:   make(map[string]openapi.Response),
	}

	problem := builder.ProblemSchema()
	addErrorResponses(operation.Responses, problem)

	switch plan.action.Kind {
	case model.ActionKindIndex:
		operation.Parameters = append(operation.Parameters, indexParameters(builder, plan.model)...)
		operation.Parameters = append(operation.Parameters, includeParameter("Eager-load a declared relation; repeat for multiple relations."))
		operation.Responses["200"] = jsonResponse("OK", pageResponseSchema(builder, plan.model))
	case model.ActionKindShow:
		operation.Parameters = append(operation.Parameters, modelPathParameter(builder, plan))
		operation.Parameters = append(operation.Parameters, includeParameter("Eager-load a declared relation; repeat for multiple relations."))
		operation.Responses["200"] = jsonResponse("OK", builder.SchemaForModel(plan.model))
	case model.ActionKindStore:
		operation.RequestBody = modelRequestBody(builder, plan.model)
		operation.Responses["201"] = jsonResponse("Created", builder.SchemaForModel(plan.model))
	case model.ActionKindUpdate:
		operation.Parameters = append(operation.Parameters, modelPathParameter(builder, plan))
		operation.RequestBody = modelRequestBody(builder, plan.model)
		operation.Responses["200"] = jsonResponse("OK", builder.SchemaForModel(plan.model))
	case model.ActionKindDestroy:
		operation.Parameters = append(operation.Parameters, modelPathParameter(builder, plan))
		operation.Responses["204"] = openapi.Response{Description: "No Content"}
	case model.ActionKindCustom:
		if err := addCustomOperation(builder, operation, plan); err != nil {
			return nil, err
		}
	default:
		return nil, fmt.Errorf("unsupported action kind %q", plan.action.Kind)
	}

	return operation, nil
}

func addCustomOperation(builder *openapi.Builder, operation *openapi.Operation, plan routePlan) error {
	requiredBody := false

	for _, field := range plan.inputFields {
		switch field.Location {
		case httpfield.Query, httpfield.Header, httpfield.Path:
			operation.Parameters = append(operation.Parameters, openapi.Parameter{
				Name:     field.Name,
				In:       string(field.Location),
				Required: field.Location == httpfield.Path || hasRequiredRule(field.Rules),
				Schema:   builder.SchemaForRules(field.Type, field.Rules),
			})
		case httpfield.Body:
			if hasRequiredRule(field.Rules) {
				requiredBody = true
			}
		}
	}

	if plan.hasBody {
		operation.RequestBody = &openapi.RequestBody{
			Required: requiredBody,
			Content: map[string]openapi.MediaType{
				"application/json": {Schema: builder.SchemaForCustomInput(plan.action.InputType)},
			},
		}
	}

	operation.Responses["200"] = jsonResponse("OK", builder.SchemaForCustomOutput(plan.action.OutputType))

	return nil
}

func indexParameters(builder *openapi.Builder, schema *model.ModelSchema) []openapi.Parameter {
	params := []openapi.Parameter{
		{
			Name:        "limit",
			In:          "query",
			Description: "Maximum number of records to return.",
			Schema:      builder.SchemaForRules(reflect.TypeFor[int](), nil),
		},
		{
			Name:        "offset",
			In:          "query",
			Description: "Number of records to skip.",
			Schema:      builder.SchemaForRules(reflect.TypeFor[int](), nil),
		},
	}

	for _, field := range schema.QueryableFields() {
		params = append(params, openapi.Parameter{
			Name:        "filter." + field.Query.Name,
			In:          "query",
			Description: fmt.Sprintf("Filter records where %s equals the supplied value.", field.Query.Name),
			Schema:      builder.SchemaForField(field),
		})
	}

	params = append(params, openapi.Parameter{
		Name:        "sort",
		In:          "query",
		Description: "Sort by an allowlisted query field; prefix with '-' for descending. Repeat for multiple sorts.",
		Schema: &openapi.Schema{
			Type:  "array",
			Items: &openapi.Schema{Type: "string"},
		},
	})

	return params
}

func includeParameter(description string) openapi.Parameter {
	return openapi.Parameter{
		Name:        "include",
		In:          "query",
		Description: description,
		Schema: &openapi.Schema{
			Type:  "array",
			Items: &openapi.Schema{Type: "string"},
		},
	}
}

func pageResponseSchema(builder *openapi.Builder, schema *model.ModelSchema) *openapi.Schema {
	intSchema := func() *openapi.Schema {
		return &openapi.Schema{Type: "integer", Format: "int32"}
	}

	return &openapi.Schema{
		Type: "object",
		Properties: map[string]*openapi.Schema{
			"items":  {Type: "array", Items: builder.SchemaForModel(schema)},
			"total":  intSchema(),
			"limit":  intSchema(),
			"offset": intSchema(),
		},
		Required: []string{"items", "total", "limit", "offset"},
	}
}

func modelPathParameter(builder *openapi.Builder, plan routePlan) openapi.Parameter {
	return openapi.Parameter{
		Name:     plan.primaryParam,
		In:       "path",
		Required: true,
		Schema:   builder.SchemaForField(plan.primary),
	}
}

func modelRequestBody(builder *openapi.Builder, schema *model.ModelSchema) *openapi.RequestBody {
	return &openapi.RequestBody{
		Required: true,
		Content: map[string]openapi.MediaType{
			"application/json": {Schema: builder.InputSchemaForModel(schema)},
		},
	}
}

func jsonResponse(description string, schema *openapi.Schema) openapi.Response {
	return openapi.Response{
		Description: description,
		Content: map[string]openapi.MediaType{
			"application/json": {Schema: schema},
		},
	}
}

func addErrorResponses(responses map[string]openapi.Response, problem *openapi.Schema) {
	statuses := []struct {
		code string
		desc string
	}{
		{"400", "Bad Request"},
		{"401", "Unauthorized"},
		{"403", "Forbidden"},
		{"404", "Not Found"},
		{"409", "Conflict"},
		{"422", "Validation Failed"},
		{"429", "Too Many Requests"},
		{"500", "Internal Server Error"},
		{"503", "Service Unavailable"},
		{"504", "Gateway Timeout"},
	}

	for _, item := range statuses {
		responses[item.code] = openapi.Response{
			Description: item.desc,
			Content: map[string]openapi.MediaType{
				"application/problem+json": {Schema: problem},
			},
		}
	}
}

func operationSummary(plan routePlan) string {
	switch plan.action.Kind {
	case model.ActionKindIndex:
		return "List " + plan.model.Collection()
	case model.ActionKindShow:
		return "Get a " + plan.model.Name()
	case model.ActionKindStore:
		return "Create a " + plan.model.Name()
	case model.ActionKindUpdate:
		return "Update a " + plan.model.Name()
	case model.ActionKindDestroy:
		return "Delete a " + plan.model.Name()
	default:
		if plan.action.Description != "" {
			return plan.action.Description
		}

		return "Run " + plan.action.Name + " on " + plan.model.Name()
	}
}

func hasRequiredRule(rules []model.ValidationRule) bool {
	for _, rule := range rules {
		if rule.Name == "required" {
			return true
		}
	}

	return false
}

func joinPath(parts ...string) string {
	var builder strings.Builder

	for _, part := range parts {
		part = strings.Trim(part, "/")
		if part == "" {
			continue
		}

		builder.WriteString("/")
		builder.WriteString(part)
	}

	if builder.Len() == 0 {
		return "/"
	}

	return builder.String()
}

func derefType(t reflect.Type) reflect.Type {
	for t != nil && t.Kind() == reflect.Pointer {
		t = t.Elem()
	}

	return t
}

package openapi

import (
	"fmt"
	"reflect"
	"strings"

	"github.com/jordanbrauer/hex/model"
)

type schemaMode string

const (
	modeOutput       schemaMode = "output"
	modeInput        schemaMode = "input"
	modeCustomInput  schemaMode = "custom_input"
	modeCustomOutput schemaMode = "custom_output"
)

type schemaKey struct {
	typ  reflect.Type
	mode schemaMode
}

// Builder assembles an OpenAPI 3.1 document from model and custom action
// schemas. A Builder is not safe for concurrent mutation; construct it once at
// startup, add routes and schemas, then read Document.
type Builder struct {
	doc        *Document
	catalog    *model.Catalog
	components map[schemaKey]string
	owners     map[string]schemaKey
	problem    string
	fieldError string
}

// NewBuilder constructs a Builder with OpenAPI 3.1 metadata defaults applied.
func NewBuilder(opts Options, catalog *model.Catalog) *Builder {
	if opts.Title == "" {
		opts.Title = DefaultTitle
	}

	if opts.Version == "" {
		opts.Version = DefaultVersion
	}

	servers := append([]Server(nil), opts.Servers...)

	return &Builder{
		doc: &Document{
			OpenAPI: Version,
			Info: Info{
				Title:       opts.Title,
				Version:     opts.Version,
				Description: opts.Description,
			},
			Servers: servers,
			Paths:   make(map[string]*PathItem),
			Components: Components{
				Schemas: make(map[string]*Schema),
			},
		},
		catalog:    catalog,
		components: make(map[schemaKey]string),
		owners:     make(map[string]schemaKey),
	}
}

// Document returns the document under construction.
func (b *Builder) Document() *Document { return b.doc }

// AddOperation registers op for method and path, where path uses OpenAPI
// {param} placeholders. It fails on duplicate method+path entries.
func (b *Builder) AddOperation(method, path string, op *Operation) error {
	if op == nil {
		return fmt.Errorf("openapi: nil operation for %s %s", method, path)
	}

	if !strings.HasPrefix(path, "/") {
		return fmt.Errorf("openapi: path %q must start with '/'", path)
	}

	item := b.doc.Paths[path]
	if item == nil {
		item = &PathItem{}
		b.doc.Paths[path] = item
	}

	slot, err := operationSlot(item, method)
	if err != nil {
		return err
	}

	if *slot != nil {
		return fmt.Errorf("openapi: duplicate operation %s %s", strings.ToUpper(method), path)
	}

	*slot = op

	return nil
}

func operationSlot(item *PathItem, method string) (**Operation, error) {
	switch strings.ToLower(method) {
	case "get":
		return &item.Get, nil
	case "post":
		return &item.Post, nil
	case "put":
		return &item.Put, nil
	case "patch":
		return &item.Patch, nil
	case "delete":
		return &item.Delete, nil
	case "head":
		return &item.Head, nil
	case "options":
		return &item.Options, nil
	default:
		return nil, fmt.Errorf("openapi: unsupported HTTP method %q", method)
	}
}

// Ref returns a component schema reference for name.
func Ref(name string) *Schema {
	return &Schema{Ref: "#/components/schemas/" + name}
}

func (b *Builder) reserveName(key schemaKey, preferred string) string {
	if existing, ok := b.components[key]; ok {
		return existing
	}

	name := preferred
	for i := 2; ; i++ {
		if owner, used := b.owners[name]; !used || owner == key {
			b.components[key] = name
			b.owners[name] = key

			return name
		}

		name = fmt.Sprintf("%s%d", preferred, i)
	}
}

func (b *Builder) ensureComponent(key schemaKey, preferred string, build func(*Schema)) *Schema {
	if existing, ok := b.components[key]; ok {
		return Ref(existing)
	}

	name := b.reserveName(key, preferred)
	component := &Schema{Type: "object", Properties: make(map[string]*Schema)}
	b.doc.Components.Schemas[name] = component
	build(component)

	return Ref(name)
}

func (b *Builder) modelSchemaForType(t reflect.Type) *model.ModelSchema {
	if t == nil {
		return nil
	}

	base := t
	for base.Kind() == reflect.Pointer {
		base = base.Elem()
	}

	if b.catalog != nil {
		if schema, ok := b.catalog.Schema(base); ok {
			return schema
		}
	}

	schema, err := model.ReflectType(base)
	if err != nil {
		return nil
	}

	return schema
}

package factory

import (
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"

	"github.com/jordanbrauer/hex/cmd/hex/domain/generator"
)

// factoryField is one generated Definition initializer.
type factoryField struct {
	GoName string
	Expr   string
}

// factoryData feeds the factory template.
type factoryData struct {
	Base             string // Widget
	FactoryType      string // WidgetFactory
	File             string // widget_factory
	PtrFunc          string // widgetFactoryPtr
	SeqType          string // widgetFactorySequence
	ModelName        string // Widget
	ModelDir         string // widget
	ModelPackage     string // widget
	ModelImportAlias string // only set when the package name collides with an import
	ModelQualifier   string // widget or alias
	ModulePath       string
	DefinitionFields []factoryField
	PrimaryName      string
	CreatedAtName    string
	UpdatedAtName    string
	HasNullable      bool
}

// parsedField is the model metadata the factory generator reads from a
// project's generated model source.
type parsedField struct {
	GoName   string
	Kind     string
	Nullable bool
	Primary  bool
	Readonly bool
	OneOf    []string
}

// parsedModel is the subset of a domain model needed to generate a factory.
type parsedModel struct {
	TypeName    string
	PackageName string
	Dir         string
	Fields      []parsedField
}

// factoryBase strips a trailing Factory suffix so both `widget` and
// `widget-factory` name the WidgetFactory.
func factoryBase(name string) string {
	base := generator.PascalCase(name)
	trimmed := strings.TrimSuffix(base, "Factory")
	if trimmed != "" {
		base = trimmed
	}

	return base
}

// buildFactoryData resolves the target model and renders its field defaults
// into template data. It reads project sources and writes nothing.
func buildFactoryData(root, modulePath, factoryName, modelName string) (factoryData, error) {
	base := factoryBase(factoryName)
	modelArg := strings.TrimSpace(modelName)
	if modelArg == "" {
		modelArg = generator.SnakeCase(base)
	}

	if err := generator.ValidateName("model", modelArg); err != nil {
		return factoryData{}, err
	}

	model, err := findModel(root, modelArg)
	if err != nil {
		return factoryData{}, err
	}

	qualifier := model.PackageName
	alias := ""
	if importConflict(qualifier) {
		alias = qualifier + "model"
		qualifier = alias
	}

	lowerFactory := lowerFirst(generator.PascalCase(base) + "Factory")
	data := factoryData{
		Base:             base,
		FactoryType:      generator.PascalCase(base) + "Factory",
		File:             generator.SnakeCase(base) + "_factory",
		PtrFunc:          lowerFactory + "Ptr",
		SeqType:          lowerFactory + "Sequence",
		ModelName:        model.TypeName,
		ModelDir:         filepath.Base(model.Dir),
		ModelPackage:     model.PackageName,
		ModelImportAlias: alias,
		ModelQualifier:   qualifier,
		ModulePath:       modulePath,
	}

	for _, field := range model.Fields {
		if field.Primary && field.Kind == "string" && data.PrimaryName == "" {
			data.PrimaryName = field.GoName
		}

		if field.GoName == "CreatedAt" && field.Kind == "time" && data.CreatedAtName == "" {
			data.CreatedAtName = field.GoName
		}

		if field.GoName == "UpdatedAt" && field.Kind == "time" && data.UpdatedAtName == "" {
			data.UpdatedAtName = field.GoName
		}

		if field.Primary || field.Readonly {
			continue
		}

		expr, ok := fakerExpr(field, "f.faker")
		if !ok {
			continue
		}

		if field.Nullable {
			data.HasNullable = true
			expr = fmt.Sprintf("%s(%s)", data.PtrFunc, expr)
		}

		data.DefinitionFields = append(data.DefinitionFields, factoryField{
			GoName: field.GoName,
			Expr:   expr,
		})
	}

	return data, nil
}

// findModel locates the named model struct under domain/. It tries the
// conventional domain/<package> directory first, then scans domain packages so
// a --model spelling with a different separator still resolves.
func findModel(root, modelArg string) (parsedModel, error) {
	typeName := generator.PascalCase(modelArg)

	direct := filepath.Join(root, "domain", generator.GoPackageName(modelArg))
	if model, err := parseModelDir(direct, typeName); err == nil {
		return model, nil
	} else if !errors.Is(err, fs.ErrNotExist) && !errors.Is(err, errModelNotFound) {
		return parsedModel{}, err
	}

	domainDir := filepath.Join(root, "domain")
	entries, err := os.ReadDir(domainDir)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return parsedModel{}, fmt.Errorf("model %q not found under domain/ (run hex make model %s first)", modelArg, modelArg)
		}

		return parsedModel{}, fmt.Errorf("read domain/: %w", err)
	}

	var found []parsedModel

	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}

		model, err := parseModelDir(filepath.Join(domainDir, entry.Name()), typeName)
		if err == nil {
			found = append(found, model)
		} else if !errors.Is(err, fs.ErrNotExist) && !errors.Is(err, errModelNotFound) {
			return parsedModel{}, err
		}
	}

	switch len(found) {
	case 0:
		return parsedModel{}, fmt.Errorf("model %q not found under domain/ (run hex make model %s first)", modelArg, modelArg)
	case 1:
		return found[0], nil
	default:
		return parsedModel{}, fmt.Errorf("model %q is ambiguous: declared in multiple domain packages", modelArg)
	}
}

var errModelNotFound = errors.New("model not found")

func parseModelDir(dir, typeName string) (parsedModel, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return parsedModel{}, err
	}

	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".go" || strings.HasSuffix(entry.Name(), "_test.go") {
			continue
		}

		path := filepath.Join(dir, entry.Name())

		model, ok, err := parseModelFile(path, typeName)
		if err != nil {
			return parsedModel{}, fmt.Errorf("parse %s: %w", path, err)
		}

		if ok {
			model.Dir = dir

			return model, nil
		}
	}

	return parsedModel{}, errModelNotFound
}

func parseModelFile(path, typeName string) (parsedModel, bool, error) {
	source, err := os.ReadFile(path) //nolint:gosec // G304: path is under the generator project root
	if err != nil {
		return parsedModel{}, false, err
	}

	file, err := parser.ParseFile(token.NewFileSet(), path, source, 0)
	if err != nil {
		return parsedModel{}, false, err
	}

	st := findStructType(file, typeName)
	if st == nil {
		return parsedModel{}, false, nil
	}

	model := parsedModel{
		TypeName:    typeName,
		PackageName: file.Name.Name,
	}

	for _, field := range st.Fields.List {
		if parsed, ok := classifyModelField(field); ok {
			model.Fields = append(model.Fields, parsed)
		}
	}

	return model, true, nil
}

func findStructType(file *ast.File, typeName string) *ast.StructType {
	for _, decl := range file.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok || gen.Tok != token.TYPE {
			continue
		}

		for _, spec := range gen.Specs {
			ts, ok := spec.(*ast.TypeSpec)
			if !ok || ts.Name.Name != typeName {
				continue
			}

			if st, ok := ts.Type.(*ast.StructType); ok {
				return st
			}
		}
	}

	return nil
}

func classifyModelField(field *ast.Field) (parsedField, bool) {
	if len(field.Names) == 0 {
		return parsedField{}, false
	}

	kind, nullable := classifyType(field.Type)
	tags := parseStructTag(field.Tag)
	modelTag := tags.Get("model")
	name := field.Names[0].Name

	parsed := parsedField{
		GoName:   name,
		Kind:     kind,
		Nullable: nullable,
		Readonly: hasModelDirective(modelTag, "readonly"),
		OneOf:    validateOneOf(tags.Get("validate")),
	}

	if hasModelDirective(modelTag, "primary") || (name == "ID" && kind == "string" && modelTag == "") {
		parsed.Primary = true

		return parsed, true
	}

	if hasModelDirective(modelTag, "transient") ||
		strings.Contains(modelTag, "belongs_to=") || strings.Contains(modelTag, "has_many=") || strings.Contains(modelTag, "many_to_many=") {
		return parsedField{}, false
	}

	return parsed, true
}

func hasModelDirective(tag, directive string) bool {
	for _, part := range strings.FieldsFunc(tag, func(r rune) bool { return r == ',' || r == ' ' }) {
		if part == directive {
			return true
		}
	}

	return false
}

func parseStructTag(lit *ast.BasicLit) reflect.StructTag {
	if lit == nil {
		return ""
	}

	raw, err := strconv.Unquote(lit.Value)
	if err != nil {
		return ""
	}

	return reflect.StructTag(raw)
}

func validateOneOf(tag string) []string {
	for _, rule := range strings.Split(tag, ",") {
		rule = strings.TrimSpace(rule)
		if strings.HasPrefix(rule, "oneof=") {
			return strings.Fields(strings.TrimPrefix(rule, "oneof="))
		}
	}

	return nil
}

func classifyType(expr ast.Expr) (kind string, nullable bool) {
	switch t := expr.(type) {
	case *ast.StarExpr:
		kind, _ = classifyType(t.X)

		return kind, true
	case *ast.Ident:
		switch t.Name {
		case "string", "int", "int64", "float64", "bool":
			return t.Name, false
		}
	case *ast.SelectorExpr:
		if ident, ok := t.X.(*ast.Ident); ok && ident.Name == "time" && t.Sel.Name == "Time" {
			return "time", false
		}
	case *ast.ArrayType:
		if t.Len == nil {
			if ident, ok := t.Elt.(*ast.Ident); ok && ident.Name == "byte" {
				return "bytes", false
			}
		}
	}

	return "other", false
}

func fakerExpr(field parsedField, faker string) (string, bool) {
	if len(field.OneOf) > 0 && field.Kind == "string" && !field.Nullable {
		return fmt.Sprintf("%s.RandomString([]string{%s})", faker, quoteStrings(field.OneOf)), true
	}

	name := strings.ToLower(field.GoName)

	switch field.Kind {
	case "string":
		switch {
		case strings.Contains(name, "email"):
			return faker + ".Email()", true
		case strings.Contains(name, "url") || strings.Contains(name, "website") || strings.Contains(name, "link"):
			return faker + ".URL()", true
		case strings.Contains(name, "phone"):
			return faker + ".Phone()", true
		case strings.Contains(name, "name") || strings.Contains(name, "title"):
			return faker + ".Name()", true
		case strings.Contains(name, "description") || strings.Contains(name, "summary") || strings.Contains(name, "body") || strings.Contains(name, "content"):
			return faker + ".Sentence(4)", true
		default:
			return faker + ".Word()", true
		}
	case "int":
		return faker + ".IntRange(1, 1000)", true
	case "int64":
		return "int64(" + faker + ".IntRange(1, 1000))", true
	case "float64":
		return faker + ".Price(1, 1000)", true
	case "bool":
		return faker + ".Bool()", true
	case "time":
		return faker + ".Date()", true
	case "bytes":
		return "[]byte(" + faker + ".Word())", true
	default:
		return "", false
	}
}

func quoteStrings(values []string) string {
	quoted := make([]string, 0, len(values))
	for _, value := range values {
		quoted = append(quoted, strconv.Quote(value))
	}

	return strings.Join(quoted, ", ")
}

func importConflict(pkg string) bool {
	switch pkg {
	case "context", "errors", "fmt", "time", "gofakeit":
		return true
	default:
		return false
	}
}

func lowerFirst(s string) string {
	if s == "" {
		return s
	}

	return strings.ToLower(s[:1]) + s[1:]
}

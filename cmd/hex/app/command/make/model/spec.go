package model

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/jordanbrauer/hex/cmd/hex/domain/generator"
	"github.com/jordanbrauer/hex/str"
)

// modelConfig carries the raw command flags into model-data construction.
type modelConfig struct {
	Fields     []string
	Relations  []string
	Table      string
	Adapter    string
	Dialect    string
	DialectSet bool
	Migration  bool
}

// modelImport is one import the generated model package needs for a relation
// target.
type modelImport struct {
	Alias string
	Path  string
}

// modelField is one struct field with its Go type, tags, SQL mapping, and
// adapter scan metadata.
type modelField struct {
	GoName     string
	Name       string
	GoType     string
	Tag        string
	Kind       string
	SQLType    string
	DBColumn   string
	Nullable   bool
	Primary    bool
	ReadOnly   bool
	Relation   bool
	Validation string
	References string

	// Migration rendering metadata.
	MigrationColumn string
	Last            bool

	// Adapter scan metadata.
	NullType    string
	ScanVar     string
	ScanArg     string
	ScanAssigns []string
}

// modelRelation is one resolved relation field on the generated model.
type modelRelation struct {
	Name        string
	GoName      string
	Kind        string
	Target      string
	TargetPkg   string
	Ref         string
	GoType      string
	Tag         string
	Key         string
	Pivot       string
	TargetTable string
}

// modelPivot is one many-to-many join table emitted in the migration.
type modelPivot struct {
	Table        string
	OwnerTable   string
	TargetTable  string
	OwnerColumn  string
	TargetColumn string
}

// modelData feeds every generated model template and the catalog wiring.
type modelData struct {
	Name             string
	Package          string
	ModulePath       string
	Table            string
	TableOverride    bool
	Timestamp        string
	MigrationName    string
	Dialect          string
	HasMigration     bool
	HasAdapter       bool
	DomainImportPath string

	// Provider catalog wiring.
	DomainImportAlias string
	DomainQualifier   string
	ModelDefine       string

	// Adapter domain import wiring.
	AdapterDomainAlias string
	AdapterQualifier   string

	Fields        []modelField
	Persisted     []modelField
	userFieldList []modelField
	Imports       []modelImport
	Relations     []modelRelation
	Pivots        []modelPivot
	ScanArgs      string
	InsertArgs    string
	UpdateArgs    string
	SelectSQL     string
	GetSQL        string
	InsertSQL     string
	UpdateSQL     string
	DeleteSQL     string
}

// buildModelData validates and resolves every flag into template data. It
// reads existing migration filenames to pick a unique timestamp but writes
// nothing.
func buildModelData(name, modulePath, root string, cfg modelConfig) (modelData, error) {
	if err := generator.ValidateName("model", name); err != nil {
		return modelData{}, err
	}

	pkg := generator.GoPackageName(name)
	if err := generator.ValidateName("model package", pkg); err != nil {
		return modelData{}, err
	}

	pascal := generator.PascalCase(name)
	if pkg == "repository" || pascal == "Repository" || pascal == "ErrNotFound" {
		return modelData{}, fmt.Errorf("model name %q conflicts with generated repository symbols", name)
	}

	dialect, adapter, err := resolveDialect(cfg)
	if err != nil {
		return modelData{}, err
	}

	table, override, err := resolveTable(cfg.Table, pascal)
	if err != nil {
		return modelData{}, err
	}

	fields, err := parseFields(cfg.Fields)
	if err != nil {
		return modelData{}, err
	}

	relations, err := parseRelations(cfg.Relations)
	if err != nil {
		return modelData{}, err
	}

	data := modelData{
		Name:             pascal,
		Package:          pkg,
		ModulePath:       modulePath,
		Table:            table,
		TableOverride:    override,
		Timestamp:        nextMigrationTimestamp(root),
		MigrationName:    "create_" + table,
		Dialect:          dialect,
		HasMigration:     cfg.Migration,
		HasAdapter:       adapter != "",
		DomainImportPath: modulePath + "/domain/" + pkg,
		userFieldList:    fields,
	}

	if err := assembleFields(&data, fields, relations); err != nil {
		return modelData{}, err
	}

	assembleProviderRefs(&data)
	assembleAdapterRefs(&data)
	assembleSQL(&data)
	assembleTags(&data)

	return data, nil
}

// nextMigrationTimestamp returns the current UTC timestamp in golang-migrate's
// 14-digit form, bumped forward one second at a time until no existing
// migration file uses that version. Sequential model generations in the same
// second therefore get distinct, sortable versions instead of duplicate ones.
func nextMigrationTimestamp(root string) string {
	dir := filepath.Join(root, "database", "migrations")
	ts := time.Now().UTC()

	for {
		candidate := ts.Format("20060102150405")
		if !migrationTimestampTaken(dir, candidate) {
			return candidate
		}

		ts = ts.Add(time.Second)
	}
}

// migrationTimestampTaken reports whether dir already has a migration whose
// filename starts with the 14-digit version.
func migrationTimestampTaken(dir, version string) bool {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false
	}

	prefix := version + "_"
	for _, entry := range entries {
		if !entry.IsDir() && strings.HasPrefix(entry.Name(), prefix) {
			return true
		}
	}

	return false
}

// resolveDialect validates --adapter and --dialect, rejecting conflicts.
func resolveDialect(cfg modelConfig) (dialect, adapter string, err error) {
	dialect = strings.ToLower(strings.TrimSpace(cfg.Dialect))
	if dialect == "" {
		dialect = "sqlite"
	}

	if dialect != "sqlite" && dialect != "postgres" {
		return "", "", fmt.Errorf("unsupported dialect %q (want sqlite or postgres)", cfg.Dialect)
	}

	adapter = strings.ToLower(strings.TrimSpace(cfg.Adapter))
	if adapter == "none" {
		adapter = ""
	}

	if adapter != "" && adapter != "sqlite" && adapter != "postgres" {
		return "", "", fmt.Errorf("unsupported adapter dialect %q (want sqlite, postgres, or none)", cfg.Adapter)
	}

	if adapter != "" {
		if cfg.DialectSet && dialect != adapter {
			return "", "", fmt.Errorf("--adapter %s conflicts with --dialect %s", adapter, dialect)
		}

		dialect = adapter
	}

	return dialect, adapter, nil
}

// resolveTable applies an explicit --table override or defaults to plural
// snake_case of the model type.
func resolveTable(override, pascal string) (string, bool, error) {
	def := str.Plural(str.SnakeCase(pascal))
	if override == "" {
		return def, false, nil
	}

	if !validSnakeName(override) {
		return "", false, fmt.Errorf("invalid table %q (want lower snake_case)", override)
	}

	return override, override != def, nil
}

// parseFields parses repeatable --field name:type[:rules] declarations.
func parseFields(specs []string) ([]modelField, error) {
	seen := map[string]bool{"id": true, "created_at": true, "updated_at": true}
	out := make([]modelField, 0, len(specs))

	for _, raw := range specs {
		field, err := parseField(raw)
		if err != nil {
			return nil, err
		}

		if seen[field.Name] {
			return nil, fmt.Errorf("duplicate or reserved field %q", field.Name)
		}

		seen[field.Name] = true
		out = append(out, field)
	}

	return out, nil
}

// parseField parses one name:type[:rules] declaration.
func parseField(raw string) (modelField, error) {
	parts := strings.SplitN(raw, ":", 3)
	if len(parts) < 2 {
		return modelField{}, fmt.Errorf("invalid --field %q (want name:type[:rules])", raw)
	}

	name := strings.TrimSpace(parts[0])
	if err := generator.ValidateName("field", name); err != nil {
		return modelField{}, err
	}

	kind, goType, nullable, err := parseFieldType(strings.TrimSpace(parts[1]))
	if err != nil {
		return modelField{}, fmt.Errorf("field %q: %w", name, err)
	}

	rules := ""
	if len(parts) == 3 {
		rules, err = normalizeRules(strings.TrimSpace(parts[2]), kind)
		if err != nil {
			return modelField{}, fmt.Errorf("field %q: %w", name, err)
		}
	}

	snake := str.SnakeCase(name)

	return modelField{
		GoName:     goFieldName(snake),
		Name:       snake,
		GoType:     goType,
		Kind:       kind,
		DBColumn:   snake,
		Nullable:   nullable,
		Validation: rules,
	}, nil
}

// parseFieldType resolves a user-facing type spelling to a Go kind/type.
func parseFieldType(raw string) (kind, goType string, nullable bool, err error) {
	if strings.HasSuffix(raw, "?") {
		nullable = true
		raw = strings.TrimSuffix(raw, "?")
	}

	switch strings.ToLower(raw) {
	case "string", "text", "uuid", "email":
		kind, goType = "string", "string"
	case "int", "integer":
		kind, goType = "int", "int"
	case "int64", "bigint":
		kind, goType = "int64", "int64"
	case "float", "float64", "decimal", "number":
		kind, goType = "float64", "float64"
	case "bool", "boolean":
		kind, goType = "bool", "bool"
	case "time", "timestamp", "datetime":
		kind, goType = "time", "time.Time"
	case "bytes", "blob", "binary":
		kind, goType = "bytes", "[]byte"
	default:
		return "", "", false, fmt.Errorf("unsupported type %q (want string, int, int64, float64, bool, time, or bytes)", raw)
	}

	if nullable {
		if kind == "bytes" {
			return "", "", false, errors.New("nullable bytes fields are not supported")
		}

		goType = "*" + goType
	}

	return kind, goType, nullable, nil
}

// normalizeRules validates and canonicalises a validate tag rule list for the
// field kind.
func normalizeRules(raw, kind string) (string, error) {
	if raw == "" {
		return "", nil
	}

	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))

	for _, part := range parts {
		rule := strings.TrimSpace(part)
		if err := validateRule(rule, kind); err != nil {
			return "", err
		}

		out = append(out, rule)
	}

	return strings.Join(out, ","), nil
}

// validateRule checks the shared model validate-tag grammar and rule/type
// compatibility for kind.
func validateRule(rule, kind string) error {
	if rule == "" {
		return errors.New("empty validation rule")
	}

	if strings.ContainsAny(rule, "`\"\n\r") {
		return fmt.Errorf("invalid validation rule %q", rule)
	}

	name, value, hasValue := strings.Cut(rule, "=")
	name = strings.TrimSpace(name)
	value = strings.TrimSpace(value)

	switch name {
	case "required", "email", "url", "uuid":
		if hasValue {
			return fmt.Errorf("validation rule %q does not take a value", rule)
		}
	case "min", "max", "len", "gte", "gt", "lte", "lt", "eq", "oneof":
		if !hasValue || value == "" {
			return fmt.Errorf("validation rule %q requires a value", rule)
		}
	default:
		return fmt.Errorf("unknown validation rule %q", rule)
	}

	return validateRuleKind(kind, rule, name, value)
}

// validateRuleKind mirrors model/validation.go's rule compatibility so the
// generator rejects rules that would fail model registration at boot.
func validateRuleKind(kind, rule, name, value string) error {
	if !ruleAllowedForKind(kind, name) {
		return fmt.Errorf("validate rule %q is not supported on %s fields", rule, kindLabel(kind))
	}

	switch kind {
	case "string", "bytes":
		if name == "min" || name == "max" || name == "len" {
			n, err := strconv.Atoi(value)
			if err != nil || n < 0 {
				return fmt.Errorf("invalid %s value %q: want a non-negative integer", name, value)
			}
		}
	case "int", "int64":
		return validateNumericRule(name, value, func(v string) error {
			_, err := strconv.ParseInt(v, 10, 64)

			return err
		})
	case "float64":
		return validateNumericRule(name, value, func(v string) error {
			_, err := strconv.ParseFloat(v, 64)

			return err
		})
	}

	return nil
}

// ruleAllowedForKind reports whether a rule name is valid for kind.
func ruleAllowedForKind(kind, name string) bool {
	switch kind {
	case "string":
		return allowedRule(name, "required", "min", "max", "len", "email", "url", "uuid", "oneof")
	case "bytes":
		return allowedRule(name, "required", "min", "max", "len")
	case "int", "int64", "float64":
		return allowedRule(name, "required", "min", "max", "gte", "gt", "lte", "lt", "eq", "oneof")
	case "bool", "time":
		return name == "required"
	default:
		return false
	}
}

// allowedRule reports whether name appears in allowed.
func allowedRule(name string, allowed ...string) bool {
	for _, candidate := range allowed {
		if name == candidate {
			return true
		}
	}

	return false
}

// kindLabel names a field kind for validation error messages.
func kindLabel(kind string) string {
	switch kind {
	case "int", "int64", "float64":
		return "numeric"
	case "bytes":
		return "slice"
	case "time":
		return "time.Time"
	default:
		return kind
	}
}

// validateNumericRule checks numeric rule values and oneof members with parse.
func validateNumericRule(name, value string, parse func(string) error) error {
	if name == "required" || name == "oneof" {
		if name == "oneof" {
			return validateOneOfValues(name, value, parse)
		}

		return nil
	}

	if err := parse(value); err != nil {
		return fmt.Errorf("invalid %s value %q: %w", name, value, err)
	}

	return nil
}

// validateOneOfValues checks every whitespace-separated oneof member.
func validateOneOfValues(name, value string, parse func(string) error) error {
	values := strings.Fields(value)
	if len(values) == 0 {
		return fmt.Errorf("invalid %s value %q: no values", name, value)
	}

	for _, member := range values {
		if err := parse(member); err != nil {
			return fmt.Errorf("invalid %s value %q: %w", name, value, err)
		}
	}

	return nil
}

// parseRelations parses repeatable --relation field:kind[:target[:pivot]].
func parseRelations(specs []string) ([]modelRelation, error) {
	out := make([]modelRelation, 0, len(specs))

	for _, raw := range specs {
		rel, err := parseRelation(raw)
		if err != nil {
			return nil, err
		}

		out = append(out, rel)
	}

	return out, nil
}

// parseRelation parses one relation declaration.
func parseRelation(raw string) (modelRelation, error) {
	parts := strings.Split(raw, ":")
	if len(parts) < 2 || len(parts) > 4 {
		return modelRelation{}, fmt.Errorf("invalid --relation %q (want field:kind[:target[:pivot]])", raw)
	}

	field := strings.TrimSpace(parts[0])
	if err := generator.ValidateName("relation field", field); err != nil {
		return modelRelation{}, err
	}

	kind := strings.TrimSpace(parts[1])
	if kind != "belongs_to" && kind != "has_many" && kind != "many_to_many" {
		return modelRelation{}, fmt.Errorf("invalid relation kind %q (want belongs_to, has_many, or many_to_many)", kind)
	}

	snake := str.SnakeCase(field)
	targetRaw := strings.TrimSpace(parts[2])
	if targetRaw == "" {
		targetRaw = str.Singular(snake)
	}

	if err := generator.ValidateName("relation target", targetRaw); err != nil {
		return modelRelation{}, err
	}

	target := generator.PascalCase(targetRaw)
	pivot := ""
	if len(parts) == 4 {
		pivot = strings.TrimSpace(parts[3])
	}

	if kind != "many_to_many" && pivot != "" {
		return modelRelation{}, fmt.Errorf("relation %q: pivot is only valid for many_to_many", field)
	}

	if pivot != "" && !validSnakeName(pivot) {
		return modelRelation{}, fmt.Errorf("relation %q: invalid pivot %q (want lower snake_case)", field, pivot)
	}

	return modelRelation{
		Name:      snake,
		GoName:    goFieldName(snake),
		Kind:      kind,
		Target:    target,
		TargetPkg: generator.GoPackageName(target),
		Pivot:     pivot,
	}, nil
}

// assembleFields builds the final struct and SQL field lists, resolving
// relation targets, foreign keys, and pivots.
func assembleFields(data *modelData, userFields []modelField, relations []modelRelation) error {
	seen := map[string]bool{"id": true, "created_at": true, "updated_at": true}
	for _, field := range userFields {
		seen[field.Name] = true
	}

	if err := validateRelationFieldNames(seen, relations); err != nil {
		return err
	}

	imports := map[string]modelImport{}
	relFields := make([]modelField, 0, len(relations))
	autoFK := make([]modelField, 0)
	pivots := make([]modelPivot, 0)
	seenPivots := map[string]bool{}
	singularOwner := singularSnake(data.Name)

	for i := range relations {
		rel := &relations[i]
		if err := resolveRelationTarget(data, rel, imports); err != nil {
			return err
		}

		rel.GoType = relationGoType(rel)
		relFields = append(relFields, modelField{
			GoName:   rel.GoName,
			Name:     rel.Name,
			GoType:   rel.GoType,
			Relation: true,
		})

		if err := handleRelation(data, rel, userFields, seen, &autoFK, &pivots, seenPivots, singularOwner); err != nil {
			return err
		}
	}

	if err := finishRelationFields(data, relations, relFields, autoFK); err != nil {
		return err
	}

	data.Pivots = pivots
	data.Imports = sortedImports(imports)

	return nil
}

// validateRelationFieldNames rejects relation fields that collide with model
// fields or each other.
func validateRelationFieldNames(seen map[string]bool, relations []modelRelation) error {
	relSeen := map[string]bool{}

	for _, rel := range relations {
		if seen[rel.Name] || relSeen[rel.Name] {
			return fmt.Errorf("duplicate or reserved relation field %q", rel.Name)
		}

		relSeen[rel.Name] = true
	}

	return nil
}

// handleRelation resolves one relation's key/pivot and FK contributions.
func handleRelation(
	data *modelData,
	rel *modelRelation,
	userFields []modelField,
	seen map[string]bool,
	autoFK *[]modelField,
	pivots *[]modelPivot,
	seenPivots map[string]bool,
	singularOwner string,
) error {
	switch rel.Kind {
	case "belongs_to":
		return resolveBelongsTo(data, rel, userFields, seen, autoFK)
	case "has_many":
		rel.Key = singularOwner + "_id"

		return nil
	case "many_to_many":
		return resolveManyToMany(data, rel, pivots, seenPivots, singularOwner)
	default:
		return fmt.Errorf("relation %q: unsupported kind %q", rel.Name, rel.Kind)
	}
}

// resolveManyToMany computes the pivot table and appends it to the migration.
func resolveManyToMany(
	data *modelData,
	rel *modelRelation,
	pivots *[]modelPivot,
	seenPivots map[string]bool,
	singularOwner string,
) error {
	if rel.Target == data.Name {
		return fmt.Errorf("relation %q: self many_to_many is not supported", rel.Name)
	}

	if rel.Pivot == "" {
		rel.Pivot = pivotName(data.Name, rel.Target)
	}

	if seenPivots[rel.Pivot] {
		return fmt.Errorf("duplicate pivot table %q", rel.Pivot)
	}

	seenPivots[rel.Pivot] = true
	*pivots = append(*pivots, modelPivot{
		Table:        rel.Pivot,
		OwnerTable:   data.Table,
		TargetTable:  str.Plural(str.SnakeCase(rel.Target)),
		OwnerColumn:  singularOwner + "_id",
		TargetColumn: singularSnake(rel.Target) + "_id",
	})

	return nil
}

// sortedImports returns relation imports sorted by path.
func sortedImports(imports map[string]modelImport) []modelImport {
	list := make([]modelImport, 0, len(imports))
	for _, imp := range imports {
		list = append(list, imp)
	}

	sort.Slice(list, func(i, j int) bool { return list[i].Path < list[j].Path })

	return list
}

// resolveRelationTarget resolves a relation's target import/ref and table.
func resolveRelationTarget(data *modelData, rel *modelRelation, imports map[string]modelImport) error {
	rel.TargetTable = str.Plural(str.SnakeCase(rel.Target))

	if rel.Target == data.Name {
		rel.Ref = data.Name

		return nil
	}

	if rel.TargetPkg == data.Package {
		return fmt.Errorf("relation %q: target %s resolves to the same package %q; choose another target", rel.Name, rel.Target, data.Package)
	}

	if err := generator.ValidateName("relation target package", rel.TargetPkg); err != nil {
		return err
	}

	alias := ""
	if rel.TargetPkg == "time" {
		alias = rel.TargetPkg + "model"
	}

	rel.Ref = rel.TargetPkg + "." + rel.Target
	if alias != "" {
		rel.Ref = alias + "." + rel.Target
	}

	imports[rel.TargetPkg] = modelImport{Alias: alias, Path: data.ModulePath + "/domain/" + rel.TargetPkg}

	return nil
}

// relationGoType returns the Go type of a relation field.
func relationGoType(rel *modelRelation) string {
	if rel.Kind == "belongs_to" {
		return "*" + rel.Ref
	}

	return "[]" + rel.Ref
}

// resolveBelongsTo computes a belongs_to key and adds an auto FK field when
// the user did not declare the key column explicitly.
func resolveBelongsTo(
	data *modelData,
	rel *modelRelation,
	userFields []modelField,
	seen map[string]bool,
	autoFK *[]modelField,
) error {
	key := singularSnake(rel.Target) + "_id"
	rel.Key = key

	for i := range userFields {
		if userFields[i].Name == key {
			userFields[i].References = rel.TargetTable
			rel.Key = key

			return nil
		}
	}

	for i := range *autoFK {
		if (*autoFK)[i].Name == key {
			return nil
		}
	}

	if seen[key] {
		return fmt.Errorf("relation %q: foreign key field %q collides with another field", rel.Name, key)
	}

	seen[key] = true
	*autoFK = append(*autoFK, modelField{
		GoName:     goFieldName(key),
		Name:       key,
		GoType:     "string",
		Kind:       "string",
		DBColumn:   key,
		References: rel.TargetTable,
	})

	return nil
}

// finishRelationFields assembles the final field order and assigns relation
// tags.
func finishRelationFields(
	data *modelData,
	relations []modelRelation,
	relFields []modelField,
	autoFK []modelField,
) error {
	fields := make([]modelField, 0, len(relFields)+len(autoFK)+2)
	fields = append(fields, modelField{
		GoName: "ID", Name: "id", GoType: "string", Kind: "string", DBColumn: "id", Primary: true,
	})
	fields = append(fields, data.userFieldList...)
	fields = append(fields, autoFK...)
	fields = append(fields, relFields...)
	fields = append(fields,
		modelField{GoName: "CreatedAt", Name: "created_at", GoType: "time.Time", Kind: "time", DBColumn: "created_at", ReadOnly: true},
		modelField{GoName: "UpdatedAt", Name: "updated_at", GoType: "time.Time", Kind: "time", DBColumn: "updated_at", ReadOnly: true},
	)

	for i := range relations {
		rel := &relations[i]
		switch rel.Kind {
		case "belongs_to":
			rel.Tag = "belongs_to=" + rel.Key
		case "has_many":
			rel.Tag = "has_many=" + rel.Key
		case "many_to_many":
			rel.Tag = "many_to_many=" + rel.Pivot
		}

		for j := range fields {
			if fields[j].Relation && fields[j].Name == rel.Name {
				fields[j].Tag = `model:"` + rel.Tag + `"`
			}
		}
	}

	data.Fields = fields
	data.Relations = relations
	persisted := make([]modelField, 0, len(fields))
	for _, field := range fields {
		if !field.Relation {
			persisted = append(persisted, field)
		}
	}

	data.Persisted = persisted

	return nil
}

// assembleProviderRefs computes the app/provider/models.go import alias and
// model.Define expression.
func assembleProviderRefs(data *modelData) {
	if data.Package == "model" || data.Package == "modelprovider" || data.Package == "provider" {
		data.DomainImportAlias = data.Package + "domain"
		data.DomainQualifier = data.DomainImportAlias
	} else {
		data.DomainQualifier = data.Package
	}

	data.ModelDefine = "model.Define[" + data.DomainQualifier + "." + data.Name + "]"
	if data.TableOverride {
		data.ModelDefine += fmt.Sprintf("(model.WithTable(%s))", strconv.Quote(data.Table))
	} else {
		data.ModelDefine += "()"
	}
}

// assembleAdapterRefs computes the SQL adapter's domain import alias.
func assembleAdapterRefs(data *modelData) {
	switch data.Package {
	case "model", "sql", "context", "errors":
		data.AdapterDomainAlias = data.Package + "domain"
		data.AdapterQualifier = data.AdapterDomainAlias
	default:
		data.AdapterQualifier = data.Package
	}
}

// assembleSQL derives SQL types, migration columns, and adapter queries.
func assembleSQL(data *modelData) {
	for i := range data.Persisted {
		field := &data.Persisted[i]
		field.SQLType = sqlType(field.Kind, data.Dialect)
		field.MigrationColumn = migrationColumn(*field)
		field.Last = i == len(data.Persisted)-1
		prepareScan(field)
	}

	data.ScanArgs = joinScanArgs(data.Persisted)
	data.InsertArgs = joinArgExprs(data.Persisted, "input")
	data.UpdateArgs = joinUpdateArgs(data.Persisted)
	data.SelectSQL = "SELECT " + joinColumns(data.Persisted) + " FROM " + data.Table

	primary := primaryField(data.Persisted)
	data.GetSQL = data.SelectSQL + " WHERE " + primary.DBColumn + " = " + placeholder(data.Dialect, 1)
	data.DeleteSQL = "DELETE FROM " + data.Table + " WHERE " + primary.DBColumn + " = " + placeholder(data.Dialect, 1)
	data.InsertSQL = buildInsertSQL(data)
	data.UpdateSQL = buildUpdateSQL(data)
}

// assembleTags assigns the full struct tag strings for every field.
func assembleTags(data *modelData) {
	for i := range data.Fields {
		field := &data.Fields[i]
		switch {
		case field.Relation:
			// relation tags are already populated during relation assembly
		case field.Primary:
			field.Tag = `model:"primary" db:"` + field.DBColumn + `"`
		case field.ReadOnly:
			field.Tag = `model:"readonly" db:"` + field.DBColumn + `"`
		case field.Validation != "":
			field.Tag = `db:"` + field.DBColumn + `" validate:"` + field.Validation + `"`
		default:
			field.Tag = `db:"` + field.DBColumn + `"`
		}
	}
}

// primaryField returns the model's primary field from persisted.
func primaryField(persisted []modelField) modelField {
	for _, field := range persisted {
		if field.Primary {
			return field
		}
	}

	return modelField{DBColumn: "id"}
}

// joinColumns joins persisted DB column names.
func joinColumns(persisted []modelField) string {
	cols := make([]string, len(persisted))
	for i, field := range persisted {
		cols[i] = field.DBColumn
	}

	return strings.Join(cols, ", ")
}

// joinScanArgs builds the scanner.Scan argument expression list.
func joinScanArgs(persisted []modelField) string {
	args := make([]string, len(persisted))
	for i, field := range persisted {
		args[i] = field.ScanArg
	}

	return strings.Join(args, ", ")
}

// joinArgExprs builds input field argument expressions for INSERT.
func joinArgExprs(persisted []modelField, prefix string) string {
	args := make([]string, len(persisted))
	for i, field := range persisted {
		args[i] = prefix + "." + field.GoName
	}

	return strings.Join(args, ", ")
}

// joinUpdateArgs builds UPDATE argument expressions: non-primary fields then id.
func joinUpdateArgs(persisted []modelField) string {
	args := make([]string, 0, len(persisted))
	for _, field := range persisted {
		if !field.Primary {
			args = append(args, "input."+field.GoName)
		}
	}

	args = append(args, "id")

	return strings.Join(args, ", ")
}

// buildInsertSQL builds the INSERT statement with dialect placeholders.
func buildInsertSQL(data *modelData) string {
	values := make([]string, len(data.Persisted))
	for i := range data.Persisted {
		values[i] = placeholder(data.Dialect, i+1)
	}

	return "INSERT INTO " + data.Table + " (" + joinColumns(data.Persisted) + ") VALUES (" + strings.Join(values, ", ") + ")"
}

// buildUpdateSQL builds the UPDATE statement with dialect placeholders.
func buildUpdateSQL(data *modelData) string {
	sets := make([]string, 0, len(data.Persisted))
	next := 1

	for _, field := range data.Persisted {
		if field.Primary {
			continue
		}

		sets = append(sets, field.DBColumn+" = "+placeholder(data.Dialect, next))
		next++
	}

	primary := primaryField(data.Persisted)

	return "UPDATE " + data.Table + " SET " + strings.Join(sets, ", ") +
		" WHERE " + primary.DBColumn + " = " + placeholder(data.Dialect, next)
}

// placeholder returns the dialect-specific bind placeholder for one-based n.
func placeholder(dialect string, n int) string {
	if dialect == "postgres" {
		return "$" + strconv.Itoa(n)
	}

	return "?"
}

// sqlType maps a field kind to a SQL column type for dialect.
func sqlType(kind, dialect string) string {
	switch kind {
	case "int":
		return "INTEGER"
	case "int64":
		if dialect == "postgres" {
			return "BIGINT"
		}

		return "INTEGER"
	case "float64":
		if dialect == "postgres" {
			return "DOUBLE PRECISION"
		}

		return "REAL"
	case "bool":
		return "BOOLEAN"
	case "time":
		if dialect == "postgres" {
			return "TIMESTAMPTZ"
		}

		return "TIMESTAMP"
	case "bytes":
		if dialect == "postgres" {
			return "BYTEA"
		}

		return "BLOB"
	default:
		return "TEXT"
	}
}

// migrationColumn renders one CREATE TABLE column definition.
func migrationColumn(field modelField) string {
	parts := []string{field.DBColumn, field.SQLType}

	switch {
	case field.Primary:
		parts = append(parts, "PRIMARY KEY", "NOT NULL")
	case field.ReadOnly:
		parts = append(parts, "NOT NULL", "DEFAULT CURRENT_TIMESTAMP")
	case !field.Nullable:
		parts = append(parts, "NOT NULL")
	}

	if field.References != "" {
		parts = append(parts, "REFERENCES", field.References, "(id)")
	}

	return strings.Join(parts, " ")
}

// prepareScan fills scanner metadata for one persisted field.
func prepareScan(field *modelField) {
	if !field.Nullable {
		field.ScanArg = "&v." + field.GoName

		return
	}

	field.ScanVar = "scan" + field.GoName
	field.ScanArg = "&" + field.ScanVar
	assign := ""

	switch field.Kind {
	case "string":
		field.NullType = "sql.NullString"
		assign = "if " + field.ScanVar + ".Valid { v." + field.GoName + " = &" + field.ScanVar + ".String }"
	case "int":
		field.NullType = "sql.NullInt64"
		assign = "if " + field.ScanVar + ".Valid { value := int(" + field.ScanVar + ".Int64); v." + field.GoName + " = &value }"
	case "int64":
		field.NullType = "sql.NullInt64"
		assign = "if " + field.ScanVar + ".Valid { value := " + field.ScanVar + ".Int64; v." + field.GoName + " = &value }"
	case "float64":
		field.NullType = "sql.NullFloat64"
		assign = "if " + field.ScanVar + ".Valid { v." + field.GoName + " = &" + field.ScanVar + ".Float64 }"
	case "bool":
		field.NullType = "sql.NullBool"
		assign = "if " + field.ScanVar + ".Valid { v." + field.GoName + " = &" + field.ScanVar + ".Bool }"
	default:
		field.NullType = "sql.NullTime"
		assign = "if " + field.ScanVar + ".Valid { v." + field.GoName + " = &" + field.ScanVar + ".Time }"
	}

	field.ScanAssigns = append(field.ScanAssigns, assign)
}

// goFieldName converts a snake/kebab field name to an exported Go name,
// preserving the common ID initialism.
func goFieldName(name string) string {
	parts := strings.FieldsFunc(name, func(r rune) bool {
		return r == '-' || r == '_' || r == ' '
	})

	var b strings.Builder

	for _, part := range parts {
		if part == "" {
			continue
		}

		if strings.EqualFold(part, "id") {
			b.WriteString("ID")

			continue
		}

		b.WriteString(generator.PascalCase(part))
	}

	return b.String()
}

// singularSnake returns the singular snake_case form of a type name.
func singularSnake(typeName string) string {
	return str.Singular(str.SnakeCase(typeName))
}

// pivotName returns Laravel's singular alphabetical join table name.
func pivotName(owner, target string) string {
	left := singularSnake(owner)
	right := singularSnake(target)
	if left > right {
		left, right = right, left
	}

	return left + "_" + right
}

// validSnakeName reports whether s is a lower snake_case identifier.
func validSnakeName(s string) bool {
	if s == "" || s[0] < 'a' || s[0] > 'z' {
		return false
	}

	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '_' {
			continue
		}

		return false
	}

	return true
}

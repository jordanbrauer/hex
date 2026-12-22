package model_test

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"github.com/jordanbrauer/hex/errors"
	"github.com/jordanbrauer/hex/model"
)

type QueryOwner struct {
	ID   string `model:"primary"`
	Name string `query:"name"`
}

type QueryChild struct {
	ID      string      `model:"primary"`
	OwnerID string      `query:"owner_id"`
	Owner   *QueryOwner `model:"belongs_to=owner_id"`
}

type QueryItem struct {
	ID      string `model:"primary"`
	Name    string `query:"name"`
	Status  string `query:"status"`
	Secret  string
	Note    string      `query:"-"`
	Child   *QueryChild `model:"belongs_to=child_id"`
	ChildID string      `query:"child_id"`
}

type invalidQueryFieldModel struct {
	ID       string `model:"primary" query:"id"`
	Computed string `model:"transient" query:"computed"`
}

type invalidQueryRelationModel struct {
	ID      string      `model:"primary"`
	Owner   *QueryOwner `model:"belongs_to=owner_id" query:"owner"`
	OwnerID string
}

type malformedQueryTagModel struct {
	ID   string `model:"primary"`
	Name string `query:"bad=name"`
}

type duplicateQueryTagModel struct {
	ID    string `model:"primary"`
	Name  string `query:"name"`
	Title string `query:"name"`
}

type queryInputEnvelope struct {
	Query model.Query[QueryItem]
}

type queryOutputEnvelope struct {
	Query model.Query[QueryItem]
}

type validatingQuery[T any] struct {
	schema    *model.ModelSchema
	columns   []string
	relations []string
	items     []T
}

func (q *validatingQuery[T]) WhereEq(column string, _ any) model.Query[T] {
	q.columns = append(q.columns, column)
	return q
}
func (q *validatingQuery[T]) WhereNe(column string, _ any) model.Query[T] {
	q.columns = append(q.columns, column)
	return q
}
func (q *validatingQuery[T]) WhereGt(column string, _ any) model.Query[T] {
	q.columns = append(q.columns, column)
	return q
}
func (q *validatingQuery[T]) WhereGe(column string, _ any) model.Query[T] {
	q.columns = append(q.columns, column)
	return q
}
func (q *validatingQuery[T]) WhereLt(column string, _ any) model.Query[T] {
	q.columns = append(q.columns, column)
	return q
}
func (q *validatingQuery[T]) WhereLe(column string, _ any) model.Query[T] {
	q.columns = append(q.columns, column)
	return q
}
func (q *validatingQuery[T]) WhereIn(column string, _ ...any) model.Query[T] {
	q.columns = append(q.columns, column)
	return q
}
func (q *validatingQuery[T]) WhereNotNull(column string) model.Query[T] {
	q.columns = append(q.columns, column)
	return q
}
func (q *validatingQuery[T]) WhereNull(column string) model.Query[T] {
	q.columns = append(q.columns, column)
	return q
}
func (q *validatingQuery[T]) OrderBy(column string) model.Query[T] {
	q.columns = append(q.columns, column)
	return q
}
func (q *validatingQuery[T]) OrderByDesc(column string) model.Query[T] {
	q.columns = append(q.columns, column)
	return q
}
func (q *validatingQuery[T]) Latest(column ...string) model.Query[T] {
	if len(column) > 0 {
		q.columns = append(q.columns, column[0])
	}
	return q
}
func (q *validatingQuery[T]) With(relations ...string) model.Query[T] {
	q.relations = append(q.relations, relations...)
	return q
}
func (q *validatingQuery[T]) Limit(int) model.Query[T]  { return q }
func (q *validatingQuery[T]) Offset(int) model.Query[T] { return q }

func (q *validatingQuery[T]) validate() error {
	for _, column := range q.columns {
		if _, err := q.schema.QueryColumn(column); err != nil {
			return err
		}
	}
	for _, relation := range q.relations {
		if err := q.schema.ValidateQueryRelation(relation); err != nil {
			return err
		}
	}
	return nil
}

func (q *validatingQuery[T]) Get() ([]T, error) {
	if err := q.validate(); err != nil {
		return nil, err
	}
	return q.items, nil
}
func (q *validatingQuery[T]) First() (T, error) {
	var zero T
	if err := q.validate(); err != nil {
		return zero, err
	}
	if len(q.items) == 0 {
		return zero, errors.New(errors.CodeNotFound, "not found")
	}
	return q.items[0], nil
}
func (q *validatingQuery[T]) Paginate(limit, offset int) (model.Page[T], error) {
	if err := q.validate(); err != nil {
		return model.Page[T]{}, err
	}
	limit, offset = model.NormalizePage(limit, offset)
	return model.Page[T]{Items: q.items, Total: len(q.items), Limit: limit, Offset: offset}, nil
}
func (q *validatingQuery[T]) Count() (int, error) {
	if err := q.validate(); err != nil {
		return 0, err
	}
	return len(q.items), nil
}

type queryItemRepo struct {
	query *validatingQuery[QueryItem]
	items []QueryItem
}

func newQueryItemRepo(schema *model.ModelSchema) *queryItemRepo {
	return &queryItemRepo{
		query: &validatingQuery[QueryItem]{schema: schema, items: []QueryItem{{ID: "q1", Name: "n"}}},
		items: []QueryItem{{ID: "q1", Name: "n"}},
	}
}

func (r *queryItemRepo) Query(context.Context) model.Query[QueryItem] { return r.query }
func (r *queryItemRepo) Create(context.Context, QueryItem) (QueryItem, error) {
	return QueryItem{}, nil
}
func (r *queryItemRepo) Update(context.Context, string, QueryItem) (QueryItem, error) {
	return QueryItem{}, nil
}
func (r *queryItemRepo) Delete(context.Context, string) error { return nil }

func TestQuery_builderValidatesColumnsAndRelationsAtTerminal(t *testing.T) {
	schema, err := model.Define[QueryItem]().Schema()
	if err != nil {
		t.Fatalf("Define: %v", err)
	}

	for _, name := range []string{"Get", "First", "Paginate", "Count"} {
		t.Run(name, func(t *testing.T) {
			assertTerminalRejects(t, schema, name, func(q *validatingQuery[QueryItem]) model.Query[QueryItem] {
				return q.WhereEq("missing", "x")
			})
			assertTerminalRejects(t, schema, name, func(q *validatingQuery[QueryItem]) model.Query[QueryItem] {
				return q.With("missing")
			})
		})
	}

	if _, err := schema.QueryColumn("missing"); err == nil || errors.CodeOf(err) != errors.CodeInvalidArgument {
		t.Errorf("QueryColumn missing = %v, want invalid_argument", err)
	}
	if _, err := schema.QueryColumn("computed"); err == nil || errors.CodeOf(err) != errors.CodeInvalidArgument {
		t.Errorf("QueryColumn transient = %v, want invalid_argument", err)
	}
	if err := schema.ValidateQueryRelation("child.owner"); err != nil {
		t.Errorf("ValidateQueryRelation valid path: %v", err)
	}
	for _, path := range []string{"", "child.", ".owner", "child.missing"} {
		if err := schema.ValidateQueryRelation(path); err == nil || errors.CodeOf(err) != errors.CodeInvalidArgument {
			t.Errorf("ValidateQueryRelation(%q) = %v, want invalid_argument", path, err)
		}
	}
}

func assertTerminalRejects(
	t *testing.T,
	schema *model.ModelSchema,
	name string,
	build func(*validatingQuery[QueryItem]) model.Query[QueryItem],
) {
	t.Helper()
	q := &validatingQuery[QueryItem]{schema: schema, items: []QueryItem{{ID: "q1"}}}
	err := runQueryTerminal(build(q), name)
	if err == nil || errors.CodeOf(err) != errors.CodeInvalidArgument {
		t.Fatalf("terminal %s error = %v, want invalid_argument", name, err)
	}
}

func runQueryTerminal(q model.Query[QueryItem], name string) error {
	switch name {
	case "Get":
		_, err := q.Get()
		return err
	case "First":
		_, err := q.First()
		return err
	case "Paginate":
		_, err := q.Paginate(0, 0)
		return err
	case "Count":
		_, err := q.Count()
		return err
	default:
		return nil
	}
}

func TestQuery_pageNormalizationDefaultsAndClamps(t *testing.T) {
	if gotLimit, gotOffset := model.NormalizePage(0, 0); gotLimit != 20 || gotOffset != 0 {
		t.Errorf("NormalizePage(0,0) = %d,%d", gotLimit, gotOffset)
	}
	if gotLimit, gotOffset := model.NormalizePage(1000, -5); gotLimit != 100 || gotOffset != 0 {
		t.Errorf("NormalizePage(1000,-5) = %d,%d", gotLimit, gotOffset)
	}
	schema, err := model.Define[QueryItem]().Schema()
	if err != nil {
		t.Fatalf("Define: %v", err)
	}
	q := &validatingQuery[QueryItem]{schema: schema, items: []QueryItem{{ID: "q1"}}}
	page, err := q.Paginate(0, 0)
	if err != nil {
		t.Fatalf("Paginate: %v", err)
	}
	if page.Limit != 20 || page.Offset != 0 || page.Total != 1 {
		t.Errorf("page = %+v", page)
	}
}

func TestQuery_tagParsingEnforcesDefaultDenyAllowlist(t *testing.T) {
	schema, err := model.Define[QueryItem]().Schema()
	if err != nil {
		t.Fatalf("Define: %v", err)
	}
	if got := len(schema.QueryableFields()); got != 3 {
		t.Fatalf("QueryableFields count = %d, want 3 (name, status, child_id)", got)
	}

	allowlisted := map[string]bool{}
	for _, field := range schema.QueryableFields() {
		allowlisted[field.Query.Name] = true
	}
	for _, name := range []string{"name", "status", "child_id"} {
		if !allowlisted[name] {
			t.Errorf("missing query allowlisted field %q: %v", name, allowlisted)
		}
		if _, ok := schema.QueryField(name); !ok {
			t.Errorf("QueryField(%q) not found", name)
		}
	}
	for _, hidden := range []string{"secret", "note", "id"} {
		if allowlisted[hidden] {
			t.Errorf("field %q unexpectedly query allowlisted", hidden)
		}
		if _, ok := schema.QueryField(hidden); ok {
			t.Errorf("QueryField(%q) unexpectedly found", hidden)
		}
	}

	if _, err := model.Define[invalidQueryFieldModel]().Schema(); err == nil || !strings.Contains(err.Error(), "query tag requires a persisted field") {
		t.Errorf("transient query tag error = %v", err)
	}
	if _, err := model.Define[invalidQueryRelationModel]().Schema(); err == nil || !strings.Contains(err.Error(), "query tag requires a persisted field") {
		t.Errorf("relation query tag error = %v", err)
	}
	if _, err := model.Define[malformedQueryTagModel]().Schema(); err == nil || !strings.Contains(err.Error(), "invalid query tag") {
		t.Errorf("malformed query tag error = %v", err)
	}
	if _, err := model.Define[duplicateQueryTagModel]().Schema(); err == nil || !strings.Contains(err.Error(), "duplicate query field name") {
		t.Errorf("duplicate query tag error = %v", err)
	}
}

func TestDefine_readActionsExposePrimitiveInputsAndPageOutput(t *testing.T) {
	repo := newQueryItemRepo(nil)
	schema, err := model.Define[QueryItem](model.WithRepository(repo)).Schema()
	if err != nil {
		t.Fatalf("Define: %v", err)
	}

	assertIndexActionShape(t, schema)
	assertShowActionShape(t, schema)
	assertReadActionInvocation(t, schema)
}

func assertIndexActionShape(t *testing.T, schema *model.ModelSchema) {
	t.Helper()
	index, ok := schema.Action(model.ActionIndex)
	if !ok {
		t.Fatal("missing index action")
	}
	if index.InputType == reflect.TypeFor[model.Query[QueryItem]]() {
		t.Fatal("index InputType must not be model.Query[T]")
	}
	if index.InputType.Kind() != reflect.Struct {
		t.Fatalf("index InputType = %s, want struct", index.InputType)
	}
	for name, want := range map[string]reflect.Type{
		"Limit":   reflect.TypeFor[int](),
		"Offset":  reflect.TypeFor[int](),
		"Filters": reflect.TypeFor[map[string]any](),
		"Sorts":   reflect.TypeFor[[]string](),
		"Include": reflect.TypeFor[[]string](),
	} {
		field, ok := index.InputType.FieldByName(name)
		if !ok || field.Type != want {
			t.Errorf("index input field %s = %v, want %s", name, field.Type, want)
		}
	}
	if index.OutputType != reflect.TypeFor[model.Page[QueryItem]]() {
		t.Errorf("index OutputType = %s, want Page[QueryItem]", index.OutputType)
	}
}

func assertShowActionShape(t *testing.T, schema *model.ModelSchema) {
	t.Helper()
	show, ok := schema.Action(model.ActionShow)
	if !ok {
		t.Fatal("missing show action")
	}
	if show.InputType == reflect.TypeFor[model.Query[QueryItem]]() {
		t.Fatal("show InputType must not be model.Query[T]")
	}
	if show.InputType.Kind() != reflect.Struct || show.InputType.NumField() != 2 {
		t.Fatalf("show InputType = %s, want struct with ID and Include", show.InputType)
	}
	if show.InputType.Field(0).Name != "ID" || show.InputType.Field(0).Type != reflect.TypeFor[string]() {
		t.Errorf("show ID field = %+v", show.InputType.Field(0))
	}
	if show.InputType.Field(1).Name != "Include" || show.InputType.Field(1).Type != reflect.TypeFor[[]string]() {
		t.Errorf("show Include field = %+v", show.InputType.Field(1))
	}
	if show.OutputType != reflect.TypeFor[QueryItem]() {
		t.Errorf("show OutputType = %s, want QueryItem", show.OutputType)
	}
}

func assertReadActionInvocation(t *testing.T, schema *model.ModelSchema) {
	t.Helper()
	dispatcher, err := model.NewDispatcher(mustCatalog(t, model.Define[QueryItem](model.WithRepository(newQueryItemRepo(schema)))))
	if err != nil {
		t.Fatalf("NewDispatcher: %v", err)
	}

	page, err := model.InvokeAs[model.Page[QueryItem]](context.Background(), dispatcher, model.Invocation{
		Model:  "QueryItem",
		Action: model.ActionIndex,
		Input: map[string]any{
			"limit":   5,
			"offset":  1,
			"filters": map[string]any{"name": "n"},
			"sorts":   []string{"-name"},
			"include": []string{"child"},
		},
	})
	if err != nil {
		t.Fatalf("index invoke: %v", err)
	}
	if len(page.Items) != 1 || page.Items[0].ID != "q1" || page.Limit != 5 || page.Offset != 1 {
		t.Errorf("page = %+v", page)
	}

	assertShowInvocation(t, dispatcher)
}

func assertShowInvocation(t *testing.T, dispatcher *model.Dispatcher) {
	t.Helper()
	item, err := model.InvokeAs[QueryItem](context.Background(), dispatcher, model.Invocation{
		Model:  "QueryItem",
		Action: model.ActionShow,
		Input:  map[string]any{"ID": "q1", "Include": []string{"child"}},
	})
	if err != nil {
		t.Fatalf("show invoke: %v", err)
	}
	if item.ID != "q1" {
		t.Errorf("show item = %+v", item)
	}
	if _, err := model.InvokeAs[QueryItem](context.Background(), dispatcher, model.Invocation{
		Model:  "QueryItem",
		Action: model.ActionShow,
		Input:  "q1",
	}); err != nil {
		t.Fatalf("show scalar invoke: %v", err)
	}
}
func TestDefine_showInputRejectsInvalidValues(t *testing.T) {
	schema, err := model.Define[QueryItem](model.WithRepository(newQueryItemRepo(nil))).Schema()
	if err != nil {
		t.Fatalf("Define: %v", err)
	}
	dispatcher, err := model.NewDispatcher(mustCatalog(t, model.Define[QueryItem](model.WithRepository(newQueryItemRepo(schema)))))
	if err != nil {
		t.Fatalf("NewDispatcher: %v", err)
	}

	for _, tc := range []struct {
		name  string
		input any
	}{
		{name: "nil", input: nil},
		{name: "unknown field", input: map[string]any{"missing": "x"}},
		{name: "wrong field type", input: map[string]any{"ID": struct{}{}}},
		{name: "unsupported value", input: struct{}{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := model.InvokeAs[QueryItem](context.Background(), dispatcher, model.Invocation{
				Model:  "QueryItem",
				Action: model.ActionShow,
				Input:  tc.input,
			})
			if err == nil || errors.CodeOf(err) != errors.CodeInvalidArgument {
				t.Fatalf("error = %v (code %q), want invalid_argument", err, errors.CodeOf(err))
			}
		})
	}
}

func TestDefine_customActionsRejectQueryTypes(t *testing.T) {
	for _, tc := range []struct {
		name string
		def  model.Definition
		want string
	}{
		{
			name: "direct input",
			want: "input may not use model.Query[T]",
			def: model.Define[QueryItem](model.WithAction(model.NewAction(
				"search", func(context.Context, model.Query[QueryItem]) (struct{}, error) { return struct{}{}, nil },
			))),
		},
		{
			name: "nested input field",
			want: "input.Query may not use model.Query[T]",
			def: model.Define[QueryItem](model.WithAction(model.NewAction(
				"search", func(context.Context, queryInputEnvelope) (struct{}, error) { return struct{}{}, nil },
			))),
		},
		{
			name: "direct output",
			want: "output may not use model.Query[T]",
			def: model.Define[QueryItem](model.WithAction(model.NewAction(
				"search", func(context.Context, struct{}) (model.Query[QueryItem], error) {
					return nil, nil
				},
			))),
		},
		{
			name: "nested output field",
			want: "output.Query may not use model.Query[T]",
			def: model.Define[QueryItem](model.WithAction(model.NewAction(
				"search", func(context.Context, struct{}) (queryOutputEnvelope, error) {
					return queryOutputEnvelope{}, nil
				},
			))),
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := tc.def.Schema()
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error = %v, want %q", err, tc.want)
			}
		})
	}
}

func TestReflectType_rejectsRepositoryOption(t *testing.T) {
	_, err := model.ReflectType(reflect.TypeFor[QueryItem](), model.WithRepository(newQueryItemRepo(nil)))
	if err == nil || !strings.Contains(err.Error(), "WithRepository requires model.Define[T]") {
		t.Fatalf("error = %v, want WithRepository rejection", err)
	}
}

func TestDefine_queryRepositoryCapabilityIsValidatedAtRegistration(t *testing.T) {
	for _, tc := range []struct {
		name string
		repo any
		want string
	}{
		{name: "missing query", repo: struct{}{}, want: "action \"index\" requires repository Query"},
		{name: "wrong query signature", repo: &wrongQueryRepo{}, want: "action \"index\" requires repository Query"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := model.NewCatalog(model.Define[QueryItem](
				model.WithRepository(tc.repo),
				model.OnlyActions(model.ActionIndex),
			))
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error = %v, want %q", err, tc.want)
			}
		})
	}
}

type wrongQueryRepo struct{}

func (*wrongQueryRepo) Query(context.Context) string { return "" }

func mustCatalog(t *testing.T, def model.Definition) *model.Catalog {
	t.Helper()
	catalog, err := model.NewCatalog(def)
	if err != nil {
		t.Fatalf("NewCatalog: %v", err)
	}
	return catalog
}

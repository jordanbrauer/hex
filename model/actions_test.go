package model_test

import (
	"context"
	"embed"
	"encoding/json"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/jordanbrauer/hex/errors"
	"github.com/jordanbrauer/hex/model"
)

//go:embed testdata/actions.json
var actionTestdata embed.FS

// Record is the model used by action, repository, validation, and dispatcher
// tests.
type Record struct {
	ID    string `model:"primary"`
	Name  string `validate:"required,min=2"`
	Count int    `validate:"min=0"`
	Note  string
}

// PublishInput is a typed custom action input with its own validate tags.
type PublishInput struct {
	ID      string `validate:"required"`
	Channel string `validate:"oneof=email sms"`
}

// PublishOutput is a typed custom action output.
type PublishOutput struct {
	Record    Record
	Published bool
}

// recordRepo is a full in-memory repository port implementation.
type recordRepo struct {
	records    map[string]Record
	listQuery  fixtureListQuery
	calls      map[string]int
	methodErrs map[string]error
}

var _ model.CRUDRepository[Record, string] = (*recordRepo)(nil)

func newRecordRepo() *recordRepo {
	return &recordRepo{
		records:    make(map[string]Record),
		calls:      make(map[string]int),
		methodErrs: make(map[string]error),
	}
}

func (r *recordRepo) count(method string) int {
	if r.calls == nil {
		return 0
	}

	return r.calls[method]
}

func (r *recordRepo) recordCall(method string) error {
	if r.calls == nil {
		r.calls = make(map[string]int)
	}

	r.calls[method]++

	return r.methodErrs[method]
}

func (r *recordRepo) Query(ctx context.Context) model.Query[Record] {
	return newDelegatingQuery(ctx, r.List, func(ctx context.Context, id any) (Record, error) {
		text, _ := id.(string)
		return r.Get(ctx, text)
	})
}

func (r *recordRepo) List(_ context.Context, query fixtureListQuery) ([]Record, error) {
	r.listQuery = query
	if err := r.recordCall("List"); err != nil {
		return nil, err
	}

	keys := make([]string, 0, len(r.records))
	for id := range r.records {
		keys = append(keys, id)
	}

	sort.Strings(keys)
	out := make([]Record, 0, len(keys))
	for _, id := range keys {
		out = append(out, r.records[id])
	}

	return out, nil
}

func (r *recordRepo) Get(_ context.Context, id string) (Record, error) {
	if err := r.recordCall("Get"); err != nil {
		return Record{}, err
	}

	record, ok := r.records[id]
	if !ok {
		return Record{}, errors.New(errors.CodeNotFound, "record not found")
	}

	return record, nil
}

func (r *recordRepo) Create(_ context.Context, input Record) (Record, error) {
	if err := r.recordCall("Create"); err != nil {
		return Record{}, err
	}

	if r.records == nil {
		r.records = make(map[string]Record)
	}

	r.records[input.ID] = input

	return input, nil
}

func (r *recordRepo) Update(_ context.Context, id string, input Record) (Record, error) {
	if err := r.recordCall("Update"); err != nil {
		return Record{}, err
	}

	if _, ok := r.records[id]; !ok {
		return Record{}, errors.New(errors.CodeNotFound, "record not found")
	}

	input.ID = id
	r.records[id] = input

	return input, nil
}

func (r *recordRepo) Delete(_ context.Context, id string) error {
	if err := r.recordCall("Delete"); err != nil {
		return err
	}

	delete(r.records, id)

	return nil
}

// listOnlyRepo implements only List.
type listOnlyRepo struct{}

func (*listOnlyRepo) List(context.Context, fixtureListQuery) ([]Record, error) {
	return nil, nil
}

// listGetRepo implements only the Query read capability.
type listGetRepo struct{}

func (*listGetRepo) Query(ctx context.Context) model.Query[Record] {
	return newDelegatingQuery[Record](ctx, nil, nil)
}

// crudWithoutCreateRepo implements every default capability except Create.
type crudWithoutCreateRepo struct {
	inner *recordRepo
}

func (r *crudWithoutCreateRepo) Query(ctx context.Context) model.Query[Record] {
	return r.inner.Query(ctx)
}

func (r *crudWithoutCreateRepo) Get(ctx context.Context, id string) (Record, error) {
	return r.inner.Get(ctx, id)
}

func (r *crudWithoutCreateRepo) Update(ctx context.Context, id string, input Record) (Record, error) {
	return r.inner.Update(ctx, id, input)
}

func (r *crudWithoutCreateRepo) Delete(ctx context.Context, id string) error {
	return r.inner.Delete(ctx, id)
}

// wrongSignatureRepo implements Query with the wrong return type.
type wrongSignatureRepo struct{}

func (*wrongSignatureRepo) Query(context.Context) string {
	return ""
}

func TestDefine_registersDefaultActionsFromFixture(t *testing.T) {
	raw, err := actionTestdata.ReadFile("testdata/actions.json")
	if err != nil {
		t.Fatalf("read action fixture: %v", err)
	}

	var fixture struct {
		Defaults []struct {
			Name          string `json:"name"`
			Kind          string `json:"kind"`
			Transactional bool   `json:"transactional"`
			Input         string `json:"input"`
			Output        string `json:"output"`
		} `json:"defaults"`
	}

	if err := json.Unmarshal(raw, &fixture); err != nil {
		t.Fatalf("decode action fixture: %v", err)
	}

	schema, err := model.Define[Record]().Schema()
	if err != nil {
		t.Fatalf("Schema: %v", err)
	}

	actions := schema.Actions()
	if len(actions) != len(fixture.Defaults) {
		t.Fatalf("len(Actions) = %d, want %d", len(actions), len(fixture.Defaults))
	}

	for i, want := range fixture.Defaults {
		action := actions[i]

		if action.Name != want.Name ||
			string(action.Kind) != want.Kind ||
			action.Transactional != want.Transactional {
			t.Errorf("action %d = %+v, want name=%s kind=%s transactional=%v",
				i, action, want.Name, want.Kind, want.Transactional)
		}

		if !action.IsDefault() {
			t.Errorf("default action %q IsDefault = false", action.Name)
		}

		if action.InputType.String() != want.Input {
			t.Errorf("action %s input = %s, want %s", action.Name, action.InputType, want.Input)
		}

		if action.OutputType.String() != want.Output {
			t.Errorf("action %s output = %s, want %s", action.Name, action.OutputType, want.Output)
		}

		found, ok := schema.Action(action.Name)
		if !ok || found.Name != action.Name {
			t.Errorf("Action(%q) = %+v, %v", action.Name, found, ok)
		}
	}
}

func TestDefine_actionOptionsFilterDisableAndRename(t *testing.T) {
	cases := actionOptionCases()

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			schema, err := tc.def.Schema()
			if err != nil {
				t.Fatalf("Schema: %v", err)
			}

			got := actionNames(schema.Actions())
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("actions = %v, want %v", got, tc.want)
			}
		})
	}

	t.Run("naming overrides remain applied", func(t *testing.T) {
		schema, err := model.Define[Record](
			model.WithTable("records_table"),
			model.WithCollection("records_collection"),
			model.DisableActions("destroy"),
		).Schema()
		if err != nil {
			t.Fatalf("Schema: %v", err)
		}

		if schema.Table() != "records_table" || schema.Collection() != "records_collection" {
			t.Errorf("Table/Collection = %q/%q", schema.Table(), schema.Collection())
		}
	})

	t.Run("renamed action metadata is custom", func(t *testing.T) {
		schema, err := model.Define[Record](
			model.DisableActions("destroy"),
			model.WithAction(model.ActionSpec[string, struct{}]{
				Name: "remove",
				Handler: func(context.Context, string) (struct{}, error) {
					return struct{}{}, nil
				},
			}),
		).Schema()
		if err != nil {
			t.Fatalf("Schema: %v", err)
		}

		if _, ok := schema.Action("destroy"); ok {
			t.Error("disabled destroy action is still present")
		}

		remove, ok := schema.Action("remove")
		if !ok || remove.Kind != model.ActionKindCustom || remove.IsDefault() {
			t.Errorf("remove action = %+v, ok=%v; want custom action", remove, ok)
		}
	})
}

func actionOptionCases() []struct {
	name string
	def  model.Definition
	want []string
} {
	publish := model.ActionSpec[PublishInput, PublishOutput]{
		Name:        "publish",
		Description: "Publish a record",
		Handler: func(context.Context, PublishInput) (PublishOutput, error) {
			return PublishOutput{}, nil
		},
	}

	return []struct {
		name string
		def  model.Definition
		want []string
	}{
		{
			name: "only actions whitelist",
			def:  model.Define[Record](model.OnlyActions("show", "index")),
			want: []string{"index", "show"},
		},
		{
			name: "disable named actions",
			def:  model.Define[Record](model.DisableActions("destroy", "update")),
			want: []string{"index", "show", "store"},
		},
		{
			name: "without default actions",
			def:  model.Define[Record](model.WithoutDefaultActions()),
			want: []string{},
		},
		{
			name: "without crud alias",
			def:  model.Define[Record](model.WithoutCRUD()),
			want: []string{},
		},
		{
			name: "custom action with no defaults",
			def:  model.Define[Record](model.WithoutCRUD(), model.WithAction(publish)),
			want: []string{"publish"},
		},
		{
			name: "custom action may reuse a disabled default name",
			def: model.Define[Record](
				model.WithoutCRUD(),
				model.WithAction(model.ActionSpec[Record, Record]{
					Name: "store",
					Handler: func(context.Context, Record) (Record, error) {
						return Record{}, nil
					},
				}),
			),
			want: []string{"store"},
		},
		{
			name: "rename destroy via disable and custom action",
			def: model.Define[Record](
				model.DisableActions("destroy"),
				model.WithAction(model.ActionSpec[string, struct{}]{
					Name: "remove",
					Handler: func(context.Context, string) (struct{}, error) {
						return struct{}{}, nil
					},
				}),
			),
			want: []string{"index", "show", "store", "update", "remove"},
		},
		{
			name: "whitelist includes custom action",
			def: model.Define[Record](
				model.OnlyActions("index", "publish"),
				model.WithAction(publish),
			),
			want: []string{"index", "publish"},
		},
		{
			name: "naming overrides co-exist with action options",
			def: model.Define[Record](
				model.WithTable("records_table"),
				model.WithCollection("records_collection"),
				model.DisableActions("destroy"),
			),
			want: []string{"index", "show", "store", "update"},
		},
	}
}

func TestDefine_actionOptionErrorsFailRegistration(t *testing.T) {
	cases := []struct {
		name string
		def  model.Definition
		want []string
	}{
		{
			name: "unknown only action",
			def:  model.Define[Record](model.OnlyActions("missing")),
			want: []string{"OnlyActions", "missing"},
		},
		{
			name: "unknown disabled action",
			def:  model.Define[Record](model.DisableActions("missing")),
			want: []string{"DisableActions", "missing"},
		},
		{
			name: "invalid custom action name",
			def: model.Define[Record](model.WithAction(model.ActionSpec[struct{}, struct{}]{
				Name: "bad name",
				Handler: func(context.Context, struct{}) (struct{}, error) {
					return struct{}{}, nil
				},
			})),
			want: []string{"invalid action name", "bad name"},
		},
		{
			name: "missing custom handler",
			def:  model.Define[Record](model.WithAction(model.ActionSpec[struct{}, struct{}]{Name: "noop"})),
			want: []string{"handler", "noop"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := model.NewCatalog(tc.def)
			if err == nil {
				t.Fatal("expected registration error")
			}

			for _, want := range tc.want {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("error %q does not contain %q", err, want)
				}
			}
		})
	}
}

func TestDefine_customActionsCarryTypedMetadata(t *testing.T) {
	raw, err := actionTestdata.ReadFile("testdata/actions.json")
	if err != nil {
		t.Fatalf("read action fixture: %v", err)
	}

	var fixture struct {
		Custom struct {
			Name          string `json:"name"`
			Description   string `json:"description"`
			Kind          string `json:"kind"`
			Transactional bool   `json:"transactional"`
		} `json:"custom"`
	}

	if err := json.Unmarshal(raw, &fixture); err != nil {
		t.Fatalf("decode action fixture: %v", err)
	}

	schema, err := model.Define[Record](
		model.WithAction(model.ActionSpec[PublishInput, PublishOutput]{
			Name:        fixture.Custom.Name,
			Description: fixture.Custom.Description,
			Handler: func(context.Context, PublishInput) (PublishOutput, error) {
				return PublishOutput{}, nil
			},
		}),
	).Schema()
	if err != nil {
		t.Fatalf("Schema: %v", err)
	}

	action, ok := schema.Action(fixture.Custom.Name)
	if !ok {
		t.Fatal("custom action missing")
	}

	if action.Description != fixture.Custom.Description ||
		string(action.Kind) != fixture.Custom.Kind ||
		action.Transactional != fixture.Custom.Transactional ||
		action.IsDefault() {
		t.Errorf("custom action = %+v, want fixture %+v", action, fixture.Custom)
	}

	if action.InputType != reflect.TypeFor[PublishInput]() {
		t.Errorf("InputType = %s, want PublishInput", action.InputType)
	}

	if action.OutputType != reflect.TypeFor[PublishOutput]() {
		t.Errorf("OutputType = %s, want PublishOutput", action.OutputType)
	}

	t.Run("transactional can be opted out", func(t *testing.T) {
		schema, err := model.Define[Record](
			model.WithoutCRUD(),
			model.WithAction(model.ActionSpec[PublishInput, PublishOutput]{
				Name:          "readonly_publish",
				Transactional: model.Transactional(false),
				Handler: func(context.Context, PublishInput) (PublishOutput, error) {
					return PublishOutput{}, nil
				},
			}),
		).Schema()
		if err != nil {
			t.Fatalf("Schema: %v", err)
		}

		action, _ := schema.Action("readonly_publish")
		if action.Transactional {
			t.Error("custom action Transactional = true, want false")
		}
	})

	t.Run("custom action can replace a default", func(t *testing.T) {
		schema, err := model.Define[Record](
			model.WithAction(model.NewAction("store", func(context.Context, PublishInput) (PublishOutput, error) {
				return PublishOutput{}, nil
			})),
		).Schema()
		if err != nil {
			t.Fatalf("Schema: %v", err)
		}

		store, ok := schema.Action("store")
		if !ok || store.Kind != model.ActionKindCustom || store.IsDefault() {
			t.Errorf("store action = %+v, ok=%v; want custom replacement", store, ok)
		}

		if store.InputType != reflect.TypeFor[PublishInput]() ||
			store.OutputType != reflect.TypeFor[PublishOutput]() {
			t.Errorf("replacement input/output = %s/%s", store.InputType, store.OutputType)
		}
	})
}

func TestRepositoryCapabilities_fullPortRegistersDefaults(t *testing.T) {
	catalog, err := model.NewCatalog(model.Define[Record](model.WithRepository(newRecordRepo())))
	if err != nil {
		t.Fatalf("NewCatalog: %v", err)
	}

	schema, _ := catalog.SchemaByName("Record")
	want := []string{"index", "show", "store", "update", "destroy"}
	if got := actionNames(schema.Actions()); !reflect.DeepEqual(got, want) {
		t.Errorf("actions = %v, want %v", got, want)
	}
}

func TestRepositoryCapabilities_missingCapabilitiesNameModelActionMethod(t *testing.T) {
	_, err := model.NewCatalog(model.Define[Record](model.WithRepository(&listOnlyRepo{})))
	if err == nil {
		t.Fatal("expected missing capability registration error")
	}

	message := err.Error()
	for _, want := range []string{
		"Record", "repository", "action \"index\" requires repository Query",
		"action \"show\" requires repository Query",
		"action \"store\" requires repository Create",
		"action \"update\" requires repository Update",
		"action \"destroy\" requires repository Delete",
	} {
		if !strings.Contains(message, want) {
			t.Errorf("error %q does not contain %q", message, want)
		}
	}
}

func TestRepositoryCapabilities_disabledActionsDropRequirements(t *testing.T) {
	if _, err := model.NewCatalog(model.Define[Record](
		model.WithRepository(&listGetRepo{}),
		model.OnlyActions("index"),
	)); err != nil {
		t.Fatalf("NewCatalog with only index: %v", err)
	}
}

func TestRepositoryCapabilities_readOnlyPortSatisfiesReadActions(t *testing.T) {
	if _, err := model.NewCatalog(model.Define[Record](
		model.WithRepository(&listGetRepo{}),
		model.OnlyActions("index", "show"),
	)); err != nil {
		t.Fatalf("NewCatalog with read-only port: %v", err)
	}
}

func TestRepositoryCapabilities_customReplacementRemovesRequirement(t *testing.T) {
	repo := &crudWithoutCreateRepo{inner: newRecordRepo()}

	_, err := model.NewCatalog(model.Define[Record](model.WithRepository(repo)))
	if err == nil || !strings.Contains(err.Error(), "action \"store\" requires repository Create") {
		t.Fatalf("default registration error = %v, want missing Create", err)
	}

	_, err = model.NewCatalog(model.Define[Record](
		model.WithRepository(repo),
		model.WithAction(model.ActionSpec[Record, Record]{
			Name: "store",
			Handler: func(context.Context, Record) (Record, error) {
				return Record{}, nil
			},
		}),
	))
	if err != nil {
		t.Fatalf("registration with custom store replacement: %v", err)
	}
}

func TestRepositoryCapabilities_wrongSignatureFailsFast(t *testing.T) {
	_, err := model.NewCatalog(model.Define[Record](
		model.WithRepository(&wrongSignatureRepo{}),
		model.OnlyActions("index"),
	))
	if err == nil || !strings.Contains(err.Error(), "Query") {
		t.Fatalf("error = %v, want Query signature failure", err)
	}
}

func TestRepositoryCapabilities_nilRepositoryFailsFast(t *testing.T) {
	_, err := model.NewCatalog(model.Define[Record](model.WithRepository(nil)))
	if err == nil || !strings.Contains(err.Error(), "repository port is nil") {
		t.Fatalf("error = %v, want nil repository failure", err)
	}
}

func actionNames(actions []model.Action) []string {
	names := make([]string, len(actions))
	for i := range actions {
		names[i] = actions[i].Name
	}

	return names
}

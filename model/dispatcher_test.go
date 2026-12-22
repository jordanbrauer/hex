package model_test

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/jordanbrauer/hex/errors"
	"github.com/jordanbrauer/hex/model"
)

func newRecordDispatcher(t *testing.T, def model.Definition, opts ...model.DispatcherOption) *model.Dispatcher {
	t.Helper()

	catalog, err := model.NewCatalog(def)
	if err != nil {
		t.Fatalf("NewCatalog: %v", err)
	}

	dispatcher, err := model.NewDispatcher(catalog, opts...)
	if err != nil {
		t.Fatalf("NewDispatcher: %v", err)
	}

	return dispatcher
}

func TestDispatcher_invokesDefaultIndexAction(t *testing.T) {
	repo := newRecordRepo()
	repo.records["r1"] = Record{ID: "r1", Name: "First", Count: 1}
	dispatcher := newRecordDispatcher(t, model.Define[Record](model.WithRepository(repo)))

	page, err := model.InvokeAs[model.Page[Record]](context.Background(), dispatcher, model.Invocation{
		Model:  "Record",
		Action: model.ActionIndex,
		Input:  map[string]any{"limit": 10, "offset": 2},
	})
	if err != nil {
		t.Fatalf("Invoke index: %v", err)
	}

	if len(page.Items) != 1 || page.Items[0].ID != "r1" {
		t.Errorf("list = %+v", page)
	}

	if repo.listQuery.Limit != 10 || repo.listQuery.Offset != 2 {
		t.Errorf("list query = %+v", repo.listQuery)
	}

	if _, err := model.InvokeAs[model.Page[Record]](context.Background(), dispatcher, model.Invocation{
		Model:  "Record",
		Action: model.ActionIndex,
	}); err != nil {
		t.Fatalf("Invoke index with nil input: %v", err)
	}
}

func TestDispatcher_invokesDefaultShowAndStoreActions(t *testing.T) {
	repo := newRecordRepo()
	repo.records["r1"] = Record{ID: "r1", Name: "First", Count: 1}
	dispatcher := newRecordDispatcher(t, model.Define[Record](model.WithRepository(repo)))
	ctx := context.Background()

	record, err := model.InvokeAs[Record](ctx, dispatcher, model.Invocation{
		Model:  "Record",
		Action: model.ActionShow,
		Input:  "r1",
	})
	if err != nil {
		t.Fatalf("Invoke show: %v", err)
	}

	if record.Name != "First" {
		t.Errorf("show record = %+v", record)
	}

	created, err := model.InvokeAs[Record](ctx, dispatcher, model.Invocation{
		Model:  "Record",
		Action: model.ActionStore,
		Input:  Record{ID: "r2", Name: "Second", Count: 2},
	})
	if err != nil {
		t.Fatalf("Invoke store: %v", err)
	}

	if created.ID != "r2" || repo.count("Create") != 1 {
		t.Errorf("created = %+v, create calls = %d", created, repo.count("Create"))
	}
}

func TestDispatcher_invokesDefaultUpdateAndDestroyActions(t *testing.T) {
	repo := newRecordRepo()
	repo.records["r2"] = Record{ID: "r2", Name: "Second", Count: 2}
	dispatcher := newRecordDispatcher(t, model.Define[Record](model.WithRepository(repo)))
	ctx := context.Background()

	updated, err := model.InvokeAs[Record](ctx, dispatcher, model.Invocation{
		Model:  "Record",
		Action: model.ActionUpdate,
		Input:  Record{ID: "r2", Name: "Updated", Count: 3},
	})
	if err != nil {
		t.Fatalf("Invoke update: %v", err)
	}

	if updated.Name != "Updated" || updated.ID != "r2" || repo.count("Update") != 1 {
		t.Errorf("updated = %+v, update calls = %d", updated, repo.count("Update"))
	}

	if _, err := model.InvokeAs[struct{}](ctx, dispatcher, model.Invocation{
		Model:  "Record",
		Action: model.ActionDestroy,
		Input:  "r2",
	}); err != nil {
		t.Fatalf("Invoke destroy: %v", err)
	}

	if repo.count("Delete") != 1 {
		t.Errorf("delete calls = %d, want 1", repo.count("Delete"))
	}
}

func TestDispatcher_missingRepositoryFailsExplicitly(t *testing.T) {
	catalog, err := model.NewCatalog(model.Define[Record]())
	if err != nil {
		t.Fatalf("NewCatalog: %v", err)
	}

	schema, _ := catalog.SchemaByName("Record")
	if _, ok := schema.Action(model.ActionStore); !ok {
		t.Fatal("default store action was dropped when no repository was attached")
	}

	dispatcher, err := model.NewDispatcher(catalog)
	if err != nil {
		t.Fatalf("NewDispatcher: %v", err)
	}

	_, err = dispatcher.Invoke(context.Background(), model.Invocation{
		Model:  "Record",
		Action: model.ActionStore,
		Input:  Record{ID: "r1", Name: "Valid"},
	})
	if err == nil {
		t.Fatal("expected missing repository error")
	}

	if code := errors.CodeOf(err); code != errors.CodeUnavailable {
		t.Errorf("code = %v, want CodeUnavailable", code)
	}

	assertModelErrorContext(t, err, "Record", "store")
}

func TestDispatcher_customActionReceivesTypedInputAndOutput(t *testing.T) {
	repo := newRecordRepo()
	var received PublishInput
	published := false

	dispatcher := newRecordDispatcher(t, model.Define[Record](
		model.WithRepository(repo),
		model.WithAction(model.ActionSpec[PublishInput, PublishOutput]{
			Name:        "publish",
			Description: "Publish a record",
			Handler: func(_ context.Context, input PublishInput) (PublishOutput, error) {
				received = input
				published = true

				return PublishOutput{
					Record:    Record{ID: input.ID, Name: "Published"},
					Published: true,
				}, nil
			},
		}),
	))

	output, err := model.InvokeAs[PublishOutput](context.Background(), dispatcher, model.Invocation{
		Model:  "Record",
		Action: "publish",
		Input:  PublishInput{ID: "r1", Channel: "email"},
	})
	if err != nil {
		t.Fatalf("Invoke publish: %v", err)
	}

	if !published || received != (PublishInput{ID: "r1", Channel: "email"}) {
		t.Errorf("handler received = %+v, published=%v", received, published)
	}

	if !output.Published || output.Record.ID != "r1" {
		t.Errorf("output = %+v", output)
	}
}

func TestDispatcher_validatesWriteAndCustomInputsBeforeHandler(t *testing.T) {
	repo := newRecordRepo()
	handlerCalls := 0
	dispatcher := newRecordDispatcher(t, model.Define[Record](
		model.WithRepository(repo),
		model.WithAction(model.ActionSpec[PublishInput, PublishOutput]{
			Name: "publish",
			Handler: func(context.Context, PublishInput) (PublishOutput, error) {
				handlerCalls++

				return PublishOutput{}, nil
			},
		}),
	))
	ctx := context.Background()

	_, err := dispatcher.Invoke(ctx, model.Invocation{
		Model:  "Record",
		Action: model.ActionStore,
		Input:  Record{ID: "r1", Name: "x", Count: -1},
	})
	if err == nil {
		t.Fatal("expected store validation error")
	}

	if repo.count("Create") != 0 {
		t.Errorf("repository Create called %d times for invalid input, want 0", repo.count("Create"))
	}

	assertValidationError(t, err, "Record", "store", []string{"name", "count"})

	_, err = dispatcher.Invoke(ctx, model.Invocation{
		Model:  "Record",
		Action: model.ActionUpdate,
		Input:  Record{ID: "r1", Name: ""},
	})
	if err == nil {
		t.Fatal("expected update validation error")
	}

	if repo.count("Update") != 0 {
		t.Errorf("repository Update called %d times for invalid input, want 0", repo.count("Update"))
	}

	assertValidationError(t, err, "Record", "update", []string{"name"})

	_, err = dispatcher.Invoke(ctx, model.Invocation{
		Model:  "Record",
		Action: "publish",
		Input:  PublishInput{ID: "", Channel: "carrier_pigeon"},
	})
	if err == nil {
		t.Fatal("expected custom action validation error")
	}

	if handlerCalls != 0 {
		t.Errorf("custom handler called %d times for invalid input, want 0", handlerCalls)
	}

	assertValidationError(t, err, "Record", "publish", []string{"id", "channel"})
}

func TestDispatcher_repositoryErrorPreservesCodeAndContext(t *testing.T) {
	repo := newRecordRepo()
	repo.methodErrs["Get"] = errors.New(errors.CodeNotFound, "record missing")
	dispatcher := newRecordDispatcher(t, model.Define[Record](model.WithRepository(repo)))

	_, err := dispatcher.Invoke(context.Background(), model.Invocation{
		Model:  "Record",
		Action: model.ActionShow,
		Input:  "missing",
	})
	if err == nil {
		t.Fatal("expected repository error")
	}

	if code := errors.CodeOf(err); code != errors.CodeNotFound {
		t.Errorf("code = %v, want CodeNotFound", code)
	}

	if status := errors.HTTPStatus(err); status != 404 {
		t.Errorf("HTTPStatus = %d, want 404", status)
	}

	assertModelErrorContext(t, err, "Record", "show")

	if !strings.Contains(err.Error(), "Record") || !strings.Contains(err.Error(), "show") {
		t.Errorf("message %q lacks model/action context", err.Error())
	}

	if !errors.Is(err, errors.New(errors.CodeNotFound, "")) {
		t.Error("errors.Is code match failed")
	}
}

func TestDispatcher_handlerErrorPreservesCodeAndContext(t *testing.T) {
	repo := newRecordRepo()
	dispatcher := newRecordDispatcher(t, model.Define[Record](
		model.WithRepository(repo),
		model.WithAction(model.ActionSpec[struct{}, struct{}]{
			Name: "explode",
			Handler: func(context.Context, struct{}) (struct{}, error) {
				return struct{}{}, errors.New(errors.CodeConflict, "already published")
			},
		}),
	))

	_, err := dispatcher.Invoke(context.Background(), model.Invocation{
		Model:  "Record",
		Action: "explode",
		Input:  struct{}{},
	})
	if err == nil {
		t.Fatal("expected handler error")
	}

	if code := errors.CodeOf(err); code != errors.CodeConflict {
		t.Errorf("code = %v, want CodeConflict", code)
	}

	assertModelErrorContext(t, err, "Record", "explode")
}

func TestDispatcher_unknownModelAndActionAreNotFound(t *testing.T) {
	repo := newRecordRepo()
	dispatcher := newRecordDispatcher(t, model.Define[Record](model.WithRepository(repo)))
	ctx := context.Background()

	_, err := dispatcher.Invoke(ctx, model.Invocation{Model: "Missing", Action: "show"})
	if err == nil || errors.CodeOf(err) != errors.CodeNotFound {
		t.Fatalf("unknown model error = %v, want CodeNotFound", err)
	}

	_, err = dispatcher.Invoke(ctx, model.Invocation{Model: "Record", Action: "missing"})
	if err == nil || errors.CodeOf(err) != errors.CodeNotFound {
		t.Fatalf("unknown action error = %v, want CodeNotFound", err)
	}
}

func TestDispatcher_rejectsWrongInputTypes(t *testing.T) {
	repo := newRecordRepo()
	dispatcher := newRecordDispatcher(t, model.Define[Record](model.WithRepository(repo)))

	_, err := dispatcher.Invoke(context.Background(), model.Invocation{
		Model:  "Record",
		Action: model.ActionStore,
		Input:  "not a record",
	})
	if err == nil {
		t.Fatal("expected invalid input type error")
	}

	if code := errors.CodeOf(err); code != errors.CodeInvalidArgument {
		t.Errorf("code = %v, want CodeInvalidArgument", code)
	}

	assertModelErrorContext(t, err, "Record", "store")
}

func TestDispatcher_interceptorsWrapHandlerBoundaryAfterValidation(t *testing.T) {
	repo := newRecordRepo()
	var order []string

	interceptor := model.InterceptorFunc(func(ctx context.Context, call model.ActionCall, next model.ExecuteFunc) (any, error) {
		order = append(order, "before:"+call.Action.Name)
		if call.Action.Kind != model.ActionKindStore || !call.Action.Transactional {
			t.Errorf("interceptor call = %+v", call.Action)
		}

		if _, ok := call.Input.(Record); !ok {
			t.Errorf("interceptor input type = %T, want Record", call.Input)
		}

		output, err := next(ctx, call)
		order = append(order, "after:"+call.Action.Name)

		return output, err
	})

	dispatcher := newRecordDispatcher(
		t,
		model.Define[Record](model.WithRepository(repo)),
		model.WithInterceptor(interceptor),
	)
	ctx := context.Background()

	_, err := dispatcher.Invoke(ctx, model.Invocation{
		Model:  "Record",
		Action: model.ActionStore,
		Input:  Record{ID: "r1", Name: "Valid"},
	})
	if err != nil {
		t.Fatalf("Invoke valid store: %v", err)
	}

	if !reflect.DeepEqual(order, []string{"before:store", "after:store"}) {
		t.Errorf("interceptor order = %v", order)
	}

	if repo.count("Create") != 1 {
		t.Errorf("repo Create calls = %d, want 1", repo.count("Create"))
	}

	order = nil

	_, err = dispatcher.Invoke(ctx, model.Invocation{
		Model:  "Record",
		Action: model.ActionStore,
		Input:  Record{ID: "r2", Name: ""},
	})
	if err == nil {
		t.Fatal("expected validation error")
	}

	if len(order) != 0 {
		t.Errorf("interceptor ran for invalid input: %v", order)
	}

	if repo.count("Create") != 1 {
		t.Errorf("repo Create calls after invalid input = %d, want 1", repo.count("Create"))
	}
}

func modelErrorFrom(t *testing.T, err error) *model.Error {
	t.Helper()

	var modelErr *model.Error
	if !errors.As(err, &modelErr) {
		t.Fatalf("error is %T, want *model.Error", err)
	}

	return modelErr
}

func assertModelErrorContext(t *testing.T, err error, modelName, actionName string) {
	t.Helper()

	modelErr := modelErrorFrom(t, err)
	if modelErr.Model() != modelName || modelErr.Action() != actionName {
		t.Errorf("context = model %q action %q, want %s/%s",
			modelErr.Model(), modelErr.Action(), modelName, actionName)
	}
}

func assertValidationError(t *testing.T, err error, modelName, actionName string, wantFields []string) {
	t.Helper()

	if code := errors.CodeOf(err); code != errors.CodeInvalidArgument {
		t.Errorf("code = %v, want CodeInvalidArgument", code)
	}

	modelErr := modelErrorFrom(t, err)
	if modelErr.Model() != modelName || modelErr.Action() != actionName {
		t.Errorf("context = model %q action %q, want %s/%s",
			modelErr.Model(), modelErr.Action(), modelName, actionName)
	}

	fields := modelErr.Fields()
	if len(fields) == 0 {
		t.Fatal("validation error carries no structured fields")
	}

	byName := make(map[string]model.FieldError, len(fields))
	for _, field := range fields {
		if field.Field == "" || field.Message == "" {
			t.Errorf("incomplete field error: %+v", field)
		}

		byName[field.Field] = field
	}

	for _, want := range wantFields {
		if _, ok := byName[want]; !ok {
			t.Errorf("field errors = %+v, want field %q", fields, want)
		}
	}

	extracted := errors.FieldsOf(err)
	if len(extracted) != len(fields) {
		t.Errorf("errors.FieldsOf = %#v, want shared %d field errors", extracted, len(fields))
	}

	envelope := errors.EnvelopeOf(err)
	if envelope.Kind != errors.KindInvalidArgument || len(envelope.Fields) != len(fields) {
		t.Errorf("errors.EnvelopeOf = %#v, want invalid_argument envelope with fields", envelope)
	}

	data := modelErr.Data()
	if data["model"] != modelName || data["action"] != actionName {
		t.Errorf("Data context = %#v", data)
	}

	dataFields, ok := data["fields"].([]model.FieldError)
	if !ok || len(dataFields) == 0 {
		t.Fatalf("Data fields = %#v, want structured []model.FieldError", data["fields"])
	}

	if _, err := json.Marshal(data); err != nil {
		t.Errorf("Data is not JSON serializable: %v", err)
	}

	fields[0].Field = "mutated"
	if again := modelErr.Fields(); again[0].Field == "mutated" {
		t.Error("Fields returned mutable internal state")
	}
}

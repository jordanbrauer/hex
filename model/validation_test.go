package model_test

import (
	"context"
	"strings"
	"testing"

	"github.com/jordanbrauer/hex/errors"
	"github.com/jordanbrauer/hex/model"
)

// EmbeddedValidation is promoted through a pointer on EmbeddedPointerRecord.
type EmbeddedValidation struct {
	Label string `validate:"required,min=2"`
}

// EmbeddedPointerRecord exercises validation through a flattened embedded
// pointer, including when that pointer is nil.
type EmbeddedPointerRecord struct {
	ID   string `model:"primary"`
	Name string `validate:"required"`
	*EmbeddedValidation
}

// CustomEmbeddedInput exercises validation inside an embedded input pointer.
type CustomEmbeddedInput struct {
	*EmbeddedValidation
}

// CollidingLeft and CollidingRight create an ambiguous promoted Name field.
type CollidingLeft struct {
	Name string `validate:"required"`
}

type CollidingRight struct {
	Name string `validate:"min=2"`
}

type AmbiguousInput struct {
	CollidingLeft
	CollidingRight
}

func TestActionValidation_handlesNilAndNonNilEmbeddedPointers(t *testing.T) {
	catalog, err := model.NewCatalog(model.Define[EmbeddedPointerRecord]())
	if err != nil {
		t.Fatalf("NewCatalog: %v", err)
	}

	dispatcher, err := model.NewDispatcher(catalog)
	if err != nil {
		t.Fatalf("NewDispatcher: %v", err)
	}

	ctx := context.Background()

	_, err = dispatcher.Invoke(ctx, model.Invocation{
		Model:  "EmbeddedPointerRecord",
		Action: model.ActionStore,
		Input: EmbeddedPointerRecord{
			ID:                 "r1",
			Name:               "Valid",
			EmbeddedValidation: nil,
		},
	})
	if err == nil {
		t.Fatal("expected validation error for nil embedded pointer required field")
	}

	assertValidationError(t, err, "EmbeddedPointerRecord", "store", []string{"label"})

	_, err = dispatcher.Invoke(ctx, model.Invocation{
		Model:  "EmbeddedPointerRecord",
		Action: model.ActionStore,
		Input: EmbeddedPointerRecord{
			ID:                 "r1",
			Name:               "Valid",
			EmbeddedValidation: &EmbeddedValidation{Label: "x"},
		},
	})
	if err == nil {
		t.Fatal("expected validation error for short embedded field")
	}

	assertValidationError(t, err, "EmbeddedPointerRecord", "store", []string{"label"})
}

func TestActionValidation_validatesPointerAndNamedModelFields(t *testing.T) {
	dispatcher := newRecordDispatcher(t, model.Define[ValidatedPointer]())

	nickname := "x"
	_, err := dispatcher.Invoke(context.Background(), model.Invocation{
		Model:  "ValidatedPointer",
		Action: model.ActionStore,
		Input: ValidatedPointer{
			ID:       "r1",
			Nickname: &nickname,
			Label:    nil,
		},
	})
	if err == nil {
		t.Fatal("expected pointer validation errors")
	}

	assertValidationError(t, err, "ValidatedPointer", "store", []string{"nickname", "label"})

	dispatcher = newRecordDispatcher(t, model.Define[Validated]())

	_, err = dispatcher.Invoke(context.Background(), model.Invocation{
		Model:  "Validated",
		Action: model.ActionStore,
		Input: Validated{
			ID:       "r1",
			Email:    "alice@example.com",
			Age:      30,
			Status:   Status("archived"),
			Priority: Priority(9),
		},
	})
	if err == nil {
		t.Fatal("expected named enum validation errors")
	}

	assertValidationError(t, err, "Validated", "store", []string{"status", "priority"})
}

func TestActionValidation_customEmbeddedPointerNilReturnsFieldError(t *testing.T) {
	catalog, err := model.NewCatalog(model.Define[Record](
		model.WithoutCRUD(),
		model.WithAction(model.ActionSpec[CustomEmbeddedInput, struct{}]{
			Name: "check",
			Handler: func(context.Context, CustomEmbeddedInput) (struct{}, error) {
				return struct{}{}, nil
			},
		}),
	))
	if err != nil {
		t.Fatalf("NewCatalog: %v", err)
	}

	dispatcher, err := model.NewDispatcher(catalog)
	if err != nil {
		t.Fatalf("NewDispatcher: %v", err)
	}

	_, err = dispatcher.Invoke(context.Background(), model.Invocation{
		Model:  "Record",
		Action: "check",
		Input:  CustomEmbeddedInput{EmbeddedValidation: nil},
	})
	if err == nil {
		t.Fatal("expected custom embedded validation error")
	}

	if code := errors.CodeOf(err); code != errors.CodeInvalidArgument {
		t.Errorf("code = %v, want CodeInvalidArgument", code)
	}

	assertValidationError(t, err, "Record", "check", []string{"label"})
}

func TestActionValidation_rejectsAmbiguousCustomInputFieldsAtRegistration(t *testing.T) {
	_, err := model.NewCatalog(model.Define[Record](
		model.WithoutCRUD(),
		model.WithAction(model.ActionSpec[AmbiguousInput, struct{}]{
			Name: "ambiguous",
			Handler: func(context.Context, AmbiguousInput) (struct{}, error) {
				return struct{}{}, nil
			},
		}),
	))
	if err == nil {
		t.Fatal("expected ambiguous custom input registration error")
	}

	if !strings.Contains(err.Error(), "duplicate or ambiguous input field Name") {
		t.Errorf("error = %v, want ambiguous field Name failure", err)
	}
}

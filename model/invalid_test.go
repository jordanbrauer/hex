package model_test

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/jordanbrauer/hex/model"
)

type BadUnknownDirective struct {
	ID string `model:"primary"`
	X  string `model:"nope"`
}

type BadEmptyDirective struct {
	ID string `model:"primary,"`
}

type BadSkipCombined struct {
	ID string `model:"-,primary"`
}

type BadPrimaryValue struct {
	ID string `model:"primary=1"`
}

type BadDuplicatePrimaryDirective struct {
	ID string `model:"primary,primary"`
}

type BadRelationEmpty struct {
	ID       string `model:"primary"`
	Customer *Owner `model:"belongs_to="`
}

type BadRelationMultiple struct {
	ID         string `model:"primary"`
	CustomerID string
	Customer   *Owner `model:"belongs_to=customer_id,has_many=x"`
}

type BadTransientRelation struct {
	ID    string  `model:"primary"`
	Items []Owner `model:"transient,has_many=owner_id"`
}

type BadPrimaryTransient struct {
	ID string `model:"primary,transient"`
}

type BadSurfaceSpace struct {
	ID string `model:"primary"`
	X  string `httpx:"has space"`
}

type BadSurfaceComma struct {
	ID string `model:"primary"`
	X  string `httpx:"a,b"`
}

type BadSurfaceDashName struct {
	ID string `model:"primary"`
	X  string `lua:"-name"`
}

type BadValidateUnknown struct {
	ID string `model:"primary"`
	X  string `validate:"nope"`
}

type BadValidateMissingArg struct {
	ID string `model:"primary"`
	X  string `validate:"min"`
}

type BadValidateFlagArg struct {
	ID string `model:"primary"`
	X  string `validate:"required=yes"`
}

type BadValidateEmptyToken struct {
	ID string `model:"primary"`
	X  string `validate:"required,,min=1"`
}

type BadValidateEmailInt struct {
	ID string `model:"primary"`
	X  int    `validate:"email"`
}

type BadValidateBoolMin struct {
	ID string `model:"primary"`
	X  bool   `validate:"min=2"`
}

type BadValidateMap struct {
	ID string         `model:"primary"`
	X  map[string]any `model:"transient" validate:"required"`
}

type BadValidateRelation struct {
	ID    string  `model:"primary"`
	Items []Owner `model:"has_many=owner_id" validate:"required"`
}

type BadDuplicateFieldName struct {
	ID     string `model:"primary"`
	FooBar string
	FooBAR string
}

type BadDuplicateHTTPX struct {
	ID string `model:"primary"`
	A  string `httpx:"same"`
	B  string `httpx:"same"`
}

type BadEmbeddedTag struct {
	ID         string `model:"primary"`
	Timestamps `httpx:"timestamps"`
}

type BadNoPrimary struct {
	Name string
}

type BadTwoPrimary struct {
	ID      string `model:"primary"`
	OtherID string `model:"primary"`
}

type BadPrimaryFloat struct {
	ID float64 `model:"primary"`
}

type BadPrimaryBool struct {
	ID bool `model:"primary"`
}

type BadPrimaryBytes struct {
	ID []byte `model:"primary"`
}

type BadPrimaryPointer struct {
	ID *string `model:"primary"`
}

type BadComplex struct {
	ID    string `model:"primary"`
	Value complex128
}

type BadChan struct {
	ID    string `model:"primary"`
	Value chan int
}

type BadFunc struct {
	ID    string `model:"primary"`
	Value func()
}

type BadStruct struct {
	ID    string `model:"primary"`
	Value Owner
}

type BadMap struct {
	ID    string `model:"primary"`
	Value map[string]string
}

type BadSlice struct {
	ID    string `model:"primary"`
	Value []string
}

type BadArray struct {
	ID    string `model:"primary"`
	Value [2]string
}

type BadTransientBadKeyMap struct {
	ID    string         `model:"primary"`
	Value map[int]string `model:"transient"`
}

type BadTransientStruct struct {
	ID    string `model:"primary"`
	Value Owner  `model:"transient"`
}

type BadPointerPointer struct {
	ID    string `model:"primary"`
	Value **string
}

type BadRelationBelongsToScalar struct {
	ID       string `model:"primary"`
	Customer string `model:"belongs_to=customer_id"`
}

type BadRelationHasManyScalar struct {
	ID    string `model:"primary"`
	Items string `model:"has_many=widget_id"`
}

type BadRelationHasManySliceScalar struct {
	ID    string   `model:"primary"`
	Items []string `model:"has_many=widget_id"`
}

type BadRelationBelongsToKeySyntax struct {
	ID      string `model:"primary"`
	OwnerID string
	Owner   *Owner `model:"belongs_to=OwnerID"`
}

type BadRelationBelongsToMissingKey struct {
	ID    string `model:"primary"`
	Owner *Owner `model:"belongs_to=owner_id"`
}

type BadRelationBelongsToKeyTransient struct {
	ID      string `model:"primary"`
	OwnerID string `model:"transient"`
	Owner   *Owner `model:"belongs_to=owner_id"`
}

type BadRelationBelongsToKeyTime struct {
	ID      string `model:"primary"`
	OwnerID time.Time
	Owner   *Owner `model:"belongs_to=owner_id"`
}

type BadRelationPivotName struct {
	ID   string `model:"primary"`
	Tags []Tag  `model:"many_to_many=Bad-Pivot"`
}

type invalidCase struct {
	name string
	run  func() error
	want []string
}

var invalidTagCases = []invalidCase{
	{
		"unknown model directive",
		func() error { _, err := model.Define[BadUnknownDirective]().Schema(); return err },
		[]string{"BadUnknownDirective", "X", "unknown directive"},
	},
	{
		"empty model directive",
		func() error { _, err := model.Define[BadEmptyDirective]().Schema(); return err },
		[]string{"BadEmptyDirective", "empty directive"},
	},
	{
		"skip combined with other directive",
		func() error { _, err := model.Define[BadSkipCombined]().Schema(); return err },
		[]string{"BadSkipCombined", "'-' must be used alone"},
	},
	{
		"primary takes no value",
		func() error { _, err := model.Define[BadPrimaryValue]().Schema(); return err },
		[]string{"primary does not take a value"},
	},
	{
		"duplicate primary directive",
		func() error { _, err := model.Define[BadDuplicatePrimaryDirective]().Schema(); return err },
		[]string{"duplicate primary"},
	},
	{
		"empty relation value",
		func() error { _, err := model.Define[BadRelationEmpty]().Schema(); return err },
		[]string{"requires a non-empty value"},
	},
	{
		"multiple relation kinds",
		func() error { _, err := model.Define[BadRelationMultiple]().Schema(); return err },
		[]string{"only one relation kind"},
	},
	{
		"transient relation conflict",
		func() error { _, err := model.Define[BadTransientRelation]().Schema(); return err },
		[]string{"transient cannot be a relation"},
	},
	{
		"primary transient conflict",
		func() error { _, err := model.Define[BadPrimaryTransient]().Schema(); return err },
		[]string{"primary cannot be transient"},
	},
	{
		"surface tag with whitespace",
		func() error { _, err := model.Define[BadSurfaceSpace]().Schema(); return err },
		[]string{"invalid httpx tag", "X"},
	},
	{
		"surface tag with comma",
		func() error { _, err := model.Define[BadSurfaceComma]().Schema(); return err },
		[]string{"invalid httpx tag"},
	},
	{
		"surface tag leading hyphen",
		func() error { _, err := model.Define[BadSurfaceDashName]().Schema(); return err },
		[]string{"invalid lua tag"},
	},
	{
		"embedded struct with surface tag",
		func() error { _, err := model.Define[BadEmbeddedTag]().Schema(); return err },
		[]string{"flattened", "httpx tag"},
	},
}

var invalidValidationCases = []invalidCase{
	{
		"unknown validate rule",
		func() error { _, err := model.Define[BadValidateUnknown]().Schema(); return err },
		[]string{"unknown rule", "nope", "X"},
	},
	{
		"validate rule missing argument",
		func() error { _, err := model.Define[BadValidateMissingArg]().Schema(); return err },
		[]string{"min requires a value"},
	},
	{
		"flag validate rule with argument",
		func() error { _, err := model.Define[BadValidateFlagArg]().Schema(); return err },
		[]string{"required does not take a value"},
	},
	{
		"empty validate rule token",
		func() error { _, err := model.Define[BadValidateEmptyToken]().Schema(); return err },
		[]string{"empty rule"},
	},
	{
		"email rule on int",
		func() error { _, err := model.Define[BadValidateEmailInt]().Schema(); return err },
		[]string{"rule \"email\" is not supported on numeric fields"},
	},
	{
		"min rule on bool",
		func() error { _, err := model.Define[BadValidateBoolMin]().Schema(); return err },
		[]string{"rule \"min\" is not supported on bool fields"},
	},
	{
		"validate rule on map",
		func() error { _, err := model.Define[BadValidateMap]().Schema(); return err },
		[]string{"validate rules are not supported on map fields"},
	},
	{
		"validate rule on relation",
		func() error { _, err := model.Define[BadValidateRelation]().Schema(); return err },
		[]string{"validate rules are not supported on relation fields"},
	},
}

var invalidIdentityCases = []invalidCase{
	{
		"duplicate canonical field name",
		func() error { _, err := model.Define[BadDuplicateFieldName]().Schema(); return err },
		[]string{"duplicate field name", "foo_bar"},
	},
	{
		"duplicate httpx surface name",
		func() error { _, err := model.Define[BadDuplicateHTTPX]().Schema(); return err },
		[]string{"duplicate httpx field name", "same"},
	},
	{
		"no primary field",
		func() error { _, err := model.Define[BadNoPrimary]().Schema(); return err },
		[]string{"BadNoPrimary", "exactly one field", "primary"},
	},
	{
		"two primary fields",
		func() error { _, err := model.Define[BadTwoPrimary]().Schema(); return err },
		[]string{"exactly one field", "ID and OtherID"},
	},
	{
		"primary float",
		func() error { _, err := model.Define[BadPrimaryFloat]().Schema(); return err },
		[]string{"primary field", "string or integer"},
	},
	{
		"primary bool",
		func() error { _, err := model.Define[BadPrimaryBool]().Schema(); return err },
		[]string{"primary field", "string or integer"},
	},
	{
		"primary bytes",
		func() error { _, err := model.Define[BadPrimaryBytes]().Schema(); return err },
		[]string{"primary field", "string or integer"},
	},
	{
		"primary pointer",
		func() error { _, err := model.Define[BadPrimaryPointer]().Schema(); return err },
		[]string{"primary field", "string or integer"},
	},
}

var invalidTypeCases = []invalidCase{
	{
		"complex kind",
		func() error { _, err := model.Define[BadComplex]().Schema(); return err },
		[]string{"Value", "unsupported field type", "complex"},
	},
	{
		"chan kind",
		func() error { _, err := model.Define[BadChan]().Schema(); return err },
		[]string{"Value", "unsupported field type", "chan"},
	},
	{
		"func kind",
		func() error { _, err := model.Define[BadFunc]().Schema(); return err },
		[]string{"Value", "unsupported field type", "func"},
	},
	{
		"non-time struct",
		func() error { _, err := model.Define[BadStruct]().Schema(); return err },
		[]string{"Value", "unsupported struct field type", "Owner"},
	},
	{
		"untransient map",
		func() error { _, err := model.Define[BadMap]().Schema(); return err },
		[]string{"Value", "map field", "transient"},
	},
	{
		"untransient slice",
		func() error { _, err := model.Define[BadSlice]().Schema(); return err },
		[]string{"Value", "slice field", "relation", "transient"},
	},
	{
		"array kind",
		func() error { _, err := model.Define[BadArray]().Schema(); return err },
		[]string{"Value", "unsupported field type", "array"},
	},
	{
		"transient map with non-string key",
		func() error { _, err := model.Define[BadTransientBadKeyMap]().Schema(); return err },
		[]string{"Value", "transient map", "string keys"},
	},
	{
		"transient struct rejected",
		func() error { _, err := model.Define[BadTransientStruct]().Schema(); return err },
		[]string{"Value", "unsupported transient struct"},
	},
	{
		"nested pointer rejected",
		func() error { _, err := model.Define[BadPointerPointer]().Schema(); return err },
		[]string{"Value", "nested pointers"},
	},
}

var invalidRelationCases = []invalidCase{
	{
		"belongs_to scalar field",
		func() error { _, err := model.Define[BadRelationBelongsToScalar]().Schema(); return err },
		[]string{"Customer", "belongs_to field must be a struct"},
	},
	{
		"has_many scalar field",
		func() error { _, err := model.Define[BadRelationHasManyScalar]().Schema(); return err },
		[]string{"Items", "has_many field must be a slice"},
	},
	{
		"has_many slice of scalars",
		func() error { _, err := model.Define[BadRelationHasManySliceScalar]().Schema(); return err },
		[]string{"Items", "slice of structs"},
	},
	{
		"belongs_to key not snake_case",
		func() error { _, err := model.Define[BadRelationBelongsToKeySyntax]().Schema(); return err },
		[]string{"Owner", "invalid belongs_to key", "OwnerID"},
	},
	{
		"belongs_to key missing field",
		func() error { _, err := model.Define[BadRelationBelongsToMissingKey]().Schema(); return err },
		[]string{"Owner", "invalid belongs_to key", "owner_id"},
	},
	{
		"belongs_to key points to transient",
		func() error { _, err := model.Define[BadRelationBelongsToKeyTransient]().Schema(); return err },
		[]string{"Owner", "must be a persisted"},
	},
	{
		"belongs_to key points to time",
		func() error { _, err := model.Define[BadRelationBelongsToKeyTime]().Schema(); return err },
		[]string{"Owner", "must be a persisted"},
	},
	{
		"many_to_many pivot not snake_case",
		func() error { _, err := model.Define[BadRelationPivotName]().Schema(); return err },
		[]string{"Tags", "invalid many_to_many pivot", "Bad-Pivot"},
	},
}

var invalidDefinitionCases = []invalidCase{
	{
		"table override not snake_case",
		func() error {
			_, err := model.ReflectType(reflect.TypeFor[Minimal](), model.WithTable("Bad-Table"))
			return err
		},
		[]string{"Minimal", "invalid table override", "Bad-Table"},
	},
	{
		"collection override not snake_case",
		func() error {
			_, err := model.ReflectType(reflect.TypeFor[Minimal](), model.WithCollection("Bad-Collection"))
			return err
		},
		[]string{"Minimal", "invalid collection override", "Bad-Collection"},
	},
	{
		"non-struct define",
		func() error { _, err := model.Define[int]().Schema(); return err },
		[]string{"int", "must be a struct"},
	},
	{
		"pointer define",
		func() error { _, err := model.Define[*Owner]().Schema(); return err },
		[]string{"*model_test.Owner", "must be a struct"},
	},
	{
		"zero definition",
		func() error { _, err := (model.Definition{}).Schema(); return err },
		[]string{"zero Definition"},
	},
}

func TestInvalidSchemas_failAtRegistrationWithClearFieldErrors(t *testing.T) {
	groups := map[string][]invalidCase{
		"tags":        invalidTagCases,
		"validation":  invalidValidationCases,
		"identity":    invalidIdentityCases,
		"field types": invalidTypeCases,
		"relations":   invalidRelationCases,
		"definitions": invalidDefinitionCases,
	}

	for group, cases := range groups {
		t.Run(group, func(t *testing.T) {
			runInvalidCases(t, cases)
		})
	}
}

func runInvalidCases(t *testing.T, cases []invalidCase) {
	t.Helper()

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.run()
			if err == nil {
				t.Fatal("expected registration error, got nil")
			}

			message := err.Error()
			for _, want := range tc.want {
				if !strings.Contains(message, want) {
					t.Errorf("error %q does not contain %q", message, want)
				}
			}
		})
	}
}

func TestInvalidSchemas_rejectAnonymousStruct(t *testing.T) {
	_, err := model.Define[struct {
		ID string `model:"primary"`
	}]().Schema()
	if err == nil || !strings.Contains(err.Error(), "anonymous struct") {
		t.Fatalf("anonymous struct error = %v, want anonymous struct rejection", err)
	}
}

func TestSchemaDuplicates_areRejectedByCatalog(t *testing.T) {
	def := model.Define[Minimal]()

	if _, err := model.NewCatalog(def, def); err == nil ||
		!strings.Contains(err.Error(), "already registered") {
		t.Fatalf("duplicate catalog registration error = %v", err)
	}
}

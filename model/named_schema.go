package model

import (
	"fmt"
	"reflect"

	"github.com/Oudwins/zog"
	"github.com/Oudwins/zog/pkgs/internals"
	"github.com/Oudwins/zog/pkgs/zss/core"
	"github.com/Oudwins/zog/zconst"
	"github.com/jordanbrauer/hex/validate"
)

// dynamicSchema adapts a zog primitive schema for an arbitrary named Go type
// (for example a named string enum) at runtime. zog's typed schemas require a
// compile-time destination type, which cannot be chosen from reflect.Type, so
// this wrapper parses into the underlying base type and converts to the
// destination field's named type.
type dynamicSchema struct {
	parse    func(data any) (any, zog.ZogIssueList)
	validate func(value reflect.Value) zog.ZogIssueList
	ztype    zconst.ZogType
}

func newNamedSchema[T any](
	parse func(data any, dest *T) zog.ZogIssueList,
	validate func(dest *T) zog.ZogIssueList,
	ztype zconst.ZogType,
) validate.Schema {
	baseType := reflect.TypeFor[T]()

	return zog.Use(&dynamicSchema{
		parse: func(data any) (any, zog.ZogIssueList) {
			var value T

			issues := parse(data, &value)

			return value, issues
		},
		validate: func(value reflect.Value) zog.ZogIssueList {
			var converted T

			if value.IsValid() && value.Type().ConvertibleTo(baseType) {
				reflect.ValueOf(&converted).Elem().Set(value.Convert(baseType))
			}

			return validate(&converted)
		},
		ztype: ztype,
	})
}

func (s *dynamicSchema) Process(ctx *internals.SchemaCtx) {
	value, issues := s.parse(ctx.Data)
	if len(issues) > 0 {
		addDynamicIssues(ctx, issues)
		return
	}

	if ctx.Data == nil {
		return
	}

	dest := reflect.ValueOf(ctx.ValPtr)
	if dest.Kind() != reflect.Pointer || dest.IsNil() {
		ctx.AddIssue(ctx.IssueFromCoerce(fmt.Errorf("model: expected pointer destination, got %T", ctx.ValPtr)))
		return
	}

	src := reflect.ValueOf(value)
	elem := dest.Elem()

	if !src.IsValid() {
		return
	}

	if !src.Type().ConvertibleTo(elem.Type()) {
		ctx.AddIssue(ctx.IssueFromCoerce(
			fmt.Errorf("model: cannot convert %s to %s", src.Type(), elem.Type())))
		return
	}

	elem.Set(src.Convert(elem.Type()))
}

func (s *dynamicSchema) Validate(ctx *internals.SchemaCtx) {
	dest := reflect.ValueOf(ctx.ValPtr)
	if dest.Kind() != reflect.Pointer || dest.IsNil() {
		ctx.AddIssue(ctx.IssueFromCoerce(fmt.Errorf("model: expected pointer destination, got %T", ctx.ValPtr)))
		return
	}

	issues := s.validate(dest.Elem())
	if len(issues) > 0 {
		addDynamicIssues(ctx, issues)
	}
}

func (s *dynamicSchema) GetType() zconst.ZogType { return s.ztype }

func (s *dynamicSchema) SetCoercer(zog.CoercerFunc) {}

func (s *dynamicSchema) ToZSS() *zsscore.ZSSSchema {
	return &zsscore.ZSSSchema{Kind: s.ztype}
}

func addDynamicIssues(ctx *internals.SchemaCtx, issues zog.ZogIssueList) {
	prefix := ctx.Path.ToListClone()

	for _, issue := range issues {
		path := make([]string, 0, len(prefix)+len(issue.Path))
		path = append(path, prefix...)
		path = append(path, issue.Path...)
		_ = issue.SetPath(path)
		ctx.AddIssue(issue)
	}
}

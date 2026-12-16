package model

import (
	"reflect"

	"github.com/jordanbrauer/hex/str"
)

// pluralTypeName returns the plural snake_case table/collection name for a
// model type, e.g. BlogPost -> blog_posts.
func pluralTypeName(t reflect.Type) string {
	return str.Plural(str.SnakeCase(t.Name()))
}

// singularTypeName returns the singular snake_case form of a model type name,
// e.g. BlogPost -> blog_post.
func singularTypeName(t reflect.Type) string {
	return str.Singular(str.SnakeCase(t.Name()))
}

// defaultForeignKey returns the conventional singular snake_case foreign key
// for a target type, e.g. Customer -> customer_id.
func defaultForeignKey(target reflect.Type) string {
	return singularTypeName(target) + "_id"
}

// defaultPivotName returns the Laravel-style singular alphabetical pivot table
// for two models, e.g. Post + Tag -> post_tag and Role + User -> role_user.
func defaultPivotName(owner, target reflect.Type) string {
	left := singularTypeName(owner)
	right := singularTypeName(target)

	if left > right {
		left, right = right, left
	}

	return left + "_" + right
}

package auth

import (
	"fmt"
	"reflect"
)

// Kind is the bounded category of an authenticated Principal.
type Kind string

// Principal kinds. User and service principals require a non-empty ID to count
// as authenticated; system principals represent framework/CLI/REPL actors and
// anonymous principals represent unauthenticated requests.
const (
	// KindUser is an authenticated application user.
	KindUser Kind = "user"
	// KindService is an authenticated service or machine caller.
	KindService Kind = "service"
	// KindSystem is a trusted framework, CLI, or REPL actor.
	KindSystem Kind = "system"
	// KindAnonymous is an unauthenticated caller.
	KindAnonymous Kind = "anonymous"
)

// Valid reports whether k is one of the four defined principal kinds.
func (k Kind) Valid() bool {
	switch k {
	case KindUser, KindService, KindSystem, KindAnonymous:
		return true
	default:
		return false
	}
}

// Principal is the framework identity carried in context for authorization,
// audit, and correlation. Treat values as immutable after construction: use
// NewPrincipal, NewUserPrincipal, NewServicePrincipal, System, or Anonymous,
// and do not mutate Roles or Attributes once the value is stored in a context.
// Constructors and context helpers defensively copy slices and attribute maps.
type Principal struct {
	// ID is the stable identifier from the identity source. Anonymous
	// principals have an empty ID.
	ID string
	// Kind categorizes the principal.
	Kind Kind
	// Roles are role claims mapped by the identity provider. There is no
	// framework-owned role table or AuthRoles user interface.
	Roles []string
	// Attributes are cheap identity claims available to policies without a
	// database query (for example tenant, email, or scope metadata).
	Attributes map[string]any
}

// NewPrincipal builds a Principal and copies its roles and attributes so the
// caller's slices and maps cannot mutate it later.
func NewPrincipal(id string, kind Kind, roles []string, attrs map[string]any) Principal {
	return Principal{
		ID:         id,
		Kind:       kind,
		Roles:      cloneStrings(roles),
		Attributes: cloneAttributes(attrs),
	}
}

// NewUserPrincipal builds an application-user Principal (KindUser) and copies
// the supplied claims.
func NewUserPrincipal(id string, roles []string, attrs map[string]any) Principal {
	return NewPrincipal(id, KindUser, roles, attrs)
}

// NewServicePrincipal builds a service Principal (KindService) and copies the
// supplied claims.
func NewServicePrincipal(id string, roles []string, attrs map[string]any) Principal {
	return NewPrincipal(id, KindService, roles, attrs)
}

// System returns the canonical system principal used by framework, CLI, and
// REPL operations. It has ID "system" and KindSystem and intentionally carries
// no application user.
func System() Principal {
	return Principal{ID: "system", Kind: KindSystem}
}

// Anonymous returns the canonical unauthenticated principal. It has an empty
// ID, KindAnonymous, no roles, and no attributes.
func Anonymous() Principal {
	return Principal{Kind: KindAnonymous}
}

// Clone returns a deep copy of p's roles and attribute map/slices. The ID and
// Kind are copied by value.
func (p Principal) Clone() Principal {
	return Principal{
		ID:         p.ID,
		Kind:       p.Kind,
		Roles:      cloneStrings(p.Roles),
		Attributes: cloneAttributes(p.Attributes),
	}
}

// IsAuthenticated reports whether p represents an authenticated identity. A
// principal is authenticated when its kind is user, service, or system and it
// has a non-empty ID; anonymous and zero-kind principals are unauthenticated.
func (p Principal) IsAuthenticated() bool {
	switch p.Kind {
	case KindUser, KindService, KindSystem:
		return p.ID != ""
	default:
		return false
	}
}

// IsAnonymous reports whether p has KindAnonymous.
func (p Principal) IsAnonymous() bool {
	return p.Kind == KindAnonymous
}

// IsUser reports whether p has KindUser.
func (p Principal) IsUser() bool {
	return p.Kind == KindUser
}

// IsService reports whether p has KindService.
func (p Principal) IsService() bool {
	return p.Kind == KindService
}

// IsSystem reports whether p has KindSystem.
func (p Principal) IsSystem() bool {
	return p.Kind == KindSystem
}

// HasRole reports whether p carries the exact role claim. An empty role never
// matches.
func (p Principal) HasRole(role string) bool {
	if role == "" {
		return false
	}

	for _, candidate := range p.Roles {
		if candidate == role {
			return true
		}
	}

	return false
}

// HasAnyRole reports whether p carries at least one of the supplied roles.
func (p Principal) HasAnyRole(roles ...string) bool {
	for _, role := range roles {
		if p.HasRole(role) {
			return true
		}
	}

	return false
}

// HasAllRoles reports whether p carries every supplied role. At least one role
// must be supplied; an empty list returns false.
func (p Principal) HasAllRoles(roles ...string) bool {
	if len(roles) == 0 {
		return false
	}

	for _, role := range roles {
		if !p.HasRole(role) {
			return false
		}
	}

	return true
}

// HasAttribute reports whether key exists in p.Attributes.
func (p Principal) HasAttribute(key string) bool {
	if p.Attributes == nil {
		return false
	}

	_, ok := p.Attributes[key]

	return ok
}

// Attribute returns a defensive copy of the named claim and whether it exists.
// Nested map[string]any and slice values are copied so callers cannot mutate
// the principal's stored claims.
func (p Principal) Attribute(key string) (any, bool) {
	if p.Attributes == nil {
		return nil, false
	}

	value, ok := p.Attributes[key]
	if !ok {
		return nil, false
	}

	return cloneValue(value), true
}

func cloneStrings(values []string) []string {
	if values == nil {
		return nil
	}

	out := make([]string, len(values))
	copy(out, values)

	return out
}

func cloneAttributes(attrs map[string]any) map[string]any {
	if attrs == nil {
		return nil
	}

	out := make(map[string]any, len(attrs))
	for key, value := range attrs {
		out[key] = cloneValue(value)
	}

	return out
}

func cloneValue(value any) any {
	switch typed := value.(type) {
	case nil:
		return nil
	case map[string]any:
		out := make(map[string]any, len(typed))
		for key, nested := range typed {
			out[key] = cloneValue(nested)
		}

		return out
	case []any:
		out := make([]any, len(typed))
		for i, nested := range typed {
			out[i] = cloneValue(nested)
		}

		return out
	case map[string]string:
		out := make(map[string]string, len(typed))
		for key, nested := range typed {
			out[key] = nested
		}

		return out
	case []string:
		return cloneStrings(typed)
	case []byte:
		if typed == nil {
			return []byte(nil)
		}

		out := make([]byte, len(typed))
		copy(out, typed)

		return out
	default:
		return value
	}
}

// resourceInfo extracts safe, bounded metadata for Deny: the Go type name and,
// when readily available, a string identifier from an ID() method or an
// exported ID field. It never includes other fields or policy data.
func resourceInfo(resource any) (typeName, id string, ok bool) {
	if resource == nil {
		return "", "", false
	}

	value := reflect.ValueOf(resource)
	if !value.IsValid() {
		return "", "", false
	}

	rt := value.Type()
	for rt.Kind() == reflect.Pointer {
		rt = rt.Elem()
	}

	typeName = typeNameForType(rt)

	if value.Kind() == reflect.String {
		return typeName, value.String(), true
	}

	if value.Kind() == reflect.Pointer && value.IsNil() {
		return typeName, "", true
	}

	if extracted, found := idFromValue(value); found {
		return typeName, extracted, true
	}

	if value.Kind() == reflect.Pointer {
		if extracted, found := idFromValue(value.Elem()); found {
			return typeName, extracted, true
		}
	}

	return typeName, "", true
}

func typeNameForType(rt reflect.Type) string {
	if rt == nil {
		return ""
	}

	for rt.Kind() == reflect.Pointer {
		rt = rt.Elem()
	}

	if name := rt.Name(); name != "" {
		return name
	}

	if kind := rt.Kind().String(); kind != "" {
		return kind
	}

	return "resource"
}

type identified interface {
	ID() string
}

func idFromValue(value reflect.Value) (string, bool) {
	if !value.IsValid() {
		return "", false
	}

	if value.CanInterface() {
		if identifiable, ok := value.Interface().(identified); ok {
			return identifiable.ID(), true
		}
	}

	if value.Kind() != reflect.Struct {
		return "", false
	}

	field := value.FieldByName("ID")
	if !field.IsValid() || !field.CanInterface() {
		return "", false
	}

	switch field.Kind() {
	case reflect.String:
		return field.String(), true
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return fmt.Sprint(field.Interface()), true
	default:
		return "", false
	}
}

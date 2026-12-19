// Package modelauthz connects hex/auth typed authorization to hex/model
// actions.
//
// The adapter maps model action names to the split ability model defined by
// ADR-0037: index maps to the collection ability viewAny, store to create,
// show to the resource ability view, update to update, destroy to delete, and
// custom actions by their action name. Collection abilities receive no
// resource; resource abilities receive a loaded *T. Named abilities cover
// standalone metadata actions and can be targeted with WithBindings.
//
// Policy[T] implements model.Policy for the dispatcher's policy seam. It
// evaluates collection and named abilities with auth.CheckCollection and
// auth.CheckNamed, so missing abilities deny (401 anonymous, 403
// authenticated) with canonical safe metadata and no HRN, registry, or
// resolver. Resource actions are deliberately different: the dispatcher never
// fetches resources for ownership policy, so Policy[T].Authorize rejects
// anonymous callers and resource abilities that are not defined for T, then
// defers an existing resource ability to the resource-loading controller or
// auth/http.Can route guard. That keeps the dispatcher from double-checking or
// contradicting the controller's ownership decision while still failing closed
// for unauthenticated or missing-ability calls.
//
// Wire one policy per model definition:
//
//	policy, err := modelauthz.NewPolicy[Widget](authorizer)
//	if err != nil {
//		return err
//	}
//	models := model.Define[Widget](model.WithRepository(repo), model.WithPolicy(policy))
//
// Use authhttp.Can for resource routes that load the instance first (404
// before 403), and authhttp.CanNamed for named standalone route abilities.
package modelauthz

import (
	"context"
	"reflect"

	"github.com/jordanbrauer/hex/auth"
	"github.com/jordanbrauer/hex/errors"
	"github.com/jordanbrauer/hex/model"
)

// Scope identifies whether an action ability is evaluated without a resource,
// with a loaded resource pointer, or as a named standalone ability.
type Scope string

const (
	// ScopeCollection evaluates a collection ability that receives no resource.
	ScopeCollection Scope = "collection"
	// ScopeResource evaluates a resource ability with a loaded *T.
	ScopeResource Scope = "resource"
	// ScopeNamed evaluates a named ability that receives no resource.
	ScopeNamed Scope = "named"
)

// Binding pairs the ability name checked for one model action with the scope
// that determines how the ability is evaluated.
type Binding struct {
	// Ability is the ability name registered on the auth.Authorizer.
	Ability string
	// Scope selects collection, resource, or named evaluation.
	Scope Scope
}

// ErrInvalidConfig means NewPolicy received a nil authorizer or an invalid
// binding override.
var ErrInvalidConfig = errors.Invalid("model.authz.invalid_config", "invalid model authorization configuration")

// ConventionalBinding returns the default ability mapping for action.
// Built-in CRUD actions map by convention: index->viewAny (collection),
// store->create (collection), show->view (resource), update->update
// (resource), and destroy->delete (resource). Custom actions map by their
// action name to a resource ability; use WithBindings to treat a custom action
// as collection or named instead.
func ConventionalBinding(action model.Action) Binding {
	switch action.Name {
	case model.ActionIndex:
		return Binding{Ability: auth.AbilityViewAny, Scope: ScopeCollection}
	case model.ActionStore:
		return Binding{Ability: auth.AbilityCreate, Scope: ScopeCollection}
	case model.ActionShow:
		return Binding{Ability: auth.AbilityView, Scope: ScopeResource}
	case model.ActionUpdate:
		return Binding{Ability: auth.AbilityUpdate, Scope: ScopeResource}
	case model.ActionDestroy:
		return Binding{Ability: auth.AbilityDelete, Scope: ScopeResource}
	default:
		return Binding{Ability: action.Name, Scope: ScopeResource}
	}
}

// PolicyOption configures a Policy during NewPolicy.
type PolicyOption func(*policyConfig) error

type policyConfig struct {
	bindings map[string]Binding
}

// WithBindings overrides the conventional mapping for the named model actions.
// The map is copied; action names and ability names must be non-empty and the
// scope must be collection, resource, or named.
func WithBindings(bindings map[string]Binding) PolicyOption {
	return func(config *policyConfig) error {
		for action, binding := range bindings {
			if action == "" || binding.Ability == "" || !validScope(binding.Scope) {
				return ErrInvalidConfig.With("action", action, "ability", binding.Ability, "scope", string(binding.Scope))
			}

			if config.bindings == nil {
				config.bindings = make(map[string]Binding, len(bindings))
			}

			config.bindings[action] = binding
		}

		return nil
	}
}

// Policy adapts an immutable auth.Authorizer to one model type's policy seam.
// It is safe for concurrent dispatch after construction.
type Policy[T any] struct {
	authorizer *auth.Authorizer
	bindings   map[string]Binding
}

// NewPolicy builds a model policy for T from authorizer and optional binding
// overrides. authorizer is required; a nil authorizer or invalid override
// returns ErrInvalidConfig.
func NewPolicy[T any](authorizer *auth.Authorizer, opts ...PolicyOption) (*Policy[T], error) {
	if authorizer == nil {
		return nil, ErrInvalidConfig.With("field", "authorizer")
	}

	var config policyConfig

	for _, opt := range opts {
		if opt == nil {
			continue
		}

		if err := opt(&config); err != nil {
			return nil, err
		}
	}

	return &Policy[T]{authorizer: authorizer, bindings: config.bindings}, nil
}

// Binding returns the effective ability binding for action, applying any
// configured overrides to ConventionalBinding.
func (p *Policy[T]) Binding(action model.Action) Binding {
	if p != nil {
		if binding, ok := p.bindings[action.Name]; ok {
			return binding
		}
	}

	return ConventionalBinding(action)
}

// Authorize implements model.Policy. Collection and named abilities are
// evaluated immediately with auth.CheckCollection/auth.CheckNamed and deny
// missing abilities. Resource abilities never trigger a resource fetch or
// callback here: anonymous callers and abilities missing from the Authorizer
// are denied canonically, while a defined resource ability is deferred to the
// controller or route guard that loaded the resource. A request-level
// Authorizer installed in ctx takes precedence over the configured one.
func (p *Policy[T]) Authorize(ctx context.Context, request model.PolicyRequest) error {
	if p == nil || p.authorizer == nil {
		return ErrInvalidConfig.With("field", "policy")
	}

	binding := p.Binding(model.Action{Name: request.Action, Kind: request.Kind})

	authorizer := p.authorizer
	if existing, ok := auth.AuthorizerFrom(ctx); ok {
		authorizer = existing
	} else {
		ctx = auth.WithAuthorizer(ctx, p.authorizer)
	}

	switch binding.Scope {
	case ScopeCollection:
		return auth.CheckCollection[T](ctx, binding.Ability)
	case ScopeNamed:
		return auth.CheckNamed(ctx, binding.Ability)
	case ScopeResource:
		principal, present := auth.PrincipalFrom(ctx)
		if !present || !principal.IsAuthenticated() {
			return auth.ErrUnauthorized
		}

		if !auth.HasResourceAbility[T](authorizer, binding.Ability) {
			return auth.ErrForbidden.With(
				auth.AttrAction, binding.Ability,
				auth.AttrResourceType, modelTypeName[T](),
			)
		}

		return nil
	default:
		return ErrInvalidConfig.With("action", request.Action, "scope", string(binding.Scope))
	}
}

func validScope(scope Scope) bool {
	switch scope {
	case ScopeCollection, ScopeResource, ScopeNamed:
		return true
	default:
		return false
	}
}

func modelTypeName[T any]() string {
	t := reflect.TypeFor[T]()
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}

	if name := t.Name(); name != "" {
		return name
	}

	return "resource"
}

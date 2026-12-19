package modelauthz_test

import (
	"context"
	"sync/atomic"
	"testing"

	"github.com/jordanbrauer/hex/auth"
	"github.com/jordanbrauer/hex/errors"
	"github.com/jordanbrauer/hex/model"
	"github.com/jordanbrauer/hex/model/authz"
)

func TestAuthz_conventionalBindings(t *testing.T) {
	cases := []struct {
		name    string
		action  model.Action
		ability string
		scope   modelauthz.Scope
	}{
		{"index is viewAny collection", model.Action{Name: model.ActionIndex, Kind: model.ActionKindIndex}, auth.AbilityViewAny, modelauthz.ScopeCollection},
		{"store is create collection", model.Action{Name: model.ActionStore, Kind: model.ActionKindStore}, auth.AbilityCreate, modelauthz.ScopeCollection},
		{"show is view resource", model.Action{Name: model.ActionShow, Kind: model.ActionKindShow}, auth.AbilityView, modelauthz.ScopeResource},
		{"update is update resource", model.Action{Name: model.ActionUpdate, Kind: model.ActionKindUpdate}, auth.AbilityUpdate, modelauthz.ScopeResource},
		{"destroy is delete resource", model.Action{Name: model.ActionDestroy, Kind: model.ActionKindDestroy}, auth.AbilityDelete, modelauthz.ScopeResource},
		{"custom maps by action name to resource", model.Action{Name: "publish", Kind: model.ActionKindCustom}, "publish", modelauthz.ScopeResource},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := modelauthz.ConventionalBinding(tc.action)
			if got.Ability != tc.ability || got.Scope != tc.scope {
				t.Fatalf("ConventionalBinding(%s) = %+v, want %s/%s", tc.action.Name, got, tc.ability, tc.scope)
			}
		})
	}

	authorizer, err := auth.NewAuthorizer()
	if err != nil {
		t.Fatalf("NewAuthorizer: %v", err)
	}

	policy, err := modelauthz.NewPolicy[Widget](authorizer, modelauthz.WithBindings(map[string]modelauthz.Binding{
		"publish": {Ability: "publish_all", Scope: modelauthz.ScopeCollection},
		"echo":    {Ability: "reports.echo", Scope: modelauthz.ScopeNamed},
	}))
	if err != nil {
		t.Fatalf("NewPolicy: %v", err)
	}

	if got := policy.Binding(model.Action{Name: "publish"}); got.Ability != "publish_all" || got.Scope != modelauthz.ScopeCollection {
		t.Errorf("publish binding = %+v, want publish_all/collection", got)
	}

	if got := policy.Binding(model.Action{Name: "echo"}); got.Ability != "reports.echo" || got.Scope != modelauthz.ScopeNamed {
		t.Errorf("echo binding = %+v, want reports.echo/named", got)
	}

	if got := policy.Binding(model.Action{Name: model.ActionShow}); got.Ability != auth.AbilityView || got.Scope != modelauthz.ScopeResource {
		t.Errorf("show binding = %+v, want view/resource", got)
	}
}

func TestAuthz_invalidConfigurationIsCanonical(t *testing.T) {
	authorizer, err := auth.NewAuthorizer()
	if err != nil {
		t.Fatalf("NewAuthorizer: %v", err)
	}

	if _, err := modelauthz.NewPolicy[Widget](nil); errors.CodeOf(err) != "model.authz.invalid_config" || errors.KindOf(err) != errors.KindInvalidArgument {
		t.Errorf("NewPolicy(nil) = %v/%v, want model.authz.invalid_config/invalid_argument", errors.CodeOf(err), errors.KindOf(err))
	}

	invalid := []modelauthz.PolicyOption{
		modelauthz.WithBindings(map[string]modelauthz.Binding{"": {Ability: "x", Scope: modelauthz.ScopeCollection}}),
		modelauthz.WithBindings(map[string]modelauthz.Binding{"publish": {Ability: "", Scope: modelauthz.ScopeCollection}}),
		modelauthz.WithBindings(map[string]modelauthz.Binding{"publish": {Ability: "publish", Scope: modelauthz.Scope("bogus")}}),
	}

	for i, opt := range invalid {
		if _, err := modelauthz.NewPolicy[Widget](authorizer, opt); errors.CodeOf(err) != "model.authz.invalid_config" {
			t.Errorf("invalid override %d error = %v (%v), want model.authz.invalid_config", i, err, errors.CodeOf(err))
		}
	}
}

//nolint:gocognit // flat subtest matrix covering collection allow/deny/tenant/default-deny/context behavior.
func TestAuthz_collectionAbilities(t *testing.T) {
	authorizer, err := auth.NewAuthorizer(
		auth.Collection[Widget](auth.CollectionAbilities[Widget]{
			auth.AbilityViewAny: auth.Authenticated(),
			auth.AbilityCreate: func(_ context.Context, principal auth.Principal) error {
				if !principal.HasAttribute("tenant") {
					return auth.Deny(auth.AbilityCreate, nil)
				}

				if tenant, _ := principal.Attribute("tenant"); tenant != "acme" {
					return errors.Forbidden("tenant.denied", "wrong tenant").With("secret", "hunter2")
				}

				return nil
			},
		}),
	)
	if err != nil {
		t.Fatalf("NewAuthorizer: %v", err)
	}

	policy, err := modelauthz.NewPolicy[Widget](authorizer)
	if err != nil {
		t.Fatalf("NewPolicy: %v", err)
	}

	base := context.Background()
	acme := auth.WithPrincipal(base, auth.NewUserPrincipal("u-1", nil, map[string]any{"tenant": "acme"}))
	other := auth.WithPrincipal(base, auth.NewUserPrincipal("u-2", nil, map[string]any{"tenant": "other"}))
	anonymous := auth.WithPrincipal(base, auth.Anonymous())

	t.Run("allows matching tenant create without resource", func(t *testing.T) {
		if err := policy.Authorize(acme, model.PolicyRequest{Model: "Widget", Action: model.ActionStore, Kind: model.ActionKindStore}); err != nil {
			t.Fatalf("store acme = %v, want nil", err)
		}
	})

	t.Run("denies mismatched tenant with canonical forbidden and safe attrs", func(t *testing.T) {
		err := policy.Authorize(other, model.PolicyRequest{Model: "Widget", Action: model.ActionStore, Kind: model.ActionKindStore})
		if errors.KindOf(err) != errors.KindForbidden || errors.CodeOf(err) != errors.CodeForbidden {
			t.Fatalf("store other = %v/%v, want forbidden", errors.CodeOf(err), errors.KindOf(err))
		}

		envelope := errors.EnvelopeOf(err)
		if envelope.Message != "forbidden" {
			t.Errorf("denial message = %q, want forbidden", envelope.Message)
		}

		if envelope.Attrs[auth.AttrAction] != auth.AbilityCreate {
			t.Errorf("denial attrs = %v, want action=%s", envelope.Attrs, auth.AbilityCreate)
		}

		if _, leaked := envelope.Attrs["secret"]; leaked {
			t.Errorf("policy internals leaked: %v", envelope.Attrs)
		}
	})

	t.Run("anonymous callers get unauthorized", func(t *testing.T) {
		err := policy.Authorize(anonymous, model.PolicyRequest{Model: "Widget", Action: model.ActionIndex, Kind: model.ActionKindIndex})
		if errors.KindOf(err) != errors.KindUnauthorized || errors.CodeOf(err) != errors.CodeUnauthorized {
			t.Fatalf("index anonymous = %v/%v, want unauthorized", errors.CodeOf(err), errors.KindOf(err))
		}
	})

	t.Run("missing ability default-denies authenticated and anonymous callers", func(t *testing.T) {
		empty, err := auth.NewAuthorizer()
		if err != nil {
			t.Fatalf("NewAuthorizer: %v", err)
		}

		strict, err := modelauthz.NewPolicy[Widget](empty)
		if err != nil {
			t.Fatalf("NewPolicy: %v", err)
		}

		denied := strict.Authorize(acme, model.PolicyRequest{Model: "Widget", Action: model.ActionStore, Kind: model.ActionKindStore})
		if errors.KindOf(denied) != errors.KindForbidden || errors.EnvelopeOf(denied).Attrs[auth.AttrAction] != auth.AbilityCreate {
			t.Fatalf("missing ability authenticated = %v attrs=%v, want forbidden/create", denied, errors.EnvelopeOf(denied).Attrs)
		}

		unauthorized := strict.Authorize(anonymous, model.PolicyRequest{Model: "Widget", Action: model.ActionStore, Kind: model.ActionKindStore})
		if errors.KindOf(unauthorized) != errors.KindUnauthorized {
			t.Fatalf("missing ability anonymous kind = %v, want unauthorized", errors.KindOf(unauthorized))
		}
	})

	t.Run("context authorizer takes precedence over configured authorizer", func(t *testing.T) {
		requestAuthorizer, err := auth.NewAuthorizer(
			auth.Collection[Widget](auth.CollectionAbilities[Widget]{
				auth.AbilityCreate: auth.Allow(),
			}),
		)
		if err != nil {
			t.Fatalf("NewAuthorizer: %v", err)
		}

		ctx := auth.WithAuthorizer(anonymous, requestAuthorizer)
		if err := policy.Authorize(ctx, model.PolicyRequest{Model: "Widget", Action: model.ActionStore, Kind: model.ActionKindStore}); err != nil {
			t.Fatalf("context authorizer create = %v, want nil", err)
		}
	})
}

//nolint:gocognit,funlen // flat subtest matrix covering resource default-deny, defer, and custom overrides.
func TestAuthz_resourceActionsNeverInvokeCallbacksOrFetch(t *testing.T) {
	var resourceCalls atomic.Int32

	authorizer, err := auth.NewAuthorizer(
		auth.Define("reports.echo", auth.Allow()),
		auth.Collection[Widget](auth.CollectionAbilities[Widget]{
			"echo": auth.AnyRole("admin"),
		}),
		auth.Resource[Widget](auth.ResourceAbilities[Widget]{
			auth.AbilityView: func(context.Context, auth.Principal, *Widget) error {
				resourceCalls.Add(1)

				return nil
			},
			auth.AbilityUpdate: func(context.Context, auth.Principal, *Widget) error {
				resourceCalls.Add(1)

				return nil
			},
			auth.AbilityDelete: func(context.Context, auth.Principal, *Widget) error {
				resourceCalls.Add(1)

				return nil
			},
			"publish": func(context.Context, auth.Principal, *Widget) error {
				resourceCalls.Add(1)

				return nil
			},
		}),
	)
	if err != nil {
		t.Fatalf("NewAuthorizer: %v", err)
	}

	policy, err := modelauthz.NewPolicy[Widget](authorizer, modelauthz.WithBindings(map[string]modelauthz.Binding{
		"echo": {Ability: "reports.echo", Scope: modelauthz.ScopeNamed},
	}))
	if err != nil {
		t.Fatalf("NewPolicy: %v", err)
	}

	base := context.Background()
	user := auth.WithPrincipal(base, auth.NewUserPrincipal("u-1", []string{"admin"}, nil))
	anonymous := auth.WithPrincipal(base, auth.Anonymous())

	t.Run("anonymous resource actions are unauthorized", func(t *testing.T) {
		for _, name := range []string{model.ActionShow, model.ActionUpdate, model.ActionDestroy, "publish"} {
			err := policy.Authorize(anonymous, model.PolicyRequest{Model: "Widget", Action: name, Kind: model.ActionKindCustom})
			if errors.KindOf(err) != errors.KindUnauthorized || errors.CodeOf(err) != errors.CodeUnauthorized {
				t.Errorf("%s anonymous = %v/%v, want unauthorized", name, errors.CodeOf(err), errors.KindOf(err))
			}
		}
	})

	t.Run("missing resource ability denies authenticated callers with safe metadata", func(t *testing.T) {
		err := policy.Authorize(user, model.PolicyRequest{Model: "Widget", Action: "reserve", Kind: model.ActionKindCustom})
		if errors.KindOf(err) != errors.KindForbidden || errors.CodeOf(err) != errors.CodeForbidden {
			t.Fatalf("missing resource ability = %v/%v, want forbidden", errors.CodeOf(err), errors.KindOf(err))
		}

		attrs := errors.EnvelopeOf(err).Attrs
		if attrs[auth.AttrAction] != "reserve" || attrs[auth.AttrResourceType] != "Widget" {
			t.Errorf("missing resource ability attrs = %v, want reserve/Widget", attrs)
		}
	})

	t.Run("defined resource abilities defer without callbacks", func(t *testing.T) {
		for _, name := range []string{model.ActionShow, model.ActionUpdate, model.ActionDestroy, "publish"} {
			if err := policy.Authorize(user, model.PolicyRequest{Model: "Widget", Action: name, Kind: model.ActionKindCustom}); err != nil {
				t.Errorf("%s defined resource ability = %v, want nil (deferred)", name, err)
			}
		}

		if calls := resourceCalls.Load(); calls != 0 {
			t.Errorf("resource callbacks invoked by policy = %d, want 0", calls)
		}
	})

	t.Run("custom collection override checks collection ability", func(t *testing.T) {
		collectionPolicy, err := modelauthz.NewPolicy[Widget](authorizer, modelauthz.WithBindings(map[string]modelauthz.Binding{
			"publish": {Ability: auth.AbilityCreate, Scope: modelauthz.ScopeCollection},
		}))
		if err != nil {
			t.Fatalf("NewPolicy: %v", err)
		}

		err = collectionPolicy.Authorize(user, model.PolicyRequest{Model: "Widget", Action: "publish", Kind: model.ActionKindCustom})
		if errors.KindOf(err) != errors.KindForbidden {
			t.Fatalf("custom collection override missing ability = %v, want forbidden", err)
		}

		allowAuthorizer, err := auth.NewAuthorizer(
			auth.Collection[Widget](auth.CollectionAbilities[Widget]{auth.AbilityCreate: auth.Allow()}),
		)
		if err != nil {
			t.Fatalf("NewAuthorizer: %v", err)
		}

		allowed, err := modelauthz.NewPolicy[Widget](allowAuthorizer, modelauthz.WithBindings(map[string]modelauthz.Binding{
			"publish": {Ability: auth.AbilityCreate, Scope: modelauthz.ScopeCollection},
		}))
		if err != nil {
			t.Fatalf("NewPolicy: %v", err)
		}

		if err := allowed.Authorize(anonymous, model.PolicyRequest{Model: "Widget", Action: "publish", Kind: model.ActionKindCustom}); err != nil {
			t.Fatalf("custom collection override allow = %v, want nil", err)
		}
	})

	t.Run("named override checks named ability", func(t *testing.T) {
		if err := policy.Authorize(anonymous, model.PolicyRequest{Model: "Widget", Action: "echo", Kind: model.ActionKindCustom}); err != nil {
			t.Fatalf("named echo allow = %v, want nil", err)
		}

		strict, err := auth.NewAuthorizer()
		if err != nil {
			t.Fatalf("NewAuthorizer: %v", err)
		}

		strictPolicy, err := modelauthz.NewPolicy[Widget](strict, modelauthz.WithBindings(map[string]modelauthz.Binding{
			"echo": {Ability: "reports.echo", Scope: modelauthz.ScopeNamed},
		}))
		if err != nil {
			t.Fatalf("NewPolicy: %v", err)
		}

		err = strictPolicy.Authorize(user, model.PolicyRequest{Model: "Widget", Action: "echo", Kind: model.ActionKindCustom})
		if errors.KindOf(err) != errors.KindForbidden || errors.EnvelopeOf(err).Attrs[auth.AttrAction] != "reports.echo" {
			t.Fatalf("missing named ability = %v attrs=%v, want forbidden/reports.echo", err, errors.EnvelopeOf(err).Attrs)
		}
	})
}

func TestAuthz_dispatcherPolicyDoesNotFetchOrDoubleCheckResources(t *testing.T) {
	repo := newWidgetRepo()
	repo.records["w1"] = Widget{ID: "w1", Name: "Sprocket", OwnerID: "u-1", Tenant: "acme"}

	var resourceCalls atomic.Int32

	authorizer, err := auth.NewAuthorizer(
		auth.Collection[Widget](auth.CollectionAbilities[Widget]{
			auth.AbilityCreate: auth.AnyRole("admin"),
		}),
		auth.Resource[Widget](auth.ResourceAbilities[Widget]{
			auth.AbilityView: func(context.Context, auth.Principal, *Widget) error { return nil },
			auth.AbilityUpdate: func(context.Context, auth.Principal, *Widget) error {
				resourceCalls.Add(1)

				return nil
			},
		}),
	)
	if err != nil {
		t.Fatalf("NewAuthorizer: %v", err)
	}

	policy, err := modelauthz.NewPolicy[Widget](authorizer)
	if err != nil {
		t.Fatalf("NewPolicy: %v", err)
	}

	catalog, err := model.NewCatalog(model.Define[Widget](
		model.WithRepository(repo),
		model.WithPolicy(policy),
	))
	if err != nil {
		t.Fatalf("NewCatalog: %v", err)
	}

	dispatcher, err := model.NewDispatcher(catalog)
	if err != nil {
		t.Fatalf("NewDispatcher: %v", err)
	}

	acme := auth.WithPrincipal(context.Background(), auth.NewUserPrincipal("u-1", []string{"admin"}, map[string]any{"tenant": "acme"}))

	if _, err := model.InvokeAs[Widget](acme, dispatcher, model.Invocation{
		Model:  "Widget",
		Action: model.ActionShow,
		Input:  "w1",
	}); err != nil {
		t.Fatalf("show allowed = %v", err)
	}

	if _, err := model.InvokeAs[Widget](acme, dispatcher, model.Invocation{
		Model:  "Widget",
		Action: model.ActionUpdate,
		Input:  Widget{ID: "w1", Name: "Updated", OwnerID: "u-1", Tenant: "acme"},
	}); err != nil {
		t.Fatalf("update allowed = %v", err)
	}

	_, get, _, _, _, _ := repo.counts()
	if get != 1 {
		t.Errorf("repo Get calls = %d, want 1 (dispatcher fetch only)", get)
	}

	if calls := resourceCalls.Load(); calls != 0 {
		t.Errorf("resource callbacks invoked by dispatcher = %d, want 0", calls)
	}

	repo.records["w2"] = Widget{ID: "w2", Name: "Sprocket"}
	_, err = dispatcher.Invoke(context.Background(), model.Invocation{
		Model:  "Widget",
		Action: model.ActionShow,
		Input:  "w2",
	})
	if errors.KindOf(err) != errors.KindUnauthorized {
		t.Fatalf("anonymous show kind = %v, want unauthorized", errors.KindOf(err))
	}

	_, get, _, _, _, _ = repo.counts()
	if get != 1 {
		t.Errorf("anonymous denial fetched repository: Get calls = %d, want 1", get)
	}

	_, err = dispatcher.Invoke(acme, model.Invocation{
		Model:  "Widget",
		Action: model.ActionDestroy,
		Input:  "w1",
	})
	if errors.KindOf(err) != errors.KindForbidden {
		t.Fatalf("missing destroy ability kind = %v, want forbidden", errors.KindOf(err))
	}

	_, get, _, _, _, _ = repo.counts()
	if get != 1 {
		t.Errorf("missing ability denial fetched repository: Get calls = %d, want 1", get)
	}
}

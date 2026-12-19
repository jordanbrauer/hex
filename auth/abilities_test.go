package auth_test

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/jordanbrauer/hex/auth"
	"github.com/jordanbrauer/hex/errors"
)

type Widget struct {
	ID      string
	OwnerID string
	Status  string
}

type Report struct {
	id string
}

func (r *Report) ID() string {
	return r.id
}

func collectionAuthorizer(t *testing.T) *auth.Authorizer {
	t.Helper()

	authorizer, err := auth.NewAuthorizer(
		auth.Collection[Widget](auth.CollectionAbilities[Widget]{
			auth.AbilityViewAny: auth.Allow(),
			auth.AbilityCreate:  auth.Authenticated(),
			"publish":           auth.AnyRole("admin", "editor"),
			"deleteAll":         auth.AllRoles("admin", "billing"),
			"tenantOnly":        auth.HasAttribute("tenant"),
			"euOnly":            auth.AttributeEquals("region", "eu"),
		}),
	)
	if err != nil {
		t.Fatalf("NewAuthorizer: %v", err)
	}

	return authorizer
}

//nolint:gocognit,funlen // flat subtest matrix asserting independent collection ability decisions.
func TestAbilities_collectionDefaultDenyAndHelpers(t *testing.T) {
	authorizer := collectionAuthorizer(t)
	base := auth.WithAuthorizer(context.Background(), authorizer)

	editor := auth.NewUserPrincipal("u-1", []string{"editor"}, map[string]any{"tenant": "acme", "region": "eu"})
	admin := auth.NewUserPrincipal("u-2", []string{"admin", "billing"}, map[string]any{"tenant": "acme", "region": "eu"})
	plain := auth.NewUserPrincipal("u-3", nil, nil)

	t.Run("anonymous principal is unauthorized for authenticated-only abilities", func(t *testing.T) {
		ctx := auth.WithPrincipal(base, auth.Anonymous())

		if err := auth.CheckCollection[Widget](ctx, auth.AbilityViewAny); err != nil {
			t.Fatalf("viewAny with Allow = %v, want nil", err)
		}

		if !auth.AllowsCollection[Widget](ctx, auth.AbilityViewAny) {
			t.Error("AllowsCollection(viewAny) = false, want true")
		}

		for _, action := range []string{auth.AbilityCreate, "publish", "missing"} {
			err := auth.CheckCollection[Widget](ctx, action)
			if errors.KindOf(err) != errors.KindUnauthorized || errors.CodeOf(err) != errors.CodeUnauthorized {
				t.Errorf("CheckCollection(%q) anonymous = %v/%v, want unauthorized", action, errors.KindOf(err), errors.CodeOf(err))
			}

			if auth.AllowsCollection[Widget](ctx, action) {
				t.Errorf("AllowsCollection(%q) anonymous = true, want false", action)
			}
		}
	})

	t.Run("missing principal is unauthorized by default", func(t *testing.T) {
		if err := auth.CheckCollection[Widget](base, auth.AbilityCreate); errors.KindOf(err) != errors.KindUnauthorized {
			t.Fatalf("CheckCollection without principal kind = %v, want unauthorized", errors.KindOf(err))
		}

		if err := auth.CheckCollection[Widget](base, "missing"); errors.KindOf(err) != errors.KindUnauthorized {
			t.Fatalf("CheckCollection missing without principal kind = %v, want unauthorized", errors.KindOf(err))
		}
	})

	t.Run("authenticated editor gets role and attribute abilities", func(t *testing.T) {
		ctx := auth.WithPrincipal(base, editor)

		if err := auth.CheckCollection[Widget](ctx, auth.AbilityCreate); err != nil {
			t.Fatalf("create = %v, want nil", err)
		}

		if err := auth.CheckCollection[Widget](ctx, "publish"); err != nil {
			t.Fatalf("publish = %v, want nil", err)
		}

		if err := auth.CheckCollection[Widget](ctx, "tenantOnly"); err != nil {
			t.Fatalf("tenantOnly = %v, want nil", err)
		}

		if err := auth.CheckCollection[Widget](ctx, "euOnly"); err != nil {
			t.Fatalf("euOnly = %v, want nil", err)
		}

		err := auth.CheckCollection[Widget](ctx, "deleteAll")
		if errors.KindOf(err) != errors.KindForbidden || errors.CodeOf(err) != errors.CodeForbidden {
			t.Fatalf("deleteAll = %v/%v, want forbidden", errors.KindOf(err), errors.CodeOf(err))
		}

		if attrs := errors.AttrsOf(err); attrs[auth.AttrAction] != "deleteAll" {
			t.Fatalf("deleteAll attrs = %v, want action deleteAll", attrs)
		}

		if auth.AllowsCollection[Widget](ctx, "deleteAll") {
			t.Error("AllowsCollection(deleteAll) = true, want false")
		}
	})

	t.Run("admin with all roles and attributes is allowed", func(t *testing.T) {
		ctx := auth.WithPrincipal(base, admin)

		for _, action := range []string{"publish", "deleteAll", "tenantOnly", "euOnly"} {
			if err := auth.CheckCollection[Widget](ctx, action); err != nil {
				t.Errorf("CheckCollection(%q) = %v, want nil", action, err)
			}
		}
	})

	t.Run("authenticated plain user is denied missing and claim abilities", func(t *testing.T) {
		ctx := auth.WithPrincipal(base, plain)

		for _, action := range []string{"publish", "deleteAll", "tenantOnly", "euOnly", "missing"} {
			err := auth.CheckCollection[Widget](ctx, action)
			if errors.KindOf(err) != errors.KindForbidden {
				t.Errorf("CheckCollection(%q) kind = %v, want forbidden", action, errors.KindOf(err))
			}

			attrs := errors.AttrsOf(err)
			if attrs[auth.AttrAction] != action {
				t.Errorf("CheckCollection(%q) action attr = %v", action, attrs[auth.AttrAction])
			}

			if _, hasType := attrs[auth.AttrResourceType]; hasType {
				t.Errorf("collection denial carried resource attrs: %v", attrs)
			}
		}
	})

	t.Run("unknown type and missing authorizer fail closed", func(t *testing.T) {
		ctx := auth.WithPrincipal(base, editor)

		if err := auth.CheckCollection[string](ctx, auth.AbilityViewAny); errors.KindOf(err) != errors.KindForbidden {
			t.Fatalf("unknown collection type kind = %v, want forbidden", errors.KindOf(err))
		}

		noAuthz := auth.WithPrincipal(context.Background(), editor)
		if err := auth.CheckCollection[Widget](noAuthz, auth.AbilityViewAny); errors.KindOf(err) != errors.KindForbidden {
			t.Fatalf("missing authorizer kind = %v, want forbidden", errors.KindOf(err))
		}
	})

	t.Run("empty AllRoles denies and role helper copies input", func(t *testing.T) {
		policies := []auth.PolicyFunc{
			auth.AllRoles(),
			auth.AnyRole(),
		}
		ctx := auth.WithPrincipal(base, admin)

		for i, policy := range policies {
			if err := policy(ctx, admin); errors.KindOf(err) != errors.KindForbidden {
				t.Errorf("empty role policy %d kind = %v, want forbidden", i, errors.KindOf(err))
			}
		}

		roles := []string{"admin"}
		anyAdmin := auth.AnyRole(roles...)
		roles[0] = "guest"

		if err := anyAdmin(ctx, admin); err != nil {
			t.Errorf("AnyRole did not copy roles input: %v", err)
		}
	})
}

//nolint:gocognit,funlen,maintidx // flat subtest matrix asserting resource ownership and callback guarantees.
func TestAbilities_resourceOwnershipAndNoNilCallbacks(t *testing.T) {
	var collectionCalls atomic.Int32

	var resourceCalls atomic.Int32

	authorizer, err := auth.NewAuthorizer(
		auth.Collection[Widget](auth.CollectionAbilities[Widget]{
			auth.AbilityCreate: func(context.Context, auth.Principal) error {
				collectionCalls.Add(1)

				return nil
			},
		}),
		auth.Resource[Widget](auth.ResourceAbilities[Widget]{
			auth.AbilityView: func(_ context.Context, p auth.Principal, w *Widget) error {
				resourceCalls.Add(1)

				// Mutating the callback's principal copy must not affect context.
				p.Roles = append(p.Roles, "mutated")

				if !p.IsAuthenticated() {
					return auth.ErrUnauthorized
				}

				return nil
			},
			auth.AbilityUpdate: func(_ context.Context, p auth.Principal, w *Widget) error {
				resourceCalls.Add(1)

				if w.OwnerID != p.ID {
					return auth.Deny(auth.AbilityUpdate, w)
				}

				return nil
			},
			"publish": func(_ context.Context, p auth.Principal, w *Widget) error {
				resourceCalls.Add(1)

				if w.OwnerID == p.ID || p.HasRole("admin") {
					return nil
				}

				return errors.Forbidden("widget.publish_denied", "policy detail should not leak").With("secret", "do-not-expose")
			},
			"public": func(context.Context, auth.Principal, *Widget) error {
				return nil
			},
		}),
	)
	if err != nil {
		t.Fatalf("NewAuthorizer: %v", err)
	}

	base := auth.WithAuthorizer(context.Background(), authorizer)
	owner := auth.NewUserPrincipal("u-1", []string{"member"}, nil)
	other := auth.NewUserPrincipal("u-2", []string{"admin"}, nil)
	widget := &Widget{ID: "w-1", OwnerID: "u-1", Status: "draft"}

	t.Run("collection callbacks receive no resource", func(t *testing.T) {
		ctx := auth.WithPrincipal(base, owner)
		if err := auth.CheckCollection[Widget](ctx, auth.AbilityCreate); err != nil {
			t.Fatalf("create = %v, want nil", err)
		}

		if collectionCalls.Load() != 1 {
			t.Fatalf("collection callback calls = %d, want 1", collectionCalls.Load())
		}
	})

	t.Run("owner is allowed and non-owner is forbidden with safe attrs", func(t *testing.T) {
		ownerCtx := auth.WithPrincipal(base, owner)
		if err := auth.Check(ownerCtx, auth.AbilityUpdate, widget); err != nil {
			t.Fatalf("owner update = %v, want nil", err)
		}

		if !auth.Allows(ownerCtx, auth.AbilityUpdate, widget) {
			t.Error("owner Allows(update) = false, want true")
		}

		otherCtx := auth.WithPrincipal(base, other)
		err := auth.Check(otherCtx, auth.AbilityUpdate, widget)
		if errors.KindOf(err) != errors.KindForbidden {
			t.Fatalf("non-owner update kind = %v, want forbidden", errors.KindOf(err))
		}

		attrs := errors.AttrsOf(err)
		if attrs[auth.AttrAction] != auth.AbilityUpdate || attrs[auth.AttrResourceType] != "Widget" || attrs[auth.AttrResourceID] != "w-1" {
			t.Fatalf("non-owner attrs = %v, want update/Widget/w-1", attrs)
		}
	})

	t.Run("Can mirrors Check decisions", func(t *testing.T) {
		ownerCtx := auth.WithPrincipal(base, owner)
		if err := auth.Can(ownerCtx, auth.AbilityUpdate, widget); err != nil {
			t.Fatalf("Can(owner update) = %v, want nil", err)
		}

		otherCtx := auth.WithPrincipal(base, other)
		if err := auth.Can(otherCtx, auth.AbilityUpdate, widget); errors.KindOf(err) != errors.KindForbidden {
			t.Fatalf("Can(non-owner update) kind = %v, want forbidden", errors.KindOf(err))
		}

		if err := auth.Can(auth.WithPrincipal(base, auth.Anonymous()), auth.AbilityView, widget); errors.KindOf(err) != errors.KindUnauthorized {
			t.Fatalf("Can(anonymous view) kind = %v, want unauthorized", errors.KindOf(err))
		}
	})

	t.Run("policy callback principal is an isolated copy", func(t *testing.T) {
		ctx := auth.WithPrincipal(base, owner)
		if err := auth.Check(ctx, auth.AbilityView, widget); err != nil {
			t.Fatalf("view = %v, want nil", err)
		}

		stored, _ := auth.PrincipalFrom(ctx)
		if stored.HasRole("mutated") {
			t.Fatalf("policy mutation leaked into context principal: %v", stored.Roles)
		}
	})

	t.Run("policy internals are canonicalized and never leak", func(t *testing.T) {
		user := auth.NewUserPrincipal("u-3", nil, nil)
		ctx := auth.WithPrincipal(base, user)

		err := auth.Check(ctx, "publish", widget)
		if errors.KindOf(err) != errors.KindForbidden || errors.CodeOf(err) != errors.CodeForbidden {
			t.Fatalf("publish denial = %v/%v, want canonical forbidden", errors.KindOf(err), errors.CodeOf(err))
		}

		envelope := errors.EnvelopeOf(err)
		if envelope.Message != "forbidden" {
			t.Fatalf("denial message = %q, want forbidden", envelope.Message)
		}

		if _, leaked := envelope.Attrs["secret"]; leaked {
			t.Fatalf("policy internals leaked in attrs: %v", envelope.Attrs)
		}

		if envelope.Attrs[auth.AttrAction] != "publish" {
			t.Fatalf("denial action attr = %v, want publish", envelope.Attrs[auth.AttrAction])
		}
	})

	t.Run("missing resource ability denies authenticated and anonymous callers", func(t *testing.T) {
		ownerCtx := auth.WithPrincipal(base, owner)
		err := auth.Check(ownerCtx, "missing", widget)
		if errors.KindOf(err) != errors.KindForbidden {
			t.Fatalf("missing ability kind = %v, want forbidden", errors.KindOf(err))
		}

		attrs := errors.AttrsOf(err)
		if attrs[auth.AttrAction] != "missing" || attrs[auth.AttrResourceType] != "Widget" || attrs[auth.AttrResourceID] != "w-1" {
			t.Fatalf("missing ability attrs = %v", attrs)
		}

		anonCtx := auth.WithPrincipal(base, auth.Anonymous())
		if err := auth.Check(anonCtx, "missing", widget); errors.KindOf(err) != errors.KindUnauthorized {
			t.Fatalf("missing ability anonymous kind = %v, want unauthorized", errors.KindOf(err))
		}
	})

	t.Run("nil resource never invokes callback", func(t *testing.T) {
		ctx := auth.WithPrincipal(base, owner)
		before := resourceCalls.Load()

		for name, check := range map[string]func() error{
			"Check": func() error { return auth.Check[Widget](ctx, auth.AbilityUpdate, nil) },
			"Can":   func() error { return auth.Can[Widget](ctx, auth.AbilityUpdate, nil) },
		} {
			err := check()
			if errors.CodeOf(err) != "auth.nil_resource" || errors.KindOf(err) != errors.KindInvalidArgument {
				t.Errorf("%s(nil resource) = %v/%v, want auth.nil_resource/invalid_argument", name, errors.CodeOf(err), errors.KindOf(err))
			}

			attrs := errors.AttrsOf(err)
			if attrs[auth.AttrAction] != auth.AbilityUpdate || attrs[auth.AttrResourceType] != "Widget" {
				t.Errorf("%s(nil resource) attrs = %v", name, attrs)
			}
		}

		if auth.Allows[Widget](ctx, auth.AbilityUpdate, nil) {
			t.Error("Allows(nil resource) = true, want false")
		}

		if resourceCalls.Load() != before {
			t.Fatalf("nil resource invoked callback: calls %d -> %d", before, resourceCalls.Load())
		}
	})

	t.Run("anonymous resource denial is unauthorized unless explicitly allowed", func(t *testing.T) {
		ctx := auth.WithPrincipal(base, auth.Anonymous())
		if err := auth.Check(ctx, auth.AbilityView, widget); errors.KindOf(err) != errors.KindUnauthorized {
			t.Fatalf("anonymous view kind = %v, want unauthorized", errors.KindOf(err))
		}

		if err := auth.Check(ctx, "public", widget); err != nil {
			t.Fatalf("anonymous explicitly allowed resource ability = %v, want nil", err)
		}
	})
}

//nolint:gocognit,funlen // flat subtest matrix asserting named ability allow/deny/error canonicalization.
func TestAbilities_namedAbilities(t *testing.T) {
	authorizer, err := auth.NewAuthorizer(
		auth.Define("reports.export", auth.AnyRole("admin")),
		auth.Define("reports.view", auth.Allow()),
		auth.Define("reports.custom", func(context.Context, auth.Principal) error {
			return errors.Forbidden("custom.secret", "internal policy reason").With("secret", "hidden")
		}),
		auth.Define("reports.unauthorized", func(context.Context, auth.Principal) error {
			return errors.Unauthorized("custom.auth", "step up required")
		}),
	)
	if err != nil {
		t.Fatalf("NewAuthorizer: %v", err)
	}

	base := auth.WithAuthorizer(context.Background(), authorizer)
	admin := auth.NewUserPrincipal("u-1", []string{"admin"}, nil)
	user := auth.NewUserPrincipal("u-2", []string{"viewer"}, nil)

	t.Run("admin role allows named ability", func(t *testing.T) {
		ctx := auth.WithPrincipal(base, admin)
		if err := auth.CheckNamed(ctx, "reports.export"); err != nil {
			t.Fatalf("CheckNamed = %v, want nil", err)
		}

		if !auth.AllowsNamed(ctx, "reports.export") {
			t.Error("AllowsNamed = false, want true")
		}
	})

	t.Run("authenticated user without role is forbidden", func(t *testing.T) {
		ctx := auth.WithPrincipal(base, user)
		err := auth.CheckNamed(ctx, "reports.export")
		if errors.KindOf(err) != errors.KindForbidden || errors.CodeOf(err) != errors.CodeForbidden {
			t.Fatalf("CheckNamed kind/code = %v/%v, want forbidden", errors.KindOf(err), errors.CodeOf(err))
		}

		if errors.AttrsOf(err)[auth.AttrAction] != "reports.export" {
			t.Fatalf("CheckNamed attrs = %v", errors.AttrsOf(err))
		}

		if auth.AllowsNamed(ctx, "reports.export") {
			t.Error("AllowsNamed = true, want false")
		}
	})

	t.Run("anonymous named checks distinguish require-auth and public", func(t *testing.T) {
		ctx := auth.WithPrincipal(base, auth.Anonymous())

		if err := auth.CheckNamed(ctx, "reports.export"); errors.KindOf(err) != errors.KindUnauthorized {
			t.Fatalf("anonymous export kind = %v, want unauthorized", errors.KindOf(err))
		}

		if err := auth.CheckNamed(ctx, "reports.view"); err != nil {
			t.Fatalf("anonymous public named ability = %v, want nil", err)
		}

		if err := auth.CheckNamed(ctx, "missing"); errors.KindOf(err) != errors.KindUnauthorized {
			t.Fatalf("anonymous missing named kind = %v, want unauthorized", errors.KindOf(err))
		}
	})

	t.Run("missing named ability denies authenticated callers", func(t *testing.T) {
		ctx := auth.WithPrincipal(base, admin)
		err := auth.CheckNamed(ctx, "missing")
		if errors.KindOf(err) != errors.KindForbidden {
			t.Fatalf("missing named kind = %v, want forbidden", errors.KindOf(err))
		}

		if errors.AttrsOf(err)[auth.AttrAction] != "missing" {
			t.Fatalf("missing named attrs = %v", errors.AttrsOf(err))
		}
	})

	t.Run("policy errors are canonicalized", func(t *testing.T) {
		ctx := auth.WithPrincipal(base, admin)

		denied := auth.CheckNamed(ctx, "reports.custom")
		if errors.CodeOf(denied) != errors.CodeForbidden || errors.KindOf(denied) != errors.KindForbidden {
			t.Fatalf("custom denial = %v/%v, want canonical forbidden", errors.CodeOf(denied), errors.KindOf(denied))
		}

		envelope := errors.EnvelopeOf(denied)
		if _, leaked := envelope.Attrs["secret"]; leaked {
			t.Fatalf("named policy attrs leaked: %v", envelope.Attrs)
		}

		if envelope.Message != "forbidden" {
			t.Fatalf("custom denial message = %q, want forbidden", envelope.Message)
		}

		unauthorized := auth.CheckNamed(ctx, "reports.unauthorized")
		if errors.CodeOf(unauthorized) != errors.CodeUnauthorized || errors.KindOf(unauthorized) != errors.KindUnauthorized {
			t.Fatalf("custom unauthorized = %v/%v, want canonical unauthorized", errors.CodeOf(unauthorized), errors.KindOf(unauthorized))
		}
	})

	t.Run("missing authorizer denies named abilities", func(t *testing.T) {
		ctx := auth.WithPrincipal(context.Background(), admin)
		if err := auth.CheckNamed(ctx, "reports.export"); errors.KindOf(err) != errors.KindForbidden {
			t.Fatalf("missing authorizer kind = %v, want forbidden", errors.KindOf(err))
		}
	})
}

func TestAbilities_authorizerOptionsAreValidatedAndImmutable(t *testing.T) {
	cases := []struct {
		name   string
		option auth.Option
	}{
		{"named empty action", auth.Define("", auth.Allow())},
		{"named nil policy", auth.Define("reports.export", nil)},
		{"collection empty action", auth.Collection[Widget](auth.CollectionAbilities[Widget]{"": auth.Allow()})},
		{"collection nil policy", auth.Collection[Widget](auth.CollectionAbilities[Widget]{"viewAny": nil})},
		{"resource empty action", auth.Resource[Widget](auth.ResourceAbilities[Widget]{"": func(context.Context, auth.Principal, *Widget) error { return nil }})},
		{"resource nil policy", auth.Resource[Widget](auth.ResourceAbilities[Widget]{"view": nil})},
		{"duplicate named", auth.Define("reports.export", auth.Allow())},
		{"duplicate collection", auth.Collection[Widget](auth.CollectionAbilities[Widget]{"viewAny": auth.Allow()})},
		{"duplicate resource", auth.Resource[Widget](auth.ResourceAbilities[Widget]{"view": func(context.Context, auth.Principal, *Widget) error { return nil }})},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			options := []auth.Option{tc.option}
			switch tc.name {
			case "duplicate named":
				options = append([]auth.Option{auth.Define("reports.export", auth.Allow())}, options...)
			case "duplicate collection":
				options = append([]auth.Option{auth.Collection[Widget](auth.CollectionAbilities[Widget]{"viewAny": auth.Allow()})}, options...)
			case "duplicate resource":
				options = append([]auth.Option{auth.Resource[Widget](auth.ResourceAbilities[Widget]{"view": func(context.Context, auth.Principal, *Widget) error { return nil }})}, options...)
			}

			_, err := auth.NewAuthorizer(options...)
			if errors.CodeOf(err) != "auth.invalid_policy" || errors.KindOf(err) != errors.KindInvalidArgument {
				t.Fatalf("NewAuthorizer error = %v/%v, want auth.invalid_policy/invalid_argument", errors.CodeOf(err), errors.KindOf(err))
			}
		})
	}

	collection := auth.CollectionAbilities[Widget]{
		auth.AbilityViewAny: auth.Allow(),
	}
	resource := auth.ResourceAbilities[Widget]{
		auth.AbilityView: func(context.Context, auth.Principal, *Widget) error { return nil },
	}

	authorizer, err := auth.NewAuthorizer(
		auth.Collection[Widget](collection),
		auth.Collection[Widget](auth.CollectionAbilities[Widget]{auth.AbilityCreate: auth.Allow()}),
		auth.Resource[Widget](resource),
		auth.Resource[Widget](auth.ResourceAbilities[Widget]{
			auth.AbilityUpdate: func(context.Context, auth.Principal, *Widget) error { return nil },
		}),
		auth.Define("reports.export", auth.Allow()),
	)
	if err != nil {
		t.Fatalf("NewAuthorizer merging options: %v", err)
	}

	// Mutating option input maps and reusing nil options must not affect the
	// constructed immutable authorizer.
	collection["deleteAll"] = auth.Allow()
	collection[auth.AbilityViewAny] = func(context.Context, auth.Principal) error {
		return auth.Deny("viewAny", nil)
	}
	resource[auth.AbilityDelete] = func(context.Context, auth.Principal, *Widget) error { return nil }
	delete(resource, auth.AbilityView)

	ctx := auth.WithPrincipal(auth.WithAuthorizer(context.Background(), authorizer), auth.NewUserPrincipal("u-1", nil, nil))

	if err := auth.CheckCollection[Widget](ctx, auth.AbilityViewAny); err != nil {
		t.Fatalf("viewAny changed after input mutation: %v", err)
	}

	if err := auth.CheckCollection[Widget](ctx, auth.AbilityCreate); err != nil {
		t.Fatalf("merged create ability missing: %v", err)
	}

	if err := auth.CheckCollection[Widget](ctx, "deleteAll"); errors.KindOf(err) != errors.KindForbidden {
		t.Fatalf("deleteAll leaked from mutated map: kind = %v", errors.KindOf(err))
	}

	widget := &Widget{ID: "w-1"}
	if err := auth.Check(ctx, auth.AbilityView, widget); err != nil {
		t.Fatalf("view disappeared after input map mutation: %v", err)
	}

	if err := auth.Check(ctx, auth.AbilityUpdate, widget); err != nil {
		t.Fatalf("merged update ability missing: %v", err)
	}

	if err := auth.Check(ctx, auth.AbilityDelete, widget); errors.KindOf(err) != errors.KindForbidden {
		t.Fatalf("delete leaked from mutated map: kind = %v", errors.KindOf(err))
	}

	if _, err := auth.NewAuthorizer(nil); err != nil {
		t.Fatalf("NewAuthorizer(nil option) = %v, want nil", err)
	}
}

func TestDeny_carriesOnlySafeCanonicalMetadata(t *testing.T) {
	widget := &Widget{ID: "w-1", OwnerID: "secret-owner", Status: "secret-status"}
	denied := auth.Deny(auth.AbilityUpdate, widget)

	if errors.CodeOf(denied) != errors.CodeForbidden || errors.KindOf(denied) != errors.KindForbidden {
		t.Fatalf("Deny code/kind = %v/%v, want forbidden", errors.CodeOf(denied), errors.KindOf(denied))
	}

	if !errors.Is(denied, auth.ErrForbidden) {
		t.Error("Deny is not errors.Is ErrForbidden")
	}

	if denied.Message() != "forbidden" {
		t.Errorf("Deny message = %q, want forbidden", denied.Message())
	}

	attrs := denied.Attrs()
	if attrs[auth.AttrAction] != auth.AbilityUpdate || attrs[auth.AttrResourceType] != "Widget" || attrs[auth.AttrResourceID] != "w-1" {
		t.Fatalf("Deny attrs = %v, want update/Widget/w-1", attrs)
	}

	if len(attrs) != 3 {
		t.Fatalf("Deny attrs = %v, want only safe metadata", attrs)
	}

	envelope := errors.EnvelopeOf(denied)
	if envelope.Attrs[auth.AttrAction] != auth.AbilityUpdate || envelope.Attrs[auth.AttrResourceType] != "Widget" || envelope.Attrs[auth.AttrResourceID] != "w-1" {
		t.Fatalf("Deny envelope attrs = %v", envelope.Attrs)
	}

	collectionDenied := auth.Deny(auth.AbilityViewAny, nil)
	collectionAttrs := errors.AttrsOf(collectionDenied)
	if len(collectionAttrs) != 1 || collectionAttrs[auth.AttrAction] != auth.AbilityViewAny {
		t.Fatalf("collection Deny attrs = %v, want only action", collectionAttrs)
	}

	typedNil := auth.Deny(auth.AbilityView, (*Widget)(nil))
	nilAttrs := errors.AttrsOf(typedNil)
	if nilAttrs[auth.AttrResourceType] != "Widget" {
		t.Fatalf("typed nil Deny attrs = %v, want resource_type Widget", nilAttrs)
	}

	if _, hasID := nilAttrs[auth.AttrResourceID]; hasID {
		t.Fatalf("typed nil Deny carried resource_id: %v", nilAttrs)
	}

	report := auth.Deny(auth.AbilityView, &Report{id: "r-9"})
	reportAttrs := errors.AttrsOf(report)
	if reportAttrs[auth.AttrResourceType] != "Report" || reportAttrs[auth.AttrResourceID] != "r-9" {
		t.Fatalf("method ID Deny attrs = %v, want Report/r-9", reportAttrs)
	}

	asString := auth.Deny("export", "report-7")
	stringAttrs := errors.AttrsOf(asString)
	if stringAttrs[auth.AttrResourceType] != "string" || stringAttrs[auth.AttrResourceID] != "report-7" {
		t.Fatalf("string Deny attrs = %v, want string/report-7", stringAttrs)
	}
}

func TestHelpers_unauthorizedForbiddenAndRequire(t *testing.T) {
	authorizer, err := auth.NewAuthorizer(
		auth.Collection[Widget](auth.CollectionAbilities[Widget]{
			auth.AbilityViewAny: auth.Authenticated(),
		}),
	)
	if err != nil {
		t.Fatalf("NewAuthorizer: %v", err)
	}

	base := auth.WithAuthorizer(context.Background(), authorizer)

	// Missing authentication is 401, distinct from authenticated denial (403).
	missing := auth.CheckCollection[Widget](base, auth.AbilityViewAny)
	if errors.KindOf(missing) != errors.KindUnauthorized || errors.CodeOf(missing) != errors.CodeUnauthorized {
		t.Fatalf("missing principal = %v/%v, want unauthorized", errors.CodeOf(missing), errors.KindOf(missing))
	}

	denied := auth.CheckCollection[Widget](base, "missing")
	if errors.KindOf(denied) != errors.KindUnauthorized {
		t.Fatalf("missing principal missing ability kind = %v, want unauthorized", errors.KindOf(denied))
	}

	anonymous := auth.CheckCollection[Widget](auth.WithPrincipal(base, auth.Anonymous()), auth.AbilityViewAny)
	if errors.KindOf(anonymous) != errors.KindUnauthorized {
		t.Fatalf("anonymous kind = %v, want unauthorized", errors.KindOf(anonymous))
	}

	authenticated := auth.WithPrincipal(base, auth.NewUserPrincipal("u-1", nil, nil))
	if err := auth.CheckCollection[Widget](authenticated, auth.AbilityViewAny); err != nil {
		t.Fatalf("authenticated CheckCollection = %v, want nil", err)
	}

	if err := auth.CheckCollection[Widget](authenticated, "missing"); errors.KindOf(err) != errors.KindForbidden {
		t.Fatalf("authenticated missing ability kind = %v, want forbidden", errors.KindOf(err))
	}

	// Require is the transport-free authentication check.
	for name, ctx := range map[string]context.Context{
		"missing":   context.Background(),
		"anonymous": auth.WithPrincipal(context.Background(), auth.Anonymous()),
		"zero kind": auth.WithPrincipal(context.Background(), auth.Principal{ID: "u-1"}),
		"no id":     auth.WithPrincipal(context.Background(), auth.Principal{Kind: auth.KindUser}),
	} {
		err := auth.Require(ctx)
		if errors.KindOf(err) != errors.KindUnauthorized || errors.CodeOf(err) != errors.CodeUnauthorized {
			t.Errorf("Require(%s) = %v/%v, want canonical unauthorized", name, errors.CodeOf(err), errors.KindOf(err))
		}
	}

	for name, principal := range map[string]auth.Principal{
		"user":    auth.NewUserPrincipal("u-1", nil, nil),
		"service": auth.NewServicePrincipal("svc-1", nil, nil),
		"system":  auth.System(),
	} {
		if err := auth.Require(auth.WithPrincipal(context.Background(), principal)); err != nil {
			t.Errorf("Require(%s) = %v, want nil", name, err)
		}
	}
}

//nolint:gocognit // concurrent worker orchestration asserts independent read paths under -race.
func TestAbilities_concurrentEvaluationIsSafe(t *testing.T) {
	authorizer, err := auth.NewAuthorizer(
		auth.Define("reports.export", auth.AnyRole("admin")),
		auth.Collection[Widget](auth.CollectionAbilities[Widget]{
			auth.AbilityViewAny: auth.Authenticated(),
		}),
		auth.Resource[Widget](auth.ResourceAbilities[Widget]{
			auth.AbilityUpdate: func(_ context.Context, p auth.Principal, w *Widget) error {
				if w.OwnerID != p.ID {
					return auth.Deny(auth.AbilityUpdate, w)
				}

				return nil
			},
		}),
	)
	if err != nil {
		t.Fatalf("NewAuthorizer: %v", err)
	}

	ctx := auth.WithAuthorizer(context.Background(), authorizer)
	ownerCtx := auth.WithPrincipal(ctx, auth.NewUserPrincipal("u-1", []string{"admin"}, map[string]any{"tenant": "acme"}))
	otherCtx := auth.WithPrincipal(ctx, auth.NewUserPrincipal("u-2", nil, nil))
	widget := &Widget{ID: "w-1", OwnerID: "u-1"}

	var wg sync.WaitGroup

	for range 24 {
		wg.Add(2)

		go func() {
			defer wg.Done()

			for range 100 {
				if err := auth.Check(ownerCtx, auth.AbilityUpdate, widget); err != nil {
					t.Errorf("owner update = %v, want nil", err)
				}

				if err := auth.CheckCollection[Widget](ownerCtx, auth.AbilityViewAny); err != nil {
					t.Errorf("viewAny = %v, want nil", err)
				}

				if err := auth.CheckNamed(ownerCtx, "reports.export"); err != nil {
					t.Errorf("export = %v, want nil", err)
				}

				denied := auth.Check(otherCtx, auth.AbilityUpdate, widget)
				envelope := errors.EnvelopeOf(denied)
				if envelope.Code != errors.CodeForbidden || envelope.Attrs[auth.AttrResourceID] != "w-1" {
					t.Errorf("concurrent denial envelope = %+v", envelope)
				}
			}
		}()

		go func() {
			defer wg.Done()

			for range 100 {
				principal, ok := auth.PrincipalFrom(ownerCtx)
				if !ok || !principal.HasRole("admin") {
					t.Errorf("PrincipalFrom race lost principal")
				}

				principal.Roles = append(principal.Roles, "local")
				if tenant, _ := principal.Attribute("tenant"); tenant != "acme" {
					t.Errorf("Attribute race returned %v", tenant)
				}
			}
		}()
	}

	wg.Wait()
}

func TestAbilities_hasAbilityIntrospection(t *testing.T) {
	authorizer, err := auth.NewAuthorizer(
		auth.Define("reports.export", auth.Allow()),
		auth.Collection[Widget](auth.CollectionAbilities[Widget]{
			auth.AbilityViewAny: auth.Allow(),
		}),
		auth.Resource[Widget](auth.ResourceAbilities[Widget]{
			auth.AbilityUpdate: func(context.Context, auth.Principal, *Widget) error { return nil },
		}),
	)
	if err != nil {
		t.Fatalf("NewAuthorizer: %v", err)
	}

	if !auth.HasCollectionAbility[Widget](authorizer, auth.AbilityViewAny) {
		t.Error("HasCollectionAbility(viewAny) = false, want true")
	}

	if auth.HasCollectionAbility[Widget](authorizer, auth.AbilityCreate) {
		t.Error("HasCollectionAbility(create) = true, want false")
	}

	if auth.HasCollectionAbility[Report](authorizer, auth.AbilityViewAny) {
		t.Error("HasCollectionAbility(Report viewAny) = true, want false")
	}

	if !auth.HasResourceAbility[Widget](authorizer, auth.AbilityUpdate) {
		t.Error("HasResourceAbility(update) = false, want true")
	}

	if auth.HasResourceAbility[Widget](authorizer, "publish") {
		t.Error("HasResourceAbility(publish) = true, want false")
	}

	if !auth.HasNamedAbility(authorizer, "reports.export") {
		t.Error("HasNamedAbility(reports.export) = false, want true")
	}

	if auth.HasNamedAbility(authorizer, "reports.missing") {
		t.Error("HasNamedAbility(reports.missing) = true, want false")
	}

	for name, check := range map[string]func() bool{
		"nil collection": func() bool { return auth.HasCollectionAbility[Widget](nil, auth.AbilityViewAny) },
		"nil resource":   func() bool { return auth.HasResourceAbility[Widget](nil, auth.AbilityUpdate) },
		"nil named":      func() bool { return auth.HasNamedAbility(nil, "reports.export") },
		"empty named":    func() bool { return auth.HasNamedAbility(authorizer, "") },
	} {
		if check() {
			t.Errorf("%s = true, want false", name)
		}
	}
}

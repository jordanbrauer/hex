package rbac_test

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"sync"
	"testing"

	hexauth "github.com/jordanbrauer/hex/auth"
	"github.com/jordanbrauer/hex/auth/rbac"
	hexerrors "github.com/jordanbrauer/hex/errors"
	"github.com/jordanbrauer/hex/policy"
)

//go:embed testdata/three_field_model.conf
var fixtures embed.FS

type widget struct {
	ID      string
	OwnerID string
}

func newService(t *testing.T) *rbac.Service {
	t.Helper()

	enforcer, err := rbac.NewEnforcer(policy.NewMemoryAdapter())
	if err != nil {
		t.Fatalf("NewEnforcer: %v", err)
	}

	service, err := rbac.New(enforcer)
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	return service
}

func TestService_roleCRUD(t *testing.T) {
	ctx := context.Background()
	service := newService(t)

	if err := service.AssignRole(ctx, "user:alice", "role:editor"); err != nil {
		t.Fatalf("AssignRole: %v", err)
	}

	if err := service.AssignRole(ctx, "user:alice", "role:editor"); err != nil {
		t.Fatalf("AssignRole duplicate: %v", err)
	}

	roles, err := service.Roles(ctx, "user:alice")
	if err != nil {
		t.Fatalf("Roles: %v", err)
	}

	if len(roles) != 1 || roles[0] != "role:editor" {
		t.Fatalf("Roles = %v, want [role:editor]", roles)
	}

	if err := service.RemoveRole(ctx, "user:alice", "role:editor"); err != nil {
		t.Fatalf("RemoveRole: %v", err)
	}

	if err := service.RemoveRole(ctx, "user:alice", "role:editor"); err != nil {
		t.Fatalf("RemoveRole absent: %v", err)
	}

	roles, err = service.Roles(ctx, "user:alice")
	if err != nil {
		t.Fatalf("Roles after remove: %v", err)
	}

	if len(roles) != 0 {
		t.Fatalf("Roles after remove = %v, want empty", roles)
	}
}

func TestService_permissionCRUD(t *testing.T) {
	ctx := context.Background()
	service := newService(t)

	if err := service.Grant(ctx, "role:editor", "widget", "publish", rbac.EffectAllow); err != nil {
		t.Fatalf("Grant: %v", err)
	}

	if err := service.Grant(ctx, "role:editor", "widget", "publish", rbac.EffectAllow); err != nil {
		t.Fatalf("Grant duplicate: %v", err)
	}

	if err := service.Grant(ctx, "role:editor", "widget", "publish", rbac.EffectDeny); err != nil {
		t.Fatalf("Grant deny: %v", err)
	}

	permissions, err := service.Permissions(ctx, "role:editor")
	if err != nil {
		t.Fatalf("Permissions: %v", err)
	}

	if len(permissions) != 2 ||
		permissions[0].Effect != rbac.EffectAllow ||
		permissions[1].Effect != rbac.EffectDeny {
		t.Fatalf("Permissions = %+v, want allow+deny", permissions)
	}

	if err := service.Revoke(ctx, "role:editor", "widget", "publish", rbac.EffectDeny); err != nil {
		t.Fatalf("Revoke deny: %v", err)
	}

	permissions, err = service.Permissions(ctx, "role:editor")
	if err != nil {
		t.Fatalf("Permissions after revoke deny: %v", err)
	}

	if len(permissions) != 1 || permissions[0].Effect != rbac.EffectAllow {
		t.Fatalf("Permissions after revoke deny = %+v, want only allow", permissions)
	}

	if err := service.Revoke(ctx, "role:editor", "widget", "publish"); err != nil {
		t.Fatalf("Revoke all effects: %v", err)
	}

	permissions, err = service.Permissions(ctx, "role:editor")
	if err != nil {
		t.Fatalf("Permissions after revoke all: %v", err)
	}

	if len(permissions) != 0 {
		t.Fatalf("Permissions after revoke all = %+v, want empty", permissions)
	}

	if err := service.Revoke(ctx, "role:editor", "widget", "publish"); err != nil {
		t.Fatalf("Revoke absent: %v", err)
	}
}

func TestService_validationReturnsCanonicalInvalidErrors(t *testing.T) {
	ctx := context.Background()
	service := newService(t)

	invalid := []struct {
		name string
		run  func() error
	}{
		{"assign empty subject", func() error { return service.AssignRole(ctx, "", "role:editor") }},
		{"assign empty role", func() error { return service.AssignRole(ctx, "user:alice", "") }},
		{"assign self", func() error { return service.AssignRole(ctx, "role:editor", "role:editor") }},
		{"assign wildcard role", func() error { return service.AssignRole(ctx, "user:alice", "*") }},
		{"assign comma role", func() error { return service.AssignRole(ctx, "user:alice", "role,editor") }},
		{"remove whitespace subject", func() error { return service.RemoveRole(ctx, " user ", "role:editor") }},
		{"grant bad effect", func() error { return service.Grant(ctx, "role:editor", "widget", "publish", "maybe") }},
		{"grant empty resource", func() error { return service.Grant(ctx, "role:editor", "", "publish", rbac.EffectAllow) }},
		{"grant partial wildcard", func() error { return service.Grant(ctx, "role:editor", "wid*", "publish", rbac.EffectAllow) }},
		{"revoke multiple effects", func() error {
			return service.Revoke(ctx, "role:editor", "widget", "publish", rbac.EffectAllow, rbac.EffectDeny)
		}},
		{"revoke bad effect", func() error {
			return service.Revoke(ctx, "role:editor", "widget", "publish", "maybe")
		}},
		{"roles empty subject", func() error { _, err := service.Roles(ctx, ""); return err }},
		{"permissions empty subject", func() error { _, err := service.Permissions(ctx, ""); return err }},
		{"allows empty resource", func() error {
			_, err := service.Allows(ctx, hexauth.NewUserPrincipal("user:alice", nil, nil), "", "publish")
			return err
		}},
	}

	for _, tc := range invalid {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.run()
			if !errors.Is(err, rbac.ErrInvalid) {
				t.Fatalf("error = %v, want ErrInvalid", err)
			}

			if hexerrors.KindOf(err) != hexerrors.KindInvalidArgument {
				t.Fatalf("kind = %q, want invalid_argument", hexerrors.KindOf(err))
			}

			if hexerrors.CodeOf(err) != "auth.rbac.invalid_request" {
				t.Fatalf("code = %q, want auth.rbac.invalid_request", hexerrors.CodeOf(err))
			}
		})
	}

	if _, err := rbac.New(nil); !errors.Is(err, rbac.ErrInvalid) {
		t.Fatalf("New(nil) = %v, want ErrInvalid", err)
	}

	if _, err := rbac.NewEnforcer(nil); !errors.Is(err, rbac.ErrInvalid) {
		t.Fatalf("NewEnforcer(nil) = %v, want ErrInvalid", err)
	}

	if _, err := rbac.NewEnricher(nil); !errors.Is(err, rbac.ErrInvalid) {
		t.Fatalf("NewEnricher(nil) = %v, want ErrInvalid", err)
	}

	unsupported, err := policy.NewFromFS(fixtures, "testdata/three_field_model.conf", policy.NewMemoryAdapter())
	if err != nil {
		t.Fatalf("build unsupported model: %v", err)
	}

	if _, err := rbac.New(unsupported); !errors.Is(err, rbac.ErrInvalid) {
		t.Fatalf("New(three-field model) = %v, want ErrInvalid", err)
	}

	var nilService *rbac.Service
	if err := nilService.AssignRole(ctx, "user:alice", "role:editor"); !errors.Is(err, rbac.ErrInvalid) {
		t.Fatalf("nil service AssignRole = %v, want ErrInvalid", err)
	}
}

func TestService_roleHierarchy(t *testing.T) {
	ctx := context.Background()
	service := newService(t)
	alice := hexauth.NewUserPrincipal("user:alice", nil, nil)

	if err := service.AssignRole(ctx, "role:admin", "role:editor"); err != nil {
		t.Fatalf("AssignRole hierarchy: %v", err)
	}

	if err := service.AssignRole(ctx, "user:alice", "role:admin"); err != nil {
		t.Fatalf("AssignRole alice: %v", err)
	}

	if err := service.AssignRole(ctx, "role:editor", "role:admin"); !errors.Is(err, rbac.ErrInvalid) {
		t.Fatalf("AssignRole cycle = %v, want ErrInvalid", err)
	}

	roles, err := service.Roles(ctx, "user:alice")
	if err != nil {
		t.Fatalf("Roles: %v", err)
	}

	if len(roles) != 2 || roles[0] != "role:admin" || roles[1] != "role:editor" {
		t.Fatalf("Roles = %v, want [role:admin role:editor]", roles)
	}

	if err := service.Grant(ctx, "role:editor", "widget", "list", rbac.EffectAllow); err != nil {
		t.Fatalf("Grant list: %v", err)
	}

	if allowed, err := service.Allows(ctx, alice, "widget", "list"); err != nil || !allowed {
		t.Fatalf("hierarchy Allows list = %v, %v; want true, nil", allowed, err)
	}

	permissions, err := service.Permissions(ctx, "user:alice")
	if err != nil {
		t.Fatalf("Permissions alice: %v", err)
	}

	want := rbac.Permission{Resource: "widget", Action: "list", Effect: rbac.EffectAllow}
	if len(permissions) != 1 || permissions[0] != want {
		t.Fatalf("Permissions alice = %+v, want %+v", permissions, want)
	}

	if err := service.RemoveRole(ctx, "user:alice", "role:admin"); err != nil {
		t.Fatalf("RemoveRole admin: %v", err)
	}

	if allowed, err := service.Allows(ctx, alice, "widget", "list"); err != nil || allowed {
		t.Fatalf("after role removal Allows = %v, %v; want false, nil", allowed, err)
	}
}

func TestService_wildcardsAndEffects(t *testing.T) {
	ctx := context.Background()
	service := newService(t)
	alice := hexauth.NewUserPrincipal("user:alice", nil, nil)

	if allowed, err := service.Allows(ctx, alice, "widget", "list"); err != nil || allowed {
		t.Fatalf("default Allows = %v, %v; want false, nil", allowed, err)
	}

	if err := service.AssignRole(ctx, "user:alice", "role:editor"); err != nil {
		t.Fatalf("AssignRole: %v", err)
	}

	if err := service.Grant(ctx, "role:editor", "widget", "*", rbac.EffectAllow); err != nil {
		t.Fatalf("Grant action wildcard: %v", err)
	}

	if allowed, err := service.Allows(ctx, alice, "widget", "publish"); err != nil || !allowed {
		t.Fatalf("action wildcard Allows publish = %v, %v; want true, nil", allowed, err)
	}

	if err := service.Grant(ctx, "role:editor", "*", "list", rbac.EffectAllow); err != nil {
		t.Fatalf("Grant resource wildcard: %v", err)
	}

	if allowed, err := service.Allows(ctx, alice, "gadget", "list"); err != nil || !allowed {
		t.Fatalf("resource wildcard Allows = %v, %v; want true, nil", allowed, err)
	}

	if err := service.Grant(ctx, "role:editor", "widget", "publish", rbac.EffectDeny); err != nil {
		t.Fatalf("Grant deny: %v", err)
	}

	if allowed, err := service.Allows(ctx, alice, "widget", "publish"); err != nil || allowed {
		t.Fatalf("deny overrides allow = %v, %v; want false, nil", allowed, err)
	}

	if allowed, err := service.Allows(ctx, alice, "widget", "list"); err != nil || !allowed {
		t.Fatalf("deny only affects matching action = %v, %v; want true, nil", allowed, err)
	}

	if err := service.Revoke(ctx, "role:editor", "widget", "publish", rbac.EffectDeny); err != nil {
		t.Fatalf("Revoke deny: %v", err)
	}

	if allowed, err := service.Allows(ctx, alice, "widget", "publish"); err != nil || !allowed {
		t.Fatalf("after deny revoke Allows = %v, %v; want true, nil", allowed, err)
	}
}

func TestService_authorizeCanonicalErrorsAndSafeAttributes(t *testing.T) {
	ctx := context.Background()
	service := newService(t)
	alice := hexauth.NewUserPrincipal("user:alice", nil, nil)

	if err := service.Authorize(ctx, hexauth.Anonymous(), "widget", "publish"); !errors.Is(err, hexauth.ErrUnauthorized) {
		t.Fatalf("Authorize anonymous = %v, want unauthorized", err)
	}

	err := service.Authorize(ctx, alice, "widget", "publish")
	if !errors.Is(err, hexauth.ErrForbidden) {
		t.Fatalf("Authorize denied = %v, want forbidden", err)
	}

	if hexerrors.KindOf(err) != hexerrors.KindForbidden {
		t.Fatalf("denied kind = %q, want forbidden", hexerrors.KindOf(err))
	}

	if hexerrors.CodeOf(err) != hexerrors.CodeForbidden {
		t.Fatalf("denied code = %q, want forbidden", hexerrors.CodeOf(err))
	}

	attrs := hexerrors.AttrsOf(err)
	if len(attrs) != 2 || attrs["action"] != "publish" || attrs[rbac.AttrResource] != "widget" {
		t.Fatalf("denied attrs = %v, want action+resource only", attrs)
	}

	for _, leaked := range []string{"role", "subject", "effect"} {
		if _, ok := attrs[leaked]; ok {
			t.Fatalf("denied attrs leaked %s", leaked)
		}
	}

	if err := service.AssignRole(ctx, "user:alice", "role:editor"); err != nil {
		t.Fatalf("AssignRole: %v", err)
	}

	if err := service.Grant(ctx, "role:editor", "widget", "publish", rbac.EffectAllow); err != nil {
		t.Fatalf("Grant: %v", err)
	}

	if err := service.Authorize(ctx, alice, "widget", "publish"); err != nil {
		t.Fatalf("Authorize granted = %v, want nil", err)
	}
}

func TestEnricher_populatesAuthoritativeRBACRoles(t *testing.T) {
	ctx := context.Background()
	service := newService(t)

	enricher, err := rbac.NewEnricher(service)
	if err != nil {
		t.Fatalf("NewEnricher: %v", err)
	}

	if err := service.AssignRole(ctx, "role:admin", "role:editor"); err != nil {
		t.Fatalf("AssignRole hierarchy: %v", err)
	}

	if err := service.AssignRole(ctx, "user:alice", "role:admin"); err != nil {
		t.Fatalf("AssignRole alice: %v", err)
	}

	principal := hexauth.NewUserPrincipal("user:alice", []string{"stale-claim"}, map[string]any{"tenant": "acme"})

	enriched, err := enricher.Enrich(ctx, principal)
	if err != nil {
		t.Fatalf("Enrich: %v", err)
	}

	if len(enriched.Roles) != 2 || enriched.Roles[0] != "role:admin" || enriched.Roles[1] != "role:editor" {
		t.Fatalf("enriched Roles = %v, want RBAC roles [role:admin role:editor]", enriched.Roles)
	}

	if enriched.HasRole("stale-claim") {
		t.Fatal("enriched principal retained stale claim; RBAC must be the single role source")
	}

	if enriched.ID != "user:alice" || enriched.Kind != hexauth.KindUser {
		t.Fatalf("enriched identity = %+v, want preserved id/kind", enriched)
	}

	if value, ok := enriched.Attribute("tenant"); !ok || value != "acme" {
		t.Fatalf("enriched attrs = %v, want tenant preserved", enriched.Attributes)
	}

	if principal.Roles[0] != "stale-claim" {
		t.Fatal("Enrich mutated caller principal")
	}

	anonymous, err := enricher.Enrich(ctx, hexauth.NewPrincipal("", hexauth.KindAnonymous, []string{"stale"}, nil))
	if err != nil {
		t.Fatalf("Enrich anonymous: %v", err)
	}

	if len(anonymous.Roles) != 0 {
		t.Fatalf("anonymous Roles = %v, want none", anonymous.Roles)
	}

	// Non-RBAC apps keep custom claims in Principal.Roles untouched; enricher
	// is the explicit opt-in single-role-source path.
	custom := hexauth.NewUserPrincipal("user:bob", []string{"custom"}, nil)
	if !custom.HasRole("custom") {
		t.Fatal("custom claim path lost roles")
	}
}

func newOptionAAuthorizer(t *testing.T) (*rbac.Service, *hexauth.Authorizer) {
	t.Helper()

	ctx := context.Background()
	service := newService(t)

	authorizer, err := hexauth.NewAuthorizer(
		hexauth.Collection[widget](hexauth.CollectionAbilities[widget]{
			"viewAny":             rbac.Collection("widget", "list"),
			hexauth.AbilityCreate: rbac.Allow("widget", "create"),
		}),
		hexauth.Resource[widget](hexauth.ResourceAbilities[widget]{
			hexauth.AbilityUpdate: func(ctx context.Context, principal hexauth.Principal, w *widget) error {
				if w.OwnerID != principal.ID {
					return hexauth.Deny(hexauth.AbilityUpdate, w)
				}

				return rbac.Resource[widget]("widget", "update")(ctx, principal, w)
			},
		}),
		hexauth.Define("reports.export", rbac.Named("reports", "export")),
	)
	if err != nil {
		t.Fatalf("NewAuthorizer: %v", err)
	}

	for _, user := range []string{"user:alice", "user:bob"} {
		if err := service.AssignRole(ctx, user, "role:editor"); err != nil {
			t.Fatalf("AssignRole %s: %v", user, err)
		}
	}

	for _, permission := range [][2]string{
		{"widget", "list"},
		{"widget", "create"},
		{"widget", "update"},
		{"reports", "export"},
	} {
		if err := service.Grant(ctx, "role:editor", permission[0], permission[1], rbac.EffectAllow); err != nil {
			t.Fatalf("Grant %v: %v", permission, err)
		}
	}

	return service, authorizer
}

func TestAuthorizer_helpersIntegrateWithOptionA(t *testing.T) {
	ctx := context.Background()
	service, authorizer := newOptionAAuthorizer(t)

	alice := hexauth.NewUserPrincipal("user:alice", nil, nil)
	bob := hexauth.NewUserPrincipal("user:bob", nil, nil)
	aliceWidget := &widget{ID: "w1", OwnerID: "user:alice"}

	aliceCtx := rbac.WithService(hexauth.WithAuthorizer(hexauth.WithPrincipal(ctx, alice), authorizer), service)
	bobCtx := rbac.WithService(hexauth.WithAuthorizer(hexauth.WithPrincipal(ctx, bob), authorizer), service)

	if !hexauth.AllowsCollection[widget](aliceCtx, "viewAny") {
		t.Fatal("collection ability with RBAC grant denied")
	}

	if err := hexauth.CheckNamed(aliceCtx, "reports.export"); err != nil {
		t.Fatalf("named ability with RBAC grant: %v", err)
	}

	if !hexauth.Allows[widget](aliceCtx, hexauth.AbilityUpdate, aliceWidget) {
		t.Fatal("owner resource ability with RBAC grant denied")
	}

	// Ownership stays typed Go: RBAC grant alone never allows another owner's resource.
	if err := hexauth.Check(bobCtx, hexauth.AbilityUpdate, aliceWidget); !errors.Is(err, hexauth.ErrForbidden) {
		t.Fatalf("non-owner update = %v, want forbidden", err)
	}

	if !hexauth.Allows[widget](bobCtx, hexauth.AbilityUpdate, &widget{ID: "w2", OwnerID: "user:bob"}) {
		t.Fatal("owner resource ability for bob denied")
	}

	// Missing ability still denies even when RBAC would grant a wildcard or has no ability.
	if err := hexauth.CheckCollection[widget](aliceCtx, "missing"); !errors.Is(err, hexauth.ErrForbidden) {
		t.Fatalf("missing ability = %v, want forbidden", err)
	}

	// RBAC never replaces/bypasses auth.Authorizer: no Authorizer means deny even with a service grant.
	noAuthzCtx := rbac.WithService(hexauth.WithPrincipal(ctx, alice), service)
	if err := hexauth.CheckCollection[widget](noAuthzCtx, "viewAny"); !errors.Is(err, hexauth.ErrForbidden) {
		t.Fatalf("missing Authorizer = %v, want forbidden", err)
	}

	// Missing Service fails closed inside abilities even when an Authorizer is installed.
	noServiceCtx := hexauth.WithAuthorizer(hexauth.WithPrincipal(ctx, alice), authorizer)
	if err := hexauth.CheckCollection[widget](noServiceCtx, "viewAny"); !errors.Is(err, hexauth.ErrForbidden) {
		t.Fatalf("missing Service = %v, want forbidden", err)
	}

	if err := rbac.Authorize(noServiceCtx, alice, "widget", "list"); !errors.Is(err, hexauth.ErrForbidden) {
		t.Fatalf("Authorize missing Service = %v, want forbidden", err)
	}

	if err := rbac.Require(noServiceCtx, alice, "widget", "list"); !errors.Is(err, hexauth.ErrForbidden) {
		t.Fatalf("Require missing Service = %v, want forbidden", err)
	}

	// Anonymous callers get canonical unauthorized through helpers.
	anonCtx := rbac.WithService(hexauth.WithAuthorizer(hexauth.WithPrincipal(ctx, hexauth.Anonymous()), authorizer), service)
	if err := hexauth.CheckCollection[widget](anonCtx, "viewAny"); !errors.Is(err, hexauth.ErrUnauthorized) {
		t.Fatalf("anonymous collection = %v, want unauthorized", err)
	}
}

func TestAuthorizer_deniedPermissionUsesCanonicalForbiddenWithSafeAttrs(t *testing.T) {
	ctx := context.Background()
	service, authorizer := newOptionAAuthorizer(t)

	if err := service.Revoke(ctx, "role:editor", "widget", "list"); err != nil {
		t.Fatalf("Revoke list: %v", err)
	}

	alice := hexauth.NewUserPrincipal("user:alice", nil, nil)
	aliceCtx := rbac.WithService(hexauth.WithAuthorizer(hexauth.WithPrincipal(ctx, alice), authorizer), service)

	err := hexauth.CheckCollection[widget](aliceCtx, "viewAny")
	if !errors.Is(err, hexauth.ErrForbidden) {
		t.Fatalf("denied collection = %v, want forbidden", err)
	}

	attrs := hexerrors.AttrsOf(err)
	if attrs["action"] != "viewAny" {
		t.Fatalf("denied ability attrs = %v, want action=viewAny", attrs)
	}

	if _, leaked := attrs["role"]; leaked {
		t.Fatal("denied ability attrs leaked role")
	}
}

func concurrentWorker(ctx context.Context, service *rbac.Service, shared hexauth.Principal) error {
	subject := "user:worker"
	role := "role:worker"

	if err := service.AssignRole(ctx, subject, role); err != nil {
		return err
	}

	if err := service.Grant(ctx, role, "widget", "publish", rbac.EffectAllow); err != nil {
		return err
	}

	allowed, err := service.Allows(ctx, shared, "widget", "list")
	if err != nil {
		return err
	}

	if !allowed {
		return fmt.Errorf("shared principal denied")
	}

	if _, err := service.Roles(ctx, subject); err != nil {
		return err
	}

	if _, err := service.Permissions(ctx, role); err != nil {
		return err
	}

	if err := service.Revoke(ctx, role, "widget", "publish"); err != nil {
		return err
	}

	return service.RemoveRole(ctx, subject, role)
}

func TestService_concurrentMutationsAndReadsAreSafe(t *testing.T) {
	ctx := context.Background()
	service := newService(t)

	if err := service.AssignRole(ctx, "user:shared", "role:shared"); err != nil {
		t.Fatalf("AssignRole shared: %v", err)
	}

	if err := service.Grant(ctx, "role:shared", "widget", "list", rbac.EffectAllow); err != nil {
		t.Fatalf("Grant shared: %v", err)
	}

	shared := hexauth.NewUserPrincipal("user:shared", nil, nil)

	var wg sync.WaitGroup

	errs := make(chan error, 12)

	for i := 0; i < 12; i++ {
		wg.Add(1)

		go func() {
			defer wg.Done()

			if err := concurrentWorker(ctx, service, shared); err != nil {
				errs <- err
			}
		}()
	}

	wg.Wait()
	close(errs)

	for err := range errs {
		t.Fatalf("concurrent operation: %v", err)
	}

	roles, err := service.Roles(ctx, "user:worker")
	if err != nil {
		t.Fatalf("Roles worker: %v", err)
	}

	if len(roles) != 0 {
		t.Fatalf("worker roles after cleanup = %v, want empty", roles)
	}

	permissions, err := service.Permissions(ctx, "role:worker")
	if err != nil {
		t.Fatalf("Permissions worker role: %v", err)
	}

	if len(permissions) != 0 {
		t.Fatalf("worker permissions after cleanup = %+v, want empty", permissions)
	}

	if allowed, err := service.Allows(ctx, shared, "widget", "list"); err != nil || !allowed {
		t.Fatalf("shared Allows after concurrent work = %v, %v; want true, nil", allowed, err)
	}
}

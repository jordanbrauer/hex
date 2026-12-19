package auth_test

import (
	"context"
	"testing"

	"github.com/jordanbrauer/hex/auth"
)

func TestContext_principalRoundTripAndIsolation(t *testing.T) {
	base := context.Background()

	if _, ok := auth.PrincipalFrom(base); ok {
		t.Fatal("PrincipalFrom(background) = present, want absent")
	}

	p := auth.NewUserPrincipal("u-1", []string{"admin"}, map[string]any{"tenant": "acme"})
	ctx := auth.WithPrincipal(base, p)

	// Mutating the caller's principal after WithPrincipal must not affect ctx.
	p.Roles[0] = "mutated"
	p.Attributes["tenant"] = "mutated"

	got, ok := auth.PrincipalFrom(ctx)
	if !ok || got.ID != "u-1" || got.Kind != auth.KindUser {
		t.Fatalf("PrincipalFrom = %+v/%v, want user u-1/true", got, ok)
	}

	if !got.HasRole("admin") {
		t.Fatalf("stored roles mutated: %v", got.Roles)
	}

	tenant, _ := got.Attribute("tenant")
	if tenant != "acme" {
		t.Fatalf("stored tenant = %v, want acme", tenant)
	}

	// Mutating the returned copy must not affect future reads.
	got.Roles[0] = "evil"
	got.Attributes["tenant"] = "evil"

	again, _ := auth.PrincipalFrom(ctx)
	if !again.HasRole("admin") {
		t.Fatalf("PrincipalFrom returned shared roles: %v", again.Roles)
	}

	tenant, _ = again.Attribute("tenant")
	if tenant != "acme" {
		t.Fatalf("PrincipalFrom returned shared attrs: %v", tenant)
	}

	if _, ok := auth.PrincipalFrom(base); ok {
		t.Fatal("parent context observed child principal")
	}

	sibling := auth.WithPrincipal(base, auth.System())
	siblingPrincipal, _ := auth.PrincipalFrom(sibling)
	if !siblingPrincipal.IsSystem() {
		t.Fatalf("sibling principal = %+v, want system", siblingPrincipal)
	}

	anonymousCtx := auth.WithPrincipal(base, auth.Anonymous())
	anonymous, ok := auth.PrincipalFrom(anonymousCtx)
	if !ok || !anonymous.IsAnonymous() || anonymous.IsAuthenticated() {
		t.Fatalf("anonymous PrincipalFrom = %+v/%v, want anonymous/true/unauthenticated", anonymous, ok)
	}
}

func TestContext_userTypedRetrievalAndIsolation(t *testing.T) {
	type user struct {
		ID string
	}

	type otherUser struct {
		ID string
	}

	base := context.Background()
	loaded := &user{ID: "u-1"}

	if _, ok := auth.User[user](base); ok {
		t.Fatal("User on background = present, want absent")
	}

	ctx := auth.WithUser(base, loaded)

	got, ok := auth.User[user](ctx)
	if !ok || got != loaded || got.ID != "u-1" {
		t.Fatalf("User[user] = %v/%v, want loaded/true", got, ok)
	}

	if _, ok := auth.User[otherUser](ctx); ok {
		t.Fatal("User[otherUser] returned a user of a different type")
	}

	if _, ok := auth.User[user](base); ok {
		t.Fatal("parent context observed child user")
	}

	sibling := auth.WithUser(base, &otherUser{ID: "o-1"})
	if _, ok := auth.User[user](sibling); ok {
		t.Fatal("sibling context leaked user of another type")
	}

	cleared := auth.WithUser(ctx, (*user)(nil))
	if _, ok := auth.User[user](cleared); ok {
		t.Fatal("WithUser(nil) did not clear the typed user")
	}

	// Principal-only contexts (system/anonymous) carry no application user.
	systemCtx := auth.WithPrincipal(base, auth.System())
	if _, ok := auth.User[user](systemCtx); ok {
		t.Fatal("system principal context unexpectedly carried an app user")
	}

	anonymousCtx := auth.WithPrincipal(base, auth.Anonymous())
	if _, ok := auth.User[user](anonymousCtx); ok {
		t.Fatal("anonymous principal context unexpectedly carried an app user")
	}

	// Principal and user layers are independent and can coexist.
	combined := auth.WithUser(auth.WithPrincipal(base, auth.System()), &user{ID: "u-2"})
	principal, ok := auth.PrincipalFrom(combined)
	if !ok || !principal.IsSystem() {
		t.Fatalf("combined principal = %+v/%v, want system/true", principal, ok)
	}

	combinedUser, ok := auth.User[user](combined)
	if !ok || combinedUser.ID != "u-2" {
		t.Fatalf("combined user = %v/%v, want u-2/true", combinedUser, ok)
	}
}

func TestContext_authorizerRoundTrip(t *testing.T) {
	base := context.Background()

	if _, ok := auth.AuthorizerFrom(base); ok {
		t.Fatal("AuthorizerFrom(background) = present, want absent")
	}

	authorizer, err := auth.NewAuthorizer()
	if err != nil {
		t.Fatalf("NewAuthorizer: %v", err)
	}

	ctx := auth.WithAuthorizer(base, authorizer)

	got, ok := auth.AuthorizerFrom(ctx)
	if !ok || got != authorizer {
		t.Fatalf("AuthorizerFrom = %p/%v, want %p/true", got, ok, authorizer)
	}

	if _, ok := auth.AuthorizerFrom(base); ok {
		t.Fatal("parent context observed child authorizer")
	}

	if _, ok := auth.AuthorizerFrom(auth.WithAuthorizer(base, nil)); ok {
		t.Fatal("WithAuthorizer(nil) stored an authorizer")
	}
}

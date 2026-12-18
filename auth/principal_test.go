package auth_test

import (
	"context"
	"sync"
	"testing"

	"github.com/jordanbrauer/hex/auth"
)

func TestPrincipal_constructorCopiesInputsAndClaims(t *testing.T) {
	roles := []string{"editor", "billing"}
	attrs := map[string]any{
		"tenant": "acme",
		"meta": map[string]any{
			"region": "eu",
			"scopes": []any{"read", "write"},
		},
	}

	p := auth.NewPrincipal("user-42", auth.KindUser, roles, attrs)

	roles[0] = "admin"
	attrs["tenant"] = "evil"
	meta := attrs["meta"].(map[string]any)
	meta["region"] = "us"
	meta["scopes"].([]any)[0] = "delete"

	if p.ID != "user-42" || p.Kind != auth.KindUser {
		t.Fatalf("principal identity = %q/%q, want user-42/user", p.ID, p.Kind)
	}

	if !p.HasRole("editor") || p.HasRole("admin") {
		t.Fatalf("roles changed through input slice: %v", p.Roles)
	}

	tenant, ok := p.Attribute("tenant")
	if !ok || tenant != "acme" {
		t.Fatalf("tenant attribute = %v/%v, want acme/true", tenant, ok)
	}

	region, ok := p.Attribute("meta")
	if !ok {
		t.Fatal("meta attribute missing")
	}

	nested := region.(map[string]any)
	if nested["region"] != "eu" {
		t.Fatalf("nested region = %v, want eu", nested["region"])
	}

	if scopes := nested["scopes"].([]any); scopes[0] != "read" {
		t.Fatalf("nested scopes = %v, want first read", scopes)
	}

	// Mutating the value returned by Attribute must not mutate the principal.
	nested["region"] = "mutated"
	nested["scopes"].([]any)[1] = "mutated"

	stored, _ := p.Attribute("meta")
	if stored.(map[string]any)["region"] != "eu" {
		t.Fatalf("Attribute returned shared nested map: %v", stored)
	}

	if stored.(map[string]any)["scopes"].([]any)[1] != "write" {
		t.Fatalf("Attribute returned shared nested slice: %v", stored)
	}

	clone := p.Clone()
	clone.Roles[0] = "mutated"
	clone.Attributes["tenant"] = "mutated"

	if !p.HasRole("editor") || p.HasRole("mutated") {
		t.Fatalf("Clone shared roles slice: %v", p.Roles)
	}

	tenant, _ = p.Attribute("tenant")
	if tenant != "acme" {
		t.Fatalf("Clone shared attributes map: %v", tenant)
	}
}

func TestPrincipal_kindsAndConstructors(t *testing.T) {
	valid := []auth.Kind{auth.KindUser, auth.KindService, auth.KindSystem, auth.KindAnonymous}
	for _, kind := range valid {
		if !kind.Valid() {
			t.Errorf("Kind(%q).Valid() = false, want true", kind)
		}
	}

	if auth.Kind("root").Valid() {
		t.Error(`Kind("root").Valid() = true, want false`)
	}

	user := auth.NewUserPrincipal("u-1", []string{"member"}, map[string]any{"email": "u@example.com"})
	if !user.IsUser() || !user.IsAuthenticated() || user.IsService() || user.IsSystem() || user.IsAnonymous() {
		t.Errorf("user principal predicates wrong: %+v", user)
	}

	service := auth.NewServicePrincipal("svc-1", []string{"sync"}, nil)
	if !service.IsService() || !service.IsAuthenticated() || service.IsUser() {
		t.Errorf("service principal predicates wrong: %+v", service)
	}

	system := auth.System()
	if !system.IsSystem() || !system.IsAuthenticated() || system.ID != "system" || system.Kind != auth.KindSystem {
		t.Errorf("System() = %+v, want system/system/authenticated", system)
	}

	anonymous := auth.Anonymous()
	if !anonymous.IsAnonymous() || anonymous.IsAuthenticated() || anonymous.ID != "" || anonymous.Kind != auth.KindAnonymous {
		t.Errorf("Anonymous() = %+v, want anonymous/unauthenticated/empty ID", anonymous)
	}

	if (auth.Principal{Kind: auth.KindUser}).IsAuthenticated() {
		t.Error("user principal without ID reported authenticated")
	}

	if (auth.Principal{ID: "u-1"}).IsAuthenticated() {
		t.Error("zero-kind principal reported authenticated")
	}
}

func TestPrincipal_roleAndAttributeHelpers(t *testing.T) {
	p := auth.NewUserPrincipal("u-1", []string{"admin", "editor"}, map[string]any{
		"tenant": "acme",
		"level":  3,
		"empty":  nil,
	})

	if !p.HasRole("admin") || p.HasRole("viewer") {
		t.Errorf("HasRole results wrong for %v", p.Roles)
	}

	if p.HasRole("") {
		t.Error("HasRole(\"\") = true, want false")
	}

	if !p.HasAnyRole("viewer", "editor") || p.HasAnyRole("viewer", "guest") {
		t.Error("HasAnyRole results wrong")
	}

	if !p.HasAllRoles("admin", "editor") || p.HasAllRoles("admin", "viewer") {
		t.Error("HasAllRoles results wrong")
	}

	if p.HasAllRoles() {
		t.Error("HasAllRoles() with no roles = true, want false")
	}

	if !p.HasAttribute("tenant") || p.HasAttribute("missing") {
		t.Error("HasAttribute results wrong")
	}

	if value, ok := p.Attribute("level"); !ok || value != 3 {
		t.Errorf("Attribute(level) = %v/%v, want 3/true", value, ok)
	}

	if value, ok := p.Attribute("empty"); !ok || value != nil {
		t.Errorf("Attribute(empty) = %v/%v, want nil/true", value, ok)
	}

	if value, ok := p.Attribute("missing"); ok || value != nil {
		t.Errorf("Attribute(missing) = %v/%v, want nil/false", value, ok)
	}
}

func TestPrincipal_defensiveCopiesAvoidDataRaces(t *testing.T) {
	p := auth.NewUserPrincipal("u-1", []string{"admin"}, map[string]any{
		"nested": map[string]any{"scopes": []string{"read", "write"}},
	})
	ctx := auth.WithPrincipal(context.Background(), p)

	var wg sync.WaitGroup

	for range 32 {
		wg.Add(1)

		go func() {
			defer wg.Done()

			for range 100 {
				got, ok := auth.PrincipalFrom(ctx)
				if !ok || !got.HasRole("admin") {
					t.Errorf("PrincipalFrom lost principal or role")
				}

				got.Roles[0] = "mutated"

				value, _ := got.Attribute("nested")
				value.(map[string]any)["scopes"].([]string)[0] = "mutated"

				fresh, _ := got.Attribute("nested")
				if fresh.(map[string]any)["scopes"].([]string)[0] != "read" {
					t.Errorf("per-goroutine copy corrupted shared nested claim")
				}

				again, _ := auth.PrincipalFrom(ctx)
				if again.Roles[0] != "admin" {
					t.Errorf("stored principal roles mutated: %v", again.Roles)
				}
			}
		}()
	}

	wg.Wait()
}

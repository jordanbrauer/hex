package auth_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"testing"

	"github.com/jordanbrauer/hex/auth"
	"github.com/jordanbrauer/hex/errors"
)

type testUser struct {
	ID    string
	Email string
}

type fakeProvider struct {
	users map[string]*testUser
	hash  map[string]string
}

func (f *fakeProvider) FindByID(ctx context.Context, id string) (*testUser, auth.Principal, error) {
	if err := ctx.Err(); err != nil {
		return nil, auth.Principal{}, err
	}

	user, ok := f.users[id]
	if !ok {
		return nil, auth.Principal{}, errors.Unauthorized(errors.CodeUnauthorized, "invalid credentials")
	}

	return user, auth.NewUserPrincipal(user.ID, []string{"member"}, map[string]any{"email": user.Email}), nil
}

func (f *fakeProvider) Authenticate(ctx context.Context, identifier, password string) (*testUser, auth.Principal, error) {
	if err := ctx.Err(); err != nil {
		return nil, auth.Principal{}, err
	}

	for _, user := range f.users {
		if user.Email == identifier && password == "secret" {
			return user, auth.NewUserPrincipal(user.ID, []string{"member"}, map[string]any{"email": user.Email}), nil
		}
	}

	return nil, auth.Principal{}, errors.Unauthorized(errors.CodeUnauthorized, "invalid credentials")
}

func (f *fakeProvider) SetPasswordHash(_ context.Context, userID, hash string) error {
	if f.hash == nil {
		f.hash = map[string]string{}
	}

	f.hash[userID] = hash

	return nil
}

type lookupOnlyProvider struct {
	user *testUser
}

func (p *lookupOnlyProvider) FindByID(context.Context, string) (*testUser, auth.Principal, error) {
	return p.user, auth.NewUserPrincipal(p.user.ID, nil, nil), nil
}

// Compile-time assertions: a password provider implements both ports, while a
// lookup-only provider satisfies UserProvider without dummy password methods.
var (
	_ auth.UserProvider[testUser]     = (*fakeProvider)(nil)
	_ auth.PasswordProvider[testUser] = (*fakeProvider)(nil)
	_ auth.UserProvider[testUser]     = (*lookupOnlyProvider)(nil)
)

func TestProvider_portsOperateWithFakeImplementations(t *testing.T) {
	provider := &fakeProvider{
		users: map[string]*testUser{"u-1": {ID: "u-1", Email: "u@example.com"}},
	}

	ctx := context.Background()

	user, principal, err := auth.UserProvider[testUser](provider).FindByID(ctx, "u-1")
	if err != nil {
		t.Fatalf("FindByID: %v", err)
	}

	if user.ID != "u-1" || principal.ID != "u-1" || !principal.IsUser() {
		t.Fatalf("FindByID = %+v/%+v, want user u-1", user, principal)
	}

	if _, _, err := provider.FindByID(ctx, "missing"); errors.KindOf(err) != errors.KindUnauthorized {
		t.Fatalf("FindByID(missing) kind = %v, want unauthorized", errors.KindOf(err))
	}

	credentials := auth.Credentials{Identifier: "u@example.com", Password: "secret"}
	user, principal, err = auth.PasswordProvider[testUser](provider).Authenticate(ctx, credentials.Identifier, credentials.Password)
	if err != nil {
		t.Fatalf("Authenticate: %v", err)
	}

	if user.ID != "u-1" || principal.ID != "u-1" {
		t.Fatalf("Authenticate = %+v/%+v, want user u-1", user, principal)
	}

	if _, _, err := provider.Authenticate(ctx, "u@example.com", "wrong"); errors.KindOf(err) != errors.KindUnauthorized {
		t.Fatalf("Authenticate(wrong) kind = %v, want unauthorized", errors.KindOf(err))
	}

	if err := provider.SetPasswordHash(ctx, "u-1", "argon2id-hash"); err != nil {
		t.Fatalf("SetPasswordHash: %v", err)
	}

	if provider.hash["u-1"] != "argon2id-hash" {
		t.Fatalf("stored hash = %q, want argon2id-hash", provider.hash["u-1"])
	}

	lookup := &lookupOnlyProvider{user: &testUser{ID: "u-2"}}
	lookedUp, principal, err := auth.UserProvider[testUser](lookup).FindByID(ctx, "u-2")
	if err != nil || lookedUp.ID != "u-2" || principal.ID != "u-2" {
		t.Fatalf("lookup-only FindByID = %+v/%+v/%v, want u-2", lookedUp, principal, err)
	}
}

func TestCredentials_formattingRedactsPassword(t *testing.T) {
	credentials := auth.Credentials{Identifier: "alice@example.com", Password: "super-secret-password"}

	renderings := []string{
		credentials.String(),
		credentials.GoString(),
		fmt.Sprint(credentials),
		fmt.Sprintf("%v", credentials),
		fmt.Sprintf("%+v", credentials),
		fmt.Sprintf("%#v", credentials),
		fmt.Sprintf("%q", credentials),
		fmt.Sprintf("%x", credentials),
	}

	for _, rendered := range renderings {
		if strings.Contains(rendered, credentials.Password) {
			t.Errorf("credential formatting leaked password: %q", rendered)
		}
	}

	if empty := (auth.Credentials{}).String(); empty != "auth.Credentials(<empty>)" {
		t.Errorf("empty Credentials.String() = %q", empty)
	}

	if noPassword := (auth.Credentials{Identifier: "alice"}).String(); noPassword != "auth.Credentials(alice:<empty>)" {
		t.Errorf("Credentials without password = %q, want empty marker", noPassword)
	}

	for name, value := range map[string]any{
		"value":   credentials,
		"pointer": &credentials,
	} {
		encoded, err := json.Marshal(value)
		if err != nil {
			t.Fatalf("json.Marshal(%s): %v", name, err)
		}

		if strings.Contains(string(encoded), credentials.Password) {
			t.Errorf("Credentials JSON (%s) leaked password: %s", name, encoded)
		}

		if !strings.Contains(string(encoded), `"identifier":"alice@example.com"`) {
			t.Errorf("Credentials JSON (%s) = %s, want identifier", name, encoded)
		}
	}

	var logs bytes.Buffer

	logger := slog.New(slog.NewJSONHandler(&logs, nil))
	logger.Info("login", slog.Any("credentials", credentials), slog.Any("pointer", &credentials))

	if strings.Contains(logs.String(), credentials.Password) {
		t.Errorf("slog JSON leaked password: %s", logs.String())
	}
}

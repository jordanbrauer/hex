package work

import (
	"context"

	"github.com/jordanbrauer/hex/auth"
)

// Authorizer builds the typed policy registry for Project and Task actions.
// Authenticated users may read; admin and editor roles may write.
func Authorizer() (*auth.Authorizer, error) {
	write := auth.AnyRole("admin", "editor")

	return auth.NewAuthorizer(
		auth.Define("profile.view", auth.Authenticated()),
		auth.Define("parity.report", auth.Authenticated()),
		auth.Define("parity.upload", write),
		auth.Collection[Project](auth.CollectionAbilities[Project]{
			auth.AbilityViewAny: auth.Authenticated(),
			auth.AbilityCreate:  write,
		}),
		auth.Resource[Project](auth.ResourceAbilities[Project]{
			auth.AbilityView:   authenticatedResource[Project],
			auth.AbilityUpdate: roleResource[Project](write),
			auth.AbilityDelete: roleResource[Project](write),
		}),
		auth.Collection[Task](auth.CollectionAbilities[Task]{
			auth.AbilityViewAny: auth.Authenticated(),
			auth.AbilityCreate:  write,
		}),
		auth.Resource[Task](auth.ResourceAbilities[Task]{
			auth.AbilityView:   authenticatedResource[Task],
			auth.AbilityUpdate: roleResource[Task](write),
			auth.AbilityDelete: roleResource[Task](write),
		}),
	)
}

func authenticatedResource[T any](_ context.Context, principal auth.Principal, _ *T) error {
	return auth.Authenticated()(context.Background(), principal)
}

func roleResource[T any](policy auth.PolicyFunc) auth.ResourceFunc[T] {
	return func(ctx context.Context, principal auth.Principal, _ *T) error {
		return policy(ctx, principal)
	}
}

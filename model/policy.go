package model

import "context"

// PolicyRequest is the metadata passed to a Policy at the model/action
// boundary. It deliberately carries no principal; authentication and
// authorization principals remain a separate concern (decision-24).
type PolicyRequest struct {
	// Model is the registered model name.
	Model string
	// Action is the action name.
	Action string
	// Kind identifies the built-in CRUD semantic or custom action.
	Kind ActionKind
	// Input is the coerced, validated action input.
	Input any
}

// Policy is the authorization seam called after input validation and before
// transactions, hooks, and persistence. Returning nil allows the action; any
// non-nil error denies it (for example a hex/errors error with CodeForbidden).
// The default when no policy is attached is allow.
type Policy interface {
	Authorize(ctx context.Context, request PolicyRequest) error
}

// PolicyFunc adapts a function to the Policy interface.
type PolicyFunc func(ctx context.Context, request PolicyRequest) error

// Authorize calls f.
func (f PolicyFunc) Authorize(ctx context.Context, request PolicyRequest) error {
	return f(ctx, request)
}

// WithPolicy attaches an authorization seam to a model definition. A nil
// policy is a no-op and equivalent to the default allow behavior.
func WithPolicy(policy Policy) Option {
	return func(opts *definitionOptions) {
		opts.policy = policy
		opts.policySet = true
	}
}

func authorizeAction(ctx context.Context, schema *ModelSchema, action Action, input any) error {
	if schema == nil || schema.policy == nil {
		return nil
	}

	return schema.policy.Authorize(ctx, PolicyRequest{
		Model:  schema.Name(),
		Action: action.Name,
		Kind:   action.Kind,
		Input:  input,
	})
}

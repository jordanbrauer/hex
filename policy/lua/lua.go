// Package lua exposes hex/policy to Lua scripts through the "policy" module.
//
//	local policy = require("policy")
//
//	local allowed, err = policy.enforce("alice", "/data", "read")
//	local roles, err = policy.roles_for_user("alice")
//	local is_admin, err = policy.has_role("alice", "admin")
//
// The module is a read-only view of the *policy.Enforcer the application
// already built: it answers access questions and reports a user's roles, but
// it does not add or remove policies. Policy and role mutation stays Go-side
// on the Enforcer (AddPolicy, RemovePolicy, AddRoleForUser, …) so that
// scripts cannot rewrite the application's authorization rules — the
// read-only boundary is deliberate, not an omission.
//
// Every function follows the module-wide (value, err) convention from
// ADR-0026: the result and nil on success, nil and a structured error table on failure. A
// denied request is (false, nil); (nil, errTable) means the call itself failed
// — a malformed model request, an unparsable role query, or a missing
// Enforcer binding.
//
// The module is installed by hex/policy/provider whenever a shared
// *hex/lua.Environment is bound; consumers wiring Lua manually use
// New(bindings).Loader() or New(bindings).Install(env).
package lua

import (
	"embed"

	hexlua "github.com/jordanbrauer/hex/lua"
	"github.com/jordanbrauer/hex/policy"
)

// TypeStub is the Teal .d.tl source describing the `policy` module. It is
// generated from the New descriptor by `hex gen lua`: edit the descriptor
// below, then run `just lua`, rather than editing the file by hand.
//
//go:embed policy.d.tl
var TypeStub string

//go:embed module.md
var moduleMD string

//go:embed docs/*.md
var docsFS embed.FS

// Bindings configures the `policy` module.
type Bindings struct {
	// Enforcer answers every request and role query. Required at call
	// time, not at construction time — New(Bindings{}) builds the
	// descriptor for schema and stub generation without an Enforcer.
	Enforcer *policy.Enforcer
}

// New returns the `policy` module descriptor. It never dereferences Bindings
// or runs a handler, so New(Bindings{}) is safe and yields the complete
// module tree for schema and stub generation.
func New(b Bindings) *hexlua.Module {
	short, long := hexlua.ParseDoc(moduleMD)

	m := hexlua.NewModule("policy")
	m.Short = short
	m.Long = long
	m.StubDoc = "Type stub for the `policy` Lua module installed by hex/policy/provider."
	m.Stub = TypeStub

	return m.
		Func("enforce", b.enforce,
			hexlua.Doc(hexlua.FuncDoc(docsFS, "enforce")),
			hexlua.Variadic(),
			hexlua.Returns("boolean", "any"),
		).
		Func("roles_for_user", b.rolesForUser,
			hexlua.Doc(hexlua.FuncDoc(docsFS, "roles_for_user")),
			hexlua.Params(
				hexlua.Required("user", "string"),
				hexlua.Optional("domain", "string"),
			),
			hexlua.Returns("{string}", "any"),
		).
		Func("has_role", b.hasRole,
			hexlua.Doc(hexlua.FuncDoc(docsFS, "has_role")),
			hexlua.Params(
				hexlua.Required("user", "string"),
				hexlua.Required("role", "string"),
				hexlua.Optional("domain", "string"),
			),
			hexlua.Returns("boolean", "any"),
		)
}

// enforce: policy.enforce(request...) -> (boolean, err)
//
// The request arguments are the model's request definition, in order — the
// model decides the arity and types (usually subject, object, action).
func (b Bindings) enforce(c *hexlua.Call) (hexlua.Value, error) {
	if b.Enforcer == nil {
		return nil, c.Errorf("no enforcer configured")
	}

	request, err := c.ArgValues(1)
	if err != nil {
		return nil, err
	}

	allowed, enforceErr := b.Enforcer.Enforce(request...)
	if enforceErr != nil {
		return nil, c.Errorf("%v", enforceErr)
	}

	return allowed, nil
}

// rolesForUser: policy.roles_for_user(user, domain?) -> ({string}, err)
func (b Bindings) rolesForUser(c *hexlua.Call) (hexlua.Value, error) {
	if b.Enforcer == nil {
		return nil, c.Errorf("no enforcer configured")
	}

	user, err := c.String(1)
	if err != nil {
		return nil, err
	}

	domain, err := c.OptString(2, "")
	if err != nil {
		return nil, err
	}

	var (
		roles    []string
		rolesErr error
	)

	if domain == "" {
		roles, rolesErr = b.Enforcer.GetRolesForUser(user)
	} else {
		roles, rolesErr = b.Enforcer.GetRolesForUser(user, domain)
	}

	if rolesErr != nil {
		return nil, c.Errorf("%v", rolesErr)
	}

	return roles, nil
}

// hasRole: policy.has_role(user, role, domain?) -> (boolean, err)
func (b Bindings) hasRole(c *hexlua.Call) (hexlua.Value, error) {
	if b.Enforcer == nil {
		return nil, c.Errorf("no enforcer configured")
	}

	user, err := c.String(1)
	if err != nil {
		return nil, err
	}

	role, err := c.String(2)
	if err != nil {
		return nil, err
	}

	domain, err := c.OptString(3, "")
	if err != nil {
		return nil, err
	}

	var (
		has     bool
		roleErr error
	)

	if domain == "" {
		has, roleErr = b.Enforcer.HasRoleForUser(user, role)
	} else {
		has, roleErr = b.Enforcer.HasRoleForUser(user, role, domain)
	}

	if roleErr != nil {
		return nil, c.Errorf("%v", roleErr)
	}

	return has, nil
}

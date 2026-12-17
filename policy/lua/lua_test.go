package lua_test

import (
	"embed"
	"io/fs"
	"os"
	"testing"

	hexlua "github.com/jordanbrauer/hex/lua"
	"github.com/jordanbrauer/hex/policy"
	policylua "github.com/jordanbrauer/hex/policy/lua"
)

// domainFixtures holds this package's domain-scoped RBAC model and policy.
//
//go:embed testdata/domain_model.conf testdata/domain_policy.csv
var domainFixtures embed.FS

// newEnforcer builds an Enforcer from the repository's policy fixtures at
// dir, so Lua tests enforce the same RBAC model and policy the Go tests do.
func newEnforcer(t *testing.T, dir fs.FS, modelFile, policyFile string) *policy.Enforcer {
	t.Helper()

	enf, err := policy.NewFromFS(dir, modelFile, policy.NewFileAdapterFS(dir, policyFile))
	if err != nil {
		t.Fatalf("NewFromFS: %v", err)
	}

	return enf
}

// rbac returns the shared RBAC enforcer from policy/testdata.
func rbac(t *testing.T) *policy.Enforcer {
	t.Helper()

	return newEnforcer(t, os.DirFS("../testdata"), "rbac_model.conf", "rbac_policy.csv")
}

// domainRBAC returns the domain-scoped RBAC enforcer from this package's
// testdata.
func domainRBAC(t *testing.T) *policy.Enforcer {
	t.Helper()

	return newEnforcer(t, domainFixtures, "testdata/domain_model.conf", "testdata/domain_policy.csv")
}

// newEnv installs the policy module backed by enf on a fresh Environment.
func newEnv(t *testing.T, enf *policy.Enforcer) *hexlua.Environment {
	t.Helper()

	env := hexlua.New()
	t.Cleanup(func() { _ = env.Close() })

	if err := policylua.New(policylua.Bindings{Enforcer: enf}).Install(env); err != nil {
		t.Fatalf("Install: %v", err)
	}

	return env
}

func TestNew_zeroBindingsBuildsTheSchemaWithoutAnEnforcer(t *testing.T) {
	module := policylua.New(policylua.Bindings{})

	if module.Name != "policy" {
		t.Fatalf("Name = %q, want policy", module.Name)
	}

	if module.Short == "" || module.Long == "" {
		t.Errorf("module docs not populated: short=%q long=%q", module.Short, module.Long)
	}

	if module.Stub != policylua.TypeStub {
		t.Errorf("Stub does not match TypeStub")
	}

	want := []string{"enforce", "roles_for_user", "has_role"}

	funcs := module.Functions()
	if len(funcs) != len(want) {
		t.Fatalf("got %d functions, want %d", len(funcs), len(want))
	}

	for i, fn := range funcs {
		if fn.Name != want[i] {
			t.Errorf("function %d = %q, want %q", i, fn.Name, want[i])
		}

		if fn.Doc == "" {
			t.Errorf("%s has no doc", fn.Name)
		}

		if len(fn.Returns) != 2 {
			t.Errorf("%s returns %v, want (value, err)", fn.Name, fn.Returns)
		}
	}

	enforce := funcs[0]
	if len(enforce.Params) != 0 || enforce.VariadicType != "any" {
		t.Errorf("enforce params = %+v variadic = %q, want a trailing any tail", enforce.Params, enforce.VariadicType)
	}

	roles := funcs[1]
	if len(roles.Params) != 2 || roles.Params[0].Name != "user" || roles.Params[0].Optional ||
		roles.Params[1].Name != "domain" || !roles.Params[1].Optional {
		t.Errorf("roles_for_user params = %+v", roles.Params)
	}

	hasRole := funcs[2]
	if len(hasRole.Params) != 3 || hasRole.Params[1].Name != "role" || hasRole.Params[1].Optional ||
		hasRole.Params[2].Name != "domain" || !hasRole.Params[2].Optional {
		t.Errorf("has_role params = %+v", hasRole.Params)
	}

	// With no enforcer, installing still works and the handler reports the
	// missing binding instead of panicking on a nil dereference.
	env := hexlua.New()
	t.Cleanup(func() { _ = env.Close() })

	if err := module.Install(env); err != nil {
		t.Fatalf("Install: %v", err)
	}

	err := env.ExecString(`
		local policy = require("policy")
		local allowed, err = policy.enforce("alice", "/data", "read")
		if allowed ~= nil then error("expected nil value") end
		if err == nil then error("expected an error") end
		if not string.find(tostring(err), "no enforcer configured", 1, true) then
			error("unexpected message: " .. tostring(err))
		end
	`, "policy_no_enforcer.lua")
	if err != nil {
		t.Fatalf("Exec: %v", err)
	}
}

func TestInstall_registersTypeStub(t *testing.T) {
	env := newEnv(t, rbac(t))

	if got := env.Types()["policy"]; got != policylua.TypeStub {
		t.Errorf("Types()[\"policy\"] = %q, want the policy stub", got)
	}
}

func TestPolicy_enforceAllowsAndDenies(t *testing.T) {
	env := newEnv(t, rbac(t))

	err := env.ExecString(`
		local policy = require("policy")

		local allowed, err = policy.enforce("alice", "/data", "read")
		if err ~= nil then error(err) end
		if not allowed then error("alice should read /data") end

		local wrote, err = policy.enforce("alice", "/data", "write")
		if err ~= nil then error(err) end
		if not wrote then error("alice should write /data") end

		local bobRead, err = policy.enforce("bob", "/data", "read")
		if err ~= nil then error(err) end
		if not bobRead then error("bob should read /data") end

		-- A denial is an answer (false, nil), not an error.
		local bobWrite, err = policy.enforce("bob", "/data", "write")
		if err ~= nil then error("denial returned an error: " .. tostring(err)) end
		if bobWrite then error("bob should not write /data") end

		local eve, err = policy.enforce("eve", "/data", "read")
		if err ~= nil then error(err) end
		if eve then error("eve has no role and must be denied") end
	`, "policy_enforce.lua")
	if err != nil {
		t.Fatalf("Exec: %v", err)
	}
}

func TestPolicy_enforceWrongArityIsATupleError(t *testing.T) {
	env := newEnv(t, rbac(t))

	// The RBAC model's request definition is (sub, obj, act): one argument
	// cannot satisfy it, and the failure must arrive as (nil, errTable)
	// rather than a Lua raise.
	err := env.ExecString(`
		local policy = require("policy")

		local allowed, err = policy.enforce("alice")
		if allowed ~= nil then error("wrong-arity value not nil") end
		if err == nil then error("wrong-arity call did not return an error") end
		if not string.find(tostring(err), "invalid request size", 1, true) then
			error("unexpected message: " .. tostring(err))
		end

		local allowed2, err2 = policy.enforce()
		if allowed2 ~= nil or err2 == nil then
			error("empty request did not fail as a tuple")
		end
	`, "policy_enforce_arity.lua")
	if err != nil {
		t.Fatalf("Exec: %v", err)
	}
}

func TestPolicy_argumentErrorsAreTuples(t *testing.T) {
	env := newEnv(t, rbac(t))

	err := env.ExecString(`
		local policy = require("policy")

		local roles, err = policy.roles_for_user()
		if roles ~= nil then error("roles_for_user() value not nil") end
		if not string.find(tostring(err), "argument #1", 1, true) then
			error("unexpected message: " .. tostring(err))
		end

		local has, err2 = policy.has_role("alice")
		if has ~= nil then error("has_role(user) value not nil") end
		if not string.find(tostring(err2), "argument #2", 1, true) then
			error("unexpected message: " .. tostring(err2))
		end

		local has2, err3 = policy.has_role("alice", "admin", true)
		if has2 ~= nil then error("has_role(..., true) value not nil") end
		if not string.find(tostring(err3), "expected string", 1, true) then
			error("unexpected message: " .. tostring(err3))
		end

		local allowed, err4 = policy.enforce(function() end)
		if allowed ~= nil then error("enforce(function) value not nil") end
		if not string.find(tostring(err4), "argument #1", 1, true) then
			error("unexpected message: " .. tostring(err4))
		end
	`, "policy_args.lua")
	if err != nil {
		t.Fatalf("Exec: %v", err)
	}
}

func TestPolicy_rolesForUser(t *testing.T) {
	env := newEnv(t, rbac(t))

	err := env.ExecString(`
		local policy = require("policy")

		local alice, err = policy.roles_for_user("alice")
		if err ~= nil then error(err) end
		if #alice ~= 1 or alice[1] ~= "admin" then
			error("alice roles = " .. tostring(alice[1]))
		end

		local bob, err2 = policy.roles_for_user("bob")
		if err2 ~= nil then error(err2) end
		if #bob ~= 1 or bob[1] ~= "viewer" then
			error("bob roles = " .. tostring(bob[1]))
		end

		-- No roles is an empty table, never nil.
		local eve, err3 = policy.roles_for_user("eve")
		if err3 ~= nil then error(err3) end
		if type(eve) ~= "table" or #eve ~= 0 then
			error("eve roles should be an empty table")
		end
	`, "policy_roles.lua")
	if err != nil {
		t.Fatalf("Exec: %v", err)
	}
}

func TestPolicy_hasRole(t *testing.T) {
	env := newEnv(t, rbac(t))

	err := env.ExecString(`
		local policy = require("policy")

		local aliceAdmin, err = policy.has_role("alice", "admin")
		if err ~= nil then error(err) end
		if not aliceAdmin then error("alice should be admin") end

		local aliceViewer, err = policy.has_role("alice", "viewer")
		if err ~= nil then error(err) end
		if aliceViewer then error("alice should not be viewer") end

		local bobViewer, err = policy.has_role("bob", "viewer")
		if err ~= nil then error(err) end
		if not bobViewer then error("bob should be viewer") end

		local eveAdmin, err = policy.has_role("eve", "admin")
		if err ~= nil then error(err) end
		if eveAdmin then error("eve should hold no role") end
	`, "policy_has_role.lua")
	if err != nil {
		t.Fatalf("Exec: %v", err)
	}
}

func TestPolicy_domainlessModelIgnoresAnEmptyOrNilDomain(t *testing.T) {
	env := newEnv(t, rbac(t))

	// A model without domains ignores domain arguments, so an explicit
	// empty or nil domain must be accepted and answer the same as omitting
	// it rather than failing or returning different roles.
	err := env.ExecString(`
		local policy = require("policy")

		local empty, err = policy.roles_for_user("alice", "")
		if err ~= nil then error(err) end
		if #empty ~= 1 or empty[1] ~= "admin" then
			error("empty-domain roles = " .. tostring(empty[1]))
		end

		local absent, err = policy.roles_for_user("alice", nil)
		if err ~= nil then error(err) end
		if #absent ~= 1 or absent[1] ~= "admin" then
			error("nil-domain roles = " .. tostring(absent[1]))
		end

		local has, err = policy.has_role("alice", "admin", "")
		if err ~= nil then error(err) end
		if not has then error("empty-domain has_role returned false") end

		local hasNil, err = policy.has_role("alice", "admin", nil)
		if err ~= nil then error(err) end
		if not hasNil then error("nil-domain has_role returned false") end
	`, "policy_empty_domain.lua")
	if err != nil {
		t.Fatalf("Exec: %v", err)
	}
}

func TestPolicy_optionalDomainScopesRoleQueries(t *testing.T) {
	env := newEnv(t, domainRBAC(t))

	err := env.ExecString(`
		local policy = require("policy")

		local allowed, err = policy.enforce("alice", "domain1", "/data", "read")
		if err ~= nil then error(err) end
		if not allowed then error("alice should read /data in domain1") end

		local denied, err = policy.enforce("alice", "domain2", "/data", "read")
		if err ~= nil then error(err) end
		if denied then error("alice must be denied in domain2") end

		local roles, err = policy.roles_for_user("alice", "domain1")
		if err ~= nil then error(err) end
		if #roles ~= 1 or roles[1] ~= "admin" then
			error("domain1 roles = " .. tostring(roles[1]))
		end

		local other, err = policy.roles_for_user("bob", "domain2")
		if err ~= nil then error(err) end
		if #other ~= 1 or other[1] ~= "viewer" then
			error("domain2 roles = " .. tostring(other[1]))
		end

		local inDomain, err = policy.has_role("alice", "admin", "domain1")
		if err ~= nil then error(err) end
		if not inDomain then error("alice should be admin in domain1") end

		local wrongDomain, err = policy.has_role("alice", "admin", "domain2")
		if err ~= nil then error(err) end
		if wrongDomain then error("alice should not be admin in domain2") end

		-- Omitting the domain on a domain-scoped model is an unscoped
		-- question: "no roles"/false, never a failure.
		local unscoped, err = policy.roles_for_user("alice")
		if err ~= nil then error(err) end
		if #unscoped ~= 0 then
			error("unscoped roles should be empty, got " .. tostring(unscoped[1]))
		end

		local unscopedAdmin, err = policy.has_role("alice", "admin")
		if err ~= nil then error(err) end
		if unscopedAdmin then error("unscoped has_role should be false") end
	`, "policy_domain.lua")
	if err != nil {
		t.Fatalf("Exec: %v", err)
	}
}

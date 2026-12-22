// Package policytest is the shared contract suite for hex/policy adapters.
//
// External policy adapters validate themselves by calling Run from a test in
// their own package:
//
//	package myadapter_test
//
//	import (
//		"testing"
//
//		"github.com/jordanbrauer/hex/policy"
//		"github.com/jordanbrauer/hex/policy/policytest"
//	)
//
//	func TestContract(t *testing.T) {
//		policytest.Run(t, func(t *testing.T, rows [][]string) policy.Adapter {
//			return myadapter.NewWithRows(rows)
//		}, policytest.Options{})
//	}
//
// Each row is a full Casbin rule slice such as {"p", "alice", "/data", "read"}
// or {"g", "alice", "admin"}. The factory must return a fresh adapter loaded
// with exactly those rows and register any cleanup on t. Read-only adapters
// run the same suite with Options{ReadOnly: true}; writable adapters pass the
// zero Options.
package policytest

import (
	"embed"
	"testing"

	"github.com/jordanbrauer/hex/policy"
)

//go:embed testdata/*.conf
var fixtures embed.FS

// Factory returns a fresh policy adapter seeded with rows for one subtest. It
// may register cleanup with t.
type Factory func(t *testing.T, rows [][]string) policy.Adapter

// Options tunes the adapter contract assertions.
type Options struct {
	// ReadOnly declares that the adapter refuses mutations (AddPolicy,
	// RemovePolicy, SavePolicy, RemoveFilteredPolicy). The suite then asserts
	// those calls fail instead of persisting changes.
	ReadOnly bool
}

// Run executes the policy adapter contract against adapters created by
// newAdapter.
func Run(t *testing.T, newAdapter Factory, opts Options) {
	t.Helper()

	t.Run("default deny without rules", func(t *testing.T) {
		testDefaultDeny(t, newAdapter(t, nil))
	})
	t.Run("rbac allows and denies", func(t *testing.T) {
		testRBAC(t, newAdapter(t, rbacRows()))
	})
	t.Run("deny effect overrides allow", func(t *testing.T) {
		testDenyEffect(t, newAdapter(t, denyRows()))
	})
	t.Run("enforce arity error is surfaced", func(t *testing.T) {
		testEnforceError(t, newAdapter(t, nil))
	})
	t.Run("mutation and reload", func(t *testing.T) {
		testMutations(t, newAdapter(t, nil), opts.ReadOnly)
	})
	t.Run("save policy and reload", func(t *testing.T) {
		testSavePolicy(t, newAdapter(t, nil), opts.ReadOnly)
	})
	t.Run("remove filtered policy", func(t *testing.T) {
		testRemoveFiltered(t, newAdapter(t, rbacRows()), opts.ReadOnly)
	})
}

func rbacRows() [][]string {
	return [][]string{
		{"p", "admin", "/data", "read"},
		{"p", "admin", "/data", "write"},
		{"p", "viewer", "/data", "read"},
		{"g", "alice", "admin"},
		{"g", "bob", "viewer"},
	}
}

func denyRows() [][]string {
	return [][]string{
		{"p", "alice", "/data", "read", "allow"},
		{"p", "alice", "/data", "write", "deny"},
	}
}

func modelSource(t *testing.T, name string) string {
	t.Helper()

	data, err := fixtures.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatalf("read model fixture %s: %v", name, err)
	}

	return string(data)
}

func enforcer(t *testing.T, modelName string, adapter policy.Adapter) *policy.Enforcer {
	t.Helper()

	enf, err := policy.NewFromString(modelSource(t, modelName), adapter)
	if err != nil {
		t.Fatalf("NewFromString: %v", err)
	}

	return enf
}

func enforce(t *testing.T, enf *policy.Enforcer, sub, obj, act string, want bool) {
	t.Helper()

	got, err := enf.Enforce(sub, obj, act)
	if err != nil {
		t.Fatalf("Enforce(%q, %q, %q): %v", sub, obj, act, err)
	}

	if got != want {
		t.Errorf("Enforce(%q, %q, %q) = %v, want %v", sub, obj, act, got, want)
	}
}

func testDefaultDeny(t *testing.T, adapter policy.Adapter) {
	t.Helper()

	enf := enforcer(t, "rbac_model.conf", adapter)

	enforce(t, enf, "alice", "/data", "read", false)
	enforce(t, enf, "eve", "/data", "write", false)
}

func testRBAC(t *testing.T, adapter policy.Adapter) {
	t.Helper()

	enf := enforcer(t, "rbac_model.conf", adapter)

	enforce(t, enf, "alice", "/data", "read", true)
	enforce(t, enf, "alice", "/data", "write", true)
	enforce(t, enf, "bob", "/data", "read", true)
	enforce(t, enf, "bob", "/data", "write", false)
	enforce(t, enf, "eve", "/data", "read", false)

	roles, err := enf.GetRolesForUser("alice")
	if err != nil {
		t.Fatalf("GetRolesForUser: %v", err)
	}

	if len(roles) != 1 || roles[0] != "admin" {
		t.Errorf("GetRolesForUser(alice) = %v, want [admin]", roles)
	}
}

func testDenyEffect(t *testing.T, adapter policy.Adapter) {
	t.Helper()

	enf := enforcer(t, "deny_model.conf", adapter)

	enforce(t, enf, "alice", "/data", "read", true)
	enforce(t, enf, "alice", "/data", "write", false)
	enforce(t, enf, "bob", "/data", "read", false)
}

func testEnforceError(t *testing.T, adapter policy.Adapter) {
	t.Helper()

	enf := enforcer(t, "rbac_model.conf", adapter)

	if _, err := enf.Enforce("alice"); err == nil {
		t.Error("Enforce with wrong arity error = nil, want error")
	}
}

func testMutations(t *testing.T, adapter policy.Adapter, readOnly bool) {
	t.Helper()

	enf := enforcer(t, "rbac_model.conf", adapter)

	if readOnly {
		if ok, err := enf.AddPolicy("alice", "/data", "read"); err == nil {
			t.Errorf("AddPolicy on read-only adapter = (%v, nil), want error", ok)
		}

		if _, err := enf.RemovePolicy("alice", "/data", "read"); err == nil {
			t.Error("RemovePolicy on read-only adapter error = nil, want error")
		}

		return
	}

	enforce(t, enf, "alice", "/data", "read", false)

	if ok, err := enf.AddPolicy("alice", "/data", "read"); err != nil {
		t.Fatalf("AddPolicy: %v", err)
	} else if !ok {
		t.Fatal("AddPolicy = false, want true")
	}

	enforce(t, enf, "alice", "/data", "read", true)

	if ok, err := enf.RemovePolicy("alice", "/data", "read"); err != nil {
		t.Fatalf("RemovePolicy: %v", err)
	} else if !ok {
		t.Fatal("RemovePolicy = false, want true")
	}

	enforce(t, enf, "alice", "/data", "read", false)
}

func testSavePolicy(t *testing.T, adapter policy.Adapter, readOnly bool) {
	t.Helper()

	enf := enforcer(t, "rbac_model.conf", adapter)

	if readOnly {
		if _, err := enf.AddPolicy("alice", "/data", "read"); err == nil {
			t.Log("read-only adapter accepted AddPolicy before SavePolicy")
		}

		if err := enf.SavePolicy(); err == nil {
			t.Error("SavePolicy on read-only adapter error = nil, want error")
		}

		return
	}

	if _, err := enf.AddPolicy("carol", "/data", "read"); err != nil {
		t.Fatalf("AddPolicy: %v", err)
	}

	if err := enf.SavePolicy(); err != nil {
		t.Fatalf("SavePolicy: %v", err)
	}

	reloaded := enforcer(t, "rbac_model.conf", adapter)
	enforce(t, reloaded, "carol", "/data", "read", true)
}

func testRemoveFiltered(t *testing.T, adapter policy.Adapter, readOnly bool) {
	t.Helper()

	if readOnly {
		enf := enforcer(t, "rbac_model.conf", adapter)

		if _, err := enf.RemoveFilteredPolicy(0, "admin"); err == nil {
			t.Error("RemoveFilteredPolicy on read-only adapter error = nil, want error")
		}

		return
	}

	enf := enforcer(t, "rbac_model.conf", adapter)
	enforce(t, enf, "alice", "/data", "write", true)

	if _, err := enf.RemoveFilteredPolicy(0, "admin"); err != nil {
		t.Fatalf("RemoveFilteredPolicy: %v", err)
	}

	enforce(t, enf, "alice", "/data", "write", false)
	enforce(t, enf, "bob", "/data", "read", true)
}

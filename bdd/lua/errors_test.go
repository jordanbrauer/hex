package lua_test

import (
	"io/fs"
	"os"
	"os/exec"
	"strings"
	"testing"

	glua "github.com/yuin/gopher-lua"

	bddlua "github.com/jordanbrauer/hex/bdd/lua"
	hexlua "github.com/jordanbrauer/hex/lua"
)

func runHelperTest(t *testing.T, testName, helper string) ([]byte, error) {
	t.Helper()

	//nolint:gosec // G204: os.Args[0] is the test binary and testName is a fixed test in this package.
	cmd := exec.Command(os.Args[0], "-test.run=^"+testName+"$", "-test.v")
	cmd.Env = append(os.Environ(), "BDD_LUA_HELPER="+helper)

	return cmd.CombinedOutput()
}

func TestValidate_reportsUnknownAndUndeclaredStepsTogether(t *testing.T) {
	sub, err := fs.Sub(invalidFS, "testdata/invalid")
	if err != nil {
		t.Fatal(err)
	}

	suite, err := bddlua.NewSuiteFS(t, sub)
	if err != nil {
		t.Fatalf("NewSuiteFS: %v", err)
	}

	err = suite.Validate()
	if err == nil {
		t.Fatal("Validate accepted unknown and undeclared steps")
	}

	for _, want := range []string{
		"8 step validation error(s)",
		"an unknown Lua step happens",
		"another missing step appears",
		"outline value one is missing",
		"outline value two is missing",
		"did not declare { docstring = true }",
		"did not declare { table = true }",
		"has no doc string but its definition declares { docstring = true }",
		"has no data table but its definition declares { table = true }",
	} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("Validate error = %v, want mention of %q", err, want)
		}
	}
}

func TestRun_preflightFailsBeforeGobddRuns(t *testing.T) {
	sub, err := fs.Sub(invalidFS, "testdata/invalid")
	if err != nil {
		t.Fatal(err)
	}

	fake := &captureT{}

	suite, err := bddlua.NewSuiteFS(fake, sub)
	if err != nil {
		t.Fatalf("NewSuiteFS: %v", err)
	}

	t.Cleanup(fake.cleanup)

	suite.Run()

	if !fake.fatal {
		t.Fatal("Run did not fail on pre-flight validation errors")
	}

	if !strings.Contains(fake.fatalMsg, "step validation error(s)") {
		t.Errorf("Fatalf message = %q, want validation error summary", fake.fatalMsg)
	}

	if fake.runCalls != 0 {
		t.Errorf("gobdd ran %d subtests despite pre-flight failure, want 0", fake.runCalls)
	}
}

func TestPrintAndLogOutputIsCapturedInTestLog(t *testing.T) {
	if os.Getenv("BDD_LUA_HELPER") == "log" {
		sub, err := fs.Sub(acceptanceFS, "testdata/acceptance")
		if err != nil {
			t.Fatal(err)
		}

		suites, _ := loadAcceptance(t, sub)

		for _, suite := range suites {
			suite.Run()
		}

		return
	}

	out, err := runHelperTest(t, "TestPrintAndLogOutputIsCapturedInTestLog", "log")
	if err != nil {
		t.Fatalf("helper test failed: %v\n%s", err, out)
	}

	text := string(out)
	for _, want := range []string{"hello from lua print", "hello from lua log"} {
		if !strings.Contains(text, want) {
			t.Errorf("test log output missing %q:\n%s", want, text)
		}
	}
}

func TestLuaErrorsAndPanicsBecomeTracebackFailures(t *testing.T) {
	if os.Getenv("BDD_LUA_HELPER") == "error" {
		sub, err := fs.Sub(errorFS, "testdata/error")
		if err != nil {
			t.Fatal(err)
		}

		suites, err := bddlua.LoadFS(t, sub, bddlua.WithSetup(func(env *hexlua.Environment) error {
			env.L.SetGlobal("boom", env.L.NewFunction(func(*glua.LState) int {
				panic("go binding panic")
			}))

			return nil
		}))
		if err != nil {
			t.Fatalf("LoadFS: %v", err)
		}

		for _, suite := range suites {
			suite.Run()
		}

		return
	}

	out, err := runHelperTest(t, "TestLuaErrorsAndPanicsBecomeTracebackFailures", "error")
	if err == nil {
		t.Fatalf("helper test unexpectedly passed:\n%s", out)
	}

	text := string(out)
	for _, want := range []string{
		"kaboom from lua",
		"features/steps/boom.lua:2",
		"stack traceback",
		"go binding panic",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("failure output missing %q:\n%s", want, text)
		}
	}
}

func TestGlobalRegistrationErrorReportsTestFailureWithTraceback(t *testing.T) {
	if os.Getenv("BDD_LUA_HELPER") == "globalerror" {
		sub, err := fs.Sub(globalErrorsFS, "testdata/globalerrors/badregex")
		if err != nil {
			t.Fatal(err)
		}

		_, err = bddlua.LoadFS(t, sub)
		if err == nil {
			t.Fatal("LoadFS accepted an invalid global registration")
		}

		t.Fatalf("LoadFS: %v", err)

		return
	}

	out, err := runHelperTest(t, "TestGlobalRegistrationErrorReportsTestFailureWithTraceback", "globalerror")
	if err == nil {
		t.Fatalf("helper test unexpectedly passed:\n%s", out)
	}

	text := string(out)
	for _, want := range []string{
		"features/steps/broken.lua:2",
		"invalid step expression",
		"stack traceback",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("failure output missing %q:\n%s", want, text)
		}
	}
}

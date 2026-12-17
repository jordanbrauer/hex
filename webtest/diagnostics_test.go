package webtest_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/jordanbrauer/hex/webtest"
)

const diagnosticBodyPadding = "padding-visible-page-"

func diagnosticServer(t testing.TB) *httptest.Server {
	t.Helper()

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Set-Cookie", "session=response-secret")
		w.Header().Set("Content-Type", "text/html")
		w.WriteHeader(http.StatusServiceUnavailable)

		_, _ = io.WriteString(w, `<html><body>`+
			strings.Repeat(diagnosticBodyPadding, 2000)+
			`END_MARKER</body></html>`)
	}))
	t.Cleanup(ts.Close)

	return ts
}

func TestClient_DumpIsBoundedAndOmitsHeaders(t *testing.T) {
	ts := diagnosticServer(t)
	client := webtest.NewURL(t, ts.URL)
	client.Header("Authorization", "Bearer request-secret")
	client.Get("/big").StatusIs(http.StatusServiceUnavailable)

	dump := client.Dump()

	for _, want := range []string{"GET /big", "503", diagnosticBodyPadding, "truncated"} {
		if !strings.Contains(dump, want) {
			t.Errorf("Dump() missing %q:\n%s", want, dump)
		}
	}

	for _, forbidden := range []string{"END_MARKER", "request-secret", "response-secret"} {
		if strings.Contains(dump, forbidden) {
			t.Errorf("Dump() leaked %q:\n%s", forbidden, dump)
		}
	}

	if len(dump) > 4096 {
		t.Errorf("Dump() length = %d, want <= 4096", len(dump))
	}
}

func TestClient_failureDiagnosticsAreBounded(t *testing.T) {
	//nolint:gosec // os.Args[0] is the test binary itself, not untrusted input.
	cmd := exec.Command(os.Args[0], "-test.run=^TestClient_failureDiagnosticHelper$")
	cmd.Env = append(os.Environ(), "HEXTEST_WEBTEST_FAILURE_DIAGNOSTIC=1")

	out, err := cmd.CombinedOutput()
	if err == nil {
		t.Fatalf("diagnostic helper unexpectedly passed:\n%s", out)
	}

	output := string(out)

	for _, want := range []string{
		"GET /big",
		"status = 503, want 200",
		`body missing "NOT_PRESENT"`,
		`".missing" not found in response`,
		`body unexpectedly contains "padding-visible-page-"`,
		"truncated",
	} {
		if !strings.Contains(output, want) {
			t.Errorf("failure output missing %q:\n%s", want, output)
		}
	}

	for _, forbidden := range []string{
		"END_MARKER",
		"request-secret",
		"response-secret",
	} {
		if strings.Contains(output, forbidden) {
			t.Errorf("failure output leaked %q:\n%s", forbidden, output)
		}
	}

	if got := strings.Count(output, "last response:"); got != 4 {
		t.Errorf("failure output has %d diagnostics, want one per failed assertion (4)", got)
	}

	if len(output) > 20000 {
		t.Errorf("failure output length = %d, want bounded <= 20000", len(output))
	}
}

func TestClient_failureDiagnosticHelper(t *testing.T) {
	if os.Getenv("HEXTEST_WEBTEST_FAILURE_DIAGNOSTIC") != "1" {
		t.Skip("helper process for TestClient_failureDiagnosticsAreBounded")
	}

	ts := diagnosticServer(t)
	client := webtest.NewURL(t, ts.URL)
	client.Header("Authorization", "Bearer request-secret")
	client.Get("/big")

	client.StatusIs(http.StatusOK)
	client.BodyContains("NOT_PRESENT")
	client.Find(".missing").Exists()
	client.NotSee("padding-visible-page-")
}

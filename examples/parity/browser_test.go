package main

import (
	"errors"
	"net/url"
	"os"
	"testing"
	"time"

	"github.com/jordanbrauer/hex/webtest"
	"github.com/jordanbrauer/hex/webtest/browser/chromedp"
)

func TestBrowser_parityHomePingAndLogin(t *testing.T) {
	requireBrowser := os.Getenv("HEX_REQUIRE_BROWSER") == "1"

	kernel := bootApp(t)
	seedApp(t, kernel)

	client := webtest.New(t, kernel)

	driver, err := chromedp.New(t,
		chromedp.WithBaseURL(client.URL()),
		chromedp.WithTimeout(15*time.Second))
	if errors.Is(err, chromedp.ErrBrowserUnavailable) {
		if requireBrowser {
			t.Fatalf("browser required but unavailable: %v", err)
		}

		t.Skipf("browser unavailable: %v", err)
	}

	if err != nil {
		t.Fatalf("start browser: %v", err)
	}

	driver.Visit("/")
	driver.AssertSee("Parity Fixture")
	driver.AssertSee("hello from project config")
	driver.Query("#heading").HasExactText("Parity Fixture")

	if err := driver.Click(`[data-action="ping"]`); err != nil {
		t.Fatalf("click ping: %v", err)
	}

	greeting, err := driver.Evaluate(`new Promise(function(resolve, reject) {
		const deadline = Date.now() + 5000;
		function poll() {
			const el = document.getElementById("ping-result");
			if (el && el.textContent === "hello from project config") return resolve(true);
			if (Date.now() > deadline) return reject(new Error("ping result timed out: " + (el ? el.textContent : "missing")));
			setTimeout(poll, 25);
		}
		poll();
	})`)
	if err != nil {
		t.Fatalf("wait for ping result: %v", err)
	}

	if greeting != true {
		t.Fatalf("ping result = %v, want true", greeting)
	}

	driver.Visit("/login")
	driver.AssertSee("Login")
	driver.SubmitForm("#login-form", url.Values{
		"identifier": {"admin@parity.test"},
		"password":   {"parity-secret"},
	})
	driver.AssertSee("admin@parity.test (admin)")
	driver.Query("#greeting").HasExactText("hello from project config")
}

// Package bdd wires the hex/webtest client into a hex/bdd suite as
// a set of standard Gherkin step definitions, giving apps a
// react-testing-library-flavoured browser-test vocabulary in
// .feature files:
//
//	Feature: dashboard
//
//	  Scenario: authenticated user sees welcome
//	    When I visit "/dashboard"
//	    Then the response status should be 200
//	    And I should see "Welcome, Alice"
//	    And "h1" should have text "Welcome, Alice"
//	    And there should be 3 elements matching ".user-card"
//	    And "button[data-testid=add-user]" should exist
//
//	  Scenario: anonymous user is rejected
//	    When I send header "Accept" = "application/json"
//	    And I visit "/dashboard"
//	    Then the response status should be 401
//	    And I should see "unauthorized"
//
//	  Scenario: creates a note from a form and a JSON body
//	    When I post form to "/notes":
//	      | title | From Gherkin |
//	      | body  | Form body    |
//	    Then the response status should be 201
//	    When I post JSON to "/notes/json":
//	      """
//	      {"title":"JSON note"}
//	      """
//	    Then the response status should be 201
//
// Usage from a test:
//
//	func TestFeatures(t *testing.T) {
//	    app := hextest.NewApp(t, myproviders...)
//	    suite := bdd.NewSuite(t)
//	    webtestbdd.Register(suite, func() *webtest.Client {
//	        return webtest.New(t, app)
//	    })
//	    suite.Run()
//	}
//
// The Client factory is called lazily, on the first step that needs a
// client, and its result is reused for the whole suite — every scenario
// in one suite shares the client's cookie jar, default headers, and last
// response. Give each feature its own suite to isolate them, and keep
// state that must persist across scenarios (seeded rows, cached files,
// etc.) on the app itself, not the client.
//
// Request steps cover GET, DELETE, url-encoded POST forms from a Gherkin data
// table, and POST/PUT/PATCH bodies from a Gherkin doc string as JSON, text, or
// an explicit content type. Response and DOM assertions cover status, body
// text, headers, redirects, and selections. No step here runs JavaScript,
// waits, or drives a browser; for real-browser scenarios use
// hex/webtest/bdd/browser, which registers the same portable step vocabulary
// over a browser.Driver plus capability-gated browser-only steps.
package bdd

import (
	"net/url"
	"strings"

	"github.com/cucumber/messages/go/v28"

	"github.com/jordanbrauer/hex/bdd"
	"github.com/jordanbrauer/hex/webtest"
)

// Register attaches the standard webtest step vocabulary to suite.
// factory is invoked lazily, once per suite, to build the Client bound
// to the app under test; every scenario in the suite shares it.
//
// Register does not run the suite — callers call suite.Run() when
// they've added any additional app-specific steps.
func Register(suite bdd.StepRegistrar, factory func() *webtest.Client) {
	// Client lifecycle. The holder is created once per Register call, so
	// the first step that runs builds the client and every later step —
	// in every scenario of this suite — reuses it.
	current := &clientHolder{factory: factory}

	registerNavigationSteps(suite, current)
	registerFormStep(suite, current)
	registerJSONBodySteps(suite, current)
	registerTextBodySteps(suite, current)
	registerRawBodyStep(suite, current)
	registerResponseSteps(suite, current)
	registerDOMSteps(suite, current)
}

func registerNavigationSteps(suite bdd.StepRegistrar, current *clientHolder) {
	suite.AddStep(`^I visit "([^"]+)"$`, func(t bdd.StepTest, ctx bdd.Context, path string) {
		current.get().Get(path)
	})

	suite.AddStep(`^I get "([^"]+)"$`, func(t bdd.StepTest, ctx bdd.Context, path string) {
		current.get().Get(path)
	})

	suite.AddStep(`^I delete "([^"]+)"$`, func(t bdd.StepTest, ctx bdd.Context, path string) {
		current.get().Delete(path)
	})

	suite.AddStep(`^I send header "([^"]+)" = "([^"]*)"$`, func(t bdd.StepTest, ctx bdd.Context, name, value string) {
		current.get().Header(name, value)
	})
}

func registerFormStep(suite bdd.StepRegistrar, current *clientHolder) {
	suite.AddStep(`^I post form to "([^"]+)":?$`, func(t bdd.StepTest, ctx bdd.Context, path string, table messages.DataTable) {
		form := url.Values{}

		for i, row := range table.Rows {
			if len(row.Cells) != 2 {
				t.Fatalf("form row %d: want 2 cells (field, value), got %d", i+1, len(row.Cells))
			}

			form.Set(row.Cells[0].Value, row.Cells[1].Value)
		}

		current.get().PostForm(path, form)
	})
}

func registerJSONBodySteps(suite bdd.StepRegistrar, current *clientHolder) {
	suite.AddStep(`^I post JSON to "([^"]+)":?$`, func(t bdd.StepTest, ctx bdd.Context, path, body string) {
		current.get().Post(path, strings.NewReader(body), "application/json")
	})

	suite.AddStep(`^I put JSON to "([^"]+)":?$`, func(t bdd.StepTest, ctx bdd.Context, path, body string) {
		current.get().Put(path, strings.NewReader(body), "application/json")
	})

	suite.AddStep(`^I patch JSON to "([^"]+)":?$`, func(t bdd.StepTest, ctx bdd.Context, path, body string) {
		current.get().Patch(path, strings.NewReader(body), "application/json")
	})
}

func registerTextBodySteps(suite bdd.StepRegistrar, current *clientHolder) {
	suite.AddStep(`^I post text to "([^"]+)":?$`, func(t bdd.StepTest, ctx bdd.Context, path, body string) {
		current.get().Post(path, strings.NewReader(body), "text/plain")
	})

	suite.AddStep(`^I put text to "([^"]+)":?$`, func(t bdd.StepTest, ctx bdd.Context, path, body string) {
		current.get().Put(path, strings.NewReader(body), "text/plain")
	})

	suite.AddStep(`^I patch text to "([^"]+)":?$`, func(t bdd.StepTest, ctx bdd.Context, path, body string) {
		current.get().Patch(path, strings.NewReader(body), "text/plain")
	})
}

func registerRawBodyStep(suite bdd.StepRegistrar, current *clientHolder) {
	suite.AddStep(`^I send a (POST|PUT|PATCH) to "([^"]+)" with content type "([^"]*)" and body:?$`, func(t bdd.StepTest, ctx bdd.Context, method, path, contentType, body string) {
		client := current.get()

		switch method {
		case "POST":
			client.Post(path, strings.NewReader(body), contentType)
		case "PUT":
			client.Put(path, strings.NewReader(body), contentType)
		case "PATCH":
			client.Patch(path, strings.NewReader(body), contentType)
		}
	})
}

func registerResponseSteps(suite bdd.StepRegistrar, current *clientHolder) {
	suite.AddStep(`^the response status should be (\d+)$`, func(t bdd.StepTest, ctx bdd.Context, code int) {
		current.get().StatusIs(code)
	})

	suite.AddStep(`^I should see "([^"]+)"$`, func(t bdd.StepTest, ctx bdd.Context, text string) {
		current.get().See(text)
	})

	suite.AddStep(`^I should not see "([^"]+)"$`, func(t bdd.StepTest, ctx bdd.Context, text string) {
		current.get().NotSee(text)
	})

	suite.AddStep(`^the response header "([^"]+)" should be "([^"]*)"$`, func(t bdd.StepTest, ctx bdd.Context, name, value string) {
		current.get().HeaderIs(name, value)
	})

	suite.AddStep(`^I should be redirected to "([^"]+)"$`, func(t bdd.StepTest, ctx bdd.Context, path string) {
		current.get().LocationIs(path)
	})
}

func registerDOMSteps(suite bdd.StepRegistrar, current *clientHolder) {
	suite.AddStep(`^"([^"]+)" should exist$`, func(t bdd.StepTest, ctx bdd.Context, selector string) {
		current.get().Find(selector).Exists()
	})

	suite.AddStep(`^"([^"]+)" should not exist$`, func(t bdd.StepTest, ctx bdd.Context, selector string) {
		current.get().Find(selector).DoesNotExist()
	})

	suite.AddStep(`^"([^"]+)" should have text "([^"]+)"$`, func(t bdd.StepTest, ctx bdd.Context, selector, text string) {
		current.get().Find(selector).HasText(text)
	})

	suite.AddStep(`^"([^"]+)" should have exact text "([^"]+)"$`, func(t bdd.StepTest, ctx bdd.Context, selector, text string) {
		current.get().Find(selector).HasExactText(text)
	})

	suite.AddStep(`^"([^"]+)" should have class "([^"]+)"$`, func(t bdd.StepTest, ctx bdd.Context, selector, class string) {
		current.get().Find(selector).HasClass(class)
	})

	suite.AddStep(`^"([^"]+)" should have attribute "([^"]+)"$`, func(t bdd.StepTest, ctx bdd.Context, selector, attr string) {
		current.get().Find(selector).HasAttribute(attr)
	})

	suite.AddStep(`^"([^"]+)" should have attribute "([^"]+)" = "([^"]*)"$`, func(t bdd.StepTest, ctx bdd.Context, selector, attr, value string) {
		current.get().Find(selector).HasAttributeValue(attr, value)
	})

	suite.AddStep(`^there should be (\d+) elements? matching "([^"]+)"$`, func(t bdd.StepTest, ctx bdd.Context, n int, selector string) {
		current.get().Find(selector).Count(n)
	})

	suite.AddStep(`^there should be no elements matching "([^"]+)"$`, func(t bdd.StepTest, ctx bdd.Context, selector string) {
		current.get().Find(selector).DoesNotExist()
	})
}

// clientHolder is the closure state that gives every step access to
// the suite's Client, built lazily via factory on first use.
type clientHolder struct {
	factory func() *webtest.Client
	client  *webtest.Client
}

func (h *clientHolder) get() *webtest.Client {
	if h.client == nil {
		h.client = h.factory()
	}

	return h.client
}

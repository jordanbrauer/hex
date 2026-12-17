// Package browser wires a hex/webtest/browser Driver into a hex/bdd suite
// with the same Gherkin vocabulary as hex/webtest/bdd plus explicit
// browser-only steps.
//
// The portable steps mirror the HTTP tier: visit/get a path, assert response
// status, see/not-see text, and assert DOM selections. Browser-only steps
// cover clicking, waiting for visible elements, filling fields, submitting
// forms, running JavaScript, dialogs, screenshots, and element HTML. Each
// browser-only step checks the driver's declared Capabilities first; when a
// capability is missing the step skips with a clear message instead of
// failing, and real browser errors report the path and a bounded dump.
//
// HTTP-only steps from hex/webtest/bdd (raw request bodies, headers, DELETE)
// are not registered: a browser drives a page, not a raw HTTP client.
//
// Usage:
//
//	suite := bdd.NewSuiteFS(t, features, "testdata/features/*.feature")
//	driver, err := chromedp.New(t, chromedp.WithBaseURL(base))
//	if errors.Is(err, chromedp.ErrBrowserUnavailable) {
//	    t.Skip(err)
//	}
//	if err != nil {
//	    t.Fatal(err)
//	}
//	webtestbddbrowser.Register(suite, func() browser.Driver { return driver })
//	suite.Run()
package browser

import (
	"errors"
	"net/url"
	"strings"

	"github.com/cucumber/messages/go/v28"

	"github.com/jordanbrauer/hex/bdd"
	"github.com/jordanbrauer/hex/webtest/browser"
)

// Register attaches the standard browser-tier step vocabulary to suite.
// factory is invoked lazily, once per suite, to build the Driver bound to the
// browser under test; every scenario in the suite shares it.
func Register(suite bdd.StepRegistrar, factory func() browser.Driver) {
	current := &driverHolder{factory: factory}

	registerNavigationSteps(suite, current)
	registerResponseSteps(suite, current)
	registerDOMSteps(suite, current)
	registerFormSteps(suite, current)
	registerBrowserOnlySteps(suite, current)
}

func registerNavigationSteps(suite bdd.StepRegistrar, current *driverHolder) {
	suite.AddStep(`^I visit "([^"]+)"$`, func(t bdd.StepTest, ctx bdd.Context, path string) {
		current.get().Visit(path)
	})

	suite.AddStep(`^I get "([^"]+)"$`, func(t bdd.StepTest, ctx bdd.Context, path string) {
		current.get().Visit(path)
	})
}

func registerResponseSteps(suite bdd.StepRegistrar, current *driverHolder) {
	suite.AddStep(`^the response status should be (\d+)$`, func(t bdd.StepTest, ctx bdd.Context, code int) {
		driver := current.get()

		if got := driver.Status(); got != code {
			t.Fatalf("%s: status = %d, want %d\n%s", driver.CurrentPath(), got, code, driver.Dump())
		}
	})

	suite.AddStep(`^I should see "([^"]+)"$`, func(t bdd.StepTest, ctx bdd.Context, text string) {
		current.get().AssertSee(text)
	})

	suite.AddStep(`^I should not see "([^"]+)"$`, func(t bdd.StepTest, ctx bdd.Context, text string) {
		current.get().AssertNotSee(text)
	})
}

func registerDOMSteps(suite bdd.StepRegistrar, current *driverHolder) {
	suite.AddStep(`^"([^"]+)" should exist$`, func(t bdd.StepTest, ctx bdd.Context, selector string) {
		current.get().Query(selector).Exists()
	})

	suite.AddStep(`^"([^"]+)" should not exist$`, func(t bdd.StepTest, ctx bdd.Context, selector string) {
		current.get().Query(selector).DoesNotExist()
	})

	suite.AddStep(`^"([^"]+)" should have text "([^"]+)"$`, func(t bdd.StepTest, ctx bdd.Context, selector, text string) {
		current.get().Query(selector).HasText(text)
	})

	suite.AddStep(`^"([^"]+)" should have exact text "([^"]+)"$`, func(t bdd.StepTest, ctx bdd.Context, selector, text string) {
		current.get().Query(selector).HasExactText(text)
	})

	suite.AddStep(`^"([^"]+)" should have class "([^"]+)"$`, func(t bdd.StepTest, ctx bdd.Context, selector, class string) {
		current.get().Query(selector).HasClass(class)
	})

	suite.AddStep(`^"([^"]+)" should have attribute "([^"]+)"$`, func(t bdd.StepTest, ctx bdd.Context, selector, attr string) {
		current.get().Query(selector).HasAttribute(attr)
	})

	suite.AddStep(`^"([^"]+)" should have attribute "([^"]+)" = "([^"]*)"$`, func(t bdd.StepTest, ctx bdd.Context, selector, attr, value string) {
		current.get().Query(selector).HasAttributeValue(attr, value)
	})

	suite.AddStep(`^there should be (\d+) elements? matching "([^"]+)"$`, func(t bdd.StepTest, ctx bdd.Context, n int, selector string) {
		current.get().Query(selector).Count(n)
	})

	suite.AddStep(`^there should be no elements matching "([^"]+)"$`, func(t bdd.StepTest, ctx bdd.Context, selector string) {
		current.get().Query(selector).DoesNotExist()
	})
}

func registerFormSteps(suite bdd.StepRegistrar, current *driverHolder) {
	suite.AddStep(`^I submit the form "([^"]+)"$`, func(t bdd.StepTest, ctx bdd.Context, selector string) {
		current.get().SubmitForm(selector, nil)
	})

	suite.AddStep(`^I submit the form "([^"]+)" with:$`, func(t bdd.StepTest, ctx bdd.Context, selector string, table messages.DataTable) {
		current.get().SubmitForm(selector, tableValues(t, table))
	})
}

func registerBrowserOnlySteps(suite bdd.StepRegistrar, current *driverHolder) {
	suite.AddStep(`^I click "([^"]+)"$`, func(t bdd.StepTest, ctx bdd.Context, selector string) {
		driver := current.get()

		runAction(t, driver, browser.CapabilityInteractions, func() error {
			return driver.Click(selector)
		})
	})

	suite.AddStep(`^I wait for "([^"]+)"$`, func(t bdd.StepTest, ctx bdd.Context, selector string) {
		driver := current.get()

		runAction(t, driver, browser.CapabilityWaitFor, func() error {
			return driver.WaitFor(selector)
		})
	})

	suite.AddStep(`^I fill "([^"]+)" with "([^"]*)"$`, func(t bdd.StepTest, ctx bdd.Context, selector, value string) {
		driver := current.get()

		runAction(t, driver, browser.CapabilityInteractions, func() error {
			return driver.Fill(selector, value)
		})
	})

	suite.AddStep(`^I evaluate script:$`, func(t bdd.StepTest, ctx bdd.Context, script string) {
		driver := current.get()

		runAction(t, driver, browser.CapabilityJavaScript, func() error {
			_, err := driver.Evaluate(script)

			return err
		})
	})

	suite.AddStep(`^I accept the browser dialog$`, func(t bdd.StepTest, ctx bdd.Context) {
		driver := current.get()

		runAction(t, driver, browser.CapabilityDialogs, func() error {
			return driver.HandleDialog(true)
		})
	})

	suite.AddStep(`^I dismiss the browser dialog$`, func(t bdd.StepTest, ctx bdd.Context) {
		driver := current.get()

		runAction(t, driver, browser.CapabilityDialogs, func() error {
			return driver.HandleDialog(false)
		})
	})

	suite.AddStep(`^I take a screenshot$`, func(t bdd.StepTest, ctx bdd.Context) {
		driver := current.get()

		runAction(t, driver, browser.CapabilityScreenshot, func() error {
			_, err := driver.Screenshot()

			return err
		})
	})

	suite.AddStep(`^"([^"]+)" should have HTML containing "([^"]+)"$`, func(t bdd.StepTest, ctx bdd.Context, selector, text string) {
		driver := current.get()

		if err := driver.Capabilities().Require(browser.CapabilityHTML); err != nil {
			t.Skipf("%v", err)

			return
		}

		html, err := driver.QueryElement(selector).HTML()
		if err != nil {
			if errors.Is(err, browser.ErrUnsupportedCapability) {
				t.Skipf("%v", err)

				return
			}

			t.Fatalf("%s: %v\n%s", driver.CurrentPath(), err, driver.Dump())
		}

		if !strings.Contains(html, text) {
			t.Fatalf("%s: %q HTML missing %q\n%s", driver.CurrentPath(), selector, text, driver.Dump())
		}
	})
}

func tableValues(t bdd.StepTest, table messages.DataTable) url.Values {
	t.Helper()

	form := url.Values{}

	for i, row := range table.Rows {
		if len(row.Cells) != 2 {
			t.Fatalf("form row %d: want 2 cells (field, value), got %d", i+1, len(row.Cells))
		}

		form.Set(row.Cells[0].Value, row.Cells[1].Value)
	}

	return form
}

func runAction(t bdd.StepTest, driver browser.Driver, capability browser.Capability, action func() error) {
	t.Helper()

	if err := driver.Capabilities().Require(capability); err != nil {
		t.Skipf("%v", err)

		return
	}

	if err := action(); err != nil {
		if errors.Is(err, browser.ErrUnsupportedCapability) {
			t.Skipf("%v", err)

			return
		}

		t.Fatalf("%s: %v\n%s", driver.CurrentPath(), err, driver.Dump())
	}
}

type driverHolder struct {
	factory func() browser.Driver
	driver  browser.Driver
}

func (h *driverHolder) get() browser.Driver {
	if h.driver == nil {
		h.driver = h.factory()
	}

	return h.driver
}

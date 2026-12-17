package browser_test

import (
	"errors"
	"fmt"
	"net/url"
	"testing"

	"github.com/jordanbrauer/hex/webtest"
	"github.com/jordanbrauer/hex/webtest/browser"
)

func TestCapabilities_reportsSupportedOperationsInStableOrder(t *testing.T) {
	all := browser.Capabilities{
		WaitFor:      true,
		Interactions: true,
		JavaScript:   true,
		Dialogs:      true,
		Screenshot:   true,
		HTML:         true,
	}

	want := []browser.Capability{
		browser.CapabilityWaitFor,
		browser.CapabilityInteractions,
		browser.CapabilityJavaScript,
		browser.CapabilityDialogs,
		browser.CapabilityScreenshot,
		browser.CapabilityHTML,
	}

	if got := fmt.Sprint(all.List()); got != fmt.Sprint(want) {
		t.Errorf("List() = %v, want %v", got, want)
	}

	for _, cap := range want {
		if !all.Supports(cap) {
			t.Errorf("Supports(%q) = false, want true", cap)
		}

		if err := all.Require(cap); err != nil {
			t.Errorf("Require(%q) = %v, want nil", cap, err)
		}
	}

	var none browser.Capabilities
	if got := none.List(); len(got) != 0 {
		t.Errorf("zero Capabilities List() = %v, want empty", got)
	}

	if none.Supports(browser.Capability("unknown")) {
		t.Error("zero Capabilities unexpectedly supports unknown capability")
	}

	err := none.Require(browser.CapabilityInteractions)
	if !errors.Is(err, browser.ErrUnsupportedCapability) {
		t.Fatalf("Require error = %v, want ErrUnsupportedCapability", err)
	}
}

func TestDefaultOptions_headlessWithTimeout(t *testing.T) {
	opts := browser.DefaultOptions()

	if !opts.Headless {
		t.Error("DefaultOptions().Headless = false, want true")
	}

	if opts.Timeout <= 0 {
		t.Errorf("DefaultOptions().Timeout = %v, want positive", opts.Timeout)
	}
}

func TestPage_runsPortablePageObjectsAndBrowserOperations(t *testing.T) {
	driver := newRecordingDriver()
	driver.caps = browser.Capabilities{
		WaitFor:      true,
		Interactions: true,
		JavaScript:   true,
		Dialogs:      true,
		Screenshot:   true,
		HTML:         true,
	}

	// The same page-object constructor accepts any webtest.Driver; a browser
	// driver satisfies it because browser.Driver embeds the portable seam.
	var portable webtest.Driver = driver
	base := webtest.NewPage(portable, "/widgets", "main")
	base.Visit().Fill("name", "Widget").SubmitForm(".editor")
	base.Find("h1").HasText("Widgets")
	base.See("ready").NotSee("missing")

	page := browser.NewPage(driver, "/widgets", "main")

	if page.Path() != "/widgets" || page.Root() != "main" {
		t.Errorf("Path/Root = %q/%q, want /widgets/main", page.Path(), page.Root())
	}

	if page.Driver() != driver {
		t.Error("Driver() did not return the backing driver")
	}

	if !page.Capabilities().Supports(browser.CapabilityInteractions) {
		t.Error("Capabilities() missing Interactions")
	}

	page.Component(".cards").Find("h2").HasText("Card")

	if err := page.Find("button").Click(); err != nil {
		t.Fatalf("click element: %v", err)
	}

	if err := page.Find("input").Fill("value"); err != nil {
		t.Fatalf("fill element: %v", err)
	}

	if err := page.WaitFor(".ready"); err != nil {
		t.Fatalf("wait for page selector: %v", err)
	}

	if err := page.Click(".submit"); err != nil {
		t.Fatalf("click page selector: %v", err)
	}

	if _, err := page.Evaluate("1 + 1"); err != nil {
		t.Fatalf("evaluate: %v", err)
	}

	if _, err := page.Screenshot(); err != nil {
		t.Fatalf("screenshot: %v", err)
	}

	if _, err := page.HTML(); err != nil {
		t.Fatalf("html: %v", err)
	}

	if err := page.HandleDialog(true); err != nil {
		t.Fatalf("handle dialog: %v", err)
	}

	wantQueries := []string{"main h1", ".cards h2", "main button", "main input", "main .ready", "main .submit"}
	if fmt.Sprint(driver.queries) != fmt.Sprint(wantQueries) {
		t.Errorf("queries = %v, want %v", driver.queries, wantQueries)
	}

	if len(driver.clicks) != 2 {
		t.Errorf("clicks = %v, want 2 (element click + page click)", driver.clicks)
	}

	if len(driver.fills) != 1 || driver.fills[0] != "main input=value" {
		t.Errorf("fills = %v, want [main input=value]", driver.fills)
	}

	if len(driver.waits) != 1 || driver.waits[0] != "main .ready" {
		t.Errorf("waits = %v, want [main .ready]", driver.waits)
	}

	if fmt.Sprint(driver.visited) != "[/widgets]" {
		t.Errorf("visited = %v, want [/widgets]", driver.visited)
	}

	if len(driver.submitted) != 1 || driver.submitted[0].selector != ".editor" || driver.submitted[0].form.Get("name") != "Widget" {
		t.Errorf("submitted = %+v, want .editor with name Widget", driver.submitted)
	}

	if driver.evaluated != "1 + 1" || !driver.screenshotted || !driver.readHTML || !driver.handledDialog {
		t.Errorf("browser operations not forwarded: eval=%q screenshot=%v html=%v dialog=%v",
			driver.evaluated, driver.screenshotted, driver.readHTML, driver.handledDialog)
	}
}

func TestPage_capabilityGatingReturnsSentinel(t *testing.T) {
	driver := newRecordingDriver()
	driver.caps = browser.Capabilities{}

	page := browser.NewPage(driver, "/widgets", "")

	if err := page.Click("button"); !errors.Is(err, browser.ErrUnsupportedCapability) {
		t.Errorf("Click error = %v, want ErrUnsupportedCapability", err)
	}

	if err := page.WaitFor(".ready"); !errors.Is(err, browser.ErrUnsupportedCapability) {
		t.Errorf("WaitFor error = %v, want ErrUnsupportedCapability", err)
	}

	if _, err := page.Screenshot(); !errors.Is(err, browser.ErrUnsupportedCapability) {
		t.Errorf("Screenshot error = %v, want ErrUnsupportedCapability", err)
	}

	if _, err := page.Find("h1").HTML(); !errors.Is(err, browser.ErrUnsupportedCapability) {
		t.Errorf("HTML error = %v, want ErrUnsupportedCapability", err)
	}
}

type submittedForm struct {
	selector string
	form     url.Values
}

type recordingDriver struct {
	caps browser.Capabilities

	visited   []string
	path      string
	queries   []string
	clicks    []string
	fills     []string
	waits     []string
	seen      []string
	notSeen   []string
	submitted []submittedForm

	evaluated     string
	screenshotted bool
	readHTML      bool
	handledDialog bool
}

var _ browser.Driver = (*recordingDriver)(nil)

func newRecordingDriver() *recordingDriver {
	return &recordingDriver{caps: browser.Capabilities{WaitFor: true, Interactions: true, JavaScript: true, Dialogs: true, Screenshot: true, HTML: true}}
}

func (d *recordingDriver) Visit(path string) {
	d.visited = append(d.visited, path)
	d.path = path
}

func (d *recordingDriver) CurrentPath() string                { return d.path }
func (d *recordingDriver) Status() int                        { return 200 }
func (d *recordingDriver) Body() string                       { return "ready" }
func (d *recordingDriver) AssertSee(text string)              { d.seen = append(d.seen, text) }
func (d *recordingDriver) AssertNotSee(text string)           { d.notSeen = append(d.notSeen, text) }
func (d *recordingDriver) Capabilities() browser.Capabilities { return d.caps }
func (d *recordingDriver) Options() browser.Options           { return browser.DefaultOptions() }
func (d *recordingDriver) Dump() string                       { return "dump" }

func (d *recordingDriver) Query(selector string) webtest.Element {
	return d.QueryElement(selector)
}

func (d *recordingDriver) QueryElement(selector string) browser.Element {
	d.queries = append(d.queries, selector)

	return &recordingElement{driver: d, selector: selector}
}

func (d *recordingDriver) WaitFor(selector string) error {
	if err := d.caps.Require(browser.CapabilityWaitFor); err != nil {
		return err
	}

	d.waits = append(d.waits, selector)

	return nil
}

func (d *recordingDriver) Click(selector string) error {
	if err := d.caps.Require(browser.CapabilityInteractions); err != nil {
		return err
	}

	d.clicks = append(d.clicks, selector)

	return nil
}

func (d *recordingDriver) Fill(selector, value string) error {
	if err := d.caps.Require(browser.CapabilityInteractions); err != nil {
		return err
	}

	d.fills = append(d.fills, selector+"="+value)

	return nil
}

func (d *recordingDriver) Evaluate(script string) (any, error) {
	if err := d.caps.Require(browser.CapabilityJavaScript); err != nil {
		return nil, err
	}

	d.evaluated = script

	return nil, nil
}

func (d *recordingDriver) Screenshot() ([]byte, error) {
	if err := d.caps.Require(browser.CapabilityScreenshot); err != nil {
		return nil, err
	}

	d.screenshotted = true

	return []byte("png"), nil
}

func (d *recordingDriver) HTML() (string, error) {
	if err := d.caps.Require(browser.CapabilityHTML); err != nil {
		return "", err
	}

	d.readHTML = true

	return "<html></html>", nil
}

func (d *recordingDriver) HandleDialog(bool) error {
	if err := d.caps.Require(browser.CapabilityDialogs); err != nil {
		return err
	}

	d.handledDialog = true

	return nil
}

func (d *recordingDriver) SubmitForm(selector string, form url.Values) {
	copied := url.Values{}
	for name, values := range form {
		copied[name] = append([]string(nil), values...)
	}

	d.submitted = append(d.submitted, submittedForm{selector: selector, form: copied})
}

type recordingElement struct {
	driver   *recordingDriver
	selector string
}

var _ browser.Element = (*recordingElement)(nil)

func (e *recordingElement) Exists() webtest.Element             { return e }
func (e *recordingElement) DoesNotExist() webtest.Element       { return e }
func (e *recordingElement) Count(int) webtest.Element           { return e }
func (e *recordingElement) HasText(string) webtest.Element      { return e }
func (e *recordingElement) HasExactText(string) webtest.Element { return e }
func (e *recordingElement) HasClass(string) webtest.Element     { return e }
func (e *recordingElement) HasAttribute(string) webtest.Element { return e }
func (e *recordingElement) HasAttributeValue(string, string) webtest.Element {
	return e
}
func (e *recordingElement) Attr(string) string { return "" }
func (e *recordingElement) Text() string       { return "" }
func (e *recordingElement) Find(selector string) webtest.Element {
	return &recordingElement{driver: e.driver, selector: e.selector + " " + selector}
}
func (e *recordingElement) First() webtest.Element  { return e }
func (e *recordingElement) Nth(int) webtest.Element { return e }

func (e *recordingElement) WaitFor() error {
	return e.driver.WaitFor(e.selector)
}

func (e *recordingElement) Click() error {
	return e.driver.Click(e.selector)
}

func (e *recordingElement) Fill(value string) error {
	return e.driver.Fill(e.selector, value)
}

func (e *recordingElement) HTML() (string, error) {
	if err := e.driver.caps.Require(browser.CapabilityHTML); err != nil {
		return "", err
	}

	return "<" + e.selector + ">", nil
}

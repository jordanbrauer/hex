package chromedp

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/chromedp/chromedp"

	"github.com/jordanbrauer/hex/webtest"
	"github.com/jordanbrauer/hex/webtest/browser"
)

type element struct {
	driver   *Driver
	selector string
	expr     string
}

var _ browser.Element = (*element)(nil)

func evalValue[T any](d *Driver, expr string) (T, error) {
	ctx, cancel := d.actionContext()
	defer cancel()

	return chromedp.Run(ctx, chromedp.Evaluate[T](expr))
}

func (e *element) firstExpr() string {
	return "(" + e.expr + ")[0]"
}

func (e *element) count() (int, error) {
	return evalValue[int](e.driver, "("+e.expr+").length")
}

func (e *element) text() (string, error) {
	expr := "(function(nodes){ let out = ''; for (const el of nodes) out += (el.textContent || ''); return out; })(" + e.expr + ")"

	return evalValue[string](e.driver, expr)
}

func (e *element) attribute(name string) (string, bool, error) {
	expr := "(function(nodes, name){ if (nodes.length === 0 || !nodes[0].hasAttribute(name)) return null; return nodes[0].getAttribute(name); })(" +
		e.expr + ", " + jsString(name) + ")"

	value, err := evalValue[*string](e.driver, expr)
	if err != nil {
		return "", false, err
	}

	if value == nil {
		return "", false, nil
	}

	return *value, true, nil
}

// Exists asserts at least one element matches the selector.
func (e *element) Exists() webtest.Element {
	e.driver.t.Helper()

	count, err := e.count()
	if err != nil {
		e.driver.failf("%q: evaluate selector: %v", e.selector, err)

		return e
	}

	if count == 0 {
		e.driver.failf("%q not found in response", e.selector)
	}

	return e
}

// DoesNotExist asserts no elements match the selector.
func (e *element) DoesNotExist() webtest.Element {
	e.driver.t.Helper()

	count, err := e.count()
	if err != nil {
		e.driver.failf("%q: evaluate selector: %v", e.selector, err)

		return e
	}

	if count != 0 {
		e.driver.failf("%q found in response (expected absent)", e.selector)
	}

	return e
}

// Count asserts the selection contains exactly n elements.
func (e *element) Count(n int) webtest.Element {
	e.driver.t.Helper()

	count, err := e.count()
	if err != nil {
		e.driver.failf("%q: evaluate selector: %v", e.selector, err)

		return e
	}

	if count != n {
		e.driver.failf("%q count = %d, want %d", e.selector, count, n)
	}

	return e
}

// HasText asserts the selected elements' combined text contains substring.
func (e *element) HasText(substring string) webtest.Element {
	e.driver.t.Helper()

	text, err := e.text()
	if err != nil {
		e.driver.failf("%q: evaluate selector: %v", e.selector, err)

		return e
	}

	if !strings.Contains(text, substring) {
		e.driver.failf("%q text missing %q", e.selector, substring)
	}

	return e
}

// HasExactText asserts the selected elements' trimmed combined text equals want.
func (e *element) HasExactText(want string) webtest.Element {
	e.driver.t.Helper()

	text, err := e.text()
	if err != nil {
		e.driver.failf("%q: evaluate selector: %v", e.selector, err)

		return e
	}

	if got := strings.TrimSpace(text); got != want {
		e.driver.failf("%q text = %q, want %q", e.selector, got, want)
	}

	return e
}

// HasClass asserts any matched element has the CSS class.
func (e *element) HasClass(class string) webtest.Element {
	e.driver.t.Helper()

	expr := "(function(nodes, cls){ for (const el of nodes) { if (el.classList && el.classList.contains(cls)) return true; } return false; })(" +
		e.expr + ", " + jsString(class) + ")"

	ok, err := evalValue[bool](e.driver, expr)
	if err != nil {
		e.driver.failf("%q: evaluate selector: %v", e.selector, err)

		return e
	}

	if !ok {
		e.driver.failf("%q missing class %q", e.selector, class)
	}

	return e
}

// HasAttribute asserts the first matched element has attribute name.
func (e *element) HasAttribute(name string) webtest.Element {
	e.driver.t.Helper()

	if _, exists, err := e.attribute(name); err != nil {
		e.driver.failf("%q: evaluate selector: %v", e.selector, err)
	} else if !exists {
		e.driver.failf("%q missing attribute %q", e.selector, name)
	}

	return e
}

// HasAttributeValue asserts the first matched element's attribute equals want.
func (e *element) HasAttributeValue(name, want string) webtest.Element {
	e.driver.t.Helper()

	got, exists, err := e.attribute(name)
	if err != nil {
		e.driver.failf("%q: evaluate selector: %v", e.selector, err)

		return e
	}

	if !exists {
		e.driver.failf("%q missing attribute %q", e.selector, name)

		return e
	}

	if got != want {
		e.driver.failf("%q attribute %q = %q, want %q", e.selector, name, got, want)
	}

	return e
}

// Attr returns the named attribute of the first matched element, or "".
func (e *element) Attr(name string) string {
	e.driver.t.Helper()

	value, _, err := e.attribute(name)
	if err != nil {
		return ""
	}

	return value
}

// Text returns the combined text content of the matched elements.
func (e *element) Text() string {
	e.driver.t.Helper()

	text, err := e.text()
	if err != nil {
		return ""
	}

	return text
}

// Find scopes a descendant query inside the current selection.
func (e *element) Find(selector string) webtest.Element {
	expr := "Array.from(" + e.expr + ").flatMap(function (el) { return Array.from(el.querySelectorAll(" + jsString(selector) + ")); })"

	return &element{
		driver:   e.driver,
		selector: e.selector + " " + selector,
		expr:     expr,
	}
}

// First narrows the selection to the first matched element.
func (e *element) First() webtest.Element {
	return &element{
		driver:   e.driver,
		selector: e.selector + " (first)",
		expr:     "(" + e.expr + ").slice(0, 1)",
	}
}

// Nth narrows the selection to the nth (0-indexed) matched element.
func (e *element) Nth(n int) webtest.Element {
	expr := "(function(nodes, n){ const i = n < 0 ? nodes.length + n : n; return i >= 0 && i < nodes.length ? [nodes[i]] : []; })(" +
		e.expr + ", " + strconv.Itoa(n) + ")"

	return &element{
		driver:   e.driver,
		selector: e.selector,
		expr:     expr,
	}
}

// WaitFor waits until the first matching element exists and is visible.
func (e *element) WaitFor() error {
	if err := e.driver.caps.Require(browser.CapabilityWaitFor); err != nil {
		return err
	}

	ctx, cancel := e.driver.actionContext()
	defer cancel()

	if err := chromedp.Do(ctx, chromedp.WaitVisible(chromedp.JSPath(e.firstExpr()))); err != nil {
		return fmt.Errorf("wait for %q: %w", e.selector, err)
	}

	return nil
}

// Click clicks the first matching element through the browser.
func (e *element) Click() error {
	if err := e.driver.caps.Require(browser.CapabilityInteractions); err != nil {
		return err
	}

	ctx, cancel := e.driver.actionContext()
	defer cancel()

	if err := chromedp.Do(ctx, chromedp.Click(chromedp.JSPath(e.firstExpr()))); err != nil {
		return fmt.Errorf("click %q: %w", e.selector, err)
	}

	return nil
}

// Fill sets value on the first matching element and dispatches input/change
// events.
func (e *element) Fill(value string) error {
	if err := e.driver.caps.Require(browser.CapabilityInteractions); err != nil {
		return err
	}

	expr := `(function(nodes, value) {
  const el = nodes[0];
  if (!el) throw new Error('selector matched no elements');
  el.focus();
  if (el.isContentEditable) {
    el.textContent = value;
  } else if (el.type === 'checkbox' || el.type === 'radio') {
    el.checked = value === 'true' || value === '1';
  } else {
    el.value = value;
  }
  el.dispatchEvent(new Event('input', {bubbles: true}));
  el.dispatchEvent(new Event('change', {bubbles: true}));
  return true;
})(` + e.expr + `, ` + jsString(value) + `)`

	ok, err := evalValue[bool](e.driver, expr)
	if err != nil {
		return fmt.Errorf("fill %q: %w", e.selector, err)
	}

	if !ok {
		return fmt.Errorf("fill %q: no element matched", e.selector)
	}

	return nil
}

// HTML returns the first matching element's outer HTML.
func (e *element) HTML() (string, error) {
	if err := e.driver.caps.Require(browser.CapabilityHTML); err != nil {
		return "", err
	}

	expr := "(function(nodes){ return nodes.length > 0 ? nodes[0].outerHTML : null; })(" + e.expr + ")"

	value, err := evalValue[*string](e.driver, expr)
	if err != nil {
		return "", fmt.Errorf("html %q: %w", e.selector, err)
	}

	if value == nil {
		return "", fmt.Errorf("html %q: selector matched no elements", e.selector)
	}

	return *value, nil
}

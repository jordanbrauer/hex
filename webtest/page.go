package webtest

import (
	"net/http"
	"net/url"
	"strings"

	"github.com/PuerkitoBio/goquery"
)

// Driver is the transport-agnostic seam that Page and reusable page actions
// run against. Client implements Driver for the in-process HTTP tier; a
// browser driver can later implement the same vocabulary so one page object
// targets either tier. The interface deliberately uses only transport-neutral
// types — no goquery values cross the seam.
type Driver interface {
	// Visit navigates to path, replacing the driver's current page state.
	Visit(path string)
	// CurrentPath returns the path of the most recent navigation or request.
	CurrentPath() string
	// Status returns the last response status code.
	Status() int
	// Body returns the last response body as a string.
	Body() string
	// Query returns a portable element query for selector.
	Query(selector string) Element
	// AssertSee asserts the last response contains text.
	AssertSee(text string)
	// AssertNotSee asserts the last response does not contain text.
	AssertNotSee(text string)
	// SubmitForm submits the form matching formSelector (or the current page
	// when formSelector is empty) with form values.
	SubmitForm(formSelector string, form url.Values)
}

// Element is the portable query/assertion surface Page.Find returns. It
// mirrors Selection without exposing goquery types, so browser and Lua
// adapters can implement the same vocabulary. Callers needing the raw
// goquery escape hatch use Client.Find or Client.Doc directly.
type Element interface {
	Exists() Element
	DoesNotExist() Element
	Count(n int) Element
	HasText(substring string) Element
	HasExactText(want string) Element
	HasClass(class string) Element
	HasAttribute(name string) Element
	HasAttributeValue(name, want string) Element
	Attr(name string) string
	Text() string
	Find(selector string) Element
	First() Element
	Nth(n int) Element
}

// Page is a small page-object/component helper over a Driver. Path is the
// page's URL path, Root optionally scopes Find to a CSS selector, and Fill
// and Submit collect and submit form values. Page is not a class or registry
// DSL: page objects are ordinary Go structs or functions composing a Page,
// and components are Pages with a narrower Root.
type Page struct {
	driver Driver
	path   string
	root   string
	form   url.Values
}

// NewPage returns a Page bound to driver for path, optionally scoped to the
// CSS selector root. A blank root searches the whole document. Client
// implements Driver, so NewPage(client, "/notes", "main") works for the HTTP
// tier; browser drivers satisfy the same interface later.
func NewPage(driver Driver, path, root string) *Page {
	return &Page{driver: driver, path: path, root: root}
}

// Path returns the page's configured URL path.
func (p *Page) Path() string { return p.path }

// Root returns the page's configured root selector, empty when unscoped.
func (p *Page) Root() string { return p.root }

// Component returns a new Page over the same driver and path scoped to root.
// It is the page-component helper: a component is a Page with a narrower root
// selector, so reusable component methods compose ordinary Page helpers.
func (p *Page) Component(root string) *Page {
	return &Page{driver: p.driver, path: p.path, root: root}
}

// Visit navigates the driver to the page's path and returns p for chaining.
// Pending filled fields are reset.
func (p *Page) Visit() *Page {
	p.form = nil
	p.driver.Visit(p.path)

	return p
}

// Find returns a portable Element query scoped under the page's root selector.
// When the page has a root, a blank selector queries that root itself; when
// unscoped, selector is passed through to the driver.
func (p *Page) Find(selector string) Element {
	switch {
	case p.root == "":
		return p.driver.Query(selector)
	case selector == "":
		return p.driver.Query(p.root)
	default:
		return p.driver.Query(p.root + " " + selector)
	}
}

// Fill records a form field value keyed by the field's name attribute for the
// next Submit or SubmitForm. It returns p for chaining.
func (p *Page) Fill(field, value string) *Page {
	if p.form == nil {
		p.form = url.Values{}
	}

	p.form.Set(field, value)

	return p
}

// Submit submits the filled fields as a url-encoded form to the page's path
// and returns p. It is shorthand for SubmitForm with an empty form selector.
func (p *Page) Submit() *Page {
	return p.SubmitForm("")
}

// SubmitForm submits the filled fields through the form matched by
// formSelector, letting the driver resolve the form's action and method.
// Pending filled fields are reset. An empty formSelector posts to the current
// page path.
func (p *Page) SubmitForm(formSelector string) *Page {
	form := url.Values{}
	for name, values := range p.form {
		form[name] = append([]string(nil), values...)
	}

	p.form = nil
	p.driver.SubmitForm(formSelector, form)

	return p
}

// See asserts the current response contains text and returns p for chaining.
func (p *Page) See(text string) *Page {
	p.driver.AssertSee(text)

	return p
}

// NotSee asserts the current response does not contain text and returns p for
// chaining.
func (p *Page) NotSee(text string) *Page {
	p.driver.AssertNotSee(text)

	return p
}

var _ Driver = (*Client)(nil)

// Visit navigates to path and replaces the last response. It is the Driver
// navigation method behind Page.Visit; Get is the chainable direct client
// spelling.
func (c *Client) Visit(path string) { c.Get(path) }

// CurrentPath returns the path passed to the most recent request, or an empty
// string before any request has been sent. It is the requested path, not a
// redirect target.
func (c *Client) CurrentPath() string { return c.lastPath }

// Query returns the portable Element view of Find(selector). Use Find when
// the goquery-backed Selection and its Underlying escape hatch are needed.
func (c *Client) Query(selector string) Element {
	return selectionElement{sel: c.Find(selector)}
}

// AssertSee asserts the last response body contains text without returning a
// chainable client. It satisfies Driver.
func (c *Client) AssertSee(text string) { c.See(text) }

// AssertNotSee asserts the last response body does not contain text without
// returning a chainable client. It satisfies Driver.
func (c *Client) AssertNotSee(text string) { c.NotSee(text) }

// SubmitForm submits form values through the HTTP client. With an empty
// formSelector it POSTs the values to the path of the last request. With a
// selector it resolves the matched form (or the form containing the matched
// element), collects its default fields, overlays form, and sends the form's
// action and method (GET or POST). It is the HTTP implementation of Driver
// used by Page.Submit and Page.SubmitForm.
func (c *Client) SubmitForm(formSelector string, form url.Values) {
	c.t.Helper()
	c.requireResp()

	method := http.MethodPost
	path := c.lastPath

	values := url.Values{}
	for name, vals := range form {
		values[name] = append([]string(nil), vals...)
	}

	if formSelector != "" {
		formNode := c.formNode(formSelector)

		// HTML forms default to GET when no method attribute is present.
		method = http.MethodGet

		if action, ok := formNode.Attr("action"); ok && action != "" {
			path = action
		}

		if attr, ok := formNode.Attr("method"); ok && attr != "" {
			method = strings.ToUpper(attr)
		}

		if method != http.MethodGet && method != http.MethodPost {
			c.t.Fatalf("webtest: submit form %q: unsupported method %q", formSelector, method)
		}

		defaults := formFields(formNode)
		for name, vals := range values {
			defaults[name] = vals
		}

		values = defaults
	}

	if method == http.MethodGet {
		target := path

		if encoded := values.Encode(); encoded != "" {
			separator := "?"
			if strings.Contains(target, "?") {
				separator = "&"
			}

			target += separator + encoded
		}

		c.Get(target)

		return
	}

	c.PostForm(path, values)
}

func (c *Client) formNode(selector string) *goquery.Selection {
	matched := c.Doc().Find(selector).First()
	if matched.Length() == 0 {
		c.t.Fatalf("webtest: submit form: selector %q matched no elements", selector)
	}

	if goquery.NodeName(matched) == "form" {
		return matched
	}

	form := matched.Closest("form")
	if form.Length() == 0 {
		c.t.Fatalf("webtest: submit form: selector %q matched no form", selector)
	}

	return form
}

func formFields(form *goquery.Selection) url.Values {
	values := url.Values{}

	form.Find("input, select, textarea").Each(func(_ int, field *goquery.Selection) {
		if _, disabled := field.Attr("disabled"); disabled {
			return
		}

		name, ok := field.Attr("name")
		if !ok || name == "" {
			return
		}

		switch goquery.NodeName(field) {
		case "input":
			appendInputField(values, field, name)
		case "textarea":
			values.Add(name, field.Text())
		case "select":
			appendSelectField(values, field, name)
		}
	})

	return values
}

func appendInputField(values url.Values, field *goquery.Selection, name string) {
	switch strings.ToLower(field.AttrOr("type", "text")) {
	case "submit", "button", "reset", "image", "file":
		return
	case "checkbox", "radio":
		if _, checked := field.Attr("checked"); !checked {
			return
		}

		values.Add(name, field.AttrOr("value", "on"))
	default:
		values.Add(name, field.AttrOr("value", ""))
	}
}

func appendSelectField(values url.Values, field *goquery.Selection, name string) {
	option := field.Find("option[selected]").First()
	if option.Length() == 0 {
		option = field.Find("option").First()
	}

	if option.Length() == 0 {
		return
	}

	if value, ok := option.Attr("value"); ok {
		values.Add(name, value)

		return
	}

	values.Add(name, strings.TrimSpace(option.Text()))
}

type selectionElement struct {
	sel *Selection
}

var _ Element = selectionElement{}

func (e selectionElement) Exists() Element {
	e.sel.Exists()

	return e
}

func (e selectionElement) DoesNotExist() Element {
	e.sel.DoesNotExist()

	return e
}

func (e selectionElement) Count(n int) Element {
	e.sel.Count(n)

	return e
}

func (e selectionElement) HasText(substring string) Element {
	e.sel.HasText(substring)

	return e
}

func (e selectionElement) HasExactText(want string) Element {
	e.sel.HasExactText(want)

	return e
}

func (e selectionElement) HasClass(class string) Element {
	e.sel.HasClass(class)

	return e
}

func (e selectionElement) HasAttribute(name string) Element {
	e.sel.HasAttribute(name)

	return e
}

func (e selectionElement) HasAttributeValue(name, want string) Element {
	e.sel.HasAttributeValue(name, want)

	return e
}

func (e selectionElement) Attr(name string) string { return e.sel.Attr(name) }

func (e selectionElement) Text() string { return e.sel.Text() }

func (e selectionElement) Find(selector string) Element {
	return selectionElement{sel: e.sel.Find(selector)}
}

func (e selectionElement) First() Element {
	return selectionElement{sel: e.sel.First()}
}

func (e selectionElement) Nth(n int) Element {
	return selectionElement{sel: e.sel.Nth(n)}
}

package webtest_test

import (
	"embed"
	"fmt"
	"html"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/jordanbrauer/hex/webtest"
)

//go:embed testdata/pages/*.html
var pageFixtures embed.FS

func loadPageFixture(t testing.TB, name string) string {
	t.Helper()

	data, err := fs.ReadFile(pageFixtures, "testdata/pages/"+name)
	if err != nil {
		t.Fatalf("read page fixture %s: %v", name, err)
	}

	return string(data)
}

func writeFormResult(w http.ResponseWriter, heading string, form url.Values) {
	w.Header().Set("Content-Type", "text/html")

	_, _ = fmt.Fprintf(w, `<main class="notes-page"><p class="flash">%s</p>`, heading)

	for _, name := range []string{"title", "body", "csrf", "status", "notify", "pinned", "disabled-field"} {
		_, _ = fmt.Fprintf(w, `<p class="field" data-name="%s">%s=%s</p>`,
			name, name, html.EscapeString(form.Get(name)))
	}

	_, _ = io.WriteString(w, `</main>`)
}

func newPageServer(t testing.TB) *httptest.Server {
	t.Helper()

	fixture := loadPageFixture(t, "notes.html")

	mux := http.NewServeMux()
	mux.HandleFunc("/notes", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			if err := r.ParseForm(); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)

				return
			}

			writeFormResult(w, "Saved", r.PostForm)

			return
		}

		w.Header().Set("Content-Type", "text/html")
		_, _ = io.WriteString(w, fixture)
	})
	mux.HandleFunc("/notes/create", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)

			return
		}

		if err := r.ParseForm(); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)

			return
		}

		writeFormResult(w, "Created", r.PostForm)
	})
	mux.HandleFunc("/search", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = fmt.Fprintf(w, `<main class="notes-page"><p class="search">q=%s</p></main>`,
			html.EscapeString(r.URL.Query().Get("q")))
	})

	ts := httptest.NewServer(mux)
	t.Cleanup(ts.Close)

	return ts
}

func TestPage_visitScopedFindAndComponents(t *testing.T) {
	ts := newPageServer(t)
	client := webtest.NewURL(t, ts.URL)
	page := webtest.NewPage(client, "/notes", "main.notes-page")

	if got := page.Path(); got != "/notes" {
		t.Errorf("Path() = %q, want %q", got, "/notes")
	}

	if got := page.Root(); got != "main.notes-page" {
		t.Errorf("Root() = %q, want %q", got, "main.notes-page")
	}

	page.Visit().Find("h1").HasText("Notes")

	page.Find(".note-card").Count(2)
	page.Find(".note-card").First().HasClass("active")
	page.Find(".note-card").Nth(1).Find("a").HasAttributeValue("href", "/notes/2")
	page.Find(".outside-banner").DoesNotExist()
	page.Find("").Find("h1").HasExactText("Notes")
	page.See("Notes").NotSee("Not on the page")

	list := page.Component("ul.notes-list")
	list.Find("li.note-card").Count(2)
	list.Find("button").First().HasAttributeValue("data-action", "edit")
	list.Find("h1").DoesNotExist()
}

func TestPage_fillSubmitAndFormResolution(t *testing.T) {
	ts := newPageServer(t)
	client := webtest.NewURL(t, ts.URL)
	page := webtest.NewPage(client, "/notes", "main.notes-page")

	page.Visit().
		Fill("title", "Test the app").
		Fill("body", "From page").
		Submit().
		Find(".flash").HasText("Saved")

	page.See("title=Test the app").
		See("body=From page").
		NotSee("csrf=token-123")

	page.Visit().
		Fill("title", "Form action").
		SubmitForm("form.note-form input[name=title]").
		Find(".flash").HasText("Created")

	page.See("title=Form action").
		See("body=draft body").
		See("csrf=token-123").
		See("status=published").
		See("notify=yes").
		NotSee("pinned=yes").
		NotSee("disabled-field=hidden")

	page.Visit().
		Fill("q", "hex").
		SubmitForm("form.quick-form").
		Find(".search").HasText("q=hex")

	// A form without a method attribute submits with HTML's default GET.
	page.Visit().
		Fill("q", "default-method").
		SubmitForm("form.default-form").
		Find(".search").HasText("q=default-method")

	// Pending fields reset after a submit.
	page.Visit().Fill("title", "First").Submit()
	page.Fill("body", "Second").Submit()
	page.See("body=Second").NotSee("title=First")
}

func TestPage_reusablePageObjectActions(t *testing.T) {
	ts := newPageServer(t)
	client := webtest.NewURL(t, ts.URL)

	notes := newNotesPage(client)

	notes.CreateNote("Reusable action", "Action body").
		Find(".flash").HasText("Saved")

	notes.See("title=Reusable action").See("body=Action body")

	notes.Visit()
	notes.Card(0).Find("a").HasText("Write the guide")
	notes.Card(1).Find("a").HasAttributeValue("href", "/notes/2")
}

type notesPage struct {
	*webtest.Page
}

func newNotesPage(client *webtest.Client) *notesPage {
	return &notesPage{Page: webtest.NewPage(client, "/notes", "main.notes-page")}
}

func (p *notesPage) CreateNote(title, body string) *notesPage {
	p.Visit().Fill("title", title).Fill("body", body).Submit()

	return p
}

func (p *notesPage) Card(index int) webtest.Element {
	return p.Find(".note-card").Nth(index)
}

func TestPage_isTransportAgnosticOverDriverSeam(t *testing.T) {
	driver := &recordingDriver{status: 204, body: "ok"}
	page := webtest.NewPage(driver, "/widgets", "main")

	page.Visit().Find("h1").HasText("Widgets")
	page.Find("").Exists()
	page.Component(".widget").Find("h2").HasExactText("W")
	page.See("ok").NotSee("bad")

	page.Fill("name", "first").Fill("name", "second").SubmitForm(".editor")
	page.Submit()

	if len(driver.visited) != 1 || driver.visited[0] != "/widgets" {
		t.Errorf("visited = %v, want [/widgets]", driver.visited)
	}

	wantQueries := []string{"main h1", "main", ".widget h2"}
	if fmt.Sprint(driver.queries) != fmt.Sprint(wantQueries) {
		t.Errorf("queries = %v, want %v", driver.queries, wantQueries)
	}

	if len(driver.submitted) != 2 {
		t.Fatalf("submitted %d forms, want 2", len(driver.submitted))
	}

	if driver.submitted[0].selector != ".editor" || driver.submitted[0].form.Get("name") != "second" {
		t.Errorf("first submission = %+v, want selector .editor and name second", driver.submitted[0])
	}

	if driver.submitted[1].selector != "" || len(driver.submitted[1].form) != 0 {
		t.Errorf("second submission = %+v, want empty selector and reset form", driver.submitted[1])
	}

	if fmt.Sprint(driver.seen) != "[ok]" || fmt.Sprint(driver.notSeen) != "[bad]" {
		t.Errorf("assertions saw=%v notSeen=%v, want [ok] and [bad]", driver.seen, driver.notSeen)
	}
}

type formSubmission struct {
	selector string
	form     url.Values
}

type recordingDriver struct {
	visited   []string
	current   string
	status    int
	body      string
	queries   []string
	seen      []string
	notSeen   []string
	submitted []formSubmission
}

func (d *recordingDriver) Visit(path string) {
	d.visited = append(d.visited, path)
	d.current = path
}

func (d *recordingDriver) CurrentPath() string { return d.current }

func (d *recordingDriver) Status() int { return d.status }

func (d *recordingDriver) Body() string { return d.body }

func (d *recordingDriver) Query(selector string) webtest.Element {
	d.queries = append(d.queries, selector)

	return &recordingElement{selector: selector}
}

func (d *recordingDriver) AssertSee(text string) { d.seen = append(d.seen, text) }

func (d *recordingDriver) AssertNotSee(text string) { d.notSeen = append(d.notSeen, text) }

func (d *recordingDriver) SubmitForm(selector string, form url.Values) {
	copied := url.Values{}
	for name, values := range form {
		copied[name] = append([]string(nil), values...)
	}

	d.submitted = append(d.submitted, formSubmission{selector: selector, form: copied})
}

type recordingElement struct {
	selector string
}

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
	return &recordingElement{selector: e.selector + " " + selector}
}
func (e *recordingElement) First() webtest.Element  { return e }
func (e *recordingElement) Nth(int) webtest.Element { return e }

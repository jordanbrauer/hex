package repl_test

import (
	"strings"
	"testing"

	hexlua "github.com/jordanbrauer/hex/lua"
	"github.com/jordanbrauer/hex/lua/repl"
)

// renderTable evaluates a Lua table literal through the REPL's public
// evaluation path and returns the rendered grid. Eval documents that
// table results render through the same tabulate layout the interactive
// REPL uses, so this is the exported window onto table formatting.
func renderTable(t *testing.T, literal string) string {
	t.Helper()

	env := hexlua.New()
	t.Cleanup(func() { _ = env.Close() })

	out, incomplete, err := repl.Eval(env, repl.ModeLua, literal)
	if err != nil {
		t.Fatalf("Eval(%q): %v", literal, err)
	}

	if incomplete {
		t.Fatalf("Eval(%q) reported incomplete input", literal)
	}

	return out
}

func TestTabulate_empty(t *testing.T) {
	if got := strings.TrimSpace(renderTable(t, "{}")); got != "{}" {
		t.Errorf("empty table = %q, want %q", got, "{}")
	}
}

func TestTabulate_arrayOfRecords_unionsAllKeys(t *testing.T) {
	// Two rows with overlapping keys — c only appears in row 2. All
	// three columns must be present in the header, and the missing
	// cell must render as empty.
	fixture := `{
        { a = 1, b = "hi" },
        { a = 2, b = "yo", c = true },
    }`

	got := renderTable(t, fixture)

	for _, want := range []string{"a", "b", "c", "hi", "yo", "true"} {
		if !strings.Contains(got, want) {
			t.Errorf("output missing %q\n---output---\n%s", want, got)
		}
	}
}

func TestTabulate_arrayOfRecords_columnsSortedAlphabetically(t *testing.T) {
	// gopher-lua doesn't preserve insertion order for string-keyed
	// entries, so tabulate sorts columns alphabetically for a
	// deterministic display. Rows introduce keys in order name, id,
	// email — header must render in alphabetical order regardless.
	fixture := `{
        { name = "Luke",  id = 1 },
        { name = "Vader", id = 2, email = "vader@empire.gov" },
    }`

	got := renderTable(t, fixture)

	iEmail := strings.Index(got, "email")
	iID := strings.Index(got, "id")
	iName := strings.Index(got, "name")

	if iEmail < 0 || iID < 0 || iName < 0 {
		t.Fatalf("header missing one of email/id/name\n%s", got)
	}

	if !(iEmail < iID && iID < iName) {
		t.Errorf("column order not alphabetical: email@%d id@%d name@%d\n%s", iEmail, iID, iName, got)
	}
}

func TestTabulate_arrayOfScalars_singleColumn(t *testing.T) {
	got := renderTable(t, `{ "widgets", "gadgets", "gizmos" }`)

	if !strings.Contains(got, "value") {
		t.Errorf("scalar array missing 'value' header\n%s", got)
	}

	for _, want := range []string{"widgets", "gadgets", "gizmos"} {
		if !strings.Contains(got, want) {
			t.Errorf("output missing %q\n%s", want, got)
		}
	}
}

func TestTabulate_map_twoColumnKeyValue(t *testing.T) {
	got := renderTable(t, `{ name = "Luke", height = 172, gender = "male" }`)

	for _, want := range []string{"key", "value", "name", "Luke", "172"} {
		if !strings.Contains(got, want) {
			t.Errorf("output missing %q\n%s", want, got)
		}
	}
}

func TestTabulate_indexColumn(t *testing.T) {
	// Every non-empty table gets a leading `#` column with 0-indexed
	// row numbers, matching nushell-style listings.
	got := renderTable(t, `{ "widgets", "gadgets", "gizmos" }`)

	if !strings.Contains(got, "# ") && !strings.Contains(got, " # ") {
		t.Errorf("missing # header\n%s", got)
	}

	for _, want := range []string{"0", "1", "2"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing index %q\n%s", want, got)
		}
	}
}

func TestTabulate_openSides(t *testing.T) {
	// Nushell-style: no left/right vertical borders. Horizontal
	// rules extend past the outermost column separators; every non-
	// header line must start with a space (padding cell) or a rule
	// character (─), never a vertical border character (│).
	got := renderTable(t, `{ { a = 1, b = 2 } }`)

	for i, line := range strings.Split(got, "\n") {
		if line == "" {
			continue
		}

		if strings.HasPrefix(line, "│") || strings.HasSuffix(strings.TrimRight(line, " "), "│") {
			t.Errorf("line %d has left/right border: %q", i, line)
		}
	}
}

func TestTabulate_nestedTablesCollapse(t *testing.T) {
	// The inner table in the `films` column shouldn't be printed as
	// a giant sub-grid — it collapses to {…} so the outer grid
	// stays a fixed shape.
	fixture := `{
        { name = "Luke", films = { "A New Hope", "Empire" } },
    }`

	got := renderTable(t, fixture)

	if !strings.Contains(got, "{…}") {
		t.Errorf("nested table not collapsed to placeholder\n%s", got)
	}

	if strings.Contains(got, "A New Hope") {
		t.Errorf("nested table contents leaked into cell\n%s", got)
	}
}

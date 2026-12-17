package lua_test

import (
	"context"
	"errors"
	"testing"

	hexlua "github.com/jordanbrauer/hex/lua"
	"github.com/jordanbrauer/hex/search"
	searchlua "github.com/jordanbrauer/hex/search/lua"

	// The memory driver self-registers; it is the deterministic backend
	// every test indexes against.
	_ "github.com/jordanbrauer/hex/search/memory"
)

// schema is the fixed schema every test index is opened with: a weighted
// title and a plain body.
var schema = search.Schema{Fields: []search.Field{
	{Name: "title", Weight: 10},
	{Name: "body"},
}}

// newIndex opens a fresh memory index bound to schema.
func newIndex(t *testing.T) search.Index {
	t.Helper()

	opener, err := search.Open(context.Background(), search.Config{Driver: "memory"})
	if err != nil {
		t.Fatalf("search.Open(memory): %v", err)
	}

	ix, err := opener.Open(context.Background(), schema)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}

	t.Cleanup(func() { _ = ix.Close() })

	return ix
}

// newEnv installs the search module backed by index on a fresh Environment.
func newEnv(t *testing.T, index search.Index) *hexlua.Environment {
	t.Helper()

	return newEnvWith(t, searchlua.Bindings{Index: index})
}

// newEnvWith installs the search module with the given bindings on a fresh
// Environment.
func newEnvWith(t *testing.T, bindings searchlua.Bindings) *hexlua.Environment {
	t.Helper()

	env := hexlua.New()
	t.Cleanup(func() { _ = env.Close() })

	if err := searchlua.New(bindings).Install(env); err != nil {
		t.Fatalf("Install: %v", err)
	}

	return env
}

// exec runs script and fails the test when it errors.
func exec(t *testing.T, env *hexlua.Environment, script string) {
	t.Helper()

	if err := env.ExecString(script, "search_test.lua"); err != nil {
		t.Fatalf("Exec: %v", err)
	}
}

func TestNew_zeroBindingsBuildsDescriptorWithoutTouchingIndex(t *testing.T) {
	module := searchlua.New(searchlua.Bindings{})

	if module.Name != "search" {
		t.Fatalf("Name = %q, want search", module.Name)
	}

	if module.Short == "" || module.Long == "" {
		t.Errorf("module docs not populated: short=%q long=%q", module.Short, module.Long)
	}

	if module.Stub != searchlua.TypeStub {
		t.Error("Stub does not match TypeStub")
	}

	want := []string{"add", "update", "delete", "search"}

	funcs := module.Functions()
	if len(funcs) != len(want) {
		t.Fatalf("got %d functions, want %d", len(funcs), len(want))
	}

	for i, fn := range funcs {
		if fn.Name != want[i] {
			t.Errorf("function %d = %q, want %q", i, fn.Name, want[i])
		}

		if fn.Doc == "" {
			t.Errorf("%s has no doc", fn.Name)
		}

		if len(fn.Returns) != 2 {
			t.Errorf("%s returns %v, want (value, err)", fn.Name, fn.Returns)
		}
	}

	records := module.Records()
	wantRecords := []string{"document", "query", "hit", "results"}

	if len(records) != len(wantRecords) {
		t.Fatalf("got %d records, want %d", len(records), len(wantRecords))
	}

	for i, rec := range records {
		if rec.Name != wantRecords[i] {
			t.Errorf("record %d = %q, want %q", i, rec.Name, wantRecords[i])
		}

		if rec.Doc == "" || len(rec.Fields) == 0 {
			t.Errorf("record %q has no metadata: %+v", rec.Name, rec)
		}
	}

	// With no index, installing still works and the handler reports the
	// missing binding instead of panicking on a nil dereference.
	env := hexlua.New()
	t.Cleanup(func() { _ = env.Close() })

	if err := module.Install(env); err != nil {
		t.Fatalf("Install: %v", err)
	}

	exec(t, env, `
		local search = require("search")
		local n, err = search.add({{id = "a", fields = {title = "x"}}})
		if n ~= nil then error("expected a nil count") end
		if not string.find(tostring(err), "no index configured", 1, true) then
			error("unexpected message: " .. tostring(err))
		end
	`)
}

func TestSearch_installRegistersTheTypeStub(t *testing.T) {
	env := newEnv(t, newIndex(t))

	if got := env.Types()["search"]; got != searchlua.TypeStub {
		t.Errorf("Types()[\"search\"] = %q, want the search stub", got)
	}
}

func TestSearch_addSearchDelete(t *testing.T) {
	env := newEnv(t, newIndex(t))

	exec(t, env, `
		local search = require("search")

		local n, err = search.add({
			{id = "a", fields = {title = "Installing hex", body = "go install ./cmd/hex"}},
			{id = "b", fields = {title = "Configuring apps", body = "config layers TOML files"}},
		})
		if err ~= nil then error(err) end
		if n ~= 2 then error("add n=" .. tostring(n)) end

		local results, err = search.search({text = "installing"})
		if err ~= nil then error(err) end
		if results.total ~= 1 then error("total=" .. tostring(results.total)) end
		if #results.hits ~= 1 then error("#hits=" .. tostring(#results.hits)) end

		local hit = results.hits[1]
		if hit.id ~= "a" then error("id=" .. tostring(hit.id)) end
		if not (hit.score > 0) then error("score=" .. tostring(hit.score)) end
		if type(hit.snippet) ~= "string" or hit.snippet == "" then
			error("snippet=" .. tostring(hit.snippet))
		end

		local removed, err = search.delete({"a"})
		if err ~= nil then error(err) end
		if not removed then error("delete returned false") end

		local after, err = search.search({text = "installing"})
		if err ~= nil then error(err) end
		if after.total ~= 0 then error("total after delete=" .. tostring(after.total)) end
		if #after.hits ~= 0 then error("#hits after delete=" .. tostring(#after.hits)) end
	`)
}

func TestSearch_updateReplacesAndUpserts(t *testing.T) {
	env := newEnv(t, newIndex(t))

	exec(t, env, `
		local search = require("search")

		local _, err = search.add({
			{id = "a", fields = {title = "Original", body = "the old wording"}},
		})
		if err ~= nil then error(err) end

		local n, err = search.update({
			{id = "a", fields = {title = "Replacement", body = "the new wording"}},
		})
		if err ~= nil then error(err) end
		if n ~= 1 then error("update n=" .. tostring(n)) end

		local old, err = search.search({text = "old"})
		if err ~= nil then error(err) end
		if old.total ~= 0 then error("old wording still matches: " .. tostring(old.total)) end

		local new, err = search.search({text = "new"})
		if err ~= nil then error(err) end
		if new.total ~= 1 then error("new wording total=" .. tostring(new.total)) end

		-- Updating an unknown ID inserts it (upsert).
		local inserted, err = search.update({
			{id = "fresh", fields = {title = "Fresh", body = "brand new"}},
		})
		if err ~= nil then error(err) end
		if inserted ~= 1 then error("upsert n=" .. tostring(inserted)) end

		local all, err = search.search({text = "wording brand", mode = "any"})
		if err ~= nil then error(err) end
		if all.total ~= 2 then error("total=" .. tostring(all.total)) end
	`)
}

func TestSearch_modeSelectsHowTermsCombine(t *testing.T) {
	env := newEnv(t, newIndex(t))

	exec(t, env, `
		local search = require("search")

		local _, err = search.add({
			{id = "adjacent", fields = {body = "alpha beta"}},
			{id = "alpha", fields = {body = "alpha only"}},
			{id = "beta", fields = {body = "beta only"}},
			{id = "separated", fields = {body = "alpha and beta"}},
		})
		if err ~= nil then error(err) end

		-- Unset mode defaults to "all": every term must match.
		local all, err = search.search({text = "alpha beta"})
		if err ~= nil then error(err) end
		if all.total ~= 2 then error("all total=" .. tostring(all.total)) end

		local any, err = search.search({text = "alpha beta", mode = "any"})
		if err ~= nil then error(err) end
		if any.total ~= 4 then error("any total=" .. tostring(any.total)) end

		-- Phrase mode needs adjacency, so "alpha and beta" drops out.
		local phrase, err = search.search({text = "alpha beta", mode = "phrase"})
		if err ~= nil then error(err) end
		if phrase.total ~= 1 then error("phrase total=" .. tostring(phrase.total)) end
		if phrase.hits[1].id ~= "adjacent" then
			error("phrase hit=" .. tostring(phrase.hits[1].id))
		end

		local good, err = search.search({text = "alpha beta", mode = "all"})
		if err ~= nil then error(err) end
		if good.total ~= all.total then error("explicit all differs from the default") end
	`)
}

func TestSearch_resultsPagingAndFieldRestriction(t *testing.T) {
	env := newEnv(t, newIndex(t))

	exec(t, env, `
		local search = require("search")

		local _, err = search.add({
			{id = "a", fields = {title = "Guides", body = "alpha body"}},
			{id = "b", fields = {title = "Guides", body = "beta body"}},
		})
		if err ~= nil then error(err) end

		local first, err = search.search({text = "guides", limit = 1})
		if err ~= nil then error(err) end
		if first.total ~= 2 then error("total=" .. tostring(first.total)) end
		if #first.hits ~= 1 then error("#hits=" .. tostring(#first.hits)) end

		local second, err = search.search({text = "guides", limit = 1, offset = 1})
		if err ~= nil then error(err) end
		if second.total ~= 2 then error("paged total=" .. tostring(second.total)) end
		if #second.hits ~= 1 then error("paged #hits=" .. tostring(#second.hits)) end
		if first.hits[1].id == second.hits[1].id then
			error("offset returned the same hit: " .. tostring(first.hits[1].id))
		end

		local titleOnly, err = search.search({text = "alpha", fields = {"title"}})
		if err ~= nil then error(err) end
		if titleOnly.total ~= 0 then error("title-only total=" .. tostring(titleOnly.total)) end

		local bodyOnly, err = search.search({text = "alpha", fields = {"body"}})
		if err ~= nil then error(err) end
		if bodyOnly.total ~= 1 then error("body-only total=" .. tostring(bodyOnly.total)) end
	`)
}

func TestSearch_emptyResultsAreNotErrors(t *testing.T) {
	env := newEnv(t, newIndex(t))

	exec(t, env, `
		local search = require("search")

		local res, err = search.search({text = "zzzunfindable"})
		if err ~= nil then error(err) end
		if res.total ~= 0 then error("total=" .. tostring(res.total)) end
		if type(res.hits) ~= "table" then error("hits is " .. type(res.hits)) end
		if #res.hits ~= 0 then error("#hits=" .. tostring(#res.hits)) end

		local empty, err = search.search({})
		if err ~= nil then error(err) end
		if empty.total ~= 0 or #empty.hits ~= 0 then error("empty query returned matches") end
	`)
}

func TestSearch_modeIsValidatedExplicitly(t *testing.T) {
	env := newEnv(t, newIndex(t))

	exec(t, env, `
		local search = require("search")

		local res, err = search.search({text = "x", mode = "fuzzy"})
		if res ~= nil then error("unknown mode returned a value") end
		if not string.find(tostring(err), 'unknown mode "fuzzy"', 1, true) then
			error("unexpected message: " .. tostring(err))
		end
		if not string.find(tostring(err), '"all", "any" or "phrase"', 1, true) then
			error("message does not name the accepted modes: " .. tostring(err))
		end
	`)
}

func TestSearch_rawQueryReachesTheDriver(t *testing.T) {
	env := newEnv(t, newIndex(t))

	// The memory driver rejects Raw queries; the error proves the field is
	// forwarded rather than silently dropped. Raw overrides text and mode,
	// so the bogus mode must not be validated here.
	exec(t, env, `
		local search = require("search")

		local res, err = search.search({raw = "anything", mode = "fuzzy"})
		if res ~= nil then error("raw query returned a value") end
		if not string.find(tostring(err), "Raw queries are not supported", 1, true) then
			error("unexpected message: " .. tostring(err))
		end
	`)
}

func TestSearch_argumentErrorsAreTuples(t *testing.T) {
	env := newEnv(t, newIndex(t))

	exec(t, env, `
		local search = require("search")

		local n, err = search.add()
		if n ~= nil then error("add() value not nil") end
		if not string.find(tostring(err), "argument #1", 1, true) then
			error("unexpected message: " .. tostring(err))
		end

		local n2, err2 = search.add("not-a-table")
		if n2 ~= nil then error("add(string) value not nil") end
		if not string.find(tostring(err2), "expected table", 1, true) then
			error("unexpected message: " .. tostring(err2))
		end

		local n3, err3 = search.add({{id = 42}})
		if n3 ~= nil then error("add(number id) value not nil") end
		if not string.find(tostring(err3), "id", 1, true) then
			error("message does not name the field: " .. tostring(err3))
		end

		-- Decode is strict: a misspelled key is a script bug, not ignored.
		local n4, err4 = search.add({{id = "a", fiels = {title = "x"}}})
		if n4 ~= nil then error("add(unknown field) value not nil") end
		if not string.find(tostring(err4), "fiels", 1, true) then
			error("message does not name the unknown key: " .. tostring(err4))
		end

		local ok, err5 = search.delete("a")
		if ok ~= nil then error("delete(string) value not nil") end
		if not string.find(tostring(err5), "expected table", 1, true) then
			error("unexpected message: " .. tostring(err5))
		end

		local res, err6 = search.search("not-a-table")
		if res ~= nil then error("search(string) value not nil") end
		if not string.find(tostring(err6), "expected table", 1, true) then
			error("unexpected message: " .. tostring(err6))
		end
	`)
}

// errBackend is the failure every failingIndex method reports.
var errBackend = errors.New("backend down")

// failingIndex is a search.Index whose every operation fails, so the module's
// error path is exercised without breaking a real backend.
type failingIndex struct{}

func (failingIndex) Add(context.Context, ...search.Document) error    { return errBackend }
func (failingIndex) Update(context.Context, ...search.Document) error { return errBackend }
func (failingIndex) Delete(context.Context, ...string) error          { return errBackend }

func (failingIndex) Search(context.Context, search.Query) (*search.Results, error) {
	return nil, errBackend
}

func (failingIndex) Close() error { return nil }

func TestSearch_indexErrorsAreTuples(t *testing.T) {
	env := newEnv(t, failingIndex{})

	exec(t, env, `
		local search = require("search")

		local n, err = search.add({{id = "a", fields = {title = "x"}}})
		if n ~= nil or err == nil then error("add did not fail as a tuple") end
		if not string.find(tostring(err), "search.add: backend down", 1, true) then
			error("unexpected add message: " .. tostring(err))
		end

		local u, err2 = search.update({{id = "a", fields = {title = "x"}}})
		if u ~= nil or err2 == nil then error("update did not fail as a tuple") end
		if not string.find(tostring(err2), "search.update: backend down", 1, true) then
			error("unexpected update message: " .. tostring(err2))
		end

		local d, err3 = search.delete({"a"})
		if d ~= nil or err3 == nil then error("delete did not fail as a tuple") end
		if not string.find(tostring(err3), "search.delete: backend down", 1, true) then
			error("unexpected delete message: " .. tostring(err3))
		end

		local r, err4 = search.search({text = "x"})
		if r ~= nil or err4 == nil then error("search did not fail as a tuple") end
		if not string.find(tostring(err4), "search.search: backend down", 1, true) then
			error("unexpected search message: " .. tostring(err4))
		end
	`)
}

func TestSearch_scoresAreNumbers(t *testing.T) {
	env := newEnv(t, newIndex(t))

	exec(t, env, `
		local search = require("search")
		search.add({{id = "a", fields = {title = "weighted", body = "weighted weighted"}}})

		local res, err = search.search({text = "weighted"})
		if err ~= nil then error(err) end
		if type(res.hits[1].score) ~= "number" then
			error("score is not a number: " .. tostring(res.hits[1].score))
		end
		if res.hits[1].score <= 0 then error("score=" .. tostring(res.hits[1].score)) end
	`)
}

func TestSearch_addRejectsDuplicateIDsAndDeleteIgnoresUnknownIDs(t *testing.T) {
	env := newEnv(t, newIndex(t))

	exec(t, env, `
		local search = require("search")

		local n, err = search.add({{id = "a", fields = {title = "First"}}})
		if err ~= nil then error(err) end
		if n ~= 1 then error("n=" .. tostring(n)) end

		-- Adding an existing ID is an error; the script must use update.
		local dup, err = search.add({{id = "a", fields = {title = "Again"}}})
		if dup ~= nil then error("duplicate add returned a count") end
		if not string.find(tostring(err), "duplicate document ID", 1, true) then
			error("unexpected message: " .. tostring(err))
		end

		-- Deleting unknown IDs is not an error, and deleting twice is fine.
		local ok, err = search.delete({"a", "missing"})
		if err ~= nil then error(err) end
		if not ok then error("delete returned false") end

		local again, err = search.delete({"a"})
		if err ~= nil then error(err) end
		if not again then error("second delete returned false") end
	`)
}

// closeSpy records whether the module closed the index it was given.
type closeSpy struct {
	search.Index
	closed bool
}

func (s *closeSpy) Close() error {
	s.closed = true

	return s.Index.Close()
}

func TestSearch_neverClosesTheCallerOwnedIndex(t *testing.T) {
	spy := &closeSpy{Index: newIndex(t)}
	env := newEnv(t, spy)

	exec(t, env, `
		local search = require("search")
		search.add({{id = "a", fields = {title = "kept"}}})
		search.search({text = "kept"})
		search.update({{id = "a", fields = {title = "kept, updated"}}})
		search.delete({"a"})
	`)

	if spy.closed {
		t.Error("the module closed a caller-owned index")
	}
}

// ctxSpy records the context the module passes to the driver.
type ctxSpy struct {
	search.Index
	searchCtx context.Context
}

func (s *ctxSpy) Search(ctx context.Context, q search.Query) (*search.Results, error) {
	s.searchCtx = ctx

	return s.Index.Search(ctx, q)
}

// ctxKey is a private context key for the bindings-context test.
type ctxKey struct{}

func TestSearch_usesTheBindingsContext(t *testing.T) {
	spy := &ctxSpy{Index: newIndex(t)}
	ctx := context.WithValue(context.Background(), ctxKey{}, "bound")
	env := newEnvWith(t, searchlua.Bindings{Index: spy, Context: ctx})

	exec(t, env, `
		local search = require("search")
		search.search({text = "anything"})
	`)

	if got := spy.searchCtx.Value(ctxKey{}); got != "bound" {
		t.Errorf("driver context value = %v, want the bindings context", got)
	}
}

// nilResultsIndex returns (nil, nil) from Search, violating the driver
// contract; the module must answer with an empty result table instead of
// panicking.
type nilResultsIndex struct {
	search.Index
}

func (nilResultsIndex) Search(context.Context, search.Query) (*search.Results, error) {
	return nil, nil
}

func TestSearch_nilDriverResultsBecomeEmptyResults(t *testing.T) {
	env := newEnv(t, nilResultsIndex{Index: newIndex(t)})

	exec(t, env, `
		local search = require("search")
		local res, err = search.search({text = "anything"})
		if err ~= nil then error(err) end
		if res.total ~= 0 or #res.hits ~= 0 then error("expected empty results") end
	`)
}

// Ensure the test double satisfies the interface the module binds.
var _ search.Index = failingIndex{}

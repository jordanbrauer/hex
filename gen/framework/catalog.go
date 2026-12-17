// Package framework is the hex framework's own Lua module catalogue. It lists
// every binding package whose Teal stub is generated from its descriptor, and
// the path that stub is committed at, so the hex CLI and a consumer app
// describe the framework's Lua surface with the same entries.
//
// Catalog carries the committed target paths — the hex CLI regenerates those
// stubs in the repository. ReadOnly drops them, for an application catalogue
// that documents the same modules but must only write its own stubs.
//
// It is a subpackage of hex/gen on purpose: hex/gen itself imports only
// hex/lua, so an application that mounts the generators does not have to import
// all binding packages. An app starts from the framework entries it
// wants and appends its own.
package framework

import (
	ailua "github.com/jordanbrauer/hex/ai/lua"
	bddlua "github.com/jordanbrauer/hex/bdd/lua"
	cachelua "github.com/jordanbrauer/hex/cache/lua"
	configlua "github.com/jordanbrauer/hex/config/lua"
	dblua "github.com/jordanbrauer/hex/db/lua"
	disklua "github.com/jordanbrauer/hex/disk/lua"
	envlua "github.com/jordanbrauer/hex/env/lua"
	errorslua "github.com/jordanbrauer/hex/errors/lua"
	eventslua "github.com/jordanbrauer/hex/events/lua"
	"github.com/jordanbrauer/hex/gen"
	i18nlua "github.com/jordanbrauer/hex/i18n/lua"
	loglua "github.com/jordanbrauer/hex/log/lua"
	"github.com/jordanbrauer/hex/lua"
	policylua "github.com/jordanbrauer/hex/policy/lua"
	queuelua "github.com/jordanbrauer/hex/queue/lua"
	searchlua "github.com/jordanbrauer/hex/search/lua"
	sitelua "github.com/jordanbrauer/hex/site/lua"
	webtestlua "github.com/jordanbrauer/hex/webtest/lua"
)

// Catalog returns the framework catalogue: one entry per descriptor-backed Lua
// module, in require-name order. It is deliberately explicit and reviewable —
// adding a constructor here opts that module into stub generation and the
// lua-check drift gate.
//
// Each constructor is called with zero bindings. A descriptor must build its
// full module tree without dereferencing a backend (ADR-0026), so that is safe
// and means generation never needs a live database, cache, or application.
//
// The returned slice is fresh, so a caller may append its own entries or filter
// the framework's without mutating shared state.
func Catalog() []gen.Entry {
	return []gen.Entry{
		{Module: func() *lua.Module { return ailua.New(ailua.Bindings{}) }, Target: "ai/lua/ai.d.tl"},
		{Module: func() *lua.Module { return bddlua.New(bddlua.Bindings{}) }, Target: "bdd/lua/bdd.d.tl"},
		{Module: func() *lua.Module { return cachelua.New(cachelua.Bindings{}) }, Target: "cache/lua/cache.d.tl"},
		{Module: func() *lua.Module { return configlua.New(configlua.Bindings{}) }, Target: "config/lua/config.d.tl"},
		{Module: func() *lua.Module { return dblua.New(dblua.Bindings{}) }, Target: "db/lua/db.d.tl"},
		{Module: func() *lua.Module { return disklua.New(disklua.Bindings{}) }, Target: "disk/lua/disk.d.tl"},
		{Module: func() *lua.Module { return envlua.New(envlua.Bindings{}) }, Target: "env/lua/env.d.tl"},
		{Module: func() *lua.Module { return errorslua.New(errorslua.Bindings{}) }, Target: "errors/lua/errors.d.tl"},
		{Module: func() *lua.Module { return eventslua.New(eventslua.Bindings{}) }, Target: "events/lua/events.d.tl"},
		{Module: func() *lua.Module { return i18nlua.New(i18nlua.Bindings{}) }, Target: "i18n/lua/i18n.d.tl"},
		{Module: func() *lua.Module { return loglua.New(loglua.Bindings{}) }, Target: "log/lua/log.d.tl"},
		{Module: func() *lua.Module { return policylua.New(policylua.Bindings{}) }, Target: "policy/lua/policy.d.tl"},
		{Module: func() *lua.Module { return queuelua.New(queuelua.Bindings{}) }, Target: "queue/lua/queue.d.tl"},
		{Module: func() *lua.Module { return searchlua.New(searchlua.Bindings{}) }, Target: "search/lua/search.d.tl"},
		{Module: func() *lua.Module { return sitelua.New(sitelua.Bindings{}) }, Target: "site/lua/site.d.tl"},
		{Module: func() *lua.Module { return webtestlua.New(webtestlua.Bindings{}) }, Target: "webtest/lua/webtest.d.tl"},
	}
}

// ReadOnly returns the framework catalogue as read-only entries: the same
// descriptors in the same order, with no stub target. An application catalogue
// starts from this list so the Lua reference documents the framework's modules
// without `gen lua` rewriting stubs the framework commits and embeds in its own
// packages.
//
// The returned slice is fresh, so a caller may append its own entries or filter
// the framework's without mutating shared state.
func ReadOnly() []gen.Entry {
	entries := Catalog()
	for i := range entries {
		entries[i].Target = ""
	}

	return entries
}

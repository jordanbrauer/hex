package modellua_test

import (
	"reflect"
	"testing"
	"time"

	"github.com/jordanbrauer/hex/gen"
	hexlua "github.com/jordanbrauer/hex/lua"
	"github.com/jordanbrauer/hex/lua/repl"
	"github.com/jordanbrauer/hex/model"
	modellua "github.com/jordanbrauer/hex/model/lua"
)

func seedW1(repo *widgetRepo) {
	repo.records["w1"] = Widget{
		ID:          "w1",
		Name:        "Sprocket",
		PriceCents:  1200,
		Status:      "draft",
		Secret:      "top-secret",
		Computed:    "server-computed",
		CreatedAt:   time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC),
		CustomerID:  "c1",
		Customer:    &Customer{ID: "c1", Name: "Customer"},
		Items:       []Item{{ID: "i1", WidgetID: "w1"}},
		DisplayName: "Sprocket Display",
		Blob:        []byte("hi"),
	}
}

func newLuaEnv(t *testing.T, catalog *model.Catalog, opts modellua.Options) *hexlua.Environment {
	t.Helper()

	adapter := newAdapter(t, catalog, opts)
	module, ok := adapter.Module("Widget")
	if !ok {
		t.Fatal("adapter has no Widget module")
	}

	source, err := gen.RenderStub(module)
	if err != nil {
		t.Fatalf("RenderStub: %v", err)
	}

	module.Stub = source

	env := hexlua.New()
	t.Cleanup(func() { _ = env.Close() })

	if err := module.Install(env); err != nil {
		t.Fatalf("Install: %v", err)
	}

	return env
}

func TestAdapter_invokesModelActionsThroughLua(t *testing.T) {
	t.Run("show returns Lua surface fields and relations", testLuaShow)
	t.Run("index binds optional query table", testLuaIndex)
	t.Run("index encodes nil items as an empty table", testLuaIndexNilItems)
	t.Run("store binds writable fields and encodes output", testLuaStore)
	t.Run("update takes primary and writable input separately", testLuaUpdate)
	t.Run("destroy returns empty result table", testLuaDestroy)
	t.Run("custom actions bind struct scalar and empty inputs", testLuaCustom)
}

func newActionEnv(t *testing.T, repo *widgetRepo, opts ...model.Option) *hexlua.Environment {
	t.Helper()

	catalog := newWidgetCatalog(t, repo, opts...)

	return newLuaEnv(t, catalog, modellua.Options{})
}

func testLuaShow(t *testing.T) {
	repo := newWidgetRepo()
	seedW1(repo)

	if err := newActionEnv(t, repo).ExecString(fixture(t, "show.lua"), "show.lua"); err != nil {
		t.Fatalf("show.lua: %v", err)
	}

	showQuery := repo.showQuerySnapshot()
	if !reflect.DeepEqual(showQuery.Include, []string{"customer", "items"}) {
		t.Errorf("show include = %v, want [customer items]", showQuery.Include)
	}
}

func testLuaIndex(t *testing.T) {
	repo := newWidgetRepo()
	seedW1(repo)
	env := newActionEnv(t, repo)

	if err := env.ExecString(fixture(t, "index.lua"), "index.lua"); err != nil {
		t.Fatalf("index.lua: %v", err)
	}

	want := fixtureListQuery{
		Limit:  2,
		Offset: 1,
		Filters: map[string]any{
			"name":        "Sprocket",
			"price_cents": 1200,
			"status":      WidgetStatus("draft"),
		},
		Sorts:   []string{"-name", "price_cents"},
		Include: []string{"customer", "items"},
	}
	if !reflect.DeepEqual(repo.listQuery, want) {
		t.Errorf("list query = %+v, want %+v", repo.listQuery, want)
	}

	if err := env.ExecString(fixture(t, "index_default.lua"), "index_default.lua"); err != nil {
		t.Fatalf("index_default.lua: %v", err)
	}

	if !reflect.DeepEqual(repo.listQuery, fixtureListQuery{}) {
		t.Errorf("default list query = %+v, want zero", repo.listQuery)
	}
}

func testLuaIndexNilItems(t *testing.T) {
	repo := newWidgetRepo()
	repo.nilList = true

	if err := newActionEnv(t, repo).ExecString(fixture(t, "index_empty.lua"), "index_empty.lua"); err != nil {
		t.Fatalf("index_empty.lua: %v", err)
	}
}

func testLuaStore(t *testing.T) {
	repo := newWidgetRepo()

	if err := newActionEnv(t, repo).ExecString(fixture(t, "store.lua"), "store.lua"); err != nil {
		t.Fatalf("store.lua: %v", err)
	}

	stored, ok := repo.records["w2"]
	if !ok {
		t.Fatal("repo missing w2 after store")
	}

	if stored.ID != "w2" || stored.Name != "Gear" || stored.PriceCents != 500 || stored.Status != "draft" {
		t.Errorf("stored widget = %+v", stored)
	}

	if stored.CustomerID != "c1" || stored.DisplayName != "Gear Label" || string(stored.Blob) != "hi" {
		t.Errorf("stored surface fields = %+v", stored)
	}

	if stored.Secret != "" || stored.Computed != "" || !stored.CreatedAt.IsZero() {
		t.Errorf("hidden/readonly/transient fields bound: %+v", stored)
	}
}

func testLuaUpdate(t *testing.T) {
	repo := newWidgetRepo()
	seedW1(repo)
	repo.records["w2"] = Widget{ID: "w2", Name: "Gear", Status: "draft"}
	env := newActionEnv(t, repo)

	if err := env.ExecString(fixture(t, "update.lua"), "update.lua"); err != nil {
		t.Fatalf("update.lua: %v", err)
	}

	if repo.lastUpdateID != "w2" {
		t.Errorf("update id = %q, want w2", repo.lastUpdateID)
	}

	updated := repo.records["w2"]
	if updated.ID != "w2" || updated.Name != "Gear Updated" || updated.PriceCents != 600 || updated.Status != "published" {
		t.Errorf("updated widget = %+v", updated)
	}
}

func testLuaDestroy(t *testing.T) {
	repo := newWidgetRepo()
	repo.records["w2"] = Widget{ID: "w2", Name: "Gear", Status: "draft"}
	env := newActionEnv(t, repo)

	if err := env.ExecString(fixture(t, "destroy.lua"), "destroy.lua"); err != nil {
		t.Fatalf("destroy.lua: %v", err)
	}

	if _, ok := repo.records["w2"]; ok {
		t.Error("w2 still present after destroy")
	}

	if repo.count("Delete") != 1 {
		t.Errorf("Delete calls = %d, want 1", repo.count("Delete"))
	}
}

func testLuaCustom(t *testing.T) {
	repo := newWidgetRepo()
	env := newActionEnv(t, repo, publishOption(), echoOption(), pingOption())

	if err := env.ExecString(fixture(t, "custom.lua"), "custom.lua"); err != nil {
		t.Fatalf("custom.lua: %v", err)
	}
}

func TestAdapter_propagatesValidationTypedAndBindErrors(t *testing.T) {
	t.Run("validation errors identify model action and fields", func(t *testing.T) {
		repo := newWidgetRepo()
		catalog := newWidgetCatalog(t, repo, publishOption())
		env := newLuaEnv(t, catalog, modellua.Options{})

		if err := env.ExecString(fixture(t, "error_validation.lua"), "error_validation.lua"); err != nil {
			t.Fatalf("error_validation.lua: %v", err)
		}

		if repo.count("Create") != 0 {
			t.Errorf("Create calls = %d for invalid input, want 0", repo.count("Create"))
		}
	})

	t.Run("typed model errors identify model action", func(t *testing.T) {
		repo := newWidgetRepo()
		catalog := newWidgetCatalog(t, repo, publishOption())
		env := newLuaEnv(t, catalog, modellua.Options{})

		if err := env.ExecString(fixture(t, "error_typed.lua"), "error_typed.lua"); err != nil {
			t.Fatalf("error_typed.lua: %v", err)
		}
	})

	t.Run("bind errors identify model action and field path", func(t *testing.T) {
		repo := newWidgetRepo()
		catalog := newWidgetCatalog(t, repo)
		env := newLuaEnv(t, catalog, modellua.Options{})

		if err := env.ExecString(fixture(t, "error_bind.lua"), "error_bind.lua"); err != nil {
			t.Fatalf("error_bind.lua: %v", err)
		}

		if repo.count("Create") != 0 || repo.count("Get") != 0 {
			t.Errorf("repo calls = Create:%d Get:%d, want 0/0", repo.count("Create"), repo.count("Get"))
		}
	})
}

func TestAdapter_tealScriptTypechecksAgainstGeneratedStub(t *testing.T) {
	repo := newWidgetRepo()
	seedW1(repo)
	catalog := newWidgetCatalog(t, repo)
	env := newLuaEnv(t, catalog, modellua.Options{})

	console, err := repl.NewConsole(env, repl.ModeTeal)
	if err != nil {
		t.Fatalf("NewConsole: %v", err)
	}
	t.Cleanup(func() { _ = console.Close() })

	for _, name := range []string{"teal_show.tl", "teal_index.tl"} {
		_, incomplete, err := console.Eval(fixture(t, name))
		if err != nil {
			t.Fatalf("Eval %s: %v", name, err)
		}

		if incomplete {
			t.Fatalf("%s reported incomplete", name)
		}
	}
}

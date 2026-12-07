package provider_test

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/jordanbrauer/hex/container"
	hexprovider "github.com/jordanbrauer/hex/provider"
	"github.com/jordanbrauer/hex/site"
	"github.com/jordanbrauer/hex/site/hooks"
)

// hookProvider is an app provider that hangs Go hooks on the "site.hooks"
// binding during Register — after site/provider registered the binding, before
// Boot freezes it.
type hookProvider struct {
	hexprovider.Base

	register func(*hooks.Registry) error

	started  int
	reloaded int
}

func (p *hookProvider) Register(app hexprovider.Application) error {
	reg, err := container.Make[*hooks.Registry](app, "site.hooks")
	if err != nil {
		return err
	}

	return p.register(reg)
}

func TestProvider_bindsHookRegistryAndFreezesItAtBoot(t *testing.T) {
	_, _, kernel := boot(t, false, false)

	reg, err := container.Make[*hooks.Registry](kernel, "site.hooks")
	if err != nil {
		t.Fatalf("Make(site.hooks): %v", err)
	}

	if !reg.Frozen() {
		t.Error("site.hooks registry is not frozen after Bootstrap")
	}

	err = hooks.AddFilter(reg, hooks.MarkdownHTML, hooks.DefaultPriority, func(html string, _ hooks.PageContext) (string, error) {
		return html, nil
	})
	if !errors.Is(err, hooks.ErrFrozen) {
		t.Errorf("AddFilter after Boot = %v, want ErrFrozen", err)
	}
}

func TestProvider_appProviderGoFilterShapesTheServedSite(t *testing.T) {
	hp := &hookProvider{}

	hp.register = func(reg *hooks.Registry) error {
		err := hooks.AddFilter(reg, hooks.MarkdownHTML, hooks.DefaultPriority, func(html string, page hooks.PageContext) (string, error) {
			if page.Slug != "/guides/getting-started" {
				return html, nil
			}

			return html + `<p id="go-hook">filtered by Go</p>`, nil
		})
		if err != nil {
			return err
		}

		err = hooks.AddAction(reg, hooks.ServeStarted, hooks.DefaultPriority, func(hooks.SiteContext) error {
			hp.started++

			return nil
		})
		if err != nil {
			return err
		}

		return hooks.AddAction(reg, hooks.SiteReloaded, hooks.DefaultPriority, func(hooks.SiteContext) error {
			hp.reloaded++

			return nil
		})
	}

	stub, provider, _ := bootWith(t, false, false, []hexprovider.Service{hp})

	if hp.started != 1 {
		t.Errorf("serve.started ran %d times, want 1", hp.started)
	}

	rec := get(t, stub, "/guides/getting-started")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET getting-started = %d, want 200", rec.Code)
	}

	if !strings.Contains(rec.Body.String(), "go-hook") {
		t.Errorf("Go filter output missing from the first build: %.300q", rec.Body.String())
	}

	// A reload rebuilds through the frozen registry, so the filter still
	// applies and site.reloaded reports the swap.
	if err := provider.Reload(context.Background()); err != nil {
		t.Fatalf("Reload: %v", err)
	}

	if hp.reloaded != 1 {
		t.Errorf("site.reloaded ran %d times, want 1", hp.reloaded)
	}

	rec = get(t, stub, "/guides/getting-started")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "go-hook") {
		t.Errorf("reloaded site lost the Go filter: %d %.300q", rec.Code, rec.Body.String())
	}
}

// siteProbeProvider resolves the "site" binding in both Register (before the
// provider has built it) and Boot (after it has).
type siteProbeProvider struct {
	hexprovider.Base

	beforeErr error
	beforeNil bool

	after    *site.Site
	afterErr error
}

func (p *siteProbeProvider) Register(app hexprovider.Application) error {
	built, err := container.Make[*site.Site](app, "site")
	p.beforeErr = err
	p.beforeNil = built == nil

	return nil
}

func (p *siteProbeProvider) Boot(_ context.Context, app hexprovider.Application) error {
	p.after, p.afterErr = container.Make[*site.Site](app, "site")

	return nil
}

func TestProvider_siteBindingResolvesOnlyAfterBootWithoutCachingTheMiss(t *testing.T) {
	probe := &siteProbeProvider{}

	bootWith(t, false, false, []hexprovider.Service{probe})

	// Resolving before the first build fails explicitly instead of caching
	// a nil site — the deferred build must not poison the binding.
	if probe.beforeErr == nil {
		t.Error("resolving \"site\" before Boot = nil error, want an explicit not-built error")
	}

	if !probe.beforeNil {
		t.Error("resolving \"site\" before Boot returned a site")
	}

	if probe.afterErr != nil || probe.after == nil {
		t.Errorf("resolving \"site\" after Boot = (%v, %v), want the built site", probe.after, probe.afterErr)
	}
}

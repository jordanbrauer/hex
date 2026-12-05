// Package enrich is the seam for app-specific live data — owners, coverage,
// release info, anything network- or filesystem-backed. The core never
// fetches it; the serving layer calls Enrichers per request and stashes the
// results in the template view bag.
package enrich

import (
	"context"

	"github.com/jordanbrauer/hex/wiki"
)

// Enricher decorates one entry with app-specific data at request time. The
// returned value lands in the template view keyed by Name().
type Enricher interface {
	// Name is the key the result is exposed under (e.g. "owner",
	// "coverage").
	Name() string

	// Enrich returns the data for one entry. A non-nil error signals
	// "unavailable"; the serving layer surfaces a graceful fallback.
	Enrich(ctx context.Context, e *wiki.Entry) (any, error)
}

// Set is a collection of Enrichers applied in order.
type Set []Enricher

// Names returns the enricher keys in order.
func (s Set) Names() []string {
	out := make([]string, len(s))

	for i, e := range s {
		out[i] = e.Name()
	}

	return out
}

// Apply runs every enricher against e, returning the keyed results and the
// names that failed (their values are nil and callers render fallbacks).
func (s Set) Apply(ctx context.Context, e *wiki.Entry) (map[string]any, []string) {
	bag := make(map[string]any, len(s))
	failed := []string{}

	for _, en := range s {
		v, err := en.Enrich(ctx, e)
		if err != nil {
			failed = append(failed, en.Name())

			continue
		}

		bag[en.Name()] = v
	}

	return bag, failed
}

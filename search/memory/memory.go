// Package memory is the pure-Go hex/search driver: zero dependencies,
// ephemeral, deterministic. It is the recommended driver for unit tests
// and small corpora rebuilt at every boot.
//
// Scoring is weighted term frequency: tokens are lowercased runs of
// letters and digits, each field contributes weight × occurrences (per-
// term occurrences capped, so one stuffed field cannot dominate), and a
// document's score is the sum across fields and terms. Ties break by ID
// ascending, so results are deterministic. Stemming is not supported;
// Schema.Stem is ignored.
package memory

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"sync"
	"unicode"

	"github.com/jordanbrauer/hex/search"
)

func init() {
	search.Register("memory", func(cfg search.Config) (search.Opener, error) {
		return &opener{}, nil
	})
}

// termCap bounds one term's contribution per field.
const termCap = 20

type opener struct{}

func (o *opener) Open(ctx context.Context, schema search.Schema) (search.Index, error) {
	if len(schema.Fields) == 0 {
		return nil, fmt.Errorf("search/memory: schema needs at least one field")
	}

	weights := make(map[string]float64, len(schema.Fields))

	for _, f := range schema.Fields {
		w := f.Weight
		if w == 0 {
			w = 1
		}

		weights[f.Name] = w
	}

	return &index{weights: weights, strict: schema.Strict, docs: map[string]search.Document{}}, nil
}

type index struct {
	mu      sync.RWMutex
	weights map[string]float64
	strict  bool
	docs    map[string]search.Document
	order   []string // insertion order, for stable iteration
}

func (ix *index) Add(ctx context.Context, docs ...search.Document) error {
	ix.mu.Lock()
	defer ix.mu.Unlock()

	for _, d := range docs {
		if err := ix.validate(d); err != nil {
			return err
		}

		if _, dup := ix.docs[d.ID]; dup {
			return fmt.Errorf("search/memory: duplicate document ID %q (use Update)", d.ID)
		}

		ix.docs[d.ID] = d
		ix.order = append(ix.order, d.ID)
	}

	return nil
}

func (ix *index) Update(ctx context.Context, docs ...search.Document) error {
	ix.mu.Lock()
	defer ix.mu.Unlock()

	for _, d := range docs {
		if err := ix.validate(d); err != nil {
			return err
		}

		if _, exists := ix.docs[d.ID]; !exists {
			ix.order = append(ix.order, d.ID)
		}

		ix.docs[d.ID] = d
	}

	return nil
}

func (ix *index) Delete(ctx context.Context, ids ...string) error {
	ix.mu.Lock()
	defer ix.mu.Unlock()

	for _, id := range ids {
		if _, ok := ix.docs[id]; !ok {
			continue
		}

		delete(ix.docs, id)

		for i, have := range ix.order {
			if have == id {
				ix.order = append(ix.order[:i], ix.order[i+1:]...)

				break
			}
		}
	}

	return nil
}

func (ix *index) Search(ctx context.Context, q search.Query) (*search.Results, error) {
	if q.Raw != "" {
		return nil, fmt.Errorf("search/memory: Raw queries are not supported (portable code uses Text+Mode)")
	}

	terms := tokenize(q.Text)
	if len(terms) == 0 {
		return &search.Results{}, nil
	}

	fields := ix.searchFields(q.Fields)
	limit := q.Limit
	if limit <= 0 {
		limit = 10
	}

	ix.mu.RLock()
	defer ix.mu.RUnlock()

	var hits []search.Hit

	for _, id := range ix.order {
		doc := ix.docs[id]

		score, matched := ix.score(doc, terms, fields, q.Mode)
		if !matched {
			continue
		}

		hits = append(hits, search.Hit{ID: id, Score: score, Snippet: snippet(doc, fields, terms)})
	}

	sort.SliceStable(hits, func(i, j int) bool {
		if hits[i].Score != hits[j].Score {
			return hits[i].Score > hits[j].Score
		}

		return hits[i].ID < hits[j].ID
	})

	total := len(hits)

	if q.Offset > 0 {
		if q.Offset >= len(hits) {
			hits = nil
		} else {
			hits = hits[q.Offset:]
		}
	}

	if len(hits) > limit {
		hits = hits[:limit]
	}

	return &search.Results{Total: total, Hits: hits}, nil
}

func (ix *index) Close() error { return nil }

// validate enforces Strict schemas and non-empty IDs.
func (ix *index) validate(d search.Document) error {
	if d.ID == "" {
		return fmt.Errorf("search/memory: document ID is required")
	}

	if ix.strict {
		for name := range d.Fields {
			if _, ok := ix.weights[name]; !ok {
				return fmt.Errorf("search/memory: document %q has field %q outside the strict schema", d.ID, name)
			}
		}
	}

	return nil
}

// searchFields resolves the field set one query searches.
func (ix *index) searchFields(restrict []string) []string {
	if len(restrict) == 0 {
		names := make([]string, 0, len(ix.weights))
		for name := range ix.weights {
			names = append(names, name)
		}

		sort.Strings(names)

		return names
	}

	return restrict
}

// score computes a document's weighted term-frequency score and whether
// it matches under the query mode.
func (ix *index) score(doc search.Document, terms []string, fields []string, mode search.Mode) (float64, bool) {
	if mode == search.ModePhrase {
		phrase := strings.ToLower(strings.Join(terms, " "))

		for _, f := range fields {
			if strings.Contains(strings.ToLower(doc.Fields[f]), phrase) {
				return ix.weights[f] * float64(len(terms)), true
			}
		}

		return 0, false
	}

	matchedTerms := 0
	score := 0.0

	for _, term := range terms {
		termScore := 0.0

		for _, f := range fields {
			n := countOccurrences(tokenize(doc.Fields[f]), term)
			if n > termCap {
				n = termCap
			}

			termScore += ix.weights[f] * float64(n)
		}

		if termScore > 0 {
			matchedTerms++
		}

		score += termScore
	}

	switch mode {
	case search.ModeAny:
		return score, matchedTerms > 0
	default: // ModeAll
		return score, matchedTerms == len(terms)
	}
}

// snippet returns a window of the first field containing any term.
func snippet(doc search.Document, fields []string, terms []string) string {
	const width = 160

	for _, f := range fields {
		text := doc.Fields[f]
		lower := strings.ToLower(text)

		for _, term := range terms {
			i := strings.Index(lower, term)
			if i < 0 {
				continue
			}

			start := i - width/2
			if start < 0 {
				start = 0
			}

			end := start + width
			if end > len(text) {
				end = len(text)
			}

			return strings.TrimSpace(text[start:end])
		}
	}

	return ""
}

// tokenize splits text into lowercased alphanumeric terms.
func tokenize(s string) []string {
	return strings.FieldsFunc(strings.ToLower(s), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
}

// countOccurrences counts term occurrences in tokens.
func countOccurrences(tokens []string, term string) int {
	n := 0

	for _, tok := range tokens {
		if tok == term {
			n++
		}
	}

	return n
}

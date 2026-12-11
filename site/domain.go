package site

import (
	"html/template"
	"strings"
	"time"
)

// Section is a top-level content namespace, e.g. "guides" at "/guides/".
type Section struct {
	// Name is the section identifier, e.g. "guides".
	Name string

	// Prefix is the slug prefix that routes entries into the section,
	// e.g. "/guides/".
	Prefix string

	// Title is the display name, e.g. "Guides".
	Title string
}

// KV is one ordered frontmatter key/value pair. Infobox rows preserve
// authored order.
type KV struct {
	Key   string
	Value any
}

// Frontmatter is the decoded YAML block of an entry. The engine interprets
// only the well-known fields; everything else lands in Extra for the app.
type Frontmatter struct {
	Title         string
	Summary       string
	Aliases       []string
	RedirectFrom  []string
	Tags          []string
	Owner         string    // CODEOWNERS-style @handle
	VerifiedUntil time.Time // freshness signal; zero means none
	Infobox       []KV      // ordered; values may carry [[wikilinks]]
	Extra         map[string]any
}

// Redirect is one permanent redirect from a retired URL to the page that
// replaced it. Build derives redirects from an entry's `redirect_from`
// frontmatter, so moving a page keeps its old URLs working without leaving a
// stub file behind; Options.Redirects declares one in code.
type Redirect struct {
	// From is the retired route, normalized by NormalizeRedirectPath,
	// e.g. "/install".
	From string

	// To is the live target: a published entry slug ("/guides/install") or
	// a section prefix ("/guides/").
	To string
}

// Flags are page-state booleans derived from frontmatter. The engine derives
// Draft from an author's "draft: true"; an entry.finalized hook may replace
// the whole set.
type Flags struct {
	// Draft marks a page the author considers unpublished. It does not
	// hide or exclude the page from the build.
	Draft bool
}

// Entry is one rendered, indexed page.
type Entry struct {
	// Slug is the page's URL, e.g. "/guides/getting-started".
	Slug string

	// Title is the frontmatter title, or a humanized slug tail.
	Title string

	// Summary is the frontmatter summary.
	Summary string

	// Section is the section the slug prefix selects (zero when none).
	Section Section

	// Meta is the decoded frontmatter.
	Meta Frontmatter

	// Flags are the derived page-state booleans.
	Flags Flags

	// SourcePath is the page's path within the content FS.
	SourcePath string

	// HTML is the rendered body.
	HTML template.HTML

	// Text is the plaintext body, for search and MCP tools.
	Text string

	// TOC is the rendered outline.
	TOC []TOCItem

	// Outgoing lists the slugs this page links to via resolved
	// wikilinks, deduplicated.
	Outgoing []string

	// Missing lists unresolved wikilink literals (red links).
	Missing []string

	// Backlinks lists pages linking to this one (filled by inversion).
	Backlinks []*Entry

	// Infobox is the rendered metadata card.
	Infobox []InfoboxField

	// WordCount and ReadMinutes describe the body.
	WordCount   int
	ReadMinutes int
}

// TOCItem is one heading in an entry's rendered outline.
type TOCItem struct {
	// Level is the heading depth (2 for h2, 3 for h3, …).
	Level int

	// ID is the anchor target.
	ID string

	// Text is the visible heading text.
	Text string
}

// InfoboxField is one rendered row of an entry's metadata card.
type InfoboxField struct {
	// Label is the humanized key.
	Label string

	// HTML is the rendered value (wikilinks resolved).
	HTML template.HTML
}

// SiteInfo holds top-level branding and meta for a site.
type SiteInfo struct {
	Title       string
	Description string
	GitHubURL   string
}

// Tag is a slugged category attached to one or more entries. Display
// preserves authored casing; Slug is the slugified form ("internal-platform"),
// served at "/tag/internal-platform".
type Tag struct {
	Display string
	Slug    string
}

// TagSummary pairs a Tag with the number of entries carrying it.
type TagSummary struct {
	Tag
	Count int
}

// LetterGroup is a chunk of entries sharing a first letter. Letter is
// "A".."Z", or "#" for a non-alphabetic first rune.
type LetterGroup struct {
	Letter  string
	Entries []*Entry
}

// LetterNav is one cell of the A-Z anchor nav; Present marks letters that
// have entries so empty slots can render dimmed.
type LetterNav struct {
	Letter  string
	Present bool
}

// LexiconIndex bundles the letter-grouped entries and the parallel nav.
type LexiconIndex struct {
	Groups []LetterGroup
	Nav    []LetterNav
}

// OwnerKind distinguishes CODEOWNERS-style handle shapes.
type OwnerKind int

const (
	// OwnerKindUnknown is an unparseable handle.
	OwnerKindUnknown OwnerKind = iota

	// OwnerKindUser is a "@user" handle.
	OwnerKindUser

	// OwnerKindTeam is an "@org/team" handle.
	OwnerKindTeam
)

// OwnerHandle is a parsed CODEOWNERS-style handle:
//
//	"@user"     -> {Kind: User, User: "user"}
//	"@org/team" -> {Kind: Team, Org: "org", Team: "team"}
type OwnerHandle struct {
	Raw  string
	Kind OwnerKind
	User string
	Org  string
	Team string
}

// ParseOwnerHandle decodes one CODEOWNERS-style token. A leading "@" is
// required; a "/" makes it a team handle, otherwise a user handle.
func ParseOwnerHandle(token string) OwnerHandle {
	raw := strings.TrimSpace(token)
	handle := OwnerHandle{Raw: raw}

	if !strings.HasPrefix(raw, "@") || len(raw) < 2 {
		return handle
	}

	body := raw[1:]
	if i := strings.IndexByte(body, '/'); i >= 0 {
		handle.Kind = OwnerKindTeam
		handle.Org = body[:i]
		handle.Team = body[i+1:]

		return handle
	}

	handle.Kind = OwnerKindUser
	handle.User = body

	return handle
}

// Owner is the resolved view of an OwnerHandle that a template renders.
// Which fields populate depends on Kind and on the app's enrichers.
type Owner struct {
	Handle      OwnerHandle
	Display     string // "Ada Lovelace" for users, "Platform team" for teams
	TeamName    string // the user's team; empty for team owners
	GitHubURL   string
	Unavailable bool // enricher lookup failed; render a muted pill
}

// VerificationState buckets a verification for pill colouring.
type VerificationState int

const (
	// VerificationStateUnverified means no verified_until date.
	VerificationStateUnverified VerificationState = iota

	// VerificationStateVerified means verified_until is today or later.
	VerificationStateVerified

	// VerificationStateExpired means verified_until has passed.
	VerificationStateExpired
)

// String renders the state as its CSS class suffix ("verified",
// "expired", "unverified").
func (s VerificationState) String() string {
	switch s {
	case VerificationStateVerified:
		return "verified"
	case VerificationStateExpired:
		return "expired"
	default:
		return "unverified"
	}
}

// Verification is the per-request verification view.
type Verification struct {
	State VerificationState
	Until time.Time
}

// VerificationFor computes the state of a verified_until date at a point
// in time. A zero until means unverified.
func VerificationFor(until, now time.Time) Verification {
	if until.IsZero() {
		return Verification{State: VerificationStateUnverified}
	}

	if until.Before(startOfDay(now)) {
		return Verification{State: VerificationStateExpired, Until: until}
	}

	return Verification{State: VerificationStateVerified, Until: until}
}

func startOfDay(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())
}

// OwnerCount is one row of the owner leaderboard.
type OwnerCount struct {
	Handle string
	Count  int
}

// ExpiredEntry points at an entry whose verified_until date has elapsed.
type ExpiredEntry struct {
	Slug       string
	SourcePath string
	Title      string
	ExpiredOn  time.Time
	DaysStale  int
}

// FreshnessBar is a three-segment meter for the verification distribution.
type FreshnessBar struct {
	Verified   string
	Expired    string
	Unverified string
}

// Stats is the corpus-shape summary computed once at build time.
type Stats struct {
	DeadLinks      int
	TopOwners      []OwnerCount
	AuthorCount    int
	WantedTargets  []string
	Entries        int
	Tags           int
	CrossLinks     int
	Verified       int
	Expired        int
	Unverified     int
	ExpiredEntries []ExpiredEntry
}

// FreshnessPct is the verified share of the corpus (0 when empty).
func (s Stats) FreshnessPct() float64 {
	if s.Entries <= 0 {
		return 0
	}

	return float64(s.Verified) / float64(s.Entries) * 100
}

// MakeFreshnessBar builds a proportional three-segment meter of the given
// width. A non-empty bucket that rounds to zero cells is bumped to one so
// its colour still shows; the total never exceeds width.
func (s Stats) MakeFreshnessBar(width int) FreshnessBar {
	if width <= 0 || s.Entries <= 0 {
		return FreshnessBar{}
	}

	counts := []int{s.Verified, s.Expired, s.Unverified}

	total := s.Verified + s.Expired + s.Unverified
	if total <= 0 {
		return FreshnessBar{}
	}

	cells := apportionCells(counts, width, total)
	bumpEmptyBuckets(counts, cells)

	return FreshnessBar{
		Verified:   segmentBar(cells[0]),
		Expired:    segmentBar(cells[1]),
		Unverified: segmentBar(cells[2]),
	}
}

// apportionCells distributes width cells across counts proportionally, then
// hands leftover cells to the largest buckets until the bar is full.
func apportionCells(counts []int, width, total int) []int {
	cells := make([]int, len(counts))
	used := 0

	for i, c := range counts {
		cells[i] = c * width / total
		used += cells[i]
	}

	for used < width {
		largest := 0
		for i := range counts {
			if counts[i] > counts[largest] {
				largest = i
			}
		}

		cells[largest]++
		used++
	}

	return cells
}

// bumpEmptyBuckets gives a non-empty bucket that rounded to zero cells one
// cell, taken from the largest bucket so the total never exceeds width.
func bumpEmptyBuckets(counts, cells []int) {
	for i, c := range counts {
		if c == 0 || cells[i] > 0 {
			continue
		}

		largest := 0
		for j := range cells {
			if cells[j] > cells[largest] {
				largest = j
			}
		}

		if cells[largest] > 1 {
			cells[largest]--
			cells[i]++
		}
	}
}

// segmentBar renders one freshness segment of n cells.
func segmentBar(n int) string {
	if n <= 0 {
		return ""
	}

	return "╺" + strings.Repeat("━", n-1)
}

// Slugify lowercases, trims, and hyphenates a display string into a URL
// slug.
func Slugify(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))

	var b strings.Builder

	b.Grow(len(s))

	dash := false

	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)

			dash = false
		case r == ' ' || r == '-' || r == '_' || r == '/':
			if !dash && b.Len() > 0 {
				b.WriteByte('-')

				dash = true
			}
		}
	}

	return strings.Trim(b.String(), "-")
}

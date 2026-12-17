package repl

import (
	"sort"
	"unicode"
)

// Completion match tiers, ordered from best to worst.
const (
	matchExact = iota
	matchPrefix
	matchSubstring
	matchSubsequence
)

// candidateMatchScore captures the deterministic ranking key for one
// candidate. Lower tiers, earlier match starts, and tighter match spans rank
// ahead of larger values.
type candidateMatchScore struct {
	tier  int
	start int
	span  int
}

// betterThan reports whether s ranks ahead of other.
func (s candidateMatchScore) betterThan(other candidateMatchScore) bool {
	if s.tier != other.tier {
		return s.tier < other.tier
	}

	if s.start != other.start {
		return s.start < other.start
	}

	return s.span < other.span
}

// RankCandidates filters candidates to those matching query and orders them
// from best to worst match. Matching is fzf-style over the candidate text: a
// candidate matches when query appears as a contiguous substring (including
// middle-of-word fragments) or as a non-contiguous subsequence. An empty query
// returns a copy of candidates in their existing order.
//
// Matching is case-sensitive unless foldCase is true; folding compares
// lowercased runes without altering the returned candidates. Ranking is
// deterministic: exact matches rank before prefix matches, then contiguous
// substring matches, then non-contiguous subsequence matches. Within the
// substring and subsequence tiers, an earlier match start and a tighter match
// span rank ahead. Equal scores preserve the input order, so callers control
// the final tie-break.
func RankCandidates(query string, candidates []Candidate, foldCase bool) []Candidate {
	if len(candidates) == 0 {
		return nil
	}

	if query == "" {
		out := make([]Candidate, len(candidates))
		copy(out, candidates)

		return out
	}

	queryRunes := []rune(query)
	if foldCase {
		queryRunes = foldRunes(queryRunes)
	}

	type rankedCandidate struct {
		candidate Candidate
		score     candidateMatchScore
	}

	matches := make([]rankedCandidate, 0, len(candidates))

	for _, candidate := range candidates {
		score, ok := scoreCandidate(queryRunes, candidate.Text, foldCase)
		if !ok {
			continue
		}

		matches = append(matches, rankedCandidate{candidate: candidate, score: score})
	}

	sort.SliceStable(matches, func(i, j int) bool {
		return matches[i].score.betterThan(matches[j].score)
	})

	out := make([]Candidate, len(matches))
	for i, match := range matches {
		out[i] = match.candidate
	}

	return out
}

// scoreCandidate computes the match score for one non-empty query. ok is false
// when query does not match candidate as a substring or subsequence.
func scoreCandidate(query []rune, candidate string, foldCase bool) (candidateMatchScore, bool) {
	candidateRunes := []rune(candidate)
	if foldCase {
		candidateRunes = foldRunes(candidateRunes)
	}

	if len(query) > len(candidateRunes) {
		return candidateMatchScore{}, false
	}

	if runesEqual(candidateRunes, query) {
		return candidateMatchScore{tier: matchExact, span: len(query)}, true
	}

	if runesHasPrefix(candidateRunes, query) {
		return candidateMatchScore{tier: matchPrefix, span: len(query)}, true
	}

	if start := runesSubstringIndex(candidateRunes, query); start >= 0 {
		return candidateMatchScore{tier: matchSubstring, start: start, span: len(query)}, true
	}

	if start, last, ok := subsequenceSpan(query, candidateRunes); ok {
		return candidateMatchScore{
			tier:  matchSubsequence,
			start: start,
			span:  last - start + 1,
		}, true
	}

	return candidateMatchScore{}, false
}

// foldRunes returns a copy of runes lowercased rune by rune.
func foldRunes(runes []rune) []rune {
	folded := make([]rune, len(runes))
	for i, r := range runes {
		folded[i] = unicode.ToLower(r)
	}

	return folded
}

// runesEqual reports whether a and b contain the same runes in order.
func runesEqual(a, b []rune) bool {
	if len(a) != len(b) {
		return false
	}

	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}

	return true
}

// runesHasPrefix reports whether candidate starts with query.
func runesHasPrefix(candidate, query []rune) bool {
	if len(query) > len(candidate) {
		return false
	}

	return runesEqual(candidate[:len(query)], query)
}

// runesSubstringIndex returns the rune offset of the first contiguous
// occurrence of query in candidate, or -1 when absent.
func runesSubstringIndex(candidate, query []rune) int {
	if len(query) == 0 {
		return 0
	}

	for start := 0; start <= len(candidate)-len(query); start++ {
		if runesEqual(candidate[start:start+len(query)], query) {
			return start
		}
	}

	return -1
}

// subsequenceSpan greedily matches query runes in order across candidate and
// returns the first and last matched rune offsets plus whether every query
// rune matched.
func subsequenceSpan(query, candidate []rune) (start, last int, ok bool) {
	if len(query) == 0 {
		return 0, 0, true
	}

	matched := 0
	start = -1

	for i, r := range candidate {
		if r != query[matched] {
			continue
		}

		if matched == 0 {
			start = i
		}

		matched++

		if matched == len(query) {
			return start, i, true
		}
	}

	return 0, 0, false
}

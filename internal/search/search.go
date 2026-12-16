package search

import (
	"strings"
	"unicode"
)

const (
	scoreExact       = 1000
	scorePrefix      = 800
	scoreSubstring   = 500
	scoreSubsequence = 100
	maxSubseqScore   = scoreSubstring - 1
)

// Match reports whether query fuzzy-matches any of candidates (case-insensitive)
// and returns the highest score across candidates. An empty or whitespace-only
// query matches every candidate with score 0.
//
// Scoring tiers are strictly ordered: exact > prefix > substring > subsequence.
func Match(query string, candidates ...string) (bool, int) {
	q := strings.TrimSpace(query)
	if q == "" {
		return true, 0
	}
	qRunes := []rune(strings.ToLower(q))

	matched := false
	best := 0
	for _, cand := range candidates {
		if cand == "" {
			continue
		}
		if ok, score := matchOne(qRunes, []rune(strings.ToLower(cand))); ok {
			if !matched || score > best {
				matched = true
				best = score
			}
		}
	}
	return matched, best
}

// MatchSubstring reports whether query appears as a contiguous case-insensitive
// substring in any of candidates and returns the highest match score. Prefer
// this over Match for long prose (command descriptions, flag usage text) so
// short 2-3 character queries do not match scattered letters across sentences.
func MatchSubstring(query string, candidates ...string) (bool, int) {
	q := strings.TrimSpace(query)
	if q == "" {
		return true, 0
	}
	qRunes := []rune(strings.ToLower(q))

	matched := false
	best := 0
	for _, cand := range candidates {
		if cand == "" {
			continue
		}
		target := []rune(strings.ToLower(cand))
		if len(qRunes) > len(target) {
			continue
		}
		if idx := indexRunes(target, qRunes); idx >= 0 {
			bonus := 0
			if idx == 0 || isBoundary(target[idx-1]) {
				bonus = 60
			}
			score := max(1, scoreSubstring+bonus-idx)
			if !matched || score > best {
				matched = true
				best = score
			}
		}
	}
	return matched, best
}

func matchOne(query, target []rune) (bool, int) {
	if len(query) == 0 {
		return true, 0
	}
	if len(query) > len(target) {
		return false, 0
	}

	// Fast-path exact, prefix, and contiguous substring matches.
	if runesEqual(query, target) {
		return true, scoreExact
	}
	if runesEqual(query, target[:len(query)]) {
		return true, max(scoreSubstring+1, scorePrefix-(len(target)-len(query)))
	}
	if idx := indexRunes(target, query); idx >= 0 {
		bonus := 0
		if idx > 0 && isBoundary(target[idx-1]) {
			bonus = 60
		}
		return true, max(scoreSubstring, scoreSubstring+bonus-idx)
	}

	// Fuzzy subsequence match: every rune of query must appear in order.
	score := scoreSubsequence
	qi := 0
	lastMatch := -1
	for ti, tr := range target {
		if tr != query[qi] {
			continue
		}
		if ti == 0 {
			score += 25
		} else if isBoundary(target[ti-1]) {
			score += 20
		}
		if lastMatch >= 0 {
			if ti == lastMatch+1 {
				score += 15
			} else {
				score -= ti - lastMatch - 1
			}
		}
		lastMatch = ti
		qi++
		if qi == len(query) {
			if score < 1 {
				score = 1
			}
			if score > maxSubseqScore {
				score = maxSubseqScore
			}
			return true, score
		}
	}
	return false, 0
}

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

func indexRunes(haystack, needle []rune) int {
	limit := len(haystack) - len(needle)
	for i := 0; i <= limit; i++ {
		if runesEqual(haystack[i:i+len(needle)], needle) {
			return i
		}
	}
	return -1
}

func isBoundary(r rune) bool {
	return unicode.IsSpace(r) || r == '-' || r == '_' || r == '/' || r == '.' || r == ':'
}

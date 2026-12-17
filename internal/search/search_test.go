package search_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/oakwood-commons/cobra-explorer/internal/search"
	"github.com/oakwood-commons/cobra-explorer/internal/theme"
)

func TestMatch_EmptyQueryMatchesEverything(t *testing.T) {
	ok, score := search.Match("", "anything")
	assert.True(t, ok)
	assert.Equal(t, 0, score)

	ok, score = search.Match("   ", "")
	assert.True(t, ok)
	assert.Equal(t, 0, score)
}

func TestMatch_Cases(t *testing.T) {
	tests := []struct {
		name       string
		query      string
		candidates []string
		wantMatch  bool
	}{
		{"exact", "server", []string{"server"}, true},
		{"case insensitive", "SeRvEr", []string{"server"}, true},
		{"prefix", "ser", []string{"server"}, true},
		{"substring", "ver", []string{"server"}, true},
		{"subsequence", "srv", []string{"server"}, true},
		{"multi-word path", "run srv", []string{"run server"}, true},
		{"second candidate matches", "cfg", []string{"deploy", "config file path"}, true},
		{"unicode runes", "café", []string{"my café cmd"}, true},
		{"out of order fails", "vsr", []string{"server"}, false},
		{"query longer than target fails", "servers", []string{"server"}, false},
		{"empty candidates fails", "abc", []string{"", ""}, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ok, _ := search.Match(tt.query, tt.candidates...)
			assert.Equal(t, tt.wantMatch, ok)
		})
	}
}

func TestMatch_ScoreRankingAndBounds(t *testing.T) {
	okExact, sExact := search.Match("port", "port")
	okPrefix, sPrefix := search.Match("port", "port-forward")
	okBoundary, sBoundary := search.Match("port", "http-port")
	okSubstr, sSubstr := search.Match("port", "export")
	okFuzzy, sFuzzy := search.Match("port", "p_o_r_t")

	assert.True(t, okExact && okPrefix && okBoundary && okSubstr && okFuzzy)
	assert.Greater(t, sExact, sPrefix)
	assert.Greater(t, sPrefix, sBoundary)
	assert.Greater(t, sBoundary, sSubstr)
	assert.Greater(t, sSubstr, sFuzzy)

	// Long non-contiguous subsequence must stay below substring tier and positive.
	longQuery := strings.Repeat("a", 40)
	longTarget := "a_" + strings.Repeat("a", 39)
	okLong, sLong := search.Match(longQuery, longTarget)
	assert.True(t, okLong)
	assert.GreaterOrEqual(t, sLong, 1)
	assert.Less(t, sLong, sSubstr, "subsequence must never outrank a contiguous substring")

	// Wide gap subsequence must clamp >= 1 (never negative).
	okWide, sWide := search.Match("az", "a"+strings.Repeat("x", 500)+"z")
	assert.True(t, okWide)
	assert.GreaterOrEqual(t, sWide, 1)
}

func TestMatchSubstring(t *testing.T) {
	ok, _ := search.MatchSubstring("background", "Process background jobs")
	assert.True(t, ok)

	ok, _ = search.MatchSubstring("bgj", "Process background jobs")
	assert.False(t, ok, "MatchSubstring must reject scattered subsequences in prose")

	ok, _ = search.MatchSubstring("", "anything")
	assert.True(t, ok)
}

func TestApplyTheme(t *testing.T) {
	ti := search.NewInput("search...", theme.Default())
	darkBar := search.RenderBar(ti, 30, theme.Default())

	search.ApplyTheme(&ti, theme.Light())
	lightBar := search.RenderBar(ti, 30, theme.Light())
	assert.NotEqual(t, darkBar, lightBar, "ApplyTheme must update search bar textinput styles")
}

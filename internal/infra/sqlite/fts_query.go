package sqlite

import (
	"strings"
	"unicode"
)

// buildFTSQuery turns a natural-language query into a safe FTS5 MATCH
// expression: it splits on non-word runes, quotes each token and joins tokens
// with OR so punctuation (questions, dashes, accents) cannot produce FTS5
// syntax errors. It returns ok=false when there are no tokens.
func buildFTSQuery(text string) (string, bool) {
	orQuery, _, ok := buildFTSQueries(text)
	return orQuery, ok
}

// buildFTSQueries returns both safe FTS5 MATCH expressions from the same
// quoted token list: OR (default matching, unchanged) and AND (all tokens,
// used to identify full-query matches for ranking).
func buildFTSQueries(text string) (orQuery, andQuery string, ok bool) {
	var tokens []string
	var token strings.Builder
	flush := func() {
		if token.Len() == 0 {
			return
		}
		tokens = append(tokens, `"`+token.String()+`"`)
		token.Reset()
	}
	for _, r := range text {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsMark(r) {
			token.WriteRune(r)
		} else {
			flush()
		}
	}
	flush()
	if len(tokens) == 0 {
		return "", "", false
	}
	return strings.Join(tokens, " OR "), strings.Join(tokens, " AND "), true
}

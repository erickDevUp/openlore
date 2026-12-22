package locomo

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Qwen3 tokenizer identity pinned for the LoCoMo v2 token cutoffs.
const (
	QwenTokenizerName     = "Qwen/Qwen3-0.6B"
	QwenTokenizerRevision = "c1899de289a04d12100db370d81485cdf75e47ca"
	// QwenTokenizerRegex is the pre-tokenizer Split regex shipped in
	// Qwen3-0.6B's tokenizer.json. LoadQwenTokenizer rejects any other regex.
	QwenTokenizerRegex = `(?i:'s|'t|'re|'ve|'m|'ll|'d)|[^\r\n\p{L}\p{N}]?\p{L}+|\p{N}| ?[^\s\p{L}\p{N}]+[\r\n]*|\s*[\r\n]+|\s+(?!\S)|\s+`
)

type bpePair struct{ a, b string }

// QwenTokenizer is a pure-Go implementation of the Qwen3 byte-level BPE
// tokenizer pipeline used by the benchmark: Split pre-tokenizer regex,
// ByteLevel byte mapping, rank-ordered BPE merges, no special tokens.
//
// shortcut: the tokenizer.json NFC normalizer is not applied; LoCoMo turns and
// questions are already NFC (verified), and results are joined with "\n" so
// concatenation stays NFC. Revisit if non-NFC input reaches this tokenizer.
// shortcut: added/special tokens are not extracted from input text; LoCoMo
// text contains no "<|" sequences (verified) and cutoffs use no special tokens.
type QwenTokenizer struct {
	vocab      map[string]int
	merges     map[bpePair]int
	byteToRune [256]rune
	cache      map[string][]string
}

type tokenizerFile struct {
	Normalizer *struct {
		Type string `json:"type"`
	} `json:"normalizer"`
	PreTokenizer struct {
		Type          string `json:"type"`
		PreTokenizers []struct {
			Type    string `json:"type"`
			Pattern struct {
				Regex string `json:"Regex"`
			} `json:"pattern"`
			UseRegex       *bool `json:"use_regex"`
			AddPrefixSpace *bool `json:"add_prefix_space"`
		} `json:"pretokenizers"`
	} `json:"pre_tokenizer"`
	Model struct {
		Type   string            `json:"type"`
		Vocab  map[string]int    `json:"vocab"`
		Merges []json.RawMessage `json:"merges"`
	} `json:"model"`
}

// LoadQwenTokenizer loads a Qwen3 tokenizer.json from a path outside the
// repository. It validates the expected BPE/pre-tokenizer layout.
func LoadQwenTokenizer(path string) (*QwenTokenizer, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("locomo: read tokenizer %q: %w", path, err)
	}
	var tf tokenizerFile
	if err := json.Unmarshal(data, &tf); err != nil {
		return nil, fmt.Errorf("locomo: decode tokenizer %q: %w", path, err)
	}
	if tf.Model.Type != "BPE" {
		return nil, fmt.Errorf("locomo: tokenizer %q: model.type = %q, want BPE", path, tf.Model.Type)
	}
	if len(tf.Model.Vocab) == 0 {
		return nil, fmt.Errorf("locomo: tokenizer %q: empty vocab", path)
	}
	if len(tf.Model.Merges) == 0 {
		return nil, fmt.Errorf("locomo: tokenizer %q: empty merges", path)
	}
	if tf.Normalizer != nil && tf.Normalizer.Type != "" && tf.Normalizer.Type != "NFC" {
		return nil, fmt.Errorf("locomo: tokenizer %q: unsupported normalizer %q", path, tf.Normalizer.Type)
	}
	if tf.PreTokenizer.Type != "Sequence" || len(tf.PreTokenizer.PreTokenizers) != 2 {
		return nil, fmt.Errorf("locomo: tokenizer %q: unsupported pre_tokenizer layout", path)
	}
	split := tf.PreTokenizer.PreTokenizers[0]
	byteLevel := tf.PreTokenizer.PreTokenizers[1]
	if split.Type != "Split" || split.Pattern.Regex != QwenTokenizerRegex {
		return nil, fmt.Errorf("locomo: tokenizer %q: unsupported pre-tokenizer regex", path)
	}
	if byteLevel.Type != "ByteLevel" || (byteLevel.UseRegex != nil && *byteLevel.UseRegex) ||
		(byteLevel.AddPrefixSpace != nil && *byteLevel.AddPrefixSpace) {
		return nil, fmt.Errorf("locomo: tokenizer %q: unsupported byte-level pre-tokenizer", path)
	}

	merges := make(map[bpePair]int, len(tf.Model.Merges))
	for rank, raw := range tf.Model.Merges {
		var pair [2]string
		if err := json.Unmarshal(raw, &pair); err != nil {
			var joined string
			if err2 := json.Unmarshal(raw, &joined); err2 != nil {
				return nil, fmt.Errorf("locomo: tokenizer %q: merge %d: unsupported format", path, rank)
			}
			parts := strings.SplitN(joined, " ", 2)
			if len(parts) != 2 {
				return nil, fmt.Errorf("locomo: tokenizer %q: merge %d: %q is not a pair", path, rank, joined)
			}
			pair = [2]string{parts[0], parts[1]}
		}
		key := bpePair{a: pair[0], b: pair[1]}
		if _, dup := merges[key]; !dup {
			merges[key] = rank
		}
	}

	tok := &QwenTokenizer{
		vocab:  tf.Model.Vocab,
		merges: merges,
		cache:  make(map[string][]string),
	}
	tok.byteToRune = buildByteToRune()
	return tok, nil
}

// buildByteToRune builds the GPT-2/Qwen byte-to-unicode table: printable
// bytes map to themselves, the rest map to U+0100+n in byte order.
func buildByteToRune() [256]rune {
	var table [256]rune
	printable := func(b int) bool {
		return (b >= '!' && b <= '~') || (b >= 0xA1 && b <= 0xAC) || (b >= 0xAE && b <= 0xFF)
	}
	next := 256
	for b := 0; b < 256; b++ {
		if printable(b) {
			table[b] = rune(b)
		} else {
			table[b] = rune(next)
			next++
		}
	}
	return table
}

// Tokenize returns the byte-level token strings for text.
func (t *QwenTokenizer) Tokenize(text string) []string {
	var out []string
	for _, piece := range qwenPreTokenize(text) {
		out = append(out, t.bpe(piece)...)
	}
	return out
}

// CountTokens returns the number of tokens for text.
func (t *QwenTokenizer) CountTokens(text string) int {
	n := 0
	for _, piece := range qwenPreTokenize(text) {
		n += len(t.bpe(piece))
	}
	return n
}

// TokenOffsets returns byte offsets into text after each token: offsets[0] is
// 0 and offsets[len-1] is len(text). Each byte-level rune is exactly one input
// byte, so prefix text after N tokens is text[:offsets[N]].
func (t *QwenTokenizer) TokenOffsets(text string) []int {
	offsets := []int{0}
	pos := 0
	for _, piece := range qwenPreTokenize(text) {
		for _, tok := range t.bpe(piece) {
			pos += utf8.RuneCountInString(tok)
			offsets = append(offsets, pos)
		}
	}
	return offsets
}

// TruncateToTokens returns the decoded text of the first maxTokens tokens.
func (t *QwenTokenizer) TruncateToTokens(text string, maxTokens int) string {
	if maxTokens <= 0 {
		return ""
	}
	offsets := t.TokenOffsets(text)
	n := len(offsets) - 1
	if maxTokens >= n {
		return text
	}
	return text[:offsets[maxTokens]]
}

func (t *QwenTokenizer) bpe(piece string) []string {
	if cached, ok := t.cache[piece]; ok {
		return cached
	}
	syms := make([]string, 0, len(piece))
	for i := 0; i < len(piece); i++ {
		syms = append(syms, string(t.byteToRune[piece[i]]))
	}
	for len(syms) > 1 {
		bestRank := -1
		bestA, bestB := "", ""
		for i := 0; i+1 < len(syms); i++ {
			rank, ok := t.merges[bpePair{a: syms[i], b: syms[i+1]}]
			if !ok {
				continue
			}
			if bestRank < 0 || rank < bestRank {
				bestRank, bestA, bestB = rank, syms[i], syms[i+1]
			}
		}
		if bestRank < 0 {
			break
		}
		merged := make([]string, 0, len(syms))
		for i := 0; i < len(syms); {
			if i+1 < len(syms) && syms[i] == bestA && syms[i+1] == bestB {
				merged = append(merged, bestA+bestB)
				i += 2
				continue
			}
			merged = append(merged, syms[i])
			i++
		}
		syms = merged
	}
	t.cache[piece] = syms
	return syms
}

// qwenPreTokenize splits text with the Qwen3 Split regex, implemented by hand
// because RE2 has no lookahead for the `\s+(?!\S)` alternative.
func qwenPreTokenize(text string) []string {
	r := []rune(text)
	n := len(r)
	if n == 0 {
		return nil
	}
	out := make([]string, 0, n/4+1)
	for i := 0; i < n; {
		end := matchQwenPiece(r, i)
		if end <= i {
			end = i + 1
		}
		out = append(out, string(r[i:end]))
		i = end
	}
	return out
}

func isQwenLetter(c rune) bool { return unicode.IsLetter(c) }
func isQwenNumber(c rune) bool { return unicode.IsNumber(c) }
func isQwenSpace(c rune) bool  { return unicode.IsSpace(c) }
func isQwenOther(c rune) bool {
	return !isQwenSpace(c) && !isQwenLetter(c) && !isQwenNumber(c)
}

// matchQwenPiece returns the end rune index of the first regex alternative
// matching at r[i], mirroring ordered alternation and greedy quantifiers.
func matchQwenPiece(r []rune, i int) int {
	n := len(r)
	// 1. (?i:'s|'t|'re|'ve|'m|'ll|'d)
	if r[i] == '\'' && i+1 < n {
		switch unicode.ToLower(r[i+1]) {
		case 's', 't', 'm', 'd':
			return i + 2
		case 'r', 'v':
			if i+2 < n && unicode.ToLower(r[i+2]) == 'e' {
				return i + 3
			}
		case 'l':
			if i+2 < n && unicode.ToLower(r[i+2]) == 'l' {
				return i + 3
			}
		}
	}
	// 2. [^\r\n\p{L}\p{N}]?\p{L}+
	if i+1 < n && isQwenLetter(r[i+1]) && r[i] != '\r' && r[i] != '\n' && !isQwenLetter(r[i]) && !isQwenNumber(r[i]) {
		j := i + 1
		for j < n && isQwenLetter(r[j]) {
			j++
		}
		return j
	}
	if isQwenLetter(r[i]) {
		j := i
		for j < n && isQwenLetter(r[j]) {
			j++
		}
		return j
	}
	// 3. \p{N}
	if isQwenNumber(r[i]) {
		return i + 1
	}
	// 4. ?[^\s\p{L}\p{N}]+[\r\n]*
	if r[i] == ' ' && i+1 < n && isQwenOther(r[i+1]) {
		j := i + 1
		for j < n && isQwenOther(r[j]) {
			j++
		}
		for j < n && (r[j] == '\r' || r[j] == '\n') {
			j++
		}
		return j
	}
	if isQwenOther(r[i]) {
		j := i
		for j < n && isQwenOther(r[j]) {
			j++
		}
		for j < n && (r[j] == '\r' || r[j] == '\n') {
			j++
		}
		return j
	}
	// Whitespace alternatives.
	if isQwenSpace(r[i]) {
		j := i
		for j < n && isQwenSpace(r[j]) {
			j++
		}
		// 5. \s*[\r\n]+: greedy \s* backtracks to the last CR/LF in the run,
		// then [\r\n]+ consumes it.
		lastNewline := -1
		for k := j - 1; k >= i; k-- {
			if r[k] == '\r' || r[k] == '\n' {
				lastNewline = k
				break
			}
		}
		if lastNewline >= 0 {
			return lastNewline + 1
		}
		// 6. \s+(?!\S): keep the last whitespace attached to the next
		// non-space rune; at end of input the whole run matches.
		if j == n {
			return j
		}
		if j-i >= 2 {
			return j - 1
		}
		// 7. \s+
		return j
	}
	return i + 1
}

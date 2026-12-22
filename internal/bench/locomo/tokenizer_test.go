package locomo

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func loadTinyTokenizer(t *testing.T) *QwenTokenizer {
	t.Helper()
	tok, err := LoadQwenTokenizer(filepath.Join("testdata", "tiny-qwen-tokenizer.json"))
	if err != nil {
		t.Fatalf("LoadQwenTokenizer: %v", err)
	}
	return tok
}

func TestQwenTokenizerMatchesReferenceTokens(t *testing.T) {
	tok := loadTinyTokenizer(t)
	// Expected token strings match the HuggingFace tokenizers library output
	// for the same tokenizer.json fixture (tokenizers 1.0.0).
	cases := []struct {
		text string
		want []string
	}{
		{" the cat", []string{"Ġth", "e", "Ġ", "c", "a", "t"}},
		{"the cat", []string{"t", "he", "Ġ", "c", "a", "t"}},
		{"  hello\nworld", []string{"Ġ", "Ġ", "he", "l", "l", "o", "Ċ", "w", "o", "r", "l", "d"}},
		{"Take care, bye!", []string{"T", "a", "k", "e", "Ġ", "c", "a", "r", "e", ",", "Ġ", "b", "y", "e", "!"}},
		{"I'm here, isn't it?", []string{"I", "'", "m", "Ġ", "he", "r", "e", ",", "Ġ", "i", "s", "n", "'", "t", "Ġ", "i", "t", "?"}},
	}
	for _, tc := range cases {
		got := tok.Tokenize(tc.text)
		if !reflect.DeepEqual(got, tc.want) {
			t.Errorf("Tokenize(%q) = %v, want %v", tc.text, got, tc.want)
		}
		if n := tok.CountTokens(tc.text); n != len(tc.want) {
			t.Errorf("CountTokens(%q) = %d, want %d", tc.text, n, len(tc.want))
		}
	}
}

func TestQwenPreTokenize(t *testing.T) {
	cases := []struct {
		text string
		want []string
	}{
		{" the cat", []string{" the", " cat"}},
		{"  hello\nworld", []string{" ", " hello", "\n", "world"}},
		{"Take care, bye!", []string{"Take", " care", ",", " bye", "!"}},
		{"I'm here, isn't it?", []string{"I", "'m", " here", ",", " isn", "'t", " it", "?"}},
		{"abc123", []string{"abc", "1", "2", "3"}},
		{"a  b", []string{"a", " ", " b"}},
		{"a  ", []string{"a", "  "}},
		{"a\n b", []string{"a", "\n", " b"}},
		{"  \n\n x", []string{"  \n\n", " x"}},
		{" \n  x", []string{" \n", " ", " x"}},
		{"", nil},
	}
	for _, tc := range cases {
		got := qwenPreTokenize(tc.text)
		if len(got) == 0 && len(tc.want) == 0 {
			continue
		}
		if !reflect.DeepEqual(got, tc.want) {
			t.Errorf("qwenPreTokenize(%q) = %q, want %q", tc.text, got, tc.want)
		}
	}
}

func TestQwenTokenizerTruncateAndOffsets(t *testing.T) {
	tok := loadTinyTokenizer(t)
	text := "the cat"
	offsets := tok.TokenOffsets(text)
	wantOffsets := []int{0, 1, 3, 4, 5, 6, 7}
	if !reflect.DeepEqual(offsets, wantOffsets) {
		t.Fatalf("TokenOffsets(%q) = %v, want %v", text, offsets, wantOffsets)
	}
	if got := tok.TruncateToTokens(text, 0); got != "" {
		t.Errorf("TruncateToTokens(0) = %q, want empty", got)
	}
	if got := tok.TruncateToTokens(text, 2); got != "the" {
		t.Errorf("TruncateToTokens(2) = %q, want %q", got, "the")
	}
	if got := tok.TruncateToTokens(text, 3); got != "the " {
		t.Errorf("TruncateToTokens(3) = %q, want %q", got, "the ")
	}
	if got := tok.TruncateToTokens(text, 100); got != text {
		t.Errorf("TruncateToTokens(100) = %q, want %q", got, text)
	}

	unicodeText := "Take care, bye!"
	unicodeOffsets := tok.TokenOffsets(unicodeText)
	if unicodeOffsets[len(unicodeOffsets)-1] != len(unicodeText) {
		t.Fatalf("last offset = %d, want %d bytes", unicodeOffsets[len(unicodeOffsets)-1], len(unicodeText))
	}
}

func TestBuildByteToRuneIsBijective(t *testing.T) {
	table := buildByteToRune()
	seen := make(map[rune]int, 256)
	for b, r := range table {
		if prev, dup := seen[r]; dup {
			t.Fatalf("bytes %d and %d map to same rune %q", prev, b, r)
		}
		seen[r] = b
	}
	for _, b := range []byte{'!', '~', 'A', 'a', '0'} {
		if table[b] != rune(b) {
			t.Errorf("printable byte %q mapped to %q", b, table[b])
		}
	}
}

func TestLoadQwenTokenizerValidation(t *testing.T) {
	if _, err := LoadQwenTokenizer(filepath.Join(t.TempDir(), "missing.json")); err == nil || !strings.Contains(err.Error(), "read tokenizer") {
		t.Fatalf("missing file error = %v", err)
	}
	fixture, err := os.ReadFile(filepath.Join("testdata", "tiny-qwen-tokenizer.json"))
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	cases := []struct {
		name string
		body string
		want string
	}{
		{"bad json", "{", "decode tokenizer"},
		{"wrong model", `{"model":{"type":"WordPiece","vocab":{"a":0},"merges":[["a","b"]]}}`, "model.type"},
		{"empty vocab", `{"model":{"type":"BPE","vocab":{},"merges":[["a","b"]]}}`, "empty vocab"},
		{"empty merges", `{"model":{"type":"BPE","vocab":{"a":0},"merges":[]}}`, "empty merges"},
		{"wrong normalizer", `{"normalizer":{"type":"NFKC"},"model":{"type":"BPE","vocab":{"a":0},"merges":[["a","b"]]}}`, "unsupported normalizer"},
		{"wrong regex", `{"pre_tokenizer":{"type":"Sequence","pretokenizers":[{"type":"Split","pattern":{"Regex":"x"}},{"type":"ByteLevel"}]},"model":{"type":"BPE","vocab":{"a":0},"merges":[["a","b"]]}}`, "unsupported pre-tokenizer regex"},
		{"missing pretokenizers", `{"pre_tokenizer":{"type":"Sequence"},"model":{"type":"BPE","vocab":{"a":0},"merges":[["a","b"]]}}`, "unsupported pre_tokenizer layout"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "tokenizer.json")
			if err := os.WriteFile(path, []byte(tc.body), 0o600); err != nil {
				t.Fatalf("write tokenizer: %v", err)
			}
			_, err := LoadQwenTokenizer(path)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error = %v, want substring %q", err, tc.want)
			}
		})
	}
	// The fixture itself loads cleanly.
	path := filepath.Join(t.TempDir(), "tokenizer.json")
	if err := os.WriteFile(path, fixture, 0o600); err != nil {
		t.Fatalf("write fixture: %v", err)
	}
	if _, err := LoadQwenTokenizer(path); err != nil {
		t.Fatalf("LoadQwenTokenizer(fixture): %v", err)
	}
}

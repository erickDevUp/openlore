package knowledge

import (
	"path"
	"regexp"
	"strings"
	"unicode/utf8"
)

// Chunk is one normalized document chunk before persistence.
type Chunk struct {
	Ordinal     int
	HeadingPath string
	Text        string
	NTokens     int
}

var atxHeading = regexp.MustCompile(`^ {0,3}(#{1,6})[ \t]+(.*?)\s*$`)

// EstimateTokens approximates tokens as ceil(runes/4).
func EstimateTokens(text string) int {
	runes := utf8.RuneCountInString(text)
	if runes == 0 {
		return 0
	}
	return (runes + 3) / 4
}

func isMarkdown(source, content string) bool {
	switch strings.ToLower(path.Ext(strings.ReplaceAll(source, "\\", "/"))) {
	case ".md", ".markdown":
		return true
	}
	for _, line := range splitLines(content) {
		if level, _, ok := parseHeading(line); ok && level >= 1 {
			return true
		}
	}
	return false
}

func splitLines(content string) []string {
	content = strings.ReplaceAll(content, "\r\n", "\n")
	content = strings.ReplaceAll(content, "\r", "\n")
	return strings.Split(content, "\n")
}

func parseHeading(line string) (int, string, bool) {
	m := atxHeading.FindStringSubmatch(line)
	if m == nil {
		return 0, "", false
	}
	return len(m[1]), strings.TrimSpace(m[2]), true
}

// ChunkContent splits content into markdown heading sections or plain-text
// paragraphs, skipping whitespace-only chunks.
func ChunkContent(source, content string) []Chunk {
	if isMarkdown(source, content) {
		return chunkMarkdown(content)
	}
	return chunkPlain(content)
}

func chunkMarkdown(content string) []Chunk {
	type heading struct {
		level int
		text  string
	}
	var chunks []Chunk
	var stack []heading
	var body []string
	flush := func() {
		text := strings.TrimSpace(strings.Join(body, "\n"))
		body = body[:0]
		if text == "" {
			return
		}
		parts := make([]string, len(stack))
		for i, h := range stack {
			parts[i] = h.text
		}
		chunks = append(chunks, Chunk{
			Ordinal:     len(chunks),
			HeadingPath: strings.Join(parts, " > "),
			Text:        text,
			NTokens:     EstimateTokens(text),
		})
	}
	for _, line := range splitLines(content) {
		if level, text, ok := parseHeading(line); ok {
			flush()
			for len(stack) > 0 && stack[len(stack)-1].level >= level {
				stack = stack[:len(stack)-1]
			}
			stack = append(stack, heading{level: level, text: text})
			continue
		}
		body = append(body, line)
	}
	flush()
	return chunks
}

func chunkPlain(content string) []Chunk {
	var chunks []Chunk
	var para []string
	flush := func() {
		text := strings.TrimSpace(strings.Join(para, "\n"))
		para = para[:0]
		if text == "" {
			return
		}
		chunks = append(chunks, Chunk{
			Ordinal: len(chunks),
			Text:    text,
			NTokens: EstimateTokens(text),
		})
	}
	for _, line := range splitLines(content) {
		if strings.TrimSpace(line) == "" {
			flush()
			continue
		}
		para = append(para, line)
	}
	flush()
	return chunks
}

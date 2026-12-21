package knowledge_test

import (
	"testing"

	"openlore/internal/features/knowledge"
)

func TestChunkContentMarkdownHeadingsAndPaths(t *testing.T) {
	content := "Preamble line.\n\n# Intro\nIntro text\n\n## Details\nDetails text\n### Deep\nDeep text\n## Next\nNext text\n# End\nEnd text\n"
	chunks := knowledge.ChunkContent("guide.md", content)
	want := []struct {
		path string
		text string
	}{
		{"", "Preamble line."},
		{"Intro", "Intro text"},
		{"Intro > Details", "Details text"},
		{"Intro > Details > Deep", "Deep text"},
		{"Intro > Next", "Next text"},
		{"End", "End text"},
	}
	if len(chunks) != len(want) {
		t.Fatalf("got %d chunks, want %d: %+v", len(chunks), len(want), chunks)
	}
	for i, w := range want {
		if chunks[i].Ordinal != i {
			t.Errorf("chunk %d ordinal = %d, want %d", i, chunks[i].Ordinal, i)
		}
		if chunks[i].HeadingPath != w.path {
			t.Errorf("chunk %d heading = %q, want %q", i, chunks[i].HeadingPath, w.path)
		}
		if chunks[i].Text != w.text {
			t.Errorf("chunk %d text = %q, want %q", i, chunks[i].Text, w.text)
		}
	}

	// Markdown is also detected from ATX headings in a .txt source.
	byContent := knowledge.ChunkContent("notes.txt", "# Title\r\n\r\nBody\r\n")
	if len(byContent) != 1 || byContent[0].HeadingPath != "Title" || byContent[0].Text != "Body" {
		t.Fatalf("content-detected markdown chunks = %+v", byContent)
	}
}

func TestChunkContentSkipsEmptySectionsAndPlainParagraphs(t *testing.T) {
	md := "# Empty\n\n   \n# Full\nbody one\n## Sub\n\n# Last\nbody two"
	chunks := knowledge.ChunkContent("doc.markdown", md)
	if len(chunks) != 2 {
		t.Fatalf("markdown chunks = %+v, want 2", chunks)
	}
	if chunks[0].HeadingPath != "Full" || chunks[0].Text != "body one" {
		t.Fatalf("chunk 0 = %+v", chunks[0])
	}
	if chunks[1].HeadingPath != "Last" || chunks[1].Text != "body two" {
		t.Fatalf("chunk 1 = %+v", chunks[1])
	}

	plain := "uno\ndos\n\n\n tres \n\ncuatro\r\n"
	paras := knowledge.ChunkContent("notes.txt", plain)
	if len(paras) != 3 {
		t.Fatalf("plain chunks = %+v, want 3", paras)
	}
	want := []string{"uno\ndos", "tres", "cuatro"}
	for i, w := range want {
		if paras[i].Text != w || paras[i].HeadingPath != "" || paras[i].Ordinal != i {
			t.Errorf("plain chunk %d = %+v, want text %q", i, paras[i], w)
		}
	}
}

func TestChunkContentTokensCeilRunesOverFour(t *testing.T) {
	chunks := knowledge.ChunkContent("notes.txt", "café ñandú") // 10 runes
	if len(chunks) != 1 {
		t.Fatalf("chunks = %+v", chunks)
	}
	if chunks[0].NTokens != 3 {
		t.Fatalf("n_tokens = %d, want 3", chunks[0].NTokens)
	}
	if got := knowledge.EstimateTokens("abcd"); got != 1 {
		t.Fatalf("EstimateTokens(abcd) = %d, want 1", got)
	}
	if got := knowledge.EstimateTokens("abcde"); got != 2 {
		t.Fatalf("EstimateTokens(abcde) = %d, want 2", got)
	}
}

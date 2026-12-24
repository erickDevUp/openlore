package banks

import (
	"errors"
	"testing"

	"openlore/internal/modelregistry"
)

func TestDefaultConfigIsHybrid(t *testing.T) {
	defaultModel := modelregistry.Default()
	cfg := DefaultConfig()
	if cfg.Embedding == nil || cfg.Embedding.Model != defaultModel.ID || cfg.Embedding.Dim != defaultModel.Dim {
		t.Fatalf("DefaultConfig embedding = %+v, want %s/%d", cfg.Embedding, defaultModel.ID, defaultModel.Dim)
	}
	if cfg.Retrieval.TopK != DefaultTopK || cfg.Retrieval.ContextTokens != DefaultContextTokens {
		t.Fatalf("DefaultConfig retrieval = %+v, want top_k=%d context_tokens=%d", cfg.Retrieval, DefaultTopK, DefaultContextTokens)
	}
	parsed, err := ParseConfig(DefaultConfigJSON())
	if err != nil {
		t.Fatalf("ParseConfig(DefaultConfigJSON()): %v", err)
	}
	if active := parsed.ActiveEmbedding(); active == nil || active.Model != defaultModel.ID || active.Dim != defaultModel.Dim {
		t.Fatalf("DefaultConfigJSON embedding = %+v, want %s/%d", active, defaultModel.ID, defaultModel.Dim)
	}
}

func TestParseConfigValidAndMalformedEmbedding(t *testing.T) {
	valid := []struct {
		name    string
		raw     string
		model   string
		dim     int
		topK    int
		context int
	}{
		{"empty", "", "", 0, 10, 800},
		{"empty object", "{}", "", 0, 10, 800},
		{"null embedding", `{"embedding":null}`, "", 0, 10, 800},
		{"valid embedding", `{"embedding":{"model":"m","dim":4}}`, "m", 4, 10, 800},
		{"custom retrieval", `{"embedding":{"model":"m","dim":4},"retrieval":{"top_k":3,"context_tokens":250}}`, "m", 4, 3, 250},
	}
	for _, tc := range valid {
		t.Run(tc.name, func(t *testing.T) {
			cfg, err := ParseConfig(tc.raw)
			if err != nil {
				t.Fatalf("ParseConfig(%q): %v", tc.raw, err)
			}
			active := cfg.ActiveEmbedding()
			if tc.model == "" {
				if active != nil {
					t.Fatalf("ActiveEmbedding = %+v, want nil", active)
				}
			} else if active == nil || active.Model != tc.model || active.Dim != tc.dim {
				t.Fatalf("ActiveEmbedding = %+v, want %s/%d", active, tc.model, tc.dim)
			}
			if cfg.Retrieval.TopK != tc.topK || cfg.Retrieval.ContextTokens != tc.context {
				t.Fatalf("Retrieval = %+v, want top_k=%d context_tokens=%d", cfg.Retrieval, tc.topK, tc.context)
			}
		})
	}

	malformed := []struct {
		name string
		raw  string
	}{
		{"empty embedding object", `{"embedding":{}}`},
		{"empty model", `{"embedding":{"model":" ","dim":4}}`},
		{"zero dim", `{"embedding":{"model":"m","dim":0}}`},
		{"negative dim", `{"embedding":{"model":"m","dim":-1}}`},
		{"model only", `{"embedding":{"model":"m"}}`},
		{"dim only", `{"embedding":{"dim":4}}`},
	}
	for _, tc := range malformed {
		t.Run("malformed_"+tc.name, func(t *testing.T) {
			cfg, err := ParseConfig(tc.raw)
			if err == nil {
				t.Fatalf("ParseConfig(%q) = %+v, nil; want ErrInvalidConfig", tc.raw, cfg)
			}
			if !errors.Is(err, ErrInvalidConfig) {
				t.Fatalf("ParseConfig(%q) error = %v, want ErrInvalidConfig", tc.raw, err)
			}
		})
	}

	if _, err := ParseConfig("{not-json"); err == nil {
		t.Fatal("ParseConfig(invalid json) error = nil")
	}
}

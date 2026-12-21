package banks

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

var (
	ErrNotFound    = errors.New("bank not found")
	ErrInvalidName = errors.New("invalid bank name")
)

const (
	DefaultTopK          = 10
	DefaultContextTokens = 800
)

// EmbeddingConfig is present only when a bank configures embeddings.
type EmbeddingConfig struct {
	Model string `json:"model"`
	Dim   int    `json:"dim"`
}

// RetrievalConfig holds retrieval defaults for a bank.
type RetrievalConfig struct {
	TopK          int `json:"top_k"`
	ContextTokens int `json:"context_tokens"`
}

// Config is the parsed banks.config_json value. V1.5 fields may be present in
// stored JSON and are ignored here.
type Config struct {
	Embedding *EmbeddingConfig `json:"embedding,omitempty"`
	Retrieval RetrievalConfig  `json:"retrieval"`
}

func DefaultConfig() Config {
	return Config{
		Retrieval: RetrievalConfig{
			TopK:          DefaultTopK,
			ContextTokens: DefaultContextTokens,
		},
	}
}

func DefaultConfigJSON() string {
	data, err := json.Marshal(DefaultConfig())
	if err != nil {
		return `{"retrieval":{"top_k":10,"context_tokens":800}}`
	}
	return string(data)
}

// ApplyDefaults fills missing or non-positive retrieval values.
func (c *Config) ApplyDefaults() {
	if c.Retrieval.TopK <= 0 {
		c.Retrieval.TopK = DefaultTopK
	}
	if c.Retrieval.ContextTokens <= 0 {
		c.Retrieval.ContextTokens = DefaultContextTokens
	}
}

func ParseConfig(raw string) (Config, error) {
	var cfg Config
	if strings.TrimSpace(raw) != "" {
		if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
			return Config{}, fmt.Errorf("bank config: %w", err)
		}
	}
	cfg.ApplyDefaults()
	return cfg, nil
}

// Bank is a row of banks with its parsed config.
type Bank struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Config    Config    `json:"config"`
	CreatedAt time.Time `json:"created_at"`
}

type Repository interface {
	// EnsureBank returns the existing bank id for name or creates one with
	// default config if none exists.
	EnsureBank(ctx context.Context, name string) (string, error)
	GetBank(ctx context.Context, id string) (Bank, error)
}

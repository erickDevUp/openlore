package banks

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	featureembeddings "openlore/internal/features/embeddings"
)

var (
	ErrNotFound      = errors.New("bank not found")
	ErrInvalidName   = errors.New("invalid bank name")
	ErrInvalidConfig = errors.New("invalid bank config")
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

// ActiveEmbedding returns a copy of the configured embedding model, or nil
// when no embedding config is present. Malformed present configs are rejected
// by Validate and ParseConfig rather than hidden as lexical-only.
func (c Config) ActiveEmbedding() *EmbeddingConfig {
	if c.Embedding == nil {
		return nil
	}
	active := *c.Embedding
	return &active
}

// Validate rejects a non-nil embedding config with an empty model or
// non-positive dimension; a nil embedding config means lexical-only.
func (c Config) Validate() error {
	if c.Embedding != nil && (strings.TrimSpace(c.Embedding.Model) == "" || c.Embedding.Dim <= 0) {
		return fmt.Errorf("%w: embedding requires non-empty model and positive dim", ErrInvalidConfig)
	}
	return nil
}

// DefaultConfig returns the config used when creating a new bank: hybrid
// retrieval with the supported E5 model enabled. Existing banks keep their
// stored config; lexical-only is the explicit --clear opt-out.
func DefaultConfig() Config {
	return Config{
		Embedding: &EmbeddingConfig{
			Model: featureembeddings.E5SmallModel,
			Dim:   featureembeddings.E5SmallDim,
		},
		Retrieval: RetrievalConfig{
			TopK:          DefaultTopK,
			ContextTokens: DefaultContextTokens,
		},
	}
}

func DefaultConfigJSON() string {
	data, err := json.Marshal(DefaultConfig())
	if err != nil {
		return `{"embedding":{"model":"intfloat/multilingual-e5-small","dim":384},"retrieval":{"top_k":10,"context_tokens":800}}`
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
	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}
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
	UpdateBankConfig(ctx context.Context, bankID string, cfg Config) error
	// SetEmbeddingConfig sets the active embedding config, or clears it when
	// model is empty and dim is zero, preserving retrieval config.
	SetEmbeddingConfig(ctx context.Context, bankID, model string, dim int) error
}

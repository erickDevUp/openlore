// Package modelregistry is the single registry of supported embedding models.
// Adding a model means adding its descriptor here and its artifacts in the
// model cache; core features, banks and SQLite storage stay unchanged.
package modelregistry

import (
	"errors"
	"fmt"
	"sort"
	"strings"
)

// ErrUnknownModel is returned when a model id is not registered.
var ErrUnknownModel = errors.New("unknown embedding model")

// Pooling selects how token hidden states are reduced to one vector.
type Pooling string

const (
	// PoolingMean averages the token hidden states.
	PoolingMean Pooling = "mean"
	// PoolingCLS takes the first token (CLS) hidden state.
	PoolingCLS Pooling = "cls"
	// PoolingLastToken takes the last non-padding token hidden state.
	PoolingLastToken Pooling = "last-token"
)

// Valid reports whether p is a supported pooling strategy.
func (p Pooling) Valid() bool {
	switch p {
	case PoolingMean, PoolingCLS, PoolingLastToken:
		return true
	default:
		return false
	}
}

// Descriptor is the complete model-specific configuration for an embedding
// model. Everything model-specific lives here; generic code resolves a
// descriptor by id and stays model-agnostic.
type Descriptor struct {
	// ID is the Hugging Face model id stored in bank config.
	ID string
	// Dim is the embedding dimension produced by the model.
	Dim int
	// Pooling selects mean, CLS or last-token pooling.
	Pooling Pooling
	// QueryPrefix is prepended to queries when QueryTemplate is empty.
	QueryPrefix string
	// QueryTemplate, when set, replaces QueryPrefix and expands {query}.
	QueryTemplate string
	// PassagePrefix is prepended to documents/chunks/memories.
	PassagePrefix string
	// ONNXCandidates are hub-relative ONNX graphs tried in order.
	ONNXCandidates []string
	// MaxTokens is the model's maximum token context (descriptor metadata).
	MaxTokens int
	// Revision optionally pins the Hugging Face revision to download.
	Revision string
	// PipelineName optionally overrides the hugot pipeline name.
	PipelineName string
}

const (
	defaultModelID = graniteModelID

	e5SmallModelID = "intfloat/multilingual-e5-small"
	graniteModelID = "ibm-granite/granite-embedding-97m-multilingual-r2"
)

var registry = map[string]Descriptor{
	e5SmallModelID: {
		ID:             e5SmallModelID,
		Dim:            384,
		Pooling:        PoolingMean,
		QueryPrefix:    "query: ",
		PassagePrefix:  "passage: ",
		ONNXCandidates: []string{"onnx/model.onnx", "onnx/model_qint8_avx512_vnni.onnx"},
		MaxTokens:      512,
		PipelineName:   "openlore-e5-small",
	},
	graniteModelID: {
		ID:             graniteModelID,
		Dim:            384,
		Pooling:        PoolingCLS,
		ONNXCandidates: []string{"onnx/model.onnx", "onnx/model_quint8_avx2.onnx"},
		MaxTokens:      32768,
		Revision:       "d0638e6c9b1f30388df3fd3187951b547c422883",
	},
}

// Lookup returns the descriptor for a registered model id. The error names the
// registered models when the id is unknown.
func Lookup(id string) (Descriptor, error) {
	key := strings.TrimSpace(id)
	if d, ok := registry[key]; ok {
		return cloneDescriptor(d), nil
	}
	return Descriptor{}, fmt.Errorf("%w %q (registered: %s)", ErrUnknownModel, id, strings.Join(IDs(), ", "))
}

// Default returns the default model descriptor.
func Default() Descriptor {
	return cloneDescriptor(registry[defaultModelID])
}

// All returns every registered descriptor sorted by id.
func All() []Descriptor {
	ids := IDs()
	out := make([]Descriptor, len(ids))
	for i, id := range ids {
		out[i] = cloneDescriptor(registry[id])
	}
	return out
}

// IDs returns every registered model id sorted.
func IDs() []string {
	ids := make([]string, 0, len(registry))
	for id := range registry {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}

// ShortName returns the model name without its organization namespace.
func (d Descriptor) ShortName() string {
	if i := strings.LastIndex(d.ID, "/"); i >= 0 {
		return d.ID[i+1:]
	}
	return d.ID
}

// FormatQuery returns the query text prefixed or templated for this model.
func (d Descriptor) FormatQuery(text string) string {
	if d.QueryTemplate != "" {
		return strings.ReplaceAll(d.QueryTemplate, "{query}", text)
	}
	return d.QueryPrefix + text
}

// FormatPassage returns the passage text prefixed for this model.
func (d Descriptor) FormatPassage(text string) string {
	return d.PassagePrefix + text
}

func cloneDescriptor(d Descriptor) Descriptor {
	d.ONNXCandidates = append([]string(nil), d.ONNXCandidates...)
	return d
}

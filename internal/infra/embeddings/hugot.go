package embeddings

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/knights-analytics/hugot"
	"github.com/knights-analytics/hugot/pipelines"

	featureembeddings "openlore/internal/features/embeddings"
	"openlore/internal/modelregistry"
)

var _ featureembeddings.Embedder = (*HugotEmbedder)(nil)

// HugotConfig configures the pure-Go hugot embedder.
type HugotConfig struct {
	// Model selects a registered embedding model id. Empty uses the default
	// descriptor.
	Model string
	// CacheDir overrides the model cache directory. Empty uses
	// DefaultModelCacheDir.
	CacheDir string
	// ModelFile selects a single hub-relative ONNX graph. Empty tries the
	// descriptor's ONNX candidates in order.
	ModelFile string
}

// DefaultModelCacheDir resolves OPENLORE_MODEL_CACHE or ~/.cache/openlore/models.
func DefaultModelCacheDir() (string, error) {
	if dir := strings.TrimSpace(os.Getenv("OPENLORE_MODEL_CACHE")); dir != "" {
		return dir, nil
	}
	cache, err := os.UserCacheDir()
	if err != nil {
		return "", fmt.Errorf("embeddings: resolve user cache dir: %w", err)
	}
	return filepath.Join(cache, "openlore", "models"), nil
}

// HugotEmbedder implements Embedder with hugot's pure-Go GoMLX backend driven
// by a model descriptor.
type HugotEmbedder struct {
	mu        sync.Mutex
	desc      modelregistry.Descriptor
	modelFile string
	session   *hugot.Session
	pipeline  *pipelines.FeatureExtractionPipeline
	closed    bool
}

// NewHugotEmbedder resolves the model descriptor, downloads the model into the
// cache (never the repository) and loads a GoMLX feature-extraction pipeline.
func NewHugotEmbedder(ctx context.Context, cfg HugotConfig) (*HugotEmbedder, error) {
	desc, err := resolveDescriptor(cfg.Model)
	if err != nil {
		return nil, err
	}
	cacheDir := cfg.CacheDir
	if strings.TrimSpace(cacheDir) == "" {
		cacheDir, err = DefaultModelCacheDir()
		if err != nil {
			return nil, err
		}
	}
	cacheDir = filepath.Clean(cacheDir)
	override := strings.TrimSpace(cfg.ModelFile)
	if override != "" && !candidateAllowed(desc, override) {
		return nil, fmt.Errorf("embeddings: model %s: unknown ONNX candidate %q (candidates: %s)", desc.ID, override, strings.Join(desc.ONNXCandidates, ", "))
	}

	var errs []error
	for _, modelFile := range modelCandidates(desc, override) {
		embedder, err := newHugotEmbedderWithFile(ctx, desc, cacheDir, modelFile)
		if err == nil {
			return embedder, nil
		}
		errs = append(errs, fmt.Errorf("%s: %w", modelFile, err))
		if ctx.Err() != nil {
			break
		}
	}
	return nil, fmt.Errorf("embeddings: load %s: %w", desc.ID, errors.Join(errs...))
}

func resolveDescriptor(model string) (modelregistry.Descriptor, error) {
	if strings.TrimSpace(model) == "" {
		return modelregistry.Default(), nil
	}
	desc, err := modelregistry.Lookup(model)
	if err != nil {
		return modelregistry.Descriptor{}, fmt.Errorf("embeddings: %w", err)
	}
	return desc, nil
}

func candidateAllowed(desc modelregistry.Descriptor, candidate string) bool {
	for _, allowed := range desc.ONNXCandidates {
		if allowed == candidate {
			return true
		}
	}
	return false
}

func modelCandidates(desc modelregistry.Descriptor, override string) []string {
	if override != "" {
		return []string{override}
	}
	return append([]string(nil), desc.ONNXCandidates...)
}

func modelCacheDir(cacheDir, modelID string) string {
	return filepath.Join(cacheDir, strings.ReplaceAll(modelID, "/", "_"))
}

func pipelineName(desc modelregistry.Descriptor) string {
	if strings.TrimSpace(desc.PipelineName) != "" {
		return desc.PipelineName
	}
	return "openlore-" + desc.ShortName()
}

func newHugotEmbedderWithFile(ctx context.Context, desc modelregistry.Descriptor, cacheDir, modelFile string) (*HugotEmbedder, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	modelDir := modelCacheDir(cacheDir, desc.ID)
	present, err := modelFilesPresent(modelDir, modelFile)
	if err != nil {
		return nil, err
	}
	if !present {
		if err := os.MkdirAll(cacheDir, 0o755); err != nil {
			return nil, fmt.Errorf("create model cache dir: %w", err)
		}
		opts := hugot.NewDownloadOptions()
		opts.PreservePaths = true
		opts.OnnxFilePath = modelFile
		opts.CacheDir = filepath.Join(cacheDir, "hub")
		opts.MaxRetries = 2
		opts.RetryInterval = 2
		if desc.Revision != "" {
			opts.Branch = desc.Revision
		}
		downloaded, err := hugot.DownloadModel(ctx, desc.ID, cacheDir, opts)
		if err != nil {
			return nil, fmt.Errorf("download model: %w", err)
		}
		modelDir = downloaded
		present, err = modelFilesPresent(modelDir, modelFile)
		if err != nil {
			return nil, err
		}
		if !present {
			return nil, fmt.Errorf("model files incomplete in %s after download", modelDir)
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	session, err := hugot.NewGoSession(ctx)
	if err != nil {
		return nil, fmt.Errorf("create hugot Go session: %w", err)
	}
	config := hugot.FeatureExtractionConfig{
		ModelPath:    modelDir,
		Name:         pipelineName(desc),
		OnnxFilename: modelFile,
	}
	pipeline, err := session.NewPipeline(config)
	if err != nil {
		_ = session.Destroy()
		return nil, fmt.Errorf("create feature extraction pipeline: %w", err)
	}
	return &HugotEmbedder{
		desc:      desc,
		modelFile: modelFile,
		session:   session,
		pipeline:  pipeline,
	}, nil
}

var requiredModelFiles = []string{
	"config.json",
	"tokenizer.json",
	"tokenizer_config.json",
	"special_tokens_map.json",
}

func modelFilesPresent(modelDir, modelFile string) (bool, error) {
	paths := append([]string{modelFile}, requiredModelFiles...)
	for _, rel := range paths {
		full := filepath.Join(modelDir, filepath.FromSlash(rel))
		info, err := os.Stat(full)
		if errors.Is(err, os.ErrNotExist) {
			return false, nil
		}
		if err != nil {
			return false, fmt.Errorf("stat model file %s: %w", full, err)
		}
		if info.IsDir() || info.Size() == 0 {
			return false, nil
		}
	}
	return true, nil
}

// Model returns the registered model identifier stored in bank config.
func (h *HugotEmbedder) Model() string { return h.desc.ID }

// Dim returns the descriptor's embedding dimension.
func (h *HugotEmbedder) Dim() int { return h.desc.Dim }

// ModelFile reports the ONNX graph that was loaded.
func (h *HugotEmbedder) ModelFile() string { return h.modelFile }

// EmbedPassages embeds documents/chunks/memories with the passage formatting.
func (h *HugotEmbedder) EmbedPassages(ctx context.Context, texts []string) ([][]float32, error) {
	return h.embedBatch(ctx, false, texts)
}

// EmbedQuery embeds a query with the query formatting.
func (h *HugotEmbedder) EmbedQuery(ctx context.Context, text string) ([]float32, error) {
	vectors, err := h.embedBatch(ctx, true, []string{text})
	if err != nil {
		return nil, err
	}
	return vectors[0], nil
}

func (h *HugotEmbedder) embedBatch(ctx context.Context, query bool, texts []string) ([][]float32, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if len(texts) == 0 {
		return [][]float32{}, nil
	}
	inputs := make([]string, len(texts))
	for i, text := range texts {
		if query {
			inputs[i] = h.desc.FormatQuery(text)
		} else {
			inputs[i] = h.desc.FormatPassage(text)
		}
	}

	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed || h.pipeline == nil {
		return nil, errors.New("embeddings: hugot embedder is closed")
	}
	switch h.desc.Pooling {
	case modelregistry.PoolingMean:
		output, err := h.pipeline.RunPipeline(ctx, inputs)
		if err != nil {
			return nil, fmt.Errorf("embeddings: hugot inference: %w", err)
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if output == nil {
			return nil, fmt.Errorf("%w: got 0 embeddings for %d texts", featureembeddings.ErrInvalidVector, len(texts))
		}
		return h.finishVectors(output.Embeddings, len(texts))
	case modelregistry.PoolingCLS, modelregistry.PoolingLastToken:
		raw, err := h.pipeline.RunRaw(ctx, inputs)
		if err != nil {
			return nil, fmt.Errorf("embeddings: hugot inference: %w", err)
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		pooled, err := h.poolRaw(raw, inputs)
		if err != nil {
			return nil, err
		}
		return h.finishVectors(pooled, len(texts))
	default:
		return nil, fmt.Errorf("embeddings: model %s: unsupported pooling %q", h.desc.ID, h.desc.Pooling)
	}
}

func (h *HugotEmbedder) poolRaw(raw *pipelines.RawFeatureOutput, inputs []string) ([][]float32, error) {
	if raw == nil {
		return nil, fmt.Errorf("%w: got no raw features for %d texts", featureembeddings.ErrInvalidVector, len(inputs))
	}
	switch {
	case raw.HiddenStates != nil:
		if len(raw.HiddenStates) != len(inputs) {
			return nil, fmt.Errorf("%w: got %d raw feature rows for %d texts", featureembeddings.ErrInvalidVector, len(raw.HiddenStates), len(inputs))
		}
		pooled := make([][]float32, len(inputs))
		for i, tokens := range raw.HiddenStates {
			length, err := h.inputTokenLength(inputs[i])
			if err != nil {
				return nil, err
			}
			vec, err := poolTokens(tokens, length, h.desc.Pooling)
			if err != nil {
				return nil, fmt.Errorf("embeddings: vector %d: %w", i, err)
			}
			pooled[i] = vec
		}
		return pooled, nil
	case raw.Embeddings != nil:
		if len(raw.Embeddings) != len(inputs) {
			return nil, fmt.Errorf("%w: got %d embeddings for %d texts", featureembeddings.ErrInvalidVector, len(raw.Embeddings), len(inputs))
		}
		return raw.Embeddings, nil
	default:
		return nil, fmt.Errorf("%w: model %s returned no features", featureembeddings.ErrInvalidVector, h.desc.ID)
	}
}

func (h *HugotEmbedder) inputTokenLength(input string) (int, error) {
	if h.pipeline == nil || h.pipeline.Model == nil || h.pipeline.Model.Tokenizer == nil ||
		h.pipeline.Model.Tokenizer.GoTokenizer == nil || h.pipeline.Model.Tokenizer.GoTokenizer.Tokenizer == nil {
		return 0, errors.New("embeddings: hugot tokenizer unavailable")
	}
	tk := h.pipeline.Model.Tokenizer
	length := len(tk.GoTokenizer.Tokenizer.Encode(input))
	if max := tk.MaxAllowedTokens; max > 0 && length > max {
		length = max
	}
	return length, nil
}

func (h *HugotEmbedder) finishVectors(raw [][]float32, wantCount int) ([][]float32, error) {
	if len(raw) != wantCount {
		return nil, fmt.Errorf("%w: got %d embeddings for %d texts", featureembeddings.ErrInvalidVector, len(raw), wantCount)
	}
	vectors := make([][]float32, len(raw))
	for i, value := range raw {
		if len(value) != h.desc.Dim {
			return nil, fmt.Errorf("%w: vector %d length %d, want %d",
				featureembeddings.ErrInvalidVector, i, len(value), h.desc.Dim)
		}
		vec := featureembeddings.Normalize(value)
		if err := featureembeddings.ValidateVector(vec, h.desc.Dim); err != nil {
			return nil, fmt.Errorf("embeddings: vector %d: %w", i, err)
		}
		vectors[i] = vec
	}
	return vectors, nil
}

// Close destroys the hugot session and releases model memory.
func (h *HugotEmbedder) Close() error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed {
		return nil
	}
	h.closed = true
	h.pipeline = nil
	if h.session != nil {
		err := h.session.Destroy()
		h.session = nil
		return err
	}
	return nil
}

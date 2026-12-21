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
)

const (
	e5PassagePrefix = "passage: "
	e5QueryPrefix   = "query: "

	// ModelFileFP32 is the full-precision ONNX graph selected first.
	ModelFileFP32 = "onnx/model.onnx"
	// ModelFileQuantized is the int8 graph used as fallback when fp32 cannot be
	// loaded within available memory.
	ModelFileQuantized = "onnx/model_qint8_avx512_vnni.onnx"

	modelPipelineName = "openlore-e5-small"
)

var _ featureembeddings.Embedder = (*HugotEmbedder)(nil)

// HugotConfig configures the pure-Go hugot embedder.
type HugotConfig struct {
	// CacheDir overrides the model cache directory. Empty uses
	// DefaultModelCacheDir.
	CacheDir string
	// ModelFile selects a single hub-relative ONNX graph. Empty tries
	// ModelFileFP32 and falls back to ModelFileQuantized on load failure.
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

// HugotEmbedder implements Embedder with hugot's pure-Go GoMLX backend and
// intfloat/multilingual-e5-small.
type HugotEmbedder struct {
	mu        sync.Mutex
	modelFile string
	session   *hugot.Session
	pipeline  *pipelines.FeatureExtractionPipeline
	closed    bool
}

// NewHugotEmbedder resolves or downloads the model into the cache (never the
// repository) and loads a GoMLX feature-extraction pipeline.
func NewHugotEmbedder(ctx context.Context, cfg HugotConfig) (*HugotEmbedder, error) {
	cacheDir := cfg.CacheDir
	if strings.TrimSpace(cacheDir) == "" {
		var err error
		cacheDir, err = DefaultModelCacheDir()
		if err != nil {
			return nil, err
		}
	}
	cacheDir = filepath.Clean(cacheDir)

	var candidates []string
	if strings.TrimSpace(cfg.ModelFile) != "" {
		candidates = []string{cfg.ModelFile}
	} else {
		candidates = []string{ModelFileFP32, ModelFileQuantized}
	}

	var errs []error
	for _, modelFile := range candidates {
		embedder, err := newHugotEmbedderWithFile(ctx, cacheDir, modelFile)
		if err == nil {
			return embedder, nil
		}
		errs = append(errs, fmt.Errorf("%s: %w", modelFile, err))
		if ctx.Err() != nil {
			break
		}
	}
	return nil, fmt.Errorf("embeddings: load %s: %w", featureembeddings.E5SmallModel, errors.Join(errs...))
}

func newHugotEmbedderWithFile(ctx context.Context, cacheDir, modelFile string) (*HugotEmbedder, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	modelDir := filepath.Join(cacheDir, strings.ReplaceAll(featureembeddings.E5SmallModel, "/", "_"))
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
		downloaded, err := hugot.DownloadModel(ctx, featureembeddings.E5SmallModel, cacheDir, opts)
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
		Name:         modelPipelineName,
		OnnxFilename: modelFile,
	}
	pipeline, err := session.NewPipeline(config)
	if err != nil {
		_ = session.Destroy()
		return nil, fmt.Errorf("create feature extraction pipeline: %w", err)
	}
	return &HugotEmbedder{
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

// Model returns the E5 model identifier stored in bank config.
func (h *HugotEmbedder) Model() string { return featureembeddings.E5SmallModel }

// Dim returns the E5-small embedding dimension.
func (h *HugotEmbedder) Dim() int { return featureembeddings.E5SmallDim }

// ModelFile reports the ONNX graph that was loaded.
func (h *HugotEmbedder) ModelFile() string { return h.modelFile }

// EmbedPassages embeds documents/chunks/memories with the "passage: " prefix.
func (h *HugotEmbedder) EmbedPassages(ctx context.Context, texts []string) ([][]float32, error) {
	return h.embedBatch(ctx, e5PassagePrefix, texts)
}

// EmbedQuery embeds a query with the "query: " prefix.
func (h *HugotEmbedder) EmbedQuery(ctx context.Context, text string) ([]float32, error) {
	vectors, err := h.embedBatch(ctx, e5QueryPrefix, []string{text})
	if err != nil {
		return nil, err
	}
	return vectors[0], nil
}

func (h *HugotEmbedder) embedBatch(ctx context.Context, prefix string, texts []string) ([][]float32, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if len(texts) == 0 {
		return [][]float32{}, nil
	}
	inputs := make([]string, len(texts))
	for i, text := range texts {
		inputs[i] = prefix + text
	}

	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed || h.pipeline == nil {
		return nil, errors.New("embeddings: hugot embedder is closed")
	}
	output, err := h.pipeline.RunPipeline(ctx, inputs)
	if err != nil {
		return nil, fmt.Errorf("embeddings: hugot inference: %w", err)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if output == nil || len(output.Embeddings) != len(texts) {
		count := 0
		if output != nil {
			count = len(output.Embeddings)
		}
		return nil, fmt.Errorf("%w: got %d embeddings for %d texts", featureembeddings.ErrInvalidVector, count, len(texts))
	}
	vectors := make([][]float32, len(texts))
	for i, raw := range output.Embeddings {
		if len(raw) != featureembeddings.E5SmallDim {
			return nil, fmt.Errorf("%w: vector %d length %d, want %d",
				featureembeddings.ErrInvalidVector, i, len(raw), featureembeddings.E5SmallDim)
		}
		vec := featureembeddings.Normalize(raw)
		if err := featureembeddings.ValidateVector(vec, featureembeddings.E5SmallDim); err != nil {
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

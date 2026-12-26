package evals

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// ManifestFile is one JSONL file entry in a dataset manifest.
type ManifestFile struct {
	Set    string `json:"set,omitempty"`
	Path   string `json:"path"`
	Cases  int    `json:"cases,omitempty"`
	SHA256 string `json:"sha256,omitempty"`
}

// DatasetManifest is the manifest.json shipped with multi-file datasets.
type DatasetManifest struct {
	Dataset     string         `json:"dataset"`
	Version     string         `json:"version"`
	Runner      string         `json:"runner,omitempty"`
	Description string         `json:"description,omitempty"`
	Files       []ManifestFile `json:"files"`
}

// Suite returns "<dataset>@<version>" (e.g. evals@v3) when both are set.
func (m DatasetManifest) Suite() string {
	if strings.TrimSpace(m.Dataset) == "" || strings.TrimSpace(m.Version) == "" {
		return ""
	}
	return m.Dataset + "@" + m.Version
}

// ResolvedDataset is the result of expanding a -cases argument.
type ResolvedDataset struct {
	Paths          []string
	ManifestPath   string
	ManifestSHA256 string
	Manifest       *DatasetManifest
}

// LoadManifest reads and decodes a manifest.json and returns its sha256.
func LoadManifest(path string) (DatasetManifest, string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return DatasetManifest{}, "", fmt.Errorf("evals: read manifest %q: %w", path, err)
	}
	var manifest DatasetManifest
	if err := json.Unmarshal(data, &manifest); err != nil {
		return DatasetManifest{}, "", fmt.Errorf("evals: decode %q: %w", path, err)
	}
	if len(manifest.Files) == 0 {
		return DatasetManifest{}, "", fmt.Errorf("evals: %q lists no files", path)
	}
	seen := map[string]bool{}
	for _, f := range manifest.Files {
		if strings.TrimSpace(f.Path) == "" {
			return DatasetManifest{}, "", fmt.Errorf("evals: %q has an empty file path", path)
		}
		if seen[f.Path] {
			return DatasetManifest{}, "", fmt.Errorf("evals: %q lists duplicate file %q", path, f.Path)
		}
		seen[f.Path] = true
	}
	return manifest, sha256Hex(data), nil
}

func sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func fileSHA256(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	return sha256Hex(data), nil
}

// verifyManifestFiles checks declared per-file sha256 values against disk.
func verifyManifestFiles(dir string, manifest DatasetManifest) error {
	for _, f := range manifest.Files {
		want := strings.TrimSpace(f.SHA256)
		if want == "" {
			continue
		}
		path := filepath.Join(dir, f.Path)
		got, err := fileSHA256(path)
		if err != nil {
			return fmt.Errorf("evals: manifest file %q sha256: %w", f.Path, err)
		}
		if !strings.EqualFold(got, want) {
			return fmt.Errorf("evals: manifest file %q sha256 mismatch: got %s, want %s", f.Path, got, want)
		}
	}
	return nil
}

// ResolveDatasetPaths expands -cases: a single file, comma-separated files, or
// a directory containing manifest.json (validated) or sorted *.jsonl files.
func ResolveDatasetPaths(raw string) (*ResolvedDataset, error) {
	items := splitCommaList(raw)
	if len(items) == 0 {
		return nil, errors.New("-cases must not be empty")
	}
	resolved := &ResolvedDataset{Paths: make([]string, 0, len(items))}
	for _, item := range items {
		info, err := os.Stat(item)
		if err != nil {
			resolved.Paths = append(resolved.Paths, item)
			continue
		}
		if !info.IsDir() {
			resolved.Paths = append(resolved.Paths, item)
			continue
		}
		manifestPath := filepath.Join(item, "manifest.json")
		manifest, manifestSHA, err := LoadManifest(manifestPath)
		if err == nil {
			if resolved.Manifest != nil {
				return nil, errors.New("multiple dataset manifests are not supported")
			}
			if err := verifyManifestFiles(item, manifest); err != nil {
				return nil, err
			}
			resolved.ManifestPath = manifestPath
			resolved.ManifestSHA256 = manifestSHA
			resolved.Manifest = &manifest
			for _, f := range manifest.Files {
				resolved.Paths = append(resolved.Paths, filepath.Join(item, f.Path))
			}
			continue
		}
		if !errors.Is(err, os.ErrNotExist) {
			return nil, err
		}
		matches, globErr := filepath.Glob(filepath.Join(item, "*.jsonl"))
		if globErr != nil {
			return nil, fmt.Errorf("glob %q: %w", item, globErr)
		}
		sort.Strings(matches)
		if len(matches) == 0 {
			return nil, fmt.Errorf("directory %q has no manifest.json or *.jsonl files", item)
		}
		resolved.Paths = append(resolved.Paths, matches...)
	}
	if len(resolved.Paths) == 0 {
		return nil, errors.New("-cases resolved no dataset files")
	}
	return resolved, nil
}

func splitCommaList(raw string) []string {
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		trimmed := strings.TrimSpace(part)
		if trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}

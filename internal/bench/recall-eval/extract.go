package recalleval

import (
	"bytes"
	"context"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// RunExtractor invokes the committed Python parquet extraction helper using
// the provided Python interpreter (which must have pyarrow available). The
// Go adapter itself only reads the resulting JSONL with the standard library.
func RunExtractor(ctx context.Context, python, scriptPath string, paths Paths, sets []SetSpec) (string, error) {
	if strings.TrimSpace(python) == "" {
		python = "python3"
	}
	if strings.TrimSpace(scriptPath) == "" {
		return "", fmt.Errorf("recall-eval: extractor script path must be non-empty")
	}
	if err := os.MkdirAll(paths.ExtractedDir, 0o755); err != nil {
		return "", fmt.Errorf("recall-eval: create extracted dir: %w", err)
	}
	args := []string{scriptPath, "--dataset-dir", paths.RepoDir, "--parquet-dir", paths.ParquetDir, "--out-dir", paths.ExtractedDir}
	if len(sets) > 0 {
		args = append(args, "--sets")
		for _, s := range sets {
			args = append(args, s.Name)
		}
	}
	cmd := exec.CommandContext(ctx, python, args...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return stdout.String(), fmt.Errorf("recall-eval: extract parquet: %v: %s", err, strings.TrimSpace(stderr.String()))
	}
	return stdout.String(), nil
}

// MaterializeDataset builds a cache directory with the repo's scripts,
// question/session JSONL files and the actual pinned parquet files symlinked
// at their repo-relative paths, so the dataset's baseline.py can read local
// parquet without touching the repository.
func MaterializeDataset(paths Paths, pins *Pins) (string, error) {
	dir := filepath.Join(paths.CacheDir, "materialized")
	if err := os.RemoveAll(dir); err != nil {
		return "", fmt.Errorf("recall-eval: clean materialized dir: %w", err)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", fmt.Errorf("recall-eval: create materialized dir: %w", err)
	}
	err := filepath.WalkDir(paths.RepoDir, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			if d.Name() == ".git" {
				return filepath.SkipDir
			}
			return nil
		}
		rel, err := filepath.Rel(paths.RepoDir, path)
		if err != nil {
			return err
		}
		relSlash := filepath.ToSlash(rel)
		target := path
		if _, isParquet := pins.ParquetFiles[relSlash]; isParquet {
			target = paths.ParquetPath(pins.DatasetRepo, relSlash)
		}
		dst := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return err
		}
		return os.Symlink(target, dst)
	})
	if err != nil {
		return "", fmt.Errorf("recall-eval: materialize dataset: %w", err)
	}
	return dir, nil
}

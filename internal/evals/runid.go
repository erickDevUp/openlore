package evals

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

// reportRunIDLayout is the contract run-id timestamp layout: YYYYMMDDThhmmZ.
const reportRunIDLayout = "20060102T1504Z"

// FormatRunID builds <dataset>@<version>-<YYYYMMDDThhmmZ>-<sha7>.
func FormatRunID(dataset, version, commit string, generatedAt time.Time) (string, error) {
	dataset = strings.TrimSpace(dataset)
	version = strings.TrimSpace(version)
	if dataset == "" || version == "" {
		return "", errors.New("evals: run-id requires dataset name and version from the manifest")
	}
	for _, part := range []string{dataset, version} {
		if strings.ContainsAny(part, `/\ `) || part == "." || part == ".." {
			return "", fmt.Errorf("evals: invalid run-id component %q", part)
		}
	}
	short := strings.TrimSpace(commit)
	if short == "" {
		short = "unknown"
	}
	if len(short) > 7 {
		short = short[:7]
	}
	return fmt.Sprintf("%s@%s-%s-%s", dataset, version, generatedAt.UTC().Format(reportRunIDLayout), short), nil
}

// ReportRunID derives the contract run-id filename from report metadata.
func ReportRunID(report *Report) (string, error) {
	if report == nil {
		return "", errors.New("evals: nil report")
	}
	generatedAt, err := time.Parse(time.RFC3339, report.Metadata.GeneratedAt)
	if err != nil {
		return "", fmt.Errorf("evals: generated_at %q: %w", report.Metadata.GeneratedAt, err)
	}
	return FormatRunID(report.Metadata.Dataset.Name, report.Metadata.Dataset.Version, report.Metadata.OpenLoreCommit, generatedAt)
}

# Changelog

All notable changes to OpenLore are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project uses a Semantic Versioning-style scheme.

## [Unreleased]

## [v0.2.0] - 2026-12-25

### Added

- Memory provenance lineage and validity windows (PR #1): by default (`as_of`
  absent), `memory_search` and `memory_get_context` return only `active`
  memories whose `[valid_from, valid_until)` window covers the current instant
  (`memory_read` by id still serves historical memories). Both accept an
  optional `as_of` RFC3339 timestamp: the window must cover `as_of`, and
  `superseded` memories remain visible until a direct successor is effective at
  `as_of` (its `valid_from`, or `created_at` if it has none), while `retracted`
  and `expired` are always excluded. `memory_read` exposes `supersedes_chain`
  and `memory_get_context` adds per-memory `lineage`.
- Embedding model registry (`internal/modelregistry`): models are selected via
  descriptors, and `--model <id>` selects any registered descriptor. `e5 fp32`
  and `e5 qint8` remain selectable via `--model intfloat/multilingual-e5-small`
  and `OPENLORE_MODEL_FILE`.
- LongMemEval-S retrieval-only diagnostic harness (`openlore-bench longmemeval`,
  30-question subset) and its retrieval report for the granite fp32 default.
- Equal-precision embedding comparison report (granite and e5 fp32/qint8) and
  other benchmark reports added since v0.1.0.
- Apache-2.0 license.

### Changed

- Default embedding model for new banks, evals and benchmarks is now
  `ibm-granite/granite-embedding-97m-multilingual-r2` (fp32 `onnx/model.onnx`
  candidate first, dim 384).
- Existing banks keep their stored config; a bank with an e5 config keeps
  loading and querying with e5 (the guard matches model id and dim). To switch
  an existing bank to the new granite fp32 default, run
  `openlore bank set-embedding` without `--model` (uses the new default and
  re-embeds), or opt out to lexical-only with `--clear`; there is no automatic
  migration or database rewrite.
- `memory_search` reserves the first half of result slots for full-query
  (all-token) matches, and its description guides toward 2-3 distinctive
  keywords instead of a full question.
- Updated the LoCoMo comparison article for the granite fp32 default.
- README redesign with brand hero/terminal and a link to
  [openlore.pages.dev](https://openlore.pages.dev); version references updated
  to v0.2.0 beta, and the installer updated to 0.2.0 / `v0.2.0`.

### Fixed

- `openlore mcp` keeps stdout exclusive to JSON-RPC so third-party library
  notices (for example the GoMLX fallback warning) cannot corrupt protocol
  output.
- Docs and CLI help reference `OPENLORE_MODEL_FILE` for forcing a registered
  ONNX candidate.

### Release

- GitHub Release `v0.2.0` with 6 prebuilt archives (linux, darwin, windows x
  amd64, arm64) plus `checksums.txt`, installable with
  `curl -fsSL https://raw.githubusercontent.com/erickDevUp/openlore/main/scripts/install.sh | sh`.

## [v0.1.0] - 2026-12-22

First public beta, tagged `v0.1.0` on commit `09f1f838`, with a GitHub Release
containing 6 prebuilt archives plus `checksums.txt` and a `curl | sh` installer.

- Go module with pure-Go SQLite + FTS5, banks, tags and events, memories and
  raw events.
- Lexical and hybrid retrieval (FTS5 BM25 + vector search fused with RRF),
  with `intfloat/multilingual-e5-small` as the default embedding model.
- 8 MCP tools over stdio (`openlore mcp`), CLI (`migrate`, `kb import`,
  `bank set-embedding`, `model pull`, `--version`).
- `openlore-evals` retrieval-only eval runner (v1.1 dataset, A/B/C baseline)
  and LoCoMo benchmark harness.

[Unreleased]: https://github.com/erickDevUp/openlore/compare/v0.2.0...HEAD
[v0.2.0]: https://github.com/erickDevUp/openlore/compare/v0.1.0...v0.2.0
[v0.1.0]: https://github.com/erickDevUp/openlore/releases/tag/v0.1.0

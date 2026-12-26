# OpenLore — agent quick map

This file is the root agent/onboarding quick map — a map, not a manual.
For depth: `README.md` (overview), `internal/evals/README.md`, and
`internal/bench/locomo/README.md` (measurement in detail).

## What OpenLore is

OpenLore is a Go, local-first memory/knowledge-base engine for agents:

- SQLite + FTS5 storage (pure Go, `modernc.org/sqlite`), bank-isolated episodic
  memory, derived memories with provenance/feedback, and a curated KB with chunking.
- Optional hybrid retrieval: lexical FTS5 BM25 plus a semantic branch using
  granite fp32 `ibm-granite/granite-embedding-97m-multilingual-r2` embeddings
  (dim 384, `onnx/model.onnx`; e5 remains selectable via `--model`/`OPENLORE_MODEL_FILE`),
  fused with RRF. Embeddings are per-bank config; new banks default to hybrid,
  legacy banks can opt in, and `--clear` opts out to lexical-only (no model loaded).
- Interfaces: MCP stdio server (`openlore mcp`, 8 tools), CLI commands
  (`migrate`, `kb import`, `bank set-embedding`, `model pull`, `mcp`,
  `--version`), the agent skill in `skills/openlore/SKILL.md`, and the
  measurement tools `openlore-evals` and `openlore-bench` (below).
- Requires Go 1.27.5 (see `go.mod`); builds with `CGO_ENABLED=0`.

**Status:** v0.2.0 beta, pre-1.0. Tag `v0.2.0` is the current release;
`v0.1.0` remains on commit `09f1f838`. Do not create a new tag or release
unless the owner asks.

## Architecture

```text
cmd/openlore (CLI + MCP entrypoint)
  -> internal/mcp (protocol, server, tool contract in tools.go)
    -> internal/features/* (banks, memory, knowledge, events, tags, embeddings)
      -> internal/infra/sqlite (+ migrations/)   persistence, FTS5, RRF
      -> internal/infra/embeddings (hugot)       real embedder; fake for tests
```

- Retrieval = lexical FTS5 BM25 branch + optional semantic cosine branch,
  combined with reciprocal rank fusion (RRF). Bank config controls
  `top_k`, `context_tokens`, and the embedding model; supported models are
  descriptors in `internal/modelregistry` (default granite fp32
  `ibm-granite/granite-embedding-97m-multilingual-r2`; e5 fp32/qint8 remain
  selectable via `--model`/`OPENLORE_MODEL_FILE`), and the model
  cache lives outside the repo (`OPENLORE_MODEL_CACHE`, else the user cache).
- Evals: `cmd/openlore-evals` + `internal/evals`, with co-located
  `datasets/` and `reports/`. Retrieval-only systems A (no memory),
  B (FTS5 only), C (hybrid); see `internal/evals/README.md`.
- External benchmark: `cmd/openlore-bench` + `internal/bench/locomo`, with
  co-located `reports/` and `articles/`. It drives the installed `openlore`
  binary as an MCP stdio black box against the external LoCoMo dataset;
  see `internal/bench/locomo/README.md`.

## Folder map

| Path | What lives there |
| --- | --- |
| `cmd/openlore/` | Main CLI/MCP binary (`main.go`) and its tests |
| `cmd/openlore-evals/` | Evals CLI entrypoint; delegates to `internal/evals` |
| `cmd/openlore-bench/` | LoCoMo benchmark CLI entrypoint (`locomo`, `locomo-v2`) |
| `internal/mcp/` | MCP protocol/server; `tools.go` is the tool-contract source of truth |
| `internal/features/` | Domain features: `banks`, `memory`, `knowledge`, `events`, `tags`, `embeddings` |
| `internal/infra/sqlite/` | SQLite store, queries, FTS helpers, `migrations/` |
| `internal/infra/embeddings/` | Generic Hugot embedder driven by model descriptors (`hugot.go`) and deterministic fake for tests |
| `internal/modelregistry/` | Supported embedding model descriptors (id, dims, pooling, prefixes, ONNX candidates, max tokens) |
| `internal/evals/` | Eval runner/metrics/reports code, `README.md` |
| `internal/evals/datasets/` | Committed eval datasets (`v1/`, `v1.1/`, `v2/`, `beauty-kb/`) |
| `internal/evals/reports/` | Committed baseline reports (`v1-baseline.*`, `v1.1-baseline.*`, `v2-baseline.*`) |
| `internal/bench/locomo/` | LoCoMo harness code, `README.md`, `testdata/` |
| `internal/bench/locomo/reports/` | Committed LoCoMo reports (`locomo-retrieval-v1.*`, `-v2.*`) |
| `internal/bench/locomo/articles/` | Committed comparison article(s) |
| `docs/design/` | Design docs: `v1-design.md`, ADRs, db-model and evals diagrams |
| `docs/plan/` | Roadmap/plan docs (`00-` … `04-` numbered) |
| `docs/brand/` | Visual identity assets; owner-side, do not edit unless asked |
| `skills/openlore/SKILL.md` | Agent skill bundle: how agents should use OpenLore via MCP |
| `scripts/` | `build-release.sh`, `install.sh` |
| `.github/workflows/release.yml` | Release workflow, triggered on `v*` tags |
| `.gitignore` | Ignores `dist/` only; everything else must be kept out by discipline |

**Reorg decision (post-reorg layout):** evals and bench now live only under
`internal/evals/` and `internal/bench/locomo/` — there are no top-level
duplicates. `skills/openlore/SKILL.md` stays at top level because it is an
agent skill bundle, not Go internal code.

**History rule:** committed reports/articles are immutable snapshots (moving
is allowed; rewriting bytes is not, and historical reports keep the generated
metadata paths from when produced). Small curated eval datasets under
`internal/evals/datasets/` are tracked, but raw/external datasets (e.g. LoCoMo
`locomo10.json`), model files, tokenizers, and databases are never committed;
caches/temp files live outside the repo.

## Commands

Build and test (offline, deterministic):

```sh
CGO_ENABLED=0 GOMAXPROCS=2 go build ./...
go vet ./...
go test -count=1 ./...
```

Evals (defaults: cases `internal/evals/datasets/v1.1/cases.jsonl`, output
`internal/evals/reports`, name `v1.1-baseline`, systems `A,B,C`):

```sh
go run ./cmd/openlore-evals            # or the built openlore-evals binary
go run ./cmd/openlore-evals -h         # exact flags and defaults
```

LoCoMo bench (`--dataset` is required and SHA-256 verified; dataset and
tokenizer are downloaded outside the repo, never committed):

```sh
# v2 (current; also requires --tokenizer): default reports
# internal/bench/locomo/reports/locomo-retrieval-v2.{json,md}
go run ./cmd/openlore-bench locomo-v2 --dataset <locomo10.json> --tokenizer <tokenizer.json>
# v1 (legacy locomo): default reports internal/bench/locomo/reports/locomo-retrieval.{json,md}
go run ./cmd/openlore-bench locomo --dataset <locomo10.json>
go run ./cmd/openlore-bench locomo-v2 -h   # exact flags/defaults (v2 has --tokenizer; v1 does not)
```

Release (only when the owner asks; current tag is `v0.2.0`):

```sh
scripts/build-release.sh <version>   # 6 archives + checksums.txt into dist/ (gitignored)
scripts/install.sh                   # from GitHub Releases, or --from-dist dist offline
```

Pushing a `v*` tag triggers `.github/workflows/release.yml` (tests, build,
then create/upload the GitHub release).

## Rules for agents

- Eval creation decisions — new eval suites, cases, graders, decision rules or
  benchmark adoption — must pass through Missy | AI Evals (owner of the eval
  harness and quality gate) before implementation or acceptance.
- Bench/eval harness code uses the Go standard library (plus `internal/evals`
  metrics); do not add third-party dependencies for measurement tooling.
- Never commit raw/external benchmark datasets (e.g. LoCoMo), model/tokenizer
  files, databases, caches, or scratch output; only the small curated eval
  datasets under `internal/evals/datasets/` are tracked. Keep the rest outside
  the repo (OS temp dir, `OPENLORE_MODEL_CACHE`).
- Committed reports/articles are immutable: never overwrite or hand-edit past
  bytes. A new run writes new files (e.g. a new versioned/dated name) and is
  recorded with a dated entry; historical metadata paths stay as generated.
- Eval/bench artifact layout (see `docs/design/evals/contract.md`): own eval
  suites and admitted benchmark canonical runs go under
  `internal/evals/reports/<benchmark>/` (+ `HISTORY.md`); existing external
  benchmarks keep their historical folders
  (`internal/bench/locomo/{reports,articles}`, `internal/bench/longmemeval/reports/`)
  and are not moved; pre-admission audition evidence may live under
  `internal/bench/<name>/reports/` with the verdict in
  `docs/design/evals/auditions/<name>.md`.
- MCP contract source of truth: `internal/mcp/tools.go`, mirrored for agents
  by `skills/openlore/SKILL.md`. Change both together when tools change.
- Do not touch owner-side `docs/brand/` (or `site/`, if present) unless asked.
- No secrets in the repo, reports, or commit messages.
- This `AGENTS.md` is the root quick map: keep it concise and update it when
  the layout, commands, or defaults change.

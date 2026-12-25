<div align="center">
  <img src="docs/brand/readme-hero.png" alt="OpenLore: memory your agents can cite. v0.2.0 beta." width="100%">
</div>

<p align="center">
  <a href="https://github.com/erickDevUp/openlore/releases/tag/v0.2.0"><img src="https://img.shields.io/badge/version-v0.2.0%20beta-C67C1E?style=flat-square&labelColor=1C1610" alt="version v0.2.0 beta"></a>
  <a href="https://openlore.pages.dev"><img src="https://img.shields.io/badge/site-openlore.pages.dev-C67C1E?style=flat-square&labelColor=1C1610" alt="website: openlore.pages.dev"></a>
  <img src="https://img.shields.io/badge/go-1.27.5-C67C1E?style=flat-square&labelColor=1C1610" alt="Go 1.27.5">
  <img src="https://img.shields.io/badge/storage-SQLite%20%2B%20FTS5-C67C1E?style=flat-square&labelColor=1C1610" alt="storage: SQLite + FTS5">
  <img src="https://img.shields.io/badge/interface-MCP%20over%20stdio-C67C1E?style=flat-square&labelColor=1C1610" alt="interface: MCP over stdio">
  <img src="https://img.shields.io/badge/tools-8-C67C1E?style=flat-square&labelColor=1C1610" alt="8 MCP tools">
</p>

OpenLore is a local-first memory engine in Go. It records events, saves memories linked to their source events, and serves them over MCP stdio to any MCP client. One Go binary, one SQLite file.

Current status: **v0.2.0 beta**. Website: [openlore.pages.dev](https://openlore.pages.dev). Prebuilt archives for linux, darwin and windows (amd64 and arm64) are on the [v0.2.0 release](https://github.com/erickDevUp/openlore/releases/tag/v0.2.0).

## Highlights

- **Provenance by default.** A memory is stored with its source event and linked to it, so an answer can point back to the event it came from. Raw content saved without a kind stays an event only.
- **Hybrid retrieval, local.** Search combines SQLite FTS5/BM25 with exact vector search (Go scan, no ANN index), fused with reciprocal rank fusion (RRF), in the same SQLite file.
- **Curated knowledge in the same bank.** Add markdown or text documents with `kb_add` and query them with `kb_search` next to memories.
- **MCP over stdio.** Eight tools, identical on every client. The bank is selected at launch by `--bank` or `OPENLORE_BANK` (the flag wins), never by the model.
- **Pure Go, zero services.** Built with `CGO_ENABLED=0`; no Docker, no external database, no HTTP server.

<p align="center">
  <img src="docs/brand/readme-terminal.png" alt="Terminal: openlore migrate applies one migration, export OPENLORE_DB and OPENLORE_BANK, then openlore mcp starts the MCP server" width="720">
</p>

## Install

### Release installer (recommended)

```sh
curl -fsSL https://raw.githubusercontent.com/erickDevUp/openlore/main/scripts/install.sh | sh
```

The installer detects OS/arch (`linux`/`darwin`, `x86_64|amd64` -> `amd64`, `arm64|aarch64` -> `arm64`), downloads the release archive for the latest release, verifies its sha256 against `checksums.txt` (fail closed), extracts `openlore` into `OPENLORE_INSTALL_DIR` (default `$HOME/.local/bin`), sets mode 755 and runs `openlore --version`.

By default it also runs `openlore model pull` to prefetch the recommended local embeddings model (`ibm-granite/granite-embedding-97m-multilingual-r2`, fp32 `onnx/model.onnx`, about 390 MB, one-time download to the model cache). Pass `--no-local-embedding` to skip it; the binary is still installed and the model will download on first use unless the bank is lexical-only. If the prefetch fails (for example offline), the binary stays installed, the installer prints the retry hint `openlore model pull` and exits non-zero.

Pin a release with `OPENLORE_VERSION=v0.2.0` and choose the target with `OPENLORE_INSTALL_DIR=/some/dir`.

Windows: the installer script supports Linux and macOS only. Download the matching archive from the [v0.2.0 release](https://github.com/erickDevUp/openlore/releases/tag/v0.2.0), verify it against `checksums.txt` and extract `openlore.exe` into a folder on your `PATH`.

### Build from source

Requires Go 1.27.5 and builds with `CGO_ENABLED=0`:

```sh
git clone https://github.com/erickDevUp/openlore
cd openlore
CGO_ENABLED=0 go build -o openlore ./cmd/openlore
./openlore --version                 # openlore dev (release builds inject the version)
```

Note for Linux: current builds dynamically link glibc (`libc.so.6`, `libpthread.so.0`, `libdl.so.2`; interpreter `/lib64/ld-linux-x86-64.so.2`), so glibc-based Linux is required. It is not a static or musl/Alpine binary.

### Quickstart

```sh
openlore migrate
openlore kb import ./docs
openlore mcp
```

`migrate` is idempotent; `kb import` migrates the database if needed and creates the bank if it does not exist. `openlore mcp` applies migrations on startup and speaks JSON-RPC 2.0 over stdio (one JSON object per line).

### Connect an MCP client

Point the client at `openlore mcp` with `OPENLORE_DB` and `OPENLORE_BANK` in its environment:

```json
{
  "mcpServers": {
    "openlore": {
      "command": "/path/to/openlore",
      "args": ["mcp"],
      "env": {
        "OPENLORE_DB": "/absolute/path/to/openlore.db",
        "OPENLORE_BANK": "default"
      }
    }
  }
}
```

The wrapper key (`mcpServers`) depends on the client. Add `"OPENLORE_MODEL_CACHE": "/path/to/model-cache"` to `env` if you do not use the default cache. The full MCP contract and the usage protocol for agents are in [`skills/openlore/SKILL.md`](skills/openlore/SKILL.md).

## MCP tools (8)

| Tool | Arguments | What it does |
| --- | --- | --- |
| `memory_get_context` | `query`, `tokens?`, `as_of?` | Returns context lines for a query plus `used_ids` and `lineage`. Explicit `tokens` overrides the bank's `retrieval.context_tokens` and has no maximum cap (must be > 0). |
| `memory_search` | `query`, `tags?`, `limit?`, `as_of?` | Searches memories and events by relevant keywords (pass 2-3 distinctive keywords in the language of the memories, not the full question; results may be partial). Items carry `id`, `kind` (`memory` or `event`), `memory_kind`, `content`, `sources` and `score` (lexical `-bm25` or fused RRF score). Supports `as_of` for historical validity. |
| `memory_read` | `id` | Reads one memory or event in full, including `tags`, `sources` with the source event detail and `supersedes_chain` for memories. |
| `memory_remember` | `content`, `kind?`, `tags?` | Saves content. Without `kind` it stores an event only (raw messages, results). With a `kind` (`fact`, `decision`, `preference`, `episode`, ...) it also creates the derived memory with provenance. |
| `memory_record_feedback` | `target_type`, `target_id`, `rating`, `comment?` | Records confirmations or corrections on a memory or event. |
| `kb_search` | `query`, `tags?`, `limit?` | Queries curated KB chunks; items carry `document_id`, `source`, `title`, `heading_path`, `text` and `score`. |
| `kb_add` | `source`, `title?`, `content`, `tags?` | Adds or replaces a KB document (markdown split by headings, text by paragraphs). |
| `kb_remove` | `source` or `id` | Deletes a KB document and returns `removed`. |

`memory_get_context` and `memory_search` are the main retrieval entry points; `memory_read` expands a hit. For `memory_search`, prefer 2-3 distinctive keywords in the language of the memories instead of a full question; results may be partial, so search again with different keywords if needed. The bank is resolved at launch from `--bank` or `OPENLORE_BANK` (the flag wins); never send a `bank_id` argument.

By default `memory_search` and `memory_get_context` only return `active` memories whose `[valid_from, valid_until)` window covers the current instant; `memory_read` by id still serves historical memories for audit. Both tools accept an optional `as_of` RFC3339 timestamp to query historical validity (excluding superseded chains replaced by then, and always retracted/expired memories). `memory_read` and `memory_get_context` expose provenance (`sources` with events and roles) and the `supersedes_chain`; context adds `lineage` per included memory.

## CLI

```sh
# Apply embedded SQLite migrations (idempotent)
openlore migrate [--db <path>]                  # env OPENLORE_DB, default ./openlore.db

# Import a file or a folder recursively (.md, .markdown, .txt)
openlore kb import [--db <path>] [--bank <name>] <file|dir>
                                                # env OPENLORE_BANK, default bank "default"

# Enable hybrid retrieval on an existing/legacy bank, or opt out to lexical-only
openlore bank set-embedding [--db <path>] [--bank <name|id>] [--model <id>] [--clear]

# Prefetch/load a registered embedding model into the cache (touches no database)
openlore model pull [--model <id>]

# MCP server over stdio (JSON-RPC 2.0, 8 tools)
openlore mcp [--db <path>] [--bank <name|id>]   # env OPENLORE_DB, OPENLORE_BANK

# Print the version (dev by default; release builds inject the release version)
openlore --version

# Retrieval-only evals A/B/C on the v1.1 dataset
openlore-evals [-cases <path>] [-out <dir>] [-name <base>] [-systems A,B,C]
               [-model <id>] [-model-cache <dir>] [-format json,md]

# External LoCoMo benchmark (black box over MCP stdio; --model <id> selects the
# embedding model for locomo / locomo-v2, default fresh-bank model)
openlore-bench locomo | locomo-v2 | locomo-engram [flags]
```

## Hybrid retrieval and embeddings

New banks created by `mcp`, `kb import` or `bank set-embedding` default to hybrid retrieval: FTS5/BM25 plus `ibm-granite/granite-embedding-97m-multilingual-r2` (dim 384, fp32 `onnx/model.onnx` candidate first). Embedding models are described in a registry (`internal/modelregistry`); `--model <id>` selects any registered descriptor and `OPENLORE_MODEL_FILE=<candidate>` forces one of its ONNX candidates. Alternatives remain selectable: `intfloat/multilingual-e5-small` fp32 (`onnx/model.onnx`, via `--model intfloat/multilingual-e5-small`), e5 qint8 (`onnx/model_qint8_avx512_vnni.onnx`, via `--model intfloat/multilingual-e5-small` with `OPENLORE_MODEL_FILE=onnx/model_qint8_avx512_vnni.onnx`), and granite qint8 (`onnx/model_quint8_avx2.onnx`). A bank declaring an unregistered model fails at startup with a clear error.

Existing banks keep their stored config, and a legacy bank without an embedding config stays lexical-only until you run `openlore bank set-embedding` once. The bank guard matches model id and dim, and the embedder is resolved from the bank's stored config, so an existing e5 bank (`intfloat/multilingual-e5-small`, dim 384) keeps loading and querying with e5 and its stored vectors stay consistent (no e5-to-granite mismatch or retrieval degradation by itself). To switch an existing bank to the new granite fp32 default, run `openlore bank set-embedding --db <path> --bank <name>` without `--model` (uses the new default and re-embeds), or opt out to lexical-only with `--clear`; there is no automatic migration or database rewrite.

```sh
openlore bank set-embedding --db ./openlore.db --bank default
# openlore: bank "default": embeddings enabled (ibm-granite/granite-embedding-97m-multilingual-r2, 384); indexed N memories, M chunks

openlore bank set-embedding --db ./openlore.db --bank default --clear
# openlore: bank "default": embeddings disabled; search is lexical-only (no model)
```

- Flags `--db` and `--bank` override `OPENLORE_DB` and `OPENLORE_BANK`. The command applies migrations and resolves the bank the same way `mcp` does.
- All-or-nothing: the embedder loads before the config is activated, then active memories and KB chunks are reindexed. On failure the previous config is restored and the command exits non-zero.
- Model cache: `OPENLORE_MODEL_CACHE` or `os.UserCacheDir()/openlore/models` (`~/.cache/openlore/models` on Linux, `~/Library/Caches/openlore/models` on macOS, `%LocalAppData%\openlore\models` on Windows), never the repository. The first load downloads the model's ONNX and tokenizer files (about 390 MB for the default granite fp32 model). Inference is pure-Go GoMLX in-process, so loading the model and embedding large banks has noticeable startup and RAM cost. Note: under hugot v0.9.1, granite fp32 hits a GoMLX dynamic-axes compile failure (`axis #1 is dynamic ... BinaryOp (Add)`) and falls back to concrete shapes with padding, printing a warning; commit `6c1796e` keeps `openlore mcp` stdout exclusive to JSON-RPC so that warning does not corrupt protocol output. A lexical-only bank never loads the model and never touches the cache.
- If a bank has an active embedding config and the model cannot be loaded or downloaded at startup, the error mentions the opt-out `openlore bank set-embedding --clear`.
- `openlore model pull [--model <id>]` forces the download and load into the cache, touches no database and prints `openlore: model ibm-granite/granite-embedding-97m-multilingual-r2 ready in <dir>` for the default model. `--model intfloat/multilingual-e5-small` selects e5 fp32; `--model <id>` with `OPENLORE_MODEL_FILE=<candidate>` forces a registered ONNX candidate such as e5 qint8 `onnx/model_qint8_avx512_vnni.onnx`.
- No approximate index in v0.2.0: vector search is an exact scan in Go, fused with FTS5 ranks by reciprocal rank fusion (RRF).

## Evals

`openlore-evals` runs retrieval-only A/B/C on the v1.1 dataset: A (no memory), B (FTS5 only, no model) and C (hybrid FTS5 + a registered embedding model via `-model <id>`, default `ibm-granite/granite-embedding-97m-multilingual-r2`, + RRF), with fresh banks per case and verified bank isolation. Reports include Recall@1/3/10, MRR, nDCG@10, leaks, latency p50/p95 and context tokens overall, by category, by language, cross-lingual and by system x language x category. Dataset: 70 cases (en=22, es=48; 15 cross-lingual, 4 out-of-corpus). Config shared by B and C: `top_k=10`, `context_tokens=800`.

Headline from the committed [v1.1 baseline](internal/evals/reports/v1.1-baseline.md) (one host, leaks=0 in A/B/C, runtime 310.68 s with `GOMAXPROCS=2`):

| Group | System | Recall@1 | Recall@3 | Recall@10 | MRR | nDCG@10 |
| --- | --- | --- | --- | --- | --- | --- |
| Overall | B lexical | 0.659 | 0.758 | 0.803 | 0.716 | 0.737 |
| Overall | C hybrid | 0.750 | 0.909 | 0.939 | 0.833 | 0.859 |
| Cross-lingual | B lexical | 0.267 | 0.267 | 0.333 | 0.280 | 0.292 |
| Cross-lingual | C hybrid | 0.467 | 0.933 | 1.000 | 0.702 | 0.778 |

Caveats: metrics are retrieval-only (no LLM judge, reranker or HTTP server in the loop); latency depends on host and load; context tokens are estimated as chars/4 of the top-10 delivered, not the bank's `retrieval.context_tokens` cap; synthetic lexical overlap is high (directional, not a power claim); leaks=0 is a regression check (the forbidden bank is never queried, and there is no rejection metric for out-of-corpus); identical passages are memoized within a run (queries are never cached); in combined A/B/C runs the model initializes once; `model.file` is empty without C; FTS on `kb_chunks` indexes text only (not title or heading_path). Full schema, commands, metrics, caveats and per-group tables: [`internal/evals/README.md`](internal/evals/README.md). The v1 dataset and report remain as a frozen historical archive.

External benchmark: [`internal/bench/locomo/README.md`](internal/bench/locomo/README.md) covers the retrieval-only LoCoMo run against the installed binary over MCP stdio, and [`internal/bench/locomo/articles/agent-memory-locomo-retrieval-comparison.md`](internal/bench/locomo/articles/agent-memory-locomo-retrieval-comparison.md) compares it with AgentMemory on the same 1,531 questions.

## Release builds (maintainers)

```sh
# 6 archives (linux/darwin/windows x amd64/arm64) + checksums.txt
scripts/build-release.sh 0.2.0
# -> dist/openlore_0.2.0_<os>_<arch>.tar.gz and dist/checksums.txt (dist/ is gitignored)

# Install from a local dist/ directory (offline/private repo)
OPENLORE_INSTALL_DIR="$HOME/.local/bin" scripts/install.sh --from-dist dist
scripts/install.sh --from-dist dist --no-local-embedding   # binary only
```

`scripts/build-release.sh <version>` needs Go, `tar` and `sha256sum`. The release workflow (`.github/workflows/release.yml`) runs tests, builds the archives on a `v*` tag and uploads `dist/*` to the GitHub Release. `scripts/install.sh` works in release mode (default) and `--from-dist` mode; `OPENLORE_VERSION` accepts `0.2.0` or `v0.2.0`.

## Docs

- [`docs/design/v1-design.md`](docs/design/v1-design.md): architecture, data model summary, retrieval and MCP contract.
- [`docs/design/db-model/`](docs/design/db-model/): database model diagram (Excalidraw + PNG) and decisions.
- [`docs/plan/`](docs/plan/): original plan (vision, architecture, V1, benchmark, roadmap).
- [`docs/brand/`](docs/brand/): brand guide and asset kit.
- [`skills/openlore/SKILL.md`](skills/openlore/SKILL.md): usage skill and protocol for agents.
- [`internal/evals/README.md`](internal/evals/README.md): v1.1 dataset, runner, metrics, caveats and baseline.
- [`internal/bench/locomo/`](internal/bench/locomo/): external LoCoMo benchmark, reports and comparison article.
- [`CHANGELOG.md`](CHANGELOG.md): release notes and history.

## Development

```sh
# Tests (offline)
CGO_ENABLED=0 go test ./...

# Real embedding model test (downloads the model to the cache)
OPENLORE_TEST_EMBEDDINGS=1 CGO_ENABLED=0 go test ./...
```

Go 1.27.5 is required. Linux builds dynamically link glibc (see the note in Build from source).

## Limits in v0.2.0

Out of scope for v0.2.0: LLM extractor, reranker, ANN index, entity graph, HTTP server with tokens, dreaming/self-improvement, and aldea. See the non-goals in [`docs/design/v1-design.md`](docs/design/v1-design.md) for the full list.

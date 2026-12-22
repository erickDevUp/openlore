# OpenLore

Memory engine en Go: memoria episódica persistente, KB curada y búsqueda híbrida para agentes.
Local-first (SQLite + FTS5), interfaz MCP + skill; SDK/API como adapters.

Estado: **V1 implementado** (código, tests y baseline de evals). Requiere **Go 1.27.5**
y se construye con `CGO_ENABLED=0` (binarios pure Go). Incluye SQLite/FTS5,
memorias, KB con chunking, embeddings (`intfloat/multilingual-e5-small` pure-Go +
fake), búsqueda híbrida (RRF), contexto, CLI `kb import`, servidor MCP stdio
(`openlore mcp`) y runner de evals retrieval-only (`openlore-evals`, dataset v1.1
es/en/cross-lingual + baseline A/B/C). Fuera de V1: extractor LLM, reranker,
índice ANN, HTTP server, dreaming y aldea; ver limitaciones/caveats en
`internal/evals/README.md` y el diseño en `docs/design/v1-design.md`.

## CLI

```sh
# Aplicar migraciones (idempotente)
openlore migrate [--db <path>]          # env OPENLORE_DB, default ./openlore.db

# Importar un archivo o una carpeta recursiva (.md, .markdown, .txt)
openlore kb import [--db <path>] [--bank <name>] <archivo|carpeta>
                                        # env OPENLORE_BANK, default bank "default"

# Enable hybrid retrieval on an existing/legacy bank (new banks default to
# hybrid), or opt out to lexical-only (no model) with --clear
openlore bank set-embedding [--db <path>] [--bank <name|id>] [--clear]

# Prefetch/load the embedding model into the cache (touches no database)
openlore model pull

# Servidor MCP por stdio (JSON-RPC 2.0, 8 tools V1)
openlore mcp [--db <path>] [--bank <name|id>]   # env OPENLORE_DB, OPENLORE_BANK

# Print the version (dev by default; release builds inject the release version)
openlore --version

# Evaluación retrieval-only A/B/C sobre el dataset V1.1 (default actual)
openlore-evals [-cases <path>] [-out <dir>] [-name <base>] [-systems A,B,C]
               [-model-cache <dir>] [-format json,md]
```

`openlore-evals` corre A (sin memoria), B (solo FTS5, sin cargar modelo) y C
(híbrido FTS5 + `intfloat/multilingual-e5-small` + RRF) sobre casos es/en y
cross-lingual, con banks frescos por caso y fuga entre banks verificada. Genera
reportes JSON/Markdown con Recall@1/3/10, MRR, nDCG@10, leaks, latencia p50/p95 y
contexto por sistema overall, por categoría, por idioma, cross-lingual y por
sistema x idioma x categoría; schema, comandos, métricas, caveats y resultados
están en `internal/evals/README.md` y `internal/evals/reports/v1.1-baseline.{json,md}`.
B y C comparten la misma config de retrieval (`top_k=10`, `context_tokens=800`);
solo C agrega el modelo de embeddings.
Defaults: `-cases internal/evals/datasets/v1.1/cases.jsonl`, `-out internal/evals/reports`,
`-name v1.1-baseline`, `-systems A,B,C`, `-format json,md`; el cache del modelo
se toma de `-model-cache` o `OPENLORE_MODEL_CACHE` (nunca dentro del repo).
`internal/evals/datasets/v1/cases.jsonl` y `internal/evals/reports/v1-baseline.{json,md}` quedan
como archivo histórico congelado de v1.

Headline del baseline v1.1 (misma corrida/host, leaks=0 en A/B/C; runtime
310.68 s con `GOMAXPROCS=2`): en overall B vs C dá Recall@1/3/10
0.659/0.758/0.803 vs 0.750/0.909/0.939, MRR 0.716 vs 0.833 y nDCG@10
0.737 vs 0.859; en cross-lingual B vs C dá Recall@1/3/10 0.267/0.267/0.333 vs
0.467/0.933/1.000, MRR 0.280 vs 0.702 y nDCG@10 0.292 vs 0.778. Para memoria y
cross-lingual el claim honesto se apoya en MRR/nDCG y Recall@1/3 (no solo en
Recall@10, saturado en el pool chico de v1); v1.1 reporta el Recall@10 con pools
expandidos. Caveats: latencia dependiente de host/carga; contexto = tokens
estimados (chars/4) del top-10 entregado, NO el cap `retrieval.context_tokens`
del bank; solapamiento léxico sintético alto (direccional, no power); leaks=0 es
check de regresión (el bank forbidden nunca se consulta; out-of-corpus no tiene
métrica de rechazo); memoización de pasajes idénticos en una corrida (queries
nunca se cachean); en corridas combinadas A,B,C el modelo se inicializa una vez;
`model.file` vacío sin C; FTS de `kb_chunks` indexa solo texto (title/heading_path
no); atribución Beauty con procedencia mínima. Detalle completo en
`internal/evals/README.md`.

`kb import` migra la base y crea el bank si no existe. New banks default to
hybrid retrieval: `intfloat/multilingual-e5-small` (dim 384, the only accepted
pair in V1) is enabled, and the pure-Go model is loaded from
`OPENLORE_MODEL_CACHE` or `~/.cache/openlore/models` (never the repository).
Existing/legacy banks keep their stored config: a bank with nil/absent
embedding remains lexical-only until `openlore bank set-embedding` is run once.
`openlore bank set-embedding --clear` is the explicit lexical-only (no model)
opt-out.

`openlore mcp` aplica migraciones, resuelve el bank desde `OPENLORE_BANK`
(nombre o id, crea si no existe) y expone `memory_remember`, `memory_search`,
`memory_get_context`, `memory_read`, `memory_record_feedback`, `kb_search`,
`kb_add` y `kb_remove`. New banks default to hybrid; existing banks keep their
stored config. An unsupported embedding config or model load/download failure
fails at startup on stderr and mentions the opt-out
`openlore bank set-embedding --clear`; a lexical-only bank never loads the
model. En `memory_get_context`, el argumento explícito `tokens` sobreescribe el
default `retrieval.context_tokens` del bank y no tiene tope máximo (solo debe
ser >0).

Skill / protocolo de uso: `skills/openlore/SKILL.md`.

Tests: `CGO_ENABLED=0 go test ./...` (offline). El test real del modelo se
activa con `OPENLORE_TEST_EMBEDDINGS=1`.

## Build / installation

Requires Go 1.27.5 and builds with `CGO_ENABLED=0` (single pure-Go binary
built with `CGO_ENABLED=0`; no Docker or Homebrew). Note: on Linux the current
build dynamically links glibc (`libc.so.6`, `libpthread.so.0`, `libdl.so.2`;
interpreter `/lib64/ld-linux-x86-64.so.2`), so glibc-based Linux is required;
it is not a static or musl/Alpine binary.

```sh
# Local build
CGO_ENABLED=0 go build -o openlore ./cmd/openlore
./openlore --version                 # openlore dev

# Release build: 6 archives (linux/darwin/windows x amd64/arm64) + checksums
scripts/build-release.sh 0.1.0
# -> dist/openlore_0.1.0_<os>_<arch>.tar.gz (binary openlore, openlore.exe on
#    windows) and dist/checksums.txt (sha256sum format). dist/ is gitignored.

# Install from a local dist/ directory (offline/private repo)
OPENLORE_INSTALL_DIR="$HOME/.local/bin" scripts/install.sh --from-dist dist

# Local embeddings prefetch selection (works in both --from-dist and release modes)
scripts/install.sh --from-dist dist                      # default: install + `openlore model pull`
scripts/install.sh --from-dist dist --local-embedding    # explicit same as default (recommended)
scripts/install.sh --from-dist dist --no-local-embedding # not recommended: binary only

# Release mode (default): downloads the latest release archive + checksums.txt
# from GitHub Releases for erickDevUp/openlore. This curl | sh path assumes a
# public repository.
curl -fsSL https://raw.githubusercontent.com/erickDevUp/openlore/main/scripts/install.sh | sh
OPENLORE_VERSION=v0.1.0 sh scripts/install.sh   # pin a release version
```

`scripts/build-release.sh <version>` needs Go, `tar` and `sha256sum`, and fails
clearly when `<version>` or Go is missing. The release workflow
`.github/workflows/release.yml` runs tests, builds the archives on a `v*` tag
and uploads `dist/*` to the GitHub Release using the default token.

`scripts/install.sh` detects OS/arch with `uname` (`linux`/`darwin`;
`x86_64|amd64` -> `amd64`, `arm64|aarch64` -> `arm64`; other platforms fail
with a clear error), verifies the archive sha256 against `checksums.txt` (fail
closed), extracts `openlore`, sets mode 755, prints the installed path and runs
`openlore --version`. `OPENLORE_INSTALL_DIR` defaults to `$HOME/.local/bin`;
it warns when that directory is not in `PATH`. `OPENLORE_VERSION` accepts
`0.1.0` or `v0.1.0`. Local embeddings prefetch selection works in both modes
with deterministic behavior. By default (no flag), and with
`--local-embedding`, the installer runs the installed `openlore model pull` and
prints before the pull that local embeddings are the recommended install: the
model (~470 MB, one-time download to the cache) enables hybrid semantic +
lexical retrieval, and `--no-local-embedding` skips it. `--no-local-embedding`
(not recommended) installs the binary only and prints a clear notice that
skipping the recommended local embeddings means the model will download on
first use (unless a bank is opted out with `openlore bank set-embedding
--clear`) and that `openlore model pull` can be run anytime. If the prefetch
pull fails (e.g. offline), the binary stays installed, the installer prints a
clear error with the retry hint `openlore model pull` and mentions
`--no-local-embedding` skips the download, and exits non-zero.

## Enable hybrid retrieval on a bank

New banks created by `mcp`, `kb import` or `bank set-embedding` default to
hybrid retrieval: FTS5 + `intfloat/multilingual-e5-small` (dim 384).
Existing/legacy banks keep their stored config; a bank created before this
default with nil/absent embedding stays lexical-only until you run
`openlore bank set-embedding` once. `--clear` is the explicit lexical-only
(no model) opt-out.

```sh
openlore bank set-embedding --db ./openlore.db --bank default
# openlore: bank "default": embeddings enabled (intfloat/multilingual-e5-small, 384); indexed N memories, M chunks
```

- Flags: `--db <path>` and `--bank <name|id>` override `OPENLORE_DB` and
  `OPENLORE_BANK` (defaults: `./openlore.db` and bank `"default"`). The command
  applies migrations and resolves the bank like `mcp` (existing id/name, else
  creates it; new banks already default to hybrid).
- Use it for existing/legacy banks, or to re-enable after `--clear`.
- Only the pair `intfloat/multilingual-e5-small` (dim 384) is supported; there
  are no model/dim flags.
- All-or-nothing: the embedder is loaded before the config is activated; then
  active memories and KB chunks are reindexed (existing embeddings for the bank
  are deleted and rebuilt). If loading or reindexing fails, the previous
  embedding config is restored and the command exits non-zero.
- Model cache: `OPENLORE_MODEL_CACHE` or `~/.cache/openlore/models` (never the
  repository). The first load downloads the model (~470 MB of ONNX and
  tokenizer files) into that cache. Inference is pure-Go GoMLX in-process, so
  loading the model and embedding large banks has noticeable startup/RAM cost;
  `mcp` and `kb import` load the model when the bank has an active config, and
  never touch the cache for a lexical-only bank.
- Prefetch the model explicitly with `openlore model pull`: it forces the
  e5-small download+load into the configured cache, touches no database and
  prints `openlore: model intfloat/multilingual-e5-small ready in <dir>` (or
  exits non-zero with a clear error). This is what the installer prefetch uses.
- Disable embeddings with `openlore bank set-embedding --db ./openlore.db --bank default --clear`:
  it sets the embedding config to nil and prints
  `openlore: bank "default": embeddings disabled; search is lexical-only (no model)`.
  Existing embedding rows are ignored until re-enabled; re-enabling reindexes
  the bank.
- If a bank has an active embedding config and the model cannot be loaded or
  downloaded at startup, the error mentions the opt-out
  `openlore bank set-embedding --clear` (lexical-only (no model)).

### Quickstart from the binary

Install (the installer prefetches the recommended local embeddings model by
default; `--no-local-embedding` skips it) -> `migrate` -> `kb import` (hybrid by
default) -> `mcp`:

```sh
CGO_ENABLED=0 go build -o openlore ./cmd/openlore
./openlore migrate --db ./openlore.db
./openlore kb import --db ./openlore.db --bank default ./docs
./openlore --version
```

`scripts/install.sh --from-dist dist` (default) and `--local-embedding` run
`openlore model pull` for you; `--no-local-embedding` skips it. Wiring
`openlore mcp` next creates/reuses the hybrid bank and loads the cached model.
MCP client configuration (start `openlore mcp`; add `"OPENLORE_MODEL_CACHE":
"/path/to/model-cache"` to `env` if you do not use the default cache):

```json
{
  "command": "/path/to/openlore",
  "args": ["mcp"],
  "env": {
    "OPENLORE_DB": "./openlore.db",
    "OPENLORE_BANK": "default"
  }
}
```

The full MCP tool contract and usage protocol are in
`skills/openlore/SKILL.md`.

## Docs

- `docs/plan/` — plan original (visión, arquitectura, V1, benchmark, roadmap).
- `docs/design/db-model/` — modelo de BD V1 (diagrama Excalidraw, PNG y README con leyenda y decisiones).
- `docs/design/v1-design.md` — diseño V1 implementado (arquitectura, contrato MCP, retrieval, skill).
- `internal/evals/README.md` — dataset v1.1 actual (v1 archivo), runner A/B/C, métricas, caveats, límites y baseline real.
- `internal/bench/locomo/README.md` — external retrieval-only LoCoMo benchmark (black-box against the installed `openlore` binary via MCP stdio), dataset provenance, metric definitions, caveats and the committed baseline in `internal/bench/locomo/reports/locomo-retrieval-v1.{json,md}`.
- `internal/bench/locomo/articles/agent-memory-locomo-retrieval-comparison.md` — comparación con el benchmark externo AgentMemory (reglas complete-evidence sobre el mismo set de 1.531 preguntas, cortes `five`/400/1.200 tokens) y reporte v2 en `internal/bench/locomo/reports/locomo-retrieval-v2.{json,md}`.
- `docs/brand/` — identidad visual (brand kit).

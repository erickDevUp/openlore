# CLI and embeddings

Back to [README](../README.md).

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

`migrate` is idempotent; `kb import` migrates the database if needed and creates the bank if it does not exist. `openlore mcp` applies migrations on startup and speaks JSON-RPC 2.0 over stdio (one JSON object per line). `--db` and `--bank` override `OPENLORE_DB` and `OPENLORE_BANK` (the flag wins).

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
- All-or-nothing: the embedder loads before the config is activated, then active and superseded memories and KB chunks are reindexed (retracted/expired memories are excluded). On failure the previous config is restored and the command exits non-zero.
- Model cache: `OPENLORE_MODEL_CACHE` or `os.UserCacheDir()/openlore/models` (`~/.cache/openlore/models` on Linux, `~/Library/Caches/openlore/models` on macOS, `%LocalAppData%\openlore\models` on Windows), never the repository. The first load downloads the model's ONNX and tokenizer files (about 390 MB for the default granite fp32 model). Inference is pure-Go GoMLX in-process, so loading the model and embedding large banks has noticeable startup and RAM cost. Note: under hugot v0.9.1, granite fp32 hits a GoMLX dynamic-axes compile failure (`axis #1 is dynamic ... BinaryOp (Add)`) and falls back to concrete shapes with padding, printing a warning; commit `6c1796e` keeps `openlore mcp` stdout exclusive to JSON-RPC so that warning does not corrupt protocol output. A lexical-only bank never loads the model and never touches the cache.
- If a bank has an active embedding config and the model cannot be loaded or downloaded at startup, the error mentions the opt-out `openlore bank set-embedding --clear`.
- `openlore model pull [--model <id>]` forces the download and load into the cache, touches no database and prints `openlore: model ibm-granite/granite-embedding-97m-multilingual-r2 ready in <dir>` for the default model. `--model intfloat/multilingual-e5-small` selects e5 fp32; `--model <id>` with `OPENLORE_MODEL_FILE=<candidate>` forces a registered ONNX candidate such as e5 qint8 `onnx/model_qint8_avx512_vnni.onnx`.
- No approximate index in v0.2.0: vector search is an exact scan in Go, fused with FTS5 ranks by reciprocal rank fusion (RRF).

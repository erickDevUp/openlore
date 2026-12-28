# LoCoMo-Conv retrieval-only audition

Retrieval-only harness for the **LoCoMo-Conv** audition (OpenLore item 118). It
drives an `openlore` binary as an MCP stdio black box over the pinned
[`MiuLab/LoCoMo-Conv`](https://github.com/MiuLab/LoCoMo-Conv) dataset and
reports per-style retrieval quality plus resource measurements. See the
audition record for the pre-registered decision rule and verdict:
[`docs/design/evals/auditions/locomoconv.md`](../../../docs/design/evals/auditions/locomoconv.md).

## Dataset (never committed)

Pinned to commit `1925e924c36e632283ea91f2212157829f4e0e45`:

| File | URL | SHA-256 | Bytes |
| --- | --- | --- | --- |
| `data/locomo10_dialog.json` | `https://raw.githubusercontent.com/MiuLab/LoCoMo-Conv/1925e924c36e632283ea91f2212157829f4e0e45/data/locomo10_dialog.json` | `d23f955e103d7cc670bda28795bfc8a08968010f7962d643d8c3380bd2511dbc` | 6,928,601 |
| `data/locomo10_multimem_full.json` | `https://raw.githubusercontent.com/MiuLab/LoCoMo-Conv/1925e924c36e632283ea91f2212157829f4e0e45/data/locomo10_multimem_full.json` | `4e9f1771d7a916fa7f55fb56fc4aeae6e2f4afc196de22ff5170f147f3531e95` | 1,983,103 |

The dialog file embeds the `supportive_memory` annotations (identical to
`data/supportive_memory.json` in the pinned repo) and the full LoCoMo10
conversations/QA; the multimem file provides the 1,069 composed clusters.
License and attribution: no `LICENSE` file exists in `MiuLab/LoCoMo-Conv` @
`1925e924`; the owner must confirm use of this unlicensed derivative. The
underlying conversations and QA annotations come from LoCoMo (Maharana et al.,
2024, "Evaluating Very Long-Term Conversational Memory of LLM Agents") under
CC BY-NC 4.0 (https://creativecommons.org/licenses/by-nc/4.0/); cite both
papers. Download to the ignored cache outside the repo:
`$XDG_CACHE_HOME/openlore-bench/locomoconv/` (with
`XDG_CACHE_HOME=${XDG_CACHE_HOME:-$HOME/.cache}`; on this host
`XDG_CACHE_HOME=/tmp/opencode`, so this resolves to
`/tmp/opencode/openlore-bench/locomoconv/`). The harness verifies both SHA-256
values and fails on any mismatch.

## Adapter mapping

- **Conversations:** identical ingestion to `internal/bench/locomo`: sessions in
  numeric order, turns in file order, fresh temp SQLite DB per conversation,
  `memory_remember` with `kind="turn"` and tags `{turn_id: dia_id, session,
  speaker, session_date}`; content is the turn text only.
- **Query sets:** selected like the upstream evaluation script: every non-empty
  `dialog_query` (1,986, including category 5), every non-empty `implicit_query`
  (1,986), every non-empty `counterfactual_query` (1,540; category 5 has no
  counterfactual rewrite), and every `composed_query` cluster (1,069).
- **Gold `dia_ids`:** `qa.evidence` for dialog/implicit/counterfactual and
  `gold_dia_ids` for composed. Tokens are split on `;`/whitespace and
  canonicalized with `locomo.ResolveEvidence` (LoCoMo v1-compatible); queries
  with no resolved ref are excluded (4 empty-evidence QA rows in
  dialog/implicit/counterfactual; unresolved tokens are listed in the report).
  `supportive_memory` is parsed and counted but not used as gold.
- **Returned turn identities:** each `memory_search` item id is resolved once
  per conversation through `memory_read` and mapped only through
  `tags.turn_id` (never content), deduplicating repeated turn ids keeping first;
  a non-turn result occupies a rank slot matching nothing. Ranking metrics use
  the top 10 of one `memory_search {query, limit: 100}` per query
  (`internal/evals.ComputeRanking`). Complete-evidence five/short/long uses the
  same rule and Qwen3-0.6B tokenizer cutoffs as the LoCoMo v2 anchor.
- **Resource measurements:** `memory_search` latency nearest-rank p50/p95,
  ingest turns/s, peak server RSS (VmHWM), per-conversation temp-dir disk bytes,
  total wall runtime; cost is $0 (retrieval-only).
- **Tokens returned per query:** estimated as `chars/4`
  (`ceil(total returned runes / 4)`) over the contents of the top-10 returned
  `memory_search` items; reported mean / p50 / p95 overall and per style.
- **Gates:** leaks, abstention, `as_of`, and lineage are explicitly `n/a` with
  reasons in every report (this is a retrieval-only conversation adaptation
  with one fresh DB per conversation, no abstention cases, no `as_of` queries,
  and no derived/superseded memories).

## Legend and shared-bank semantics

- **Protocol:** `retrieval-only (adapted)`.
- **Embedder:** `main-hybrid` uses `ibm-granite/granite-embedding-97m-multilingual-r2`
  fp32 `onnx/model.onnx` (hybrid FTS5+RRF); `lexical-only` uses no embedder
  (no embedding model loaded); `broken-retrieval-disabled` uses the same
  granite fp32 hybrid bank with retrieval disabled in a scratch D5-patched
  build (never committed).
- **Shared bank semantics:** one local shared bank for all agents: no per-agent
  ACLs, keys or private scopes; isolation is enforced at bank level
  (separate/forbidden bank) and by record tags `agent`/`session`/`project`;
  every agent may read and write everything in the shared bank.
- **Gates:** `leaks=n/a` (no cross-bank leak scenario: each conversation runs
  in an isolated fresh temp SQLite DB with one bank; `leaks=0` is not measured
  by a cross-bank test); `abstention=n/a` (LoCoMo-Conv queries all expect gold
  evidence; there are no unanswerable/abstention cases — empty-evidence rows
  are excluded queries, not abstention tests); `as_of=n/a` (no `as_of`/time
  filter query in LoCoMo-Conv; the adapter never passes `as_of`);
  `lineage=n/a` (no derived or superseded memories are created; only
  `kind=turn` turns are remembered, so there is no lineage/supersession
  expectation).
- **Tokens/query:** `Tokens returned per query estimated as chars/4
  (ceil(total returned runes / 4)) over the contents of the top-10 returned
  memory_search results; reported mean / p50 / p95.`

## Reports (immutable run-id files)

Audition evidence lives under `internal/bench/locomoconv/reports/`:

- `locomoconv-main@v1-20261227T0048Z-d38541c.{json,md}`
- `locomoconv-lexical@v1-20261227T0042Z-d38541c.{json,md}`
- `locomoconv-broken@v1-20261228T1401Z-d38541c.{json,md}`

The earlier fixed-name `locomoconv-{main,lexical,broken}.{json,md}` reports from
`e9b0c63` remain untouched as superseded history (they predate the legend,
gates, tokens/query fields and run-id naming). New runs must use a new run-id;
`WriteReports` refuses existing paths.

## Build and test

```sh
CGO_ENABLED=0 GOMAXPROCS=2 GOPROXY=off go build ./...
CGO_ENABLED=0 GOMAXPROCS=2 GOPROXY=off go vet ./...
CGO_ENABLED=0 GOMAXPROCS=2 GOPROXY=off go test -count=1 ./...
```

## Run

Reports are immutable and use contract run-id names:
`<suite>@<version>-<YYYYMMDDThhmmZ>-<sha7>`. The harness refuses to overwrite
an existing report; every run writes a new `<run-id>.json` and `<run-id>.md`
under `internal/bench/locomoconv/reports/` by default. Use
`--out-json`/`--out-md` only to write new files elsewhere.

```sh
# Dataset cache outside the repo (never committed).
XDG_CACHE_HOME="${XDG_CACHE_HOME:-$HOME/.cache}"
DATA_DIR="$XDG_CACHE_HOME/openlore-bench/locomoconv"
mkdir -p "$DATA_DIR"
curl -L -o "$DATA_DIR/locomo10_dialog.json" \
  https://raw.githubusercontent.com/MiuLab/LoCoMo-Conv/1925e924c36e632283ea91f2212157829f4e0e45/data/locomo10_dialog.json
curl -L -o "$DATA_DIR/locomo10_multimem_full.json" \
  https://raw.githubusercontent.com/MiuLab/LoCoMo-Conv/1925e924c36e632283ea91f2212157829f4e0e45/data/locomo10_multimem_full.json

# Build openlore under test.
CGO_ENABLED=0 go build -o /tmp/opencode/locomoconv-bin/openlore ./cmd/openlore

# Main hybrid (granite fp32) and lexical-only systems, 2 repeats each.
SHA7="$(git rev-parse --short=7 HEAD)"
STAMP="$(date -u +%Y%m%dT%H%MZ)"
RUN_ID_MAIN="locomoconv-main@v1-${STAMP}-${SHA7}"
RUN_ID_LEXICAL="locomoconv-lexical@v1-${STAMP}-${SHA7}"

OPENLORE_MODEL_CACHE=/tmp/opencode/openlore-models TMPDIR=/tmp/opencode \
  go run ./internal/bench/locomoconv/cmd/openlore-locomoconv \
  --openlore /tmp/opencode/locomoconv-bin/openlore \
  --dataset "$DATA_DIR/locomo10_dialog.json" \
  --multimem "$DATA_DIR/locomo10_multimem_full.json" \
  --tokenizer /tmp/opencode/qwen3-tokenizer/tokenizer.json \
  --model ibm-granite/granite-embedding-97m-multilingual-r2 \
  --work-dir /tmp/opencode/locomoconv/work \
  --repeats 2 \
  --system main-hybrid \
  --run-id "$RUN_ID_MAIN"

OPENLORE_MODEL_CACHE=/tmp/opencode/openlore-models TMPDIR=/tmp/opencode \
  go run ./internal/bench/locomoconv/cmd/openlore-locomoconv \
  --openlore /tmp/opencode/locomoconv-bin/openlore \
  --dataset "$DATA_DIR/locomo10_dialog.json" \
  --multimem "$DATA_DIR/locomo10_multimem_full.json" \
  --tokenizer /tmp/opencode/qwen3-tokenizer/tokenizer.json \
  --lexical-only --system lexical-only \
  --work-dir /tmp/opencode/locomoconv/work --repeats 2 \
  --run-id "$RUN_ID_LEXICAL"
```

The broken control is the same harness pointed at a scratch build of the same
commit with `Store.Search` patched to return no items; see the audition doc for
the exact patch and command.

## Flags

- `--openlore <path>`: binary path or PATH name (default `openlore`).
- `--dataset <path>`, `--multimem <path>`: pinned dataset paths (required).
- `--tokenizer <path>`: Qwen3-0.6B `tokenizer.json` (required).
- `--run-id <id>`: immutable report run-id `<suite>@<version>-<YYYYMMDDThhmmZ>-<sha7>` (required).
- `--out-json <path>`, `--out-md <path>`: optional new report paths (default `<reports-dir>/<run-id>.{json,md}`).
- `--work-dir <dir>`: base dir for per-conversation temp DBs.
- `--model <id>`, `--model-file <path>`: registered embedder and ONNX candidate.
- `--lexical-only`: clear each fresh bank embedding config before ingest/search.
- `--system <label>`, `--system-note <text>`: report metadata labels.
- `--repeats <n>`: repeats per system (default 2; noise-floor measurement).
- `-h`, `--help`: usage.

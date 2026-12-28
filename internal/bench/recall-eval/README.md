# recall-eval retrieval-only audition harness

Deterministic, retrieval-only harness for Hugging Face's **recall-eval**
benchmark (`huggingface/recall-eval`), driving the OpenLore engine through its
**Go store API** (`sqlite.Store`) and scoring hits with the dataset's official
stdlib `score.py`. It is measurement tooling only: no engine, retrieval,
embedding, tag or scoring behavior is changed to produce numbers.

See the audition verdict and evidence:
[`docs/design/evals/auditions/recall-eval.md`](../../../docs/design/evals/auditions/recall-eval.md).

> **Caveats:** the questions were written to test funes and funes was tuned
> against them; funes 1.14.0 is a vendor-tuned, non-blind baseline (never claim
> "we beat funes"). The primary adaptation is **message-level** (one message
> per record): comparable with the published single-message BM25 baseline, not
> 1:1 with funes (chunks + exchange framing + reranker). Chinese/Portuguese sets
> are secondary/diagnostic (official BM25 splits Han runs into character pairs,
> OpenLore FTS5 does not; Portuguese morphology is a separate axis); the
> decision rule is decided on English (`funes-memory` + `sharegpt-en`).

## Attribution and licenses

- Questions, session lists and code (`score.py`, `baseline.py`): **Apache-2.0**,
  `huggingface/recall-eval` @ `d2ae06c020a1e5b2ee07534b4ddc4b15ca4838aa`.
- `funes-memory/traces.parquet`: **Apache-2.0**, from
  `huggingface/funes-memory` (via the recall-eval dataset).
- `sharegpt/traces-en.parquet` and `sharegpt/traces-zh.parquet`: **Apache-2.0**,
  from `shareAI/ShareGPT-Chinese-English-90k`.
- `swe-chat/traces.parquet`: **ODC-BY 1.0**, from `SALT-NLP/SWE-chat`, which asks
  to be cited as:

  ```bibtex
  @inproceedings{baumann2026swechat,
    title={SWE-chat: Real-World AI Coding Sessions in the Wild},
    author={Baumann, Joachim and Padmakumar, Vishakh and Li, Xiang and Yang, John and Yang, Diyi and Koyejo, Sanmi},
    booktitle={Third Conference on Language Modeling},
    year={2026},
    url={https://arxiv.org/pdf/2604.20779v2}
  }
  ```

- `woxQAQ/pi-web` and the 16 `thomasmustier/*-sessions` datasets: **MIT**, read
  from the Hub at the revisions named in the session lists (never committed).
- Dataset, model weights, SQLite DBs, caches and scratch output are **never
  committed**. The ignored cache convention is
  `$XDG_CACHE_HOME/openlore-bench/recall-eval/` (`$HOME/.cache/...` when unset).

## Dataset pin and cache layout

- Dataset: `huggingface/recall-eval` @ `d2ae06c020a1e5b2ee07534b4ddc4b15ca4838aa`
- Published hits: `huggingface/recall-eval-hits` @ revision
  `6b23ae37ecc075d8acb8c073` (the README pool-30 run)
- Per-file SHA-256 pins (questions/sessions/scripts, parquet, external
  `woxQAQ/pi-web` + 16 `thomasmustier` parquet files, published BM25 hits, and
  the README published BM25 table) live in `pins.json` and are verified on
  every `verify`/`phase1`/`probe` run.

Cache layout under `$CACHE` = `$XDG_CACHE_HOME/openlore-bench/recall-eval`:

```text
$CACHE/repo/                       git clone of huggingface/recall-eval at the pinned commit
$CACHE/parquet/huggingface__recall-eval/<path>   actual pinned parquet bytes
$CACHE/parquet/<repo with / -> __>/<path>        external pinned parquet (woxQAQ/pi-web, thomasmustier/*)
$CACHE/published-hits/6b23ae37ecc075d8acb8c073/<set>/bm25.jsonl   pinned published BM25 hits
$CACHE/extracted/<set>.jsonl       normalized message JSONL (extraction cache)
$CACHE/work/                       temp SQLite DBs and scratch
```

## Retrieval-only adaptation mapping (primary, message-level)

- **Record:** every non-empty message of every listed session = one memory
  record (`kind=message`) in one shared bank. Empty-text messages are skipped
  while preserving the original message index, exactly like `baseline.py`'s
  `if text`. No exchange framing, no neighbor context, no chunking in this
  audition (those are 123-P2 levers).
- **Content:** message text verbatim = `baseline.py` `text_of(message)`:
  `reasoning_content`, `content`, and `tool_calls` function name/arguments
  joined by `"\n"` (the same field BM25 indexes).
- **Metadata tags:** `session_id`, `message` (0-based index in the session's
  `messages`), `set`, `harness`.
- **Query:** `question` verbatim once per question in the set language; no
  query-writer, no translation. `limit=8` (found@8), no session tag filter (the
  bank holds exactly the listed sessions).
- **Hit → message:** read from record metadata tags (`session_id`, `message`);
  never parsed from text. 1 record = 1 message = 1 hit.
- **`chars` exact formula:** for each question line,
  `chars = Σ utf8.RuneCountInString(item.Content)` over the returned top-8
  items (the message texts shown, in the engine's order), with no JSON
  wrappers or separators. This is the same definition as the BM25 baseline's
  "length of their text" (Python `len(text)` = Unicode code points). Reports
  also give p50 (matches `score.py`'s `statistics.median`), p95 (nearest-rank)
  and tokens/query = `chars/4`.
- **Latency/resources:** reported latency is engine `store.Search` wall time
  per question (p50/p95 nearest-rank), tag metadata mapping excluded. Peak RSS
  (`VmHWM`), DB disk size and real ingest t/s (messages/s) are reported
  separately.
- **Scratch DB:** fresh temp SQLite DB per set/repeat; engine `Open` pragmas
  (WAL, foreign_keys, busy_timeout) plus one connection and
  `PRAGMA synchronous=OFF` (scratch durability disabled; retrieval behavior
  unchanged).
- **Surface:** Go store API (`sqlite.Store` `Remember`/`Search`), not MCP.
- **Systems:** `B` lexical-only, `C` hybrid granite fp32
  (`ibm-granite/granite-embedding-97m-multilingual-r2`, `onnx/model.onnx`),
  `broken` retrieval-off build (D5). 2 repeats per system; determinism compares
  hits/ranks (never latencies). Cost US$0.

## Files

- `pin.go`, `pins.json` — dataset/published-hits pin manifest and verification.
- `dataset.go` — questions/sessions/extracted-message loaders and validation.
- `adapter.go` — message-level ingest (tags), query/hits mapping, `chars`,
  latency/RSS/disk metrics.
- `score.go` — `score.py` invocation/parsing, independent Go metrics
  cross-check, published BM25 reproduction.
- `runner.go` — Phase 1 orchestration (published BM25 + B + broken) and C
  ingest probe.
- `report.go` — immutable JSON/Markdown reports.
- `tools/extract_parquet.py` — dataset preparation helper (pyarrow) that turns
  the pinned parquet traces into normalized message JSONL; the Go adapter reads
  only that JSONL with the standard library.
- `cmd/main.go` — `recall-eval` CLI (`verify`, `extract`, `run`, `phase1`,
  `probe`).
- `reports/` — immutable Phase 1/probe/addendum reports (emitted hits JSONL
  goes under `<work-dir>/hits/phase1/`, not here).

## How to run

Environment (Go 1.27.5 at `~/.local/go/bin`; scratch under `/tmp/opencode`):

```sh
export PATH="$HOME/.local/go/bin:$PATH"
export CGO_ENABLED=0 GOMAXPROCS=2 GOPROXY=off
export TMPDIR=/tmp/opencode XDG_CACHE_HOME=/tmp/opencode
export OPENLORE_MODEL_CACHE=/tmp/opencode/openlore-models
CACHE=/tmp/opencode/openlore-bench/recall-eval
```

Prepare the ignored cache (dataset clone, pinned parquet files, published BM25
hits). The parquet files are stored in the cache layout above; their SHA-256
must match `pins.json`:

```sh
mkdir -p "$CACHE"
git clone https://huggingface.co/datasets/huggingface/recall-eval "$CACHE/repo"
git -C "$CACHE/repo" checkout d2ae06c020a1e5b2ee07534b4ddc4b15ca4838aa
# download each pinned parquet to $CACHE/parquet/<repo with / -> __>/<path>
# (huggingface/recall-eval/{funes-memory/traces.parquet,sharegpt/traces-en.parquet,
# sharegpt/traces-zh.parquet,swe-chat/traces.parquet}, woxQAQ/pi-web, thomasmustier/*)
# download published BM25 hits to $CACHE/published-hits/6b23ae37ecc075d8acb8c073/<set>/bm25.jsonl
```

Extract normalized messages (needs `pyarrow`; e.g. a uv venv):

```sh
uv venv /tmp/opencode/recall-eval/venv && uv pip install --python /tmp/opencode/recall-eval/venv/bin/python pyarrow huggingface_hub
go build -o /tmp/opencode/recall-eval/bin/recall-eval ./internal/bench/recall-eval/cmd
/tmp/opencode/recall-eval/bin/recall-eval verify
/tmp/opencode/recall-eval/bin/recall-eval extract --python /tmp/opencode/recall-eval/venv/bin/python
```

Phase 1 (published BM25 reproduction + B lexical-only + broken build; `--broken-binary`
is the scratch retrieval-off build; `--baseline-python` optionally runs local
`baseline.py` BM25 on the deciding sets; completed runs are checkpointed under
`--work-dir` and resumed on a retry; `--blocked-b-sets` records sets skipped for
B/C; `--kind` sets the report kind (default `recall-eval-phase1`, use
`recall-eval-addendum` for an addendum); repeatable `--note` appends extra
report notes):

```sh
/tmp/opencode/recall-eval/bin/recall-eval phase1 \
  --repeats 2 \
  --broken-binary /tmp/opencode/recall-eval-broken/bin/recall-eval \
  --broken-commit bf79f62... \
  --broken-patch-note "temporary retrieval-off patch in Search/SearchLexical (scratch copy; never committed)" \
  --baseline-python /tmp/opencode/recall-eval/venv/bin/python \
  --baseline-sets funes-memory,sharegpt-en \
  --blocked-b-sets funes-memory,swe-chat-pt,swe-chat-zh,thomasmustier-pi-sessions \
  --blocked-reason "Store.Search fails when a query matches >32766 memories (SQLite variable limit); recorded blocked for B/C in this audition (engine bug item 128); not a benchmark verdict" \
  --blocked-evidence "memory_service.go:802 collects every matched memory id with no LIMIT; :905/:926 builds one ? placeholder per id; modernc SQLite MAX_VARIABLE_NUMBER=32766; observed on funes-memory q011: 33,398 matches of 38,703 messages, error: sqlite: get sources for memories: SQL logic error: too many SQL variables (1)" \
  --hits-dir /tmp/opencode/openlore-bench/recall-eval/work/hits/phase1 \
  --out-dir internal/bench/recall-eval/reports \
  --name recall-eval-phase1
```

C-hybrid ingest probe (200 sampled messages of a set; fixed uniform stride,
per-message p50/p95/worst ms, projected full-set ingest, bounded wall time):

```sh
/tmp/opencode/recall-eval/bin/recall-eval probe \
  --model ibm-granite/granite-embedding-97m-multilingual-r2 \
  --model-cache /tmp/opencode/openlore-models \
  --set sharegpt-en --probe-messages 200 \
  --cap-minutes 45 --max-wall-minutes 15 \
  --out-dir internal/bench/recall-eval/reports \
  --name recall-eval-probe
```

Single system/set run (used by the broken subprocess and Phase 2):

```sh
/tmp/opencode/recall-eval/bin/recall-eval run --system B --set funes-memory \
  --repeat 1 --hits /tmp/hits.jsonl --work-dir /tmp/work
python3 "$CACHE/repo/score.py" "$CACHE/repo/funes-memory/questions.jsonl" /tmp/hits.jsonl
```

## Broken build (negative control, never committed)

The broken build is a scratch copy of a base commit (Phase 1 used `bf79f62`;
the addendum used `fda49b8`, which includes the item 128 `Search` fix) with a
temporary patch in `internal/infra/sqlite/memory_service.go` making `Search`
and `SearchLexical` return an empty result immediately (retrieval off), built
as the same `recall-eval` CLI. The exact diff and binary SHA-256s are recorded
in the audition document. The patch is never committed or applied in the
working tree.

## Reports and immutability

`phase1` writes `recall-eval-phase1.{json,md}` and `probe` writes
`recall-eval-probe.{json,md}`; hits JSONL (and `score.py` output) are written
under `<work-dir>/hits/phase1/` (by default
`$CACHE/work/hits/phase1/`, not under `reports/`). Report writers refuse to
overwrite an existing file unless `--force` is passed; committed reports are
immutable snapshots. The addendum report is
`recall-eval-addendum.{json,md}` (written with `--kind recall-eval-addendum`
and a new `--name`; existing Phase 1/probe reports are never overwritten).

Every report carries the contract `legend` (protocol
`retrieval-only (adapted: message-level; declared sets funes-memory +
sharegpt-en)`, embedder model context, tokens/query `chars/4`, and shared-bank
no-ACL semantics) and explicit `gates` fields. For this retrieval-only
adaptation `leaks`, `abstention`, `as_of` and `lineage` are each recorded as
`n/a` with their reason, not as passing 0 gates. The committed Phase 1 and
probe reports were re-rendered pre-merge from their measured JSON to add these
fields/lines; measurements, numbers, pins and `generated_at` are unchanged.

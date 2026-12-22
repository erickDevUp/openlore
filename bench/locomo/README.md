# LoCoMo retrieval-only benchmark

External, reproducible retrieval-only benchmark that drives the **installed
`openlore` binary as an MCP stdio black box** over the LoCoMo dataset and
reports memory-retrieval ranking quality. It is additive measurement tooling:
no engine, MCP or retrieval code is involved, and reports are committed as
immutable history.

## Dataset

- Source: [`snap-research/locomo`](https://github.com/snap-research/locomo) `data/locomo10.json` @ commit `cbfbc1dba6bc53d00625212a0f22d55ffee7c1fc`
- URL: `https://raw.githubusercontent.com/snap-research/locomo/cbfbc1dba6bc53d00625212a0f22d55ffee7c1fc/data/locomo10.json`
- SHA-256: `79fa87e90f04081343b8c8debecb80a9a6842b76a7aa537dc9fdf651ea698ff4` (2,805,274 bytes)
- License: CC BY-NC 4.0. **The dataset is never committed to this repository**;
  download it locally and the harness verifies the pinned SHA-256, failing on
  any mismatch.

Shape: 10 conversations, 272 sessions, 5,882 turns, 1,986 QA (categories:
1=multi-hop 282, 2=temporal 321, 3=open-domain 96, 4=single-hop 841,
5=adversarial 446). 1,226 turns carry image `blip_caption`.

## How to run

```sh
# 1. Build the binary under test (pure Go).
CGO_ENABLED=0 go build -o /tmp/openlore/openlore ./cmd/openlore

# 2. Prefetch the embedding model once into a cache outside the repo
#    (~470 MB; a new bank on a fresh DB defaults to hybrid retrieval).
OPENLORE_MODEL_CACHE=/tmp/openlore-models /tmp/openlore/openlore model pull

# 3. Download locomo10.json from the pinned URL above (outside the repo).

# 4. Run the benchmark (a new run uses new output files; never overwrite).
OPENLORE_MODEL_CACHE=/tmp/openlore-models go run ./cmd/openlore-bench locomo \
  --openlore /tmp/openlore/openlore \
  --dataset /tmp/locomo/locomo10.json \
  --out-json bench/locomo/reports/locomo-retrieval-v2.json \
  --out-md bench/locomo/reports/locomo-retrieval-v2.md \
  --work-dir /tmp/openlore-locomo-work
```

Flags:

- `--openlore <path>`: binary path or PATH name (default `openlore`).
- `--dataset <path>`: `locomo10.json` path (required; SHA-256 verified).
- `--out-json <path>`, `--out-md <path>`: report paths (defaults
  `bench/locomo/reports/locomo-retrieval.json` and
  `bench/locomo/reports/locomo-retrieval.md`).
- `--work-dir <dir>`: optional base directory for per-conversation temp SQLite
  DBs (default OS temp dir). Each conversation's temp dir is removed afterwards.
- `-h`, `--help`: usage.

Preflight checks the dataset SHA-256, runs `openlore --version`, and records
the version and SHA-256 of the binary. Then, for each conversation sequentially
(never in parallel; each server loads the model), the harness creates a fresh
temp SQLite DB outside the repository and spawns
`openlore mcp --db <tmp> --bank default` with the inherited environment
(including `OPENLORE_MODEL_CACHE`), performs the MCP `initialize` /
`notifications/initialized` handshake, and ingests every turn via
`memory_remember`:

- `content` = turn `text` only (`blip_caption` and `img_url` are ignored)
- `kind` = `"turn"` (turns become embedded `memory` rows; source events are
  auto-created)
- `tags` = `{turn_id: dia_id, session: "<n>", speaker, session_date}`

Sessions are ingested in numeric order and turns in file order. Every returned
`memory_search` item id is resolved once per conversation through `memory_read`
and mapped to a turn only via `tags.turn_id`; content is never used as a key
because duplicate turn texts exist within a conversation.

## Queries and scoring

For each QA with `category != 5`:

1. Evidence strings are normalized: split on `;` and whitespace,
   canonicalize `^D(\d+):(\d+)$` to `D<int>:<int>` (so `D30:05` -> `D30:5`),
   resolve against the conversation's ingested `dia_id`s.
2. If no token resolves, the question is excluded from metrics and listed in
   the report (4 category-3 questions have `evidence: []`). Questions with
   some unresolved tokens are still scored on their resolved tokens, and the
   unresolved tokens/questions are listed (4 questions keep 1 unresolved token
   each: raw `D10:19`, `D`, `D:11:26`, `D4:36`).
3. `memory_search {query: question, limit: 10}` is called; the expected refs
   are the resolved `dia_id`s; returned identities are the `tags.turn_id`
   values in rank order, deduplicating repeated turn ids keeping first.

Ranking metrics reuse `internal/evals.ComputeRanking` (top-10):

- **Recall@k** (k = 1, 3, 10): fraction of expected evidence refs matched
  within the first k returned items.
- **MRR**: 1 / rank of the first returned item matching any expected ref
  (0 when none match).
- **nDCG@10**: binary gains over the top 10; a returned item gains 1 when it
  newly matches at least one not-yet-matched expected ref, divided by the
  ideal ordering of `min(expected refs, 10)` relevant items.

Aggregates are means over scored questions: overall, by category (1-4 with
names), and by conversation. `memory_search` latency is reported in
milliseconds as mean and nearest-rank p50/p95 (same percentile definition as
`evals.PercentileNearestRank`); latency includes only the search call and is
host/load dependent.

## Outputs

- JSON + Markdown render the same data: metadata (`generated_at` UTC; dataset
  name/url/commit/sha256/bytes; `openlore_version`; `openlore_binary_sha256`;
  model `intfloat/multilingual-e5-small` with hybrid default bank mode;
  `top_k=10`, `limit=10`; excluded categories; counts; `runtime_seconds`; host
  `goos`/`goarch`), `overall`, `by_category` (1-4), `by_conversation`,
  latency stats, `excluded_questions`, `unresolved_evidence`.
- The Markdown report is meant to be read alongside this README.

## Report history policy

Committed reports are **immutable**: never overwrite or regenerate an existing
report file. A new run always writes new files (for example
`locomo-retrieval-v2.{json,md}`) and appends a row to the Runs table, so
results over time stay comparable and auditable. Reports and runs are dated and
record the binary SHA-256 and dataset SHA-256.

## Runs

| Report | Date (UTC) | OpenLore version / binary sha256 | R@1 | R@3 | R@10 | MRR | nDCG@10 |
| --- | --- | --- | --- | --- | --- | --- | --- |
| [`locomo-retrieval-v1.json`](reports/locomo-retrieval-v1.json) / [`.md`](reports/locomo-retrieval-v1.md) | 2026-12-22 | `openlore dev` / `87e3e13858bc5da7aedab61deb8210eed0e446c0207046d4f4fd91f13fd07a1c` | 0.1340 | 0.2606 | 0.4241 | 0.2399 | 0.2737 |

Baseline details: 10 conversations, 5,882 turns ingested, 1,536/1,540 questions
scored (4 excluded), 4 unresolved evidence tokens; runtime 1258.82 s on
linux/amd64 with `GOMAXPROCS=2`; `memory_search` latency mean 108.652 ms,
p50 105.651 ms, p95 145.336 ms.

## Caveats

- **Not LoCoMo QA F1 and not vendor "J".** This benchmark is retrieval-only:
  there is no LLM answerer or judge, no answer-generation step, and no
  comparison to vendor leaderboards or QA scores. QA with LLM judge "J" is
  explicitly out of scope (it would require a separate cost approval).
- **Category 5 (adversarial) is excluded** from scoring and is never queried:
  446 of 1,986 questions.
- **4 open-domain questions without evidence are excluded** (`evidence: []`)
  and listed in each report under `excluded_questions`.
- **Evidence normalization quirks**: evidence tokens can be multi-id strings
  (`;` or whitespace separated) or zero-padded (`D30:05`). After
  normalization/resolution, 4 questions keep 1 unresolved token each (raw
  `D10:19`, `D`, `D:11:26`, `D4:36`); they are scored on their resolved tokens
  and reported under `unresolved_evidence`.
- **Small sample**: only 10 conversations (272 sessions, 5,882 turns, 1,536
  scored questions). Treat differences carefully.
- **Text-only ingestion**: 1,226 turns carry image captions (`blip_caption`),
  which are ignored; only the turn `text` is stored.
- **Turn storage shape**: turns are stored as `memory` records with
  `kind: "turn"` (with auto-created source events); results map back to turns
  only through `tags.turn_id`, never by content (duplicate texts exist).
- **Latency is host-dependent**: `memory_search` wall time depends on CPU,
  model loading and host load; compare relative/order-of-magnitude only.
- **Retrieval configuration**: fresh DB bank with default hybrid retrieval
  (`intfloat/multilingual-e5-small`), no explicit bank config, `top_k=10`,
  `memory_search` `limit=10`.

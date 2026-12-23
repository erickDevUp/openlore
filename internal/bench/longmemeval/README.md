# LongMemEval-S cleaned retrieval-only diagnostic

Additive, deterministic retrieval-only benchmark that drives the **installed
`openlore` binary as an MCP stdio black box** over a frozen 30-question
LongMemEval-S cleaned subset and reports retrieval quality. It is measurement
tooling only: no engine, MCP, retrieval, stemmer, stopword, fusion or switch
code is involved or tuned.

> **Caveat:** 30-question non-abstention stratified subset; directional
> diagnostic, not comparable to official LongMemEval leaderboard numbers;
> English-only; no LLM judge.

This is a second benchmark beside LoCoMo to check whether FTS5 v3 retrieval
changes generalize instead of overfitting LoCoMo. The default hybrid v2/v3 runs
were paused while the owner reviewed the ingest cost; they are now authorized
and their status is recorded in the hybrid reports/README once executed.

A **preliminary lexical-only** v2 vs v3 diagnostic (no embeddings) was run
first on the same frozen 30-question subset, mapping/tags and scoring rules.
It is reported separately and clearly labelled lexical-only, not hybrid:

| Engine | Source | Mode | Report |
| --- | --- | --- | --- |
| v2 (`openlore` from `main` @ `61c04791699452062634884971cf5867db66e8d2`) | default engine before FTS5 v3 | preliminary lexical-only, no embeddings | [reports/longmemeval-lexical-v2.md](reports/longmemeval-lexical-v2.md) |
| v3 (`openlore` from `erickDevUp/openlore-fts5-v3` @ `b4213d1527c238fd60a59016b2299f0a2ffbfeb6`) | FTS5 v3 retrieval candidate | preliminary lexical-only, no embeddings | [reports/longmemeval-lexical-v3.md](reports/longmemeval-lexical-v3.md) |

Planned hybrid report names (not produced yet): `longmemeval-retrieval-v2.{json,md}`
and `longmemeval-retrieval-v3.{json,md}`.

## Preliminary lexical-only results (v2 vs v3, n=30)

Run metadata (both reports): same frozen subset30 sha256
`a424bb884bc4e14d39ab49afb8a76e2e2a0d98a4192a72f328e3112ddbac76ae`,
source full-file sha256 `d6f21ea9d60a0d56f34a05b609c79c88a451d2ae03597821ea3d5a9678c3a442`,
Qwen3-0.6B tokenizer sha256
`aeb13307a71acd8fe81861d94ad54ab689df773318809eed3cbe794b4492dae4`,
harness binary sha256 `6a54c3ba2b97856bc0d1d17677e22793b36111e0f6a95d1486c72e3295ca5bde`,
1,463 sessions, 15,061 turns read-back verified, 52 expected evidence turns.
Both runs were sequential on the same host with `--lexical-only`; each fresh
per-question bank ran `openlore bank set-embedding --db <tmp> --bank default --clear`
before ingest/search, so no embedding model was loaded.

| Engine | Engine commit | Engine binary sha256 | Runtime | Latency mean / p50 / p95 (ms) |
| --- | --- | --- | --- | --- |
| lexical-v2 | `61c04791699452062634884971cf5867db66e8d2` | `97afbbabc9c20411f99bc7c44dafa7310e788e4b2c3b56cd8a664809eb30a58f` | 65.92 s | 17.962 / 12.647 / 39.473 |
| lexical-v3 | `b4213d1527c238fd60a59016b2299f0a2ffbfeb6` | `e82bcc82b3327f22e03851cf7237c2582c8ab8c5988c6f511952bec1a84bd576` | 45.07 s | 24.785 / 22.393 / 41.935 |

Complete evidence (overall, n=30; hits/percent):

| Engine | five (first 5 results) | short (400 tokens) | long (1200 tokens) |
| --- | --- | --- | --- |
| lexical-v2 | 19/30 (63.33%) | 12/30 (40.00%) | 19/30 (63.33%) |
| lexical-v3 | 18/30 (60.00%) | 10/30 (33.33%) | 15/30 (50.00%) |
| v3 − v2 | −1 (−3.33 pp) | −2 (−6.67 pp) | −4 (−13.33 pp) |

Complete evidence by `question_type` (five / short / long hits out of 5 each):

| question_type | lexical-v2 | lexical-v3 |
| --- | --- | --- |
| single-session-user | 4 / 3 / 4 | 4 / 3 / 4 |
| single-session-assistant | 5 / 4 / 4 | 5 / 4 / 4 |
| single-session-preference | 2 / 1 / 3 | 2 / 1 / 2 |
| temporal-reasoning | 3 / 2 / 3 | 3 / 2 / 3 |
| knowledge-update | 4 / 1 / 4 | 3 / 0 / 2 |
| multi-session | 1 / 1 / 1 | 1 / 0 / 0 |

Ranking overall (top-10; n=30):

| Engine | Recall@1 | Recall@3 | Recall@10 | MRR | nDCG@10 |
| --- | --- | --- | --- | --- | --- |
| lexical-v2 | 0.6417 | 0.8500 | 0.9417 | 0.9037 | 0.8887 |
| lexical-v3 | 0.6917 | 0.8750 | 0.9833 | 0.9500 | 0.9407 |
| v3 − v2 | +0.0500 | +0.0250 | +0.0417 | +0.0463 | +0.0519 |

Ranking by `question_type`:

| question_type | lexical-v2 (R@1 / R@3 / R@10 / MRR / nDCG@10) | lexical-v3 (R@1 / R@3 / R@10 / MRR / nDCG@10) |
| --- | --- | --- |
| single-session-user | 1 / 1 / 1 / 1 / 1 | 1 / 1 / 1 / 1 / 1 |
| single-session-assistant | 1 / 1 / 1 / 1 / 1 | 1 / 1 / 1 / 1 / 1 |
| single-session-preference | 0.4 / 0.6 / 1 / 0.6 / 0.6985 | 0.6 / 0.6 / 1 / 0.7 / 0.7723 |
| temporal-reasoning | 0.65 / 0.8 / 0.85 / 1 / 0.8644 | 0.65 / 0.8 / 0.95 / 1 / 0.9142 |
| knowledge-update | 0.5 / 1 / 1 / 1 / 1 | 0.5 / 1 / 1 / 1 / 1 |
| multi-session | 0.3 / 0.7 / 0.8 / 0.8222 / 0.7697 | 0.4 / 0.85 / 0.95 / 1 / 0.9575 |

## Cheap ablation: v3 lexical-only without neighbor expansion

`--no-neighbors` (ablation only, not a normal configuration) omits the
`turn_id` tag at ingest while keeping the `session` tag; FTS5 v3 neighbor
expansion needs both tags, so ±1 neighbor insertion is inactive. Everything
else is identical (same subset30, tags minus `turn_id`, limit 100, top_k 10,
rules/tokenizer). The report metadata records `no_neighbors=true`,
`ablation=no-neighbors` and the ablated ingest mapping.

v3 no-neighbors report: [reports/longmemeval-lexical-v3-no-neighbors.md](reports/longmemeval-lexical-v3-no-neighbors.md)
(harness binary sha256 `2801f2e18f6dbfa3077c528ea068d1c5217a8a409beae3be87410f686878d5e2`,
runtime 241.08 s; that run happened under heavy host load from an unrelated
process, so latency/runtime is not comparable to the earlier runs, scores are
deterministic).

| Engine / mode | five | short | long | Recall@1 | Recall@3 | Recall@10 | MRR | nDCG@10 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| v2 lexical | 19/30 (63.33%) | 12/30 (40.00%) | 19/30 (63.33%) | 0.6417 | 0.8500 | 0.9417 | 0.9037 | 0.8887 |
| v3 lexical (neighbors) | 18/30 (60.00%) | 10/30 (33.33%) | 15/30 (50.00%) | 0.6917 | 0.8750 | 0.9833 | 0.9500 | 0.9407 |
| v3 lexical no-neighbors | 20/30 (66.67%) | 14/30 (46.67%) | 19/30 (63.33%) | 0.6917 | 0.8750 | 0.9833 | 0.9500 | 0.9407 |

Complete evidence by `question_type` (five / short / long hits out of 5):

| question_type | v2 lexical | v3 lexical (neighbors) | v3 lexical no-neighbors |
| --- | --- | --- | --- |
| single-session-user | 4 / 3 / 4 | 4 / 3 / 4 | 4 / 3 / 4 |
| single-session-assistant | 5 / 4 / 4 | 5 / 4 / 4 | 5 / 4 / 5 |
| single-session-preference | 2 / 1 / 3 | 2 / 1 / 2 | 2 / 1 / 2 |
| temporal-reasoning | 3 / 2 / 3 | 3 / 2 / 3 | 3 / 2 / 2 |
| knowledge-update | 4 / 1 / 4 | 3 / 0 / 2 | 4 / 2 / 4 |
| multi-session | 1 / 1 / 1 | 1 / 0 / 0 | 2 / 2 / 2 |

Ablation reading: v3 ±1 neighbor expansion explains the lexical-only
complete-evidence drop. With neighbors off, v3 recovers +2/+4/+4 hits
(five/short/long) over v3-with-neighbors (+6.67/+13.33/+13.33 pp) and is +1/+2/0
vs v2 lexical; knowledge-update and multi-session recover the most, with one
temporal-reasoning long regression. Session ranking is identical with or
without neighbors here (overall and per type), so this metric did not show the
neighbor-driven ranking inflation on this subset mapping. The optional v3
without-stemming ablation was not run: the engine exposes no switch and
changing retrieval code is out of scope. n=30 directional diagnostic only.

## Dataset (not committed)

- Source: [`xiaowu0162/longmemeval-cleaned`](https://huggingface.co/datasets/xiaowu0162/longmemeval-cleaned),
  file `longmemeval_s_cleaned.json`, license MIT, English only.
- Full 500-question source SHA-256: `d6f21ea9d60a0d56f34a05b609c79c88a451d2ae03597821ea3d5a9678c3a442`
  (265 MiB; not kept on disk or committed).
- Pinned 30-question subset file (kept only outside the repo):
  `longmemeval_s_cleaned_subset30.json` (16,071,814 bytes, 30 questions,
  1,463 sessions, 15,061 turns), SHA-256
  `a424bb884bc4e14d39ab49afb8a76e2e2a0d98a4192a72f328e3112ddbac76ae`.
- The harness verifies the pinned subset SHA-256 on load (or the pinned full
  source SHA-256 if the full file is supplied) and fails loudly on mismatch.
- The dataset, tokenizer, model weights, temp DBs and scratch work dirs are
  never committed.

## Fixed subset selection (frozen before any run)

1. Exclude abstention questions whose `question_id` ends in `_abs` (30 of the
   500 source questions; abstention questions have no `has_answer` turns or
   session evidence). They are never scored or queried in this slice.
2. For each of the six `question_type`s (`single-session-user`,
   `single-session-assistant`, `single-session-preference`,
   `temporal-reasoning`, `knowledge-update`, `multi-session`), rank the
   non-abstention questions by
   `sha256("openlore-lme-v1:" + question_id)` ascending (tie-break
   `question_id` ascending) and take the first **5** → **30 questions**.
3. The selection was frozen before any run and is not changed after seeing
   results.

Exact 30 selected `question_id`s (sorted):

`07b6f563`, `10d9b85a`, `16c90bf4`, `18bc8abd`, `1c0ddc50`, `1e043500`,
`26bdc477`, `2ce6a0f2`, `4388e9dd`, `505af2f5`, `50635ada`, `54026fce`,
`5809eb10`, `5d3d2817`, `67e0d0f2`, `681a1674`, `6a27ffc2`, `71017276`,
`75499fd8`, `778164c6`, `8e9d538c`, `993da5e2`, `ad7109d1`, `b0479f84`,
`b46e15ed`, `cc5ded98`, `fca762bc`, `gpt4_e05b82a6`, `gpt4_e072b769`,
`gpt4_fa19884d`.

## Ingest and retrieval mapping

- One fresh isolated temp SQLite DB/bank per question (never shared between
  questions; the temp dir is removed after each question), under `--work-dir`
  (`/tmp/opencode` for the committed runs).
- Each question spawns `openlore mcp --db <tmp>/openlore.db --bank default`
  with the inherited environment (including `OPENLORE_MODEL_CACHE`), performs
  the MCP `initialize` / `notifications/initialized` handshake, and ingests
  every turn of `haystack_sessions` in order via `memory_remember`:
  - `content` = the turn `content` verbatim, read back via `memory_read` and
    verified byte-identical (no truncation);
  - `kind` = `"turn"`;
  - `tags` = `{session: haystack_session_ids[i], turn_id: "turn-<j>"}` where
    `j` is the zero-based turn index within that session. This makes FTS5 v3
    ±1 neighbor expansion active on the same mapping; the v2 binary ignores
    those tags (no neighbor expansion).
- Default bank retrieval config: hybrid e5-small default
  (`intfloat/multilingual-e5-small`), `top_k=10`; no explicit bank config.
- One `memory_search {query: <raw question verbatim>, limit: 100}` per
  question.
- Some source samples repeat a session id in `haystack_session_ids`; the
  mapping above is applied verbatim as specified, without renaming tags.

## Metrics

Reuses LoCoMo v2 complete-evidence rules and Qwen3-0.6B token cutoffs
(`five` = first 5 results, `short` = first 400 tokens, `long` = first 1200
tokens of the newline-joined ordered result `content`s; whitespace-normalized
returned text must contain every expected evidence item in full):

- Expected evidence turns: every turn with `has_answer == true` in the
  question (asserted at least one for every selected non-abstention question).
  Identical text can satisfy multiple evidence turns.
- Ranking (v1-compatible top-10): expected evidence sessions are
  `answer_session_ids`; each returned item is mapped through `memory_read` to
  its `session` tag (deduplicating repeated session identities keeping first),
  and the first 10 returned identities of the limit-100 response are scored
  with Recall@1/3/10, MRR and nDCG@10 via `internal/evals.ComputeRanking`.
- Reports include counts, complete evidence overall and by `question_type`,
  ranking overall and by `question_type`, latency (`memory_search` mean, p50,
  p95) and total runtime, plus per-question raw metrics and returned tag
  references in JSON.
- Both engine reports record the engine commit, engine binary SHA-256, harness
  binary SHA-256, dataset hashes (loaded subset file, source full file, subset)
  and tokenizer SHA-256.

## How to run

```sh
# 1. Build the harness and an openlore engine binary outside the repo.
CGO_ENABLED=0 GOMAXPROCS=2 GOPROXY=off go build -o /tmp/longmemeval-bench/bin/openlore-bench ./cmd/openlore-bench
CGO_ENABLED=0 GOMAXPROCS=2 GOPROXY=off go build -o /tmp/longmemeval-bench/bin/openlore-v2 ./cmd/openlore

# 2. Run one engine against the pinned 30-question subset (sequential per engine).
OPENLORE_MODEL_CACHE=/tmp/opencode/openlore-models \
  /tmp/longmemeval-bench/bin/openlore-bench longmemeval \
  --openlore /tmp/longmemeval-bench/bin/openlore-v2 \
  --dataset /tmp/opencode/longmemeval-inspect/longmemeval_s_cleaned_subset30.json \
  --tokenizer /tmp/opencode/qwen3-tokenizer/tokenizer.json \
  --engine-label v2 --engine-commit 61c04791699452062634884971cf5867db66e8d2 \
  --work-dir /tmp/longmemeval-bench/work-v2 \
  --out-json internal/bench/longmemeval/reports/longmemeval-retrieval-v2.json \
  --out-md internal/bench/longmemeval/reports/longmemeval-retrieval-v2.md
```

Flags: `--openlore`, `--dataset` (required; SHA-256 verified), `--tokenizer`
(required; Qwen3-0.6B `tokenizer.json`), `--out-json`, `--out-md`,
`--work-dir`, optional `--engine-label` and `--engine-commit`, `-h/--help`.
Paths default to `internal/bench/longmemeval/reports/longmemeval-retrieval.{json,md}`.
For the preliminary lexical-only mode, add `--lexical-only` (the harness then
executes `openlore bank set-embedding --db <tmp> --bank default --clear` on
each fresh per-question DB before starting MCP/ingest/search; the report
metadata records `retrieval_mode=lexical-only`, `lexical_only=true`, the mode
note, and the model fields say no embedding model was loaded):

```sh
OPENLORE_MODEL_CACHE=/tmp/opencode/openlore-models \
  /tmp/longmemeval-bench/bin/openlore-bench longmemeval \
  --openlore /tmp/longmemeval-bench/bin/openlore-v2 \
  --dataset /tmp/opencode/longmemeval-inspect/longmemeval_s_cleaned_subset30.json \
  --tokenizer /tmp/opencode/qwen3-tokenizer/tokenizer.json \
  --engine-label lexical-v2 --engine-commit 61c04791699452062634884971cf5867db66e8d2 \
  --lexical-only --work-dir /tmp/longmemeval-bench/work-lexical-v2 \
  --out-json internal/bench/longmemeval/reports/longmemeval-lexical-v2.json \
  --out-md internal/bench/longmemeval/reports/longmemeval-lexical-v2.md
```

The two engine runs are never parallelized on this 2-core host.

Tokenizer assets are not committed; the pinned Qwen3-0.6B `tokenizer.json`
has SHA-256 `aeb13307a71acd8fe81861d94ad54ab689df773318809eed3cbe794b4492dae4`.

## Tests

```sh
CGO_ENABLED=0 GOMAXPROCS=2 GOPROXY=off go test -count=1 ./internal/bench/longmemeval ./cmd/openlore-bench
```

Deterministic stub tests cover the fixed-subset selection rule, frozen subset
verification, dataset SHA/shape validation, per-question isolated DBs,
read-back verification, complete-evidence/ranking aggregation and report
rendering. Real dataset/model tests are gated behind
`OPENLORE_BENCH_LONGMEVAL=1` and skipped by default.

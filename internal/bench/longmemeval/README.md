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
changes generalize instead of overfitting LoCoMo. Both engine runs are reported
separately:

| Engine | Source | Report |
| --- | --- | --- |
| v2 (`openlore` from `main` @ `61c04791699452062634884971cf5867db66e8d2`) | default hybrid engine before FTS5 v3 | [reports/longmemeval-retrieval-v2.md](reports/longmemeval-retrieval-v2.md) |
| v3 (`openlore` from `erickDevUp/openlore-fts5-v3` @ `b4213d1527c238fd60a59016b2299f0a2ffbfeb6`) | FTS5 v3 retrieval candidate | [reports/longmemeval-retrieval-v3.md](reports/longmemeval-retrieval-v3.md) |

Results comparison table and exact binary SHAs are recorded below once the
runs complete.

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

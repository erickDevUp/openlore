# OpenLore LongMemEval-S cleaned retrieval-only diagnostic — 122-c-lexical

> **Caveat:** 30-question non-abstention stratified subset; directional diagnostic, not comparable to official LongMemEval leaderboard numbers; English-only; no LLM judge.

> **Mode:** preliminary lexical-only run: no embedding model loaded; each fresh question bank cleared with `openlore bank set-embedding --db <tmp> --bank default --clear` before ingest/search; not the hybrid benchmark

- Generated (UTC): `2026-12-28T22:30:22Z`
- Engine label: `122-c-lexical`
- OpenLore version: `openlore dev`
- Engine commit: `fc25b2dfe5b12eb7679d7e5c2b6b25b2b6e16540`
- OpenLore binary sha256: `d9986a79d91aac95204ff849ad7d93890762e3d47e2f267631ea3772eacc5806`
- Harness binary sha256: `e76f9a1cc06778e8c3605d3007409ac37f6309d78ec5de37c6e4a0c33614aec2`
- Dataset: `longmemeval_s_cleaned` (xiaowu0162/longmemeval-cleaned, https://huggingface.co/datasets/xiaowu0162/longmemeval-cleaned, English only), file `longmemeval_s_cleaned.json`, license MIT
- Dataset sha256 (loaded file): `a424bb884bc4e14d39ab49afb8a76e2e2a0d98a4192a72f328e3112ddbac76ae`, 16071814 bytes
- Dataset source sha256 (full 500-question file): `d6f21ea9d60a0d56f34a05b609c79c88a451d2ae03597821ea3d5a9678c3a442`
- Dataset subset sha256 (30-question file): `a424bb884bc4e14d39ab49afb8a76e2e2a0d98a4192a72f328e3112ddbac76ae`
- Model: `none (lexical-only; no embedding model loaded)` (lexical-only (fresh bank embedding config cleared via openlore bank set-embedding --clear before ingest))
- Retrieval mode: `lexical-only`; bank `top_k=10`, `memory_search` `limit=100`
- Tokenizer: `Qwen/Qwen3-0.6B` @ `c1899de289a04d12100db370d81485cdf75e47ca` (tokenizer.json sha256 `aeb13307a71acd8fe81861d94ad54ab689df773318809eed3cbe794b4492dae4`, mode `exact`, special tokens=false, separator `newline`)
- Counts: questions_loaded=30, questions_selected=30, question_types=6, sessions_ingested=1463, turns_ingested=15061, expected_evidence_turns=52, complete_evidence_questions=30, ranking_questions_scored=30
- Runtime: 42.28 s
- Host: linux/amd64

## Fixed subset selection

- Rule: exclude question_id ending in `_abs` (30 abstention questions in the 500-question source); for each of the six question_types rank non-abstention questions by sha256("openlore-lme-v1:" + question_id) ascending (tie-break question_id ascending) and take the first 5 -> 30 questions total; frozen before any run.
- Abstention questions (`_abs`) excluded: 30 (the 500-question source has 30 abstention questions with no `has_answer` turns/session evidence).
- Question types (in selection order): single-session-user, single-session-assistant, single-session-preference, temporal-reasoning, knowledge-update, multi-session; 5 per type.
- Selected question_ids: `75499fd8`, `1e043500`, `8e9d538c`, `5d3d2817`, `ad7109d1`, `4388e9dd`, `778164c6`, `16c90bf4`, `5809eb10`, `fca762bc`, `07b6f563`, `505af2f5`, `b0479f84`, `1c0ddc50`, `54026fce`, `71017276`, `gpt4_fa19884d`, `993da5e2`, `b46e15ed`, `gpt4_e072b769`, `50635ada`, `26bdc477`, `cc5ded98`, `6a27ffc2`, `18bc8abd`, `2ce6a0f2`, `gpt4_e05b82a6`, `10d9b85a`, `681a1674`, `67e0d0f2`

## Ingest and retrieval mapping

- ingest every turn of haystack_sessions in order via memory_remember with content = turn content verbatim (read back via memory_read and verified byte-identical) and tags session = haystack_session_ids[i], turn_id = turn-<j> (zero-based turn index within that session); kind = turn
- One fresh isolated temp SQLite DB/bank per question, spawned as `openlore mcp --db <tmp> --bank default` with the inherited environment (including `OPENLORE_MODEL_CACHE`); the DB dir is removed after each question.
- One `memory_search` per question with the raw `question` text verbatim and `limit: 100`; returned text is the `content` field of each result in rank order.

## Complete-evidence rules

- Question set: exclude question_id ending in `_abs` (30 abstention questions in the 500-question source); for each of the six question_types rank non-abstention questions by sha256("openlore-lme-v1:" + question_id) ascending (tie-break question_id ascending) and take the first 5 -> 30 questions total; frozen before any run.
- Hit: returned text (whitespace-normalized) must contain every expected evidence turn (every turn with has_answer == true) in full; identical text can satisfy multiple evidence turns; no LLM answerer or judge.
- Cutoffs: `five` = first 5 results; `short` = first 400 tokens; `long` = first 1200 tokens.
- Token cutoffs join the returned results with newline separators and take the first N tokens of the joined text.

## Complete evidence — overall

| Cutoff | Hits | Questions | Percentage |
| --- | --- | --- | --- |
| five (first 5 results) | 18 | 30 | 60.00% |
| short (first 400 tokens) | 10 | 30 | 33.33% |
| long (first 1200 tokens) | 15 | 30 | 50.00% |

## Complete evidence — by question_type

| question_type | Questions | five | short | long |
| --- | --- | --- | --- | --- |
| single-session-user | 5 | 4 (80.00%) | 3 (60.00%) | 4 (80.00%) |
| single-session-assistant | 5 | 5 (100.00%) | 4 (80.00%) | 4 (80.00%) |
| single-session-preference | 5 | 2 (40.00%) | 1 (20.00%) | 2 (40.00%) |
| temporal-reasoning | 5 | 3 (60.00%) | 2 (40.00%) | 3 (60.00%) |
| knowledge-update | 5 | 3 (60.00%) | 0 (0.00%) | 2 (40.00%) |
| multi-session | 5 | 1 (20.00%) | 0 (0.00%) | 0 (0.00%) |

## Ranking metrics (v1-compatible top-10)

_expected evidence sessions = answer_session_ids; each returned item maps to its session tag via memory_read; first 10 deduplicated returned identities of the limit-100 response scored with Recall@1/3/10, MRR, nDCG@10._

### Overall

| Questions | Recall@1 | Recall@3 | Recall@10 | MRR | nDCG@10 |
| --- | --- | --- | --- | --- | --- |
| 30 | 0.6917 | 0.8750 | 0.9833 | 0.9500 | 0.9407 |

### By question_type

| question_type | Questions | Recall@1 | Recall@3 | Recall@10 | MRR | nDCG@10 |
| --- | --- | --- | --- | --- | --- | --- |
| single-session-user | 5 | 1.0000 | 1.0000 | 1.0000 | 1.0000 | 1.0000 |
| single-session-assistant | 5 | 1.0000 | 1.0000 | 1.0000 | 1.0000 | 1.0000 |
| single-session-preference | 5 | 0.6000 | 0.6000 | 1.0000 | 0.7000 | 0.7723 |
| temporal-reasoning | 5 | 0.6500 | 0.8000 | 0.9500 | 1.0000 | 0.9142 |
| knowledge-update | 5 | 0.5000 | 1.0000 | 1.0000 | 1.0000 | 1.0000 |
| multi-session | 5 | 0.4000 | 0.8500 | 0.9500 | 1.0000 | 0.9575 |

## Latency (`memory_search`)

| Queries | Mean (ms) | p50 (ms) | p95 (ms) |
| --- | --- | --- | --- |
| 30 | 19.562 | 18.888 | 25.590 |

## Per-question results

| question_id | question_type | five | short | long | Recall@1 | Recall@3 | Recall@10 | MRR | nDCG@10 | latency_ms |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| 75499fd8 | single-session-user | false | false | false | 1.0000 | 1.0000 | 1.0000 | 1.0000 | 1.0000 | 13.066 |
| 1e043500 | single-session-user | true | true | true | 1.0000 | 1.0000 | 1.0000 | 1.0000 | 1.0000 | 22.830 |
| 8e9d538c | single-session-user | true | false | true | 1.0000 | 1.0000 | 1.0000 | 1.0000 | 1.0000 | 22.033 |
| 5d3d2817 | single-session-user | true | true | true | 1.0000 | 1.0000 | 1.0000 | 1.0000 | 1.0000 | 18.888 |
| ad7109d1 | single-session-user | true | true | true | 1.0000 | 1.0000 | 1.0000 | 1.0000 | 1.0000 | 14.984 |
| 4388e9dd | single-session-assistant | true | true | true | 1.0000 | 1.0000 | 1.0000 | 1.0000 | 1.0000 | 18.814 |
| 778164c6 | single-session-assistant | true | true | true | 1.0000 | 1.0000 | 1.0000 | 1.0000 | 1.0000 | 20.888 |
| 16c90bf4 | single-session-assistant | true | true | true | 1.0000 | 1.0000 | 1.0000 | 1.0000 | 1.0000 | 26.040 |
| 5809eb10 | single-session-assistant | true | false | false | 1.0000 | 1.0000 | 1.0000 | 1.0000 | 1.0000 | 22.575 |
| fca762bc | single-session-assistant | true | true | true | 1.0000 | 1.0000 | 1.0000 | 1.0000 | 1.0000 | 22.550 |
| 07b6f563 | single-session-preference | false | false | false | 1.0000 | 1.0000 | 1.0000 | 1.0000 | 1.0000 | 16.968 |
| 505af2f5 | single-session-preference | false | false | false | 0.0000 | 0.0000 | 1.0000 | 0.2500 | 0.4307 | 25.590 |
| b0479f84 | single-session-preference | true | true | true | 1.0000 | 1.0000 | 1.0000 | 1.0000 | 1.0000 | 17.057 |
| 1c0ddc50 | single-session-preference | false | false | false | 0.0000 | 0.0000 | 1.0000 | 0.2500 | 0.4307 | 20.312 |
| 54026fce | single-session-preference | true | false | true | 1.0000 | 1.0000 | 1.0000 | 1.0000 | 1.0000 | 17.047 |
| 71017276 | temporal-reasoning | true | true | true | 1.0000 | 1.0000 | 1.0000 | 1.0000 | 1.0000 | 20.395 |
| gpt4_fa19884d | temporal-reasoning | false | false | false | 0.5000 | 0.5000 | 1.0000 | 1.0000 | 0.8175 | 17.612 |
| 993da5e2 | temporal-reasoning | true | true | true | 0.5000 | 1.0000 | 1.0000 | 1.0000 | 1.0000 | 18.835 |
| b46e15ed | temporal-reasoning | false | false | false | 0.2500 | 0.5000 | 0.7500 | 1.0000 | 0.7537 | 21.589 |
| gpt4_e072b769 | temporal-reasoning | true | false | true | 1.0000 | 1.0000 | 1.0000 | 1.0000 | 1.0000 | 17.124 |
| 50635ada | knowledge-update | true | false | true | 0.5000 | 1.0000 | 1.0000 | 1.0000 | 1.0000 | 21.105 |
| 26bdc477 | knowledge-update | true | false | true | 0.5000 | 1.0000 | 1.0000 | 1.0000 | 1.0000 | 19.618 |
| cc5ded98 | knowledge-update | true | false | false | 0.5000 | 1.0000 | 1.0000 | 1.0000 | 1.0000 | 20.508 |
| 6a27ffc2 | knowledge-update | false | false | false | 0.5000 | 1.0000 | 1.0000 | 1.0000 | 1.0000 | 21.647 |
| 18bc8abd | knowledge-update | false | false | false | 0.5000 | 1.0000 | 1.0000 | 1.0000 | 1.0000 | 16.044 |
| 2ce6a0f2 | multi-session | false | false | false | 0.2500 | 0.5000 | 0.7500 | 1.0000 | 0.8048 | 17.739 |
| gpt4_e05b82a6 | multi-session | false | false | false | 0.2500 | 0.7500 | 1.0000 | 1.0000 | 0.9829 | 21.838 |
| 10d9b85a | multi-session | true | false | false | 0.5000 | 1.0000 | 1.0000 | 1.0000 | 1.0000 | 17.549 |
| 681a1674 | multi-session | false | false | false | 0.5000 | 1.0000 | 1.0000 | 1.0000 | 1.0000 | 16.944 |
| 67e0d0f2 | multi-session | false | false | false | 0.5000 | 1.0000 | 1.0000 | 1.0000 | 1.0000 | 18.661 |

## Notes

- 30-question non-abstention stratified subset; directional diagnostic, not comparable to official LongMemEval leaderboard numbers; English-only; no LLM judge.
- This is retrieval-only with no LLM answerer or judge; abstention questions are excluded and never scored or queried; answers are not judged.
- Expected evidence turns are every turn with `has_answer == true` in the question; identical text can satisfy multiple evidence turns. Complete-evidence hit: whitespace-normalized returned text must contain every expected evidence turn in full.
- Ranking (v1-compatible top-10): expected evidence sessions are `answer_session_ids`; each returned item is mapped to its `session` tag via `memory_read`, deduplicating repeated session identities keeping first, and the first 10 returned identities of the limit-100 response are scored with Recall@1/3/10, MRR and nDCG@10. Returned items without a `session` tag occupy a rank slot but match nothing.
- Never changes or tunes retrieval behavior: no stemmer, stopword list, fusion or switch changes; no embedding model is loaded or called; each fresh per-question bank has its embedding config cleared with `openlore bank set-embedding --clear` before ingest and search. This is a preliminary lexical-only diagnostic, not the hybrid benchmark.
- Latency is `memory_search` wall time in milliseconds, nearest-rank p50/p95; host and load dependent. Runtime covers ingest (with read-back verification), queries and per-question DB setup from the same host.
- Dataset, tokenizer, model weights, temp DBs and scratch work dirs are never committed. Dataset provenance, method and comparison table: [internal/bench/longmemeval/README.md](../README.md).
